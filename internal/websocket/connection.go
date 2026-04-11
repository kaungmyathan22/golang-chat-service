// File: internal/websocket/connection.go
package websocket

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	mu       sync.RWMutex
	conn     *websocket.Conn
	hub      *Hub
	Send     chan []byte
	ID       string
	Username string
	RoomID   string
}

func NewClient(conn *websocket.Conn) *Client {
	return &Client{
		conn: conn,
		Send: make(chan []byte, 256),
	}
}

func (c *Client) AttachHub(h *Hub) {
	c.hub = h
}

func (c *Client) ReadPump(stop chan struct{}) {
	var stopOnce sync.Once
	closeStop := func() {
		stopOnce.Do(func() { close(stop) })
	}
	defer func() {
		if c.hub != nil {
			c.hub.unregister <- c
		}
	}()
	defer closeStop()
	defer func() { _ = c.conn.Close() }()

	for {
		select {
		case <-stop:
			return
		default:
		}

		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway) {
				return
			}
			return
		}

		var msg MessagePayload
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		c.handleMessage(msg)
	}
}

func (c *Client) handleMessage(msg MessagePayload) {
	if c.hub == nil {
		return
	}
	roomID := strings.TrimSpace(msg.RoomID)
	if roomID == "" {
		roomID = strings.TrimSpace(c.RoomID)
	}
	if roomID == "" {
		roomID = "general"
	}
	username := msg.Username
	if username == "" {
		username = c.Username
	}
	created := msg.Timestamp
	if created.IsZero() {
		created = time.Now()
	}
	c.hub.Broadcast(roomID, Message{
		RoomID:    roomID,
		Message:   msg.Message,
		Username:  username,
		CreatedAt: created,
	})
}

func (c *Client) WritePump(stopCh <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			c.mu.Lock()
			_ = c.conn.WriteMessage(websocket.PingMessage, nil)
			c.mu.Unlock()
		case message, ok := <-c.Send:
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			c.mu.Lock()
			err := c.conn.WriteMessage(websocket.TextMessage, message)
			c.mu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

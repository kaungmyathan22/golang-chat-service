// File: internal/websocket/hub.go
package websocket

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type Hub struct {
	mu          sync.RWMutex
	clients     map[*Client]bool
	rooms       map[string]map[*Client]bool
	messages    map[string][]Message
	logger      *zap.Logger
	register    chan *Client
	unregister  chan *Client
	broadcast   chan broadcastRequest
	stopChan    chan struct{}
	lastCleanup time.Time
}

type broadcastRequest struct {
	RoomID  string
	Msg     Message
	Clients []*Client
}

func NewHub(logger *zap.Logger) *Hub {
	h := &Hub{
		clients:    make(map[*Client]bool),
		rooms:      make(map[string]map[*Client]bool),
		messages:   make(map[string][]Message),
		logger:     logger,
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan broadcastRequest),
		stopChan:   make(chan struct{}),
	}

	go h.run()
	go h.cleanupExpiredRooms()

	return h
}

func (h *Hub) Register(client *Client) {
	h.register <- client
}

func (h *Hub) Join(client *Client, roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	client.ID = uuid.New().String()
	client.RoomID = roomID

	if _, exists := h.rooms[roomID]; !exists {
		h.rooms[roomID] = make(map[*Client]bool)
	}

	h.clients[client] = true
	h.rooms[roomID][client] = true
}

func (h *Hub) Leave(client *Client, roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.clients, client)
	if roomClients, exists := h.rooms[roomID]; exists {
		delete(roomClients, client)
		if len(roomClients) == 0 {
			delete(h.rooms, roomID)
		}
	}
}

func (h *Hub) Broadcast(roomID string, msg Message) {
	h.mu.Lock()
	roomClients := h.rooms[roomID]
	clients := make([]*Client, 0, len(roomClients))
	for cl := range roomClients {
		clients = append(clients, cl)
	}
	h.mu.Unlock()

	h.broadcast <- broadcastRequest{
		RoomID:  roomID,
		Msg:     msg,
		Clients: clients,
	}
}

func (h *Hub) run() {
	for {
		select {
		case client := <-h.register:
			h.Join(client, client.RoomID)
			h.sendOnlineNotification(client)

		case client := <-h.unregister:
			h.Leave(client, client.RoomID)
			h.sendOfflineNotification(client)

		case req := <-h.broadcast:
			h.mu.RLock()
			for _, client := range req.Clients {
				select {
				case client.Send <- h.encodeMessage(req.Msg):
				default:
					close(client.Send)
				}
			}
			h.mu.RUnlock()
			// Persist message
			h.messages[req.RoomID] = append(h.messages[req.RoomID], req.Msg)

		case <-h.stopChan:
			return
		}
	}
}

func (h *Hub) sendOnlineNotification(client *Client) {
	msg := SystemMessage{
		Type:      "online",
		RoomID:    client.RoomID,
		Username:  client.Username,
		Text:      client.Username + " joined the room",
		Timestamp: time.Now(),
	}
	h.Broadcast(client.RoomID, Message{
		RoomID:    client.RoomID,
		Message:   msg.Text,
		Username:  "[System]",
		CreatedAt: time.Now(),
	})
}

func (h *Hub) sendOfflineNotification(client *Client) {
	msg := SystemMessage{
		Type:      "offline",
		RoomID:    client.RoomID,
		Username:  client.Username,
		Text:      client.Username + " left the room",
		Timestamp: time.Now(),
	}
	h.Broadcast(client.RoomID, Message{
		RoomID:    client.RoomID,
		Message:   msg.Text,
		Username:  "[System]",
		CreatedAt: time.Now(),
	})
}

func (h *Hub) GetHistory(roomID string, limit int) []Message {
	h.mu.RLock()
	defer h.mu.RUnlock()

	messages := h.messages[roomID]
	if len(messages) > limit {
		return messages[len(messages)-limit:]
	}
	return messages
}

func (h *Hub) cleanupExpiredRooms() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			h.mu.Lock()
			now := time.Now()
			for roomID, messages := range h.messages {
				if len(messages) == 0 || now.Sub(messages[0].CreatedAt) > 24*time.Hour {
					delete(h.messages, roomID)
				}
			}
			h.mu.Unlock()
		case <-h.stopChan:
			return
		}
	}
}

func (h *Hub) encodeMessage(msg Message) []byte {
	data, _ := json.Marshal(msg)
	return data
}

func (h *Hub) Stop() {
	close(h.stopChan)
}

func (h *Hub) GetActiveUsersCount(roomID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[roomID])
}

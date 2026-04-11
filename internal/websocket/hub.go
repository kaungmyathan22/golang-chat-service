// File: internal/websocket/hub.go
package websocket

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type Hub struct {
	mu            sync.RWMutex
	clients       map[*Client]bool
	rooms         map[string]map[*Client]bool
	messages      map[string][]Message
	logger        *zap.Logger
	register      chan *Client
	unregister    chan *Client
	broadcast     chan broadcastRequest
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
		clients:       make(map[*Client]bool),
		rooms:         make(map[string]map[*Client]bool),
		messages:      make(map[string][]Message),
		logger:        logger,
		register:      make(chan *Client),
		unregister:    make(chan *Client),
		// Buffered so sendOnlineNotification/sendOfflineNotification can call Broadcast
		// from inside run() without deadlocking on an unbuffered send.
		broadcast:     make(chan broadcastRequest, 256),
		stopChan: make(chan struct{}),
	}

	go h.run()
	go h.cleanupExpiredRooms()
	return h
}

// GetActiveUsersCount returns clients currently joined to the room (authoritative).
func (h *Hub) GetActiveUsersCount(roomID string) int {
	roomID = strings.TrimSpace(roomID)
	h.mu.RLock()
	defer h.mu.RUnlock()
	if clients, ok := h.rooms[roomID]; ok {
		return len(clients)
	}
	return 0
}

func (h *Hub) Register(client *Client) {
	h.register <- client
}

func (h *Hub) Join(client *Client, roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		roomID = "general"
	}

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

	roomID = strings.TrimSpace(roomID)
	removeFromRoom := func(rid string) {
		roomClients, ok := h.rooms[rid]
		if !ok {
			return
		}
		delete(roomClients, client)
		if len(roomClients) == 0 {
			delete(h.rooms, rid)
		}
	}

	if roomID != "" {
		removeFromRoom(roomID)
	}

	// If the client was not in roomID (ordering/race), drop them from whichever room still holds them.
	for rid, roomClients := range h.rooms {
		if _, ok := roomClients[client]; ok {
			removeFromRoom(rid)
			break
		}
	}
}

func (h *Hub) Broadcast(roomID string, msg Message) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		roomID = "general"
	}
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
			payload := h.encodeMessage(req.Msg)
			for _, client := range req.Clients {
				select {
				case client.Send <- payload:
				default:
					close(client.Send)
				}
			}
			h.mu.Lock()
			h.messages[req.RoomID] = append(h.messages[req.RoomID], req.Msg)
			h.mu.Unlock()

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

func (h *Hub) GetActiveUsers() []*UserPresence {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var users []*UserPresence

	for client := range h.clients {
		client.mu.RLock()
		username := client.Username
		roomID := client.RoomID
		client.mu.RUnlock()

		users = append(users, &UserPresence{
			UserID:   client.ID,
			Username: username,
			Rooms:    []string{roomID},
			LastSeen: time.Now(),
			IsOnline: true,
		})
	}

	return users
}

func (h *Hub) GetUserPresence(userID string) (*UserPresence, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.clients {
		client.mu.RLock()
		id := client.ID
		username := client.Username
		roomID := client.RoomID
		client.mu.RUnlock()

		if id == userID {
			return &UserPresence{
				UserID:   id,
				Username: username,
				Rooms:    []string{roomID},
				LastSeen: time.Now(),
				IsOnline: true,
			}, nil
		}
	}

	return nil, ErrUserNotFound
}

var ErrUserNotFound = errors.New("user not found")

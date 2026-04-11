// File: internal/websocket/message.go
package websocket

import (
	"time"
)

type MessagePayload struct {
	RoomID    string    `json:"room_id"`
	Message   string    `json:"message"`
	Username  string    `json:"username"`
	Timestamp time.Time `json:"timestamp,omitempty"`
}

type SystemMessage struct {
	Type      string    `json:"type"` // "system", "online", "offline"
	RoomID    string    `json:"room_id"`
	Username  string    `json:"username"`
	Text      string    `json:"text"`
	Timestamp time.Time `json:"timestamp"`
}

type Message struct {
	RoomID    string    `json:"room_id"`
	Message   string    `json:"message"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
}

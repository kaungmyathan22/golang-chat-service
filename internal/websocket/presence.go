package websocket

import "time"

// UserPresence is the API shape for a connected client's presence.
type UserPresence struct {
	UserID   string    `json:"user_id"`
	Username string    `json:"username"`
	Rooms    []string  `json:"rooms"`
	LastSeen time.Time `json:"last_seen"`
	IsOnline bool      `json:"is_online"`
}

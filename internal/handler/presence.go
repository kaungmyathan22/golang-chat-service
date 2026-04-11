// File: internal/handler/presence.go
package handler

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/kaungmyathan22/golang-chat-service/internal/apiresponse"
	"github.com/kaungmyathan22/golang-chat-service/internal/observability"
	"github.com/kaungmyathan22/golang-chat-service/internal/websocket"
	"go.uber.org/zap"
)

type PresenceHandler struct {
	hub     *websocket.Hub
	log     *zap.Logger
	metrics *observability.Metrics
}

func NewPresenceHandler(hub *websocket.Hub, log *zap.Logger, m *observability.Metrics) *PresenceHandler {
	return &PresenceHandler{hub: hub, log: log, metrics: m}
}

// GetAllActiveUsers handles GET /api/v1/presence/users
func (h *PresenceHandler) GetAllActiveUsers(w http.ResponseWriter, r *http.Request) {
	users := h.hub.GetActiveUsers()
	apiresponse.WriteJSON(w, r, http.StatusOK, users, nil, nil)
}

// GetUserPresence handles GET /api/v1/presence/users/{id}
func (h *PresenceHandler) GetUserPresence(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	if userID == "" {
		apiresponse.WriteProblem(w, r, http.StatusBadRequest,
			apiresponse.ProblemTypeURI(r, "missing-id"),
			"Bad Request",
			"user ID is required.",
			nil,
		)
		return
	}

	presence, err := h.hub.GetUserPresence(userID)
	if err != nil {
		h.log.Warn("get user presence failed", zap.String("user_id", userID), zap.Error(err))
		apiresponse.WriteProblem(w, r, http.StatusNotFound,
			apiresponse.ProblemTypeURI(r, "not-found"),
			"Not Found",
			"User not found.",
			nil,
		)
		return
	}

	apiresponse.WriteJSON(w, r, http.StatusOK, presence, nil, nil)
}

// RoomPresence handles GET /api/v1/presence/rooms/{room}/users
func (h *PresenceHandler) RoomPresence(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "room")

	activeCount := h.hub.GetActiveUsersCount(roomID)

	stats := map[string]interface{}{
		"room_id":      roomID,
		"active_users": activeCount,
		"max_capacity": 1000, // configurable limit
		"last_updated": time.Now().UTC(),
	}

	apiresponse.WriteJSON(w, r, http.StatusOK, stats, nil, nil)
}

// File: internal/handler/websocket.go
package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	gw "github.com/gorilla/websocket"
	"github.com/kaungmyathan22/golang-chat-service/internal/apiresponse"
	"github.com/kaungmyathan22/golang-chat-service/internal/observability"
	"github.com/kaungmyathan22/golang-chat-service/internal/websocket"
	"go.uber.org/zap"
)

type WSHandler struct {
	hub      *websocket.Hub
	log      *zap.Logger
	metrics  *observability.Metrics
	upgrader *gw.Upgrader
}

func NewWSHandler(hub *websocket.Hub, log *zap.Logger, m *observability.Metrics) *WSHandler {
	return &WSHandler{
		hub:     hub,
		log:     log,
		metrics: m,
		upgrader: &gw.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Warn("websocket upgrade failed", zap.Error(err))
		apiresponse.WriteProblem(w, r, http.StatusInternalServerError,
			apiresponse.ProblemTypeURI(r, "websocket-error"),
			"WebSocket Error",
			"Failed to establish websocket connection.",
			nil,
		)
		return
	}

	client := websocket.NewClient(conn)

	// Extract username from URL query
	query := r.URL.Query()
	username := query.Get("username")
	if username == "" {
		username = "Anonymous"
	}
	client.Username = username

	roomID := strings.TrimSpace(chi.URLParam(r, "room"))
	if roomID == "" {
		roomID = "general"
	}
	client.RoomID = roomID

	client.AttachHub(h.hub)
	stop := make(chan struct{})
	// Join the hub before pumps run so a fast disconnect cannot unregister
	// before Join runs (which used to leave a ghost client and inflate counts).
	h.hub.Register(client)
	go client.ReadPump(stop)
	go client.WritePump(stop)
}

// GetRoomHistory handles GET /api/v1/chat/rooms/{room}/history
func (h *WSHandler) GetRoomHistory(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "room")
	limit := 50
	if q := r.URL.Query(); q.Has("limit") {
		n, _ := strconv.Atoi(q.Get("limit"))
		if n > 0 && n <= 200 {
			limit = n
		}
	}

	messages := h.hub.GetHistory(roomID, limit)
	apiresponse.WriteJSON(w, r, http.StatusOK, messages, nil, nil)
}

// GetRoomStats handles GET /api/v1/chat/rooms/{room}/stats
func (h *WSHandler) GetRoomStats(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(chi.URLParam(r, "room"))
	activeCount := h.hub.GetActiveUsersCount(roomID)

	stats := map[string]interface{}{
		"room_id":      roomID,
		"active_users": activeCount,
		"last_updated": time.Now().UTC(),
	}

	apiresponse.WriteJSON(w, r, http.StatusOK, stats, nil, nil)
}

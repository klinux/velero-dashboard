package handler

import (
	"github.com/gofiber/contrib/websocket"
	"github.com/klinux/velero-dashboard/internal/ws"
	"go.uber.org/zap"
)

type WSHandler struct {
	hub    *ws.Hub
	logger *zap.Logger
}

func NewWSHandler(hub *ws.Hub, logger *zap.Logger) *WSHandler {
	return &WSHandler{hub: hub, logger: logger}
}

// SessionCheckLocal is the Fiber local under which the /ws middleware stores
// the ws.SessionCheck for the connection's session.
const SessionCheckLocal = "ws_session_check"

func (h *WSHandler) Handle(conn *websocket.Conn) {
	active, _ := conn.Locals(SessionCheckLocal).(ws.SessionCheck)
	client := h.hub.Register(conn, active)
	defer func() {
		// Unregister waits for the writer goroutine to stop before the
		// connection is closed, so nothing writes to a closed conn.
		h.hub.Unregister(client)
		_ = conn.Close()
	}()

	// Blocks until the client disconnects, goes silent, or sends an
	// oversized frame.
	h.hub.ReadLoop(client)
}

package ws

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"go.uber.org/zap"
)

const (
	// writeWait bounds a single write, so a client that stops reading can't
	// stall its writer forever.
	writeWait = 10 * time.Second
	// pongWait is how long we wait for any frame (normally a pong) from the
	// client before dropping it. Browsers answer pings automatically.
	pongWait = 60 * time.Second
	// pingPeriod must be shorter than pongWait.
	pingPeriod = 25 * time.Second
	// maxMessageSize caps frames read from clients. The protocol is
	// server->client only; clients have nothing large to send.
	maxMessageSize = 4 << 10
	// sendBuffer is the per-client queue. It must absorb bursts: every time an
	// informer's watch (re)starts it replays an ADDED event per object.
	sendBuffer = 1024
	// sendGrace is how long Broadcast waits on a full queue before treating
	// the client as stuck and disconnecting it.
	sendGrace = 1 * time.Second
	// SessionCheckInterval is how often open connections are checked against
	// their session, so a revoked or expired session loses its socket within
	// this delay (plus, for a revocation made on another replica, the
	// revocation list's refresh delay).
	SessionCheckInterval = 5 * time.Second
)

// SessionCheck reports whether the session a connection was opened with is
// still valid (not revoked, not expired). nil means the connection isn't tied
// to a session (auth disabled).
type SessionCheck func() bool

// Client is one WebSocket connection. All writes to conn happen in its own
// writer goroutine: gorilla/fasthttp websockets panic on concurrent writes,
// and the hub is fed by several informer goroutines at once.
type Client struct {
	conn      *websocket.Conn
	send      chan []byte
	done      chan struct{}
	writerOut chan struct{}
	closeOnce sync.Once
	active    SessionCheck

	// mu guards released. After Unregister the handler returns and the
	// websocket library recycles conn for another connection, so nothing may
	// touch conn once released is set.
	mu       sync.Mutex
	released bool
}

// Hub manages WebSocket connections and broadcasts events.
type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
	logger  *zap.Logger
}

func NewHub(logger *zap.Logger) *Hub {
	return &Hub{
		clients: make(map[*Client]struct{}),
		logger:  logger,
	}
}

// Register adds a connection and starts its writer goroutine. active, if not
// nil, is checked every SessionCheckInterval (see RunSessionChecks) and the
// connection is dropped once it returns false.
func (h *Hub) Register(conn *websocket.Conn, active SessionCheck) *Client {
	c := &Client{
		conn:      conn,
		active:    active,
		send:      make(chan []byte, sendBuffer),
		done:      make(chan struct{}),
		writerOut: make(chan struct{}),
	}

	h.mu.Lock()
	h.clients[c] = struct{}{}
	total := len(h.clients)
	h.mu.Unlock()
	h.logger.Debug("WebSocket client connected", zap.Int("total", total))

	go h.writeLoop(c)
	return c
}

// Unregister removes a client, stops its writer and waits for it to exit, so
// the caller can safely close the connection afterwards.
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	total := len(h.clients)
	h.mu.Unlock()
	c.closeOnce.Do(func() { close(c.done) })
	<-c.writerOut
	c.mu.Lock()
	c.released = true
	c.mu.Unlock()
	h.logger.Debug("WebSocket client disconnected", zap.Int("total", total))
}

// ReadLoop consumes frames from the client until it disconnects or goes
// silent, enforcing a size limit and a liveness deadline. It returns when the
// connection should be closed.
func (h *Hub) ReadLoop(c *Client) {
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	}
}

func (h *Hub) writeLoop(c *Client) {
	defer close(c.writerOut)
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-c.done:
			return
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				h.logger.Debug("Failed to write to WebSocket client", zap.Error(err))
				h.drop(c)
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				h.drop(c)
				return
			}
		}
	}
}

// drop disconnects a client from the server side.
//
// conn.Close() is not enough: fasthttp's hijacked connection ignores Close
// until the handler returns. An expired deadline on the underlying net.Conn
// immediately fails any blocked write and the handler's ReadLoop, which then
// returns and calls Unregister.
func (h *Hub) drop(c *Client) {
	c.closeOnce.Do(func() { close(c.done) })
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.released {
		return
	}
	if nc := c.conn.NetConn(); nc != nil {
		_ = nc.SetDeadline(time.Now())
	}
}

// Broadcast queues a message for every connected client. A client whose queue
// stays full for sendGrace is disconnected, so one stuck client can delay a
// broadcast by at most sendGrace, once, instead of blocking it forever.
func (h *Hub) Broadcast(event interface{}) {
	data, err := json.Marshal(event)
	if err != nil {
		h.logger.Error("Failed to marshal WebSocket event", zap.Error(err))
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for c := range h.clients {
		select {
		case <-c.done:
			continue
		case c.send <- data:
			continue
		default:
		}
		timer := time.NewTimer(sendGrace)
		select {
		case <-c.done:
		case c.send <- data:
		case <-timer.C:
			h.logger.Warn("WebSocket client too slow, disconnecting")
			h.drop(c)
		}
		timer.Stop()
	}
}

// RunSessionChecks drops, every interval until ctx is done, the connections
// whose session was revoked or expired after the socket was opened.
func (h *Hub) RunSessionChecks(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.CheckSessions()
		}
	}
}

// CheckSessions drops every connection whose session is no longer valid and
// returns how many were dropped.
func (h *Hub) CheckSessions() int {
	h.mu.RLock()
	var ended []*Client
	for c := range h.clients {
		if c.active != nil && !c.active() {
			ended = append(ended, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range ended {
		h.drop(c)
	}
	if len(ended) > 0 {
		h.logger.Info("Closed WebSocket connections of revoked or expired sessions", zap.Int("count", len(ended)))
	}
	return len(ended)
}

// ClientCount returns the number of connected clients.
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

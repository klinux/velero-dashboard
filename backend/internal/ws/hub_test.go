package ws

import (
	"net"
	"sync"
	"testing"
	"time"

	fws "github.com/fasthttp/websocket"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

func startServer(t *testing.T, hub *Hub) string {
	t.Helper()
	app := fiber.New()
	app.Get("/ws", websocket.New(func(c *websocket.Conn) {
		client := hub.Register(c)
		defer func() { hub.Unregister(client); _ = c.Close() }()
		hub.ReadLoop(client)
	}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	return "ws://" + ln.Addr().String() + "/ws"
}

func waitClients(t *testing.T, hub *Hub, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for hub.ClientCount() != n {
		if time.Now().After(deadline) {
			t.Fatalf("expected %d clients, have %d", n, hub.ClientCount())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Several informer goroutines broadcast at once. Before the per-client writer
// this panicked with "concurrent write to websocket connection" and crashed
// the whole backend.
func TestConcurrentBroadcastDoesNotPanic(t *testing.T) {
	hub := NewHub(zap.NewNop())
	url := startServer(t, hub)

	conn, _, err := fws.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var received int
	var mu sync.Mutex
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
			mu.Lock()
			received++
			mu.Unlock()
		}
	}()
	waitClients(t, hub, 1)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				hub.Broadcast(map[string]int{"i": i})
			}
		}()
	}
	wg.Wait()

	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if received == 0 {
		t.Fatal("client received no messages")
	}
}

// A client that never reads must not block Broadcast for everyone else.
func TestSlowClientIsDropped(t *testing.T) {
	hub := NewHub(zap.NewNop())
	url := startServer(t, hub)

	slow, _, err := fws.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = slow.Close() }()
	waitClients(t, hub, 1)

	// More messages than the per-client queue holds, and enough bytes to fill
	// the socket buffers, so the queue really fills up.
	payload := make([]byte, 16<<10)
	start := time.Now()
	for i := 0; i < sendBuffer+500; i++ {
		hub.Broadcast(map[string][]byte{"x": payload})
	}
	// A stuck client may delay broadcasts by sendGrace once, not forever.
	if elapsed := time.Since(start); elapsed > sendGrace+5*time.Second {
		t.Fatalf("Broadcast was blocked by a client that doesn't read (%s)", elapsed)
	}
	waitClients(t, hub, 0)
}

// Clients may only send small frames.
func TestOversizedClientMessageDisconnects(t *testing.T) {
	hub := NewHub(zap.NewNop())
	url := startServer(t, hub)

	conn, _, err := fws.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	waitClients(t, hub, 1)

	_ = conn.WriteMessage(fws.TextMessage, make([]byte, maxMessageSize*4))
	waitClients(t, hub, 0)
}

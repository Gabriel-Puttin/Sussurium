// Package integration exercises the gateway end to end over real WebSocket
// connections against an httptest server.
package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/gateway"
)

const waitTimeout = 3 * time.Second

func startServer(t *testing.T, mutate func(*gateway.Config)) *httptest.Server {
	t.Helper()
	srv, _ := startGateway(t, mutate)
	return srv
}

func startGateway(t *testing.T, mutate func(*gateway.Config)) (*httptest.Server, *gateway.Server) {
	t.Helper()
	cfg := gateway.DefaultConfig()
	if mutate != nil {
		mutate(&cfg)
	}
	gw := gateway.New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewServer(gw.Handler())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = gw.Shutdown(ctx)
		srv.Close()
	})
	return srv, gw
}

func wsURL(srv *httptest.Server) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
}

type frame struct {
	Event     string          `json:"event"`
	Version   int             `json:"version"`
	RequestID string          `json:"request_id"`
	Payload   json.RawMessage `json:"payload"`
}

// testClient reads in a background goroutine so tests can wait with timeouts
// without cancelling Read (which would close the connection).
type testClient struct {
	t         *testing.T
	conn      *websocket.Conn
	frames    chan frame
	done      chan struct{}
	readErr   error
	sessionID string
}

func dial(t *testing.T, srv *httptest.Server) *testClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c := &testClient{t: t, conn: conn, frames: make(chan frame, 256), done: make(chan struct{})}
	go c.readLoop()
	t.Cleanup(func() { _ = conn.CloseNow() })

	ready := c.expect(gateway.EventSessionReady)
	var p struct {
		SessionID string `json:"session_id"`
	}
	decode(t, ready.Payload, &p)
	if p.SessionID == "" {
		t.Fatal("empty session id")
	}
	c.sessionID = p.SessionID
	return c
}

func (c *testClient) readLoop() {
	defer close(c.done)
	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			c.readErr = err
			return
		}
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			c.readErr = err
			return
		}
		c.frames <- f
	}
}

func (c *testClient) send(event, requestID string, payload any) {
	c.t.Helper()
	env := map[string]any{"event": event, "version": 1, "request_id": requestID}
	if payload != nil {
		env["payload"] = payload
	}
	data, err := json.Marshal(env)
	if err != nil {
		c.t.Fatal(err)
	}
	c.sendRaw(websocket.MessageText, data)
}

func (c *testClient) sendRaw(typ websocket.MessageType, data []byte) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if err := c.conn.Write(ctx, typ, data); err != nil {
		c.t.Fatalf("write: %v", err)
	}
}

func (c *testClient) next() frame {
	c.t.Helper()
	select {
	case f := <-c.frames:
		if f.Version != gateway.ProtocolVersion {
			c.t.Fatalf("frame %q has version %d", f.Event, f.Version)
		}
		return f
	case <-c.done:
		c.t.Fatalf("connection closed while waiting for a frame: %v", c.readErr)
	case <-time.After(waitTimeout):
		c.t.Fatal("timed out waiting for a frame")
	}
	return frame{}
}

func (c *testClient) expect(event string) frame {
	c.t.Helper()
	f := c.next()
	if f.Event != event {
		c.t.Fatalf("got event %q (payload %s), want %q", f.Event, f.Payload, event)
	}
	return f
}

func (c *testClient) expectError(code string) frame {
	c.t.Helper()
	f := c.expect(gateway.EventError)
	var p struct {
		Code string `json:"code"`
	}
	decode(c.t, f.Payload, &p)
	if p.Code != code {
		c.t.Fatalf("error code = %q, want %q", p.Code, code)
	}
	return f
}

func (c *testClient) expectNone(d time.Duration) {
	c.t.Helper()
	select {
	case f := <-c.frames:
		c.t.Fatalf("unexpected frame %q: %s", f.Event, f.Payload)
	case <-time.After(d):
	}
}

// expectClosed waits for the server to close the connection and returns the
// close status.
func (c *testClient) expectClosed() websocket.StatusCode {
	c.t.Helper()
	for {
		select {
		case <-c.frames:
		case <-c.done:
			return websocket.CloseStatus(c.readErr)
		case <-time.After(waitTimeout):
			c.t.Fatal("timed out waiting for connection close")
		}
	}
}

func (c *testClient) close() {
	_ = c.conn.Close(websocket.StatusNormalClosure, "")
}

// expectFound waits for matchmaking.found and returns the room ID.
func (c *testClient) expectFound() string {
	c.t.Helper()
	f := c.expect(gateway.EventMatchmakingFound)
	var p struct {
		RoomID string `json:"room_id"`
	}
	decode(c.t, f.Payload, &p)
	if p.RoomID == "" {
		c.t.Fatal("empty room id")
	}
	return p.RoomID
}

func (c *testClient) expectRoomClosed(roomID, reason string) {
	c.t.Helper()
	f := c.expect(gateway.EventRoomClosed)
	var p struct {
		RoomID string `json:"room_id"`
		Reason string `json:"reason"`
	}
	decode(c.t, f.Payload, &p)
	if p.RoomID != roomID || p.Reason != reason {
		c.t.Fatalf("room.closed = %+v, want room %s reason %s", p, roomID, reason)
	}
}

// pair matches two fresh clients and returns them with their room ID.
func pair(t *testing.T, srv *httptest.Server) (a, b *testClient, roomID string) {
	t.Helper()
	a, b = dial(t, srv), dial(t, srv)
	a.send(gateway.EventMatchmakingFind, "fa", nil)
	a.expect(gateway.EventMatchmakingQueued)
	b.send(gateway.EventMatchmakingFind, "fb", nil)
	roomID = a.expectFound()
	if got := b.expectFound(); got != roomID {
		t.Fatalf("room mismatch: %s vs %s", roomID, got)
	}
	return a, b, roomID
}

func decode(t *testing.T, raw json.RawMessage, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
}

func dialStatus(t *testing.T, srv *httptest.Server, header http.Header) (int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, wsURL(srv), &websocket.DialOptions{HTTPHeader: header})
	if conn != nil {
		_ = conn.CloseNow()
	}
	if resp == nil {
		return 0, err
	}
	return resp.StatusCode, err
}

package integration

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/gateway"
)

func TestProtocol_InvalidEnvelopesAreRejected(t *testing.T) {
	srv := startServer(t, nil)
	c := dial(t, srv)

	c.sendRaw(websocket.MessageText, []byte(`{not json`))
	c.expectError(gateway.CodeInvalidEnvelope)

	c.sendRaw(websocket.MessageText, []byte(`{"event":"connection.ping","version":1,"sender_id":"spoof"}`))
	c.expectError(gateway.CodeInvalidEnvelope)

	c.sendRaw(websocket.MessageBinary, []byte{0x01, 0x02})
	c.expectError(gateway.CodeInvalidEnvelope)

	c.sendRaw(websocket.MessageText, []byte(`{"event":"connection.ping","version":2,"request_id":"v"}`))
	if f := c.expectError(gateway.CodeUnsupportedVersion); f.RequestID != "v" {
		t.Fatalf("request_id = %q", f.RequestID)
	}

	c.send("admin.delete_everything", "u", nil)
	c.expectError(gateway.CodeUnknownEvent)

	c.send(gateway.EventMatchmakingFind, "p", map[string]string{"session_id": "someone-else"})
	c.expectError(gateway.CodeInvalidPayload)

	c.send(gateway.EventConnectionPing, strings.Repeat("r", 65), nil)
	c.expectError(gateway.CodeInvalidEnvelope)

	// The connection survives bad input.
	c.send(gateway.EventConnectionPing, "ok", nil)
	if f := c.expect(gateway.EventConnectionPong); f.RequestID != "ok" {
		t.Fatalf("pong request_id = %q", f.RequestID)
	}
}

func TestProtocol_OversizedFrameClosesConnection(t *testing.T) {
	srv := startServer(t, func(cfg *gateway.Config) { cfg.ReadLimit = 1024 })
	c := dial(t, srv)

	c.sendRaw(websocket.MessageText, []byte(`{"event":"connection.ping","version":1,"request_id":"`+strings.Repeat("x", 2048)+`"}`))
	if status := c.expectClosed(); status != websocket.StatusMessageTooBig {
		t.Fatalf("close status = %v, want %v", status, websocket.StatusMessageTooBig)
	}
}

func TestProtocol_RateLimitPerConnection(t *testing.T) {
	srv := startServer(t, func(cfg *gateway.Config) {
		cfg.RatePerSecond = 0.001
		cfg.RateBurst = 3
	})
	c := dial(t, srv)

	for range 5 {
		c.send(gateway.EventConnectionPing, "p", nil)
	}
	for range 3 {
		c.expect(gateway.EventConnectionPong)
	}
	c.expectError(gateway.CodeRateLimited)
	c.expectError(gateway.CodeRateLimited)
}

func TestProtocol_OriginAllowList(t *testing.T) {
	srv := startServer(t, func(cfg *gateway.Config) { cfg.AllowedOrigins = []string{"app.sussurium.test"} })

	status, err := dialStatus(t, srv, http.Header{"Origin": {"https://evil.example"}})
	if err == nil || status != http.StatusForbidden {
		t.Fatalf("foreign origin: status %d, err %v; want 403", status, err)
	}

	status, err = dialStatus(t, srv, http.Header{"Origin": {"https://app.sussurium.test"}})
	if err != nil || status != http.StatusSwitchingProtocols {
		t.Fatalf("allowed origin: status %d, err %v", status, err)
	}
}

func TestProtocol_ShutdownClosesConnectionsWithGoingAway(t *testing.T) {
	srv, gw := startGateway(t, nil)
	a, b, _ := pair(t, srv)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gw.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	for _, c := range []*testClient{a, b} {
		if status := c.expectClosed(); status != websocket.StatusGoingAway {
			t.Fatalf("close status = %v, want %v", status, websocket.StatusGoingAway)
		}
	}

	status, _ := dialStatus(t, srv, nil)
	if status != http.StatusServiceUnavailable {
		t.Fatalf("dial after shutdown: status %d, want 503", status)
	}
}

func TestProtocol_HealthCheck(t *testing.T) {
	srv := startServer(t, nil)
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

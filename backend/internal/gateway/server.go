// Package gateway is the realtime WebSocket edge: it accepts connections,
// assigns ephemeral session IDs, validates the protocol, enforces limits and
// routes events to the domain services. Business rules live in the services.
package gateway

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/matchmaking"
	"github.com/Gabriel-Puttin/Sussurium/backend/internal/messaging"
	"github.com/Gabriel-Puttin/Sussurium/backend/internal/room"
)

var (
	errShutdown    = errors.New("server shutting down")
	errPeerGone    = errors.New("peer gone")
	errPingTimeout = errors.New("ping timeout")
)

type Config struct {
	// AllowedOrigins are host patterns (path.Match syntax, e.g.
	// "localhost:3000") allowed to open cross-origin WebSockets.
	AllowedOrigins []string
	// ReadLimit is the maximum size of one inbound frame, in bytes.
	ReadLimit int64
	// SendBuffer is the number of outbound events queued per connection
	// before it is dropped as a slow consumer.
	SendBuffer   int
	WriteTimeout time.Duration
	PingInterval time.Duration
	PingTimeout  time.Duration
	// RatePerSecond and RateBurst limit inbound events per connection.
	RatePerSecond float64
	RateBurst     int
}

func DefaultConfig() Config {
	return Config{
		AllowedOrigins: []string{"localhost:3000"},
		ReadLimit:      16 << 10,
		SendBuffer:     64,
		WriteTimeout:   5 * time.Second,
		PingInterval:   30 * time.Second,
		PingTimeout:    10 * time.Second,
		RatePerSecond:  5,
		RateBurst:      20,
	}
}

type Server struct {
	cfg    Config
	logger *slog.Logger
	hub    *hub
	rooms  *room.Service
	match  *matchmaking.Service
	msgs   *messaging.Service

	ctx    context.Context
	cancel context.CancelCauseFunc
	conns  sync.WaitGroup
}

// New wires the in-memory services of milestone 1 behind the gateway.
func New(cfg Config, logger *slog.Logger) *Server {
	h := newHub(logger)
	rooms := room.NewService(roomNotifier{hub: h})
	ctx, cancel := context.WithCancelCause(context.Background())

	return &Server{
		cfg:    cfg,
		logger: logger,
		hub:    h,
		rooms:  rooms,
		match:  matchmaking.NewService(rooms),
		msgs:   messaging.NewService(rooms),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", s.handleWS)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

// Shutdown closes every WebSocket with "going away" and waits for the
// connection handlers to finish, or for ctx to expire.
func (s *Server) Shutdown(ctx context.Context) error {
	s.cancel(errShutdown)

	done := make(chan struct{})
	go func() {
		s.conns.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.ctx.Err() != nil {
		http.Error(w, "shutting down", http.StatusServiceUnavailable)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: s.cfg.AllowedOrigins,
	})
	if err != nil {
		// Accept already wrote the HTTP error response.
		s.logger.Debug("websocket accept rejected", "err", err)
		return
	}
	s.conns.Add(1)
	defer s.conns.Done()

	conn.SetReadLimit(s.cfg.ReadLimit)

	// Never derive from r.Context() after Accept (connection is hijacked).
	ctx, cancel := context.WithCancelCause(s.ctx)
	c := &client{
		id:     rand.Text(),
		send:   make(chan []byte, s.cfg.SendBuffer),
		cancel: cancel,
	}
	s.hub.add(c)

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		<-ctx.Done()
		closeConn(conn, context.Cause(ctx))
	}()
	go s.writeLoop(ctx, conn, c)
	go s.pingLoop(ctx, conn, c)

	s.logger.Debug("connection opened", "session", c.id)
	s.hub.send(c.id, outbound{
		Event:   EventSessionReady,
		Payload: sessionReadyPayload{SessionID: c.id},
	})

	s.readLoop(conn, c)

	cancel(errPeerGone)
	s.disconnect(c)
	<-closed
	s.logger.Debug("connection closed", "session", c.id, "cause", context.Cause(ctx))
}

// readLoop reads until the connection fails or is closed. Termination is
// driven by closing the connection, never by cancelling the read context.
func (s *Server) readLoop(conn *websocket.Conn, c *client) {
	limiter := newTokenBucket(s.cfg.RatePerSecond, s.cfg.RateBurst, time.Now())
	for {
		typ, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			s.hub.sendError(c.id, "", CodeInvalidEnvelope, "only text frames are supported")
			continue
		}
		if !limiter.allow(time.Now()) {
			s.hub.sendError(c.id, "", CodeRateLimited, "too many events")
			continue
		}
		s.dispatch(c, data)
	}
}

func (s *Server) writeLoop(ctx context.Context, conn *websocket.Conn, c *client) {
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, s.cfg.WriteTimeout)
			err := conn.Write(wctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				c.cancel(err)
				return
			}
		}
	}
}

func (s *Server) pingLoop(ctx context.Context, conn *websocket.Conn, c *client) {
	t := time.NewTicker(s.cfg.PingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, s.cfg.PingTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				c.cancel(errPingTimeout)
				return
			}
		}
	}
}

// disconnect releases everything a session holds: queue slot and room.
func (s *Server) disconnect(c *client) {
	s.hub.remove(c.id)
	s.match.Cancel(c.id)
	s.rooms.CloseActiveOf(c.id, room.ReasonDisconnected)
}

func closeConn(conn *websocket.Conn, cause error) {
	switch {
	case errors.Is(cause, errShutdown):
		_ = conn.Close(websocket.StatusGoingAway, "server shutting down")
	case errors.Is(cause, errSlowConsumer):
		_ = conn.Close(websocket.StatusPolicyViolation, "slow consumer")
	default:
		_ = conn.CloseNow()
	}
}

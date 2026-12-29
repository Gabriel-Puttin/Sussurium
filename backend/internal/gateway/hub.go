package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/room"
)

var errSlowConsumer = errors.New("slow consumer")

// client is one live WebSocket connection, identified by a server-generated
// ephemeral session ID.
type client struct {
	id     string
	send   chan []byte
	cancel context.CancelCauseFunc
}

// hub routes outbound events to connected clients. Sends never block: a
// client whose buffer is full is disconnected instead of stalling the sender.
type hub struct {
	mu      sync.RWMutex
	clients map[string]*client
	logger  *slog.Logger
}

func newHub(logger *slog.Logger) *hub {
	return &hub{clients: make(map[string]*client), logger: logger}
}

func (h *hub) add(c *client) {
	h.mu.Lock()
	h.clients[c.id] = c
	h.mu.Unlock()
}

func (h *hub) remove(id string) {
	h.mu.Lock()
	delete(h.clients, id)
	h.mu.Unlock()
}

// send enqueues an event for sessionID. Unknown sessions are ignored.
func (h *hub) send(sessionID string, msg outbound) {
	msg.Version = ProtocolVersion
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("marshal outbound event", "event", msg.Event, "err", err)
		return
	}

	h.mu.RLock()
	c, ok := h.clients[sessionID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	select {
	case c.send <- data:
	default:
		c.cancel(errSlowConsumer)
	}
}

func (h *hub) sendError(sessionID, requestID, code, message string) {
	h.send(sessionID, outbound{
		Event:     EventError,
		RequestID: requestID,
		Payload:   errorPayload{Code: code, Message: message},
	})
}

// roomNotifier turns room lifecycle events into WebSocket events.
type roomNotifier struct{ hub *hub }

func (n roomNotifier) RoomCreated(r room.Room) {
	for _, id := range r.Participants {
		n.hub.send(id, outbound{Event: EventMatchmakingFound, Payload: roomPayload{RoomID: r.ID}})
	}
}

func (n roomNotifier) RoomClosed(r room.Room, closedBy string, reason room.CloseReason) {
	partnerReason := ReasonPartnerLeft
	if reason == room.ReasonDisconnected {
		partnerReason = ReasonPartnerDisconnected
	}
	n.hub.send(closedBy, outbound{
		Event:   EventRoomClosed,
		Payload: roomClosedPayload{RoomID: r.ID, Reason: ReasonYouLeft},
	})
	n.hub.send(r.Partner(closedBy), outbound{
		Event:   EventRoomClosed,
		Payload: roomClosedPayload{RoomID: r.ID, Reason: partnerReason},
	})
}

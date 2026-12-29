package gateway

import (
	"errors"
	"time"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/matchmaking"
	"github.com/Gabriel-Puttin/Sussurium/backend/internal/messaging"
	"github.com/Gabriel-Puttin/Sussurium/backend/internal/room"
)

// dispatch validates the envelope and routes it to the event handler. The
// session is always the connection's own server-assigned ID: no event can
// act on behalf of another session.
func (s *Server) dispatch(c *client, data []byte) {
	var env inbound
	if err := decodeStrict(data, &env); err != nil {
		s.hub.sendError(c.id, "", CodeInvalidEnvelope, "malformed envelope")
		return
	}
	if len(env.RequestID) > maxRequestIDLen {
		s.hub.sendError(c.id, "", CodeInvalidEnvelope, "request_id too long")
		return
	}
	if env.Version != ProtocolVersion {
		s.hub.sendError(c.id, env.RequestID, CodeUnsupportedVersion, "unsupported protocol version")
		return
	}

	switch env.Event {
	case EventMatchmakingFind:
		s.handleFind(c, env)
	case EventMatchmakingCancel:
		s.handleCancel(c, env)
	case EventRoomLeave:
		s.handleLeave(c, env)
	case EventMessageSend:
		s.handleSend(c, env)
	case EventConnectionPing:
		s.handlePing(c, env)
	default:
		s.hub.sendError(c.id, env.RequestID, CodeUnknownEvent, "unknown event")
	}
}

func (s *Server) handleFind(c *client, env inbound) {
	if !s.decode(c, env, &emptyPayload{}) {
		return
	}
	_, err := s.match.Find(c.id, func() {
		s.hub.send(c.id, outbound{Event: EventMatchmakingQueued, RequestID: env.RequestID, Payload: emptyPayload{}})
	})
	if err != nil {
		s.replyError(c, env, err)
	}
	// On a match, both participants receive matchmaking.found from the room
	// notifier, ordered before any room.closed for the same room.
}

func (s *Server) handleCancel(c *client, env inbound) {
	if !s.decode(c, env, &emptyPayload{}) {
		return
	}
	was := s.match.Cancel(c.id)
	s.hub.send(c.id, outbound{
		Event:     EventMatchmakingCancelled,
		RequestID: env.RequestID,
		Payload:   matchmakingCancelledPayload{WasQueued: was},
	})
}

func (s *Server) handleLeave(c *client, env inbound) {
	var p roomPayload
	if !s.decode(c, env, &p) {
		return
	}
	// Both participants receive room.closed from the room notifier.
	if _, err := s.rooms.Close(p.RoomID, c.id, room.ReasonLeft); err != nil {
		s.replyError(c, env, err)
	}
}

func (s *Server) handleSend(c *client, env inbound) {
	var p messageSendPayload
	if !s.decode(c, env, &p) {
		return
	}
	msg, err := s.msgs.Send(c.id, p.RoomID, p.Text)
	if err != nil {
		s.replyError(c, env, err)
		return
	}
	s.hub.send(msg.RecipientID, outbound{
		Event: EventMessageReceived,
		Payload: messageReceivedPayload{
			RoomID: msg.RoomID, MessageID: msg.ID, Text: msg.Text, SentAt: msg.SentAt,
		},
	})
	s.hub.send(c.id, outbound{
		Event:     EventMessageSent,
		RequestID: env.RequestID,
		Payload:   messageSentPayload{RoomID: msg.RoomID, MessageID: msg.ID, SentAt: msg.SentAt},
	})
}

func (s *Server) handlePing(c *client, env inbound) {
	if !s.decode(c, env, &emptyPayload{}) {
		return
	}
	s.hub.send(c.id, outbound{
		Event:     EventConnectionPong,
		RequestID: env.RequestID,
		Payload:   pongPayload{ServerTime: time.Now().UTC()},
	})
}

func (s *Server) decode(c *client, env inbound, v any) bool {
	if err := decodePayload(env.Payload, v); err != nil {
		s.hub.sendError(c.id, env.RequestID, CodeInvalidPayload, "invalid payload for "+env.Event)
		return false
	}
	return true
}

func (s *Server) replyError(c *client, env inbound, err error) {
	code, msg := errorCode(err)
	if code == CodeInternal {
		s.logger.Error("event failed", "event", env.Event, "err", err)
	}
	s.hub.sendError(c.id, env.RequestID, code, msg)
}

func errorCode(err error) (code, message string) {
	switch {
	case errors.Is(err, matchmaking.ErrAlreadyQueued):
		return CodeAlreadyInQueue, "already searching for a partner"
	case errors.Is(err, room.ErrAlreadyInRoom):
		return CodeAlreadyInRoom, "already in an active room"
	case errors.Is(err, room.ErrNotFound):
		return CodeRoomNotFound, "room not found or already closed"
	case errors.Is(err, room.ErrNotParticipant):
		return CodeNotParticipant, "not a participant of this room"
	case errors.Is(err, messaging.ErrEmptyText):
		return CodeEmptyMessage, "message is empty"
	case errors.Is(err, messaging.ErrTextTooLong):
		return CodeMessageTooLong, "message is too long"
	case errors.Is(err, messaging.ErrInvalidText):
		return CodeInvalidPayload, "message is not valid UTF-8"
	default:
		return CodeInternal, "internal error"
	}
}

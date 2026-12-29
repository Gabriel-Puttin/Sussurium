package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

// ProtocolVersion is the only envelope version accepted in milestone 1.
const ProtocolVersion = 1

const maxRequestIDLen = 64

// Client -> server events.
const (
	EventMatchmakingFind   = "matchmaking.find"
	EventMatchmakingCancel = "matchmaking.cancel"
	EventRoomLeave         = "room.leave"
	EventMessageSend       = "message.send"
	EventConnectionPing    = "connection.ping"
)

// Server -> client events.
const (
	EventSessionReady         = "session.ready"
	EventMatchmakingQueued    = "matchmaking.queued"
	EventMatchmakingCancelled = "matchmaking.cancelled"
	EventMatchmakingFound     = "matchmaking.found"
	EventRoomClosed           = "room.closed"
	EventMessageSent          = "message.sent"
	EventMessageReceived      = "message.received"
	EventConnectionPong       = "connection.pong"
	EventError                = "error"
)

// Error codes sent in EventError payloads.
const (
	CodeInvalidEnvelope    = "invalid_envelope"
	CodeUnsupportedVersion = "unsupported_version"
	CodeUnknownEvent       = "unknown_event"
	CodeInvalidPayload     = "invalid_payload"
	CodeRateLimited        = "rate_limited"
	CodeAlreadyInQueue     = "already_in_queue"
	CodeAlreadyInRoom      = "already_in_room"
	CodeRoomNotFound       = "room_not_found"
	CodeNotParticipant     = "not_participant"
	CodeEmptyMessage       = "empty_message"
	CodeMessageTooLong     = "message_too_long"
	CodeInternal           = "internal_error"
)

// Room close reasons as seen by each participant.
const (
	ReasonYouLeft             = "you_left"
	ReasonPartnerLeft         = "partner_left"
	ReasonPartnerDisconnected = "partner_disconnected"
)

type inbound struct {
	Event     string          `json:"event"`
	Version   int             `json:"version"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

type outbound struct {
	Event     string `json:"event"`
	Version   int    `json:"version"`
	RequestID string `json:"request_id,omitempty"`
	Payload   any    `json:"payload"`
}

// Payloads.

type sessionReadyPayload struct {
	SessionID string `json:"session_id"`
}

type matchmakingCancelledPayload struct {
	WasQueued bool `json:"was_queued"`
}

type roomPayload struct {
	RoomID string `json:"room_id"`
}

type roomClosedPayload struct {
	RoomID string `json:"room_id"`
	Reason string `json:"reason"`
}

type messageSendPayload struct {
	RoomID string `json:"room_id"`
	Text   string `json:"text"`
}

type messageSentPayload struct {
	RoomID    string    `json:"room_id"`
	MessageID string    `json:"message_id"`
	SentAt    time.Time `json:"sent_at"`
}

type messageReceivedPayload struct {
	RoomID    string    `json:"room_id"`
	MessageID string    `json:"message_id"`
	Text      string    `json:"text"`
	SentAt    time.Time `json:"sent_at"`
}

type pongPayload struct {
	ServerTime time.Time `json:"server_time"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type emptyPayload struct{}

var errTrailingData = errors.New("unexpected data after JSON value")

// decodeStrict decodes exactly one JSON value, rejecting unknown fields.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errTrailingData
	}
	return nil
}

// decodePayload decodes an event payload; a missing or null payload is
// treated as an empty object.
func decodePayload(raw json.RawMessage, v any) error {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		raw = []byte("{}")
	}
	return decodeStrict(raw, v)
}

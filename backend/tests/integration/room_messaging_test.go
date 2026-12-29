package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/gateway"
	"github.com/Gabriel-Puttin/Sussurium/backend/internal/messaging"
)

type sendPayload struct {
	RoomID string `json:"room_id"`
	Text   string `json:"text"`
}

func TestMessaging_ExchangeBetweenPartners(t *testing.T) {
	srv := startServer(t, nil)
	a, b, roomID := pair(t, srv)

	a.send(gateway.EventMessageSend, "m1", sendPayload{RoomID: roomID, Text: "olá 👋"})
	sent := a.expect(gateway.EventMessageSent)
	if sent.RequestID != "m1" {
		t.Fatalf("message.sent request_id = %q", sent.RequestID)
	}
	var ack struct {
		MessageID string    `json:"message_id"`
		SentAt    time.Time `json:"sent_at"`
	}
	decode(t, sent.Payload, &ack)

	var got struct {
		RoomID    string `json:"room_id"`
		MessageID string `json:"message_id"`
		Text      string `json:"text"`
	}
	decode(t, b.expect(gateway.EventMessageReceived).Payload, &got)
	if got.Text != "olá 👋" || got.RoomID != roomID || got.MessageID != ack.MessageID || ack.SentAt.IsZero() {
		t.Fatalf("received %+v, ack %+v", got, ack)
	}

	b.send(gateway.EventMessageSend, "m2", sendPayload{RoomID: roomID, Text: "oi"})
	b.expect(gateway.EventMessageSent)
	a.expect(gateway.EventMessageReceived)

	// Senders never get their own message echoed as received.
	a.expectNone(100 * time.Millisecond)
	b.expectNone(0)
}

func TestMessaging_NonParticipantCannotSendToRoom(t *testing.T) {
	srv := startServer(t, nil)
	a, b, roomID := pair(t, srv)
	intruder, _, _ := pair(t, srv)

	intruder.send(gateway.EventMessageSend, "x", sendPayload{RoomID: roomID, Text: "hi"})
	intruder.expectError(gateway.CodeNotParticipant)

	intruder.send(gateway.EventMessageSend, "y", sendPayload{RoomID: "does-not-exist", Text: "hi"})
	intruder.expectError(gateway.CodeRoomNotFound)

	a.expectNone(100 * time.Millisecond)
	b.expectNone(0)
}

func TestMessaging_InvalidTextIsRejected(t *testing.T) {
	srv := startServer(t, nil)
	a, b, roomID := pair(t, srv)

	a.send(gateway.EventMessageSend, "e", sendPayload{RoomID: roomID, Text: "   \n\t"})
	a.expectError(gateway.CodeEmptyMessage)

	a.send(gateway.EventMessageSend, "l", sendPayload{RoomID: roomID, Text: strings.Repeat("a", messaging.MaxTextBytes+1)})
	a.expectError(gateway.CodeMessageTooLong)

	b.expectNone(100 * time.Millisecond)
}

func TestRoom_LeaveClosesForBothAndAllowsNewConversation(t *testing.T) {
	srv := startServer(t, nil)
	a, b, roomID := pair(t, srv)

	a.send(gateway.EventRoomLeave, "l", map[string]string{"room_id": roomID})
	a.expectRoomClosed(roomID, gateway.ReasonYouLeft)
	b.expectRoomClosed(roomID, gateway.ReasonPartnerLeft)

	b.send(gateway.EventMessageSend, "m", sendPayload{RoomID: roomID, Text: "still there?"})
	b.expectError(gateway.CodeRoomNotFound)

	a.send(gateway.EventRoomLeave, "l2", map[string]string{"room_id": roomID})
	a.expectError(gateway.CodeRoomNotFound)

	// Back to the start: both can search again and get a new room.
	a.send(gateway.EventMatchmakingFind, "f", nil)
	a.expect(gateway.EventMatchmakingQueued)
	b.send(gateway.EventMatchmakingFind, "f", nil)
	newRoom := a.expectFound()
	if b.expectFound() != newRoom || newRoom == roomID {
		t.Fatalf("expected a new shared room, got %s (old %s)", newRoom, roomID)
	}
}

func TestRoom_PartnerDisconnectClosesRoom(t *testing.T) {
	srv := startServer(t, nil)
	a, b, roomID := pair(t, srv)

	a.close()
	b.expectRoomClosed(roomID, gateway.ReasonPartnerDisconnected)

	b.send(gateway.EventMatchmakingFind, "f", nil)
	b.expect(gateway.EventMatchmakingQueued)
}

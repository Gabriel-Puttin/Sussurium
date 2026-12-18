// Package messaging validates and routes chat messages. In milestone 1
// messages are plaintext and only relayed in memory: nothing is stored.
// From the E2EE milestone on, the payload becomes an encrypted envelope.
package messaging

import (
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/room"
)

// MaxTextBytes is the maximum size of a message text, in UTF-8 bytes.
const MaxTextBytes = 4096

var (
	ErrEmptyText   = errors.New("messaging: empty text")
	ErrTextTooLong = errors.New("messaging: text too long")
	ErrInvalidText = errors.New("messaging: text is not valid UTF-8")
)

type Message struct {
	ID          string
	RoomID      string
	SenderID    string
	RecipientID string
	Text        string
	SentAt      time.Time
}

type Service struct {
	rooms *room.Service
	now   func() time.Time
}

func NewService(rooms *room.Service) *Service {
	return &Service{rooms: rooms, now: time.Now}
}

// Send validates the text, checks that senderID participates in roomID and
// returns the message addressed to the partner. Delivery is up to the caller.
func (s *Service) Send(senderID, roomID, text string) (Message, error) {
	if err := validateText(text); err != nil {
		return Message{}, err
	}

	r, err := s.rooms.Authorize(roomID, senderID)
	if err != nil {
		return Message{}, err
	}

	return Message{
		ID:          rand.Text(),
		RoomID:      r.ID,
		SenderID:    senderID,
		RecipientID: r.Partner(senderID),
		Text:        text,
		SentAt:      s.now().UTC(),
	}, nil
}

func validateText(text string) error {
	switch {
	case len(text) > MaxTextBytes:
		return ErrTextTooLong
	case !utf8.ValidString(text):
		return ErrInvalidText
	case strings.TrimSpace(text) == "":
		return ErrEmptyText
	}
	return nil
}

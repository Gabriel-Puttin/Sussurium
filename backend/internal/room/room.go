// Package room manages 1:1 chat rooms: creation, participants, authorization
// and closing. In milestone 1 state lives only in memory; closed rooms are
// discarded because nothing is persisted yet.
package room

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

// State is the lifecycle state of a room.
type State string

const (
	StateActive State = "active"
	StateClosed State = "closed"
)

// CloseReason explains why a room was closed.
type CloseReason string

const (
	ReasonLeft         CloseReason = "left"
	ReasonDisconnected CloseReason = "disconnected"
)

var (
	ErrSameParticipant = errors.New("room: participant cannot be paired with itself")
	ErrAlreadyInRoom   = errors.New("room: participant already in an active room")
	ErrNotFound        = errors.New("room: not found")
	ErrNotParticipant  = errors.New("room: not a participant")
)

// Room is a snapshot of a 1:1 room. It is returned by value so callers never
// share mutable state with the service.
type Room struct {
	ID           string
	Participants [2]string
	State        State
	CreatedAt    time.Time
}

// Has reports whether sessionID participates in the room.
func (r Room) Has(sessionID string) bool {
	return r.Participants[0] == sessionID || r.Participants[1] == sessionID
}

// Partner returns the other participant. sessionID must be a participant.
func (r Room) Partner(sessionID string) string {
	if r.Participants[0] == sessionID {
		return r.Participants[1]
	}
	return r.Participants[0]
}

// Notifier receives room lifecycle events. It is called while the service
// lock is held, so that participants observe creation strictly before
// closing. Implementations must be fast and must not call back into Service.
type Notifier interface {
	RoomCreated(r Room)
	RoomClosed(r Room, closedBy string, reason CloseReason)
}

// Service is the in-memory room registry. It is safe for concurrent use.
type Service struct {
	mu        sync.Mutex
	rooms     map[string]*Room
	bySession map[string]string // sessionID -> active roomID
	notifier  Notifier
	now       func() time.Time
}

func NewService(n Notifier) *Service {
	return &Service{
		rooms:     make(map[string]*Room),
		bySession: make(map[string]string),
		notifier:  n,
		now:       time.Now,
	}
}

// Create opens an active room for a and b and notifies both.
func (s *Service) Create(a, b string) (Room, error) {
	if a == b {
		return Room{}, ErrSameParticipant
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, busy := s.bySession[a]; busy {
		return Room{}, ErrAlreadyInRoom
	}
	if _, busy := s.bySession[b]; busy {
		return Room{}, ErrAlreadyInRoom
	}

	r := &Room{
		ID:           rand.Text(),
		Participants: [2]string{a, b},
		State:        StateActive,
		CreatedAt:    s.now().UTC(),
	}
	s.rooms[r.ID] = r
	s.bySession[a] = r.ID
	s.bySession[b] = r.ID

	s.notifier.RoomCreated(*r)
	return *r, nil
}

// ActiveRoomOf returns the active room of sessionID, if any.
func (s *Service) ActiveRoomOf(sessionID string) (Room, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, ok := s.bySession[sessionID]
	if !ok {
		return Room{}, false
	}
	return *s.rooms[id], true
}

// Authorize returns the room if it exists, is active and sessionID is one of
// its participants.
func (s *Service) Authorize(roomID, sessionID string) (Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.rooms[roomID]
	if !ok {
		return Room{}, ErrNotFound
	}
	if !r.Has(sessionID) {
		return Room{}, ErrNotParticipant
	}
	return *r, nil
}

// Close closes roomID on behalf of sessionID and notifies both participants.
func (s *Service) Close(roomID, sessionID string, reason CloseReason) (Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.rooms[roomID]
	if !ok {
		return Room{}, ErrNotFound
	}
	if !r.Has(sessionID) {
		return Room{}, ErrNotParticipant
	}
	return s.closeLocked(r, sessionID, reason), nil
}

// CloseActiveOf closes the active room of sessionID, if any. Used when a
// connection goes away.
func (s *Service) CloseActiveOf(sessionID string, reason CloseReason) (Room, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, ok := s.bySession[sessionID]
	if !ok {
		return Room{}, false
	}
	return s.closeLocked(s.rooms[id], sessionID, reason), true
}

func (s *Service) closeLocked(r *Room, closedBy string, reason CloseReason) Room {
	delete(s.rooms, r.ID)
	delete(s.bySession, r.Participants[0])
	delete(s.bySession, r.Participants[1])
	r.State = StateClosed

	s.notifier.RoomClosed(*r, closedBy, reason)
	return *r
}

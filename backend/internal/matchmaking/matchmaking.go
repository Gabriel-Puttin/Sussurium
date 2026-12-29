// Package matchmaking implements the random 1:1 pairing queue. In milestone 1
// the queue is in memory; pairing is atomic because the whole
// check-pick-create sequence runs under a single lock.
// modificar e verificar a segurança do matchmaking
package matchmaking

import (
	"errors"
	"math/rand/v2"
	"sync"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/room"
)

var ErrAlreadyQueued = errors.New("matchmaking: already in queue")

// Result of a Find call. When Matched is false the caller was queued.
type Result struct {
	Matched bool
	Room    room.Room
}

// Service is safe for concurrent use.
type Service struct {
	mu     sync.Mutex
	queue  []string
	queued map[string]struct{}
	rooms  *room.Service
}

func NewService(rooms *room.Service) *Service {
	return &Service{
		queued: make(map[string]struct{}),
		rooms:  rooms,
	}
}

// Find pairs sessionID with a random waiting session, or queues it if nobody
// is waiting. A session cannot be queued twice nor search while in a room.
//
// onQueued, if not nil, runs under the service lock right after the session
// is queued, so a "queued" notification is always delivered before any
// "found" produced by a later Find. It must be fast and must not call back
// into the service.
func (s *Service) Find(sessionID string, onQueued func()) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.queued[sessionID]; ok {
		return Result{}, ErrAlreadyQueued
	}
	if _, busy := s.rooms.ActiveRoomOf(sessionID); busy {
		return Result{}, room.ErrAlreadyInRoom
	}

	if len(s.queue) == 0 {
		s.queue = append(s.queue, sessionID)
		s.queued[sessionID] = struct{}{}
		if onQueued != nil {
			onQueued()
		}
		return Result{}, nil
	}

	// sessionID is not in the queue (checked above), so the partner can never
	// be the caller itself.
	i := rand.IntN(len(s.queue))
	partner := s.queue[i]

	r, err := s.rooms.Create(partner, sessionID)
	if err != nil {
		return Result{}, err
	}
	s.removeAt(i)
	return Result{Matched: true, Room: r}, nil
}

// Cancel removes sessionID from the queue. It is idempotent and reports
// whether the session was actually queued.
func (s *Service) Cancel(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.queued[sessionID]; !ok {
		return false
	}
	for i, id := range s.queue {
		if id == sessionID {
			s.removeAt(i)
			break
		}
	}
	return true
}

func (s *Service) removeAt(i int) {
	delete(s.queued, s.queue[i])
	last := len(s.queue) - 1
	s.queue[i] = s.queue[last]
	s.queue[last] = ""
	s.queue = s.queue[:last]
}

package matchmaking

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/room"
)

type nopNotifier struct{}

func (nopNotifier) RoomCreated(room.Room)                          {}
func (nopNotifier) RoomClosed(room.Room, string, room.CloseReason) {}

func newService() (*Service, *room.Service) {
	rooms := room.NewService(nopNotifier{})
	return NewService(rooms), rooms
}

func TestFindQueuesThenMatches(t *testing.T) {
	s, _ := newService()

	res, err := s.Find("a", nil)
	if err != nil || res.Matched {
		t.Fatalf("first Find = %+v, %v; want queued", res, err)
	}
	res, err = s.Find("b", nil)
	if err != nil || !res.Matched {
		t.Fatalf("second Find = %+v, %v; want matched", res, err)
	}
	if !res.Room.Has("a") || !res.Room.Has("b") {
		t.Fatalf("room participants = %v", res.Room.Participants)
	}
	if len(s.queue) != 0 || len(s.queued) != 0 {
		t.Fatalf("queue not empty after match: %v", s.queue)
	}
}

func TestFindRejectsDuplicateAndBusy(t *testing.T) {
	s, _ := newService()
	_, _ = s.Find("a", nil)
	if _, err := s.Find("a", nil); !errors.Is(err, ErrAlreadyQueued) {
		t.Fatalf("duplicate Find err = %v", err)
	}
	_, _ = s.Find("b", nil) // matches a
	if _, err := s.Find("a", nil); !errors.Is(err, room.ErrAlreadyInRoom) {
		t.Fatalf("Find while in room err = %v", err)
	}
}

func TestCancelIsIdempotent(t *testing.T) {
	s, _ := newService()
	_, _ = s.Find("a", nil)
	if !s.Cancel("a") {
		t.Fatal("first Cancel should report queued")
	}
	if s.Cancel("a") {
		t.Fatal("second Cancel should be a no-op")
	}
	if res, _ := s.Find("b", nil); res.Matched {
		t.Fatal("b matched with a cancelled session")
	}
}

func TestConcurrentFindPairsEachSessionOnce(t *testing.T) {
	s, rooms := newService()
	const n = 1000

	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			if _, err := s.Find(fmt.Sprintf("s%d", i), nil); err != nil {
				t.Errorf("Find: %v", err)
			}
		})
	}
	wg.Wait()

	seen := map[string]string{}
	for i := range n {
		id := fmt.Sprintf("s%d", i)
		r, ok := rooms.ActiveRoomOf(id)
		if !ok {
			t.Fatalf("%s not in a room (queue=%v)", id, s.queue)
		}
		if r.Participants[0] == r.Participants[1] {
			t.Fatalf("self pairing in room %s", r.ID)
		}
		seen[id] = r.ID
	}
	perRoom := map[string]int{}
	for _, rid := range seen {
		perRoom[rid]++
	}
	for rid, c := range perRoom {
		if c != 2 {
			t.Fatalf("room %s has %d sessions", rid, c)
		}
	}
}

package room

import (
	"errors"
	"testing"
)

type recorder struct {
	created []Room
	closed  []string // "roomID:closedBy:reason"
}

func (r *recorder) RoomCreated(rm Room) { r.created = append(r.created, rm) }
func (r *recorder) RoomClosed(rm Room, by string, reason CloseReason) {
	r.closed = append(r.closed, rm.ID+":"+by+":"+string(reason))
}

func TestCreateRules(t *testing.T) {
	rec := &recorder{}
	s := NewService(rec)

	if _, err := s.Create("a", "a"); !errors.Is(err, ErrSameParticipant) {
		t.Fatalf("self room err = %v", err)
	}
	r, err := s.Create("a", "b")
	if err != nil {
		t.Fatal(err)
	}
	if r.State != StateActive || len(rec.created) != 1 {
		t.Fatalf("room = %+v, notifications = %d", r, len(rec.created))
	}
	if _, err := s.Create("b", "c"); !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("second room err = %v", err)
	}
}

func TestAuthorizeAndClose(t *testing.T) {
	rec := &recorder{}
	s := NewService(rec)
	r, _ := s.Create("a", "b")

	if _, err := s.Authorize(r.ID, "c"); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("outsider authorize err = %v", err)
	}
	if _, err := s.Close(r.ID, "c", ReasonLeft); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("outsider close err = %v", err)
	}
	closed, err := s.Close(r.ID, "a", ReasonLeft)
	if err != nil || closed.State != StateClosed {
		t.Fatalf("close = %+v, %v", closed, err)
	}
	if want := r.ID + ":a:left"; len(rec.closed) != 1 || rec.closed[0] != want {
		t.Fatalf("closed notifications = %v", rec.closed)
	}
	if _, err := s.Authorize(r.ID, "b"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("authorize after close err = %v", err)
	}
	if _, ok := s.CloseActiveOf("b", ReasonDisconnected); ok {
		t.Fatal("b should no longer have an active room")
	}
	if _, err := s.Create("a", "b"); err != nil {
		t.Fatalf("re-pairing after close: %v", err)
	}
}

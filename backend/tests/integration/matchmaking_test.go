package integration

import (
	"sync"
	"testing"
	"time"

	"github.com/Gabriel-Puttin/Sussurium/backend/internal/gateway"
)

func TestMatchmaking_TwoClientsArePaired(t *testing.T) {
	srv := startServer(t, nil)
	a, b, roomID := pair(t, srv)

	if a.sessionID == b.sessionID {
		t.Fatal("distinct connections got the same session id")
	}
	if roomID == "" {
		t.Fatal("empty room id")
	}
}

func TestMatchmaking_ConcurrentSearchPairsEachClientExactlyOnce(t *testing.T) {
	srv := startServer(t, nil)
	const n = 40

	clients := make([]*testClient, n)
	for i := range clients {
		clients[i] = dial(t, srv)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Go(func() {
			<-start
			c.send(gateway.EventMatchmakingFind, "f", nil)
		})
	}
	close(start)
	wg.Wait()

	members := map[string][]string{}
	for _, c := range clients {
		f := c.next()
		if f.Event == gateway.EventMatchmakingQueued {
			f = c.next()
		}
		if f.Event != gateway.EventMatchmakingFound {
			t.Fatalf("got %q, want matchmaking.found", f.Event)
		}
		var p struct {
			RoomID string `json:"room_id"`
		}
		decode(t, f.Payload, &p)
		members[p.RoomID] = append(members[p.RoomID], c.sessionID)
	}

	if len(members) != n/2 {
		t.Fatalf("got %d rooms, want %d", len(members), n/2)
	}
	for roomID, ids := range members {
		if len(ids) != 2 || ids[0] == ids[1] {
			t.Fatalf("room %s has members %v", roomID, ids)
		}
	}
	// Nobody may receive a second match.
	for _, c := range clients {
		c.expectNone(0)
	}
}

func TestMatchmaking_DuplicateSearchAndSearchWhileInRoomAreRejected(t *testing.T) {
	srv := startServer(t, nil)

	solo := dial(t, srv)
	solo.send(gateway.EventMatchmakingFind, "1", nil)
	solo.expect(gateway.EventMatchmakingQueued)
	solo.send(gateway.EventMatchmakingFind, "2", nil)
	if f := solo.expectError(gateway.CodeAlreadyInQueue); f.RequestID != "2" {
		t.Fatalf("error request_id = %q", f.RequestID)
	}

	other := dial(t, srv)
	other.send(gateway.EventMatchmakingFind, "3", nil)
	solo.expectFound()
	other.expectFound()

	other.send(gateway.EventMatchmakingFind, "4", nil)
	other.expectError(gateway.CodeAlreadyInRoom)
}

func TestMatchmaking_CancelIsIdempotentAndRemovesFromQueue(t *testing.T) {
	srv := startServer(t, nil)
	a := dial(t, srv)

	cancelled := func(want bool) {
		t.Helper()
		f := a.expect(gateway.EventMatchmakingCancelled)
		var p struct {
			WasQueued bool `json:"was_queued"`
		}
		decode(t, f.Payload, &p)
		if p.WasQueued != want {
			t.Fatalf("was_queued = %v, want %v", p.WasQueued, want)
		}
	}

	a.send(gateway.EventMatchmakingCancel, "c0", nil)
	cancelled(false)

	a.send(gateway.EventMatchmakingFind, "f", nil)
	a.expect(gateway.EventMatchmakingQueued)
	a.send(gateway.EventMatchmakingCancel, "c1", nil)
	cancelled(true)
	a.send(gateway.EventMatchmakingCancel, "c2", nil)
	cancelled(false)

	// The cancelled client must not be matched.
	b := dial(t, srv)
	b.send(gateway.EventMatchmakingFind, "f", nil)
	b.expect(gateway.EventMatchmakingQueued)
	a.expectNone(100 * time.Millisecond)
}

func TestMatchmaking_DisconnectedClientIsNeverALivePartner(t *testing.T) {
	srv := startServer(t, nil)

	ghost := dial(t, srv)
	ghost.send(gateway.EventMatchmakingFind, "f", nil)
	ghost.expect(gateway.EventMatchmakingQueued)
	ghost.close()

	// Depending on timing b either finds an empty queue, or is paired with
	// the ghost and immediately told the partner disconnected.
	b := dial(t, srv)
	b.send(gateway.EventMatchmakingFind, "f", nil)
	if f := b.next(); f.Event == gateway.EventMatchmakingFound {
		var p struct {
			RoomID string `json:"room_id"`
		}
		decode(t, f.Payload, &p)
		b.expectRoomClosed(p.RoomID, gateway.ReasonPartnerDisconnected)
		b.send(gateway.EventMatchmakingFind, "f2", nil)
		b.expect(gateway.EventMatchmakingQueued)
	} else if f.Event != gateway.EventMatchmakingQueued {
		t.Fatalf("unexpected event %q", f.Event)
	}

	c := dial(t, srv)
	c.send(gateway.EventMatchmakingFind, "f", nil)
	if b.expectFound() != c.expectFound() {
		t.Fatal("b and c should share a room")
	}
}

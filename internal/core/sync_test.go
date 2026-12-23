package core

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// syncedServers are two devices on one database, with the events each sees.
func syncedServers(t *testing.T) (servers [2]*Service, events [2]chan Event, address string) {
	t.Helper()
	address = pgtest.NewDatabase(t)
	for i := range servers {
		db, err := store.Open(context.Background(), address)
		if err != nil {
			t.Fatal(err)
		}
		s, c := New(db), make(chan Event, 100)
		s.OnChange(func(e Event) { c <- e })
		stop := s.Sync(slog.New(slog.DiscardHandler))
		t.Cleanup(func() { stop(); db.Close() })
		servers[i], events[i] = s, c
		if e := nextEvent(t, c); e.Type != EventListChanged {
			t.Fatalf("on connecting: %+v", e)
		}
	}
	return servers, events, address
}

func nextEvent(t *testing.T, c <-chan Event) Event {
	t.Helper()
	select {
	case e := <-c:
		return e
	case <-time.After(10 * time.Second):
		t.Fatal("no event within 10s")
		panic("unreachable")
	}
}

func TestSync(t *testing.T) {
	ctx := context.Background()
	s, ev, address := syncedServers(t)

	it := mustCreate(t, s[0], CreateInput{Title: "Shared", Summary: "Seen on both.", Author: claude})
	if _, err := s[0].AddProgress(ctx, " "+it.ID, "", "", claude); err == nil {
		t.Fatal("empty step accepted")
	}
	if _, err := s[0].Update(ctx, it.ID, UpdateInput{Title: new(string), Author: claude}); err == nil {
		t.Fatal("empty title accepted")
	}
	long := Author{Type: AuthorAgent, Name: strings.Repeat("é", 5000)}
	if _, err := s[1].AddProgress(ctx, it.ID, "tested", "", long); err != nil {
		t.Fatalf("a long name failed the write: %v", err)
	}
	if err := s[0].Delete(ctx, it.ID, claude); err != nil {
		t.Fatal(err)
	}
	if _, err := s[1].CreateProject(ctx, "Last", ""); err != nil {
		t.Fatal(err)
	}

	// Each device sees each change exactly once, and failed ones never. Its
	// own arrive at once, so the order may differ between the two.
	for i, c := range ev {
		seen := map[EventType]int{}
		for range 4 {
			e := nextEvent(t, c)
			seen[e.Type]++
			if e.Type != EventProjectCreated && e.ItemID != it.ID {
				t.Errorf("device %d: %+v", i, e)
			}
			if e.Type == EventItemCreated && e.Author != claude {
				t.Errorf("device %d: author %+v", i, e.Author)
			}
		}
		if len(seen) != 4 {
			t.Errorf("device %d saw %v", i, seen)
		}
	}

	// `todo copy` writes from a process of its own.
	src := newTestService(t)
	mustCreate(t, src, CreateInput{Title: "Copied", Summary: "From elsewhere.", Author: claude})
	dst, err := store.Open(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if _, err := CopyList(ctx, src.db, dst, true); err != nil { // tells nobody
		t.Fatal(err)
	}
	if _, err := CopyList(ctx, src.db, dst, false); err != nil {
		t.Fatal(err)
	}
	for i, c := range ev {
		if e := nextEvent(t, c); e.Type != EventListChanged {
			t.Errorf("device %d after a copy: %+v", i, e)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if len(ev[0])+len(ev[1]) != 0 {
		t.Errorf("extra events: %d and %d", len(ev[0]), len(ev[1]))
	}
}

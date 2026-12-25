package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// notice is what servers sharing a database tell each other after a write.
type notice struct {
	From  string `json:"from,omitempty"` // the server that wrote; see Service.origin
	Event Event  `json:"event"`
}

// Sync exchanges change events with the other servers on this database (the
// user's other devices), so that their live views refresh too. Call it
// before the Service is used, and stop before closing the database.
func (s *Service) Sync(log *slog.Logger) (stop func()) {
	if s.origin == "" {
		s.origin = rand.Text()
	}
	tell, stopTelling := s.publish, func() {}
	if s.copy != nil {
		tell, stopTelling = s.tellWhenHere()
	}
	stopListening := s.db.Listen(log,
		// Changes made while nobody listened are only found by looking.
		func() { tell(s.event(EventListChanged, "", Author{})) },
		func(text string) {
			var n notice
			if err := json.Unmarshal([]byte(text), &n); err != nil || n.Event.Type == "" {
				// From a newer version, perhaps: something did change.
				n = notice{Event: s.event(EventListChanged, "", Author{})}
			}
			if n.From != s.origin { // our own were published already
				tell(n.Event)
			}
		})
	return func() {
		stopListening()
		stopTelling()
	}
}

// tellWhenHere returns a publish for changes by other devices. It waits, in
// the background, until the copy on this computer has them: whoever is told
// reads there. If the copy can't get them now, it tells everyone itself
// when it can (Copy.OnChange).
func (s *Service) tellWhenHere() (tell func(Event), stop func()) {
	var mu sync.Mutex
	var waiting []Event
	wake := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			}
			mu.Lock()
			events := waiting
			waiting = nil
			mu.Unlock()
			changed, err := s.copy.CatchUp(ctx)
			if err == nil || errors.Is(err, ErrCopyNotComplete) {
				s.publishAll(events, changed)
			}
		}
	}()
	return func(e Event) {
			mu.Lock()
			if !slices.ContainsFunc(waiting, func(w Event) bool {
				return w.Type == e.Type && w.ItemID == e.ItemID && w.QuestionID == e.QuestionID
			}) {
				waiting = append(waiting, e)
			}
			mu.Unlock()
			select {
			case wake <- struct{}{}:
			default:
			}
		}, func() {
			cancel()
			<-done
		}
}

// publishAll publishes events, and one more if something changed that none
// of them is about.
func (s *Service) publishAll(events []Event, changed []string) {
	about := map[string]bool{}
	all := false
	for _, e := range events {
		about[e.ItemID] = true
		all = all || e.Type == EventListChanged
		s.publish(e)
	}
	if !all && slices.ContainsFunc(changed, func(id string) bool { return !about[id] }) {
		s.publish(s.event(EventListChanged, "", Author{}))
	}
}

// changeItem is change for one that is about one item only.
func (s *Service) changeItem(ctx context.Context, do, id string, a Author, args any, fn func(tx querier, op *Op) error) (querier, *Op, error) {
	return s.change(ctx, do, id, a, args, func(tx querier, op *Op) ([]Event, error) {
		if err := fn(tx, op); err != nil {
			return nil, err
		}
		return []Event{s.event(EventItemUpdated, id, a)}, nil
	})
}

func (s *Service) changeProject(ctx context.Context, args projectArgs, fn func(tx querier, op *Op) error) (querier, *Op, error) {
	return s.change(ctx, "project", "", Author{}, args, func(tx querier, op *Op) ([]Event, error) {
		if err := fn(tx, op); err != nil {
			return nil, err
		}
		return []Event{s.event(EventProjectCreated, "", Author{})}, nil
	})
}

// send makes a change from the queue in the online list. tx is there.
func (s *Service) send(ctx context.Context, tx querier, op *Op) error {
	events, err := Replay(ctx, tx, op)
	if err != nil {
		return err
	}
	return s.tellOthers(ctx, tx, events)
}

func (s *Service) tellOthers(ctx context.Context, tx querier, events []Event) error {
	if s.origin == "" {
		return nil
	}
	for _, e := range events {
		if err := notify(ctx, tx, notice{From: s.origin, Event: e}); err != nil {
			return err
		}
	}
	return nil
}

// saveOnline runs fn in a transaction of the list itself and tells everyone
// about it: this server's listeners and, with Sync, the other servers. The
// result can be read from what it returns.
func (s *Service) saveOnline(ctx context.Context, fn func(tx querier) ([]Event, error)) (querier, error) {
	var events []Event
	var err error
	for try := 0; ; try++ {
		err = s.db.Write(ctx, func(tx querier) error {
			var err error
			if events, err = fn(tx); err != nil {
				return err
			}
			return s.tellOthers(ctx, tx, events)
		})
		// Another change got in between: both waited for each other, or it
		// deleted what this one links to. Nothing was saved, and the next
		// time it is there to see.
		if err == nil || !store.IsCollision(err) || try == 4 || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	from := s.db.Reader()
	var changed []string
	if s.copy != nil {
		wait, cancel := context.WithTimeout(ctx, copyWait)
		defer cancel()
		// It is saved. If the copy can't get it now, the result is read from
		// the online list, and the copy gets it later.
		if changed, err = s.copy.CatchUp(wait); err == nil {
			if r := s.copy.Reader(); r != nil {
				from = r
			}
		}
	}
	s.publishAll(events, changed)
	return from, nil
}

// copyWait is how long a save waits for the copy on this computer.
const copyWait = 10 * time.Second

func notify(ctx context.Context, tx querier, n notice) error {
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	if len(b) > store.MaxNotice {
		// Only names can be that long. Never fail a write for them.
		n.Event.Author = Author{Type: n.Event.Author.Type}
		if b, err = json.Marshal(n); err != nil {
			return err
		}
	}
	return store.Notify(ctx, tx, string(b))
}

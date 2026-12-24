package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"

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
	s.origin = rand.Text()
	return s.db.Listen(log,
		// Changes made while nobody listened are only found by looking.
		func() { s.publish(s.event(EventListChanged, "", Author{})) },
		func(text string) {
			var n notice
			if err := json.Unmarshal([]byte(text), &n); err != nil || n.Event.Type == "" {
				// From a newer version, perhaps: something did change.
				n = notice{Event: s.event(EventListChanged, "", Author{})}
			}
			if n.From != s.origin { // our own were published already
				s.publish(n.Event)
			}
		})
}

// save runs fn in a transaction and tells everyone about it: this server's
// listeners and, with Sync, the other servers. fn may still set *id.
func (s *Service) save(ctx context.Context, t EventType, id *string, a Author, fn func(tx querier) error) error {
	return s.saveEvents(ctx, func(tx querier) ([]Event, error) {
		if err := fn(tx); err != nil {
			return nil, err
		}
		return []Event{s.event(t, *id, a)}, nil
	})
}

// saveEvents is save for a write that fn describes itself, with one event
// or several: a link changes two items.
func (s *Service) saveEvents(ctx context.Context, fn func(tx querier) ([]Event, error)) error {
	var events []Event
	err := s.db.Write(ctx, func(tx querier) error {
		var err error
		if events, err = fn(tx); err != nil {
			return err
		}
		if s.origin == "" {
			return nil
		}
		for _, e := range events {
			if err := notify(ctx, tx, notice{From: s.origin, Event: e}); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, e := range events {
			s.publish(e)
		}
	}
	return err
}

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

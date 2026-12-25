package core

import (
	"context"
	"errors"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// oldCopy is a copy that can't get the newest changes.
type oldCopy struct{ db *store.DB }

func (c oldCopy) Reader() store.Querier                     { return c.db.Reader() }
func (c oldCopy) CatchUp(context.Context) ([]string, error) { return nil, errors.New("no connection") }
func (c oldCopy) Save(context.Context, func(store.Querier) (*Op, error)) error {
	return ErrCopyNotComplete
}
func (c oldCopy) Sent(context.Context, string) bool                           { return false }
func (c oldCopy) Use(func(), func(context.Context, store.Querier, *Op) error) {}

// A change that was saved is never reported as failed or shown as it was
// before only because the copy doesn't have it yet: an agent would do it
// again.
func TestSavedButNotInTheCopyYet(t *testing.T) {
	ctx := context.Background()
	var dbs [2]*store.DB
	for i := range dbs {
		db, err := store.Open(ctx, pgtest.NewDatabase(t))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		dbs[i] = db
	}
	s := NewWithCopy(dbs[0], oldCopy{dbs[1]})
	var events []Event
	s.OnChange(func(e Event) { events = append(events, e) })

	first, err := s.Create(ctx, CreateInput{Title: "Rotate the signing keys", Summary: "They are old.", Context: "C", Author: claude})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Create(ctx, CreateInput{Title: "Rotate the signing keys", Summary: "They are old.", Author: claude})
	if err != nil || len(second.Similar) != 1 {
		t.Fatalf("similar: %+v, %v", second, err)
	}
	id := first.Item.ID
	if it, err := s.Pull(ctx, id, claude); err != nil || it.Item.Status != StatusInProgress || *it.Item.Context != "C" {
		t.Errorf("pull: %+v, %v", it, err)
	}
	if it, err := s.UpdateContext(ctx, id, "D", ContextReplace, nil, claude); err != nil || it.ContextVersion != 2 {
		t.Errorf("context: %+v, %v", it, err)
	}
	q, err := s.Ask(ctx, id, "Which?", claude)
	if err != nil || q.Question != "Which?" {
		t.Fatalf("ask: %+v, %v", q, err)
	}
	if q, err = s.Answer(ctx, q.ID, "This.", claude); err != nil || q.Answer != "This." {
		t.Errorf("answer: %+v, %v", q, err)
	}
	if it, err := s.Complete(ctx, id, "Done", claude); err != nil || it.Status != StatusDone {
		t.Errorf("complete: %+v, %v", it, err)
	}
	if len(events) < 7 {
		t.Errorf("%d events", len(events))
	}
	if l, err := s.List(ctx, ListFilter{}); err != nil || len(l.Items) != 0 {
		t.Errorf("reading doesn't use the copy: %+v, %v", l, err)
	}
}

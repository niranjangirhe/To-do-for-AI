package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Op is one change, written down so that it can be made again: it is made
// in the copy on this computer first, and later, by the same function, in
// the online list. By then another device may have changed the same thing.
// The rules for that are in the functions, wherever they look at replay.
//
// Ops wait in a queue on disk (internal/replica), perhaps for a newer
// version of the app: fields may be added, not renamed.
type Op struct {
	ID     string          `json:"id"`
	Do     string          `json:"do"`               // see Replay
	Target string          `json:"target,omitempty"` // the item or question it is about
	Args   json.RawMessage `json:"args,omitempty"`
	Author Author          `json:"author"`
	At     time.Time       `json:"at"`

	// What it met and made on this computer.
	Item    string   `json:"item,omitempty"`    // the item it changed
	New     []string `json:"new,omitempty"`     // the id of the item or question it made
	Project *Project `json:"project,omitempty"` // that it put the item in, or made
	Closed  bool     `json:"closed,omitempty"`  // the item was finished then
	Base    string   `json:"base,omitempty"`    // hashOf the context that it replaced

	// Keys are the ids of all items and projects it may have changed.
	Keys []string `json:"keys"`

	replay bool // made before, somewhere else
	inCopy bool // made in the copy on this computer
	used   int  // of New
}

// ErrIDTaken means that another device gave the same id to something else.
type ErrIDTaken struct{ ID string }

func (e *ErrIDTaken) Error() string { return "the id " + e.ID + " is taken by something else" }

// Rename gives something that op made, or is about, another id.
func (op *Op) Rename(old, id string) {
	swap := func(v string) string {
		if v == old {
			return id
		}
		return v
	}
	op.Target, op.Item = swap(op.Target), swap(op.Item)
	for i := range op.New {
		op.New[i] = swap(op.New[i])
	}
	for i := range op.Keys {
		op.Keys[i] = swap(op.Keys[i])
	}
	op.Args = bytes.ReplaceAll(op.Args, []byte(`"`+old+`"`), []byte(`"`+id+`"`))
}

// NewIDLike returns a new id of the same kind.
func NewIDLike(id string) string {
	prefix, _, _ := strings.Cut(id, "_")
	return newID(prefix, 6)
}

// newID returns an id for something op makes. taken counts the rows with an
// id; made says whether the one there is what op made before.
func (op *Op) newID(ctx context.Context, tx querier, prefix, taken, made string) (id string, already bool, err error) {
	if op.replay && op.used < len(op.New) {
		id = op.New[op.used]
		op.used++
		var n int
		if err := tx.QueryRowContext(ctx, taken, id).Scan(&n); err != nil || n == 0 {
			return id, false, err
		}
		if err := tx.QueryRowContext(ctx, made, id, dbTime(op.At)).Scan(&n); err != nil {
			return "", false, err
		}
		if n == 0 {
			return "", false, &ErrIDTaken{id}
		}
		return id, true, nil
	}
	for range 5 {
		id := newID(prefix, 6)
		var n int
		if err := tx.QueryRowContext(ctx, taken, id).Scan(&n); err != nil {
			return "", false, err
		}
		if n == 0 {
			op.New = append(op.New, id)
			op.used++
			return id, false, nil
		}
	}
	return "", false, invalid("", "could not generate a unique id; retry")
}

// meets notes the item that op is about to change.
func (op *Op) meets(it *Item) {
	op.Item = it.ID
	if !op.replay {
		op.Closed = it.Status.Closed()
	}
}

// stamp is the time to put on an item: a change that arrives late doesn't
// make it look older.
func (op *Op) stamp(it *Item) time.Time {
	if op.replay && it.UpdatedAt.After(op.At) {
		return it.UpdatedAt
	}
	return op.At
}

// stepSynced is the progress step that tells what became of a change that
// met another device's.
const stepSynced = "synced"

func (s *Service) noteSynced(ctx context.Context, tx querier, itemID string, op *Op, note string) error {
	return s.addProgressTx(ctx, tx, itemID, op.At, op.Author, stepSynced, note)
}

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// change makes a change: fn does it in a transaction and says what happened.
// args, with target and the author, are what Replay needs to make it again.
//
// With a copy on this computer it is made there, and goes into the queue in
// the same transaction. Otherwise, or as long as the copy isn't complete, it
// is made in the list itself. The result can be read from what it returns.
// again makes fn start from the same op each time, as it may be called more
// than once.
func again(op *Op, fn func(tx querier, op *Op) ([]Event, error)) func(tx querier) ([]Event, error) {
	first := *op
	return func(tx querier) ([]Event, error) {
		*op = first
		return fn(tx, op)
	}
}

func (s *Service) change(ctx context.Context, do, target string, a Author, args any, fn func(tx querier, op *Op) ([]Event, error)) (querier, *Op, error) {
	if s.replay != nil {
		events, err := fn(s.replay.tx, s.replay.op)
		if err != nil {
			return nil, nil, err
		}
		s.replay.events = events
		return nil, nil, errReplayed
	}
	op := &Op{ID: rand.Text(), Do: do, Target: strings.TrimSpace(target), Author: a, At: dbTime(s.now())}
	if s.copy == nil {
		from, err := s.saveOnline(ctx, again(op, fn))
		return from, op, err
	}
	var err error
	if op.Args, err = json.Marshal(args); err != nil {
		return nil, nil, err
	}
	var events []Event
	op.inCopy = true
	err = s.copy.Save(ctx, func(tx querier) (*Op, error) {
		if events, err = fn(tx, op); err != nil {
			return nil, err
		}
		for _, e := range events {
			op.addKey(e.ItemID)
		}
		op.addKey(op.Item)
		if op.Project != nil {
			op.addKey(op.Project.ID)
		}
		return op, nil
	})
	if errors.Is(err, ErrCopyNotComplete) {
		op.inCopy = false
		from, err := s.saveOnline(ctx, again(op, fn))
		return from, op, err
	}
	if err != nil {
		return nil, nil, err
	}
	for _, e := range events {
		s.publish(e)
	}
	return s.reader(), op, nil
}

func (op *Op) addKey(id string) {
	if id != "" && !slices.Contains(op.Keys, id) {
		op.Keys = append(op.Keys, id)
	}
}

// replaying is the one change that a Service made by Replay is for.
type replaying struct {
	tx     querier
	op     *Op
	events []Event
}

// errReplayed ends a function after the change itself: nobody waits for
// the result.
var errReplayed = errors.New("replayed")

// Arguments of the functions that take more than an id and an author. The
// others have a struct of their own.
type (
	contextArgs struct {
		Body    string
		Mode    ContextMode
		Summary *string
	}
	progressArgs struct{ Step, Note string }
	projectArgs  struct{ Name, Remote string }
)

// Replay makes a change again, in tx. Errors besides those of the database:
// ErrNotFound if what it is about was deleted, *ErrIDTaken, and
// *ValidationError if it can't be made any more.
func Replay(ctx context.Context, tx querier, op *Op) ([]Event, error) {
	again := *op
	again.replay, again.used = true, 0
	r := &replaying{tx: tx, op: &again}
	s := &Service{now: func() time.Time { return op.At }, replay: r}

	var err error
	args := func(v any) bool {
		err = json.Unmarshal(op.Args, v)
		return err == nil
	}
	a := op.Author
	switch op.Do {
	case "create":
		if in := (CreateInput{}); args(&in) {
			_, err = s.Create(ctx, in)
		}
	case "update":
		if in := (UpdateInput{}); args(&in) {
			_, err = s.Update(ctx, op.Target, in)
		}
	case "context":
		if in := (contextArgs{}); args(&in) {
			_, err = s.UpdateContext(ctx, op.Target, in.Body, in.Mode, in.Summary, a)
		}
	case "progress":
		if in := (progressArgs{}); args(&in) {
			_, err = s.AddProgress(ctx, op.Target, in.Step, in.Note, a)
		}
	case "pull":
		_, err = s.Pull(ctx, op.Target, a)
	case "complete":
		if in := (progressArgs{}); args(&in) {
			_, err = s.Complete(ctx, op.Target, in.Note, a)
		}
	case "convert":
		if to := Kind(""); args(&to) {
			_, err = s.Convert(ctx, op.Target, to, a)
		}
	case "delete":
		err = s.Delete(ctx, op.Target, a)
	case "ask":
		if in := ""; args(&in) {
			_, err = s.Ask(ctx, op.Target, in, a)
		}
	case "answer":
		if in := ""; args(&in) {
			_, err = s.Answer(ctx, op.Target, in, a)
		}
	case "withdraw":
		_, err = s.Withdraw(ctx, op.Target, a)
	case "restore":
		_, err = s.Restore(ctx, op.Args, a, nil)
	case "project":
		if in := (projectArgs{}); args(&in) {
			_, err = s.CreateProject(ctx, in.Name, in.Remote)
		}
	default:
		err = invalid("", "this version doesn't know the change %q", op.Do)
	}
	if !errors.Is(err, errReplayed) {
		if err == nil {
			err = fmt.Errorf("the change %q did nothing", op.Do)
		}
		return nil, err
	}
	return r.events, nil
}

// fitStatus is st for an item that was turned into another kind meanwhile.
func fitStatus(k Kind, st Status) Status {
	if slices.Contains(statusesByKind[k], st) {
		return st
	}
	switch {
	case st == StatusPickedUp:
		return StatusInProgress
	case st == StatusInProgress:
		return StatusPickedUp
	}
	return StatusOpen // blocked
}

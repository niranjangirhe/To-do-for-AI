package replica

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// The queue holds the changes made here, until they are seen in the online
// list. It is written in the same transaction as the change in the copy, so
// neither is ever there without the other.
//
// A change is sent in one transaction together with its id, which is kept
// there (applied_ops). So one that is sent again, because the answer to the
// first time got lost, isn't made twice.

// madeHere is the first number of steps that aren't online yet. JavaScript
// can still count that far.
const madeHere = `4503599627370496`

const queueTables = `
			CREATE TABLE IF NOT EXISTS todo_replica.outbox (
			    seq  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			    id   text NOT NULL UNIQUE,
			    op   text NOT NULL,                  -- core.Op as JSON
			    sent boolean NOT NULL DEFAULT false  -- it is online, but wasn't fetched yet
			);
			-- Changes that can't be made online any more. The user decides.
			CREATE TABLE IF NOT EXISTS todo_replica.aside (
			    id      text PRIMARY KEY,
			    seq     bigint NOT NULL,
			    op      text NOT NULL,
			    reason  text NOT NULL,          -- deleted, too_long or refused
			    message text NOT NULL,
			    at      timestamptz NOT NULL
			);
			-- To-dos that were deleted on another device while changes to them
			-- waited here, as they were with those changes.
			CREATE TABLE IF NOT EXISTS todo_replica.gone (
			    item_id text PRIMARY KEY,
			    data    text NOT NULL,          -- table: rows, as JSON
			    at      timestamptz NOT NULL
			);
			-- Items and projects to fetch again although they didn't change.
			CREATE TABLE IF NOT EXISTS todo_replica.again (key text PRIMARY KEY);
			-- When an answer got here that was given on another device.
			CREATE TABLE IF NOT EXISTS todo_replica.arrived (
			    question_id text PRIMARY KEY,
			    at          timestamptz NOT NULL
			);`

// Reasons why a change is put aside.
const (
	ReasonDeleted = "deleted"  // what it is about was deleted on another device
	ReasonTooLong = "too_long" // together with another device's change
	ReasonRefused = "refused"
)

// sendFor is how long to send before looking for changes in between.
var sendFor = 3 * time.Second

type queued struct {
	core.Op
	seq  int64
	sent bool
}

type queue struct {
	ops   []*queued
	again []string
}

func readQueue(ctx context.Context, q store.Querier) (out queue, err error) {
	if out.again, err = ids(ctx, q, `SELECT key FROM todo_replica.again`); err != nil {
		return out, err
	}
	out.ops, err = readOps(ctx, q, `SELECT seq, sent, op FROM todo_replica.outbox ORDER BY seq`)
	return out, err
}

func readOps(ctx context.Context, q store.Querier, query string, args ...any) (out []*queued, err error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var op queued
		var text []byte
		if err := rows.Scan(&op.seq, &op.sent, &text); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(text, &op.Op); err != nil {
			return nil, fmt.Errorf("the queue of changes is damaged: %w", err)
		}
		out = append(out, &op)
	}
	return out, rows.Err()
}

// keys returns the ids of everything that the queue changed here.
func (q queue) keys() []string {
	out := slices.Clone(q.again)
	for _, op := range q.ops {
		out = append(out, op.Keys...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (q queue) ids() []string {
	out := make([]string, len(q.ops))
	for i, op := range q.ops {
		out[i] = op.ID
	}
	return out
}

func ids(ctx context.Context, q store.Querier, query string, args ...any) ([]string, error) {
	rows, err := texts(ctx, q, func() {}, query, args...)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(r)
	}
	return out, err
}

func (c *Copy) lock(ctx context.Context) error {
	select {
	case c.writing <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Copy) unlock() { <-c.writing }

// write runs fn in a transaction of the copy, alone.
func (c *Copy) write(ctx context.Context, fn func(tx store.Querier) error) error {
	if err := c.lock(ctx); err != nil {
		return err
	}
	defer c.unlock()
	err := c.local.Write(ctx, fn)
	var here *applyError
	if store.IsFull(err) && !errors.As(err, &here) {
		err = &applyError{err} // it is this computer that is full
	}
	return err
}

// Save implements core.Copy.
func (c *Copy) Save(ctx context.Context, fn func(tx store.Querier) (*core.Op, error)) error {
	c.mu.Lock()
	complete := c.complete
	c.mu.Unlock()
	if !complete {
		return core.ErrCopyNotComplete
	}
	err := c.write(ctx, func(tx store.Querier) error {
		op, err := fn(tx)
		if err != nil {
			return err
		}
		text, err := json.Marshal(op)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO todo_replica.outbox (id, op) VALUES (?, ?)`, op.ID, string(text))
		return err
	})
	if err == nil {
		c.look()
		c.statusChanged()
	}
	return err
}

// Sent implements core.Copy.
func (c *Copy) Sent(ctx context.Context, op string) bool {
	c.mu.Lock()
	sent := make(chan struct{})
	c.unsent[op] = sent
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.unsent, op)
		c.mu.Unlock()
	}()
	// It may have been sent before we could wait for it.
	var waits bool
	if err := c.local.Reader().QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM todo_replica.outbox WHERE id = ? AND NOT sent)`, op).Scan(&waits); err != nil {
		return false
	}
	if !waits {
		return true
	}
	select {
	case <-sent:
		return true
	case <-ctx.Done():
	case <-c.done:
	}
	return false
}

// countQueue counts the changes that wait to be sent, and those put aside.
const countQueue = `
	SELECT (SELECT count(*) FROM todo_replica.outbox WHERE NOT sent), (SELECT count(*) FROM todo_replica.aside)`

// Queue counts the changes that wait to be sent, and those put aside.
func (c *Copy) Queue(ctx context.Context) (waiting, aside int, err error) {
	err = c.local.Reader().QueryRowContext(ctx, countQueue).Scan(&waiting, &aside)
	return waiting, aside, err
}

// sendQueue sends the changes one after the other, in the order in which
// they were made. more is true if it stopped before the end to let others'
// changes in. An error means that the next one can't be sent now.
func (c *Copy) sendQueue(ctx context.Context) (more bool, err error) {
	for start := time.Now(); ; {
		next, err := readOps(ctx, c.local.Reader(), `
			SELECT seq, sent, op FROM todo_replica.outbox WHERE NOT sent ORDER BY seq LIMIT 1`)
		if err != nil || len(next) == 0 {
			return false, err
		}
		if time.Since(start) > sendFor {
			return true, nil
		}
		op := next[0]
		err = c.sendOne(ctx, &op.Op)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		var taken *core.ErrIDTaken
		var refused *core.ValidationError
		var pe *pgconn.PgError
		switch {
		case err == nil:
			err = c.wasSent(ctx, op)
		case errors.As(err, &taken):
			err = c.rename(ctx, op, taken.ID)
		case errors.Is(err, core.ErrNotFound):
			err = c.putAside(ctx, op, ReasonDeleted, err.Error())
		case errors.As(err, &refused):
			reason := ReasonRefused
			if refused.Field == "context" {
				reason = ReasonTooLong
			}
			err = c.putAside(ctx, op, reason, err.Error())
		case errors.As(err, &pe) && !store.IsUnavailable(err):
			// Another device got in between: it deleted the other end of a
			// link, or both waited for each other. That is over the next time.
			// What else is wrong with the data would stay so for ever.
			class := pe.Code[:min(2, len(pe.Code))]
			if class != "22" && class != "23" && class != "40" {
				return false, c.whyNot(ctx, err)
			}
			if c.tries[op.ID]++; c.tries[op.ID] < 3 {
				err = nil
				break
			}
			if class == "40" {
				return false, err
			}
			err = c.putAside(ctx, op, ReasonRefused, pe.Message)
		}
		if err != nil {
			return false, err
		}
	}
}

// whyNot is err, or that the online list is newer than this version.
func (c *Copy) whyNot(ctx context.Context, err error) error {
	if c.newerOnline(ctx) {
		return store.ErrNewerSchema
	}
	return err
}

// sendOne makes a change in the online list, unless it is there already.
func (c *Copy) sendOne(ctx context.Context, op *core.Op) error {
	ctx, alive, done := patient(ctx)
	defer done()
	err := c.online.Write(ctx, func(tx store.Querier) error {
		tx = watched{tx, alive}
		// An older version could spoil a newer list. It was checked when the
		// connection was made, but another device may have upgraded it since.
		var schema int
		if err := tx.QueryRowContext(ctx, `SELECT version FROM todo_for_ai.schema_version`).Scan(&schema); err != nil {
			return err
		}
		if schema > store.LatestVersion() {
			return store.ErrNewerSchema
		}
		// If the same change is being made right now, over a connection that
		// was given up, this waits until that is over.
		res, err := tx.ExecContext(ctx, `INSERT INTO todo_for_ai.applied_ops (id, at) VALUES (?, now()) ON CONFLICT DO NOTHING`, op.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return c.send(ctx, tx, op)
	})
	if cause := context.Cause(ctx); err != nil && errors.Is(cause, context.DeadlineExceeded) {
		err = fmt.Errorf("the online list stopped answering: %w", cause)
	}
	return err
}

// watched calls alive after each statement.
type watched struct {
	tx    store.Querier
	alive func()
}

func (w watched) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	defer w.alive()
	return w.tx.ExecContext(ctx, query, args...)
}

func (w watched) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	defer w.alive()
	return w.tx.QueryContext(ctx, query, args...)
}

func (w watched) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	defer w.alive()
	return w.tx.QueryRowContext(ctx, query, args...)
}

func (c *Copy) wasSent(ctx context.Context, op *queued) error {
	delete(c.tries, op.ID)
	if _, err := c.local.Reader().ExecContext(ctx, `UPDATE todo_replica.outbox SET sent = true WHERE id = ?`, op.ID); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if sent, ok := c.unsent[op.ID]; ok {
		close(sent)
		delete(c.unsent, op.ID)
	}
	c.statusChanged()
	return nil
}

// rename gives something made here another id, as the online list has that
// id for something else by now. That is one chance in a billion.
func (c *Copy) rename(ctx context.Context, op *queued, old string) error {
	id := core.NewIDLike(old)
	c.log.Warn("another device gave the same id to something else", "id", old, "new", id)
	return c.write(ctx, func(tx store.Querier) error {
		ops, err := readOps(ctx, tx, `SELECT seq, sent, op FROM todo_replica.outbox WHERE seq >= ? ORDER BY seq`, op.seq)
		if err != nil {
			return err
		}
		for _, o := range ops {
			o.Rename(old, id)
			text, err := json.Marshal(o.Op)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE todo_replica.outbox SET op = ? WHERE seq = ?`, string(text), o.seq); err != nil {
				return err
			}
		}
		return fetchAgain(ctx, tx, []string{old, id, op.Item})
	})
}

func fetchAgain(ctx context.Context, tx store.Querier, keys []string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO todo_replica.again (key) SELECT DISTINCT k FROM json_array_elements_text(?::json) k WHERE k <> '' ON CONFLICT DO NOTHING`, list(keys))
	return err
}

// putAside takes a change that can't be made online out of the queue, so
// that the others go on. Nothing is lost: the user decides about it.
func (c *Copy) putAside(ctx context.Context, op *queued, reason, message string) error {
	delete(c.tries, op.ID)
	c.log.Warn("a change can't be made in the online list; it is put aside", "change", op.Do, "item", op.Item, "reason", reason)
	defer c.statusChanged()
	return c.write(ctx, func(tx store.Querier) error {
		if reason == ReasonDeleted {
			if err := keepItem(ctx, tx, op.Item); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO todo_replica.aside (id, seq, op, reason, message, at)
			SELECT id, seq, op, ?, ?, ? FROM todo_replica.outbox WHERE id = ? ON CONFLICT DO NOTHING`,
			reason, strings.ToValidUTF8(message, "?"), time.Now().UTC(), op.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM todo_replica.outbox WHERE id = ?`, op.ID); err != nil {
			return err
		}
		return fetchAgain(ctx, tx, op.Keys)
	})
}

// keepItem saves a to-do with all that belongs to it, if it is still here,
// so that it can be restored.
func keepItem(ctx context.Context, tx store.Querier, id string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO todo_replica.gone (item_id, data, at)
		SELECT i.id, json_build_object(
		    'items', json_build_array(row_to_json(i)),
		    'projects', (SELECT json_agg(t) FROM todo_for_ai.projects t WHERE t.id = i.project_id),
		    'context_versions', (SELECT json_agg(t ORDER BY t.version) FROM todo_for_ai.context_versions t WHERE t.item_id = i.id),
		    'progress', (SELECT json_agg(t ORDER BY t.id) FROM todo_for_ai.progress t WHERE t.item_id = i.id),
		    'tags', (SELECT json_agg(t) FROM todo_for_ai.tags t WHERE t.item_id = i.id),
		    'questions', (SELECT json_agg(t) FROM todo_for_ai.questions t WHERE t.item_id = i.id),
		    'links', (SELECT json_agg(t) FROM todo_for_ai.links t WHERE i.id IN (t.from_id, t.to_id)))::text, ?
		FROM todo_for_ai.items i WHERE i.id = ?
		ON CONFLICT (item_id) DO UPDATE SET data = excluded.data, at = excluded.at`, time.Now().UTC(), id)
	return err
}

// keepDeleted keeps the items that were deleted on another device while one
// of these changes to them wasn't sent.
func (a *apply) keepDeleted(ctx context.Context, ops []*queued) error {
	there := map[string]bool{}
	for _, data := range a.rows["items"] {
		var row struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &row); err != nil {
			return err
		}
		there[row.ID] = true
	}
	for _, op := range ops {
		if op.Do == "create" || op.Do == "restore" {
			for _, id := range op.New {
				there[id] = true // not deleted: not made yet
			}
		}
		if op.Do == "delete" || op.Item == "" || there[op.Item] {
			continue
		}
		there[op.Item] = true
		if err := keepItem(ctx, a.tx, op.Item); err != nil {
			return &applyError{err}
		}
	}
	return nil
}

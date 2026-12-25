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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// What the apps show of the copy, and what the user can do about it.

// State is how the exchange with the online list is going.
type State string

const (
	StateSynced  State = "synced"  // or about to be: changes wait for a few seconds at most
	StateSyncing State = "syncing" // changes wait for longer
	StateOffline State = "offline" // no connection
	StateFirst   State = "first"   // the list is being fetched for the first time
	StateUpdate  State = "update"  // the online list needs a newer version of the app
	StateProblem State = "problem" // something else: a changed password, a deleted database
	StateDirect  State = "direct"  // the copy doesn't work, the online list is used without it
)

var ( // tests shorten these
	lateAfter = 3 * time.Second        // when to say that changes wait
	tellEvery = 250 * time.Millisecond // how often to say so at most
)

// View is the state of the exchange. The texts are the same in all apps.
type View struct {
	State   State `json:"state"`
	Waiting int   `json:"waiting"` // changes that aren't online yet
	// Line is one short sentence, empty if there is nothing to say.
	Line string `json:"line,omitempty"`
	// Problem says more, and what to do; Detail is the technical message.
	Problem string `json:"problem,omitempty"`
	Detail  string `json:"problem_detail,omitempty"`
	// SyncedAt is when the copy was last the same as the online list. Not
	// set if it wasn't since the start.
	SyncedAt *time.Time `json:"synced_at,omitempty"`
	NeedsYou []NeedsYou `json:"needs_you"`
}

// NeedsYou is one or more changes that can't be made in the online list.
type NeedsYou struct {
	ID      string       `json:"id"`     // for Restore, TryAgain and Discard
	Reason  string       `json:"reason"` // deleted, too_long or refused
	ItemID  string       `json:"item_id,omitempty"`
	Title   string       `json:"title,omitempty"` // of the to-do
	Message string       `json:"message"`
	Changes []MadeChange `json:"changes"`
	// What can be done besides discarding it.
	CanRestore  bool `json:"can_restore"`
	CanTryAgain bool `json:"can_try_again"`
}

// MadeChange is a change in words.
type MadeChange struct {
	What   string      `json:"what"`
	Text   string      `json:"text,omitempty"`
	Author core.Author `json:"author"`
	At     time.Time   `json:"at"`
}

// ErrNothingThere means that a change that needed the user is gone, such as
// dealt with in another window.
var ErrNothingThere = fmt.Errorf("this change was dealt with already: it is %w", core.ErrNotFound)

// OnStatus sets who is told when View may return something else. Call it
// before Start.
func (c *Copy) OnStatus(fn func()) { c.onStatus = fn }

func (c *Copy) statusChanged() {
	select {
	case c.dirty <- struct{}{}:
	default:
	}
}

func (c *Copy) setPercent(n int) {
	c.mu.Lock()
	changed := c.percent != n
	c.percent = n
	c.mu.Unlock()
	if changed {
		c.statusChanged()
	}
}

// tell tells onStatus of changes, not of each one while there are many.
func (c *Copy) tell(ctx context.Context) {
	var last string
	var late <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.dirty:
		case <-late:
		}
		late = nil
		now, oldest, err := c.brief(ctx)
		if err == nil {
			if now.State == StateSynced && now.Waiting > 0 {
				late = time.After(time.Until(oldest.Add(lateAfter)) + 10*time.Millisecond)
			}
			if s := fmt.Sprint(now.State, now.Waiting, now.Line, now.Problem, len(now.NeedsYou)); s != last {
				last = s
				if c.onStatus != nil {
					c.onStatus()
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(tellEvery):
		}
	}
}

// brief is View without what the changes that need the user are: NeedsYou
// only has their number. oldest is when the first one that waits was made.
func (c *Copy) brief(ctx context.Context) (v View, oldest time.Time, err error) {
	var first sql.NullTime
	var aside int
	if err := c.local.Reader().QueryRowContext(ctx, countQueue+`, (
		SELECT (op::json->>'at')::timestamptz FROM todo_replica.outbox WHERE NOT sent ORDER BY seq LIMIT 1)`).Scan(&v.Waiting, &aside, &first); err != nil {
		return v, oldest, err
	}
	oldest = first.Time
	v.NeedsYou = make([]NeedsYou, aside)
	c.mu.Lock()
	st, percent := c.status, c.percent
	c.mu.Unlock()
	if !st.Synced.IsZero() {
		v.SyncedAt = &st.Synced
	}
	if p := st.Problem; p != nil {
		v.Problem, v.Detail = p.Message, p.Detail
		switch p.Code {
		case "no_answer", "host_not_found":
			v.State, v.Line = StateOffline, "Offline. Changes will sync later."
			if v.Waiting > 0 {
				v.Line = "Offline. " + changes(v.Waiting) + " will sync later."
			}
		case "newer_version":
			v.State, v.Line = StateUpdate, "Update To-do for AI to sync."
		default:
			v.State, v.Line = StateProblem, "Can’t sync with your online list."
		}
		return v, oldest, nil
	}
	switch {
	case !st.Complete:
		v.State, v.Line = StateFirst, "Getting your list…"
		if percent > 0 {
			v.Line = fmt.Sprintf("Getting your list: %d%%", percent)
		}
	case v.Waiting > 0 && time.Since(oldest) >= lateAfter:
		v.State, v.Line = StateSyncing, "Syncing "+changes(v.Waiting)+"…"
	default:
		v.State = StateSynced
	}
	return v, oldest, nil
}

func changes(n int) string {
	if n == 1 {
		return "1 change"
	}
	return fmt.Sprintf("%d changes", n)
}

// View returns how the exchange is going, and what needs the user.
func (c *Copy) View(ctx context.Context) (View, error) {
	v, _, err := c.brief(ctx)
	if err != nil {
		return v, err
	}
	v.NeedsYou, err = c.needsYou(ctx)
	return v, err
}

func (c *Copy) needsYou(ctx context.Context) ([]NeedsYou, error) {
	rows, err := c.local.Reader().QueryContext(ctx, `
		SELECT a.id, a.op, a.reason, a.message, COALESCE(g.data::json->'items'->0->>'title', i.title, ''), g.item_id IS NOT NULL
		FROM todo_replica.aside a
		LEFT JOIN todo_replica.gone g ON a.reason = 'deleted' AND g.item_id = a.op::json->>'item'
		LEFT JOIN todo_for_ai.items i ON i.id = a.op::json->>'item'
		ORDER BY a.seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NeedsYou{}
	for rows.Next() {
		var n NeedsYou
		var text []byte
		var message string
		if err := rows.Scan(&n.ID, &text, &n.Reason, &message, &n.Title, &n.CanRestore); err != nil {
			return nil, err
		}
		var op core.Op
		if err := json.Unmarshal(text, &op); err != nil {
			return nil, err
		}
		n.ItemID = op.Item
		what, written := op.Describe()
		change := MadeChange{what, written, op.Author, op.At}
		switch n.Reason {
		case ReasonDeleted:
			// All changes to one to-do go together.
			if op.Item != "" {
				n.ID = op.Item
			}
			if i := slices.IndexFunc(out, func(o NeedsYou) bool { return o.ID == n.ID }); i >= 0 {
				out[i].Changes = append(out[i].Changes, change)
				continue
			}
			n.Message = "This to-do was deleted on another device while you changed it here."
		case ReasonTooLong:
			n.CanTryAgain = true
			n.Message = "Together with what another device added, the notes for the agent got too long. Shorten them, then try again."
		default:
			n.CanTryAgain = true
			n.Message = strings.ToUpper(message[:min(1, len(message))]) + message[min(1, len(message)):]
			if n.Message == "" {
				n.Message = "Your online list didn’t accept this change."
			}
		}
		n.Changes = []MadeChange{change}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Flush sends what waits and gets what is new, until all is done, it can't
// go on, or ctx ends.
func (c *Copy) Flush(ctx context.Context) error {
	for {
		if err := c.exchange(ctx); err != nil {
			return err
		}
		c.mu.Lock()
		complete := c.complete
		c.mu.Unlock()
		if waiting, _, err := c.Queue(ctx); err != nil || waiting == 0 && complete {
			return err
		}
	}
}

// exchange waits for the next exchange and tells the apps of what it
// brought. Also during the first download, which it doesn't disturb.
func (c *Copy) exchange(ctx context.Context) error {
	changed, err := c.join(ctx)
	if len(changed) > 0 && c.changed != nil {
		c.changed()
	}
	return err
}

// ErrStillWaiting means that the copy has something that isn't online yet.
var ErrStillWaiting = errors.New("some changes aren’t online yet; the list can be downloaded again when they are")

// DownloadAgain fetches the whole list anew. The copy can be used meanwhile.
func (c *Copy) DownloadAgain(ctx context.Context) error {
	if waiting, _, err := c.Queue(ctx); err != nil {
		return err
	} else if waiting > 0 {
		return ErrStillWaiting
	}
	c.whole.Store(true)
	return c.exchange(ctx)
}

// ToRestore returns the rows of a to-do that was deleted on another device,
// for core.Restore, and what to run in the same transaction.
func (c *Copy) ToRestore(ctx context.Context, item string) (rows json.RawMessage, done func(tx store.Querier) error, err error) {
	var data string
	err = c.local.Reader().QueryRowContext(ctx, `
		SELECT data FROM todo_replica.gone WHERE item_id = ? AND EXISTS (
		    SELECT 1 FROM todo_replica.aside a WHERE a.reason = 'deleted' AND a.op::json->>'item' = item_id)`, item).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNothingThere
	}
	return json.RawMessage(data), func(tx store.Querier) error { return discard(ctx, tx, item) }, err
}

// discard forgets a change that was put aside, or all those to a deleted
// to-do. If two windows do it at once, the second one finds nothing.
func discard(ctx context.Context, tx store.Querier, id string) error {
	res, err := tx.ExecContext(ctx, `
		DELETE FROM todo_replica.aside WHERE id = ? OR (reason = 'deleted' AND op::json->>'item' = ?)`, id, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNothingThere
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM todo_replica.gone WHERE item_id = ?`, id)
	return err
}

// Discard drops a change that was put aside, or all those to a deleted to-do.
func (c *Copy) Discard(ctx context.Context, id string) error {
	defer c.statusChanged()
	return c.write(ctx, func(tx store.Querier) error { return discard(ctx, tx, id) })
}

// TryAgain puts a change that was put aside back in the queue.
func (c *Copy) TryAgain(ctx context.Context, id string) error {
	defer c.statusChanged()
	err := c.write(ctx, func(tx store.Querier) error {
		ops, err := readOps(ctx, tx, `SELECT seq, false, op FROM todo_replica.aside WHERE id = ? AND reason <> 'deleted'`, id)
		if err != nil {
			return err
		}
		if len(ops) == 0 {
			return ErrNothingThere
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO todo_replica.outbox (id, op) SELECT id, op FROM todo_replica.aside WHERE id = ?`, id); err != nil {
			return err
		}
		if err := fetchAgain(ctx, tx, ops[0].Keys); err != nil {
			return err
		}
		return discard(ctx, tx, id)
	})
	c.look()
	return err
}

// Unsent is what a copy has that isn't in the online list.
type Unsent struct {
	Database       string
	Waiting, Aside int
}

// AllUnsent looks through all copies in the local Postgres, also of lists
// that aren't used now. admin is its address.
func AllUnsent(ctx context.Context, admin string) (out []Unsent, err error) {
	cfg, err := store.ParseAddress(admin)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT datname FROM pg_catalog.pg_database WHERE datname LIKE 'copy\_%' AND datconnlimit <> -2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, name := range names {
		u := Unsent{Database: name}
		if u.Waiting, u.Aside, err = countIn(ctx, admin, name); err != nil {
			return nil, err
		}
		if u.Waiting+u.Aside > 0 {
			out = append(out, u)
		}
	}
	return out, nil
}

func countIn(ctx context.Context, admin, name string) (waiting, aside int, err error) {
	cfg, err := store.ParseAddress(admin)
	if err != nil {
		return 0, 0, err
	}
	cfg.Database = name
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	var there bool
	if err := db.QueryRowContext(ctx, `
		SELECT to_regclass('todo_replica.outbox') IS NOT NULL AND to_regclass('todo_replica.aside') IS NOT NULL`).Scan(&there); err != nil || !there {
		return 0, 0, err
	}
	err = db.QueryRowContext(ctx, countQueue).Scan(&waiting, &aside)
	return waiting, aside, err
}

// SameCopy reports whether two addresses are of the same list, such as with
// a new password.
func SameCopy(a, b string) bool {
	x, err := databaseName(a)
	y, err2 := databaseName(b)
	return err == nil && err2 == nil && x == y
}

// CopyOf is the name of the database for the copy of the list at address,
// as in Unsent.
func CopyOf(address string) string {
	name, _ := databaseName(address)
	return name
}

// Drop deletes the copy of a list that isn't used any more, unless it has
// something that isn't online.
func Drop(ctx context.Context, admin, address string) error {
	name, err := databaseName(address)
	if err != nil {
		return err
	}
	cfg, err := store.ParseAddress(admin)
	if err != nil {
		return err
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	var there bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_database WHERE datname = $1)`, name).Scan(&there); err != nil || !there {
		return err
	}
	waiting, aside, err := countIn(ctx, admin, name)
	if err != nil || waiting+aside > 0 {
		return err
	}
	// Not by force: a server that still uses it may have something to send.
	_, err = db.ExecContext(ctx, `DROP DATABASE `+pgx.Identifier{name}.Sanitize())
	return err
}

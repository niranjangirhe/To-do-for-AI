// Package replica keeps a copy of an online list on this computer, so that
// using it takes no connection. The online list stays the one true version:
// the copy can be fetched again at any time. Only what was changed here and
// isn't online yet can't: that waits in a queue (queue.go).
//
// The copy is a database of its own in the local Postgres, with the same
// tables, so the same queries work on it. It follows the online list by the
// numbers its changes have (internal/store/migrations/0004_changes.sql): it
// asks for what changed after the last number it has, and stores that and
// the new number in one transaction.
//
// What waits in the queue is made again on top of what was fetched, so the
// copy always shows the online list with the changes made here.
package replica

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

var ( // tests shorten these
	// How long after a look for changes reading the list causes another.
	// Notices from the other devices come at once, but not if the connection
	// they use is lost. There is no timer: it would keep an online database
	// that sleeps when unused (Neon) awake.
	lookAgain = 30 * time.Second
	// A look that failed for want of a connection is repeated, first soon.
	retryMin = time.Second
	retryMax = time.Minute
	// How long to wait for the next piece of an answer. A connection can die
	// without a word.
	stall = 30 * time.Second
)

// Copy is the copy of one online list. It implements core.Copy.
type Copy struct {
	online, local *store.DB
	address       string // of the online list
	log           *slog.Logger
	columns       map[string]string // table → its columns, for upserts

	// Held while the copy is written to: by a change with its place in the
	// queue, or by the changes from the online list.
	writing chan struct{}
	changed func() // see core.Copy.Use
	send    func(ctx context.Context, tx store.Querier, op *core.Op) error
	tries   map[string]int // failed ones of a change in the queue; only used by follow

	kick  chan struct{} // look now
	whole atomic.Bool   // and fetch all of it
	stop  context.CancelFunc
	done  chan struct{}

	dirty    chan struct{} // the state may have changed; see view.go
	onStatus func()
	telling  sync.WaitGroup

	mu       sync.Mutex
	waiting  []*waiter
	unsent   map[string]chan struct{} // closed when that change was sent; see Sent
	complete bool                     // it was fetched once, so it can be read
	skipped  int                      // saves that didn't wait, as it wasn't complete
	looked   time.Time                // when the last look began; see Reader
	status   Status
	percent  int // of the first download
}

// Status says how the copy is doing.
type Status struct {
	Complete bool           // it can be read
	Change   int64          // the number of the last change it has
	Synced   time.Time      // when it was last the same as the online list; zero: not since the start
	Problem  *store.Problem // why the last look failed; nil if it didn't
}

// Open opens the copy of the list at address, or creates an empty one. It
// needs no connection to the online list. admin is the address of the local
// Postgres. Call Start next.
func Open(ctx context.Context, admin, address string, online *store.DB, log *slog.Logger) (*Copy, error) {
	name, err := databaseName(address)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(admin)
	if err != nil {
		return nil, errors.New("bad address of the local database")
	}
	u.Path = "/" + name
	c := &Copy{online: online, address: address, log: log, kick: make(chan struct{}, 1), done: make(chan struct{}),
		dirty: make(chan struct{}, 1), writing: make(chan struct{}, 1), tries: map[string]int{}, unsent: map[string]chan struct{}{}}
	if err := ensureDatabase(ctx, admin, name, false); err != nil {
		return nil, err
	}
	if err = c.open(ctx, u.String()); err == nil || ctx.Err() != nil || store.IsUnavailable(err) {
		return c, err
	}
	// Made by a newer version, or damaged.
	n, qerr := unsentIn(ctx, u.String())
	if errors.Is(err, store.ErrNewerSchema) && (n > 0 || qerr != nil) {
		return nil, err // the newer version will send them
	}
	log.Warn("the copy of the online list can't be used; fetching the list again", "err", err)
	if n > 0 || qerr != nil {
		kept, err := keepDatabase(ctx, admin, name)
		if err != nil {
			return nil, err
		}
		log.Error("changes that aren't online yet are in the old copy, which is kept", "changes", n, "database", kept)
	}
	if err := ensureDatabase(ctx, admin, name, true); err != nil {
		return nil, err
	}
	return c, c.open(ctx, u.String())
}

// databaseName is where the copy of the list at address is kept.
func databaseName(address string) (string, error) {
	id, err := store.Identity(address)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(id))
	return "copy_" + hex.EncodeToString(sum[:8]), nil
}

// ensureDatabase creates the database if there is none, or with fresh in
// any case. One whose creation was cut short is created again.
func ensureDatabase(ctx context.Context, admin, name string, fresh bool) error {
	cfg, err := store.ParseAddress(admin)
	if err != nil {
		return err
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	var limit int
	err = db.QueryRowContext(ctx, `SELECT datconnlimit FROM pg_catalog.pg_database WHERE datname = $1`, name).Scan(&limit)
	there := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	quoted := pgx.Identifier{name}.Sanitize()
	if there && (fresh || limit == -2) { // -2: not a complete database
		if _, err := db.ExecContext(ctx, `DROP DATABASE `+quoted+` WITH (FORCE)`); err != nil {
			return err
		}
		there = false
	}
	if !there {
		_, err = db.ExecContext(ctx, `CREATE DATABASE `+quoted)
	}
	return err
}

// unsentIn counts the changes in a copy that may be damaged that aren't
// online yet.
func unsentIn(ctx context.Context, address string) (n int, err error) {
	cfg, err := store.ParseAddress(address)
	if err != nil {
		return 0, err
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	var there bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('todo_replica.outbox') IS NOT NULL`).Scan(&there); err != nil || !there {
		return 0, err
	}
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM todo_replica.outbox`).Scan(&n)
	return n, err
}

// keepDatabase puts a copy aside under another name.
func keepDatabase(ctx context.Context, admin, name string) (kept string, err error) {
	cfg, err := store.ParseAddress(admin)
	if err != nil {
		return "", err
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	kept = name + "_kept_" + time.Now().UTC().Format("20060102150405")
	_, err = db.ExecContext(ctx, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` RENAME TO `+pgx.Identifier{kept}.Sanitize())
	return kept, err
}

func (c *Copy) open(ctx context.Context, address string) (err error) {
	if c.local, err = store.Open(ctx, address); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			c.local.Close()
		}
	}()
	return c.local.Write(ctx, func(tx store.Querier) error {
		// The triggers number the changes made in a list. Here the numbers
		// are the online list's.
		if _, err := tx.ExecContext(ctx, `
			CREATE SCHEMA IF NOT EXISTS todo_replica;
			CREATE TABLE IF NOT EXISTS todo_replica.state (
			    one         boolean PRIMARY KEY DEFAULT true CHECK (one),
			    list_id     text NOT NULL,     -- of the online list
			    last_change bigint NOT NULL,   -- the copy has everything up to this one
			    schema      integer NOT NULL   -- the tables it was fetched into
			);
`+queueTables+`
			-- Steps made here get other numbers when they are online. Until
			-- then they come after all others.
			SELECT setval(pg_get_serial_sequence('todo_for_ai.progress', 'id'),
			    GREATEST(`+madeHere+`, (SELECT max(id) FROM todo_for_ai.progress)));
			DO $$
			DECLARE t regclass;
			BEGIN
			    FOR t IN SELECT tgrelid::regclass FROM pg_catalog.pg_trigger WHERE tgname = 'note_change' AND tgenabled <> 'D' LOOP
			        EXECUTE format('ALTER TABLE %s DISABLE TRIGGER note_change', t);
			    END LOOP;
			END;
			$$;`); err != nil {
			return err
		}
		if c.columns, err = columns(ctx, tx); err != nil {
			return err
		}
		st, err := readState(ctx, tx)
		c.complete = st.list != ""
		c.status = Status{Complete: c.complete, Change: st.last}
		return err
	})
}

// Start begins to follow the online list. Until Stop.
func (c *Copy) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	c.stop = cancel
	c.look()
	go c.follow(ctx)
	c.telling.Go(func() { c.tell(ctx) })
}

// Stop ends following and closes the copy, not the online list.
func (c *Copy) Stop() {
	if c.stop != nil {
		c.stop()
		<-c.done
		c.telling.Wait()
	}
	c.local.Close()
}

// Status returns how the copy is doing.
func (c *Copy) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Lost returns the problem if the local database doesn't answer.
func (c *Copy) Lost() *store.Problem { return c.local.Lost() }

// Use implements core.Copy. Call it before Start.
func (c *Copy) Use(changed func(), send func(ctx context.Context, tx store.Querier, op *core.Op) error) {
	c.changed, c.send = changed, send
}

// Reader implements core.Copy.
func (c *Copy) Reader() store.Querier {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.complete {
		return nil
	}
	// By the clock on the wall: the other one stops while a Mac sleeps.
	if ago := time.Now().Round(0).Sub(c.looked); ago > lookAgain || ago < 0 {
		c.look()
	}
	return c.local.Reader()
}

func (c *Copy) look() {
	select {
	case c.kick <- struct{}{}:
	default: // it is about to
	}
}

// waiter waits for the end of the next look.
type waiter struct {
	result chan result // holds one
	gone   bool        // it gave up; guarded by Copy.mu
}

type result struct {
	changed []string
	err     error
}

// CatchUp implements core.Copy.
func (c *Copy) CatchUp(ctx context.Context) ([]string, error) {
	c.mu.Lock()
	if !c.complete {
		c.skipped++
		c.mu.Unlock()
		return nil, core.ErrCopyNotComplete
	}
	c.mu.Unlock()
	return c.join(ctx)
}

// join waits for the next exchange and returns the to-dos it changed here.
// Nobody else is told of those.
func (c *Copy) join(ctx context.Context) ([]string, error) {
	w := &waiter{result: make(chan result, 1)}
	c.mu.Lock()
	c.waiting = append(c.waiting, w)
	c.mu.Unlock()
	c.look()
	select {
	case r := <-w.result:
		return r.changed, r.err
	case <-ctx.Done():
	case <-c.done:
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case r := <-w.result: // just now
		return r.changed, r.err
	default:
		w.gone = true
		if ctx.Err() == nil {
			return nil, errors.New("the server is stopping")
		}
		return nil, ctx.Err()
	}
}

// follow sends what is in the queue and looks for changes whenever it is
// asked to, and again and again while there is no connection.
func (c *Copy) follow(ctx context.Context) {
	defer close(c.done)
	var retry <-chan time.Time
	wait := retryMin
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		case <-retry:
		}
		retry = nil

		// Who asks from here on may have saved something after we looked,
		// and waits for the next look.
		c.mu.Lock()
		waiting, skipped := c.waiting, c.skipped
		c.waiting, c.looked = nil, time.Now().Round(0)
		c.mu.Unlock()

		var got fetched
		more, err := c.sendQueue(ctx)
		stuck := err != nil && !errors.Is(err, store.ErrNewerSchema) // something waits to be sent
		if err == nil {
			whole := c.whole.Swap(false)
			if got, err = c.fetch(ctx, whole); err != nil && whole {
				c.whole.Store(true)
			}
		}
		if ctx.Err() != nil {
			return
		}
		if err == nil && more {
			c.look()
		}
		if err != nil {
			if stuck || store.IsUnavailable(err) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errGone) || store.IsFull(err) {
				retry = time.After(wait)
				wait = min(wait*2, retryMax)
			}
		} else {
			wait = retryMin
		}
		c.finish(got, err, waiting, skipped)
	}
}

// finish tells everyone how a look went.
func (c *Copy) finish(got fetched, err error, waiting []*waiter, skipped int) {
	c.mu.Lock()
	before := c.status.Problem
	c.status.Problem = c.explain(err)
	if p := c.status.Problem; p != nil && (before == nil || before.Detail != p.Detail) {
		// Once, not at every attempt.
		c.log.Warn("can't exchange changes with the online list", "err", p.Message, "detail", p.Detail)
	}
	if err == nil {
		c.status.Change, c.status.Synced = got.last, time.Now()
		switch {
		case c.complete:
		case c.skipped != skipped:
			// Something was saved meanwhile that may not be in the copy.
			// Whoever saved it must find it when the copy is read.
			c.look()
		default:
			c.complete, c.status.Complete = true, true
			c.log.Info("the copy of the online list is complete")
		}
	}
	told := false
	for _, w := range waiting {
		if !w.gone {
			w.result <- result{got.changed, err}
			told = true
		}
	}
	tell := c.complete && !told && len(got.changed) > 0
	c.mu.Unlock()
	c.statusChanged()
	if tell && c.changed != nil {
		c.changed()
	}
}

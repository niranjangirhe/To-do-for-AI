package replica_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

var discard = slog.New(slog.DiscardHandler)

var (
	claude = core.Author{Type: core.AuthorAgent, Name: "claude-code"}
	sam    = core.Author{Type: core.AuthorHuman, Name: "sam"}
)

// device is a computer that keeps a copy of an online list.
type device struct {
	t      *testing.T
	admin  string // its local Postgres
	line   *testutil.Proxy
	online string // through line

	db   *store.DB
	copy *replica.Copy
	svc  *core.Service
	ev   chan core.Event
	off  func()
	told func() // of a new state, if not nil
}

// newDevice doesn't start it.
func newDevice(t *testing.T, online string) *device {
	t.Helper()
	u, err := url.Parse(online)
	if err != nil {
		t.Fatal(err)
	}
	d := &device{t: t, admin: online, line: testutil.StartProxy(t, u.Host)}
	u.Host = d.line.Address
	d.online = u.String()
	t.Cleanup(d.stop)
	return d
}

// start is what `todo serve` does with sync = "on".
func (d *device) start() {
	d.t.Helper()
	ctx := context.Background()
	var err error
	if d.db, err = store.OpenLater(d.online, "", nil); err != nil {
		d.t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	if d.copy, err = replica.Open(ctx, d.admin, d.online, d.db, log); err != nil {
		d.t.Fatal(err)
	}
	d.svc = core.NewWithCopy(d.db, d.copy)
	d.ev = make(chan core.Event, 10000)
	d.svc.OnChange(func(e core.Event) { d.ev <- e })
	if d.told != nil {
		d.copy.OnStatus(d.told)
	}
	d.copy.Start()
	stop := d.svc.Sync(log)
	d.off = func() { stop(); d.copy.Stop(); d.db.Close() }
}

func (d *device) stop() {
	if d.off != nil {
		d.off()
		d.off = nil
	}
}

// eventually waits for something that happens in the background.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not within 15 s: %s", what)
		}
	}
}

func (d *device) complete() {
	d.t.Helper()
	eventually(d.t, "the copy is complete", func() bool { return d.copy.Status().Complete })
}

// settled waits until everything is sent and fetched, and checks that the
// copy is the same as the online list then.
func (d *device) settled() {
	d.t.Helper()
	d.sent()
	online := open(d.t, d.admin)
	testutil.Same(d.t, "the copy", testutil.Rows(d.t, d.copy.Local().Reader()), testutil.Rows(d.t, online.Reader()))
	online.Close()
}

// sent waits until everything is sent and fetched.
func (d *device) sent() {
	d.t.Helper()
	ctx := context.Background()
	eventually(d.t, "the queue is empty", func() bool {
		var n int
		err := d.copy.Local().Reader().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM todo_replica.outbox) + (SELECT count(*) FROM todo_replica.again)`).Scan(&n)
		if err != nil {
			d.t.Fatal(err)
		}
		if n == 0 {
			_, err = d.copy.CatchUp(ctx)
		}
		return n == 0 && err == nil
	})
}

func open(t *testing.T, address string) *store.DB {
	t.Helper()
	db, err := store.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func exec(t *testing.T, db *store.DB, query string, args ...any) {
	t.Helper()
	if err := db.Write(context.Background(), func(tx store.Querier) error {
		_, err := tx.ExecContext(context.Background(), query, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func title(t *testing.T, svc *core.Service, id string) string {
	t.Helper()
	it, err := svc.Get(context.Background(), id, core.GetOptions{})
	if errors.Is(err, core.ErrNotFound) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return it.Title
}

func retitle(t *testing.T, svc *core.Service, id, to string) {
	t.Helper()
	if _, err := svc.Update(context.Background(), id, core.UpdateInput{Title: &to, Author: sam}); err != nil {
		t.Fatal(err)
	}
}

func TestReadsNeedNoConnection(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	online := open(t, address)
	ids := testutil.Sample(t, core.New(online))
	d := newDevice(t, address)
	d.start()
	d.complete()
	testutil.Same(t, "the copy", testutil.Rows(t, d.copy.Local().Reader()), testutil.Rows(t, online.Reader()))

	d.line.SetOff(true)
	want, err := core.New(online).Get(ctx, ids[0], core.GetOptions{Context: true, Progress: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.svc.Get(ctx, ids[0], core.GetOptions{Context: true, Progress: true})
	if err != nil || core.Brief(got) != core.Brief(want) {
		t.Errorf("reading without a connection: %v\n%s", err, core.Brief(got))
	}
	if l, err := d.svc.List(ctx, core.ListFilter{Query: "ünïcode"}); err != nil || len(l.Items) != 5 {
		t.Errorf("searching without a connection: %+v, %v", l, err)
	}
	if it, err := d.svc.Update(ctx, ids[0], core.UpdateInput{Tags: &[]string{"x"}, Author: sam}); err != nil || !slices.Equal(it.Tags, []string{"x"}) {
		t.Errorf("saving without a connection: %v", err)
	}

	// The same after a start without a connection.
	d.stop()
	d.start()
	if title(t, d.svc, ids[0]) == "" {
		t.Error("the list is gone after a start without a connection")
	}
	eventually(t, "a problem", func() bool { p := d.copy.Status().Problem; return p != nil && p.Code == "no_answer" })
	if d.copy.Lost() != nil {
		t.Error("the local database is reported as lost")
	}

	// It finds back by itself, and says that something changed.
	retitle(t, core.New(online), ids[0], "Changed meanwhile")
	d.line.SetOff(false)
	eventually(t, "the change", func() bool { return title(t, d.svc, ids[0]) == "Changed meanwhile" })
	eventually(t, "an event", func() bool { return len(d.ev) > 0 })
	if e := <-d.ev; e.Type != core.EventListChanged {
		t.Errorf("event: %+v", e)
	}
	d.settled()
	if p := d.copy.Status().Problem; p != nil {
		t.Errorf("still a problem: %v", p)
	}
	if it, err := core.New(online).Get(ctx, ids[0], core.GetOptions{}); err != nil || !slices.Equal(it.Tags, []string{"x"}) || it.Title != "Changed meanwhile" {
		t.Errorf("what was saved without a connection isn't online: %+v, %v", it, err)
	}
}

// Whoever saves sees it at once, and whoever is told of a change by another
// device finds it.
func TestSavesAndNotices(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	other := core.New(open(t, address))
	stop := other.Sync(slog.New(slog.DiscardHandler))
	defer stop()
	ids := testutil.Sample(t, other)
	d := newDevice(t, address)
	d.start()
	d.complete()
	eventually(t, "listening", func() bool { // the first notice that arrives shows that it listens
		retitle(t, other, ids[0], fmt.Sprint(time.Now()))
		time.Sleep(20 * time.Millisecond)
		return len(d.ev) > 0
	})

	for i := range 10 {
		made, err := d.svc.Create(ctx, core.CreateInput{Title: fmt.Sprint("Mine ", i), Summary: "S", Context: "C", Author: claude})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.svc.AddProgress(ctx, made.Item.ID, "Step", "", claude); err != nil {
			t.Fatal(err)
		}
		it, err := d.svc.Get(ctx, made.Item.ID, core.GetOptions{Progress: true, Context: true})
		if err != nil || len(it.Progress) != 2 || *it.Context != "C" {
			t.Fatalf("right after saving: %+v, %v", it, err)
		}
		if l, err := d.svc.List(ctx, core.ListFilter{Query: fmt.Sprint("Mine ", i)}); err != nil || len(l.Items) == 0 {
			t.Fatalf("not found right after saving: %v", err)
		}
	}

	for i := range 20 {
		for len(d.ev) > 0 {
			<-d.ev
		}
		name := fmt.Sprint("Theirs ", i)
		retitle(t, other, ids[1], name)
		for {
			select {
			case e := <-d.ev:
				if e.ItemID != ids[1] {
					continue
				}
			case <-time.After(10 * time.Second):
				t.Fatal("no notice")
			}
			break
		}
		if got := title(t, d.svc, ids[1]); got != name {
			t.Fatalf("told of a change, but found %q, not %q", got, name)
		}
	}
	if err := other.Delete(ctx, ids[1], sam); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the deletion", func() bool { return title(t, d.svc, ids[1]) == "" })
}

// Many write at once, on this computer and elsewhere, while the connection
// breaks and the server restarts. In the end the copy is the same.
func TestCopyStaysTheSame(t *testing.T) {
	for seed := range 3 {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			ctx := context.Background()
			address := pgtest.NewDatabase(t)
			online := open(t, address)
			other := core.New(online)
			stop := other.Sync(slog.New(slog.DiscardHandler))
			defer stop()
			ids := testutil.Sample(t, other)
			d := newDevice(t, address)
			d.start() // its first download runs while the others write

			var mu sync.Mutex
			pick := func() string { mu.Lock(); defer mu.Unlock(); return ids[rand.IntN(len(ids))] }
			made := func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() }
			stopped := make(chan struct{})
			var elsewhere, here sync.WaitGroup
			for range 2 {
				elsewhere.Go(func() {
					for range 120 {
						if err := testutil.Scribble(ctx, other, pick, made); err != nil {
							t.Errorf("a write failed: %v", err)
						}
					}
				})
			}
			go func() { elsewhere.Wait(); close(stopped) }()
			for round := 0; ; round++ {
				for range 2 {
					here.Go(func() {
						for range 10 {
							err := testutil.Scribble(ctx, d.svc, pick, made)
							// Until the copy is complete it needs the line, which breaks.
							if err != nil && d.copy.Status().Complete && !store.IsUnavailable(err) {
								t.Errorf("a write here failed: %v", err)
							}
						}
					})
				}
				here.Go(func() { time.Sleep(time.Duration(rand.IntN(30)) * time.Millisecond); d.line.Cut() })
				here.Wait()
				if round%2 == 1 {
					d.stop()
					d.start()
				}
				select {
				case <-stopped:
				default:
					continue
				}
				break
			}
			d.complete()
			d.settled()
			if _, n, err := d.copy.Queue(ctx); err != nil {
				t.Error(err)
			} else {
				t.Logf("%d changes put aside", n)
			}
			t.Logf("up to change %d", d.copy.Status().Change)
		})
	}
}

// A change here only fetches what is new, not the to-do's whole history.
func TestFetchesOnlyWhatIsNew(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	other := core.New(open(t, address))
	long := make([]byte, 60_000)
	for i := range long {
		long[i] = byte('a' + rand.IntN(26))
	}
	made, err := other.Create(ctx, core.CreateInput{Title: "Long", Summary: "S", Context: string(long), Author: claude})
	if err != nil {
		t.Fatal(err)
	}
	id := made.Item.ID
	for range 20 {
		if _, err := other.AddProgress(ctx, id, "Step", string(long[:3000]), claude); err != nil {
			t.Fatal(err)
		}
	}
	d := newDevice(t, address)
	d.start()
	d.complete()
	eventually(t, "quiet", func() bool {
		n := d.line.Received.Load()
		time.Sleep(50 * time.Millisecond)
		return n == d.line.Received.Load()
	})

	before, queries := d.line.Received.Load(), d.line.Queries.Load()
	if _, err := other.AddProgress(ctx, id, "One more", "", claude); err != nil {
		t.Fatal(err)
	}
	if ids, err := d.copy.CatchUp(ctx); err != nil || !slices.Equal(ids, []string{id}) {
		t.Fatalf("changed: %v, %v", ids, err)
	}
	if n := d.line.Received.Load() - before; n > 5000 {
		t.Errorf("one step more took %d bytes", n)
	}
	if n := d.line.Queries.Load() - queries; n > 1 {
		t.Errorf("one step more took %d queries", n)
	}
	// Steps and versions that the copy lost, or never had, are fetched.
	exec(t, d.copy.Local(), `DELETE FROM todo_for_ai.progress WHERE id IN (SELECT id FROM todo_for_ai.progress ORDER BY id LIMIT 5)`)
	exec(t, d.copy.Local(), `UPDATE todo_for_ai.context_versions SET created_at = created_at - interval '1 day'`)
	exec(t, d.copy.Local(), `INSERT INTO todo_for_ai.progress (id, item_id, at, author, step) VALUES (999999, ?, now(), '{}', 'Not online')`, id)
	if _, err := other.AddProgress(ctx, id, "And one", "", claude); err != nil {
		t.Fatal(err)
	}
	if _, err := d.copy.CatchUp(ctx); err != nil {
		t.Fatal(err)
	}
	testutil.Same(t, "the copy", testutil.Rows(t, d.copy.Local().Reader()), testutil.Rows(t, open(t, address).Reader()))
}

func TestFetchesTheListAgain(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	online := open(t, address)
	ids := testutil.Sample(t, core.New(online))
	d := newDevice(t, address)
	d.start()
	d.complete()
	check := func(t *testing.T) {
		t.Helper()
		if _, err := d.copy.CatchUp(ctx); err != nil {
			t.Fatal(err)
		}
		testutil.Same(t, "the copy", testutil.Rows(t, d.copy.Local().Reader()), testutil.Rows(t, online.Reader()))
	}
	unseen := func() { // a change that the numbers don't tell of
		exec(t, online, `ALTER TABLE todo_for_ai.items DISABLE TRIGGER note_change;
			UPDATE todo_for_ai.items SET title = title || '!'; DELETE FROM todo_for_ai.items WHERE id = '`+ids[5]+`';
			ALTER TABLE todo_for_ai.items ENABLE TRIGGER note_change`)
	}
	t.Run("an earlier state of the list", func(t *testing.T) {
		unseen()
		exec(t, online, `UPDATE todo_for_ai.list_state SET last_change = 5`)
		check(t)
	})
	t.Run("another list", func(t *testing.T) {
		unseen()
		exec(t, online, `UPDATE todo_for_ai.list_state SET list_id = 'other', last_change = last_change + 100`)
		check(t)
	})
	t.Run("the copy was upgraded", func(t *testing.T) {
		unseen()
		d.stop()
		d.start()
		exec(t, d.copy.Local(), `UPDATE todo_replica.state SET schema = 3`)
		check(t)
	})
	t.Run("the copy doesn't fit", func(t *testing.T) {
		exec(t, d.copy.Local(), `INSERT INTO todo_for_ai.projects (id, name, git_remote, created_at) VALUES ('pr_wrong', 'Wrong', 'github.com/example/new', now())`)
		if _, err := core.New(online).CreateProject(ctx, "New", "https://github.com/example/new"); err != nil {
			t.Fatal(err)
		}
		check(t)
	})
	t.Run("the copy can't be opened", func(t *testing.T) {
		exec(t, d.copy.Local(), `UPDATE todo_for_ai.schema_version SET version = 99`)
		d.stop()
		d.start()
		d.complete()
		check(t)
	})
	t.Run("an empty list", func(t *testing.T) {
		for len(d.ev) > 0 {
			<-d.ev
		}
		exec(t, online, `ALTER TABLE todo_for_ai.items DISABLE TRIGGER note_change; DELETE FROM todo_for_ai.items;
			ALTER TABLE todo_for_ai.items ENABLE TRIGGER note_change; UPDATE todo_for_ai.list_state SET list_id = 'empty'`)
		before := replica.SetLookAgain(0)
		defer replica.SetLookAgain(before)
		eventually(t, "the empty list, by reading alone", func() bool { return title(t, d.svc, ids[0]) == "" })
		eventually(t, "an event", func() bool { return len(d.ev) > 0 })
	})
}

func TestNewerOnlineList(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	online := open(t, address)
	ids := testutil.Sample(t, core.New(online))
	d := newDevice(t, address)
	d.start()
	d.complete()
	for _, change := range []string{
		`UPDATE todo_for_ai.schema_version SET version = 99`,
		`ALTER TABLE todo_for_ai.changes RENAME TO other`, // and the question doesn't fit any more
	} {
		exec(t, online, change)
		if _, err := d.copy.CatchUp(ctx); !errors.Is(err, store.ErrNewerSchema) {
			t.Errorf("err = %v", err)
		}
		if p := d.copy.Status().Problem; p == nil || p.Code != "newer_version" {
			t.Errorf("problem: %+v", p)
		}
		if title(t, d.svc, ids[0]) == "" {
			t.Error("the list can't be read any more")
		}
	}
	eventually(t, "quiet", func() bool { // one more look may be under way
		n := d.line.Queries.Load()
		time.Sleep(100 * time.Millisecond)
		return n == d.line.Queries.Load()
	})
	// Trying again and again would keep the database awake. After two or
	// three other problems the next try is 2 or 4 seconds later.
	n := d.line.Queries.Load()
	time.Sleep(4500 * time.Millisecond)
	if d.line.Queries.Load() != n {
		t.Error("it keeps asking")
	}
}

// A connection that died without a word doesn't stop it for good.
func TestSilentConnection(t *testing.T) {
	before := replica.SetStall(300 * time.Millisecond)
	defer replica.SetStall(before)
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	online := open(t, address)
	ids := testutil.Sample(t, core.New(online))
	d := newDevice(t, address)
	defer d.stop() // before the time is set back
	d.start()
	d.complete()
	d.line.SetSilent(true)
	if _, err := d.copy.CatchUp(ctx); err == nil {
		t.Fatal("caught up without a connection")
	}
	if p := d.copy.Status().Problem; p == nil || p.Code != "no_answer" {
		t.Errorf("problem: %+v", p)
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := d.copy.CatchUp(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	retitle(t, core.New(online), ids[0], "After the silence")
	d.line.SetSilent(false)
	eventually(t, "the change", func() bool { return title(t, d.svc, ids[0]) == "After the silence" })
}

// What is saved while the copy is fetched for the first time is there when
// the copy is read.
func TestSaveDuringTheFirstDownload(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	testutil.Sample(t, core.New(open(t, address)))
	d := newDevice(t, address)
	d.line.Trip.Store(int64(10 * time.Millisecond))
	d.start()
	copied := 0
	for i := 0; copied < 5; i++ {
		if i > 500 {
			t.Fatal("never complete")
		}
		made, err := d.svc.Create(ctx, core.CreateInput{Title: "Now", Summary: "S", Author: claude})
		if err != nil {
			t.Fatal(err)
		}
		if d.copy.Status().Complete {
			copied++
		}
		if title(t, d.svc, made.Item.ID) != "Now" {
			t.Fatalf("to-do %d was saved and isn't there (copy complete: %v)", i, d.copy.Status().Complete)
		}
	}
}

func TestCopiesAreSeparate(t *testing.T) {
	address := pgtest.NewDatabase(t)
	neon := "postgresql://me:secret@ep-a-1.c-2.eu.aws.neon.tech/db?sslmode=require"
	a, err := store.Identity(neon)
	if err != nil || strings.Contains(a, "secret") {
		t.Fatalf("%q, %v", a, err)
	}
	for same, other := range map[string]bool{
		strings.Replace(neon, "ep-a-1.", "ep-a-1-pooler.", 1): true,
		strings.Replace(neon, "secret", "changed", 1):         true,
		strings.Replace(neon, "ep-a-1", "ep-b-2", 1):          false,
		strings.Replace(neon, "/db", "/db2", 1):               false,
		strings.Replace(neon, "me:", "you:", 1):               false,
	} {
		if b, err := store.Identity(same); err != nil || (a == b) != other {
			t.Errorf("%q and %q, %v", a, b, err)
		}
	}
	// The database of a list that is only on this computer stays as it is.
	d := newDevice(t, address)
	exec(t, open(t, address), `CREATE TABLE todo_for_ai.mine (x int)`)
	d.start()
	d.complete()
	var n int
	if err := d.copy.Local().Reader().QueryRowContext(context.Background(),
		`SELECT count(*) FROM pg_catalog.pg_tables WHERE tablename = 'mine'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the copy is in the other list's database: %d, %v", n, err)
	}
}

// Something is saved when the online list was read already but the answer is
// still on its way. Whoever saved it must not find the list without it.
func TestSavedWhileTheAnswerIsOnItsWay(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	other := core.New(open(t, address))
	const size = 60_000
	big := func(letter string) string { // no other answer is as long
		return strings.Repeat(letter, size)
	}
	made, err := other.Create(ctx, core.CreateInput{Title: "One", Summary: "S", Context: big("x"), Author: claude})
	if err != nil {
		t.Fatal(err)
	}
	id := made.Item.ID
	d := newDevice(t, address)
	d.line.Trip.Store(int64(200 * time.Millisecond))
	onItsWay := func(before int64) {
		t.Helper()
		eventually(t, "the answer", func() bool { return d.line.Received.Load() > before+size })
	}

	d.start()
	onItsWay(0)
	if d.copy.Status().Complete {
		t.Fatal("the answer is here already")
	}
	retitle(t, other, id, "Two")
	if _, err := d.copy.CatchUp(ctx); !errors.Is(err, core.ErrCopyNotComplete) {
		t.Fatalf("err = %v", err)
	}
	d.complete()
	if got := title(t, d.svc, id); got != "Two" {
		t.Errorf("after the first download: %q", got)
	}

	if _, err := d.copy.CatchUp(ctx); err != nil { // nothing else is on its way
		t.Fatal(err)
	}
	if _, err := other.UpdateContext(ctx, id, big("y"), core.ContextReplace, nil, claude); err != nil {
		t.Fatal(err)
	}
	before := d.line.Received.Load()
	first := make(chan error, 1)
	go func() { _, err := d.copy.CatchUp(ctx); first <- err }()
	onItsWay(before)
	retitle(t, other, id, "Three")
	if _, err := d.copy.CatchUp(ctx); err != nil {
		t.Fatal(err)
	}
	if got := title(t, d.svc, id); got != "Three" {
		t.Errorf("after catching up: %q", got)
	}
	if err := <-first; err != nil {
		t.Error(err)
	}
}

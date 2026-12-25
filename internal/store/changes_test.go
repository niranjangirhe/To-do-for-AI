package store_test

import (
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"io"
	"maps"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// The tests in this file also run against online databases:
//
//	TODO_TEST_ONLINE=/path/to/file go test ./internal/store -run 'TestBackup|TestChanges' -v
//
// The file has one address per line; empty lines and lines with # don't
// count. Neon's and Supabase's other kinds of connection are tried with the
// same address. The tests DELETE the list there, so they refuse a database
// with a list that they didn't make themselves.

var (
	claude = core.Author{Type: core.AuthorAgent, Name: "claude-code", SessionID: "s1", SessionName: "Plan “the” shop"}
	sam    = core.Author{Type: core.AuthorHuman, Name: "sam"}
)

// everywhere runs fn for a new local database, and for each online one.
func everywhere(t *testing.T, fn func(t *testing.T, fresh func(*testing.T) string)) {
	t.Run("local", func(t *testing.T) { fn(t, func(t *testing.T) string { return pgtest.NewDatabase(t) }) })
	file := os.Getenv("TODO_TEST_ONLINE")
	if file == "" {
		return
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for name, address := range ways(t, line) {
			t.Run(name, func(t *testing.T) { fn(t, func(t *testing.T) string { return emptyOnline(t, address) }) })
		}
	}
}

// ways returns the kinds of connection of a provider: straight to Postgres,
// or through a pooler that gives each session or each transaction one.
func ways(t *testing.T, address string) map[string]string {
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal("a line of the file isn't an address") // the error would show the password
	}
	with := func(host, port string) string {
		w := *u
		w.Host = host
		if port != "" {
			w.Host += ":" + port
		}
		return w.String()
	}
	host := u.Hostname()
	first, rest, _ := strings.Cut(host, ".")
	switch provider := store.Provider(host); {
	case provider == "Neon":
		first = strings.TrimSuffix(first, "-pooler")
		return map[string]string{"Neon direct": with(first+"."+rest, u.Port()), "Neon pooler": with(first+"-pooler."+rest, u.Port())}
	case provider == "Supabase" && strings.Contains(host, "pooler"):
		return map[string]string{"Supabase session pooler": with(host, "5432"), "Supabase transaction pooler": with(host, "6543")}
	case provider != "":
		return map[string]string{provider: address}
	}
	return map[string]string{"online": address}
}

const madeByTest = "made by a test of To-do for AI"

// emptyOnline deletes what an earlier test left. Only what a test made.
func emptyOnline(t *testing.T, address string) string {
	t.Helper()
	db := raw(t, address)
	clear := func() error {
		var there bool
		var comment string
		if err := db.QueryRow(`SELECT count(*) > 0, COALESCE(max(obj_description(oid, 'pg_namespace')), '')
			FROM pg_catalog.pg_namespace WHERE nspname = 'todo_for_ai'`).Scan(&there, &comment); err != nil {
			return err
		}
		if there && comment != madeByTest {
			return errors.New("there is a list in this database that no test made; use an empty one")
		}
		_, err := db.Exec(`DROP SCHEMA IF EXISTS todo_for_ai CASCADE`)
		return err
	}
	if err := clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE SCHEMA todo_for_ai; COMMENT ON SCHEMA todo_for_ai IS '` + madeByTest + `'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := clear(); err != nil {
			t.Error(err)
		}
	})
	return address
}

func raw(t *testing.T, address string) *sql.DB {
	t.Helper()
	cfg, err := store.ParseAddress(address)
	if err != nil {
		t.Fatal(err)
	}
	db := store.Raw(cfg)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestBackupUpgradeAndRestore(t *testing.T) {
	everywhere(t, func(t *testing.T, fresh func(*testing.T) string) {
		ctx := context.Background()
		address, dir := fresh(t), filepath.Join(t.TempDir(), "backups")
		old, err := store.OpenAt(ctx, address, 3)
		if err != nil {
			t.Fatal(err)
		}
		defer old.Close()
		ids := testutil.Sample(t, core.New(old))
		before := testutil.Rows(t, old.Reader())

		db, err := store.OpenWithBackup(ctx, address, dir)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Same(t, "after the upgrade", testutil.Rows(t, db.Reader()), before)
		files, _ := os.ReadDir(dir)
		if len(files) != 1 || db.Backup != filepath.Join(dir, files[0].Name()) || !strings.Contains(db.Backup, "-v3-") {
			t.Fatalf("backups: %v, %q", files, db.Backup)
		}
		if info, _ := files[0].Info(); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("others may read the backup: %v", info.Mode())
		}
		backup := db.Backup
		// Everything that was there is change 1.
		var list string
		var last, items, projects int
		state := `SELECT list_id, last_change, (SELECT count(*) FROM todo_for_ai.changes WHERE kind = 'item' AND change = 1 AND NOT deleted),
			(SELECT count(*) FROM todo_for_ai.changes WHERE kind = 'project' AND change = 1 AND NOT deleted) FROM todo_for_ai.list_state`
		if err := db.Reader().QueryRowContext(ctx, state).Scan(&list, &last, &items, &projects); err != nil {
			t.Fatal(err)
		}
		if list == "" || last != 1 || items != 6 || projects != 1 {
			t.Errorf("list %q, change %d, %d items, %d projects", list, last, items, projects)
		}
		db.Close()

		// Not again when there is nothing to upgrade.
		if db, err = store.OpenWithBackup(ctx, address, dir); err != nil {
			t.Fatal(err)
		}
		db.Close()
		if files, _ := os.ReadDir(dir); db.Backup != "" || len(files) != 1 {
			t.Errorf("a second backup: %v", files)
		}

		// Never over other to-dos.
		if _, err := store.Restore(ctx, address, backup); !errors.Is(err, store.ErrListNotEmpty) {
			t.Fatalf("restored over a list: %v", err)
		}
		testutil.Same(t, "after refusing", testutil.Rows(t, old.Reader()), before)

		address = fresh(t)
		n, err := store.Restore(ctx, address, backup)
		if err != nil || n != 6 {
			t.Fatalf("restored %d: %v", n, err)
		}
		if db, err = store.Open(ctx, address); err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		testutil.Same(t, "after restoring", testutil.Rows(t, db.Reader()), before)
		again := ""
		if err := db.Reader().QueryRowContext(ctx, state).Scan(&again, &last, &items, &projects); err != nil {
			t.Fatal(err)
		}
		if again == list || items != 6 {
			t.Errorf("the restored list has the id %q (before: %q) and %d items", again, list, items)
		}
		// It goes on like any other.
		if _, err := core.New(db).AddProgress(ctx, ids[0], "Next", "", claude); err != nil {
			t.Fatal(err)
		}
	})
}

func TestBackupMustSucceed(t *testing.T) {
	ctx := context.Background()
	address, dir := pgtest.NewDatabase(t), t.TempDir()
	old, err := store.OpenAt(ctx, address, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	testutil.Sample(t, core.New(old))
	blocked := filepath.Join(dir, "a-file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = store.OpenWithBackup(ctx, address, filepath.Join(blocked, "backups"))
	if p := store.AsProblem(err); p == nil || p.Code != "no_backup" {
		t.Fatalf("err = %v", err)
	}
	var v int
	if err := old.Reader().QueryRowContext(ctx, `SELECT version FROM todo_for_ai.schema_version`).Scan(&v); err != nil || v != 3 {
		t.Fatalf("upgraded without a backup: version %d, %v", v, err)
	}
	// An upgrade that fails leaves the list as it was, and no file.
	if _, err := raw(t, address).Exec(`CREATE TABLE todo_for_ai.applied_ops (in_the_way int)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.OpenWithBackup(ctx, address, dir); err == nil {
		t.Fatal("the upgrade should have failed")
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 1 {
		t.Errorf("left behind: %v", files)
	}
}

func TestRestoreRefusesDamagedFiles(t *testing.T) {
	ctx := context.Background()
	from, dir := pgtest.NewDatabase(t), t.TempDir()
	old, err := store.OpenAt(ctx, from, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw(t, from).Exec(`INSERT INTO todo_for_ai.items (id, kind, title, status, created_by, updated_by, created_at, updated_at)
		VALUES ('td_old001', 'todo', 'From 0.5', 'open', '{}', '{}', now(), now())`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := store.OpenWithBackup(ctx, from, dir)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	text := unzip(t, db.Backup)
	lines := strings.SplitAfter(text, "\n")
	to := pgtest.NewDatabase(t)
	for name, bad := range map[string]string{
		"empty":        "",
		"no end":       strings.Join(lines[:len(lines)-2], ""),
		"a row less":   lines[0] + strings.Join(lines[2:], ""),
		"cut":          text[:len(text)-5],
		"other JSON":   "{}\n",
		"no JSON":      "hello\n",
		"other table":  strings.Replace(text, `"table":"items"`, `"table":"changes"`, 1),
		"newer format": strings.Replace(text, `_backup":1`, `_backup":2`, 1),
		"newer list":   strings.Replace(text, `"schema":1`, `"schema":99`, 1),
	} {
		path := filepath.Join(dir, "bad")
		zip(t, path, bad)
		if n, err := store.Restore(ctx, to, path); err == nil {
			t.Errorf("%s: restored %d", name, n)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "plain"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Restore(ctx, to, filepath.Join(dir, "plain")); !errors.Is(err, store.ErrBadBackup) {
		t.Errorf("not zipped: %v", err)
	}
	// None of them left anything, and the good one works, also from schema 1
	// and into a list that is there but empty.
	if r, err := store.Check(ctx, to); err != nil || r.HasList {
		t.Fatalf("after bad files: %+v, %v", r, err)
	}
	empty, err := store.Open(ctx, to)
	if err != nil {
		t.Fatal(err)
	}
	defer empty.Close()
	if n, err := store.Restore(ctx, to, db.Backup); err != nil || n != 1 {
		t.Fatalf("restored %d: %v", n, err)
	}
}

func unzip(t *testing.T, path string) string {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(bufio.NewReader(f))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func zip(t *testing.T, path, text string) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	_, err = io.WriteString(z, text)
	if err := errors.Join(err, z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
}

// One transaction gets one number, and everything it touched gets it.
func TestChangesAreNumbered(t *testing.T) {
	everywhere(t, func(t *testing.T, fresh func(*testing.T) string) {
		ctx := context.Background()
		db, err := store.Open(ctx, fresh(t))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		svc := core.New(db)
		last := func() (n int) {
			t.Helper()
			if err := db.Reader().QueryRowContext(ctx, `SELECT last_change FROM todo_for_ai.list_state`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		// step runs one write and says which to-dos and projects it changed;
		// "-" marks a deleted one.
		step := func(what string, want []string, fn func() error) {
			t.Helper()
			n := last()
			if err := fn(); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			if got := last(); got != n+1 {
				t.Errorf("%s: from change %d to %d", what, n, got)
			}
			rows, err := db.Reader().QueryContext(ctx, `SELECT id || CASE WHEN deleted THEN '-' ELSE '' END FROM todo_for_ai.changes WHERE change > ?`, n)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var got []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					t.Fatal(err)
				}
				got = append(got, id)
			}
			slices.Sort(got)
			slices.Sort(want)
			if err := rows.Err(); err != nil || !slices.Equal(got, want) {
				t.Errorf("%s changed %v, not %v (%v)", what, got, want, err)
			}
		}
		var project *core.Project
		if project, err = svc.CreateProject(ctx, "Shop", ""); err != nil {
			t.Fatal(err)
		}
		create := func(title string, links ...core.LinkInput) string {
			t.Helper()
			made, err := svc.Create(ctx, core.CreateInput{Title: title, Summary: "S", Context: "C", Tags: []string{"x"}, Links: links, Author: claude})
			if err != nil {
				t.Fatal(err)
			}
			return made.Item.ID
		}
		a, b := create("A"), create("B")
		var c string
		n := last()
		c = create("C", core.LinkInput{Relation: "parent", ID: a})
		if last() != n+1 {
			t.Errorf("creating took %d numbers", last()-n)
		}
		step("link", []string{b, c}, func() error {
			_, err := svc.Update(ctx, b, core.UpdateInput{Link: []core.LinkInput{{Relation: "after", ID: c}}, Author: sam})
			return err
		})
		high := core.Priority("high")
		step("priority", []string{a}, func() error { _, err := svc.Update(ctx, a, core.UpdateInput{Priority: &high, Author: sam}); return err })
		step("tags", []string{a}, func() error {
			_, err := svc.Update(ctx, a, core.UpdateInput{Tags: &[]string{"y", "z"}, Author: sam})
			return err
		})
		step("project", []string{a}, func() error {
			_, err := svc.Update(ctx, a, core.UpdateInput{ProjectID: &project.ID, Author: sam})
			return err
		})
		step("context", []string{a}, func() error { _, err := svc.UpdateContext(ctx, a, "D", core.ContextAppend, nil, claude); return err })
		step("progress", []string{a}, func() error { _, err := svc.AddProgress(ctx, a, "Step", "", claude); return err })
		step("pull", []string{a}, func() error { _, err := svc.Pull(ctx, a, claude); return err })
		var q *core.Question
		step("ask", []string{a}, func() (err error) { q, err = svc.Ask(ctx, a, "Q?", claude); return err })
		step("answer", []string{a}, func() error { _, err := svc.Answer(ctx, q.ID, "A", sam); return err })
		step("ask again", []string{a}, func() (err error) { q, err = svc.Ask(ctx, a, "R?", claude); return err })
		step("withdraw", []string{a}, func() error { _, err := svc.Withdraw(ctx, q.ID, claude); return err })
		step("convert", []string{b}, func() error { _, err := svc.Convert(ctx, b, core.Kind("handoff"), sam); return err })
		step("complete", []string{a}, func() error { _, err := svc.Complete(ctx, a, "Done", claude); return err })
		// The links go with it, which the items at their other ends show.
		step("delete", []string{a, b, c + "-"}, func() error { return svc.Delete(ctx, c, sam) })
		step("new project", nil, func() error {
			p, err := svc.CreateProject(ctx, "Other", "")
			if err == nil {
				var kind string
				err = db.Reader().QueryRowContext(ctx, `SELECT kind FROM todo_for_ai.changes WHERE id = ? AND change = (SELECT last_change FROM todo_for_ai.list_state)`, p.ID).Scan(&kind)
				if err == nil && kind != "project" {
					err = errors.New(kind)
				}
				_, _ = db.Reader().ExecContext(ctx, `UPDATE todo_for_ai.changes SET change = 0 WHERE id = ?`, p.ID) // not in step's own look
			}
			return err
		})
		// What didn't happen has no number.
		n = last()
		undo := errors.New("undo")
		if err := db.Write(ctx, func(tx store.Querier) error {
			if _, err := tx.ExecContext(ctx, `UPDATE todo_for_ai.items SET title = 'X' WHERE id = ?`, a); err != nil {
				return err
			}
			return undo
		}); !errors.Is(err, undo) || last() != n {
			t.Errorf("after undoing: %v, change %d, not %d", err, last(), n)
		}
	})
}

// A device that only ever asks "what changed after number N?" ends up with
// the same list, however many write at the same time, also while the list is
// being upgraded and by a server that knows nothing of numbers.
func TestChangesReachAFollower(t *testing.T) {
	everywhere(t, func(t *testing.T, fresh func(*testing.T) string) {
		ctx, stop := context.WithCancel(context.Background())
		address := fresh(t)
		// Opened before the upgrade, as by a server of 0.6.
		old, err := store.OpenAt(ctx, address, 3)
		if err != nil {
			t.Fatal(err)
		}
		defer old.Close()
		ids := testutil.Sample(t, core.New(old))

		writers, steps := 6, 60
		if !strings.HasSuffix(t.Name(), "/local") {
			writers, steps = 4, 12
		}
		var mu sync.Mutex
		pick := func() string { mu.Lock(); defer mu.Unlock(); return ids[rand.IntN(len(ids))] }
		var writing sync.WaitGroup
		var done atomic.Int64
		var upgraded atomic.Bool
		defer func() { stop(); writing.Wait() }()
		for range writers {
			writing.Go(func() {
				svc := core.New(old)
				// However long the upgrade takes, some writes come after it.
				for before, after := 0, 0; before+after < steps || after < 5; {
					if ctx.Err() != nil {
						return
					}
					if upgraded.Load() {
						after++
					} else {
						before++
					}
					if err := testutil.Scribble(ctx, svc, pick, func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() }); err != nil && ctx.Err() == nil {
						t.Errorf("a write failed: %v", err)
					}
					done.Add(1)
				}
			})
		}
		for done.Load() < int64(writers) { // some before the upgrade, most after
			time.Sleep(time.Millisecond)
		}
		began := time.Now()
		db, err := store.OpenWithBackup(ctx, address, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		upgraded.Store(true)
		t.Logf("the upgrade took %v", time.Since(began))
		f := &follower{rows: map[string]map[string]string{}}
		finished := make(chan struct{})
		go func() { writing.Wait(); close(finished) }()
		looks := 0
		for over := false; !over; looks++ {
			select {
			case <-finished:
				over = true // one last look after this
			default:
			}
			f.look(t, db)
			if t.Failed() {
				return
			}
		}
		if looks < 3 {
			t.Errorf("only %d looks", looks)
		}
		got := map[string]string{}
		for _, rows := range f.rows {
			maps.Copy(got, rows)
		}
		want := testutil.Rows(t, db.Reader())
		maps.DeleteFunc(want, func(k, _ string) bool { return strings.HasPrefix(k, "item_search ") })
		testutil.Same(t, "the follower", got, want)
		t.Logf("%d writes, %d looks, up to change %d", done.Load(), looks, f.last)
	})
}

// follower is a copy of a list that is kept up to date by number.
type follower struct {
	last int64
	rows map[string]map[string]string // "item td_…" → its rows, as testutil.Rows names them
}

func (f *follower) look(t *testing.T, db *store.DB) {
	t.Helper()
	ctx := context.Background()
	err := db.Snapshot(ctx, func(tx store.Querier) error {
		var last int64
		if err := tx.QueryRowContext(ctx, `SELECT last_change FROM todo_for_ai.list_state`).Scan(&last); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			WITH c AS (SELECT kind, id, deleted FROM todo_for_ai.changes WHERE change > ?)
			SELECT kind, id, '', '' FROM c
			UNION ALL SELECT 'project', p.id, 'projects ' || p.id, row_to_json(p)::text FROM todo_for_ai.projects p JOIN c ON c.kind = 'project' AND c.id = p.id AND NOT c.deleted
			UNION ALL SELECT 'item', i.id, 'items ' || i.id, row_to_json(i)::text FROM todo_for_ai.items i JOIN c ON c.kind = 'item' AND c.id = i.id AND NOT c.deleted
			UNION ALL SELECT 'item', x.item_id, 'context_versions ' || x.item_id || '/' || x.version, row_to_json(x)::text FROM todo_for_ai.context_versions x JOIN c ON c.kind = 'item' AND c.id = x.item_id
			UNION ALL SELECT 'item', x.item_id, 'progress ' || x.id, row_to_json(x)::text FROM todo_for_ai.progress x JOIN c ON c.kind = 'item' AND c.id = x.item_id
			UNION ALL SELECT 'item', x.item_id, 'tags ' || x.item_id || '/' || x.tag, row_to_json(x)::text FROM todo_for_ai.tags x JOIN c ON c.kind = 'item' AND c.id = x.item_id
			UNION ALL SELECT 'item', x.item_id, 'questions ' || x.id, row_to_json(x)::text FROM todo_for_ai.questions x JOIN c ON c.kind = 'item' AND c.id = x.item_id
			UNION ALL SELECT 'item', c.id, 'links ' || x.from_id || '/' || x.to_id, row_to_json(x)::text FROM todo_for_ai.links x JOIN c ON c.kind = 'item' AND c.id IN (x.from_id, x.to_id)`, f.last)
		if err != nil {
			return err
		}
		defer rows.Close()
		fresh := map[string]map[string]string{}
		for rows.Next() {
			var kind, id, key, row string
			if err := rows.Scan(&kind, &id, &key, &row); err != nil {
				return err
			}
			of := kind + " " + id
			if fresh[of] == nil {
				fresh[of] = map[string]string{}
			}
			if key != "" {
				fresh[of][key] = row
			}
		}
		maps.Copy(f.rows, fresh)
		f.last = last
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
}

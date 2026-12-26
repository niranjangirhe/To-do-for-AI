package main

// The real program under what goes wrong on real computers: killed at any
// moment, a changed password, a full disk, an older version on another
// computer.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// computer is a running server of the program.
type computer struct {
	*program
	cfg    *config.Config
	server *exec.Cmd
	log    bytes.Buffer
}

func newComputer(t *testing.T, p *program, online, sync string) *computer {
	t.Helper()
	cfg, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL, cfg.Sync = online, sync
	if err := cfg.Save(p.home); err != nil {
		t.Fatal(err)
	}
	return &computer{program: p, cfg: cfg}
}

func (c *computer) start() {
	c.t.Helper()
	c.server = exec.Command(c.bin, "serve", "--quiet")
	c.server.Env = c.env
	if err := c.server.Start(); err != nil {
		c.t.Fatal(err)
	}
}

// kill ends the server as a power cut would, with or without its Postgres.
func (c *computer) kill(postgresToo bool) {
	if postgresToo {
		c.killPostgres()
	}
	_ = c.server.Process.Kill()
	_ = c.server.Wait()
}

func (c *computer) killPostgres() {
	if b, err := os.ReadFile(filepath.Join(c.home, "postgres", "data", "postmaster.pid")); err == nil {
		if pid, err := strconv.Atoi(strings.SplitN(string(b), "\n", 2)[0]); err == nil && pid > 1 {
			if pg, err := os.FindProcess(pid); err == nil {
				_ = pg.Kill()
			}
		}
	}
}

func (c *computer) stop() {
	c.t.Helper()
	if _, ok := c.run("", "server", "stop"); !ok {
		c.t.Error("the server doesn't stop")
	}
	_ = c.server.Wait()
}

// anOnlineList is an empty database for a list, on this computer or, with
// TODO_TEST_ONLINE_EMPTY, the online one whose address is in that file. A
// database that has a list already is refused.
func anOnlineList(t *testing.T) string {
	t.Helper()
	file := os.Getenv("TODO_TEST_ONLINE_EMPTY")
	if file == "" {
		return pgtest.NewDatabase(t)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	address := strings.TrimSpace(string(b))
	r, err := store.Check(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	if r.HasList {
		t.Fatal("this database has a list; give one that is empty")
	}
	return address
}

// pause is between random changes. A real online database takes about one
// change per second.
func pause(d time.Duration) {
	if os.Getenv("TODO_TEST_ONLINE_EMPTY") != "" {
		d *= 60
	}
	time.Sleep(d)
}

// call returns the status, or 0 without an answer. into may be nil.
func (c *computer) call(method, path string, body, into any) int {
	status, text := c.answer(method, path, body)
	if into != nil && status > 0 && status < 300 {
		if err := json.Unmarshal(text, into); err != nil {
			c.t.Errorf("%s %s: %v", method, path, err)
		}
	}
	return status
}

func (c *computer) answer(method, path string, body any) (int, []byte) {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	q, _ := http.NewRequest(method, c.cfg.LocalURL()+"/api/v1/"+path, bytes.NewReader(b))
	q.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	q.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(q)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	text, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, nil
	}
	return res.StatusCode, text
}

func (c *computer) sync() (v replica.View) {
	c.call("GET", "sync", nil, &v)
	return v
}

// until waits until what is true, looking often enough to cause exchanges.
func (c *computer) until(what string, is func() bool) {
	c.t.Helper()
	limit := time.Minute
	if os.Getenv("TODO_TEST_ONLINE_EMPTY") != "" {
		limit = 6 * time.Minute // there can be hundreds of changes to send
	}
	for end := time.Now().Add(limit); !is(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			c.t.Fatalf("not in time: %s; %+v", what, c.sync())
		}
	}
}

// synced waits until everything is online and nothing is left to fetch.
func (c *computer) synced() {
	c.t.Helper()
	c.until("synced", func() bool {
		var v replica.View
		return c.call("POST", "sync?wait=10", nil, &v) == http.StatusOK && v.State == replica.StateSynced && v.Waiting == 0
	})
}

// rows reads the copy of the list at online, with the server stopped.
func (c *computer) rows(online string) map[string]string {
	c.t.Helper()
	ctx := context.Background()
	c.t.Setenv(localpg.EnvBinaries, pgtest.Binaries(c.t))
	admin, done, err := localpg.Connect(ctx, c.home, localpg.Options{})
	if err != nil {
		c.t.Fatal(err)
	}
	defer done()
	u, _ := url.Parse(admin)
	u.Path = "/" + replica.CopyOf(online)
	db, err := store.Open(ctx, u.String())
	if err != nil {
		c.t.Fatal(err)
	}
	defer db.Close()
	return testutil.Rows(c.t, db.Reader())
}

// change makes one random change. note is unique; it returns the to-do if the
// server said that a step with this note was saved in it.
func (c *computer) change(pick func() string, made func(string), note string) (saved string) {
	item := pick()
	id := "items/" + item
	switch rand.IntN(9) {
	case 0:
		var r core.CreateResult
		if c.call("POST", "items", map[string]any{"title": "New " + note, "summary": "S",
			"repo": fmt.Sprintf("https://github.com/example/p%d", rand.IntN(3))}, &r) < 300 && r.Item != nil {
			made(r.Item.ID)
		}
	case 1:
		if rand.IntN(3) == 0 {
			c.call("DELETE", id, nil, nil)
		}
	case 2:
		c.call("PATCH", id, map[string]any{"link": []core.LinkInput{{Relation: "related", ID: pick()}}}, nil)
	case 3:
		c.call("PATCH", id, map[string]any{"title": "Title " + note, "tags": []string{note}}, nil)
	case 4:
		c.call("PUT", id+"/context", map[string]any{"context": "Context " + note, "mode": "append"}, nil)
	case 5:
		c.call("POST", id+"/questions", map[string]any{"question": note + "?"}, nil)
	case 6:
		c.call("POST", id+"/complete", map[string]any{"note": note}, nil)
	default:
		if n := c.call("POST", id+"/progress", map[string]any{"step": "Mine", "note": note}, nil); n >= 200 && n < 300 {
			return item
		}
	}
	return ""
}

// Two computers with random changes on both, whose servers are killed at any
// moment. In the end all three lists are the same, and no saved step is lost
// or there twice.
func TestKilledAnywhere(t *testing.T) {
	ctx := context.Background()
	online := anOnlineList(t)
	there, err := store.Open(ctx, online)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()
	list := core.New(there)
	var ids []string
	for range 5 { // enough for a first download that takes a moment
		ids = append(ids, testutil.Sample(t, list)...)
	}
	var mu sync.Mutex
	pick := func() string { mu.Lock(); defer mu.Unlock(); return ids[rand.IntN(len(ids))] }
	made := func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() }
	saved := map[string]string{} // note → to-do

	computers := []*computer{newComputer(t, newProgram(t), online, "on"), newComputer(t, newProgram(t), online, "on")}
	var kills sync.WaitGroup
	for n, c := range computers {
		kills.Go(func() {
			for round := range 9 {
				c.start()
				if round == 3 {
					// On a slow computer every kill until now came before
					// there was a database; from here on there is one.
					c.until("open", func() bool { return c.call("GET", "projects", nil, nil) == http.StatusOK })
				}
				end := make(chan struct{})
				var writers sync.WaitGroup
				for w := range 3 {
					writers.Go(func() {
						for i := 0; ; i++ {
							select {
							case <-end:
								return
							default:
							}
							note := fmt.Sprintf("n%d-%d-%d-%d.", n, round, w, i)
							if id := c.change(pick, made, note); id != "" {
								mu.Lock()
								saved[note] = id
								mu.Unlock()
							}
							pause(time.Duration(rand.IntN(15)) * time.Millisecond)
						}
					})
				}
				time.Sleep(time.Duration(200+rand.IntN(2500)) * time.Millisecond)
				pause(80 * time.Millisecond) // about 5 s online
				c.kill(round%3 == 1 && runtime.GOOS != "windows")
				close(end)
				writers.Wait()
			}
			c.start()
		})
	}
	kills.Wait()
	if t.Failed() {
		return
	}
	for range 2 { // what the second sends last, the first has to get
		for _, c := range computers {
			c.synced()
		}
	}
	aside := 0
	for _, c := range computers {
		for _, v := range c.sync().NeedsYou {
			aside += len(v.Changes)
		}
		c.stop()
	}

	want := testutil.Rows(t, there.Reader())
	for n, c := range computers {
		testutil.Same(t, fmt.Sprint("computer ", n), c.rows(online), want)
	}
	times := map[string]int{}
	rows, err := there.Reader().QueryContext(ctx, `SELECT note FROM todo_for_ai.progress WHERE step = 'Mine'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		if times[s]++; times[s] > 1 {
			t.Errorf("%s is there twice", s)
		}
	}
	gone := 0
	for note, id := range saved {
		if times[note] > 0 {
			continue
		}
		var deleted bool
		if err := there.Reader().QueryRowContext(ctx, `SELECT deleted FROM todo_for_ai.changes WHERE kind = 'item' AND id = ?`, id).Scan(&deleted); err != nil {
			t.Fatal(err)
		}
		if gone++; !deleted {
			t.Errorf("the saved step %s of %s is lost", note, id)
		}
	}
	if len(saved) == 0 {
		t.Error("nothing was saved, so nothing was tested")
	}
	t.Logf("%d rows, %d steps saved, %d gone with their to-do, %d changes need the user", len(want), len(saved), gone, aside)
}

// The password of the online database is changed while the server runs. The
// list works on, and what was changed is sent once the new one is set.
func TestPasswordChanged(t *testing.T) {
	ctx := context.Background()
	online := pgtest.NewDatabase(t)
	owner, err := store.Open(ctx, online)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	made, err := core.New(owner).Create(ctx, core.CreateInput{Title: "One", Summary: "S", Author: core.Author{Type: core.AuthorHuman, Name: "sam"}})
	if err != nil {
		t.Fatal(err)
	}
	do := func(query string) {
		t.Helper()
		if err := owner.Write(ctx, func(tx store.Querier) error { _, err := tx.ExecContext(ctx, query); return err }); err != nil {
			t.Fatal(err)
		}
	}
	role := fmt.Sprintf("hard_%d", os.Getpid())
	do(`CREATE ROLE ` + role + ` LOGIN PASSWORD 'hunter2-old'`)
	do(`GRANT USAGE ON SCHEMA todo_for_ai TO ` + role)
	do(`GRANT ALL ON ALL TABLES IN SCHEMA todo_for_ai TO ` + role)
	do(`GRANT ALL ON ALL SEQUENCES IN SCHEMA todo_for_ai TO ` + role)
	with := func(password string) string {
		u, _ := url.Parse(online)
		u.User = url.UserPassword(role, password)
		return u.String()
	}
	c := newComputer(t, newProgram(t), with("hunter2-old"), "on")
	c.start()
	c.synced()

	do(`ALTER ROLE ` + role + ` PASSWORD 'hunter2-new'`)
	do(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = '` + role + `'`)
	if n := c.call("POST", "items/"+made.Item.ID+"/progress", map[string]any{"step": "While locked out"}, nil); n >= 300 {
		t.Errorf("a step: %d", n)
	}
	c.until("it says so", func() bool { return c.sync().State == replica.StateProblem })
	if v := c.sync(); v.Waiting != 1 || v.Problem == "" || strings.Contains(fmt.Sprint(v), "hunter2") {
		t.Errorf("%+v", v)
	}
	var l core.ListResult
	if n := c.call("GET", "items", nil, &l); n != 200 || len(l.Items) != 1 {
		t.Errorf("the list: %d, %+v", n, l)
	}
	if _, ok := c.run(with("hunter2-new"), "config", "set", "database", "online", "--stdin"); !ok {
		t.Error("the new address isn't taken")
	}
	c.synced()
	it, err := core.New(owner).Get(ctx, made.Item.ID, core.GetOptions{Progress: true})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range it.Progress {
		if s.Step == "While locked out" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the step is there %d times", n)
	}
}

// The disk is full. TODO_TEST_DISK is a folder on a small disk of its own,
// which this test fills up:
//
//	hdiutil create -size 400m -fs HFS+ -volname full full.dmg
//	hdiutil attach -nobrowse -mountpoint /some/folder full.dmg
//	TODO_TEST_DISK=/some/folder go test ./cmd/todo -run TestFullDisk -v
//
// What the server said was saved isn't lost, and it works again by itself
// when there is room.
func TestFullDisk(t *testing.T) {
	disk := os.Getenv("TODO_TEST_DISK")
	if disk == "" {
		t.Skip("set TODO_TEST_DISK to a folder on a small disk")
	}
	ctx := context.Background()
	online := pgtest.NewDatabase(t)
	there, err := store.Open(ctx, online)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()
	id := testutil.Sample(t, core.New(there))[0]
	u, _ := url.Parse(online)
	line := testutil.StartProxy(t, u.Host)
	u.Host = line.Address

	p := newProgram(t)
	home := filepath.Join(disk, "home")
	if err := os.RemoveAll(home); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(home, os.DirFS(p.home)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(home, 0o700); err != nil {
		t.Fatal(err)
	}
	p.home, p.env = home, append(p.env, "TODO_FOR_AI_HOME="+home)
	c := newComputer(t, p, u.String(), "on")
	c.start()
	c.synced()

	saved := map[string]bool{}
	step := func(note string, size int) int {
		n := c.call("POST", "items/"+id+"/progress", map[string]any{"step": "Mine", "note": note + strings.Repeat("x", size)}, nil)
		if n >= 200 && n < 300 {
			saved[note] = true
		}
		return n
	}
	for _, offline := range []bool{true, false} {
		name := map[bool]string{true: "offline", false: "online"}[offline]
		line.SetOff(offline)
		step(name+" before.", 0)
		fill, err := os.Create(filepath.Join(disk, "fill"))
		if err != nil {
			t.Fatal(err)
		}
		for size := 1 << 20; size > 0; size /= 2 {
			for {
				if _, err := fill.Write(make([]byte, size)); err != nil {
					if !isFull(err) {
						t.Fatal(err)
					}
					break
				}
			}
		}
		refused := map[int]int{}
		for i := range 20000 { // Postgres has some room of its own
			if n := step(fmt.Sprintf("%s %d.", name, i), 1500); n >= 300 || n == 0 {
				if n == http.StatusBadRequest {
					t.Fatal("the test sends something wrong")
				}
				if refused[n]++; len(refused) > 0 && refused[n] > 20 {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		n, text := c.answer("POST", "items/"+id+"/progress", map[string]any{"step": "Other", "note": strings.Repeat("y", 1500)})
		t.Logf("%s: a save then: %d %.200s", name, n, text)
		var l core.ListResult
		reading := c.call("GET", "items", nil, &l)
		t.Logf("%s: %d steps saved, refused %v; the list then: %d; %.200s", name, len(saved), refused, reading, fmt.Sprintf("%+v", c.sync()))
		if len(refused) != 1 || refused[http.StatusInsufficientStorage] == 0 {
			t.Errorf("refused: %v", refused)
		}
		if v := c.sync(); !offline && v.Problem != "" && !strings.Contains(v.Problem, "this computer is full") {
			t.Errorf("%+v", v)
		}
		if !offline { // and now Postgres crashes, and can't start again
			c.killPostgres()
			time.Sleep(3 * time.Second)
			n, text := c.answer("GET", "items", nil)
			t.Logf("without Postgres: %d %.300s", n, text)
		}
		fill.Close()
		if err := os.Remove(fill.Name()); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		c.until("it saves again", func() bool { return step(name+" after.", 0) < 300 && saved[name+" after."] })
		t.Logf("%s: it saves again after %s", name, time.Since(start).Round(time.Millisecond))
	}
	c.synced()
	c.stop()
	it, err := core.New(there).Get(ctx, id, core.GetOptions{Progress: true})
	if err != nil {
		t.Fatal(err)
	}
	times := map[string]int{}
	for _, s := range it.Progress {
		times[strings.TrimRight(s.Note, "x")]++
	}
	lost := 0
	for note := range saved {
		if times[note] == 0 {
			lost++
		}
		if times[note] > 1 && !strings.Contains(note, "after") { // that one is tried again and again
			t.Errorf("%q is there %d times", note, times[note])
		}
	}
	if lost > 0 {
		t.Errorf("%d of %d saved steps are lost", lost, len(saved))
	}
	testutil.Same(t, "the copy", c.rows(u.String()), testutil.Rows(t, there.Reader()))
}

func isFull(err error) bool { return strings.Contains(err.Error(), syscall.ENOSPC.Error()) }

// A server of an older version is running on the same online list when this
// version upgrades it, and goes on writing. TODO_TEST_OLDER is that todo,
// built from the last version with schema 3:
//
//	TODO_TEST_OLDER=/path/to/todo go test ./cmd/todo -run TestOlderVersionBeside -v
func TestOlderVersionBeside(t *testing.T) {
	bin := os.Getenv("TODO_TEST_OLDER")
	if bin == "" {
		t.Skip("set TODO_TEST_OLDER to an older todo")
	}
	online := anOnlineList(t)
	old := newProgram(t)
	old.bin = bin
	before := newComputer(t, old, online, "")
	before.start()
	var ids []string
	var mu sync.Mutex
	pick := func() string { mu.Lock(); defer mu.Unlock(); return ids[rand.IntN(len(ids))] }
	made := func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() }
	before.until("the older one works", func() bool { return before.call("GET", "items", nil, nil) == 200 })
	for i := range 20 {
		var r core.CreateResult
		if n := before.call("POST", "items", map[string]any{"title": fmt.Sprint("Old ", i), "summary": "S"}, &r); n >= 300 {
			t.Fatal(n)
		}
		made(r.Item.ID)
	}

	now := newComputer(t, newProgram(t), online, "on")
	saved := map[string]bool{}
	refused := 0
	end := make(chan struct{})
	var writers sync.WaitGroup
	write := func(c *computer, who string) {
		for i := 0; ; i++ {
			select {
			case <-end:
				return
			default:
			}
			note := fmt.Sprintf("%s-%d.", who, i)
			start := time.Now()
			n, text := c.answer("POST", "items/"+pick()+"/progress", map[string]any{"step": "Mine", "note": note})
			mu.Lock()
			if n >= 200 && n < 300 {
				saved[note] = true
			} else if who == "old" && n != http.StatusNotFound { // that to-do isn't online yet
				refused++
				t.Logf("%s after %s: %d %s", note, time.Since(start).Round(time.Millisecond), n, text)
			}
			mu.Unlock()
			if i%5 == 0 {
				var r core.CreateResult
				if c.call("POST", "items", map[string]any{"title": "New " + note, "summary": "S"}, &r) < 300 && r.Item != nil {
					made(r.Item.ID)
				}
			}
			pause(5 * time.Millisecond)
		}
	}
	writers.Go(func() { write(before, "old") })
	time.Sleep(300 * time.Millisecond)
	now.start() // upgrades it
	upgrade := time.Now()
	now.synced()
	t.Logf("the new one started, upgraded and got the list in %s", time.Since(upgrade).Round(time.Millisecond))
	writers.Go(func() { write(now, "new") })
	pause(200 * time.Millisecond) // 20 s online
	time.Sleep(4 * time.Second)
	close(end)
	writers.Wait()
	now.synced()

	ctx := context.Background()
	there, err := store.Open(ctx, online)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()
	want := testutil.Rows(t, there.Reader())
	all := fmt.Sprint(want)
	by := map[string]int{}
	for note := range saved {
		by[note[:3]]++
		if !strings.Contains(all, `"`+note+`"`) {
			t.Errorf("%s is lost", note)
		}
	}
	if refused > 0 {
		t.Errorf("the older one refused %d writes", refused)
	}
	enough := 50
	if os.Getenv("TODO_TEST_ONLINE_EMPTY") != "" {
		enough = 10
	}
	if by["old"] < enough || by["new"] < enough {
		t.Errorf("too few to say anything: %v", by)
	}
	now.stop()
	testutil.Same(t, "the copy", now.rows(online), want)
	t.Logf("saved: %v", by)
}

// Using an online list of an older version changes it for all devices, so
// that takes a yes.
func TestAsksBeforeUpgrade(t *testing.T) {
	ctx := context.Background()
	first, err := os.ReadFile(filepath.Join("..", "..", "internal", "store", "migrations", "0001_init.sql"))
	if err != nil {
		t.Fatal(err)
	}
	online := pgtest.NewDatabase(t)
	db, err := sql.Open("pgx", online)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `
		CREATE SCHEMA todo_for_ai;
		CREATE TABLE todo_for_ai.schema_version (version integer NOT NULL);
		INSERT INTO todo_for_ai.schema_version VALUES (1);`+string(first)); err != nil {
		t.Fatal(err)
	}
	version := func() (v int) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT version FROM todo_for_ai.schema_version`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	p := newProgram(t)
	out, ok := p.run(online, "config", "test", "database", "online", "--stdin", "--json")
	if !ok || !strings.Contains(out, `"upgrade": true`) {
		t.Errorf("test: %s", out)
	}
	out, ok = p.run(online, "config", "set", "database", "online", "--stdin", "--json")
	if ok || !strings.Contains(out, `"code": "upgrade"`) || version() != 1 {
		t.Errorf("set: %v, version %d, %s", ok, version(), out)
	}
	if cfg, err := config.Load(p.home); err != nil || cfg.DatabaseURL != "" {
		t.Error("the list was switched")
	}
	a := p.json(online, "config", "set", "database", "online", "--stdin", "--upgrade")
	if !a.OK || version() != store.LatestVersion() {
		t.Errorf("with --upgrade: %+v, version %d", a, version())
	}
	if files, _ := filepath.Glob(filepath.Join(store.BackupDir(p.home), "*.jsonl.gz")); len(files) != 1 {
		t.Errorf("backups: %v", files)
	}
	out, ok = p.run(online, "config", "test", "database", "online", "--stdin", "--json")
	if !ok || strings.Contains(out, "upgrade") {
		t.Errorf("test afterwards: %s", out)
	}
}

// How long it takes to send what was changed without a connection. Only
// interesting with a real online database:
//
//	TODO_TEST_ONLINE_EMPTY=<file> go test ./cmd/todo -run TestManyChangesOnline -v
func TestManyChangesOnline(t *testing.T) {
	if os.Getenv("TODO_TEST_ONLINE_EMPTY") == "" {
		t.Skip("set TODO_TEST_ONLINE_EMPTY to a file with the address of an empty online database")
	}
	online := anOnlineList(t)
	c := newComputer(t, newProgram(t), online, "on")
	c.start()
	c.synced()
	var r core.CreateResult
	if n := c.call("POST", "items", map[string]any{"title": "One", "summary": "S"}, &r); n >= 300 {
		t.Fatal(n)
	}
	c.synced()
	const many = 100
	start := time.Now()
	for i := range many {
		if n := c.call("POST", "items/"+r.Item.ID+"/progress", map[string]any{"step": "Step", "note": fmt.Sprint(i)}, nil); n >= 300 {
			t.Fatal(n)
		}
	}
	saved := time.Since(start)
	for c.sync().Waiting > 0 {
		time.Sleep(50 * time.Millisecond)
		if time.Since(start) > 5*time.Minute {
			t.Fatal("not sent after five minutes")
		}
	}
	t.Logf("%d changes saved in %s, all online after %s", many, saved.Round(time.Millisecond), time.Since(start).Round(100*time.Millisecond))
	c.stop()
}

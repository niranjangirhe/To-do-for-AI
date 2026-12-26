package main

import (
	"context"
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
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// An online list has a copy on this computer: it can be read without a
// connection, also after a start without one.
func TestCopyOfTheOnlineList(t *testing.T) {
	p := newProgram(t)
	_, ok := p.run("", "add", "Only on this computer")
	p.must(ok, "add", nil)
	_, ok = p.run("", "server", "stop")
	p.must(ok, "stop", nil)

	online := pgtest.NewDatabase(t)
	u, err := url.Parse(online)
	if err != nil {
		t.Fatal(err)
	}
	line := testutil.StartProxy(t, u.Host)
	u.Host = line.Address
	set := func(address, sync string) {
		t.Helper()
		cfg, err := config.Load(p.home)
		if err != nil {
			t.Fatal(err)
		}
		cfg.DatabaseURL, cfg.Sync = address, sync
		if err := cfg.Save(p.home); err != nil {
			t.Fatal(err)
		}
	}
	list := func() string {
		t.Helper()
		if _, ok := p.run("", "server", "start"); !ok {
			t.Fatal("the server doesn't start")
		}
		cfg, err := config.Load(p.home)
		if err != nil {
			t.Fatal(err)
		}
		q, _ := http.NewRequest("GET", cfg.LocalURL()+"/api/v1/items", nil)
		q.Header.Set("Authorization", "Bearer "+cfg.Token)
		// While the server starts, it answers that the list isn't ready.
		for end := time.Now().Add(2 * time.Minute); ; time.Sleep(100 * time.Millisecond) {
			res, err := http.DefaultClient.Do(q)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode == http.StatusOK || time.Now().After(end) {
				return string(b)
			}
		}
	}

	set(u.String(), "")
	_, ok = p.run("", "add", "In the online list")
	p.must(ok, "add online", nil)
	if out := list(); !strings.Contains(out, "In the online list") || strings.Contains(out, "Only on this computer") {
		t.Errorf("the online list: %s", out)
	}
	queries := int64(-1)
	for end := time.Now().Add(20 * time.Second); queries != line.Queries.Load(); time.Sleep(500 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it keeps asking the online database")
		}
		queries = line.Queries.Load()
		list()
	}

	line.SetOff(true)
	if out := list(); !strings.Contains(out, "In the online list") {
		t.Errorf("without a connection: %s", out)
	}
	_, ok = p.run("", "server", "stop")
	p.must(ok, "stop without a connection", nil)
	if out := list(); !strings.Contains(out, "In the online list") {
		t.Errorf("after a start without a connection: %s", out)
	}
	_, ok = p.run("", "add", "Saved here")
	p.must(ok, "add without a connection", nil)
	if out := list(); !strings.Contains(out, "Saved here") {
		t.Errorf("saved without a connection: %s", out)
	}
	line.SetOff(false)
	_, ok = p.run("", "add", "Back again")
	p.must(ok, "add with a connection again", nil)
	if out := list(); !strings.Contains(out, "Back again") {
		t.Errorf("with a connection again: %s", out)
	}

	there, err := store.Open(context.Background(), online)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()
	for end := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		l, err := core.New(there).List(context.Background(), core.ListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(l.Items) == 3 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("not all is online: %+v", l.Items)
		}
	}

	// With sync = "off" it works without the copy, and the other list is untouched.
	_, ok = p.run("", "server", "stop")
	p.must(ok, "stop", nil)
	set(u.String(), "off")
	if out := list(); !strings.Contains(out, "Back again") {
		t.Errorf("without the copy: %s", out)
	}
	_, ok = p.run("", "server", "stop")
	p.must(ok, "stop", nil)
	set("", "on")
	if out := list(); !strings.Contains(out, "Only on this computer") || strings.Contains(out, "Back again") {
		t.Errorf("the list on this computer: %s", out)
	}
}

// The server and its Postgres are killed at random while changes are made and
// sent. What it said was saved is online once in the end.
func TestKilledWhileSending(t *testing.T) {
	ctx := context.Background()
	p := newProgram(t)
	online := pgtest.NewDatabase(t)
	there, err := store.Open(ctx, online)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()
	made, err := core.New(there).Create(ctx, core.CreateInput{Title: "One", Summary: "S", Author: core.Author{Type: core.AuthorHuman, Name: "sam"}})
	if err != nil {
		t.Fatal(err)
	}
	id := made.Item.ID
	cfg, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL, cfg.Sync = online, "on"
	if err := cfg.Save(p.home); err != nil {
		t.Fatal(err)
	}
	var server *exec.Cmd
	start := func() {
		server = exec.Command(p.bin, "serve", "--quiet")
		server.Env = p.env
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
	}
	add := func(note string) bool {
		body := strings.NewReader(`{"step":"Step","note":"` + note + `"}`)
		q, _ := http.NewRequest("POST", cfg.LocalURL()+"/api/v1/items/"+id+"/progress", body)
		q.Header.Set("Authorization", "Bearer "+cfg.Token)
		q.Header.Set("Content-Type", "application/json")
		res, err := (&http.Client{Timeout: 5 * time.Second}).Do(q)
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode < 300
	}
	saved, tried := map[string]bool{}, 0
	for round := range 8 {
		start()
		// The first start creates the database on this computer, which takes a
		// busy CI computer long. The others may not: 60 seconds would mean that
		// starting Postgres was given up.
		began, limit := time.Now(), 40*time.Second
		if round == 0 {
			limit = 2 * time.Minute
		}
		for good := 0; good < 5+rand.IntN(40); tried++ {
			note := fmt.Sprintf("n%d.", tried)
			if add(note) {
				saved[note] = true
				good++
			} else {
				time.Sleep(20 * time.Millisecond)
			}
			if time.Since(began) > limit {
				t.Fatalf("round %d: %d saved in %s", round, good, limit)
			}
		}
		if round == 7 {
			break
		}
		if round%3 == 1 && runtime.GOOS != "windows" { // Postgres dies first
			b, err := os.ReadFile(filepath.Join(p.home, "postgres", "data", "postmaster.pid"))
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.SplitN(string(b), "\n", 2)[0])
			if err != nil || pid <= 1 {
				t.Fatal(pid, err)
			}
			if pg, err := os.FindProcess(pid); err == nil {
				_ = pg.Kill()
			}
		}
		_ = server.Process.Kill()
		_ = server.Wait()
	}
	times := map[string]int{}
	for end := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
		it, err := core.New(there).Get(ctx, id, core.GetOptions{Progress: true})
		if err != nil {
			t.Fatal(err)
		}
		clear(times)
		for _, s := range it.Progress {
			times[s.Note]++
		}
		missing := 0
		for note := range saved {
			if times[note] == 0 {
				missing++
			}
		}
		if missing == 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("%d of %d saved steps are lost", missing, len(saved))
		}
	}
	time.Sleep(500 * time.Millisecond) // would one be sent twice?
	it, err := core.New(there).Get(ctx, id, core.GetOptions{Progress: true})
	if err != nil {
		t.Fatal(err)
	}
	clear(times)
	for _, s := range it.Progress {
		if times[s.Note]++; times[s.Note] > 1 && s.Note != "" {
			t.Errorf("%s is there twice", s.Note)
		}
	}
	t.Logf("%d saved, %d tried", len(saved), tried)
	_, _ = p.run("", "server", "stop")
	_ = server.Wait()
}

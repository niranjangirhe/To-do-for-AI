package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// api calls the running server.
func (p *program) api(method, path, body string, out any) int {
	p.t.Helper()
	cfg, err := config.Load(p.home)
	if err != nil {
		p.t.Fatal(err)
	}
	req, _ := http.NewRequest(method, cfg.LocalURL()+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			p.t.Fatalf("%s %s: %v: %s", method, path, err, b)
		}
	}
	return res.StatusCode
}

type syncAnswer struct {
	On       bool               `json:"on"`
	State    string             `json:"state"`
	Waiting  int                `json:"waiting"`
	Line     string             `json:"line"`
	NeedsYou []replica.NeedsYou `json:"needs_you"`
}

type unsentAnswer struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code"`
	Unsent  int    `json:"unsent"`
	Message string `json:"message"`
}

func (p *program) unsent(stdin string, args ...string) (a unsentAnswer) {
	p.t.Helper()
	out, _ := p.run(stdin, append(args, "--json")...)
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		p.t.Fatalf("todo %v: %v: %q", args, err, out)
	}
	return a
}

// Changes that aren't online yet are sent before the list is switched, or
// the user is asked. The same for reset and uninstall, which delete them.
func TestUnsentChangesAreSafe(t *testing.T) {
	p := newProgram(t)
	_, ok := p.run("", "add", "Only on this computer")
	p.must(ok, "add", nil)
	var sync syncAnswer
	if code := p.api("GET", "/api/v1/sync", "", &sync); code != 200 || sync.On || sync.NeedsYou == nil {
		t.Errorf("a list on this computer: %d, %+v", code, sync)
	}
	if code := p.api("POST", "/api/v1/sync", "", nil); code != http.StatusConflict {
		t.Errorf("nothing to sync: %d", code)
	}

	online := pgtest.NewDatabase(t)
	u, err := url.Parse(online)
	if err != nil {
		t.Fatal(err)
	}
	line := testutil.StartProxy(t, u.Host)
	u.Host = line.Address
	cfg, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Sync = "on"
	if err := cfg.Save(p.home); err != nil {
		t.Fatal(err)
	}
	a := p.json(u.String(), "config", "set", "database", "online", "--stdin")
	p.must(a.OK, "switch to the online list", a)
	_, ok = p.run("", "add", "In the online list")
	p.must(ok, "add online", nil)
	state := func() (s syncAnswer) {
		p.api("GET", "/api/v1/sync", "", &s)
		return s
	}
	wait := func(what string, ok func(syncAnswer) bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(state()); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not %s: %+v", what, state())
			}
		}
	}
	wait("synced", func(s syncAnswer) bool { return s.On && s.State == "synced" && s.Waiting == 0 })
	if out, ok := p.run("", "sync"); !ok || !strings.Contains(out, "Synced.") {
		t.Errorf("todo sync: %v, %s", ok, out)
	}

	line.SetOff(true)
	_, ok = p.run("", "add", "Without a connection")
	p.must(ok, "add offline", nil)
	wait("offline", func(s syncAnswer) bool { return s.Line == "Offline. 1 change will sync later." })
	if out, _ := p.run("", "status"); !strings.Contains(out, "Sync: Offline. 1 change will sync later.") {
		t.Errorf("todo status: %s", out)
	}
	if code := p.api("POST", "/api/v1/sync/download", "", nil); code != http.StatusConflict {
		t.Errorf("download again: %d", code)
	}
	if u := p.unsent("", "sync"); !u.OK || u.Unsent != 1 || !strings.Contains(u.Message, "1 change made on this computer isn’t online yet") {
		t.Errorf("todo sync: %+v", u)
	}
	if u := p.unsent("", "config", "set", "database", "local"); u.OK || u.Code != "unsent" || u.Unsent != 1 {
		t.Errorf("switched: %+v", u)
	}
	if u := p.unsent("", "copy", "--to", "local"); u.OK || u.Code != "unsent" {
		t.Errorf("copied without the change: %+v", u)
	}
	if u := p.unsent("", "reset", "--yes"); u.OK || u.Code != "unsent" {
		t.Errorf("reset: %+v", u)
	}
	if _, ok := p.run("", "uninstall", "--delete-data", "--yes"); ok {
		t.Error("uninstalled")
	}
	if s := state(); !s.On || s.Waiting != 1 {
		t.Fatalf("still the same: %+v", s)
	}

	// Switching anyway loses nothing: it is sent when the list is used again.
	a = p.json("", "config", "set", "database", "local", "--leave-unsent")
	p.must(a.OK, "switch anyway", a)
	if u := p.unsent("", "sync"); u.Unsent != 1 {
		t.Errorf("forgotten after the switch: %+v", u)
	}
	if u := p.unsent("", "reset", "--yes"); u.OK || u.Code != "unsent" {
		t.Errorf("reset with a change to another list: %+v", u)
	}
	line.SetOff(false)
	a = p.json("", "config", "set", "database", "online")
	p.must(a.OK, "switch back", a)
	wait("sent", func(s syncAnswer) bool { return s.On && s.State == "synced" && s.Waiting == 0 })
	if u := p.unsent("", "sync"); u.Unsent != 0 {
		t.Errorf("all is sent: %+v", u)
	}

	// Without unsent changes the copy goes with the switch.
	a = p.json("", "config", "set", "database", "local")
	p.must(a.OK, "switch", a)
	if a := p.json("", "config", "test", "database", "local"); a.Items != 1 {
		t.Errorf("the list on this computer: %+v", a)
	}
	if n := p.copies(); n != 0 {
		t.Errorf("%d copies left", n)
	}

	a = p.json("", "config", "set", "database", "online")
	p.must(a.OK, "switch back", a)
	if a := p.json("", "config", "test", "database", "online"); a.Items != 2 {
		t.Errorf("online: %+v", a)
	}
	wait("synced", func(s syncAnswer) bool { return s.On && s.State == "synced" })
	line.SetOff(true)
	_, ok = p.run("", "add", "Never online")
	p.must(ok, "add offline", nil)
	if cfg, err = config.Load(p.home); err != nil {
		t.Fatal(err)
	}
	if out, ok := p.run("", "uninstall", "--delete-data", "--yes", "--discard-unsent"); !ok || !strings.Contains(out, "are left alone") {
		t.Errorf("not uninstalled although it was told to discard the change: %v, %s", ok, out)
	}
	// The port again: without it, stopping the server in the end would ask
	// the one at the default port.
	defer cfg.Save(p.home)
	if _, err := os.Stat(filepath.Join(p.home, "postgres")); err == nil {
		t.Error("the data is still there")
	}
}

// A copy of an online list makes the same folder as a list on this computer,
// but it isn't one.
func TestACopyIsNoListOnThisComputer(t *testing.T) {
	p := newProgram(t)
	cfg, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL = pgtest.NewDatabase(t)
	if err := cfg.Save(p.home); err != nil {
		t.Fatal(err)
	}
	_, ok := p.run("", "add", "Online")
	p.must(ok, "add", nil)
	if a := p.json("", "config", "test", "database", "local"); !a.OK || a.HasList || a.Items != 0 {
		t.Errorf("the list on this computer: %+v", a)
	}
	if a := p.json("", "copy", "--from", "local", "--dry-run"); !a.OK || a.Items != 0 {
		t.Errorf("copy from it: %+v", a)
	}
	a := p.json("", "copy", "--to", "local")
	if !a.OK || a.Items != 1 {
		t.Errorf("copy to it: %+v", a)
	}
	if a := p.json("", "config", "test", "database", "local"); !a.HasList || a.Items != 1 {
		t.Errorf("then: %+v", a)
	}
}

// copies counts the copies of online lists in the local Postgres.
func (p *program) copies() (n int) {
	p.t.Helper()
	address, done, err := localpg.Connect(context.Background(), p.home, localpg.Options{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		p.t.Fatal(err)
	}
	defer done()
	db, err := store.Open(context.Background(), address)
	if err != nil {
		p.t.Fatal(err)
	}
	defer db.Close()
	if err := db.Reader().QueryRowContext(context.Background(), `SELECT count(*) FROM pg_catalog.pg_database WHERE datname LIKE 'copy%'`).Scan(&n); err != nil {
		p.t.Fatal(err)
	}
	return n
}

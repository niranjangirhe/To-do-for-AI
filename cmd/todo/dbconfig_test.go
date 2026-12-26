package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localpg"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// program is the real todo with a data folder and port of its own.
type program struct {
	t         *testing.T
	bin, home string
	env       []string
}

func newProgram(t *testing.T) *program {
	t.Helper()
	bins := pgtest.Binaries(t)
	p := &program{t: t, home: t.TempDir(), bin: filepath.Join(t.TempDir(), "todo")}
	if runtime.GOOS == "windows" {
		p.bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", p.bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	// A home folder of its own too: nothing here may reach the agents and
	// settings of whoever runs the tests.
	user := t.TempDir()
	p.env = append(os.Environ(), "HOME="+user, "USERPROFILE="+user, "CLAUDE_CONFIG_DIR=", "CODEX_HOME=", "TODO_FOR_AI_HOME="+p.home, localpg.EnvBinaries+"="+bins)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := (&config.Config{Port: port, Token: config.NewToken(), UserName: "tester"}).Save(p.home); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.run("", "server", "stop") })
	return p
}

func (p *program) run(stdin string, args ...string) (stdout string, ok bool) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var out, errs bytes.Buffer
	var err error
	for {
		out.Reset()
		errs.Reset()
		cmd := exec.CommandContext(ctx, p.bin, args...)
		cmd.Env, cmd.Stdin = p.env, strings.NewReader(stdin)
		cmd.Stdout, cmd.Stderr = &out, &errs
		// Creating the database can take a busy CI computer longer than the
		// server lets a request wait. Then do what the message says.
		if err = cmd.Run(); err == nil || ctx.Err() != nil || !strings.Contains(errs.String(), "the database is still starting; try again") {
			break
		}
	}
	if strings.Contains(out.String()+errs.String(), "hunter2") {
		p.t.Errorf("todo %v shows a password:\n%s%s", args, &out, &errs)
	}
	if err != nil && out.Len() == 0 {
		p.t.Logf("todo %v: %s", args, &errs)
	}
	return out.String(), err == nil
}

type answer struct {
	OK       bool   `json:"ok"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Items    int    `json:"items"`
	Skipped  int    `json:"skipped"`
	Projects int    `json:"projects"`
	HasList  bool   `json:"has_list"`
}

func (p *program) json(stdin string, args ...string) answer {
	p.t.Helper()
	out, ok := p.run(stdin, append(args, "--json")...)
	var a answer
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		p.t.Fatalf("todo %v: %v: %q", args, err, out)
	}
	if a.OK != ok {
		p.t.Errorf("todo %v: ok is %v but the exit code says %v", args, a.OK, ok)
	}
	return a
}

func (p *program) status() (s statusReport) {
	p.t.Helper()
	out, _ := p.run("", "status", "--json")
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		p.t.Fatal(err)
	}
	return s
}

func (p *program) must(ok bool, what string, got any) {
	p.t.Helper()
	if !ok {
		p.t.Fatalf("%s: %+v", what, got)
	}
}

func TestSwitchAndCopy(t *testing.T) {
	p := newProgram(t)
	online := pgtest.NewDatabase(t)
	u, _ := url.Parse(online)
	pass, _ := u.User.Password()
	u.User = url.User(u.User.Username())
	target, _ := json.Marshal(map[string]string{"address": u.String(), "password": pass})
	wrong, _ := json.Marshal(map[string]string{"address": u.String(), "password": "hunter2"})

	add := func(title string) {
		if _, ok := p.run("", "add", title, "--summary", "s"); !ok {
			t.Fatalf("add %s failed", title)
		}
	}
	add("one")
	add("two")

	// An agent that stays connected all along, through the real bridge.
	cmd := exec.Command(p.bin, "mcp", "--agent", "tester")
	cmd.Env = p.env
	agent, err := mcp.NewClient(&mcp.Implementation{Name: "tester", Version: "1"}, nil).
		Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()
	list := func() string {
		res, err := agent.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_items", Arguments: map[string]any{}})
		if err != nil || res.IsError {
			t.Fatalf("agent: %v %+v", err, res)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	p.must(strings.Contains(list(), "one"), "agent before", list())

	a := p.json("", "config", "test", "database", "local")
	p.must(a.OK && a.Items == 2, "local list", a)
	a = p.json("", "config", "test", "database", "online")
	p.must(!a.OK && a.Code == "bad_address", "no saved address", a)
	a = p.json(string(wrong), "config", "set", "database", "online", "--stdin")
	p.must(!a.OK && a.Code == "wrong_password", "wrong password", a)
	p.must(p.status().Database == "local", "after a failed switch", p.status())

	a = p.json(string(target), "copy", "--to", "online", "--stdin", "--dry-run")
	p.must(a.OK && a.Items == 2, "count before switching", a)
	a = p.json(string(target), "config", "test", "database", "online", "--stdin")
	p.must(a.OK && !a.HasList, "counting created something", a)

	a = p.json(string(target), "config", "set", "database", "online", "--stdin")
	p.must(a.OK && a.Items == 0, "switch online", a)
	s := p.status()
	p.must(s.Database == "127.0.0.1" && s.Running && s.Problem == "" && s.OnlineAddress == u.String(), "status online", s)
	p.must(!strings.Contains(list(), "one"), "agent on the online list", list())

	a = p.json("", "copy", "--from", "online")
	p.must(!a.OK, "copy into itself", a)
	a = p.json("", "copy", "--from", "local", "--dry-run")
	p.must(a.OK && a.Items == 2 && a.Skipped == 0, "dry run", a)
	a = p.json("", "copy", "--from", "local")
	p.must(a.OK && a.Items == 2, "copy", a)
	a = p.json("", "copy", "--from", "local")
	p.must(a.OK && a.Items == 0 && a.Skipped == 2, "copy again", a)
	p.must(strings.Contains(list(), "one"), "agent after the copy", list())
	add("three")

	a = p.json("", "config", "set", "database", "local")
	p.must(a.OK && a.HasList && a.Items == 2, "switch back", a)
	s = p.status()
	p.must(s.Database == "local" && s.OnlineAddress == u.String(), "status local", s)
	p.must(!strings.Contains(list(), "three"), "agent on the local list", list())
	a = p.json("", "copy", "--from", "online")
	p.must(a.OK && a.Items == 1 && a.Skipped == 2, "copy from online", a)
	add("four")
	a = p.json("", "copy", "--to", "online")
	p.must(a.OK && a.Items == 1 && a.Skipped == 3, "copy to online", a)

	// The saved address works without typing it again.
	a = p.json("", "config", "set", "database", "online")
	p.must(a.OK && a.Items == 4, "online again", a)
}

// To-dos copied into the online list are in the copy on this computer when
// `todo copy` is done, also if the server isn't told of them.
func TestCopiedIsThereAtOnce(t *testing.T) {
	p := newProgram(t)
	if _, ok := p.run("", "add", "one", "--summary", "s"); !ok {
		t.Fatal("add failed")
	}
	online := pgtest.NewDatabase(t)
	a := p.json(online, "config", "set", "database", "online", "--stdin")
	p.must(a.OK, "switch online", a)
	out, ok := p.run("", "sync")
	p.must(ok, "sync", out)

	db, err := store.Open(context.Background(), online)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	var cutting sync.WaitGroup
	defer cutting.Wait()
	defer cancel()
	cut := func() (n int) {
		// The connection on which the server hears of changes.
		_ = db.Reader().QueryRowContext(ctx, `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
			WHERE datname = current_database() AND query LIKE 'LISTEN %'`).Scan(&n)
		return n
	}
	for end := time.Now().Add(time.Minute); cut() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the server doesn't listen")
		}
	}
	cutting.Go(func() {
		for ctx.Err() == nil {
			cut()
			time.Sleep(10 * time.Millisecond)
		}
	})

	a = p.json("", "copy", "--from", "local")
	p.must(a.OK && a.Items == 1, "copy", a)
	cfg, err := config.Load(p.home)
	if err != nil {
		t.Fatal(err)
	}
	q, _ := http.NewRequest("GET", cfg.LocalURL()+"/api/v1/items", nil)
	q.Header.Set("Authorization", "Bearer "+cfg.Token)
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); !strings.Contains(string(b), `"one"`) {
		t.Errorf("the copied to-do isn't in the list: %s", b)
	}
}

// The new setting passes the test but the server can't open the list: the
// one that worked comes back.
func TestFailedSwitchGoesBack(t *testing.T) {
	p := newProgram(t)
	a := p.json(pgtest.NewDatabase(t), "config", "set", "database", "online", "--stdin")
	p.must(a.OK, "switch online", a)
	// A local database this version can't open.
	data := filepath.Join(localpg.Dir(p.home), "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "PG_VERSION"), []byte("9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a = p.json("", "config", "set", "database", "local")
	p.must(!a.OK && strings.Contains(a.Message, "Postgres 9"), "switch to a broken list", a)
	s := p.status()
	p.must(s.Database == "127.0.0.1" && s.Running, "went back", s)
	if _, ok := p.run("", "add", "still works", "--summary", "s"); !ok {
		t.Error("the list that worked before doesn't any more")
	}
}

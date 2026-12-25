package store_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// TestSlowDatabase isn't a check but a measurement: how long the apps and
// agents wait when the database is far away, and how often it is asked. The
// value is how long one round trip takes, 0s for a database on this computer:
//
//	TODO_MEASURE=200ms go test ./internal/store -run TestSlowDatabase -v
//
// With TODO_MEASURE_COPY=1 the server keeps a copy of the list on this
// computer (internal/replica).
//
// The server is the real one. Between it and a test Postgres sits a proxy
// that holds back every question and answer. There is no TLS here; a real
// online database needs one or two more round trips for every new connection.
func TestSlowDatabase(t *testing.T) {
	if os.Getenv("TODO_MEASURE") == "" {
		t.Skip("set TODO_MEASURE to the time of a round trip to measure")
	}
	trip, err := time.ParseDuration(os.Getenv("TODO_MEASURE"))
	if err != nil {
		t.Fatal(err)
	}
	rounds := 5
	if trip >= time.Second {
		rounds = 1 // next to such a wait nothing else matters
	}
	results := make([]row, len(steps))
	t.Run("steps", func(t *testing.T) {
		// Loading needs many connections, and the test Postgres allows 20:
		// both kinds share a server, the others have one each.
		for _, group := range [][]int{{0, 1}, {2}, {3}, {4}, {5}, {6}} {
			t.Run(steps[group[0]].name, func(t *testing.T) {
				if trip > 0 {
					t.Parallel() // they only wait
				}
				r := newRemote(t)
				for _, i := range group {
					results[i] = r.measure(trip, steps[i].cold, rounds, steps[i].do)
				}
			})
		}
	})
	if t.Failed() {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n| Round trip %s | Queries | New connections | Time |\n|---|---|---|---|\n", trip)
	for i, r := range results {
		fmt.Fprintf(&b, "| %s | %d | %d | %s |\n", steps[i].name, r.queries, r.connections, short(r.took))
	}
	t.Log(b.String())
}

// The same requests as the apps and agents send (ListStore on the Mac).
var steps = []struct {
	name string
	cold bool // no connection is open any more
	do   func(*remote)
}{
	{"Load the list after a break", true, (*remote).load},
	{"Load the list", false, (*remote).load},
	{"Open a to-do", false, func(r *remote) { r.atOnce(2, "items/"+r.opened, "items/"+r.opened+"/context/versions") }},
	{"Search", false, func(r *remote) { r.atOnce(1, "items?limit=100&q=payment&include_done=true") }},
	{"Save (change the priority)", false, func(r *remote) {
		r.n++
		r.call("PATCH", "items/"+r.opened, `{"priority":"`+[]string{"high", "low"}[r.n%2]+`"}`)
	}},
	{"Save (new to-do)", false, func(r *remote) { r.call("POST", "items", `{"title":"New","summary":"One more."}`) }},
	{"`list_items` by an agent", false, func(r *remote) { testutil.MustCall(r.t, r.agent, "list_items", map[string]any{}) }},
}

type row struct {
	took                 time.Duration
	queries, connections int64
}

func short(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

// remote is a server whose database is far away.
type remote struct {
	t       *testing.T
	db      *store.DB
	proxy   *testutil.Proxy
	url     string
	agent   *mcp.ClientSession
	running []string
	opened  string
	n       int
}

func newRemote(t *testing.T) *remote {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	near, err := store.Open(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	r := &remote{t: t}
	r.running, r.opened = fill(t, core.New(near))
	near.Close()

	u, _ := url.Parse(address)
	r.proxy = testutil.StartProxy(t, u.Host)
	u.Host = r.proxy.Address
	if r.db, err = store.Open(ctx, u.String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.db.Close() })
	svc := core.New(r.db)
	if os.Getenv("TODO_MEASURE_COPY") != "" {
		c, err := replica.Open(ctx, address, u.String(), r.db, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		svc = core.NewWithCopy(r.db, c)
		c.Start()
		t.Cleanup(c.Stop)
		for end := time.Now().Add(30 * time.Second); !c.Status().Complete; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the copy isn't complete")
			}
		}
	}
	hs := httptest.NewUnstartedServer(nil)
	r.url = "http://" + hs.Listener.Addr().String()
	h, err := server.Handler(svc, server.Options{Token: testutil.Token, Version: "test", UserName: "tester", BaseURL: r.url})
	if err != nil {
		t.Fatal(err)
	}
	hs.Config.Handler = h
	hs.Start()
	t.Cleanup(func() { hs.Close() })
	r.agent = testutil.Connect(t, r.url, "claude-code", "")
	return r
}

// measure returns the median of some rounds. Only they are slowed down.
func (r *remote) measure(trip time.Duration, cold bool, rounds int, do func(*remote)) row {
	var all []row
	do(r) // opens the connections it needs
	r.proxy.Trip.Store(int64(trip))
	defer r.proxy.Trip.Store(0)
	for range rounds {
		if cold {
			r.db.CloseIdle()
		}
		// Nobody clicks twice in a second, and a connection that wasn't used
		// for that long is tested before its next query.
		time.Sleep(1100 * time.Millisecond)
		q, c, start := r.proxy.Queries.Load(), r.proxy.Connections.Load(), time.Now()
		do(r)
		all = append(all, row{time.Since(start), r.proxy.Queries.Load() - q, r.proxy.Connections.Load() - c})
	}
	slices.SortFunc(all, func(a, b row) int { return int(a.took - b.took) })
	return all[len(all)/2]
}

func (r *remote) call(method, path, body string) {
	q, _ := http.NewRequest(method, r.url+"/api/v1/"+path, strings.NewReader(body))
	q.Header.Set("Authorization", "Bearer "+testutil.Token)
	q.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		r.t.Error(err)
		return
	}
	defer res.Body.Close()
	if text, _ := io.ReadAll(res.Body); res.StatusCode >= 300 {
		r.t.Errorf("%s %s: %s %s", method, path, res.Status, text)
	}
}

func (r *remote) atOnce(limit int, paths ...string) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, limit)
	for _, path := range paths {
		wg.Add(1)
		slots <- struct{}{}
		go func() { defer wg.Done(); r.call("GET", path, ""); <-slots }()
	}
	wg.Wait()
}

func (r *remote) load() {
	r.atOnce(3, "items?limit=100", "projects", "me")
	var last []string
	for _, id := range r.running {
		last = append(last, "items/"+id+"?include=progress")
	}
	r.atOnce(6, last...)
}

// fill makes a list like a real one: 60 open to-dos, 6 of them running, and
// 150 finished ones, with notes and some progress.
func fill(t *testing.T, svc *core.Service) (running []string, opened string) {
	t.Helper()
	ctx := context.Background()
	me := core.Author{Type: core.AuthorAgent, Name: "claude-code"}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	notes := strings.Repeat("A decision about the payment page and why it was made.\n", 40)
	for i := range 210 {
		made, err := svc.Create(ctx, core.CreateInput{Title: fmt.Sprintf("To-do number %d", i), Summary: "What it is and why.",
			Context: notes, Repo: fmt.Sprintf("https://github.com/example/project-%d", i%4), Tags: []string{"test"}, Author: me})
		must(err)
		id := made.Item.ID
		if i >= 60 {
			_, err = svc.Complete(ctx, id, "Done.", me)
			must(err)
			continue
		}
		for step := range 5 {
			_, err = svc.AddProgress(ctx, id, fmt.Sprintf("Step %d", step), "Some words about it.", me)
			must(err)
		}
		if i < 6 {
			_, err = svc.Pull(ctx, id, me)
			must(err)
			running, opened = append(running, id), id
		}
	}
	return running, opened
}

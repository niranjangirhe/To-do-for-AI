package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/api"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

type syncState struct {
	On       bool
	State    string
	Waiting  int
	Line     string
	NeedsYou []struct {
		ID, Reason, Title string
		Changes           []struct{ What, Text string }
		CanRestore        bool `json:"can_restore"`
	} `json:"needs_you"`
}

func serve(t *testing.T, svc *core.Service, sync api.Sync) *client {
	t.Helper()
	h, err := server.Handler(svc, server.Options{Token: testutil.Token, Version: "test", UserName: "tester", BaseURL: "http://127.0.0.1", Sync: sync})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(h)
	t.Cleanup(hs.Close)
	return newClient(t, hs.URL)
}

// A list that is only here has nothing to sync, and says so.
func TestSyncWithoutACopy(t *testing.T) {
	c := newClient(t, testutil.StartServer(t).URL)
	var s syncState
	if code := c.do("GET", "/api/v1/sync", nil, &s); code != 200 || s.On || s.NeedsYou == nil {
		t.Errorf("%d %+v", code, s)
	}
	for _, path := range []string{"", "/download", "/changes/x/restore", "/changes/x/retry", "/changes/x/discard"} {
		var e apiErr
		if code := c.do("POST", "/api/v1/sync"+path, nil, &e); code != 409 || e.Error.Code != "no_copy" {
			t.Errorf("%s: %d %+v", path, code, e)
		}
	}
	c.token = false
	if code := c.do("GET", "/api/v1/sync", nil, nil); code != 401 {
		t.Errorf("without a token: %d", code)
	}
}

// Changes made without a connection to to-dos that were deleted meanwhile.
func TestSyncOverHTTP(t *testing.T) {
	ctx := context.Background()
	admin := pgtest.NewDatabase(t)
	list, err := store.Open(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { list.Close() })
	there := core.New(list)
	u, _ := url.Parse(admin)
	line := testutil.StartProxy(t, u.Host)
	u.Host = line.Address

	db, err := store.OpenLater(u.String(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	cp, err := replica.Open(ctx, admin, u.String(), db, log)
	if err != nil {
		t.Fatal(err)
	}
	svc := core.NewWithCopy(db, cp)
	cp.OnStatus(svc.SyncChanged)
	cp.Start()
	stop := svc.Sync(log)
	t.Cleanup(func() { stop(); cp.Stop(); db.Close() })
	c := serve(t, svc, api.Sync{Copy: cp})

	var ids []string
	for _, title := range []string{"One", "Two"} {
		made, err := there.Create(ctx, core.CreateInput{Title: title, Summary: "S", Author: core.Author{Type: core.AuthorHuman, Name: "sam"}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, made.Item.ID)
	}
	var s syncState
	// Until the first download is done, saving needs the connection.
	for end := time.Now().Add(20 * time.Second); s.State != "synced" || c.do("GET", "/api/v1/items/"+ids[1], nil, nil) != 200; {
		if time.Now().After(end) {
			t.Fatalf("the list didn't come: %+v", s)
		}
		c.do("POST", "/api/v1/sync?wait=5", nil, &s)
	}
	if code := c.do("POST", "/api/v1/sync?wait=61", nil, nil); code != 400 {
		t.Errorf("wait=61: %d", code)
	}

	// The apps hear of it by an event.
	req, _ := http.NewRequest("GET", c.base+"/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+testutil.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	told := make(chan bool, 1000)
	go func() {
		for sc := bufio.NewScanner(resp.Body); sc.Scan(); {
			if strings.Contains(sc.Text(), `"type":"sync.changed"`) {
				told <- true
			}
		}
	}()

	line.SetOff(true)
	for i, id := range ids {
		if code := c.do("PATCH", "/api/v1/items/"+id, map[string]any{"title": "Mine " + id}, nil); code != 200 {
			t.Fatalf("saving without a connection: %d", code)
		}
		if err := there.Delete(ctx, ids[i], core.Author{Type: core.AuthorHuman, Name: "sam"}); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-told:
	case <-time.After(10 * time.Second):
		t.Error("no event")
	}
	var e apiErr
	if code := c.do("POST", "/api/v1/sync/download", nil, &e); code != 409 || e.Error.Code != "still_waiting" {
		t.Errorf("download with unsent changes: %d %+v", code, e)
	}
	c.do("GET", "/api/v1/sync", nil, &s)
	if !s.On || s.Waiting != 2 {
		t.Errorf("%+v", s)
	}

	line.SetOff(false)
	for end := time.Now().Add(20 * time.Second); len(s.NeedsYou) < 2; {
		if time.Now().After(end) {
			t.Fatalf("not set aside: %+v", s)
		}
		s = syncState{}
		c.do("POST", "/api/v1/sync?wait=5", nil, &s)
	}
	for _, n := range s.NeedsYou {
		if n.Reason != "deleted" || !n.CanRestore || len(n.Changes) != 1 || n.Changes[0].Text != "Mine "+n.ID {
			t.Errorf("%+v", n)
		}
	}
	var it item
	if code := c.do("POST", "/api/v1/sync/changes/"+ids[0]+"/restore", nil, &it); code != 200 || it.ID != ids[0] {
		t.Errorf("restore: %d %+v", code, it)
	}
	s = syncState{}
	if code := c.do("POST", "/api/v1/sync/changes/"+ids[1]+"/discard", nil, &s); code != 200 || !s.On || len(s.NeedsYou) != 0 {
		t.Errorf("discard: %d %+v", code, s)
	}
	for _, act := range []string{"restore", "retry", "discard"} {
		if code := c.do("POST", "/api/v1/sync/changes/"+ids[1]+"/"+act, nil, nil); code != 404 {
			t.Errorf("%s, a second time: %d", act, code)
		}
	}
	s = syncState{}
	if code := c.do("POST", "/api/v1/sync?wait=10", nil, &s); code != 200 || s.State != "synced" || s.Waiting != 0 {
		t.Errorf("after: %d %+v", code, s)
	}
	if got, err := there.Get(ctx, ids[0], core.GetOptions{}); err != nil || got.Title != "Mine "+ids[0] {
		t.Errorf("not restored online: %+v, %v", got, err)
	}
	if _, err := there.Get(ctx, ids[1], core.GetOptions{}); err == nil {
		t.Error("the discarded one is back")
	}
}

// The page names the connected agents, and must be able to tell "none" from
// "not known".
func TestAgents(t *testing.T) {
	get := func(agents func() []string) string {
		h, err := server.Handler(nil, server.Options{Token: testutil.Token, Version: "test", Agents: agents})
		if err != nil {
			t.Fatal(err)
		}
		hs := httptest.NewServer(h)
		defer hs.Close()
		var out json.RawMessage
		if code := newClient(t, hs.URL).do("GET", "/api/v1/agents", nil, &out); code != 200 {
			t.Fatalf("status %d", code)
		}
		return string(out)
	}
	for want, agents := range map[string]func() []string{
		`{}`:                                 nil,
		`{"agents":[]}`:                      func() []string { return nil },
		`{"agents":["Claude Code","Codex"]}`: func() []string { return []string{"Claude Code", "Codex"} },
	} {
		if got := get(agents); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

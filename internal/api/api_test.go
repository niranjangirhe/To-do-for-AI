package api_test

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

type client struct {
	t      *testing.T
	base   string
	http   *http.Client
	token  bool
	author string
}

func newClient(t *testing.T, base string) *client {
	return &client{t: t, base: base, http: &http.Client{}, token: true}
}

func (c *client) do(method, path string, body any, out any) int {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	req.Header.Set("Content-Type", "application/json")
	if c.token {
		req.Header.Set("Authorization", "Bearer "+testutil.Token)
	}
	if c.author != "" {
		req.Header.Set("X-Todo-Author", c.author)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

type item struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	Kind           string `json:"kind"`
	Summary        string `json:"summary"`
	Context        *string
	ContextVersion int                         `json:"context_version"`
	CreatedBy      struct{ Type, Name string } `json:"created_by"`
	Project        *struct{ Name string }
	Progress       []struct {
		Step, Note string
		Author     struct{ Type, Name string }
	}
}

type apiErr struct {
	Error struct{ Code, Field, Message string }
}

func TestRESTLifecycle(t *testing.T) {
	s := testutil.StartServer(t)
	c := newClient(t, s.URL)
	c.author = "agent:codex"

	var created struct {
		Item    item
		Similar []any
	}
	if code := c.do("POST", "/api/v1/items", map[string]any{
		"title": "Add offline sync", "summary": "Queue writes locally.", "context": "v1",
		"repo": "git@github.com:acme/mobile.git",
	}, &created); code != 201 {
		t.Fatalf("create status %d", code)
	}
	id := created.Item.ID
	if created.Item.CreatedBy.Name != "codex" || created.Item.CreatedBy.Type != "agent" || created.Item.Project.Name != "mobile" {
		t.Errorf("created = %+v", created.Item)
	}

	var list struct {
		Items []struct{ ID, Summary string }
	}
	c.do("GET", "/api/v1/items?repo=https://github.com/acme/mobile", nil, &list)
	if len(list.Items) != 1 || list.Items[0].Summary != "Queue writes locally." {
		t.Errorf("list = %+v", list)
	}

	c.author = "" // no header: the person (config user name)
	var pulled struct {
		Item  item
		Brief string
	}
	c.do("POST", "/api/v1/items/"+id+"/pull", nil, &pulled)
	if pulled.Item.Status != "in_progress" || !strings.Contains(pulled.Brief, "Add offline sync") {
		t.Errorf("pull = %+v", pulled.Item)
	}
	var it item
	c.do("PUT", "/api/v1/items/"+id+"/context", map[string]any{"context": "v2 text", "mode": "replace"}, &it)
	if it.ContextVersion != 2 {
		t.Errorf("context version = %d", it.ContextVersion)
	}
	c.do("POST", "/api/v1/items/"+id+"/progress", map[string]any{"step": "checked", "note": "by hand"}, nil)
	c.do("PATCH", "/api/v1/items/"+id, map[string]any{"priority": "high", "tags": []string{"sync"}}, nil)

	var e apiErr
	if code := c.do("POST", "/api/v1/items/"+id+"/complete", map[string]any{"note": ""}, &e); code != 400 || e.Error.Field != "note" {
		t.Errorf("complete without note: %d %+v", code, e)
	}
	c.do("POST", "/api/v1/items/"+id+"/complete", map[string]any{"note": "PR #1"}, nil)

	c.do("GET", "/api/v1/items/"+id, nil, &it)
	if it.Status != "done" || it.Context == nil || *it.Context != "v2 text" || len(it.Progress) != 4 {
		t.Errorf("get = %+v", it)
	}
	if last := it.Progress[len(it.Progress)-1]; last.Author.Name != "tester" || last.Author.Type != "human" {
		t.Errorf("last progress author = %+v", last.Author)
	}
	var light item
	c.do("GET", "/api/v1/items/"+id+"?include=", nil, &light)
	if light.Context != nil || len(light.Progress) != 0 {
		t.Errorf("include= should leave out heavy parts: %+v", light)
	}

	var vs struct{ Versions []struct{ Version int } }
	c.do("GET", "/api/v1/items/"+id+"/context/versions", nil, &vs)
	var v1 struct{ Context string }
	c.do("GET", "/api/v1/items/"+id+"/context/versions/1", nil, &v1)
	if len(vs.Versions) != 2 || v1.Context != "v1" {
		t.Errorf("versions = %+v, v1 = %q", vs, v1.Context)
	}

	var acts struct {
		Activity []struct {
			Type, Step string
			ItemTitle  string `json:"item_title"`
		}
	}
	c.do("GET", "/api/v1/activity?limit=10", nil, &acts)
	if len(acts.Activity) != 5 || acts.Activity[0].Step != "done" || acts.Activity[0].ItemTitle != "Add offline sync" {
		t.Errorf("activity = %+v", acts.Activity)
	}

	var ps struct{ Projects []struct{ Name string } }
	c.do("GET", "/api/v1/projects", nil, &ps)
	if len(ps.Projects) != 1 {
		t.Errorf("projects = %+v", ps)
	}

	if code := c.do("GET", "/api/v1/items/td_zzzzzz", nil, &e); code != 404 || e.Error.Code != "not_found" {
		t.Errorf("missing item: %d %+v", code, e)
	}
	if code := c.do("POST", "/api/v1/items", map[string]any{"title": "x", "bogus": 1}, &e); code != 400 || e.Error.Code != "bad_json" {
		t.Errorf("unknown field: %d %+v", code, e)
	}
	if code := c.do("GET", "/api/v1/nope", nil, &e); code != 404 {
		t.Errorf("unknown route: %d", code)
	}
	if code := c.do("DELETE", "/api/v1/items/"+id, nil, nil); code != 204 {
		t.Errorf("delete: %d", code)
	}
}

func TestBrowserSignIn(t *testing.T) {
	s := testutil.StartServer(t)
	prog := newClient(t, s.URL)

	jar, _ := cookiejar.New(nil)
	browser := &client{t: t, base: s.URL, http: &http.Client{Jar: jar}}

	// No session yet.
	if code := browser.do("GET", "/api/v1/items", nil, nil); code != 401 {
		t.Fatalf("no session: %d", code)
	}

	var link struct{ URL string }
	prog.do("POST", "/api/v1/auth/link?next=/items/td_abc", nil, &link)
	if !strings.HasPrefix(link.URL, s.URL+"/auth?code=") {
		t.Fatalf("link = %q", link.URL)
	}

	// The browser follows the link: gets a cookie and lands on the page.
	noFollow := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noFollow.Get(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/items/td_abc" {
		t.Errorf("redeem: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	setCookie := resp.Header.Get("Set-Cookie")
	if !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Strict") {
		t.Errorf("cookie = %s", setCookie)
	}

	// Now the browser can use the API, as the person.
	var me struct{ Author struct{ Type, Name string } }
	if code := browser.do("GET", "/api/v1/me", nil, &me); code != 200 || me.Author.Name != "tester" {
		t.Errorf("me: %d %+v", code, me)
	}
	// It can't pretend to be an agent.
	browser.author = "agent:codex"
	browser.do("GET", "/api/v1/me", nil, &me)
	if me.Author.Type != "human" {
		t.Errorf("session client set its author to %+v", me.Author)
	}
	// Programs-only routes reject sessions.
	if code := browser.do("POST", "/api/v1/admin/shutdown", nil, nil); code != 401 {
		t.Errorf("shutdown with session: %d", code)
	}
	if code := browser.do("POST", "/api/v1/auth/link", nil, nil); code != 401 {
		t.Errorf("auth/link with session: %d", code)
	}

	// The link works once.
	resp, _ = noFollow.Get(link.URL)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("second use: %d", resp.StatusCode)
	}

	// A cross-site page can't use the session to change things.
	u, _ := url.Parse(s.URL)
	req, _ := http.NewRequest("POST", s.URL+"/api/v1/items", strings.NewReader(`{"title":"x"}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example.com")
	for _, ck := range jar.Cookies(u) {
		req.AddCookie(ck)
	}
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site write: %d", resp.StatusCode)
	}

	// Open redirects are refused.
	prog.do("POST", "/api/v1/auth/link?next=//evil.example.com", nil, &link)
	resp, _ = noFollow.Get(link.URL)
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); loc != "/" {
		t.Errorf("redirect to %q", loc)
	}
}

func TestLiveEvents(t *testing.T) {
	s := testutil.StartServer(t)
	c := newClient(t, s.URL)

	req, _ := http.NewRequest("GET", s.URL+"/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+testutil.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type = %q", ct)
	}

	got := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if line := sc.Text(); strings.HasPrefix(line, "data: ") {
				got <- strings.TrimPrefix(line, "data: ")
			}
		}
	}()

	c.author = "agent:claude-code"
	c.do("POST", "/api/v1/items", map[string]any{"title": "live", "summary": "watch it appear"}, nil)
	select {
	case data := <-got:
		var e struct {
			Type   string
			ItemID string `json:"item_id"`
			Author struct{ Name string }
		}
		json.Unmarshal([]byte(data), &e)
		if e.Type != "item.created" || e.Author.Name != "claude-code" || e.ItemID == "" {
			t.Errorf("event = %s", data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event within 3s")
	}

	// Questions and answers have their own events.
	var list struct{ Items []struct{ ID string } }
	c.do("GET", "/api/v1/items", nil, &list)
	var q struct{ ID string }
	c.do("POST", "/api/v1/items/"+list.Items[0].ID+"/questions", map[string]any{"question": "Now?"}, &q)
	c.author = ""
	c.do("POST", "/api/v1/questions/"+q.ID+"/answer", map[string]any{"answer": "Yes"}, nil)
	for _, want := range []string{"question.asked", "question.answered"} {
		select {
		case data := <-got:
			var e struct {
				Type       string
				ItemID     string `json:"item_id"`
				QuestionID string `json:"question_id"`
			}
			json.Unmarshal([]byte(data), &e)
			if e.Type != want || e.ItemID != list.Items[0].ID || e.QuestionID != q.ID {
				t.Errorf("event = %s, want %s", data, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no %s event within 3s", want)
		}
	}
}

type question struct {
	ID, Question, Status, Answer string
	ItemID                       string                       `json:"item_id"`
	OnBehalf                     bool                         `json:"on_behalf"`
	AnsweredBy                   *struct{ Type, Name string } `json:"answered_by"`
}

func TestRESTQuestions(t *testing.T) {
	s := testutil.StartServer(t)
	c := newClient(t, s.URL)
	c.author = "agent:claude-code"

	var created struct{ Item item }
	c.do("POST", "/api/v1/items", map[string]any{"title": "Build checkout", "summary": "Checkout page."}, &created)
	id := created.Item.ID

	var q1, q2, got question
	if code := c.do("POST", "/api/v1/items/"+id+"/questions", map[string]any{"question": "Stripe or Paddle?"}, &q1); code != 201 {
		t.Fatalf("ask: %d", code)
	}
	c.do("POST", "/api/v1/items/"+id+"/questions", map[string]any{"question": "Which currency?"}, &q2)
	if q1.ID == "" || q1.ItemID != id || q1.Status != "open" || q2.ID == q1.ID {
		t.Fatalf("asked: %+v %+v", q1, q2)
	}

	var list struct {
		Items []struct {
			ID            string
			OpenQuestions int `json:"open_questions"`
		}
	}
	c.do("GET", "/api/v1/items", nil, &list)
	if len(list.Items) != 1 || list.Items[0].OpenQuestions != 2 {
		t.Errorf("list = %+v", list)
	}

	// The app answers as the person; an agent's answer is on their behalf.
	c.author = ""
	if code := c.do("POST", "/api/v1/questions/"+q1.ID+"/answer", map[string]any{"answer": "Stripe"}, &got); code != 200 ||
		got.Status != "answered" || got.Answer != "Stripe" || got.OnBehalf || got.AnsweredBy == nil || got.AnsweredBy.Type != "human" {
		t.Errorf("answer: %d %+v", code, got)
	}
	c.author = "agent:codex"
	got = question{}
	c.do("POST", "/api/v1/questions/"+q2.ID+"/answer", map[string]any{"answer": "EUR"}, &got)
	if !got.OnBehalf || got.AnsweredBy.Name != "codex" {
		t.Errorf("answer by an agent: %+v", got)
	}

	var full struct {
		Questions []question
		Progress  []struct{ Step, Note string }
	}
	c.do("GET", "/api/v1/items/"+id, nil, &full)
	if len(full.Questions) != 2 || full.Questions[0].Answer != "Stripe" || !full.Questions[1].OnBehalf {
		t.Errorf("item questions = %+v", full.Questions)
	}
	if n := len(full.Progress); n != 5 || full.Progress[n-1].Step != "answer" || full.Progress[n-1].Note != "EUR" {
		t.Errorf("progress = %+v", full.Progress)
	}

	// The next write of the asking agent carries the new answers.
	c.author = "agent:claude-code"
	var wrote struct {
		NewAnswers []question `json:"new_answers"`
	}
	c.do("POST", "/api/v1/items/"+id+"/progress", map[string]any{"step": "cart done"}, &wrote)
	if len(wrote.NewAnswers) != 2 {
		t.Errorf("new answers = %+v", wrote.NewAnswers)
	}

	var q3 question
	c.do("POST", "/api/v1/items/"+id+"/questions", map[string]any{"question": "Dark mode?"}, &q3)
	if code := c.do("POST", "/api/v1/questions/"+q3.ID+"/withdraw", nil, &got); code != 200 || got.Status != "closed" {
		t.Errorf("withdraw: %d %+v", code, got)
	}
	got = question{}
	if code := c.do("GET", "/api/v1/questions/"+q3.ID, nil, &got); code != 200 || got.Question != "Dark mode?" {
		t.Errorf("get question: %d %+v", code, got)
	}

	var e apiErr
	if code := c.do("POST", "/api/v1/questions/"+q3.ID+"/answer", map[string]any{"answer": "Yes"}, &e); code != 400 || e.Error.Field != "question" {
		t.Errorf("answer a closed question: %d %+v", code, e)
	}
	if code := c.do("POST", "/api/v1/questions/q_zzzzzz/answer", map[string]any{"answer": "Yes"}, &e); code != 404 {
		t.Errorf("answer a missing question: %d", code)
	}
	if code := c.do("POST", "/api/v1/items/"+id+"/questions", map[string]any{"question": ""}, &e); code != 400 || e.Error.Field != "question" {
		t.Errorf("empty question: %d %+v", code, e)
	}
}

func TestRESTLinks(t *testing.T) {
	s := testutil.StartServer(t)
	c := newClient(t, s.URL)
	type linked struct {
		ID    string
		Links []struct{ Relation, ID, Title, Kind, Status string }
	}
	create := func(body map[string]any) string {
		var res struct{ Item linked }
		if code := c.do("POST", "/api/v1/items", body, &res); code != 201 {
			t.Fatalf("create %v: %d", body, code)
		}
		return res.Item.ID
	}
	shop := create(map[string]any{"title": "Shop"})
	back := create(map[string]any{"title": "Back end", "links": []map[string]any{{"id": shop, "relation": "parent"}}})
	front := create(map[string]any{"title": "Front end"})

	var it linked
	if code := c.do("PATCH", "/api/v1/items/"+front, map[string]any{"link": []map[string]any{
		{"id": shop, "relation": "parent"}, {"id": back, "relation": "after"},
	}}, &it); code != 200 || len(it.Links) != 3 {
		t.Fatalf("link: %d %+v", code, it)
	}
	c.do("POST", "/api/v1/items/"+back+"/complete", map[string]any{"note": "merged"}, nil)
	c.do("GET", "/api/v1/items/"+front+"?include=", nil, &it)
	want := []struct{ Relation, ID, Title, Kind, Status string }{
		{"parent", shop, "Shop", "todo", "open"},
		{"sibling", back, "Back end", "todo", "done"},
		{"after", back, "Back end", "todo", "done"},
	}
	if len(it.Links) != 3 || it.Links[0] != want[0] || it.Links[1] != want[1] || it.Links[2] != want[2] {
		t.Errorf("links = %+v", it.Links)
	}
	it = linked{}
	c.do("GET", "/api/v1/items/"+back, nil, &it)
	if len(it.Links) != 3 || it.Links[2].Relation != "before" || it.Links[2].ID != front {
		t.Errorf("the other side = %+v", it.Links)
	}

	it = linked{}
	if code := c.do("PATCH", "/api/v1/items/"+shop, map[string]any{"unlink": []string{front}}, &it); code != 200 || len(it.Links) != 1 {
		t.Errorf("unlink: %d %+v", code, it)
	}
	var e apiErr
	if code := c.do("PATCH", "/api/v1/items/"+shop, map[string]any{"link": []map[string]any{{"id": shop, "relation": "related"}}}, &e); code != 400 || e.Error.Field != "links" {
		t.Errorf("link to itself: %d %+v", code, e)
	}
	if code := c.do("PATCH", "/api/v1/items/"+shop, map[string]any{"link": []map[string]any{{"id": "td_zzzzzz", "relation": "related"}}}, &e); code != 404 {
		t.Errorf("link to a missing item: %d %+v", code, e)
	}
}

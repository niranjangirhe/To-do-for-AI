package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

const initBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`

func post(t *testing.T, url string, h map[string]string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(initBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range h {
		if k == "Host" {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestHealth(t *testing.T) {
	s := testutil.StartServer(t)
	resp, err := http.Get(s.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var h localserver.Health
	json.NewDecoder(resp.Body).Decode(&h)
	if !h.OK || h.App != localserver.AppName || h.Schema < 1 {
		t.Errorf("health = %+v", h)
	}
	if _, err := localserver.Probe(context.Background(), s.URL); err != nil {
		t.Errorf("probe: %v", err)
	}
}

func TestSecurityChecks(t *testing.T) {
	s := testutil.StartServer(t)
	auth := "Bearer " + testutil.Token
	cases := []struct {
		name string
		h    map[string]string
		want int
	}{
		{"no token", nil, http.StatusUnauthorized},
		{"wrong token", map[string]string{"Authorization": "Bearer nope"}, http.StatusUnauthorized},
		{"token ok", map[string]string{"Authorization": auth}, http.StatusOK},
		{"localhost host ok", map[string]string{"Authorization": auth, "Host": "localhost:1234"}, http.StatusOK},
		{"DNS rebinding host", map[string]string{"Authorization": auth, "Host": "evil.example.com"}, http.StatusForbidden},
		{"cross-site browser request", map[string]string{"Authorization": auth, "Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example.com"}, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := post(t, s.URL+"/mcp", c.h); got != c.want {
				t.Errorf("status = %d, want %d", got, c.want)
			}
		})
	}
}

var idRe = regexp.MustCompile(`td_[0-9a-z]{6}`)

// The full lifecycle over real HTTP with an MCP client, as an agent would.
func TestMCPLifecycle(t *testing.T) {
	s := testutil.StartServer(t)
	claude := testutil.Connect(t, s.URL, "claude-code", "")
	codex := testutil.Connect(t, s.URL, "some-client", "codex") // header wins over client name
	repo := "git@github.com:acme/mobile.git"

	out := testutil.MustCall(t, claude, "create_item", map[string]any{
		"title":   "Add offline sync",
		"summary": "Queue writes locally and reconcile on reconnect.",
		"context": "## Decisions\n- last-write-wins per field",
		"repo":    repo,
		"tags":    []string{"sync"},
	})
	id := idRe.FindString(out)
	if id == "" || !strings.Contains(out, "project mobile") {
		t.Fatalf("create output: %s", out)
	}

	out = testutil.MustCall(t, codex, "list_items", map[string]any{"repo": "https://github.com/acme/mobile"})
	if !strings.Contains(out, "1 item") || !strings.Contains(out, id) || !strings.Contains(out, "Queue writes locally") {
		t.Errorf("list: %s", out)
	}
	if strings.Contains(out, "last-write-wins") {
		t.Error("list leaked context; it must show summaries only")
	}

	out = testutil.MustCall(t, codex, "pull_item", map[string]any{"id": id})
	if !strings.Contains(out, "last-write-wins") || !strings.Contains(out, "in_progress") {
		t.Errorf("pull brief: %s", out)
	}
	testutil.MustCall(t, codex, "add_progress", map[string]any{"id": id, "step": "queue done", "note": "IndexedDB"})
	out = testutil.MustCall(t, codex, "update_context", map[string]any{"id": id, "context": "- Reconcile runs on app start too"})
	if !strings.Contains(out, "v2") {
		t.Errorf("update_context: %s", out)
	}
	testutil.MustCall(t, codex, "update_item", map[string]any{"id": id, "priority": "high"})

	text, isErr := testutil.Call(t, codex, "complete_item", map[string]any{"id": id, "note": ""})
	if !isErr || !strings.Contains(text, "final note is required") {
		t.Errorf("complete without note: isErr=%v %s", isErr, text)
	}
	testutil.MustCall(t, codex, "complete_item", map[string]any{"id": id, "note": "Merged in PR #42"})

	out = testutil.MustCall(t, claude, "get_item", map[string]any{"id": id})
	for _, want := range []string{"done", "high priority", "last-write-wins", "Reconcile runs on app start", "claude-code · created", "codex · pulled", "codex · done: Merged in PR #42"} {
		if !strings.Contains(out, want) {
			t.Errorf("get_item missing %q:\n%s", want, out)
		}
	}
	out = testutil.MustCall(t, claude, "get_item", map[string]any{"id": id, "skip_context": true, "skip_progress": true})
	if strings.Contains(out, "last-write-wins") || strings.Contains(out, "## Progress") {
		t.Errorf("skip flags ignored:\n%s", out)
	}

	out = testutil.MustCall(t, claude, "list_projects", nil)
	if !strings.Contains(out, "github.com/acme/mobile") {
		t.Errorf("list_projects: %s", out)
	}

	// Authors were recorded from the client name and the header.
	it, err := s.Svc.Get(context.Background(), id, core.GetOptions{Progress: true})
	if err != nil {
		t.Fatal(err)
	}
	if it.CreatedBy.Name != "claude-code" || it.CreatedBy.Type != core.AuthorAgent {
		t.Errorf("created_by = %+v", it.CreatedBy)
	}
	if last := it.Progress[len(it.Progress)-1]; last.Author.Name != "codex" {
		t.Errorf("last progress author = %+v", last.Author)
	}
}

func TestMCPErrorsAreActionable(t *testing.T) {
	s := testutil.StartServer(t)
	cs := testutil.Connect(t, s.URL, "claude-code", "")

	text, isErr := testutil.Call(t, cs, "create_item", map[string]any{"title": "x", "summary": ""})
	if !isErr || !strings.Contains(text, "summary") {
		t.Errorf("empty summary: %v %s", isErr, text)
	}
	text, isErr = testutil.Call(t, cs, "get_item", map[string]any{"id": "td_zzzzzz"})
	if !isErr || !strings.Contains(text, "list_items") {
		t.Errorf("missing item: %v %s", isErr, text)
	}
	text, isErr = testutil.Call(t, cs, "update_item", map[string]any{"id": "td_zzzzzz", "status": "done"})
	if !isErr {
		t.Errorf("update missing item: %s", text)
	}
}

func TestDuplicateWarningOverMCP(t *testing.T) {
	s := testutil.StartServer(t)
	cs := testutil.Connect(t, s.URL, "claude-code", "")
	testutil.MustCall(t, cs, "create_item", map[string]any{
		"title": "Add offline sync to the mobile app", "summary": "Queue writes locally and reconcile on reconnect.",
	})
	out := testutil.MustCall(t, cs, "create_item", map[string]any{
		"title": "Offline sync for mobile", "summary": "Reconcile queued writes when the app reconnects.",
	})
	if !strings.Contains(out, "Similar open items") {
		t.Errorf("no duplicate warning: %s", out)
	}
}

func TestPrompts(t *testing.T) {
	s := testutil.StartServer(t)
	cs := testutil.Connect(t, s.URL, "claude-code", "")
	var names []string
	for p, err := range cs.Prompts(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "handoff,pull,save-for-later" {
		t.Errorf("prompts = %v", names)
	}
}

func TestQuestionsOverMCP(t *testing.T) {
	s := testutil.StartServer(t)
	claude := testutil.Connect(t, s.URL, "claude-code", "")
	codex := testutil.Connect(t, s.URL, "codex", "")

	id := idRe.FindString(testutil.MustCall(t, claude, "create_item", map[string]any{
		"title": "Build checkout", "summary": "Checkout page for the shop.",
	}))
	testutil.MustCall(t, claude, "pull_item", map[string]any{"id": id})

	qRe := regexp.MustCompile(`q_[0-9a-z]{6}`)
	out := testutil.MustCall(t, claude, "ask_question", map[string]any{"id": id, "question": "Stripe or Paddle?"})
	q1 := qRe.FindString(out)
	if q1 == "" || !strings.Contains(out, id) {
		t.Fatalf("ask_question: %s", out)
	}
	q2 := qRe.FindString(testutil.MustCall(t, claude, "ask_question", map[string]any{"id": id, "question": "Which currency?"}))

	out = testutil.MustCall(t, codex, "list_items", nil)
	if !strings.Contains(out, "in_progress · 2 open questions") {
		t.Errorf("list doesn't show the open questions: %s", out)
	}

	// The user answers in an app.
	if _, err := s.Svc.Answer(context.Background(), q1, "Stripe", core.Author{Type: core.AuthorHuman, Name: "tester"}); err != nil {
		t.Fatal(err)
	}
	// The asking agent hears about it at its next write, once.
	out = testutil.MustCall(t, claude, "add_progress", map[string]any{"id": id, "step": "cart done"})
	if !strings.Contains(out, "New answer on this item:\n- "+q1+": Stripe") {
		t.Errorf("add_progress doesn't mention the answer: %s", out)
	}
	out = testutil.MustCall(t, claude, "update_context", map[string]any{"id": id, "context": "Cart is in cart.ts"})
	if strings.Contains(out, "New answer") {
		t.Errorf("mentioned twice: %s", out)
	}

	// Another agent opens the to-do and sees both questions.
	out = testutil.MustCall(t, codex, "get_item", map[string]any{"id": id})
	for _, want := range []string{"## Questions for the user", q1 + " · answered · claude-code asked", "Answer (tester, ", "Stripe", q2 + " · open · "} {
		if !strings.Contains(out, want) {
			t.Errorf("get_item misses %q:\n%s", want, out)
		}
	}
	out = testutil.MustCall(t, codex, "list_items", nil)
	if !strings.Contains(out, "· 1 open question ·") {
		t.Errorf("list: %s", out)
	}

	// Told to by the user, codex answers: recorded as on their behalf.
	out = testutil.MustCall(t, codex, "answer_question", map[string]any{"question_id": q2, "answer": "EUR"})
	if !strings.Contains(out, "on the user's behalf") {
		t.Errorf("answer_question: %s", out)
	}
	out = testutil.MustCall(t, claude, "pull_item", map[string]any{"id": id})
	if !strings.Contains(out, "Answer (codex on the user's behalf, ") || !strings.Contains(out, "EUR") {
		t.Errorf("brief:\n%s", out)
	}

	// Withdrawing, and errors an agent can act on.
	q3 := qRe.FindString(testutil.MustCall(t, claude, "ask_question", map[string]any{"id": id, "question": "Dark mode?"}))
	out = testutil.MustCall(t, claude, "answer_question", map[string]any{"question_id": q3, "withdraw": true})
	if !strings.Contains(out, "Withdrew "+q3) {
		t.Errorf("withdraw: %s", out)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"answer_question", map[string]any{"question_id": q3, "answer": "Yes"}, "closed without an answer"},
		{"answer_question", map[string]any{"question_id": q2}, "answer: is required"},
		{"answer_question", map[string]any{"question_id": "q_zzzzzz", "answer": "x"}, "not found"},
		{"ask_question", map[string]any{"id": id, "question": " "}, "question: is required"},
	} {
		text, isErr := testutil.Call(t, claude, c.tool, c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s %v: isErr=%v %s", c.tool, c.args, isErr, text)
		}
	}
}

func TestLinksOverMCP(t *testing.T) {
	s := testutil.StartServer(t)
	cs := testutil.Connect(t, s.URL, "claude-code", "")
	create := func(title string, links ...map[string]any) (string, string) {
		args := map[string]any{"title": title, "summary": title + " for the shop."}
		if len(links) > 0 {
			args["links"] = links
		}
		out := testutil.MustCall(t, cs, "create_item", args)
		return idRe.FindString(out), out
	}

	// Work splits: a parent and three branches, linked as they are created.
	shop, _ := create("Shop")
	back, out := create("Back end", map[string]any{"id": shop, "relation": "parent"})
	if !strings.Contains(out, "Linked: parent "+shop+".") {
		t.Errorf("create with a link: %s", out)
	}
	front, _ := create("Front end", map[string]any{"id": shop, "relation": "parent"}, map[string]any{"id": back, "relation": "after"})
	deploy, _ := create("Deployment")
	out = testutil.MustCall(t, cs, "update_item", map[string]any{"id": deploy, "link": []map[string]any{
		{"id": shop, "relation": "parent"}, {"id": front, "relation": "after"}, {"id": back, "relation": "related"},
	}})
	if !strings.Contains(out, "Linked: parent "+shop+", sibling "+back+", sibling "+front+", after "+front+", related "+back+".") {
		t.Errorf("update_item with links: %s", out)
	}

	// The agent that opens one branch finds the others.
	testutil.MustCall(t, cs, "complete_item", map[string]any{"id": back, "note": "API merged; responses are JSON:API"})
	out = testutil.MustCall(t, cs, "pull_item", map[string]any{"id": front})
	for _, want := range []string{
		"## Linked items",
		"- parent: " + shop + " · todo · open — Shop",
		"- sibling (same parent): " + back + " · todo · done — Back end",
		"- sibling (same parent): " + deploy + " · todo · open — Deployment",
		"- comes after: " + back + " · todo · done — Back end",
		"- comes before: " + deploy + " · todo · open — Deployment",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("brief misses %q:\n%s", want, out)
		}
	}
	out = testutil.MustCall(t, cs, "get_item", map[string]any{"id": shop, "skip_context": true, "skip_progress": true})
	if !strings.Contains(out, "- child: "+front+" · todo · in_progress — Front end") {
		t.Errorf("get_item on the parent:\n%s", out)
	}

	out = testutil.MustCall(t, cs, "update_item", map[string]any{"id": deploy, "unlink": []string{back, front, shop}})
	if !strings.Contains(out, "No linked items.") {
		t.Errorf("unlink: %s", out)
	}
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"id": deploy, "link": []map[string]any{{"id": deploy, "relation": "related"}}}, "can't be linked to itself"},
		{map[string]any{"id": deploy, "link": []map[string]any{{"id": back, "relation": "blocks"}}}, "use parent, child, after, before or related"},
		{map[string]any{"id": deploy, "link": []map[string]any{{"id": "td_zzzzzz", "relation": "parent"}}}, "not found"},
		{map[string]any{"id": deploy, "unlink": []string{back}}, "isn't linked"},
	} {
		text, isErr := testutil.Call(t, cs, "update_item", c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("update_item %v: isErr=%v %s", c.args, isErr, text)
		}
	}
}

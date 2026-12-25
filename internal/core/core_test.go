package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

var (
	claude = Author{Type: AuthorAgent, Name: "claude-code"}
	codex  = Author{Type: AuthorAgent, Name: "codex"}
	human  = Author{Type: AuthorHuman, Name: "niranjan"}
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(context.Background(), pgtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db)
	// Deterministic, strictly increasing clock so ordering is testable.
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	n := 0
	s.now = func() time.Time { n++; return base.Add(time.Duration(n) * time.Second) }
	return s
}

func mustCreate(t *testing.T, s *Service, in CreateInput) *Item {
	t.Helper()
	res, err := s.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("create %q: %v", in.Title, err)
	}
	return res.Item
}

func wantValidation(t *testing.T, err error, field string) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError on %q", err, field)
	}
	if ve.Field != field {
		t.Fatalf("validation field = %q (%v), want %q", ve.Field, err, field)
	}
}

func TestTodoLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)

	res, err := s.Create(ctx, CreateInput{
		Title:   "Add offline sync to the mobile app",
		Summary: "Queue writes locally and reconcile on reconnect. Do after v2.",
		Context: "## Decisions\n- last-write-wins per field",
		Tags:    []string{"Sync", "feature", "sync"},
		Repo:    "git@github.com:Acme/Mobile.git",
		Author:  claude,
	})
	if err != nil {
		t.Fatal(err)
	}
	it := res.Item
	if !strings.HasPrefix(it.ID, "td_") || len(it.ID) != 9 {
		t.Errorf("id = %q, want td_ + 6 chars", it.ID)
	}
	if it.Status != StatusOpen || it.Kind != KindTodo || it.Priority != PriorityNormal {
		t.Errorf("defaults wrong: %+v", it)
	}
	if it.Project == nil || it.Project.GitRemote != "github.com/acme/mobile" || it.Project.Name != "mobile" {
		t.Errorf("project = %+v, want auto-created from remote", it.Project)
	}
	if strings.Join(it.Tags, ",") != "feature,sync" {
		t.Errorf("tags = %v, want normalized [feature sync]", it.Tags)
	}
	if it.ContextVersion != 1 {
		t.Errorf("context_version = %d, want 1", it.ContextVersion)
	}

	// Same repo in another form finds the same project.
	list, err := s.List(ctx, ListFilter{Repo: "https://github.com/acme/mobile"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != it.ID || list.Items[0].Summary == "" {
		t.Fatalf("list by repo = %+v", list.Items)
	}

	pulled, err := s.Pull(ctx, it.ID, codex)
	if err != nil {
		t.Fatal(err)
	}
	if pulled.Item.Status != StatusInProgress {
		t.Errorf("status after pull = %s", pulled.Item.Status)
	}
	for _, want := range []string{"# Add offline sync", "last-write-wins", "**Summary:**", "complete_item"} {
		if !strings.Contains(pulled.Brief, want) {
			t.Errorf("brief missing %q:\n%s", want, pulled.Brief)
		}
	}

	if _, err := s.AddProgress(ctx, it.ID, "queue done", "writes are queued in IndexedDB", codex); err != nil {
		t.Fatal(err)
	}

	_, err = s.Complete(ctx, it.ID, "  ", codex)
	wantValidation(t, err, "note")

	done, err := s.Complete(ctx, it.ID, "Merged in PR #42 (src/sync/queue.ts)", codex)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != StatusDone || done.CompletedAt == nil {
		t.Errorf("after complete: status=%s completed_at=%v", done.Status, done.CompletedAt)
	}
	steps := []string{}
	for _, p := range done.Progress {
		steps = append(steps, p.Step)
	}
	if got := strings.Join(steps, "|"); got != "created|pulled|queue done|done" {
		t.Errorf("progress steps = %s", got)
	}
	if last := done.Progress[len(done.Progress)-1]; last.Author.Name != "codex" || !strings.Contains(last.Note, "PR #42") {
		t.Errorf("final entry = %+v", last)
	}

	// Done items are hidden by default, shown on request.
	list, _ = s.List(ctx, ListFilter{})
	if len(list.Items) != 0 {
		t.Errorf("default list shows done items: %+v", list.Items)
	}
	list, _ = s.List(ctx, ListFilter{IncludeClosed: true})
	if len(list.Items) != 1 {
		t.Errorf("include_closed list = %+v", list.Items)
	}

	_, err = s.Pull(ctx, it.ID, codex)
	wantValidation(t, err, "status")
}

func TestHandoffLifecycleAndConvert(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)

	h := mustCreate(t, s, CreateInput{
		Kind:    KindHandoff,
		Title:   "Finish the export command",
		Summary: "JSON export works; Markdown export half done on branch wip/export.",
		Context: "## Done\n- JSON\n## Left\n- Markdown",
		For:     "codex",
		Author:  claude,
	})
	if h.Status != StatusOpen || h.For != "codex" {
		t.Fatalf("handoff = %+v", h)
	}

	pulled, err := s.Pull(ctx, h.ID, codex)
	if err != nil {
		t.Fatal(err)
	}
	if pulled.Item.Status != StatusPickedUp {
		t.Errorf("status = %s, want picked_up", pulled.Item.Status)
	}
	if !strings.Contains(pulled.Brief, "Handed off by claude-code for codex") {
		t.Errorf("brief:\n%s", pulled.Brief)
	}

	// in_progress isn't a handoff status.
	st := StatusInProgress
	_, err = s.Update(ctx, h.ID, UpdateInput{Status: &st, Author: codex})
	wantValidation(t, err, "status")

	td, err := s.Convert(ctx, h.ID, KindTodo, codex)
	if err != nil {
		t.Fatal(err)
	}
	if td.Kind != KindTodo || td.Status != StatusInProgress || td.ID != h.ID {
		t.Errorf("converted = %+v", td)
	}
}

func TestAgentRules(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)

	_, err := s.Create(ctx, CreateInput{Title: "No summary", Author: claude})
	wantValidation(t, err, "summary")

	_, err = s.Create(ctx, CreateInput{Title: "x", Summary: "y", Author: Author{Type: AuthorAgent}})
	wantValidation(t, err, "author.name")

	_, err = s.Create(ctx, CreateInput{Title: "x", Summary: strings.Repeat("a", MaxSummaryLen+1), Author: claude})
	wantValidation(t, err, "summary")

	// People don't need a summary.
	it := mustCreate(t, s, CreateInput{Title: "Book hospital appointment", Author: human})

	// An agent adding context to a summary-less item must supply one.
	_, err = s.UpdateContext(ctx, it.ID, "Dr. Rao, Tuesday 10am", ContextReplace, nil, claude)
	wantValidation(t, err, "summary")

	empty := ""
	_, err = s.Update(ctx, it.ID, UpdateInput{Summary: &empty, Author: claude})
	wantValidation(t, err, "summary")

	done := StatusDone
	_, err = s.Update(ctx, it.ID, UpdateInput{Status: &done, Author: human})
	wantValidation(t, err, "status")

	_, err = s.Get(ctx, "td_nope00", GetOptions{})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("get missing: %v", err)
	}
}

func TestContextVersions(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "t", Summary: "s", Author: claude})
	if it.ContextVersion != 0 {
		t.Fatalf("version = %d, want 0 with no context", it.ContextVersion)
	}

	if _, err := s.UpdateContext(ctx, it.ID, "first", ContextReplace, nil, claude); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateContext(ctx, it.ID, "second", ContextAppend, nil, codex); err != nil {
		t.Fatal(err)
	}
	// Same text again: no new version.
	if _, err := s.UpdateContext(ctx, it.ID, "first\n\nsecond", ContextReplace, nil, codex); err != nil {
		t.Fatal(err)
	}
	newSummary := "updated summary"
	if _, err := s.UpdateContext(ctx, it.ID, "third", ContextReplace, &newSummary, codex); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, it.ID, GetOptions{Context: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.ContextVersion != 3 || *got.Context != "third" || got.Summary != newSummary {
		t.Errorf("item = v%d %q %q", got.ContextVersion, *got.Context, got.Summary)
	}
	vs, err := s.ContextVersions(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 3 || vs[1].Author.Name != "codex" {
		t.Errorf("versions = %+v", vs)
	}
	v2, err := s.ContextAt(ctx, it.ID, 2)
	if err != nil || v2 != "first\n\nsecond" {
		t.Errorf("v2 = %q, %v", v2, err)
	}

	_, err = s.UpdateContext(ctx, it.ID, strings.Repeat("x", MaxContextLen), ContextAppend, nil, codex)
	wantValidation(t, err, "context")
}

func TestStatusChangesAreLogged(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "t", Author: human})

	blocked := StatusBlocked
	if _, err := s.Update(ctx, it.ID, UpdateInput{Status: &blocked, Author: human}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, it.ID, "done anyway", human); err != nil {
		t.Fatal(err)
	}
	open := StatusOpen
	reopened, err := s.Update(ctx, it.ID, UpdateInput{Status: &open, Author: human})
	if err != nil {
		t.Fatal(err)
	}
	if reopened.CompletedAt != nil {
		t.Error("completed_at not cleared on reopen")
	}
	full, _ := s.Get(ctx, it.ID, GetOptions{Progress: true})
	notes := []string{}
	for _, p := range full.Progress {
		if p.Step == "status" {
			notes = append(notes, p.Note)
		}
	}
	if strings.Join(notes, "|") != "open → blocked|done → open" {
		t.Errorf("status log = %v", notes)
	}
}

func TestListFiltersSearchAndPaging(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	a := mustCreate(t, s, CreateInput{Title: "Fix login redirect", Summary: "Users land on 404 after OAuth.", Tags: []string{"bug"}, Repo: "github.com/acme/web", Author: claude})
	mustCreate(t, s, CreateInput{Title: "Write onboarding docs", Summary: "Quick start for new users.", Repo: "github.com/acme/web", Author: claude})
	mustCreate(t, s, CreateInput{Kind: KindHandoff, Title: "Half-done billing refactor", Summary: "Stripe webhooks moved; invoices left.", Author: claude})
	mustCreate(t, s, CreateInput{Title: "Buy milk", Author: human})

	cases := []struct {
		name string
		f    ListFilter
		want int
	}{
		{"all open", ListFilter{}, 4},
		{"repo", ListFilter{Repo: "git@github.com:acme/web.git"}, 2},
		{"unknown repo is empty, not an error", ListFilter{Repo: "github.com/acme/other"}, 0},
		{"kind", ListFilter{Kind: KindHandoff}, 1},
		{"tag", ListFilter{Tag: "BUG"}, 1},
		{"search summary", ListFilter{Query: "oauth"}, 1},
		{"search prefix + stemming", ListFilter{Query: "webhook"}, 1},
		{"search with FTS syntax chars is safe", ListFilter{Query: `login" (*:`}, 1},
		{"status", ListFilter{Statuses: []Status{StatusInProgress}}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := s.List(ctx, c.f)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Items) != c.want {
				t.Errorf("got %d items, want %d: %+v", len(res.Items), c.want, res.Items)
			}
		})
	}

	// Newest change first, and paging covers everything exactly once.
	if _, err := s.AddProgress(ctx, a.ID, "investigating", "", claude); err != nil {
		t.Fatal(err)
	}
	page1, _ := s.List(ctx, ListFilter{Limit: 3})
	if page1.Items[0].ID != a.ID {
		t.Errorf("first item = %s, want most recently touched %s", page1.Items[0].ID, a.ID)
	}
	if page1.NextCursor == "" {
		t.Fatal("expected next_cursor")
	}
	page2, _ := s.List(ctx, ListFilter{Limit: 3, Cursor: page1.NextCursor})
	if len(page2.Items) != 1 || page2.NextCursor != "" {
		t.Errorf("page2 = %+v cursor=%q", page2.Items, page2.NextCursor)
	}
}

func TestDuplicateCheck(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	orig := mustCreate(t, s, CreateInput{
		Title: "Add offline sync to the mobile app", Summary: "Queue writes locally and reconcile on reconnect.",
		Repo: "github.com/acme/mobile", Author: claude,
	})

	res, err := s.Create(ctx, CreateInput{
		Title: "Offline sync for mobile", Summary: "Reconcile queued writes when the app reconnects.",
		Repo: "github.com/acme/mobile", Author: codex,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Similar) != 1 || res.Similar[0].ID != orig.ID {
		t.Errorf("similar = %+v, want %s", res.Similar, orig.ID)
	}

	res, err = s.Create(ctx, CreateInput{
		Title: "Rotate the API keys", Summary: "Old keys leaked in a log file.",
		Repo: "github.com/acme/mobile", Author: codex,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Similar) != 0 {
		t.Errorf("unrelated item flagged as similar: %+v", res.Similar)
	}

	// Other projects are not checked.
	res, _ = s.Create(ctx, CreateInput{
		Title: "Add offline sync to the mobile app", Summary: "Queue writes locally and reconcile on reconnect.",
		Repo: "github.com/acme/other", Author: codex,
	})
	if len(res.Similar) != 0 {
		t.Errorf("duplicate check crossed projects: %+v", res.Similar)
	}
}

func TestProjects(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	p, err := s.CreateProject(ctx, "", "https://github.com/acme/api.git")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "api" {
		t.Errorf("name = %q", p.Name)
	}
	_, err = s.CreateProject(ctx, "dup", "git@github.com:acme/api")
	wantValidation(t, err, "repo")

	personal, err := s.CreateProject(ctx, "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	it := mustCreate(t, s, CreateInput{Title: "Renew passport", ProjectID: personal.ID, Author: human})
	if it.Project == nil || it.Project.ID != personal.ID {
		t.Errorf("project = %+v", it.Project)
	}
	none := ""
	moved, err := s.Update(ctx, it.ID, UpdateInput{ProjectID: &none, Author: human})
	if err != nil || moved.Project != nil {
		t.Errorf("remove project: %+v %v", moved, err)
	}

	got, err := s.ProjectByRemote(ctx, "ssh://git@github.com:22/acme/api.git")
	if err != nil || got.ID != p.ID {
		t.Errorf("by remote = %+v %v", got, err)
	}
	ps, _ := s.ListProjects(ctx)
	if len(ps) != 2 {
		t.Errorf("projects = %+v", ps)
	}
}

func TestDelete(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "Temporary thing", Summary: "delete me", Author: claude})
	if err := s.Delete(ctx, it.ID, human); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, it.ID, GetOptions{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("get after delete: %v", err)
	}
	res, _ := s.List(ctx, ListFilter{Query: "temporary"})
	if len(res.Items) != 0 {
		t.Error("deleted item still found by search")
	}
	if err := s.Delete(ctx, it.ID, human); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestNormalizeRemote(t *testing.T) {
	cases := map[string]string{
		"git@github.com:Acme/App.git":            "github.com/acme/app",
		"https://github.com/acme/app":            "github.com/acme/app",
		"https://github.com/acme/app.git/":       "github.com/acme/app",
		"https://user:token@github.com/acme/app": "github.com/acme/app",
		"ssh://git@github.com:22/acme/app.git":   "github.com/acme/app",
		"github.com/acme/app":                    "github.com/acme/app",
		"https://gitlab.com/group/sub/app.git":   "gitlab.com/group/sub/app",
		"":                                       "",
		"not a remote":                           "",
	}
	for in, want := range cases {
		if got := NormalizeRemote(in); got != want {
			t.Errorf("NormalizeRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

// Several agents writing at once must never see "database is locked".
func TestConcurrentWriters(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	s.now = time.Now // the test clock isn't goroutine-safe
	const writers, each = 8, 25
	errs := make(chan error, writers*each)
	for w := range writers {
		go func() {
			a := Author{Type: AuthorAgent, Name: "agent-" + string(rune('a'+w))}
			for i := range each {
				res, err := s.Create(ctx, CreateInput{Title: "task", Summary: "concurrent write test", Author: a})
				if err == nil {
					_, err = s.AddProgress(ctx, res.Item.ID, "step", string(rune('0'+i%10)), a)
				}
				if err == nil {
					_, err = s.List(ctx, ListFilter{Limit: 5})
				}
				errs <- err
			}
		}()
	}
	for range writers * each {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	res, _ := s.List(ctx, ListFilter{Limit: MaxListLimit})
	if len(res.Items) != MaxListLimit || res.NextCursor == "" {
		t.Errorf("expected %d items with more pages, got %d", writers*each, len(res.Items))
	}
}

func TestEventsAndActivity(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	var got []string
	unsub := s.OnChange(func(e Event) { got = append(got, string(e.Type)+":"+e.Author.Name) })

	it := mustCreate(t, s, CreateInput{Title: "Watch me", Summary: "events test", Context: "v1", Author: claude})
	if _, err := s.Pull(ctx, it.ID, codex); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateContext(ctx, it.ID, "more", ContextAppend, nil, codex); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, it.ID, "shipped", codex); err != nil {
		t.Fatal(err)
	}
	// Failed writes publish nothing.
	if _, err := s.Complete(ctx, it.ID, "again", codex); err == nil {
		t.Fatal("expected error completing twice")
	}
	unsub()
	if _, err := s.AddProgress(ctx, it.ID, "after", "", codex); err != nil {
		t.Fatal(err)
	}
	want := "item.created:claude-code|item.updated:codex|item.updated:codex|item.updated:codex"
	if strings.Join(got, "|") != want {
		t.Errorf("events = %v\nwant     %s", got, want)
	}

	acts, err := s.Activity(ctx, ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var seq []string
	for _, a := range acts {
		label := a.Step
		if a.Type == "context" {
			label = "context v" + string(rune('0'+a.Version))
		}
		seq = append(seq, label+"/"+a.Author.Name)
	}
	if strings.Join(seq, "|") != "after/codex|done/codex|context v2/codex|pulled/codex|created/claude-code" {
		t.Errorf("activity = %v", seq)
	}
	if acts[0].ItemTitle != "Watch me" {
		t.Errorf("title = %q", acts[0].ItemTitle)
	}

	page, _ := s.Activity(ctx, ActivityFilter{Before: acts[1].At, Limit: 2})
	if len(page) != 2 || page[0].Type != "context" {
		t.Errorf("paged activity = %+v", page)
	}
}

// The first version of the context is part of creating the item, unless the
// item was created without one.
func TestActivityShowsAFirstContextWrittenLater(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	with := mustCreate(t, s, CreateInput{Title: "With", Summary: "Has notes.", Context: "v1", Author: claude})
	without := mustCreate(t, s, CreateInput{Title: "Without", Summary: "Has none yet.", Author: claude})
	for _, id := range []string{with.ID, without.ID} {
		if _, err := s.UpdateContext(ctx, id, "more", "append", nil, codex); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]string{with.ID: "context 2|created 0", without.ID: "context 1|created 0"} {
		acts, err := s.Activity(ctx, ActivityFilter{ItemID: id})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, a := range acts {
			what := a.Step
			if a.Type == "context" {
				what = a.Type
			}
			got = append(got, fmt.Sprintf("%s %d", what, a.Version))
		}
		if strings.Join(got, "|") != want {
			t.Errorf("activity = %v, want %s", got, want)
		}
	}
}

func TestChatAuthorship(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	chatA := Author{Type: AuthorAgent, Name: "claude-code", SessionID: "sess-a", SessionName: "Build the\nmacOS app"}
	chatB := Author{Type: AuthorAgent, Name: "claude-code", SessionID: "sess-b", SessionName: "Marketing site"}
	a := mustCreate(t, s, CreateInput{Title: "A", Summary: "From chat A.", Author: chatA})
	b := mustCreate(t, s, CreateInput{Title: "B", Summary: "From chat B.", Author: chatB})
	if _, err := s.AddProgress(ctx, a.ID, "worked", "", chatB); err != nil {
		t.Fatal(err)
	}

	it, _ := s.Get(ctx, a.ID, GetOptions{Progress: true})
	if it.CreatedBy.SessionName != "Build the macOS app" || it.CreatedBy.SessionID != "sess-a" {
		t.Errorf("created_by = %+v (name should be one clean line)", it.CreatedBy)
	}
	if p := it.Progress[len(it.Progress)-1]; p.Author.SessionID != "sess-b" {
		t.Errorf("progress author = %+v", p.Author)
	}

	ids := func(f ListFilter) []string {
		res, err := s.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range res.Items {
			out = append(out, x.ID)
		}
		return out
	}
	if got := ids(ListFilter{Session: "sess-a"}); len(got) != 1 || got[0] != a.ID {
		t.Errorf("chat A touched %v", got)
	}
	if got := ids(ListFilter{Session: "MARKETING"}); len(got) != 2 {
		t.Errorf("chat B (by name) touched %v, want both %s and %s", got, a.ID, b.ID)
	}
	act, err := s.Activity(ctx, ActivityFilter{Session: "sess-b"})
	if err != nil || len(act) != 2 {
		t.Fatalf("chat B activity = %+v, %v", act, err)
	}

	id, name := CleanSession(" x ", strings.Repeat("é", 200))
	if id != "x" || len([]rune(name)) != MaxSessionNameLen {
		t.Errorf("clean: %q, %d runes", id, len([]rune(name)))
	}
}

func TestListCountsWorkStepsOnly(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "Ship the simple view", Summary: "A plain view for the viewer.", Author: claude})
	steps := func() int {
		t.Helper()
		res, err := s.List(ctx, ListFilter{IncludeClosed: true, Query: "simple"})
		if err != nil || len(res.Items) != 1 {
			t.Fatalf("list: %v, %+v", err, res)
		}
		return res.Items[0].Steps
	}

	// Created and pulled are automatic: nothing done yet.
	if _, err := s.Pull(ctx, it.ID, claude); err != nil {
		t.Fatal(err)
	}
	if n := steps(); n != 0 {
		t.Fatalf("after pull: steps = %d, want 0", n)
	}
	if _, err := s.AddProgress(ctx, it.ID, "investigated", "", claude); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, it.ID, "shipped", claude); err != nil {
		t.Fatal(err)
	}
	if n := steps(); n != 1 {
		t.Fatalf("after work and complete: steps = %d, want 1", n)
	}
}

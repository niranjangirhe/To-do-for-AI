package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func steps(it *Item) string {
	var out []string
	for _, p := range it.Progress {
		s := p.Step
		if p.Note != "" {
			s += "(" + p.Note + ")"
		}
		out = append(out, s)
	}
	return strings.Join(out, "|")
}

func TestQuestionsAreAskedAndAnsweredSeparately(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "Build the API", Summary: "REST API for the shop.", Author: claude})
	if _, err := s.Pull(ctx, it.ID, claude); err != nil {
		t.Fatal(err)
	}

	db, err := s.Ask(ctx, it.ID, "  Which database?\n- Postgres\n- SQLite ", claude)
	if err != nil {
		t.Fatal(err)
	}
	port, err := s.Ask(ctx, it.ID, "Which port?", claude)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(db.ID, "q_") || db.ID == port.ID || db.ItemID != it.ID || db.Status != QuestionOpen ||
		db.Question != "Which database?\n- Postgres\n- SQLite" || db.AskedBy.Name != "claude-code" {
		t.Fatalf("asked: %+v, %+v", db, port)
	}

	// Asking leaves the status alone; the list says the item needs the user.
	list, err := s.List(ctx, ListFilter{})
	if err != nil || len(list.Items) != 1 || list.Items[0].OpenQuestions != 2 || list.Items[0].Status != StatusInProgress {
		t.Fatalf("list: %+v, %v", list, err)
	}

	// The user answers one; a second agent sees both with the answer.
	got, err := s.Answer(ctx, port.ID, " 8080 ", human)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != QuestionAnswered || got.Answer != "8080" || got.AnsweredBy == nil || got.AnsweredBy.Name != "niranjan" ||
		got.OnBehalf || got.AnsweredAt == nil {
		t.Fatalf("answered: %+v", got)
	}
	seen, err := s.Get(ctx, it.ID, GetOptions{Progress: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen.Questions) != 2 || seen.Questions[0].ID != db.ID || seen.Questions[0].Status != QuestionOpen ||
		seen.Questions[1].Answer != "8080" {
		t.Fatalf("questions on the item: %+v", seen.Questions)
	}
	if want := "created|pulled|question(Which database?\n- Postgres\n- SQLite)|question(Which port?)|answer(8080)"; steps(seen) != want {
		t.Errorf("progress = %s\nwant       %s", steps(seen), want)
	}
	if seen.UpdatedBy.Name != "niranjan" {
		t.Errorf("updated_by = %+v", seen.UpdatedBy)
	}
	brief := Brief(seen)
	for _, want := range []string{
		"## Questions for the user",
		db.ID + " · open · claude-code asked 2026-12-20 10:00: Which database?\n  - Postgres\n  - SQLite\n",
		port.ID + " · answered · claude-code asked",
		"  Answer (niranjan, 2026-12-20 10:00): 8080\n",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief misses %q:\n%s", want, brief)
		}
	}

	// An agent answers only when told to; it is recorded as on the user's behalf.
	got, err = s.Answer(ctx, db.ID, "Postgres", codex)
	if err != nil || !got.OnBehalf || got.AnsweredBy.Name != "codex" {
		t.Fatalf("answer by an agent: %+v, %v", got, err)
	}
	seen, _ = s.Get(ctx, it.ID, GetOptions{})
	if !strings.Contains(Brief(seen), "Answer (codex on the user's behalf, ") {
		t.Errorf("brief doesn't say on whose behalf:\n%s", Brief(seen))
	}
	list, _ = s.List(ctx, ListFilter{})
	if list.Items[0].OpenQuestions != 0 || list.Items[0].Status != StatusInProgress {
		t.Errorf("after all answers: %+v", list.Items[0])
	}

	// An answer can be changed; the earlier one stays in progress.
	got, err = s.Answer(ctx, db.ID, "SQLite after all", human)
	if err != nil || got.Answer != "SQLite after all" || got.OnBehalf || got.AnsweredBy.Name != "niranjan" {
		t.Fatalf("changed answer: %+v, %v", got, err)
	}
	seen, _ = s.Get(ctx, it.ID, GetOptions{Progress: true})
	if !strings.HasSuffix(steps(seen), "answer(8080)|answer(Postgres)|answer(SQLite after all)") {
		t.Errorf("progress = %s", steps(seen))
	}
}

func TestQuestionRules(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "Deploy", Summary: "Ship it.", Author: claude})

	_, err := s.Ask(ctx, it.ID, "  ", claude)
	wantValidation(t, err, "question")
	_, err = s.Ask(ctx, it.ID, strings.Repeat("x", MaxQuestionLen+1), claude)
	wantValidation(t, err, "question")
	if _, err = s.Ask(ctx, "td_nope", "Where?", claude); !errors.Is(err, ErrNotFound) {
		t.Errorf("ask on a missing item: %v", err)
	}
	if _, err = s.Answer(ctx, "q_nope", "x", human); !errors.Is(err, ErrNotFound) {
		t.Errorf("answer a missing question: %v", err)
	}
	q, err := s.Ask(ctx, it.ID, "Where?", claude)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Answer(ctx, q.ID, "", human)
	wantValidation(t, err, "answer")

	// Withdrawn: closed without an answer, and it can't be answered any more.
	got, err := s.Withdraw(ctx, q.ID, claude)
	if err != nil || got.Status != QuestionClosed || got.ClosedAt == nil || got.Answer != "" {
		t.Fatalf("withdraw: %+v, %v", got, err)
	}
	_, err = s.Withdraw(ctx, q.ID, claude)
	wantValidation(t, err, "question")
	_, err = s.Answer(ctx, q.ID, "Fly.io", human)
	wantValidation(t, err, "question")
	seen, _ := s.Get(ctx, it.ID, GetOptions{Progress: true})
	if !strings.HasSuffix(steps(seen), "question(Where?)|question withdrawn(Where?)") {
		t.Errorf("progress = %s", steps(seen))
	}
	if !strings.Contains(Brief(seen), q.ID+" · closed without an answer · ") {
		t.Errorf("brief:\n%s", Brief(seen))
	}

	// Finishing or cancelling an item closes its open questions.
	open, _ := s.Ask(ctx, it.ID, "Which region?", claude)
	answered, _ := s.Ask(ctx, it.ID, "Which plan?", claude)
	if _, err := s.Answer(ctx, answered.ID, "Free", human); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, it.ID, "Deployed", claude); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Question(ctx, open.ID); got.Status != QuestionClosed {
		t.Errorf("open question after done: %+v", got)
	}
	if got, _ := s.Question(ctx, answered.ID); got.Status != QuestionAnswered || got.Answer != "Free" {
		t.Errorf("answered question after done: %+v", got)
	}
	_, err = s.Ask(ctx, it.ID, "Too late?", claude)
	wantValidation(t, err, "status")

	other := mustCreate(t, s, CreateInput{Title: "Other", Summary: "Another one.", Author: claude})
	q2, _ := s.Ask(ctx, other.ID, "Go on?", claude)
	cancelled := StatusCancelled
	if _, err := s.Update(ctx, other.ID, UpdateInput{Status: &cancelled, Author: human}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Question(ctx, q2.ID); got.Status != QuestionClosed {
		t.Errorf("open question after cancel: %+v", got)
	}

	// Opening a finished item again (Undo) reopens them, but not the ones
	// that were withdrawn or answered.
	reopened := StatusOpen
	for id, want := range map[string]string{it.ID: "answered|closed|open", other.ID: "open"} {
		if _, err := s.Update(ctx, id, UpdateInput{Status: &reopened, Author: human}); err != nil {
			t.Fatal(err)
		}
		again, _ := s.Get(ctx, id, GetOptions{})
		var states []string
		for _, q := range again.Questions {
			states = append(states, string(q.Status))
		}
		slices.Sort(states)
		if got := strings.Join(states, "|"); got != want {
			t.Errorf("questions after reopening %s: %s, want %s", id, got, want)
		}
	}

	// Deleting an item deletes its questions.
	if err := s.Delete(ctx, other.ID, human); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Question(ctx, q2.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("question of a deleted item: %v", err)
	}
}

func TestAnsweringTheLastQuestionReopensABlockedTodo(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "Pick a name", Summary: "Name the app.", Author: claude})
	a, _ := s.Ask(ctx, it.ID, "Short or long?", claude)
	b, _ := s.Ask(ctx, it.ID, "With a dash?", claude)
	blocked := StatusBlocked
	if _, err := s.Update(ctx, it.ID, UpdateInput{Status: &blocked, Author: claude}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Answer(ctx, a.ID, "Short", human); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, it.ID, GetOptions{}); got.Status != StatusBlocked {
		t.Fatalf("with a question still open, status = %s", got.Status)
	}
	if _, err := s.Answer(ctx, b.ID, "No", human); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, it.ID, GetOptions{Progress: true})
	if got.Status != StatusOpen || !strings.HasSuffix(steps(got), "answer(No)|status(blocked → open)") {
		t.Fatalf("after the last answer: %s, %s", got.Status, steps(got))
	}

	// Changing an answer later doesn't touch the status again.
	if _, err := s.Pull(ctx, it.ID, claude); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Answer(ctx, b.ID, "Yes", human); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, it.ID, GetOptions{}); got.Status != StatusInProgress {
		t.Errorf("status = %s", got.Status)
	}
}

func TestAgentsAreToldAboutNewAnswers(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	chatA := Author{Type: AuthorAgent, Name: "claude-code", SessionID: "chat-a"}
	chatB := Author{Type: AuthorAgent, Name: "claude-code", SessionID: "chat-b"}
	it := mustCreate(t, s, CreateInput{Title: "Checkout", Summary: "Build checkout.", Author: chatA})
	q1, _ := s.Ask(ctx, it.ID, "Stripe or Paddle?", chatA)
	q2, _ := s.Ask(ctx, it.ID, "Which currency?", chatA)

	ids := func(it *Item, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, q := range it.NewAnswers {
			out = append(out, q.ID)
		}
		return strings.Join(out, ",")
	}

	if got := ids(s.AddProgress(ctx, it.ID, "cart done", "", chatA)); got != "" {
		t.Errorf("before any answer: %q", got)
	}
	if _, err := s.Answer(ctx, q1.ID, "Stripe", human); err != nil {
		t.Fatal(err)
	}
	// Told once, at the next write, and not again.
	if got := ids(s.AddProgress(ctx, it.ID, "form done", "", chatA)); got != q1.ID {
		t.Errorf("after the answer: %q, want %s", got, q1.ID)
	}
	if got := ids(s.UpdateContext(ctx, it.ID, "notes", ContextAppend, nil, chatA)); got != "" {
		t.Errorf("told twice: %q", got)
	}
	// A context update counts as a write of the chat too.
	if _, err := s.Answer(ctx, q2.ID, "EUR", human); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.UpdateContext(ctx, it.ID, "more notes", ContextAppend, nil, chatA)); got != q2.ID {
		t.Errorf("after the second answer: %q, want %s", got, q2.ID)
	}
	// A changed answer is new again.
	if _, err := s.Answer(ctx, q1.ID, "Paddle", human); err != nil {
		t.Fatal(err)
	}
	res, err := s.AddProgress(ctx, it.ID, "tests", "", chatA)
	if got := ids(res, err); got != q1.ID || res.NewAnswers[0].Answer != "Paddle" {
		t.Errorf("after the changed answer: %q", got)
	}
	// Another chat that never wrote here reads the questions when it opens
	// the item; an answer it gives itself isn't news to it.
	if got := ids(s.AddProgress(ctx, it.ID, "hello", "", chatB)); got != "" {
		t.Errorf("a chat new to the item: %q", got)
	}
	if _, err := s.Answer(ctx, q2.ID, "USD", chatB); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.AddProgress(ctx, it.ID, "more", "", chatB)); got != "" {
		t.Errorf("its own answer: %q", got)
	}
	if got := ids(s.AddProgress(ctx, it.ID, "more", "", chatA)); got != q2.ID {
		t.Errorf("the other chat's answer: %q, want %s", got, q2.ID)
	}
	// People are never told: they see the app.
	if _, err := s.Answer(ctx, q2.ID, "GBP", human); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.AddProgress(ctx, it.ID, "note", "", human)); got != "" {
		t.Errorf("a person: %q", got)
	}

	// Without a chat ID, the agent's name stands for the chat.
	other := mustCreate(t, s, CreateInput{Title: "Emails", Summary: "Send receipts.", Author: codex})
	q3, _ := s.Ask(ctx, other.ID, "From which address?", codex)
	if _, err := s.Answer(ctx, q3.ID, "shop@example.com", human); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.AddProgress(ctx, other.ID, "x", "", claude)); got != "" {
		t.Errorf("another agent, new to the item: %q", got)
	}
	if got := ids(s.AddProgress(ctx, other.ID, "x", "", codex)); got != q3.ID {
		t.Errorf("the asking agent: %q, want %s", got, q3.ID)
	}

	note := NewAnswersNote([]Question{{ID: "q_1", Answer: "Use\nStripe"}, {ID: "q_2", Answer: strings.Repeat("y", 400)}, {ID: "q_3", Answer: "c"}, {ID: "q_4", Answer: "d"}})
	if !strings.HasPrefix(note, "New answers on this item:\n- q_1: Use Stripe\n- q_2: yyy") || !strings.Contains(note, "… (get_item shows all of it)\n- q_3: c\n- and 1 more") {
		t.Errorf("note = %s", note)
	}
	if NewAnswersNote(nil) != "" {
		t.Error("a note without answers")
	}
}

func TestQuestionEvents(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	it := mustCreate(t, s, CreateInput{Title: "Watch", Summary: "events", Author: claude})
	var got []string
	defer s.OnChange(func(e Event) {
		if e.ItemID != it.ID || e.QuestionID == "" {
			t.Errorf("event without ids: %+v", e)
		}
		got = append(got, string(e.Type)+":"+e.Author.Name)
	})()
	a, _ := s.Ask(ctx, it.ID, "One?", claude)
	b, _ := s.Ask(ctx, it.ID, "Two?", claude)
	if _, err := s.Answer(ctx, a.ID, "Yes", human); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Withdraw(ctx, b.ID, codex); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Answer(ctx, b.ID, "late", human); err == nil {
		t.Fatal("answered a withdrawn question")
	}
	want := "question.asked:claude-code|question.asked:claude-code|question.answered:niranjan|question.closed:codex"
	if strings.Join(got, "|") != want {
		t.Errorf("events = %v\nwant     %s", got, want)
	}
}

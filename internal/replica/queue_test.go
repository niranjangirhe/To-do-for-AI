package replica_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// apart is a device that lost its connection, and another that didn't. Both
// have changed things when they meet again.
type apart struct {
	*device
	there *core.Service // the other one, right in the online list
	list  *store.DB
}

var ctx = context.Background()

func newApart(t *testing.T) *apart {
	t.Helper()
	address := pgtest.NewDatabase(t)
	list := open(t, address)
	a := &apart{device: newDevice(t, address), there: core.New(list), list: list}
	a.start()
	a.complete()
	return a
}

func (a *apart) item(title string) string {
	a.t.Helper()
	made, err := a.there.Create(ctx, core.CreateInput{Title: title, Summary: "S", Context: "Start", Author: claude})
	a.must(err)
	_, err = a.copy.CatchUp(ctx)
	a.must(err)
	return made.Item.ID
}

func (a *apart) must(err error) {
	a.t.Helper()
	if err != nil {
		a.t.Fatal(err)
	}
}

// meet brings the connection back and waits until all is the same.
func (a *apart) meet() {
	a.t.Helper()
	a.line.SetOff(false)
	a.settled()
}

func (a *apart) get(id string) *core.Item {
	a.t.Helper()
	it, err := a.there.Get(ctx, id, core.GetOptions{Context: true, Progress: true})
	a.must(err)
	return it
}

// notes counts the steps whose name and note contain the texts.
func notes(it *core.Item, step, note string) (n int) {
	for _, p := range it.Progress {
		if p.Step == step && strings.Contains(p.Note, note) {
			n++
		}
	}
	return n
}

func (a *apart) aside() (reasons []string) {
	a.t.Helper()
	rows, err := a.copy.Local().Reader().QueryContext(ctx, `SELECT reason FROM todo_replica.aside ORDER BY seq`)
	a.must(err)
	defer rows.Close()
	for rows.Next() {
		var r string
		a.must(rows.Scan(&r))
		reasons = append(reasons, r)
	}
	return reasons
}

func ptr[T any](v T) *T { return &v }

// The rules for two devices that change the same thing, one by one.
func TestBothChanged(t *testing.T) {
	run := func(name string, fn func(t *testing.T, a *apart)) {
		t.Run(name, func(t *testing.T) { fn(t, newApart(t)) })
	}
	run("fields", func(t *testing.T, a *apart) {
		id := a.item("One")
		a.line.SetOff(true)
		_, err := a.svc.Update(ctx, id, core.UpdateInput{Title: ptr("Here"), Priority: ptr(core.PriorityHigh), Author: sam})
		a.must(err)
		_, err = a.there.Update(ctx, id, core.UpdateInput{Title: ptr("There"), Notes: ptr("Notes"), Tags: &[]string{"t"}, Author: sam})
		a.must(err)
		late := a.get(id).UpdatedAt
		a.meet()
		it := a.get(id)
		if it.Title != "Here" || it.Priority != core.PriorityHigh || it.Notes != "Notes" || !slices.Equal(it.Tags, []string{"t"}) {
			t.Errorf("%+v", it)
		}
		if it.UpdatedAt.Before(late) {
			t.Error("the change that came late made it look older")
		}
	})
	run("context", func(t *testing.T, a *apart) {
		id, id2 := a.item("Appended"), a.item("Replaced")
		a.line.SetOff(true)
		for _, s := range []*core.Service{a.svc, a.there} {
			where := map[bool]string{true: "here", false: "there"}[s == a.svc]
			_, err := s.UpdateContext(ctx, id, "From "+where, core.ContextAppend, nil, claude)
			a.must(err)
			_, err = s.UpdateContext(ctx, id2, "Only "+where, core.ContextReplace, nil, claude)
			a.must(err)
			_, err = s.AddProgress(ctx, id, "Step", where, claude)
			a.must(err)
		}
		_, err := a.svc.UpdateContext(ctx, id2, "Only here, again", core.ContextReplace, nil, claude)
		a.must(err)
		a.meet()
		it := a.get(id)
		if *it.Context != "Start\n\nFrom there\n\nFrom here" || notes(it, "Step", "") != 2 {
			t.Errorf("%q, %+v", *it.Context, it.Progress)
		}
		it = a.get(id2)
		if old, err := a.there.ContextAt(ctx, id2, 2); err != nil || old != "Only there" {
			t.Errorf("version 2: %q, %v", old, err)
		}
		if *it.Context != "Only here, again" || it.ContextVersion != 4 || notes(it, "synced", "the other one is version 2") != 1 || notes(it, "synced", "") != 1 {
			t.Errorf("%q, %+v", *it.Context, it.Progress)
		}
	})
	run("context too long", func(t *testing.T, a *apart) {
		id, other := a.item("One"), a.item("Other")
		half := strings.Repeat("x", core.MaxContextLen*2/3)
		a.line.SetOff(true)
		_, err := a.svc.UpdateContext(ctx, id, half, core.ContextAppend, nil, claude)
		a.must(err)
		retitle(t, a.svc, other, "After it")
		_, err = a.there.UpdateContext(ctx, id, half, core.ContextAppend, nil, claude)
		a.must(err)
		a.meet()
		if got := a.aside(); !slices.Equal(got, []string{replica.ReasonTooLong}) {
			t.Errorf("put aside: %v", got)
		}
		if a.get(id).ContextVersion != 2 || a.get(other).Title != "After it" {
			t.Error("the list is wrong")
		}
	})
	run("questions", func(t *testing.T, a *apart) {
		id := a.item("One")
		var q [4]string
		for i := range q {
			made, err := a.there.Ask(ctx, id, fmt.Sprint("Question ", i), claude)
			a.must(err)
			q[i] = made.ID
		}
		_, err := a.copy.CatchUp(ctx)
		a.must(err)
		a.line.SetOff(true)
		_, err = a.svc.Answer(ctx, q[0], "Here", sam)
		a.must(err)
		_, err = a.there.Answer(ctx, q[0], "There", sam)
		a.must(err)
		_, err = a.svc.Answer(ctx, q[1], "Too late", sam)
		a.must(err)
		_, err = a.there.Withdraw(ctx, q[1], claude)
		a.must(err)
		_, err = a.svc.Withdraw(ctx, q[2], claude)
		a.must(err)
		_, err = a.there.Answer(ctx, q[2], "In time", sam)
		a.must(err)
		a.meet()
		it := a.get(id)
		got := map[string]string{}
		for _, x := range it.Questions {
			got[x.ID] = string(x.Status) + " " + x.Answer
		}
		if got[q[0]] != "answered Here" || got[q[1]] != "closed " || got[q[2]] != "answered In time" || got[q[3]] != "open " {
			t.Errorf("%v", got)
		}
		for _, answer := range []string{"Here", "There", "Too late", "In time"} {
			if notes(it, core.StepAnswer, answer) != 1 {
				t.Errorf("%q isn't in the timeline once", answer)
			}
		}
	})
	run("finished there", func(t *testing.T, a *apart) {
		var ids []string
		for i := range 5 {
			ids = append(ids, a.item(fmt.Sprint(i)))
		}
		a.line.SetOff(true)
		_, err := a.svc.Pull(ctx, ids[0], claude)
		a.must(err)
		_, err = a.svc.Complete(ctx, ids[1], "Done here", claude)
		a.must(err)
		_, err = a.svc.Update(ctx, ids[2], core.UpdateInput{Status: ptr(core.StatusBlocked), Title: ptr("New title"), Author: sam})
		a.must(err)
		asked, err := a.svc.Ask(ctx, ids[3], "Still?", claude)
		a.must(err)
		// Finished and opened again here: that was meant.
		_, err = a.svc.Complete(ctx, ids[4], "Done here", claude)
		a.must(err)
		_, err = a.svc.Update(ctx, ids[4], core.UpdateInput{Status: ptr(core.StatusOpen), Author: sam})
		a.must(err)
		for _, id := range ids {
			_, err = a.there.Complete(ctx, id, "Done there", claude)
			a.must(err)
		}
		a.meet()
		for i, want := range []string{"Started on another device", "Also finished on another device: Done here", "Set to blocked on another device", ""} {
			it := a.get(ids[i])
			if it.Status != core.StatusDone || notes(it, "done", "Done there") != 1 || (want != "" && notes(it, "synced", want) != 1) {
				t.Errorf("%d: %s, %+v", i, it.Status, it.Progress)
			}
		}
		if a.get(ids[2]).Title != "New title" {
			t.Error("the title that was changed with the status is lost")
		}
		if x, err := a.there.Question(ctx, asked.ID); err != nil || x.Status != core.QuestionClosed {
			t.Errorf("%+v, %v", x, err)
		}
		if a.get(ids[4]).Status != core.StatusOpen {
			t.Error("not open again")
		}
	})
	run("another kind there", func(t *testing.T, a *apart) {
		id, id2 := a.item("One"), a.item("Two")
		a.line.SetOff(true)
		_, err := a.svc.Update(ctx, id, core.UpdateInput{Status: ptr(core.StatusInProgress), Author: sam})
		a.must(err)
		_, err = a.svc.Convert(ctx, id2, core.KindHandoff, sam)
		a.must(err)
		for _, x := range []string{id, id2} {
			_, err = a.there.Convert(ctx, x, core.KindHandoff, sam)
			a.must(err)
		}
		a.meet()
		if it := a.get(id); it.Status != core.StatusPickedUp {
			t.Errorf("status %s", it.Status)
		}
		if it := a.get(id2); it.Kind != core.KindHandoff || notes(it, "converted", "") != 1 {
			t.Errorf("%+v", it)
		}
	})
	run("links", func(t *testing.T, a *apart) {
		var ids []string
		for i := range 6 {
			ids = append(ids, a.item(fmt.Sprint(i)))
		}
		link := func(s *core.Service, id, relation, other string) {
			t.Helper()
			_, err := s.Update(ctx, id, core.UpdateInput{Link: []core.LinkInput{{Relation: core.LinkRelation(relation), ID: other}}, Author: sam})
			a.must(err)
		}
		a.line.SetOff(true)
		link(a.svc, ids[0], "parent", ids[1]) // the later parent counts
		link(a.there, ids[0], "parent", ids[2])
		link(a.svc, ids[2], "parent", ids[3]) // in a circle
		link(a.there, ids[3], "parent", ids[2])
		link(a.svc, ids[4], "related", ids[5]) // to a deleted one
		a.must(a.there.Delete(ctx, ids[5], sam))
		child, err := a.svc.Create(ctx, core.CreateInput{Title: "Child", Summary: "S", Links: []core.LinkInput{{Relation: "parent", ID: ids[5]}}, Author: claude})
		a.must(err)
		a.meet()
		if l := a.get(ids[0]).Links; len(l) != 1 || l[0].ID != ids[1] {
			t.Errorf("parent: %+v", l)
		}
		if notes(a.get(ids[2]), "synced", "circle") != 1 || notes(a.get(ids[4]), "synced", "deleted") != 1 || notes(a.get(child.Item.ID), "synced", "deleted") != 1 {
			t.Error("a note is missing")
		}
		if got := a.aside(); len(got) != 0 {
			t.Errorf("put aside: %v", got)
		}
	})
	run("projects", func(t *testing.T, a *apart) {
		id := a.item("One")
		a.line.SetOff(true)
		const repo = "https://github.com/example/new"
		here, err := a.svc.Create(ctx, core.CreateInput{Title: "Here", Summary: "S", Repo: repo, Author: claude})
		a.must(err)
		there, err := a.there.Create(ctx, core.CreateInput{Title: "There", Summary: "S", Repo: repo, Author: claude})
		a.must(err)
		// By the id that the project has only here.
		_, err = a.svc.Update(ctx, id, core.UpdateInput{ProjectID: &here.Item.Project.ID, Author: sam})
		a.must(err)
		own, err := a.svc.CreateProject(ctx, "Own", "")
		a.must(err)
		_, err = a.svc.CreateProject(ctx, "Twice", "https://github.com/example/twice")
		a.must(err)
		_, err = a.there.CreateProject(ctx, "Twice", "https://github.com/example/twice")
		a.must(err)
		a.meet()
		want := there.Item.Project.ID
		if got := a.get(here.Item.ID).Project; got == nil || got.ID != want {
			t.Errorf("%+v, not %s", got, want)
		}
		if got := a.get(id).Project; got == nil || got.ID != want {
			t.Errorf("by id: %+v, not %s", got, want)
		}
		all, err := a.there.ListProjects(ctx)
		if err != nil || len(all) != 3 || !slices.ContainsFunc(all, func(p core.Project) bool { return p.ID == own.ID }) {
			t.Errorf("%+v, %v", all, err)
		}
	})
	run("deleted there", func(t *testing.T, a *apart) {
		id, other := a.item("One"), a.item("Other")
		a.line.SetOff(true)
		retitle(t, a.svc, id, "Changed")
		q, err := a.svc.Ask(ctx, id, "Q?", claude)
		a.must(err)
		_, err = a.svc.Answer(ctx, q.ID, "A", sam)
		a.must(err)
		retitle(t, a.svc, other, "After it")
		a.must(a.there.Delete(ctx, id, sam))
		a.meet()
		if got := a.aside(); !slices.Equal(got, []string{"deleted", "deleted", "deleted"}) {
			t.Errorf("put aside: %v", got)
		}
		if title(t, a.there, id) != "" || title(t, a.svc, id) != "" || a.get(other).Title != "After it" {
			t.Error("the list is wrong")
		}
		var kept string
		a.must(a.copy.Local().Reader().QueryRowContext(ctx, `SELECT data FROM todo_replica.gone WHERE item_id = ?`, id).Scan(&kept))
		if !strings.Contains(kept, `"title":"Changed"`) || !strings.Contains(kept, "Q?") {
			t.Errorf("kept to restore: %s", kept)
		}
	})
	run("deleted here", func(t *testing.T, a *apart) {
		id, both := a.item("One"), a.item("Both")
		a.line.SetOff(true)
		for _, x := range []string{id, both} {
			a.must(a.svc.Delete(ctx, x, sam))
		}
		retitle(t, a.there, id, "Changed")
		a.must(a.there.Delete(ctx, both, sam))
		a.meet()
		if title(t, a.there, id) != "" || len(a.aside()) != 0 {
			t.Error("not deleted")
		}
	})
	run("same id", func(t *testing.T, a *apart) {
		a.line.SetOff(true)
		made, err := a.svc.Create(ctx, core.CreateInput{Title: "Here", Summary: "S", Author: claude})
		a.must(err)
		id := made.Item.ID
		child, err := a.svc.Create(ctx, core.CreateInput{Title: "Child", Summary: "S", Links: []core.LinkInput{{Relation: "parent", ID: id}}, Author: claude})
		a.must(err)
		retitle(t, a.svc, id, "Here, changed")
		exec(t, a.list, `INSERT INTO todo_for_ai.items (id, kind, title, status, created_by, updated_by, created_at, updated_at)
			VALUES (?, 'todo', 'There', 'open', '{"type":"human","name":"sam"}', '{"type":"human","name":"sam"}', now(), now());`, id)
		exec(t, a.list, `INSERT INTO todo_for_ai.item_search SELECT id, '', '' FROM todo_for_ai.items WHERE id = ?`, id)
		a.line.SetOff(false)
		eventually(t, "both", func() bool { l, err := a.there.List(ctx, core.ListFilter{}); return err == nil && len(l.Items) == 3 })
		eventually(t, "sent", func() bool { n, _, err := a.copy.Queue(ctx); return err == nil && n == 0 })
		if a.get(id).Title != "There" {
			t.Error("the other one was changed")
		}
		links := a.get(child.Item.ID).Links
		if len(links) != 1 || links[0].ID == id || links[0].Title != "Here, changed" {
			t.Errorf("%+v", links)
		}
		_, err = a.copy.CatchUp(ctx)
		a.must(err)
		if title(t, a.svc, id) != "There" || title(t, a.svc, links[0].ID) != "Here, changed" {
			t.Error("the copy is wrong")
		}
	})
}

// An agent is told of an answer when it gets here, however long ago the
// user gave it on a device without a connection.
func TestLateAnswer(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	q, err := a.svc.Ask(ctx, id, "Q?", claude)
	a.must(err)
	a.settled()
	second := newDevice(t, a.admin)
	second.start()
	second.complete()
	second.line.SetOff(true)
	_, err = second.svc.Answer(ctx, q.ID, "A", sam)
	a.must(err)
	it, err := a.svc.AddProgress(ctx, id, "Meanwhile", "", claude)
	if err != nil || len(it.NewAnswers) != 0 {
		t.Fatalf("%+v, %v", it, err)
	}
	a.settled() // or the step arrives while the second one is compared
	second.line.SetOff(false)
	second.settled()
	a.settled()
	for i, want := range []int{1, 0} {
		it, err = a.svc.AddProgress(ctx, id, "Next", "", claude)
		if err != nil || len(it.NewAnswers) != want {
			t.Errorf("step %d: %d new answers, %v", i, len(it.NewAnswers), err)
		}
	}
}

func TestHandoffSaysWhetherItIsOnline(t *testing.T) {
	a := newApart(t)
	in := core.CreateInput{Kind: core.KindHandoff, Title: "H", Summary: "S", Author: claude}
	made, err := a.svc.Create(ctx, in)
	if err != nil || made.NotOnline {
		t.Errorf("%+v, %v", made, err)
	}
	if title(t, a.there, made.Item.ID) != "H" {
		t.Error("it isn't online")
	}
	a.line.SetOff(true)
	if made, err = a.svc.Create(ctx, in); err != nil || !made.NotOnline {
		t.Errorf("%+v, %v", made, err)
	}
	// Taking an item doesn't wait for ever either.
	start := time.Now()
	if _, err := a.svc.Pull(ctx, made.Item.ID, claude); err != nil || time.Since(start) > 2*time.Second {
		t.Errorf("%v after %s", err, time.Since(start))
	}
}

// Every change arrives exactly once, whenever the connection breaks.
func TestExactlyOnce(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	for i := range 30 {
		switch i % 3 {
		case 0:
			a.line.AfterCommit.Store(1)
		case 1:
			a.line.BeforeCommit.Store(1)
		}
		_, err := a.svc.AddProgress(ctx, id, "Step", fmt.Sprintf("n%d.", i), claude)
		a.must(err)
		if i%5 == 0 {
			a.settled()
		}
	}
	a.settled()
	if a.line.AfterCommit.Load()+a.line.BeforeCommit.Load() != 0 {
		t.Error("the connection didn't break as planned")
	}
	it := a.get(id)
	var got []string
	for _, p := range it.Progress {
		if p.Step == "Step" {
			got = append(got, p.Note)
		}
	}
	for i := range 30 {
		if len(got) != 30 || got[i] != fmt.Sprintf("n%d.", i) {
			t.Fatalf("not once each, in order: %v", got)
		}
	}
}

// Two devices with copies and random changes, broken connections and
// restarts. In the end all three lists are the same, and each step that was
// saved is there once, unless its to-do was deleted.
func TestDevicesMeet(t *testing.T) {
	for seed := range 3 {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			address := pgtest.NewDatabase(t)
			list := open(t, address)
			there := core.New(list)
			ids := testutil.Sample(t, there)
			var mu sync.Mutex
			pick := func() string { mu.Lock(); defer mu.Unlock(); return ids[rand.IntN(len(ids))] }
			made := func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() }
			saved := map[string]string{} // note → to-do
			var wg sync.WaitGroup
			devices := []*device{newDevice(t, address), newDevice(t, address)}
			for n, d := range devices {
				d.start()
				d.complete()
				wg.Go(func() {
					for round := range 6 {
						var writers sync.WaitGroup
						for w := range 2 {
							writers.Go(func() {
								for i := range 12 {
									if err := testutil.Scribble(ctx, d.svc, pick, made); err != nil {
										t.Errorf("a write failed: %v", err)
									}
									id, note := pick(), fmt.Sprintf("%d/%d/%d/%d.", n, round, w, i)
									if _, err := d.svc.AddProgress(ctx, id, "Mine", note, claude); err == nil {
										mu.Lock()
										saved[note] = id
										mu.Unlock()
									} else if !errors.Is(err, core.ErrNotFound) {
										t.Errorf("a step failed: %v", err)
									}
								}
							})
						}
						writers.Go(func() {
							for range 3 {
								time.Sleep(time.Duration(rand.IntN(40)) * time.Millisecond)
								switch rand.IntN(4) {
								case 0:
									d.line.Cut()
								case 1:
									d.line.AfterCommit.Store(1)
								case 2:
									d.line.BeforeCommit.Store(1)
								default:
									d.line.SetOff(true)
								}
							}
						})
						writers.Wait()
						d.line.SetOff(false)
						if round%2 == 1 {
							d.stop()
							d.start()
						}
					}
				})
			}
			wg.Wait()
			for _, d := range devices {
				d.line.AfterCommit.Store(0)
				d.line.BeforeCommit.Store(0)
				d.sent()
			}
			for _, d := range devices {
				d.settled()
			}
			steps := map[string]int{}
			rows, err := list.Reader().QueryContext(ctx, `SELECT note FROM todo_for_ai.progress WHERE step = 'Mine'`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				steps[n]++
			}
			gone := 0
			for note, id := range saved {
				if n := steps[note]; n == 0 && title(t, there, id) == "" {
					gone++
				} else if n != 1 {
					t.Errorf("the step %s is there %d times", note, n)
				}
			}
			t.Logf("%d steps, %d with a deleted to-do; change %d", len(saved), gone, devices[0].copy.Status().Change)
		})
	}
}

// Many changes made without a connection. And a newer online list gets none
// of them until the app is updated.
func TestManyWaiting(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	a.line.SetOff(true)
	start := time.Now()
	for i := range 500 {
		_, err := a.svc.AddProgress(ctx, id, "Step", fmt.Sprint(i), claude)
		a.must(err)
	}
	t.Logf("500 saved in %s", time.Since(start).Round(time.Millisecond))

	exec(t, a.list, `UPDATE todo_for_ai.schema_version SET version = 99`)
	a.line.SetOff(false)
	eventually(t, "it is too new", func() bool {
		_, err := a.copy.CatchUp(ctx)
		return errors.Is(err, store.ErrNewerSchema)
	})
	if n, aside, err := a.copy.Queue(ctx); n != 500 || aside != 0 || err != nil {
		t.Errorf("%d waiting, %d aside, %v", n, aside, err)
	}
	exec(t, a.list, `UPDATE todo_for_ai.schema_version SET version = ?`, store.LatestVersion())
	if trip, err := time.ParseDuration(os.Getenv("TODO_MEASURE")); err == nil {
		a.line.Trip.Store(int64(trip)) // how long it takes on a slow line
	}
	queries := a.line.Queries.Load()
	start = time.Now()
	for end := start.Add(20 * time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if n, _, err := a.copy.Queue(ctx); err == nil && n == 0 {
			break
		}
	}
	t.Logf("sent in %s, %d queries", time.Since(start).Round(time.Millisecond), a.line.Queries.Load()-queries)
	a.line.Trip.Store(0)
	a.meet()
	if n := notes(a.get(id), "Step", ""); n != 500 {
		t.Errorf("%d steps", n)
	}
}

// The online list was put back to an earlier state, or is another one.
func TestQueueAndAnotherList(t *testing.T) {
	a := newApart(t)
	id, gone := a.item("One"), a.item("Gone")
	a.line.SetOff(true)
	retitle(t, a.svc, id, "Changed")
	retitle(t, a.svc, gone, "Changed")
	exec(t, a.list, `ALTER TABLE todo_for_ai.items DISABLE TRIGGER note_change; DELETE FROM todo_for_ai.items WHERE id = '`+gone+`';
		ALTER TABLE todo_for_ai.items ENABLE TRIGGER note_change; UPDATE todo_for_ai.list_state SET list_id = 'other', last_change = 1`)
	a.meet()
	if a.get(id).Title != "Changed" || !slices.Equal(a.aside(), []string{"deleted"}) {
		t.Errorf("%s, put aside: %v", a.get(id).Title, a.aside())
	}
}

// A copy that can't be opened isn't thrown away while something waits in it.
func TestQueueInADamagedCopy(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	a.line.SetOff(true)
	retitle(t, a.svc, id, "Changed")
	exec(t, a.copy.Local(), `UPDATE todo_for_ai.schema_version SET version = 99`)
	a.stop()
	later, err := store.OpenLater(a.online, "", nil)
	a.must(err)
	defer later.Close()
	if _, err := replica.Open(ctx, a.admin, a.online, later, discard); !errors.Is(err, store.ErrNewerSchema) {
		t.Errorf("err = %v", err)
	}
}

// What waits to be sent stays visible while other devices' changes come in.
func TestWaitingChangesStayOnTop(t *testing.T) {
	before := replica.SetSendFor(-1) // sends nothing
	a := newApart(t)
	defer func() { a.stop(); replica.SetSendFor(before) }()
	id := a.item("One")
	_, err := a.svc.UpdateContext(ctx, id, "From here", core.ContextAppend, nil, claude)
	a.must(err)
	retitle(t, a.svc, id, "Here")
	_, err = a.svc.AddProgress(ctx, id, "Step", "here", claude)
	a.must(err)
	for i := range 3 {
		_, err = a.there.UpdateContext(ctx, id, fmt.Sprintf("From there %d", i), core.ContextReplace, nil, claude)
		a.must(err)
		_, err = a.there.Update(ctx, id, core.UpdateInput{Title: ptr("There"), Notes: ptr(fmt.Sprint(i)), Author: sam})
		a.must(err)
		if changed, err := a.copy.CatchUp(ctx); err != nil || !slices.Equal(changed, []string{id}) {
			// A look that was on its way may have brought it already.
			t.Logf("changed: %v, %v", changed, err)
		}
		it, err := a.svc.Get(ctx, id, core.GetOptions{Context: true, Progress: true})
		a.must(err)
		if it.Title != "Here" || it.Notes != fmt.Sprint(i) || *it.Context != fmt.Sprintf("From there %d\n\nFrom here", i) || notes(it, "Step", "here") != 1 {
			t.Fatalf("%d: %q, %q, %q, %+v", i, it.Title, it.Notes, *it.Context, it.Progress)
		}
		if changed, err := a.copy.CatchUp(ctx); err != nil || len(changed) != 0 {
			t.Errorf("nothing changed, but it says %v, %v", changed, err)
		}
	}

	// The same while more changes are made here all the time, which also
	// touch what isn't being fetched.
	stop := make(chan struct{})
	var other sync.WaitGroup
	other.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				if _, err := a.there.Update(ctx, id, core.UpdateInput{Notes: ptr(fmt.Sprint(i)), Author: sam}); err != nil {
					t.Error(err)
				}
			}
		}
	})
	const children = 60
	for range children {
		_, err := a.svc.Create(ctx, core.CreateInput{Title: "Child", Summary: "S", Links: []core.LinkInput{{Relation: "parent", ID: id}}, Author: claude})
		a.must(err)
	}
	close(stop)
	other.Wait()
	_, err = a.copy.CatchUp(ctx)
	a.must(err)
	it, err := a.svc.Get(ctx, id, core.GetOptions{})
	if err != nil || len(it.Links) != children {
		t.Errorf("%d links, %v", len(it.Links), err)
	}

	// Sent, but the online list was put back to an earlier state since.
	exec(t, a.copy.Local(), `UPDATE todo_replica.outbox SET sent = true`)
	_, err = a.copy.CatchUp(ctx)
	a.must(err)
	a.stop()
	replica.SetSendFor(before)
	a.start()
	a.settled()
	if it := a.get(id); it.Title != "Here" || len(it.Links) != children || notes(it, "Step", "here") != 1 {
		t.Errorf("online: %q, %d links, %+v", it.Title, len(it.Links), it.Progress)
	}
}

// A new to-do is linked to one whose changes are just on their way here. The
// answer doesn't say anything about the new one, so it isn't enough.
func TestSavedDuringAFetch(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	const size = 60_000
	_, err := a.there.UpdateContext(ctx, id, strings.Repeat("y", size), core.ContextReplace, nil, claude)
	a.must(err)
	a.line.Trip.Store(int64(200 * time.Millisecond))
	before := a.line.Received.Load()
	first := make(chan error, 1)
	go func() { _, err := a.copy.CatchUp(ctx); first <- err }()
	eventually(t, "the answer", func() bool { return a.line.Received.Load() > before+size })
	_, err = a.svc.Create(ctx, core.CreateInput{Title: "Child", Summary: "S", Links: []core.LinkInput{{Relation: "parent", ID: id}}, Author: claude})
	a.must(err)
	select {
	case <-first:
		t.Fatal("the answer was here already")
	default:
	}
	a.must(<-first)
	it, err := a.svc.Get(ctx, id, core.GetOptions{Context: true})
	if err != nil || len(it.Links) != 1 || len(*it.Context) != size {
		t.Errorf("%d links, %v", len(it.Links), err)
	}
	a.line.Trip.Store(0)
	a.settled()
}

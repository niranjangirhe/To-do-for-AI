package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

func openList(t *testing.T, address string) (*Service, *store.DB) {
	t.Helper()
	db, err := store.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db), db
}

// contents is everything in a list except progress ids, as text.
func contents(t *testing.T, db *store.DB) []string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT row_to_json(t)::text FROM todo_for_ai.projects t ORDER BY id`,
		`SELECT row_to_json(t)::text FROM todo_for_ai.items t ORDER BY id`,
		`SELECT row_to_json(t)::text FROM todo_for_ai.context_versions t ORDER BY item_id, version`,
		`SELECT row_to_json(t)::text FROM (SELECT item_id, at, author, step, note FROM todo_for_ai.progress ORDER BY item_id, id) t`,
		`SELECT row_to_json(t)::text FROM todo_for_ai.tags t ORDER BY item_id, tag`,
		`SELECT row_to_json(t)::text FROM todo_for_ai.item_search t ORDER BY item_id`,
		`SELECT row_to_json(t)::text FROM todo_for_ai.questions t ORDER BY id`,
		`SELECT row_to_json(t)::text FROM todo_for_ai.links t ORDER BY from_id, to_id`,
	} {
		rows, err := stringsOf(context.Background(), db.Reader(), q)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, rows...)
	}
	return out
}

func fill(t *testing.T, s *Service) []*Item {
	t.Helper()
	ctx := context.Background()
	var items []*Item
	for i := range 5 {
		it := mustCreate(t, s, CreateInput{
			Title: fmt.Sprintf("Item %d <&> “quotes” ünï", i), Summary: "What and why.", Notes: "Zebra note\nline two",
			Context: "first version\\u0041 \"x\"", Repo: fmt.Sprintf("github.com/acme/app%d", i%2), Tags: []string{"b", "a"}, Author: claude,
		})
		if _, err := s.UpdateContext(ctx, it.ID, "second: walrus", ContextAppend, nil, codex); err != nil {
			t.Fatal(err)
		}
		for n := range 12 {
			if _, err := s.AddProgress(ctx, it.ID, fmt.Sprintf("step %d", n), "note", claude); err != nil {
				t.Fatal(err)
			}
		}
		// One answered question and one open one.
		for n, text := range []string{"Which “colour”?", "And <when>?"} {
			q, err := s.Ask(ctx, it.ID, text, codex)
			if err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				if _, err := s.Answer(ctx, q.ID, "Blue \u0041", human); err != nil {
					t.Fatal(err)
				}
			}
		}
		items = append(items, it)
	}
	// Item 0 is the parent of 1 and 2; 3 comes after 2; 4 is related to 0.
	for _, l := range []struct {
		item  int
		rel   LinkRelation
		other int
	}{{1, RelParent, 0}, {2, RelParent, 0}, {3, RelAfter, 2}, {4, RelRelated, 0}} {
		if _, err := s.Update(ctx, items[l.item].ID, UpdateInput{Link: []LinkInput{{Relation: l.rel, ID: items[l.other].ID}}, Author: codex}); err != nil {
			t.Fatal(err)
		}
	}
	return items
}

func TestCopyToEmptyList(t *testing.T) {
	ctx := context.Background()
	s, src := openList(t, pgtest.NewDatabase(t))
	d, dst := openList(t, pgtest.NewDatabase(t))
	fill(t, s)
	before := contents(t, src)

	want := CopyResult{Items: 5, Projects: 2}
	res, err := CopyList(ctx, src, dst, true)
	if err != nil || *res != want {
		t.Fatalf("dry run: %+v, %v", res, err)
	}
	if got := contents(t, dst); len(got) != 0 {
		t.Fatalf("a dry run wrote %d rows", len(got))
	}
	if res, err = CopyList(ctx, src, dst, false); err != nil || *res != want {
		t.Fatalf("copy: %+v, %v", res, err)
	}
	if !reflect.DeepEqual(contents(t, dst), before) {
		t.Error("the copy differs from the source")
	}
	if !reflect.DeepEqual(contents(t, src), before) {
		t.Error("the source changed")
	}
	found, err := d.List(ctx, ListFilter{Query: "walrus zebra"})
	if err != nil || len(found.Items) != 5 {
		t.Errorf("search in the copy: %+v, %v", found, err)
	}
	// Again: nothing new.
	if res, err = CopyList(ctx, src, dst, false); err != nil || *res != (CopyResult{Skipped: 5}) {
		t.Fatalf("second copy: %+v, %v", res, err)
	}
	if !reflect.DeepEqual(contents(t, dst), before) {
		t.Error("the second copy changed something")
	}
	// The copy goes on living: new progress comes after the copied one.
	if _, err := d.AddProgress(ctx, fill(t, d)[0].ID, "later", "", claude); err != nil {
		t.Error(err)
	}
}

func TestCopyIntoListWithItems(t *testing.T) {
	ctx := context.Background()
	s, src := openList(t, pgtest.NewDatabase(t))
	d, dst := openList(t, pgtest.NewDatabase(t))
	items := fill(t, s)
	if _, err := CopyList(ctx, src, dst, false); err != nil {
		t.Fatal(err)
	}
	// The same item now differs in both, and each side has a new one in a
	// repository that both know under projects of their own.
	title := "Mine"
	if _, err := d.Update(ctx, items[0].ID, UpdateInput{Title: &title, Author: codex}); err != nil {
		t.Fatal(err)
	}
	here := mustCreate(t, d, CreateInput{Title: "Here", Summary: "s", Repo: "github.com/acme/shared", Author: claude})
	there := mustCreate(t, s, CreateInput{Title: "There", Summary: "s", Repo: "git@github.com:Acme/Shared.git", Author: claude})
	// A new item linked to one the other list has already, and a new
	// question on one that was copied before.
	loose := mustCreate(t, s, CreateInput{Title: "Loose", Summary: "no project", Author: claude,
		Links: []LinkInput{{Relation: RelBefore, ID: items[1].ID}, {Relation: RelRelated, ID: there.ID}}})
	if _, err := s.Ask(ctx, items[1].ID, "Asked after the copy?", claude); err != nil {
		t.Fatal(err)
	}

	res, err := CopyList(ctx, src, dst, false)
	if err != nil || *res != (CopyResult{Items: 2, Projects: 1, Skipped: 5}) {
		t.Fatalf("%+v, %v", res, err)
	}
	get := func(id string) *Item {
		it, err := d.Get(ctx, id, GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	if got := get(items[0].ID); got.Title != "Mine" {
		t.Errorf("overwrote an item: %q", got.Title)
	}
	if a, b := get(here.ID), get(there.ID); a.Project == nil || b.Project == nil || a.Project.ID != b.Project.ID {
		t.Errorf("projects %v and %v, want one", a.Project, b.Project)
	}
	if got := get(loose.ID); got.Project != nil {
		t.Errorf("project %v, want none", got.Project)
	}
	// The links of a copied item come with it; an item that was there
	// already stays as it was, without the question it got since.
	var links []string
	for _, l := range get(loose.ID).Links {
		links = append(links, string(l.Relation)+" "+l.ID)
	}
	if want := "before " + items[1].ID + ", related " + there.ID; strings.Join(links, ", ") != want {
		t.Errorf("links of the copied item: %v, want %s", links, want)
	}
	got := get(items[1].ID)
	if n := len(got.Links); len(got.Questions) != 2 || n != 3 || got.Links[n-1].Relation != RelAfter || got.Links[n-1].ID != loose.ID || got.Links[n-1].Status != StatusOpen {
		t.Errorf("the item both lists had: %d questions, links %+v", len(got.Questions), got.Links)
	}
}

func TestCopySkipsTheSameContents(t *testing.T) {
	ctx := context.Background()
	s, src := openList(t, pgtest.NewDatabase(t))
	d, dst := openList(t, pgtest.NewDatabase(t))
	milk := CreateInput{Title: "Buy milk", Summary: "s", Context: "2 litres", Repo: "github.com/acme/home", Author: claude}
	mustCreate(t, d, milk)
	first := mustCreate(t, s, milk)
	for _, change := range []func(*CreateInput){
		func(in *CreateInput) { in.Title = "Buy bread" },
		func(in *CreateInput) { in.Context = "3 litres" },
		func(in *CreateInput) { in.Repo = "github.com/acme/office" },
	} {
		in := milk
		change(&in)
		mustCreate(t, s, in)
	}
	second := mustCreate(t, s, milk) // twice here, once there: one is still missing there
	// A link to an item that the other list has under another id is left out.
	if _, err := s.Update(ctx, second.ID, UpdateInput{Link: []LinkInput{{Relation: RelRelated, ID: first.ID}}, Author: claude}); err != nil {
		t.Fatal(err)
	}
	want := CopyResult{Items: 4, Projects: 2, Skipped: 1}
	for _, dryRun := range []bool{true, false} {
		if res, err := CopyList(ctx, src, dst, dryRun); err != nil || *res != want {
			t.Fatalf("dry run %v: %+v, %v", dryRun, res, err)
		}
	}
	// Again, also after an edit there: the id says that it was copied.
	title := "Renamed there"
	all, err := d.List(ctx, ListFilter{Query: "bread"})
	if err != nil || len(all.Items) != 1 {
		t.Fatalf("%+v, %v", all, err)
	}
	if _, err := d.Update(ctx, all.Items[0].ID, UpdateInput{Title: &title, Author: codex}); err != nil {
		t.Fatal(err)
	}
	if res, err := CopyList(ctx, src, dst, false); err != nil || *res != (CopyResult{Skipped: 5}) {
		t.Fatalf("again: %+v, %v", res, err)
	}
	// Done here but open there isn't the same.
	if _, err := s.Complete(ctx, first.ID, "Done.", claude); err != nil {
		t.Fatal(err)
	}
	if res, err := CopyList(ctx, src, dst, true); err != nil || res.Items != 1 {
		t.Errorf("done here: %+v, %v", res, err)
	}
}

func TestCountWithoutAList(t *testing.T) {
	s, src := openList(t, pgtest.NewDatabase(t))
	fill(t, s)
	if res, err := CopyList(context.Background(), src, nil, true); err != nil || *res != (CopyResult{Items: 5, Projects: 2}) {
		t.Errorf("%+v, %v", res, err)
	}
	if _, err := CopyList(context.Background(), src, nil, false); err == nil {
		t.Error("copied into nothing")
	}
}

func TestCopyManyItems(t *testing.T) {
	ctx := context.Background()
	s, src := openList(t, pgtest.NewDatabase(t))
	_, dst := openList(t, pgtest.NewDatabase(t))
	big := strings.Repeat("word ", MaxContextLen/5-1)
	const n = copyItems + 30
	for i := range n {
		in := CreateInput{Title: fmt.Sprint("Number ", i), Summary: "s", Author: claude}
		if i%5 == 0 {
			in.Context = big
		}
		mustCreate(t, s, in)
	}
	if res, err := CopyList(ctx, src, dst, false); err != nil || res.Items != n {
		t.Fatalf("%+v, %v", res, err)
	}
	if !reflect.DeepEqual(contents(t, dst), contents(t, src)) {
		t.Error("the copy differs from the source")
	}
}

func TestFailedCopyLeavesNothing(t *testing.T) {
	ctx := context.Background()
	s, src := openList(t, pgtest.NewDatabase(t))
	_, dst := openList(t, pgtest.NewDatabase(t))
	fill(t, s)
	// Fails at the very end, after the items and their history are written.
	if err := dst.Write(ctx, func(tx querier) error {
		_, err := tx.ExecContext(ctx, `ALTER TABLE todo_for_ai.item_search ADD CONSTRAINT never CHECK (false)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyList(ctx, src, dst, false); err == nil {
		t.Fatal("copy succeeded, want error")
	}
	if got := contents(t, dst); len(got) != 0 {
		t.Errorf("a failed copy left %d rows", len(got))
	}
}

func TestCopyRefusesTheSameDatabase(t *testing.T) {
	address := pgtest.NewDatabase(t)
	s, a := openList(t, address)
	_, b := openList(t, address)
	fill(t, s)
	for _, dryRun := range []bool{true, false} {
		if _, err := CopyList(context.Background(), a, b, dryRun); !errors.Is(err, ErrSameDatabase) {
			t.Errorf("dry run %v: %v, want ErrSameDatabase", dryRun, err)
		}
	}
}

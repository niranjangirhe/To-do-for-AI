package core

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func linksOf(t *testing.T, s *Service, id string) string {
	t.Helper()
	it, err := s.Get(context.Background(), id, GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range it.Links {
		out = append(out, string(l.Relation)+" "+l.Title+" "+string(l.Status))
	}
	return strings.Join(out, ", ")
}

// An app shows a linked item under "Needs you" while it has an open question.
func TestLinksCountOpenQuestions(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	api := mustCreate(t, s, CreateInput{Title: "API", Summary: "The API.", Author: claude})
	pages := mustCreate(t, s, CreateInput{Title: "Pages", Summary: "The pages.", Author: claude,
		Links: []LinkInput{{Relation: RelAfter, ID: api.ID}}})
	want := func(when string, n int) {
		t.Helper()
		it, err := s.Get(ctx, pages.ID, GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(it.Links) != 1 || it.Links[0].OpenQuestions != n {
			t.Errorf("%s: links %+v, want %d open questions", when, it.Links, n)
		}
	}
	want("nothing asked", 0)
	q, err := s.Ask(ctx, api.ID, "Which currency?", claude)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ask(ctx, api.ID, "Which country?", claude); err != nil {
		t.Fatal(err)
	}
	want("two asked", 2)
	if _, err := s.Answer(ctx, q.ID, "EUR", human); err != nil {
		t.Fatal(err)
	}
	want("one answered", 1)
	if _, err := s.Complete(ctx, api.ID, "Done.", human); err != nil {
		t.Fatal(err)
	}
	want("finished", 0)
}

// Both items show who linked them and when; siblings were never linked.
func TestLinksSayWhoAddedThem(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	shop := mustCreate(t, s, CreateInput{Title: "Shop", Summary: "The shop.", Author: human})
	mustCreate(t, s, CreateInput{Title: "API", Summary: "The API.", Author: claude,
		Links: []LinkInput{{Relation: RelParent, ID: shop.ID}}})
	pages := mustCreate(t, s, CreateInput{Title: "Pages", Summary: "The pages.", Author: claude,
		Links: []LinkInput{{Relation: RelParent, ID: shop.ID}}})
	docs := mustCreate(t, s, CreateInput{Title: "Docs", Summary: "The docs.", Author: human})
	if _, err := s.Update(ctx, docs.ID, UpdateInput{Link: []LinkInput{{Relation: RelAfter, ID: pages.ID}}, Author: codex}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		shop.ID:  "child API claude-code, child Pages claude-code",
		pages.ID: "parent Shop claude-code, sibling API -, before Docs codex",
		docs.ID:  "after Pages codex",
	} {
		it, err := s.Get(ctx, id, GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range it.Links {
			by := "-"
			if l.CreatedBy != nil {
				by = l.CreatedBy.Name
			}
			if (l.CreatedBy == nil) != (l.CreatedAt == nil) {
				t.Errorf("%s: author without a time, or the other way round: %+v", it.Title, l)
			}
			got = append(got, string(l.Relation)+" "+l.Title+" "+by)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: %s\nwant %s", it.Title, strings.Join(got, ", "), want)
		}
	}
	it, _ := s.Get(ctx, pages.ID, GetOptions{})
	if at := it.Links[0].CreatedAt; !at.Equal(pages.CreatedAt) {
		t.Errorf("linked at %v, want when it was created: %v", at, pages.CreatedAt)
	}
}

func TestLinksShowOnBothItems(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	shop := mustCreate(t, s, CreateInput{Title: "Shop", Summary: "Build the shop.", Repo: "github.com/acme/shop", Author: claude})
	back := mustCreate(t, s, CreateInput{Title: "Back end", Summary: "The API.", Repo: "github.com/acme/api", Author: claude,
		Links: []LinkInput{{Relation: RelParent, ID: shop.ID}}})
	front := mustCreate(t, s, CreateInput{Title: "Front end", Summary: "The pages.", Author: claude,
		Links: []LinkInput{{Relation: RelParent, ID: shop.ID}, {Relation: RelAfter, ID: back.ID}}})
	deploy := mustCreate(t, s, CreateInput{Title: "Deployment", Summary: "Put it online.", Author: claude})
	docs := mustCreate(t, s, CreateInput{Title: "Docs", Summary: "Write them.", Author: claude})

	// Created with its links, across projects.
	if got := linksOf(t, s, front.ID); got != "parent Shop open, sibling Back end open, after Back end open" {
		t.Errorf("front end: %s", got)
	}
	// Added later, from either side and in either wording.
	if _, err := s.Update(ctx, shop.ID, UpdateInput{Link: []LinkInput{{Relation: RelChild, ID: deploy.ID}}, Author: codex}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, front.ID, UpdateInput{Link: []LinkInput{{Relation: RelBefore, ID: deploy.ID}}, Author: codex}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, docs.ID, UpdateInput{Link: []LinkInput{{Relation: "Related ", ID: " " + back.ID}}, Author: human}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		shop.ID:   "child Back end open, child Front end open, child Deployment open",
		back.ID:   "parent Shop open, sibling Front end open, sibling Deployment open, before Front end open, related Docs open",
		front.ID:  "parent Shop open, sibling Back end open, sibling Deployment open, after Back end open, before Deployment open",
		deploy.ID: "parent Shop open, sibling Back end open, sibling Front end open, after Front end open",
		docs.ID:   "related Back end open",
	} {
		if got := linksOf(t, s, id); got != want {
			t.Errorf("%s:\n got %s\nwant %s", id, got, want)
		}
	}

	// Links are information only: a finished item still shows, with its
	// status, and nothing stops work on what "comes after" an open item.
	if _, err := s.Pull(ctx, deploy.ID, codex); err != nil {
		t.Errorf("pulling an item that comes after an open one: %v", err)
	}
	if _, err := s.Complete(ctx, back.ID, "Merged", codex); err != nil {
		t.Fatal(err)
	}
	if got := linksOf(t, s, docs.ID); got != "related Back end done" {
		t.Errorf("docs: %s", got)
	}
	pulled, err := s.Pull(ctx, front.ID, claude)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Linked items\n\n- parent: " + shop.ID + " · todo · open — Shop\n",
		"- sibling (same parent): " + back.ID + " · todo · done — Back end\n",
		"- comes after: " + back.ID + " · todo · done — Back end\n",
		"- comes before: " + deploy.ID + " · todo · in_progress — Deployment\n",
	} {
		if !strings.Contains(pulled.Brief, want) {
			t.Errorf("brief misses %q:\n%s", want, pulled.Brief)
		}
	}
	// Linking changed none of the linked items themselves.
	if it, _ := s.Get(ctx, shop.ID, GetOptions{Progress: true}); steps(it) != "created" {
		t.Errorf("progress of the parent: %s", steps(it))
	}

	// Removed from either side.
	if _, err := s.Update(ctx, back.ID, UpdateInput{Unlink: []string{docs.ID}, Author: human}); err != nil {
		t.Fatal(err)
	}
	if got := linksOf(t, s, docs.ID); got != "" {
		t.Errorf("docs after unlink: %s", got)
	}
	// Deleting an item removes its links, not the linked items.
	if err := s.Delete(ctx, shop.ID, human); err != nil {
		t.Fatal(err)
	}
	if got := linksOf(t, s, front.ID); got != "after Back end done, before Deployment in_progress" {
		t.Errorf("front end without the parent: %s", got)
	}
}

func TestLinkRules(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	a := mustCreate(t, s, CreateInput{Title: "A", Summary: "a", Author: claude})
	b := mustCreate(t, s, CreateInput{Title: "B", Summary: "b", Author: claude})
	c := mustCreate(t, s, CreateInput{Title: "C", Summary: "c", Author: claude})
	link := func(id string, rel LinkRelation, other string) error {
		_, err := s.Update(ctx, id, UpdateInput{Link: []LinkInput{{Relation: rel, ID: other}}, Author: claude})
		return err
	}

	wantValidation(t, link(a.ID, RelRelated, a.ID), "links")
	wantValidation(t, link(a.ID, "blocks", b.ID), "links")
	wantValidation(t, link(a.ID, RelSibling, b.ID), "links")
	wantValidation(t, link(a.ID, RelRelated, ""), "links")
	if err := link(a.ID, RelRelated, "td_nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("link to a missing item: %v", err)
	}
	_, err := s.Create(ctx, CreateInput{Title: "D", Summary: "d", Author: claude, Links: []LinkInput{{Relation: RelParent, ID: "td_nope"}}})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("create with a link to a missing item: %v", err)
	}
	if list, _ := s.List(ctx, ListFilter{}); len(list.Items) != 3 {
		t.Errorf("the failed create left an item: %d items", len(list.Items))
	}
	_, err = s.Update(ctx, a.ID, UpdateInput{Unlink: []string{b.ID}, Author: claude})
	wantValidation(t, err, "unlink")

	// The same link twice is one link, whichever side writes it.
	for range 2 {
		if err := link(a.ID, RelRelated, b.ID); err != nil {
			t.Fatal(err)
		}
		if err := link(b.ID, RelRelated, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got := linksOf(t, s, a.ID); got != "related B open" {
		t.Errorf("after linking twice: %s", got)
	}
	// Two items have one link: a more exact one replaces it.
	if err := link(b.ID, RelAfter, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := linksOf(t, s, a.ID); got != "before B open" {
		t.Errorf("after relinking: %s", got)
	}
	if err := link(a.ID, RelAfter, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := linksOf(t, s, a.ID) + " / " + linksOf(t, s, b.ID); got != "after B open / before A open" {
		t.Errorf("after turning it round: %s", got)
	}

	// One parent: a new one replaces the old.
	if err := link(c.ID, RelParent, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := link(c.ID, RelParent, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := linksOf(t, s, c.ID) + " / " + linksOf(t, s, a.ID); got != "parent B open / after B open" {
		t.Errorf("after moving to another parent: %s", got)
	}
	// An item can't end up above itself.
	wantValidation(t, link(b.ID, RelParent, c.ID), "links")
	d := mustCreate(t, s, CreateInput{Title: "D", Summary: "d", Author: claude, Links: []LinkInput{{Relation: RelParent, ID: c.ID}}})
	wantValidation(t, link(d.ID, RelChild, b.ID), "links")
	if got := linksOf(t, s, d.ID); got != "parent C open" {
		t.Errorf("after refused links: %s", got)
	}

	// One item under two relations in one write: refused, not half done.
	_, err = s.Update(ctx, d.ID, UpdateInput{Link: []LinkInput{{Relation: RelParent, ID: a.ID}, {Relation: RelAfter, ID: a.ID}}, Author: claude})
	wantValidation(t, err, "links")
	if got := linksOf(t, s, d.ID); got != "parent C open" {
		t.Errorf("after a link given twice: %s", got)
	}

	many := make([]LinkInput, MaxLinksPerWrite+1)
	_, err = s.Update(ctx, a.ID, UpdateInput{Link: many, Author: claude})
	wantValidation(t, err, "links")
}

func TestLinkEvents(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	a := mustCreate(t, s, CreateInput{Title: "A", Summary: "a", Author: claude})
	b := mustCreate(t, s, CreateInput{Title: "B", Summary: "b", Author: claude})
	name := map[string]string{a.ID: "A", b.ID: "B"}
	var got []string
	defer s.OnChange(func(e Event) {
		if name[e.ItemID] == "" {
			name[e.ItemID] = "C"
		}
		got = append(got, string(e.Type)+":"+name[e.ItemID])
	})()

	c := mustCreate(t, s, CreateInput{Title: "C", Summary: "c", Author: claude,
		Links: []LinkInput{{Relation: RelParent, ID: a.ID}, {Relation: RelRelated, ID: b.ID}}})
	if _, err := s.Update(ctx, a.ID, UpdateInput{Unlink: []string{c.ID}, Link: []LinkInput{{Relation: RelAfter, ID: b.ID}}, Author: claude}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, b.ID, human); err != nil {
		t.Fatal(err)
	}
	want := "item.created:C|item.updated:A|item.updated:B|" +
		"item.updated:A|item.updated:C|item.updated:B|" +
		"item.deleted:B|item.updated:A|item.updated:C"
	if n := len(got); n == 9 && got[n-1] < got[n-2] {
		got[n-1], got[n-2] = got[n-2], got[n-1] // the two items B was linked to, in any order
	}
	if strings.Join(got, "|") != want {
		t.Errorf("events = %s\nwant     %s", strings.Join(got, "|"), want)
	}
}

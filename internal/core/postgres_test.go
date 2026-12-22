package core

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// Two servers (two of the user's devices) on one online database.
func TestTwoServersOneDatabase(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	var servers [2]*Service
	for i := range servers {
		db, err := store.Open(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		servers[i] = New(db)
	}
	it := mustCreate(t, servers[0], CreateInput{Title: "Shared", Summary: "Edited from two devices.", Author: claude})

	const each = 10
	var wg sync.WaitGroup
	for i, s := range servers {
		for n := range each {
			wg.Go(func() {
				if _, err := s.UpdateContext(ctx, it.ID, fmt.Sprintf("line-%d-%d", i, n), ContextAppend, nil, claude); err != nil {
					t.Error(err)
				}
				// The same new repo from both: one project.
				if _, err := s.Create(ctx, CreateInput{Title: "x", Summary: "y", Repo: fmt.Sprintf("github.com/acme/r%d", n), Author: codex}); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	got, err := servers[1].Get(ctx, it.ID, GetOptions{Context: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.ContextVersion != 2*each || strings.Count(*got.Context, "line-") != 2*each {
		t.Errorf("version %d with %d lines, want %d of both", got.ContextVersion, strings.Count(*got.Context, "line-"), 2*each)
	}
	ps, err := servers[0].ListProjects(ctx)
	if err != nil || len(ps) != each {
		t.Errorf("projects = %d (%v), want %d", len(ps), err, each)
	}
}

func TestTextPostgresRefuses(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	a := Author{Type: AuthorAgent, Name: "we\x00ird"}
	it := mustCreate(t, s, CreateInput{Title: "nul\x00 byte", Summary: "bad \xff utf-8", Context: "a\x00b", Tags: []string{"t\x00"}, Author: a})
	if it.Title != "nul byte" || it.CreatedBy.Name != "weird" {
		t.Errorf("title %q, author %q", it.Title, it.CreatedBy.Name)
	}
	if _, err := s.AddProgress(ctx, it.ID, "st\x00ep", "no\x00te", a); err != nil {
		t.Error(err)
	}
	if _, err := s.List(ctx, ListFilter{Query: "\x00", Session: "\x00"}); err != nil {
		t.Error(err)
	}
}

func TestSearchWords(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	// The largest context allowed, all different words, plus one huge word.
	var big strings.Builder
	for i := 0; big.Len() < MaxContextLen-5000; i++ {
		fmt.Fprintf(&big, "w%d ", i)
	}
	big.WriteString(strings.Repeat("z", 4000))
	it := mustCreate(t, s, CreateInput{
		Title: "Database migrations for the Café menu", Summary: "Touches internal/store/store.go and TD_9x2.",
		Context: big.String(), Author: claude,
	})
	for q, want := range map[string]bool{
		"migration": true, "migrating": true, "migratio": true, "MIGR": true,
		"cafe": true, "café": true, "the menu": true, "the": true,
		"store.go": true, "internal/store": true, "9x2": true, "w17": true,
		"menu database": true, "menu missing": false, "atabase": false,
		strings.Repeat("z", 4000): true,
		`" OR 1=1 --`:             false, "menu:* & !cafe | (": true, "'": true, "&|!<->": true,
	} {
		res, err := s.List(ctx, ListFilter{Query: q})
		if err != nil {
			t.Errorf("%.40q: %v", q, err)
			continue
		}
		if got := len(res.Items) == 1 && res.Items[0].ID == it.ID; got != want {
			t.Errorf("%.40q found = %v, want %v", q, got, want)
		}
	}
}

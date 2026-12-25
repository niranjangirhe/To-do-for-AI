package testutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
)

var (
	claude = core.Author{Type: core.AuthorAgent, Name: "claude-code", SessionID: "s1", SessionName: "Plan “the” shop"}
	sam    = core.Author{Type: core.AuthorHuman, Name: "sam"}
)

var times = regexp.MustCompile(`"\d{4}-\d\d-\d\dT[^" ]+[+-]\d\d:\d\d"`)

// inUTC writes the times in a row the same way everywhere: Postgres uses the
// time zone of the connection.
func inUTC(row string) string {
	return times.ReplaceAllStringFunc(row, func(s string) string {
		t, err := time.Parse(time.RFC3339Nano, strings.Trim(s, `"`))
		if err != nil {
			return s
		}
		return `"` + t.UTC().Format(time.RFC3339Nano) + `"`
	})
}

// Rows reads the whole list: "table key" → the row. Not the tables
// that number changes.
func Rows(t *testing.T, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) map[string]string {
	t.Helper()
	out := map[string]string{}
	for table, key := range map[string]string{"projects": "id", "items": "id", "context_versions": "item_id || '/' || version", "progress": "id::text",
		"tags": "item_id || '/' || tag", "questions": "id", "links": "from_id || '/' || to_id", "item_search": "item_id"} {
		rows, err := q.QueryContext(context.Background(), `SELECT `+key+`, row_to_json(t)::text FROM todo_for_ai.`+table+` t`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[table+" "+k] = v
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// Same compares what Rows returned.
func Same(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if inUTC(got[k]) != inUTC(want[k]) {
			t.Errorf("%s: %s is\n%s\nnot\n%s", what, k, got[k], want[k])
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %s is too much", what, k)
		}
	}
}

// Sample makes a list with a bit of everything.
func Sample(t *testing.T, svc *core.Service) (ids []string) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range 6 {
		in := core.CreateInput{Title: fmt.Sprintf("To-do %d with ünïcode 😀", i), Summary: "Line 1\nLine 2 \"quoted\" \\ <b>&amp;",
			Notes: "tab\there", Tags: []string{"a", "b c"}, Author: claude}
		if i%2 == 0 {
			in.Context, in.Repo = strings.Repeat("Some decision. ", 500), "https://github.com/example/shop"
		}
		if i > 0 {
			in.Links = []core.LinkInput{{Relation: "parent", ID: ids[0]}}
		}
		made, err := svc.Create(ctx, in)
		must(err)
		ids = append(ids, made.Item.ID)
	}
	_, err := svc.UpdateContext(ctx, ids[0], "More.", core.ContextAppend, nil, sam)
	must(err)
	q, err := svc.Ask(ctx, ids[1], "Tea or coffee?", claude)
	must(err)
	_, err = svc.Answer(ctx, q.ID, "Tea", sam)
	must(err)
	_, err = svc.Ask(ctx, ids[1], "Milk?", claude)
	must(err)
	_, err = svc.Pull(ctx, ids[2], claude)
	must(err)
	_, err = svc.Complete(ctx, ids[2], "Done.", claude)
	must(err)
	return ids
}

// Scribble makes one random change. That the to-do is gone or finished by
// then is fine.
func Scribble(ctx context.Context, svc *core.Service, pick func() string, made func(string)) error {
	id, by := pick(), claude
	var err error
	switch rand.IntN(10) {
	case 0, 1:
		var r *core.CreateResult
		if r, err = svc.Create(ctx, core.CreateInput{Title: "New", Summary: "S", Repo: fmt.Sprintf("https://github.com/example/p%d", rand.IntN(3)), Author: by}); err == nil {
			made(r.Item.ID)
		}
	case 2:
		err = svc.Delete(ctx, id, by)
	case 3:
		_, err = svc.Update(ctx, id, core.UpdateInput{Link: []core.LinkInput{{Relation: "related", ID: pick()}}, Author: by})
	case 4:
		_, err = svc.Update(ctx, id, core.UpdateInput{Unlink: []string{pick()}, Author: by})
	case 5:
		_, err = svc.Update(ctx, id, core.UpdateInput{Tags: &[]string{fmt.Sprint(rand.IntN(5))}, Author: by})
	case 6:
		_, err = svc.UpdateContext(ctx, id, fmt.Sprint(rand.IntN(1000)), core.ContextReplace, nil, by)
	case 7:
		_, err = svc.Ask(ctx, id, "Q?", by)
	case 8:
		_, err = svc.Complete(ctx, id, "Done", by)
	default:
		_, err = svc.AddProgress(ctx, id, "Step", fmt.Sprint(rand.IntN(1000)), by)
	}
	if Refused(err) {
		return nil
	}
	return err
}

// Refused reports whether a change was turned down in words.
func Refused(err error) bool {
	var refused *core.ValidationError
	return errors.As(err, &refused) || errors.Is(err, core.ErrNotFound)
}

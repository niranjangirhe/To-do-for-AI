package core_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// Many linking and deleting the same few to-dos at once: a save works, or
// says in words why not.
func TestCollisions(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, pgtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := core.New(db)
	by := core.Author{Type: core.AuthorHuman, Name: "sam"}
	var mu sync.Mutex
	var ids []string
	add := func() {
		made, err := svc.Create(ctx, core.CreateInput{Title: "One", Summary: "S", Author: by})
		if err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		ids = append(ids, made.Item.ID)
		mu.Unlock()
	}
	for range 6 {
		add()
	}
	pick := func() string { mu.Lock(); defer mu.Unlock(); return ids[len(ids)-1-rand.IntN(4)] }
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for i := range 18 {
				if i%6 == 0 {
					if err := svc.Delete(ctx, pick(), by); err != nil && !testutil.Refused(err) {
						t.Errorf("delete: %v", err)
					}
					add()
				}
				_, err := svc.Update(ctx, pick(), core.UpdateInput{Author: by,
					Link: []core.LinkInput{{Relation: core.RelRelated, ID: pick()}}, Title: ptrTo(fmt.Sprint(i))})
				if err != nil && !testutil.Refused(err) {
					t.Errorf("link: %v", err)
				}
			}
		})
	}
	wg.Wait()
}

func ptrTo[T any](v T) *T { return &v }

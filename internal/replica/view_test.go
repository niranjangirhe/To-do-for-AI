package replica_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

func (a *apart) view() replica.View {
	a.t.Helper()
	v, err := a.copy.View(ctx)
	a.must(err)
	return v
}

// unsent leaves out the copies of other tests, which share the Postgres.
func (a *apart) unsent() ([]replica.Unsent, error) {
	all, err := replica.AllUnsent(ctx, a.admin)
	return slices.DeleteFunc(all, func(u replica.Unsent) bool { return u.Database != replica.CopyOf(a.online) }), err
}

func (a *apart) restore(id string) *core.Item {
	a.t.Helper()
	rows, done, err := a.copy.ToRestore(ctx, id)
	a.must(err)
	it, err := a.svc.Restore(ctx, rows, sam, done)
	a.must(err)
	return it
}

func TestStateInWords(t *testing.T) {
	before := replica.SetLateAfter(300 * time.Millisecond)
	t.Cleanup(func() { replica.SetLateAfter(before) }) // after the device has stopped
	a := newApart(t)
	id := a.item("One")
	eventually(t, "synced", func() bool { v := a.view(); return v.State == replica.StateSynced && v.SyncedAt != nil })
	if v := a.view(); v.Line != "" || v.Waiting != 0 || v.NeedsYou == nil {
		t.Errorf("all is sent: %+v", v)
	}
	a.line.SetOff(true)
	for i, want := range []string{"Offline. 1 change will sync later.", "Offline. 2 changes will sync later."} {
		retitle(t, a.svc, id, strings.Repeat("x", i+1))
		eventually(t, want, func() bool { return a.view().Line == want })
	}
	if v := a.view(); v.State != replica.StateOffline || v.Problem == "" || v.Waiting != 2 {
		t.Errorf("offline: %+v", v)
	}
	a.meet()
	eventually(t, "synced again", func() bool { return a.view().State == replica.StateSynced })

	// A connection that takes the changes but doesn't answer.
	a.line.SetSilent(true)
	retitle(t, a.svc, id, "Slow")
	if v := a.view(); v.State != replica.StateSynced || v.Waiting != 1 {
		t.Errorf("at first: %+v", v)
	}
	eventually(t, "syncing", func() bool { v := a.view(); return v.State == replica.StateSyncing && v.Line == "Syncing 1 change…" })
	a.line.SetSilent(false)
}

// The disk of this computer can run out of room at any statement that stores
// something. The app then says so, and doesn't blame the online database.
func TestThisComputerIsFull(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	a.settled()
	local := a.copy.Local()
	exec(t, local, `CREATE FUNCTION public.no_room() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'could not extend file' USING ERRCODE = '53100'; END $$`)
	for _, at := range []struct {
		when, trigger, table string
		change               func()
	}{
		{"a change was sent", `CREATE TRIGGER no_room BEFORE UPDATE OF sent ON todo_replica.outbox FOR EACH ROW EXECUTE FUNCTION public.no_room()`, "todo_replica.outbox",
			func() { retitle(t, a.svc, id, "Mine") }},
		{"the answer is stored", `CREATE CONSTRAINT TRIGGER no_room AFTER UPDATE ON todo_for_ai.items DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.no_room()`, "todo_for_ai.items",
			func() { retitle(t, a.there, id, "Theirs") }},
	} {
		exec(t, local, at.trigger)
		at.change()
		eventually(t, at.when+": a problem", func() bool {
			_, _ = a.copy.CatchUp(ctx)
			return a.view().Problem != ""
		})
		if v := a.view(); v.State != replica.StateProblem || !strings.Contains(v.Problem, "this computer is full") {
			t.Errorf("%s: %+v", at.when, v)
		}
		exec(t, local, `DROP TRIGGER no_room ON `+at.table)
		a.settled()
		if v := a.view(); v.Problem != "" {
			t.Errorf("%s, with room again: %+v", at.when, v)
		}
	}
}

// Whoever listens hears of every state, but not of each change.
func TestStatusIsTold(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	var told atomic.Int64
	d := newDevice(t, a.admin)
	d.told = func() { told.Add(1) }
	d.start()
	d.complete()
	d.settled()
	time.Sleep(600 * time.Millisecond)
	before := told.Load()
	if before == 0 {
		t.Error("the first download wasn't told")
	}
	time.Sleep(600 * time.Millisecond)
	if n := told.Load(); n != before {
		t.Errorf("told %d times although nothing happened", n-before)
	}
	d.line.SetOff(true)
	for range 100 {
		retitle(t, d.svc, id, "Again")
	}
	eventually(t, "offline is told", func() bool { return told.Load() > before })
	time.Sleep(600 * time.Millisecond)
	if n := told.Load() - before; n > 20 {
		t.Errorf("told %d times for 100 changes", n)
	}
}

func TestRestoreDeletedThere(t *testing.T) {
	a := newApart(t)
	id, parent, child, busy := a.item("One"), a.item("Parent"), a.item("Child"), a.item("Busy child")
	_, err := a.there.Update(ctx, id, core.UpdateInput{Tags: &[]string{"t"}, Repo: ptr("https://example.com/r.git"), Author: sam,
		Link: []core.LinkInput{{ID: parent, Relation: core.RelParent}, {ID: child, Relation: core.RelChild}, {ID: busy, Relation: core.RelChild}}})
	a.must(err)
	_, err = a.copy.CatchUp(ctx)
	a.must(err)
	a.line.SetOff(true)
	retitle(t, a.svc, id, "Changed")
	_, err = a.svc.UpdateContext(ctx, id, "More", core.ContextAppend, nil, claude)
	a.must(err)
	q, err := a.svc.Ask(ctx, id, "Q?", claude)
	a.must(err)
	a.must(a.there.Delete(ctx, id, sam))
	_, err = a.there.Update(ctx, busy, core.UpdateInput{Link: []core.LinkInput{{ID: parent, Relation: core.RelParent}}, Author: sam})
	a.must(err)
	a.meet()

	v := a.view()
	if len(v.NeedsYou) != 1 {
		t.Fatalf("one to-do, whatever was changed: %+v", v.NeedsYou)
	}
	n := v.NeedsYou[0]
	if n.ID != id || n.ItemID != id || n.Title != "Changed" || !n.CanRestore || n.CanTryAgain || len(n.Changes) != 3 ||
		n.Changes[0].What != "Changed the title" || n.Changes[0].Text != "Changed" || n.Changes[1].Text != "More" || n.Changes[2].Text != "Q?" {
		t.Errorf("%+v", n)
	}
	if err := a.copy.TryAgain(ctx, id); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("trying again can't help: %v", err)
	}

	// Also without a connection.
	a.line.SetOff(true)
	if it := a.restore(id); it.ID != id || it.Title != "Changed" {
		t.Errorf("%+v", it)
	}
	if len(a.view().NeedsYou) != 0 {
		t.Error("it still needs the user")
	}
	if _, _, err := a.copy.ToRestore(ctx, id); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a second time: %v", err)
	}
	retitle(t, a.svc, id, "And again")
	a.meet()
	it := a.get(id)
	if it.Title != "And again" || *it.Context != "Start\n\nMore" || !slices.Equal(it.Tags, []string{"t"}) || it.Project == nil || notes(it, "synced", "Restored") != 1 {
		t.Errorf("%+v", it)
	}
	if len(it.Questions) != 1 || it.Questions[0].ID != q.ID {
		t.Errorf("questions: %+v", it.Questions)
	}
	links := map[string]core.LinkRelation{}
	for _, l := range it.Links {
		links[l.ID] = l.Relation
	}
	if links[parent] != core.RelParent || links[child] != core.RelChild || links[busy] == core.RelChild {
		t.Errorf("links: %v", links)
	}
	if found, err := a.there.List(ctx, core.ListFilter{Query: "again"}); err != nil || len(found.Items) != 1 {
		t.Errorf("not found by searching: %+v, %v", found, err)
	}
}

// Two devices changed what a third one deleted, and both bring it back.
func TestRestoreTwice(t *testing.T) {
	for _, offline := range []bool{false, true} {
		a := newApart(t)
		b := &apart{device: newDevice(t, a.admin), there: a.there, list: a.list}
		b.start()
		b.complete()
		id := a.item("One")
		_, err := b.copy.CatchUp(ctx)
		a.must(err)
		a.line.SetOff(true)
		b.line.SetOff(true)
		_, err = a.there.Ask(ctx, id, "Q?", claude)
		a.must(err)
		retitle(t, a.svc, id, "From a")
		_, err = a.svc.Ask(ctx, id, "Q of a?", claude)
		a.must(err)
		retitle(t, b.svc, id, "From b")
		a.must(a.there.Delete(ctx, id, sam))
		a.meet()
		b.meet()
		if offline {
			a.line.SetOff(true)
			b.line.SetOff(true)
			a.restore(id)
			b.restore(id)
			a.line.SetOff(false)
			b.line.SetOff(false)
		} else {
			a.restore(id)
			a.settled()
			b.sent()
			b.restore(id)
		}
		a.sent()
		b.sent()
		a.settled()
		b.settled()
		l, err := a.there.List(ctx, core.ListFilter{})
		a.must(err)
		var titles []string
		for _, it := range l.Items {
			titles = append(titles, it.Title)
		}
		slices.Sort(titles)
		if !slices.Equal(titles, []string{"From a", "From b"}) {
			t.Errorf("offline %v: %v", offline, titles)
		}
	}
}

func TestDiscardAndTryAgain(t *testing.T) {
	a := newApart(t)
	id, gone := a.item("One"), a.item("Gone")
	a.line.SetOff(true)
	half := strings.Repeat("x", core.MaxContextLen/2+10)
	_, err := a.svc.UpdateContext(ctx, id, half, core.ContextAppend, nil, claude)
	a.must(err)
	_, err = a.there.UpdateContext(ctx, id, half, core.ContextAppend, nil, claude)
	a.must(err)
	retitle(t, a.svc, gone, "Changed")
	a.must(a.there.Delete(ctx, gone, sam))
	a.meet()
	v := a.view()
	if len(v.NeedsYou) != 2 {
		t.Fatalf("%+v", v)
	}
	long := v.NeedsYou[0]
	if long.Reason != replica.ReasonTooLong || !long.CanTryAgain || long.CanRestore || long.Title != "One" || len(long.Changes[0].Text) != len(half) {
		t.Errorf("%+v", long.Message)
	}
	// It is still too long, and comes back.
	a.must(a.copy.TryAgain(ctx, long.ID))
	a.meet()
	if v := a.view(); len(v.NeedsYou) != 2 {
		t.Fatalf("%+v", v)
	}
	_, err = a.there.UpdateContext(ctx, id, "Short", core.ContextReplace, nil, sam)
	a.must(err)
	a.must(a.copy.TryAgain(ctx, long.ID))
	a.meet()
	if it := a.get(id); *it.Context != "Short\n\n"+half {
		t.Errorf("%d bytes", len(*it.Context))
	}
	a.must(a.copy.Discard(ctx, gone))
	if err := a.copy.Discard(ctx, gone); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a second time: %v", err)
	}
	var n int
	a.must(a.copy.Local().Reader().QueryRowContext(ctx, `SELECT count(*) FROM todo_replica.gone`).Scan(&n))
	if v := a.view(); len(v.NeedsYou) != 0 || n != 0 {
		t.Errorf("%+v, %d kept", v, n)
	}
	a.settled()
}

// Asking again and again must not keep the first download from finishing.
func TestSyncNowDuringTheFirstDownload(t *testing.T) {
	address := pgtest.NewDatabase(t)
	testutil.Sample(t, core.New(open(t, address)))
	d := newDevice(t, address)
	d.line.Trip.Store(int64(5 * time.Millisecond))
	d.start()
	stop := make(chan struct{})
	var asking sync.WaitGroup
	defer asking.Wait()
	defer close(stop)
	for range 3 {
		asking.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					_ = d.copy.Flush(ctx)
				}
			}
		})
	}
	d.complete()
}

// Who asks isn't the only one who wants to know what came.
func TestSyncNowTellsTheApps(t *testing.T) {
	a := newApart(t)
	a.settled()
	for i := range 10 {
		a.line.SetOff(true)
		eventually(t, "offline", func() bool { return a.copy.Flush(ctx) != nil })
		for len(a.ev) > 0 {
			<-a.ev
		}
		made, err := a.there.Create(ctx, core.CreateInput{Title: "New", Summary: "S", Author: claude})
		a.must(err)
		a.line.SetOff(false)
		eventually(t, "synced", func() bool { return a.copy.Flush(ctx) == nil })
		if title(t, a.svc, made.Item.ID) != "New" {
			t.Fatal("it didn't come")
		}
		select {
		case e := <-a.ev:
			if e.Type != core.EventListChanged && e.Type != core.EventItemCreated {
				t.Errorf("%+v", e)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("round %d: the apps don't know", i)
		}
	}
}

func TestDownloadAgain(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	a.settled()
	exec(t, a.copy.Local(), `UPDATE todo_for_ai.items SET title = 'Damaged'`)
	_, err := a.copy.CatchUp(ctx)
	a.must(err)
	if title(t, a.svc, id) != "Damaged" {
		t.Fatal("it isn't damaged")
	}
	a.line.SetOff(true)
	if err := a.copy.DownloadAgain(ctx); err == nil {
		t.Error("without a connection")
	}
	if title(t, a.svc, id) != "Damaged" {
		t.Error("the list can't be used meanwhile")
	}
	_, err = a.svc.Create(ctx, core.CreateInput{Title: "New", Author: sam})
	a.must(err)
	if err := a.copy.DownloadAgain(ctx); !errors.Is(err, replica.ErrStillWaiting) {
		t.Errorf("with something to send: %v", err)
	}
	a.line.SetOff(false)
	a.sent()
	a.must(a.copy.DownloadAgain(ctx))
	a.settled()
}

func TestUnsentAndDrop(t *testing.T) {
	a := newApart(t)
	id := a.item("One")
	a.settled()
	if left, err := a.unsent(); err != nil || len(left) != 0 {
		t.Errorf("%+v, %v", left, err)
	}
	a.line.SetOff(true)
	retitle(t, a.svc, id, "Changed")
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := a.copy.Flush(wait); err == nil {
		t.Error("sent without a connection")
	}
	a.stop()
	left, err := a.unsent()
	if err != nil || len(left) != 1 || left[0].Waiting != 1 || left[0].Database != replica.CopyOf(a.online) {
		t.Fatalf("%+v, %v", left, err)
	}
	a.must(replica.Drop(ctx, a.admin, a.online))
	if left, err := a.unsent(); err != nil || len(left) != 1 {
		t.Fatalf("dropped with a change that isn't online: %+v, %v", left, err)
	}
	a.line.SetOff(false)
	a.start()
	a.must(a.copy.Flush(ctx))
	a.settled()
	a.stop()
	a.must(replica.Drop(ctx, a.admin, a.online))
	a.must(replica.Drop(ctx, a.admin, a.online))
	var n int
	a.must(a.list.Reader().QueryRowContext(ctx, `SELECT count(*) FROM pg_catalog.pg_database WHERE datname = ?`, replica.CopyOf(a.online)).Scan(&n))
	if n != 0 {
		t.Error("the copy is still there")
	}
	if title(t, a.there, id) != "Changed" {
		t.Error("the online list is wrong")
	}
}

func TestSameCopy(t *testing.T) {
	const one = "postgres://sam:a@db.example.com/list"
	if !replica.SameCopy(one, "postgres://sam:b@db.example.com/list") || replica.SameCopy(one, "postgres://sam:a@db.example.com/other") || replica.SameCopy(one, "") {
		t.Error("wrong")
	}
}

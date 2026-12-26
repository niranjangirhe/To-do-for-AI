package replica

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

type state struct {
	list string // empty: nothing was fetched yet
	last int64
}

// readState returns what the copy has. After an upgrade of its tables that
// is nothing: only the online list knows what belongs in the new ones.
func readState(ctx context.Context, q store.Querier) (st state, err error) {
	var schema int
	err = q.QueryRowContext(ctx, `SELECT list_id, last_change, schema FROM todo_replica.state`).Scan(&st.list, &st.last, &schema)
	if errors.Is(err, sql.ErrNoRows) {
		return state{}, nil
	}
	if schema != store.LatestVersion() {
		st.last = 0
	}
	return st, err
}

// changesSQL asks for everything that changed, in one statement: that takes
// one round trip and sees one moment. Parameters: the id of the list the
// copy is of, the last change it has, twice, the ids of what else to send
// (see fetchOnce), the changes from our queue that may be online by now, and
// the highest progress id.
//
// The changes start over, from 0, if it is another list by now, such as a
// restored backup, or an earlier state of the same one.
//
// Of a changed to-do nearly all of its history is here already, and that
// never changes. So of old steps and old versions of the context it only
// returns the keys (see missing).
//
// ord puts what others refer to first.
const changesSQL = `
	WITH r AS MATERIALIZED (
	    SELECT list_id, last_change, (SELECT version FROM todo_for_ai.schema_version) AS schema,
	           CASE WHEN list_id = ? AND last_change >= ?::bigint THEN ?::bigint ELSE 0 END AS since
	    FROM todo_for_ai.list_state
	), n AS (
	    SELECT CASE WHEN since = 0 THEN (SELECT count(*) FROM todo_for_ai.items) + (SELECT count(*) FROM todo_for_ai.context_versions)
	        + (SELECT count(*) FROM todo_for_ai.progress) END AS total FROM r
	), c AS MATERIALIZED (
	    SELECT kind, id FROM todo_for_ai.changes WHERE change > (SELECT since FROM r) AND NOT (deleted AND (SELECT since FROM r) = 0)
	    UNION
	    SELECT CASE WHEN id LIKE 'pr\_%' THEN 'project' ELSE 'item' END, id FROM json_array_elements_text(?::json) id
	), ours AS (
	    SELECT json_array_elements_text(?::json) AS id
	), i AS MATERIALIZED (
	    SELECT i.id, i.updated_at, (SELECT since FROM r) = 0 AS whole
	    FROM todo_for_ai.items i JOIN c ON c.kind = 'item' AND c.id = i.id
	)
	SELECT name, data FROM (
	    SELECT 0 AS ord, 'head' AS name, row_to_json(h)::text AS data FROM (SELECT * FROM r, n) h
	    UNION ALL
	    SELECT 1, 'changed', json_build_object('id', c.id)::text FROM c
	    UNION ALL
	    SELECT 1, 'applied', json_build_object('id', o.id)::text FROM todo_for_ai.applied_ops o WHERE o.id IN (SELECT id FROM ours)
	    UNION ALL
	    SELECT 2, 'projects', row_to_json(t)::text FROM todo_for_ai.projects t JOIN c ON c.kind = 'project' AND c.id = t.id
	    UNION ALL
	    SELECT 3, 'items', row_to_json(t)::text FROM todo_for_ai.items t JOIN i ON i.id = t.id
	    UNION ALL
	    SELECT 4, 'context_versions', CASE WHEN i.whole OR t.created_at >= i.updated_at THEN row_to_json(t)
	        ELSE json_build_object('item_id', t.item_id, 'version', t.version, 'created_at', t.created_at, 'sum', md5(t.body)) END::text
	    FROM todo_for_ai.context_versions t JOIN i ON i.id = t.item_id
	    UNION ALL
	    SELECT 5, 'progress', CASE WHEN i.whole OR t.id > ?::bigint THEN row_to_json(t)
	        ELSE json_build_object('id', t.id) END::text
	    FROM todo_for_ai.progress t JOIN i ON i.id = t.item_id
	    UNION ALL
	    SELECT 6, 'tags', row_to_json(t)::text FROM todo_for_ai.tags t JOIN i ON i.id = t.item_id
	    UNION ALL
	    SELECT 7, 'questions', row_to_json(t)::text FROM todo_for_ai.questions t JOIN i ON i.id = t.item_id
	    UNION ALL
	    SELECT 8, 'links', row_to_json(t)::text FROM todo_for_ai.links t
	    WHERE t.from_id IN (SELECT id FROM i) OR t.to_id IN (SELECT id FROM i)
	) x ORDER BY ord, name`

// tables of the list, in the order in which they are filled.
var tables = []string{"projects", "items", "context_versions", "progress", "tags", "questions", "links"}

type head struct {
	List   string `json:"list_id"`
	Last   int64  `json:"last_change"`
	Since  int64  `json:"since"`
	Schema int    `json:"schema"`
	Total  int    `json:"total"` // of a whole list: about how many rows follow
}

type fetched struct {
	last    int64
	changed []string // ids of the items and projects that changed
}

// errGone means that what we asked for was deleted since we heard of it, or
// that a change made here meanwhile needs more than we asked for.
var errGone = errors.New("the list changed while it was fetched")

// fetch brings the copy up to date; with whole it gets the list anew.
func (c *Copy) fetch(ctx context.Context, whole bool) (got fetched, err error) {
	for range 5 {
		got, err = c.fetchOnce(ctx, whole)
		if !errors.Is(err, errGone) {
			break
		}
	}
	// Somebody deletes a lot right now: follow asks again soon.
	var pe *pgconn.PgError
	if errors.As(err, &pe) && !store.IsUnavailable(err) && c.newerOnline(ctx) {
		return got, store.ErrNewerSchema // the question didn't fit its tables
	}
	var bad *applyError
	if errors.As(err, &bad) && !store.IsUnavailable(err) && !store.IsFull(err) && ctx.Err() == nil {
		c.log.Warn("the copy of the online list doesn't fit any more; fetching the list again", "err", err)
		return c.fetchOnce(ctx, true)
	}
	return got, err
}

func (c *Copy) newerOnline(ctx context.Context) bool {
	var v int
	err := c.online.Reader().QueryRowContext(ctx, `SELECT version FROM todo_for_ai.schema_version`).Scan(&v)
	return err == nil && v > store.LatestVersion()
}

// applyError is a failure to store something here, not to get it.
type applyError struct{ err error }

func (e *applyError) Error() string { return "store the changes: " + e.err.Error() }
func (e *applyError) Unwrap() error { return e.err }

// here marks an error of the copy's own database that says that there is no
// room: it is this computer that is full, not the online list.
func here(err error) error {
	var marked *applyError
	if store.IsFull(err) && !errors.As(err, &marked) {
		return &applyError{err}
	}
	return err
}

// explain is store.Explain, also for what went wrong on this computer.
func (c *Copy) explain(err error) *store.Problem {
	p := store.Explain(err, c.address) // nil without an error
	var local *applyError
	if store.IsFull(err) && errors.As(err, &local) {
		p.Message = "The disk of this computer is full. Make some room, and syncing goes on by itself."
	}
	return p
}

// answer is what the online list returned.
type answer struct {
	head
	ids     []string // of all that changed or that we asked for
	applied []string // changes from our queue that are in it
	rows    map[string][]json.RawMessage

	// Keys of all steps and context versions of the items in rows, and of
	// those that it returned only the keys of.
	steps, versions       []json.RawMessage
	oldSteps, oldVersions []json.RawMessage
}

// fetchOnce asks once and stores the answer; with whole for the whole list.
//
// What waits in the queue was made here on top of the online list, so its
// items are fetched every time: they are put back to what they are online,
// and then the changes that aren't there yet are made again.
func (c *Copy) fetchOnce(ctx context.Context, whole bool) (got fetched, err error) {
	have, err := readState(ctx, c.local.Reader())
	if err != nil {
		return got, err
	}
	if whole {
		have.last = 0
	}
	q, err := readQueue(ctx, c.local.Reader())
	if err != nil {
		return got, err
	}
	var step int64
	if err := c.local.Reader().QueryRowContext(ctx,
		`SELECT COALESCE(max(id), 0) FROM todo_for_ai.progress WHERE id < `+madeHere).Scan(&step); err != nil {
		return got, err
	}
	ans, err := c.ask(ctx, have, q, step)
	if err != nil {
		return got, err
	}
	got.last = ans.Last
	if ans.Since > 0 && len(ans.ids) == 0 {
		if ans.Last > ans.Since {
			// Changed and changed back, such as a link to a deleted item.
			_, err = c.local.Reader().ExecContext(ctx, `UPDATE todo_replica.state SET last_change = ?`, ans.Last)
		}
		return got, here(err)
	}

	if err := c.lock(ctx); err != nil {
		return got, err
	}
	defer c.unlock()
	a := &apply{Copy: c, answer: ans, first: have.list == ""}
	err = c.local.Write(ctx, func(tx store.Querier) error {
		a.tx = tx
		return a.run(ctx, q)
	})
	if err != nil {
		return fetched{}, here(err)
	}
	got.changed = a.differs
	return got, nil
}

// ask gets everything that is needed from the online list.
func (c *Copy) ask(ctx context.Context, have state, q queue, step int64) (*answer, error) {
	ctx, alive, answered := patient(ctx)
	defer answered()
	ans := &answer{rows: map[string][]json.RawMessage{}}
	err := func() error {
		if err := c.online.Ready(ctx); err != nil {
			return err
		}
		alive()
		rows, err := c.online.Reader().QueryContext(ctx, changesSQL, have.list, have.last, have.last, list(q.keys()), list(q.ids()), step)
		if err != nil {
			return err
		}
		defer rows.Close()
		for n := 0; rows.Next(); n++ {
			alive()
			if ans.Total > 0 {
				c.setPercent(min(99, 100*n/ans.Total))
			}
			var name string
			var data []byte
			if err := rows.Scan(&name, &data); err != nil {
				return err
			}
			if err := ans.add(name, data); err != nil {
				return err
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if ans.List == "" {
			return errors.New("the online list has no state")
		}
		if ans.Schema > store.LatestVersion() {
			return store.ErrNewerSchema
		}
		if ans.Since == 0 {
			return nil
		}
		return c.askMissing(ctx, alive, ans)
	}()
	// The driver's error only says that it was cancelled.
	if cause := context.Cause(ctx); err != nil && errors.Is(cause, context.DeadlineExceeded) {
		err = fmt.Errorf("the online list stopped answering: %w", cause)
	}
	return ans, err
}

func (ans *answer) add(name string, data []byte) error {
	var row struct {
		ID        json.RawMessage `json:"id"`
		ItemID    string          `json:"item_id"`
		Version   int             `json:"version"`
		CreatedAt json.RawMessage `json:"created_at"`
		Sum       string          `json:"sum"`
		Step      *string         `json:"step"`
		Body      *string         `json:"body"`
	}
	switch name {
	case "head":
		return json.Unmarshal(data, &ans.head)
	case "changed", "applied":
		var id string
		if err := errors.Join(json.Unmarshal(data, &row), json.Unmarshal(row.ID, &id)); err != nil {
			return err
		}
		if name == "applied" {
			ans.applied = append(ans.applied, id)
		} else {
			ans.ids = append(ans.ids, id)
		}
		return nil
	case "context_versions":
		if ans.Since == 0 {
			break
		}
		if err := json.Unmarshal(data, &row); err != nil {
			return err
		}
		if row.Body != nil {
			sum := md5.Sum([]byte(*row.Body))
			row.Sum = hex.EncodeToString(sum[:])
		}
		key, err := json.Marshal(map[string]any{"item_id": row.ItemID, "version": row.Version, "created_at": row.CreatedAt, "sum": row.Sum})
		if err != nil {
			return err
		}
		ans.versions = append(ans.versions, key)
		if row.Body == nil {
			ans.oldVersions = append(ans.oldVersions, key)
			return nil
		}
	case "progress":
		if ans.Since == 0 {
			break
		}
		if err := json.Unmarshal(data, &row); err != nil {
			return err
		}
		ans.steps = append(ans.steps, row.ID)
		if row.Step == nil {
			ans.oldSteps = append(ans.oldSteps, row.ID)
			return nil
		}
	default:
		if !slices.Contains(tables, name) {
			return fmt.Errorf("the online list has a table %q", name)
		}
	}
	ans.rows[name] = append(ans.rows[name], data)
	return nil
}

const versionKeys = `json_to_recordset(?::json) AS k(item_id text, version integer, created_at timestamptz, sum text)`

// askMissing fetches the old steps and context versions that we only have
// the keys of and that aren't in the copy.
func (c *Copy) askMissing(ctx context.Context, alive func(), ans *answer) error {
	for _, m := range []struct {
		table         string
		keys          []json.RawMessage
		local, online string
	}{
		{"context_versions", ans.oldVersions,
			`SELECT json_build_object('item_id', k.item_id, 'version', k.version, 'created_at', k.created_at, 'sum', k.sum)::text FROM ` + versionKeys + `
			 WHERE NOT EXISTS (SELECT 1 FROM todo_for_ai.context_versions t
			     WHERE t.item_id = k.item_id AND t.version = k.version AND t.created_at = k.created_at AND md5(t.body) = k.sum)`,
			`SELECT row_to_json(t)::text FROM todo_for_ai.context_versions t JOIN ` + versionKeys + `
			 ON t.item_id = k.item_id AND t.version = k.version AND t.created_at = k.created_at`},
		{"progress", ans.oldSteps,
			`SELECT k FROM json_array_elements_text(?::json) k WHERE NOT EXISTS (SELECT 1 FROM todo_for_ai.progress t WHERE t.id = k::bigint)`,
			`SELECT row_to_json(t)::text FROM todo_for_ai.progress t WHERE t.id IN (SELECT k::bigint FROM json_array_elements_text(?::json) k)`},
	} {
		if len(m.keys) == 0 {
			continue
		}
		want, err := texts(ctx, c.local.Reader(), func() {}, m.local, list(m.keys))
		if err != nil {
			return err
		}
		if len(want) == 0 {
			continue
		}
		got, err := texts(ctx, c.online.Reader(), alive, m.online, list(want))
		if err != nil {
			return err
		}
		if len(got) != len(want) {
			return errGone
		}
		ans.rows[m.table] = append(ans.rows[m.table], got...)
	}
	return nil
}

// patient returns a context that ends when alive wasn't called for a while,
// until answered is called.
func patient(ctx context.Context) (_ context.Context, alive, answered func()) {
	ctx, end := context.WithCancelCause(ctx)
	timer := time.AfterFunc(stall, func() { end(context.DeadlineExceeded) })
	return ctx, func() { timer.Reset(stall) }, func() { timer.Stop() }
}

// apply stores an answer.
type apply struct {
	*Copy
	*answer
	tx    store.Querier
	first bool // the copy was empty

	differs []string // ids of what isn't as it was here before
}

func (a *apply) exec(ctx context.Context, query string, args ...any) error {
	if _, err := a.tx.ExecContext(ctx, query, args...); err != nil {
		return &applyError{err}
	}
	return nil
}

// run does it all in one transaction. asked is the queue as it was when the
// online list was asked; it may have grown since.
func (a *apply) run(ctx context.Context, asked queue) error {
	q, err := readQueue(ctx, a.tx)
	if err != nil {
		return err
	}
	whole := a.Since == 0
	reset := map[string]bool{} // what is put back to what it is online
	for _, id := range a.ids {
		reset[id] = true
	}
	touches := func(op *queued) (some, all bool) {
		if whole {
			return true, true
		}
		all = true
		for _, k := range op.Keys {
			some, all = some || reset[k], all && reset[k]
		}
		return some, all
	}
	known, applied := map[string]bool{}, map[string]bool{}
	for _, op := range asked.ops {
		known[op.ID] = true
	}
	for _, id := range a.applied {
		applied[id] = true
	}
	var again []*queued
	for _, op := range q.ops {
		if applied[op.ID] {
			continue
		}
		some, all := touches(op)
		if some && !all {
			return errGone // made since we asked: ask for the rest, too
		}
		if some {
			again = append(again, op)
		}
	}

	ids := a.ids
	if whole {
		if ids, err = a.everything(ctx); err != nil {
			return err
		}
	}
	before, err := a.digests(ctx, ids)
	if err != nil {
		return err
	}
	answers, err := a.answers(ctx)
	if err != nil {
		return err
	}
	if err := a.keepDeleted(ctx, again); err != nil {
		return err
	}
	if err := a.replace(ctx, whole); err != nil {
		return err
	}

	// Changes that are online now leave the queue. One that was sent but
	// isn't there after all, because the list was put back to an earlier
	// state, is sent again.
	if err := a.exec(ctx, `DELETE FROM todo_replica.outbox WHERE id IN (`+idList+`)`, list(a.applied)); err != nil {
		return err
	}
	var lost []string
	for _, op := range asked.ops {
		if op.sent && !applied[op.ID] {
			lost = append(lost, op.ID)
		}
	}
	if len(lost) > 0 {
		if err := a.exec(ctx, `UPDATE todo_replica.outbox SET sent = false WHERE id IN (`+idList+`)`, list(lost)); err != nil {
			return err
		}
		a.look()
	}
	for _, op := range again {
		if err := replayHere(ctx, a.tx, &op.Op); err != nil {
			return err
		}
	}

	if !a.first { // or all old answers would seem to be new
		if err := a.noteArrived(ctx, answers); err != nil {
			return err
		}
	}
	if whole {
		if ids, err = a.everything(ctx); err != nil {
			return err
		}
	}
	after, err := a.digests(ctx, ids)
	if err != nil {
		return err
	}
	for id, sum := range before {
		if after[id] != sum {
			a.differs = append(a.differs, id)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			a.differs = append(a.differs, id)
		}
	}
	if err := a.exec(ctx, `DELETE FROM todo_replica.again WHERE key IN (`+idList+`)`, list(asked.again)); err != nil {
		return err
	}
	return a.exec(ctx, `
		INSERT INTO todo_replica.state (list_id, last_change, schema) VALUES (?, ?, ?)
		ON CONFLICT (one) DO UPDATE SET list_id = excluded.list_id, last_change = excluded.last_change, schema = excluded.schema`,
		a.List, a.Last, a.Schema)
}

// replayHere makes a change from the queue again in the copy. If it can't be
// made any more it is left out: sendQueue finds out as well, and sees to it.
func replayHere(ctx context.Context, tx store.Querier, op *core.Op) error {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT again`); err != nil {
		return err
	}
	_, err := core.Replay(ctx, tx, op)
	if err == nil {
		_, err = tx.ExecContext(ctx, `RELEASE SAVEPOINT again`)
		return err
	}
	if ctx.Err() != nil || store.IsUnavailable(err) {
		return err
	}
	_, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT again`)
	return err
}

// replace puts everything in the answer back to what it is online.
func (a *apply) replace(ctx context.Context, whole bool) error {
	var items []string
	for _, data := range a.rows["items"] {
		var row struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &row); err != nil {
			return err
		}
		items = append(items, row.ID)
	}
	if whole {
		for _, table := range []string{"items", "projects"} {
			if err := a.exec(ctx, `DELETE FROM todo_for_ai.`+table); err != nil {
				return err
			}
		}
	} else {
		// What isn't online is deleted there, or was made here.
		for _, table := range []string{"items", "projects"} {
			if err := a.exec(ctx, `DELETE FROM todo_for_ai.`+table+` WHERE id IN (`+idList+`)
				AND id NOT IN (SELECT r.id FROM json_to_recordset(?::json) AS r(id text))`,
				list(a.ids), list(a.rows[table])); err != nil {
				return err
			}
		}
		if err := a.exec(ctx, `
			DELETE FROM todo_for_ai.context_versions WHERE item_id IN (`+idList+`)
			AND (item_id, version) NOT IN (SELECT k.item_id, k.version FROM `+versionKeys+`)`, list(items), list(a.versions)); err != nil {
			return err
		}
		if err := a.exec(ctx, `
			DELETE FROM todo_for_ai.progress WHERE item_id IN (`+idList+`)
			AND id NOT IN (SELECT k::bigint FROM json_array_elements_text(?::json) k)`, list(items), list(a.steps)); err != nil {
			return err
		}
		// The few rows of these are sent again as a whole.
		for _, q := range []string{
			`DELETE FROM todo_for_ai.tags WHERE item_id IN (` + idList + `)`,
			`DELETE FROM todo_for_ai.questions WHERE item_id IN (` + idList + `)`,
			`WITH i AS MATERIALIZED (` + idList + ` AS id)
			 DELETE FROM todo_for_ai.links WHERE from_id IN (SELECT id FROM i) OR to_id IN (SELECT id FROM i)`,
		} {
			if err := a.exec(ctx, q, list(items)); err != nil {
				return err
			}
		}
	}
	for _, table := range tables {
		rows := a.rows[table]
		for len(rows) > 0 {
			n, size := 0, 0
			for n < len(rows) && n < 500 && size < 1<<20 {
				size += len(rows[n])
				n++
			}
			if err := a.upsert(ctx, table, list(rows[:n])); err != nil {
				return err
			}
			rows = rows[n:]
		}
	}
	if err := core.Index(ctx, a.tx, items); err != nil {
		return &applyError{err}
	}
	return nil
}

// everything returns the ids of all items and projects in the copy.
func (a *apply) everything(ctx context.Context) ([]string, error) {
	return ids(ctx, a.tx, `SELECT id FROM todo_for_ai.items UNION ALL SELECT id FROM todo_for_ai.projects`)
}

// digests returns a short form of all that is shown of the items and
// projects in ids. The numbers of steps aren't: they change when a change
// made here gets online.
func (a *apply) digests(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := a.tx.QueryContext(ctx, `
		SELECT i.id, md5(concat_ws('|', row_to_json(i),
		    (SELECT json_agg(t.tag ORDER BY t.tag) FROM todo_for_ai.tags t WHERE t.item_id = i.id),
		    (SELECT json_agg(q ORDER BY q.id) FROM todo_for_ai.questions q WHERE q.item_id = i.id),
		    (SELECT json_agg(l ORDER BY l.from_id, l.to_id) FROM todo_for_ai.links l WHERE i.id IN (l.from_id, l.to_id)),
		    (SELECT json_agg(json_build_array(p.at, p.author, p.step, p.note) ORDER BY p.id) FROM todo_for_ai.progress p WHERE p.item_id = i.id),
		    (SELECT json_agg(json_build_array(v.version, v.created_at, v.author, md5(v.body)) ORDER BY v.version)
		     FROM todo_for_ai.context_versions v WHERE v.item_id = i.id)))
		FROM todo_for_ai.items i WHERE i.id IN (`+idList+`)
		UNION ALL
		SELECT p.id, md5(row_to_json(p)::text) FROM todo_for_ai.projects p WHERE p.id IN (`+idList+`)`, list(ids), list(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, sum string
		if err := rows.Scan(&id, &sum); err != nil {
			return nil, err
		}
		out[id] = sum
	}
	return out, rows.Err()
}

// answers returns when each question was answered.
func (a *apply) answers(ctx context.Context) ([]json.RawMessage, error) {
	return texts(ctx, a.tx, func() {}, `
		SELECT json_build_object('id', id, 'at', answered_at)::text FROM todo_for_ai.questions WHERE status = 'answered'`)
}

// noteArrived writes down when an answer got here that wasn't there before.
// See newAnswers in internal/core.
func (a *apply) noteArrived(ctx context.Context, before []json.RawMessage) error {
	if err := a.exec(ctx, `DELETE FROM todo_replica.arrived x WHERE NOT EXISTS (SELECT 1 FROM todo_for_ai.questions q WHERE q.id = x.question_id)`); err != nil {
		return err
	}
	return a.exec(ctx, `
		INSERT INTO todo_replica.arrived (question_id, at)
		SELECT q.id, ? FROM todo_for_ai.questions q WHERE q.status = 'answered' AND NOT EXISTS (
		    SELECT 1 FROM json_to_recordset(?::json) AS b(id text, at timestamptz) WHERE b.id = q.id AND b.at = q.answered_at)
		ON CONFLICT (question_id) DO UPDATE SET at = excluded.at`, time.Now().UTC(), list(before))
}

// idList turns a JSON array parameter into rows for IN.
const idList = `SELECT json_array_elements_text(?::json)`

func (a *apply) upsert(ctx context.Context, table, rows string) error {
	name := "todo_for_ai." + table
	return a.exec(ctx, `INSERT INTO `+name+` SELECT * FROM json_populate_recordset(NULL::`+name+`, ?::json) `+a.columns[table], rows)
}

// columns returns for each table what to do with a row that is there already.
func columns(ctx context.Context, q store.Querier) (map[string]string, error) {
	out := map[string]string{
		"tags": "ON CONFLICT DO NOTHING", "links": "ON CONFLICT DO NOTHING",
		"progress": "ON CONFLICT DO NOTHING", // never changes
	}
	for table, key := range map[string]string{"projects": "id", "items": "id", "questions": "id", "context_versions": "item_id, version"} {
		var names string
		if err := q.QueryRowContext(ctx, `
			SELECT string_agg(quote_ident(attname), ',' ORDER BY attnum) FROM pg_catalog.pg_attribute
			WHERE attrelid = ('todo_for_ai.' || ?)::regclass AND attnum > 0 AND NOT attisdropped`, table).Scan(&names); err != nil {
			return nil, err
		}
		out[table] = `ON CONFLICT (` + key + `) DO UPDATE SET (` + names + `) = ROW(excluded.` + strings.ReplaceAll(names, ",", ",excluded.") + `)`
	}
	return out, nil
}

func texts(ctx context.Context, q store.Querier, each func(), query string, args ...any) ([]json.RawMessage, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []json.RawMessage
	for rows.Next() {
		each()
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// list makes a JSON array.
func list[T json.RawMessage | string](v []T) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		switch x := any(x).(type) {
		case json.RawMessage:
			b.Write(x)
		case string:
			q, _ := json.Marshal(x)
			b.Write(q)
		}
	}
	b.WriteByte(']')
	return b.String()
}

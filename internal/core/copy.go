package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// CopyResult says what CopyList did, or would do.
type CopyResult struct {
	Items    int `json:"items"`    // copied
	Projects int `json:"projects"` // that the copied items belong to
	Skipped  int `json:"skipped"`  // already in the destination, left as they were
}

// ErrSameDatabase means a list would be copied into itself.
var ErrSameDatabase = errors.New("that is the list you are using now; choose another one to copy from")

// Sizes of one step of a copy, so that a big list neither fills the memory
// nor needs a round trip per row.
const (
	copyItems = 200
	copyBytes = 1 << 20
)

var errDryRun = errors.New("dry run")

// CopyList adds the items of src that dst doesn't have: with all context
// versions, progress, tags, questions and links, and the same ids, authors and
// dates. A link is copied if the items at both its ends are in dst afterwards. An item
// in both stays as it is in dst. In both means the same id, which a copy
// keeps, or else the same contents: one written separately in each list. src is only read. Everything happens in one
// transaction, so a copy that fails leaves dst as it was. With dryRun it
// only counts, and dst may be nil for a list that doesn't exist yet.
func CopyList(ctx context.Context, src, dst *store.DB, dryRun bool) (*CopyResult, error) {
	res := &CopyResult{}
	err := src.Snapshot(ctx, func(from querier) error {
		if dst == nil {
			if !dryRun {
				return errors.New("there is no list to copy to")
			}
			c := copier{from: from, res: res, dryRun: true, used: map[string]bool{}}
			return c.run(ctx)
		}
		return dst.Write(ctx, func(to querier) error {
			if same, err := store.SameDatabase(ctx, to, from); err != nil {
				return err
			} else if same {
				return ErrSameDatabase
			}
			c := copier{from: from, to: to, res: res, dryRun: dryRun, used: map[string]bool{}}
			if err := c.run(ctx); err != nil {
				return err
			}
			if dryRun {
				return errDryRun // undoes the transaction
			}
			if res.Items == 0 {
				return nil
			}
			return notify(ctx, to, notice{Event: Event{Type: EventListChanged, At: time.Now().UTC()}})
		})
	})
	if err != nil && !errors.Is(err, errDryRun) {
		return nil, err
	}
	return res, nil
}

type copier struct {
	from, to querier // to is nil if there is no list yet
	res      *CopyResult
	dryRun   bool
	projects map[string]string // id in the source → id in the destination
	used     map[string]bool   // source projects of copied items
	fresh    []string          // items copied so far
	same     map[string]int    // contents of destination items the source has no id for → how many
}

// contentsSQL identifies what an item says, whatever its id, dates and history.
const contentsSQL = `
	SELECT json_build_array(i.id, md5(json_build_array(i.kind, i.title, i.summary, i.notes, i.status,
	       COALESCE(p.git_remote, p.name, ''), COALESCE(cv.body, ''))::text))::text
	FROM todo_for_ai.items i
	LEFT JOIN todo_for_ai.projects p ON p.id = i.project_id
	LEFT JOIN todo_for_ai.context_versions cv ON cv.item_id = i.id AND cv.version = i.context_version`

// contentsOf returns id → contents, for all items or those in ids.
func contentsOf(ctx context.Context, q querier, ids []string) (map[string]string, error) {
	query, args := contentsSQL, []any(nil)
	if ids != nil {
		query, args = contentsSQL+` WHERE i.id IN (`+idList+`)`, []any{toJSON(ids)}
	}
	rows, err := stringsOf(ctx, q, query, args...)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		var pair [2]string
		if err := json.Unmarshal([]byte(r), &pair); err != nil {
			return nil, err
		}
		out[pair[0]] = pair[1]
	}
	return out, nil
}

type jsonRow = map[string]json.RawMessage

func (c *copier) run(ctx context.Context) error {
	ids, err := stringsOf(ctx, c.from, `SELECT id FROM todo_for_ai.items ORDER BY created_at, id`)
	if err != nil {
		return fmt.Errorf("read the list to copy: %w", err)
	}
	if c.to != nil {
		// Each item there stands for one here at most, and not for one if it
		// is the copy of another.
		there, err := contentsOf(ctx, c.to, nil)
		if err != nil {
			return fmt.Errorf("read the list to copy to: %w", err)
		}
		for _, id := range ids {
			delete(there, id)
		}
		c.same = map[string]int{}
		for _, h := range there {
			c.same[h]++
		}
	}
	if !c.dryRun {
		if err := c.copyProjects(ctx); err != nil {
			return fmt.Errorf("copy projects: %w", err)
		}
	}
	for len(ids) > 0 {
		n := min(copyItems, len(ids))
		if err := c.copyBatch(ctx, ids[:n]); err != nil {
			return fmt.Errorf("copy to-dos: %w", err)
		}
		ids = ids[n:]
	}
	c.res.Projects = len(c.used)
	return c.copyLinks(ctx)
}

// copyLinks copies the links of the copied items, as far as the item at the
// other end is in the destination too.
func (c *copier) copyLinks(ctx context.Context) error {
	if c.dryRun || len(c.fresh) == 0 {
		return nil
	}
	err := c.each(ctx, `
		WITH f AS (`+idList+` AS id)
		SELECT row_to_json(t)::text FROM todo_for_ai.links t
		WHERE from_id IN (SELECT id FROM f) OR to_id IN (SELECT id FROM f)
		ORDER BY created_at, from_id, to_id`, c.fresh,
		func(rows []jsonRow) error {
			_, err := c.to.ExecContext(ctx, `
				INSERT INTO todo_for_ai.links
				SELECT r.* FROM json_populate_recordset(NULL::todo_for_ai.links, ?::json) r
				WHERE EXISTS (SELECT 1 FROM todo_for_ai.items WHERE id = r.from_id)
				  AND EXISTS (SELECT 1 FROM todo_for_ai.items WHERE id = r.to_id)
				ON CONFLICT DO NOTHING`, toJSON(rows))
			return err
		})
	if err != nil {
		return fmt.Errorf("copy links: %w", err)
	}
	return nil
}

// copyProjects makes sure every project of the source has one in the
// destination: the one with the same git remote, else the same id, else new.
func (c *copier) copyProjects(ctx context.Context) error {
	c.projects = map[string]string{}
	rows, err := c.from.QueryContext(ctx, `SELECT id, name, COALESCE(git_remote, ''), created_at FROM todo_for_ai.projects ORDER BY created_at, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var all []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.GitRemote, &p.CreatedAt); err != nil {
			return err
		}
		all = append(all, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range all {
		var remote any
		if p.GitRemote != "" {
			remote = p.GitRemote
		}
		if _, err := c.to.ExecContext(ctx, `
			INSERT INTO todo_for_ai.projects (id, name, git_remote, created_at) VALUES (?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, p.ID, p.Name, remote, dbTime(p.CreatedAt)); err != nil {
			return err
		}
		var id string
		if err := c.to.QueryRowContext(ctx, `
			SELECT id FROM todo_for_ai.projects WHERE git_remote = ? OR id = ?
			ORDER BY (git_remote IS NOT DISTINCT FROM ?) DESC LIMIT 1`, remote, p.ID, remote).Scan(&id); err != nil {
			return err
		}
		c.projects[p.ID] = id
	}
	return nil
}

func (c *copier) copyBatch(ctx context.Context, ids []string) error {
	var have []string
	var err error
	if c.to != nil {
		if have, err = stringsOf(ctx, c.to, `SELECT id FROM todo_for_ai.items WHERE id IN (`+idList+`)`, toJSON(ids)); err != nil {
			return err
		}
	}
	existing := map[string]bool{}
	for _, id := range have {
		existing[id] = true
	}
	var missing []string
	for _, id := range ids {
		if !existing[id] {
			missing = append(missing, id)
		}
	}
	if len(c.same) > 0 && len(missing) > 0 {
		here, err := contentsOf(ctx, c.from, missing)
		if err != nil {
			return err
		}
		missing = slices.DeleteFunc(missing, func(id string) bool {
			h := here[id]
			if c.same[h] == 0 {
				return false
			}
			c.same[h]--
			return true
		})
	}
	c.res.Skipped += len(ids) - len(missing)
	if len(missing) == 0 {
		return nil
	}

	added := map[string]bool{}
	err = c.each(ctx, `SELECT row_to_json(t)::text FROM todo_for_ai.items t WHERE id IN (`+idList+`) ORDER BY created_at, id`, missing,
		func(rows []jsonRow) error {
			projectOf := map[string]string{}
			for _, r := range rows {
				var id string
				var project *string
				if err := errors.Join(json.Unmarshal(r["id"], &id), json.Unmarshal(r["project_id"], &project)); err != nil {
					return err
				}
				if project == nil {
					continue
				}
				projectOf[id] = *project
				if c.dryRun {
					continue
				}
				r["project_id"] = json.RawMessage(toJSON(c.projects[*project]))
			}
			if c.dryRun {
				c.res.Items += len(rows)
				for _, p := range projectOf {
					c.used[p] = true
				}
				return nil
			}
			// Another device may be adding the same item right now.
			got, err := stringsOf(ctx, c.to, `
				INSERT INTO todo_for_ai.items
				SELECT * FROM json_populate_recordset(NULL::todo_for_ai.items, ?::json)
				ON CONFLICT (id) DO NOTHING RETURNING id`, toJSON(rows))
			if err != nil {
				return err
			}
			for _, id := range got {
				added[id] = true
				if p := projectOf[id]; p != "" {
					c.used[p] = true
				}
			}
			c.res.Items += len(got)
			c.res.Skipped += len(rows) - len(got)
			return nil
		})
	if err != nil || c.dryRun {
		return err
	}
	var fresh []string
	for _, id := range missing {
		if added[id] {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	c.fresh = append(c.fresh, fresh...)
	children := []struct{ read, write string }{
		{`SELECT row_to_json(t)::text FROM todo_for_ai.context_versions t WHERE item_id IN (` + idList + `) ORDER BY item_id, version`,
			`INSERT INTO todo_for_ai.context_versions
			 SELECT * FROM json_populate_recordset(NULL::todo_for_ai.context_versions, ?::json)`},
		// New ids, given in the order of the old ones.
		{`SELECT row_to_json(t)::text FROM todo_for_ai.progress t WHERE item_id IN (` + idList + `) ORDER BY id`,
			`INSERT INTO todo_for_ai.progress (item_id, at, author, step, note)
			 SELECT item_id, at, author, step, note
			 FROM json_populate_recordset(NULL::todo_for_ai.progress, ?::json) ORDER BY id`},
		{`SELECT row_to_json(t)::text FROM todo_for_ai.tags t WHERE item_id IN (` + idList + `) ORDER BY item_id, tag`,
			`INSERT INTO todo_for_ai.tags
			 SELECT * FROM json_populate_recordset(NULL::todo_for_ai.tags, ?::json)`},
		{`SELECT row_to_json(t)::text FROM todo_for_ai.questions t WHERE item_id IN (` + idList + `) ORDER BY asked_at, id`,
			`INSERT INTO todo_for_ai.questions
			 SELECT * FROM json_populate_recordset(NULL::todo_for_ai.questions, ?::json)
			 ON CONFLICT (id) DO NOTHING`},
	}
	for _, t := range children {
		if err := c.each(ctx, t.read, fresh, func(rows []jsonRow) error {
			_, err := c.to.ExecContext(ctx, t.write, toJSON(rows))
			return err
		}); err != nil {
			return err
		}
	}
	return c.index(ctx, fresh)
}

// index writes the search rows, like syncSearch but many at a time.
func (c *copier) index(ctx context.Context, ids []string) error {
	return c.each(ctx, indexSQL, ids, func(rows []jsonRow) error { return writeIndex(ctx, c.to, rows) })
}

// Index writes the search rows of the items in ids, which must be there.
func Index(ctx context.Context, tx store.Querier, ids []string) error {
	for part := range slices.Chunk(ids, 20) {
		// All of them first: one transaction can't read and write at once.
		texts, err := stringsOf(ctx, tx, indexSQL, toJSON(part))
		if err != nil {
			return err
		}
		rows := make([]jsonRow, len(texts))
		for i, t := range texts {
			if err := json.Unmarshal([]byte(t), &rows[i]); err != nil {
				return err
			}
		}
		if err := writeIndex(ctx, tx, rows); err != nil {
			return err
		}
	}
	return nil
}

const indexSQL = `
		SELECT json_build_object('id', i.id, 'title', i.title, 'summary', i.summary, 'notes', i.notes, 'body', COALESCE(cv.body, ''))::text
		FROM todo_for_ai.items i
		LEFT JOIN todo_for_ai.context_versions cv ON cv.item_id = i.id AND cv.version = i.context_version
		WHERE i.id IN (` + idList + `)`

func writeIndex(ctx context.Context, to querier, rows []jsonRow) error {
	type entry struct {
		ID   string `json:"id"`
		Head string `json:"head"`
		All  string `json:"everything"`
	}
	out := make([]entry, 0, len(rows))
	for _, r := range rows {
		var id, title, summary, notes, body string
		if err := errors.Join(json.Unmarshal(r["id"], &id), json.Unmarshal(r["title"], &title), json.Unmarshal(r["summary"], &summary),
			json.Unmarshal(r["notes"], &notes), json.Unmarshal(r["body"], &body)); err != nil {
			return err
		}
		out = append(out, entry{id, searchText(title, summary), searchText(title, summary, notes, body)})
	}
	_, err := to.ExecContext(ctx, `
				INSERT INTO todo_for_ai.item_search (item_id, headline, everything)
				SELECT id, to_tsvector('pg_catalog.simple', head) || to_tsvector('pg_catalog.english', head),
				       to_tsvector('pg_catalog.simple', everything) || to_tsvector('pg_catalog.english', everything)
				FROM json_to_recordset(?::json) AS r(id text, head text, everything text)
				ON CONFLICT (item_id) DO UPDATE SET headline = excluded.headline, everything = excluded.everything`, toJSON(out))
	return err
}

// each reads rows of the source as JSON and hands them on in portions.
func (c *copier) each(ctx context.Context, query string, ids []string, fn func([]jsonRow) error) error {
	rows, err := c.from.QueryContext(ctx, query, toJSON(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	var batch []jsonRow
	size := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := fn(batch)
		batch, size = nil, 0
		return err
	}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return err
		}
		var r jsonRow
		if err := json.Unmarshal([]byte(text), &r); err != nil {
			return err
		}
		batch = append(batch, r)
		if size += len(text); size > copyBytes {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return flush()
}

// idList turns a JSON array parameter into rows for IN.
const idList = `SELECT json_array_elements_text(?::json)`

func toJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // strings and rows that were JSON before
	return b.String()
}

func stringsOf(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

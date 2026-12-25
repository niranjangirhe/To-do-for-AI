package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// restoreArgs holds the rows of one deleted item, by table.
type restoreArgs map[string][]json.RawMessage

// Restore brings a to-do back that was deleted on another device while
// changes to it waited here. data has its rows with those changes, by table,
// as JSON (internal/replica). also runs in the same transaction.
//
// It gets its old id back, or a new one if another device brought it back
// already: then the user has both and nothing is lost.
func (s *Service) Restore(ctx context.Context, data json.RawMessage, a Author, also func(tx store.Querier) error) (*Item, error) {
	rows := restoreArgs{}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	for {
		id, err := rows.id()
		if err != nil {
			return nil, err
		}
		from, op, err := s.change(ctx, "restore", "", a, rows, func(tx querier, op *Op) ([]Event, error) {
			if also != nil {
				if err := also(tx); err != nil {
					return nil, err
				}
			}
			if err := s.restore(ctx, tx, op, id, rows); err != nil {
				return nil, err
			}
			return []Event{s.event(EventItemCreated, id, a)}, nil
		})
		var taken *ErrIDTaken
		if errors.As(err, &taken) && s.replay == nil {
			var op Op
			if op.Args, err = json.Marshal(rows); err != nil {
				return nil, err
			}
			op.Rename(taken.ID, NewIDLike(taken.ID))
			rows = restoreArgs{}
			if err := json.Unmarshal(op.Args, &rows); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		return s.getItem(ctx, from, op.Item, GetOptions{})
	}
}

func (r restoreArgs) id() (string, error) {
	var item struct {
		ID string `json:"id"`
	}
	if len(r["items"]) != 1 || json.Unmarshal(r["items"][0], &item) != nil || item.ID == "" {
		return "", invalid("", "there is nothing to restore")
	}
	return item.ID, nil
}

func (s *Service) restore(ctx context.Context, tx querier, op *Op, id string, rows restoreArgs) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.items WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return &ErrIDTaken{id}
	}
	for _, raw := range rows["questions"] {
		var q struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &q); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.questions WHERE id = ?`, q.ID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return &ErrIDTaken{q.ID}
		}
	}
	op.Item = id
	if !op.replay {
		op.New = []string{id}
	}

	// Its project: the one with the same git remote, or else the same id, or
	// a new one.
	var project *string
	for _, raw := range rows["projects"] {
		var p Project
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO todo_for_ai.projects SELECT * FROM json_populate_record(NULL::todo_for_ai.projects, ?::json)
			ON CONFLICT DO NOTHING`, string(raw)); err != nil {
			return err
		}
		var found string
		if err := tx.QueryRowContext(ctx, `
			SELECT id FROM todo_for_ai.projects WHERE git_remote = NULLIF(?, '') OR id = ?
			ORDER BY (git_remote IS NOT DISTINCT FROM NULLIF(?, '')) DESC LIMIT 1`, p.GitRemote, p.ID, p.GitRemote).Scan(&found); err != nil {
			return err
		}
		project = &found
		op.addKey(found)
	}

	list := func(table string) string { return toJSON(append([]json.RawMessage{}, rows[table]...)) } // [] rather than null
	for _, step := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO todo_for_ai.items SELECT * FROM json_populate_recordset(NULL::todo_for_ai.items, ?::json)`, []any{list("items")}},
		{`UPDATE todo_for_ai.items SET project_id = ?, updated_at = GREATEST(updated_at, ?) WHERE id = ?`, []any{project, dbTime(op.At), id}},
		{`INSERT INTO todo_for_ai.context_versions SELECT * FROM json_populate_recordset(NULL::todo_for_ai.context_versions, ?::json)`, []any{list("context_versions")}},
		// New ids, given in the order of the old ones.
		{`INSERT INTO todo_for_ai.progress (item_id, at, author, step, note)
		  SELECT item_id, at, author, step, note FROM json_populate_recordset(NULL::todo_for_ai.progress, ?::json) ORDER BY id`, []any{list("progress")}},
		{`INSERT INTO todo_for_ai.tags SELECT * FROM json_populate_recordset(NULL::todo_for_ai.tags, ?::json)`, []any{list("tags")}},
		{`INSERT INTO todo_for_ai.questions SELECT * FROM json_populate_recordset(NULL::todo_for_ai.questions, ?::json)`, []any{list("questions")}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return fmt.Errorf("restore the to-do: %w", err)
		}
	}
	for _, raw := range rows["links"] {
		if err := restoreLink(ctx, tx, op, id, raw); err != nil {
			return err
		}
	}
	if err := Index(ctx, tx, []string{id}); err != nil {
		return err
	}
	return s.noteSynced(ctx, tx, id, op, "Restored after it was deleted on another device")
}

// restoreLink links a restored item as it was, unless the other one is gone,
// has another parent by now, or it would go in a circle.
func restoreLink(ctx context.Context, tx querier, op *Op, id string, raw json.RawMessage) error {
	var l struct {
		From string    `json:"from_id"`
		To   string    `json:"to_id"`
		Type string    `json:"type"`
		By   Author    `json:"created_by"`
		At   time.Time `json:"created_at"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return err
	}
	in := LinkInput{ID: l.To, Relation: LinkRelation(l.Type)}
	if l.To == id {
		in.ID = l.From
		switch l.Type {
		case "parent":
			in.Relation = RelChild
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.links WHERE from_id = ? AND type = 'parent'`, l.From).Scan(&n); err != nil || n > 0 {
				return err
			}
		case "after":
			in.Relation = RelBefore
		}
	}
	other, err := addLink(ctx, tx, id, in, l.By, l.At)
	if err != nil {
		if refused(err) {
			return nil
		}
		return err
	}
	op.addKey(other)
	return nil
}

// Describe says in words what a change was, for one that couldn't be made
// online. text is what was written with it, if anything.
func (op *Op) Describe() (what, text string) {
	args := func(v any) { _ = json.Unmarshal(op.Args, v) }
	switch op.Do {
	case "create":
		var in CreateInput
		args(&in)
		return "Created “" + in.Title + "”", in.Summary
	case "update":
		return op.describeUpdate()
	case "context":
		var in contextArgs
		args(&in)
		if in.Mode == ContextReplace {
			return "Rewrote the notes for the agent", in.Body
		}
		return "Added to the notes for the agent", in.Body
	case "progress":
		var in progressArgs
		args(&in)
		return "Added progress: " + in.Step, in.Note
	case "pull":
		return "Started it", ""
	case "complete":
		var in progressArgs
		args(&in)
		return "Marked it as done", in.Note
	case "convert":
		var to Kind
		args(&to)
		if to == KindHandoff {
			return "Turned it into a handoff", ""
		}
		return "Turned it into a to-do", ""
	case "delete":
		return "Deleted it", ""
	case "ask":
		args(&text)
		return "Asked a question", text
	case "answer":
		args(&text)
		return "Answered a question", text
	case "withdraw":
		return "Withdrew a question", ""
	case "restore":
		return "Restored it", ""
	case "project":
		var in projectArgs
		args(&in)
		return "Added the project “" + in.Name + "”", ""
	}
	return "Changed it", ""
}

func (op *Op) describeUpdate() (what, text string) {
	var in UpdateInput
	_ = json.Unmarshal(op.Args, &in)
	var parts, lines []string
	field := func(name string, v *string) {
		if v != nil {
			parts = append(parts, name)
			lines = append(lines, *v)
		}
	}
	field("title", in.Title)
	field("summary", in.Summary)
	field("notes", in.Notes)
	if in.Status != nil {
		parts = append(parts, "status")
	}
	if in.Priority != nil {
		parts = append(parts, "priority")
	}
	if in.Tags != nil {
		parts = append(parts, "tags")
	}
	if in.For != nil {
		parts = append(parts, "recipient")
	}
	if in.ProjectID != nil || in.Repo != nil {
		parts = append(parts, "project")
	}
	if len(in.Link)+len(in.Unlink) > 0 {
		parts = append(parts, "links")
	}
	switch n := len(parts); n {
	case 0:
		return "Changed it", ""
	case 1:
		what = parts[0]
	default:
		what = strings.Join(parts[:n-1], ", ") + " and " + parts[n-1]
	}
	lines = slices.DeleteFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "" })
	return "Changed the " + what, strings.Join(lines, "\n\n")
}

// SyncChanged tells the live views that the state of the exchange with the
// online list changed (internal/replica).
func (s *Service) SyncChanged() { s.publish(s.event(EventSyncChanged, "", Author{})) }

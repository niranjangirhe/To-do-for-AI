package core

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ContextMode says how UpdateContext combines new text with the old.
type ContextMode string

const (
	ContextReplace ContextMode = "replace"
	ContextAppend  ContextMode = "append"
)

// UpdateContext saves a new version of the item's context. Every version is
// kept. Append adds to the end, which is cheaper for agents than rewriting.
// summary, if non-nil, updates the summary in the same write.
func (s *Service) UpdateContext(ctx context.Context, id, body string, mode ContextMode, summary *string, a Author) (*Item, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	if mode == "" {
		mode = ContextReplace
	}
	if mode != ContextReplace && mode != ContextAppend {
		return nil, invalid("mode", "must be \"replace\" or \"append\"")
	}
	if mode == ContextAppend && strings.TrimSpace(body) == "" {
		return nil, invalid("context", "nothing to append")
	}
	var answers []Question
	from, _, err := s.changeItem(ctx, "context", id, a, contextArgs{body, mode, summary}, func(tx querier, op *Op) error {
		cur, err := s.getItem(ctx, tx, id, GetOptions{Context: true, lock: true})
		if err != nil {
			return err
		}
		op.meets(cur)
		if answers, err = newAnswers(ctx, tx, cur.ID, a, op); err != nil {
			return err
		}
		next := body
		if !op.replay {
			op.Base = hashOf(*cur.Context)
		}
		if mode == ContextAppend && *cur.Context != "" {
			next = strings.TrimRight(*cur.Context, "\n") + "\n\n" + body
		}
		if err := checkLen("context", next, MaxContextLen); err != nil {
			return invalid("context", "would be %d characters; the limit is %d. Trim older parts with mode \"replace\"", len([]rune(next)), MaxContextLen)
		}
		newSummary := cur.Summary
		if summary != nil {
			newSummary = strings.TrimSpace(*summary)
			if err := checkLen("summary", newSummary, MaxSummaryLen); err != nil {
				return err
			}
		}
		if a.Type == AuthorAgent && newSummary == "" && !op.replay {
			return invalid("summary", "this item has no summary; pass a 1–3 sentence summary along with the context")
		}
		if next == *cur.Context && newSummary == cur.Summary {
			return nil // nothing changed; don't create an empty version
		}

		now := op.At
		ver := cur.ContextVersion
		if next != *cur.Context {
			ver++
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO todo_for_ai.context_versions (item_id, version, body, author, created_at) VALUES (?, ?, ?, ?::jsonb, ?)`,
				cur.ID, ver, next, authorJSON(a), dbTime(now)); err != nil {
				return err
			}
			if op.replay && mode == ContextReplace && hashOf(*cur.Context) != op.Base {
				if err := s.noteSynced(ctx, tx, cur.ID, op, fmt.Sprintf("The context was changed on two devices. This version %d is the current one; the other one is version %d.", ver, cur.ContextVersion)); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todo_for_ai.items SET context_version = ?, summary = ?, updated_at = ?, updated_by = ?::jsonb WHERE id = ?`,
			ver, newSummary, dbTime(op.stamp(cur)), authorJSON(a), cur.ID); err != nil {
			return err
		}
		return syncSearch(ctx, tx, cur.ID)
	})
	if err != nil {
		return nil, err
	}
	it, err := s.getItem(ctx, from, id, GetOptions{})
	if err != nil {
		return nil, err
	}
	it.NewAnswers = answers
	return it, nil
}

// ContextVersionInfo describes one saved version without its body.
type ContextVersionInfo struct {
	Version   int       `json:"version"`
	Author    Author    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	Chars     int       `json:"chars"`
}

// ContextVersions lists every saved version of an item's context, oldest first.
func (s *Service) ContextVersions(ctx context.Context, id string) ([]ContextVersionInfo, error) {
	if _, err := s.Get(ctx, id, GetOptions{}); err != nil {
		return nil, err
	}
	rows, err := s.reader().QueryContext(ctx,
		`SELECT version, author, created_at, length(body) FROM todo_for_ai.context_versions WHERE item_id = ? ORDER BY version`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContextVersionInfo{}
	for rows.Next() {
		var v ContextVersionInfo
		var author string
		if err := rows.Scan(&v.Version, &author, &v.CreatedAt, &v.Chars); err != nil {
			return nil, err
		}
		v.Author, v.CreatedAt = parseAuthor(author), v.CreatedAt.UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}

// ContextAt returns the body of one saved version.
func (s *Service) ContextAt(ctx context.Context, id string, version int) (string, error) {
	var body string
	err := s.reader().QueryRowContext(ctx,
		`SELECT body FROM todo_for_ai.context_versions WHERE item_id = ? AND version = ?`, id, version).Scan(&body)
	if isNoRows(err) {
		return "", notFound("context version", fmt.Sprintf("%s v%d", id, version))
	}
	return body, err
}

// AddProgress appends a step to the item's timeline. Progress is never rewritten.
func (s *Service) AddProgress(ctx context.Context, id, step, note string, a Author) (*Item, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	step = strings.TrimSpace(step)
	if step == "" {
		return nil, invalid("step", "is required: a short name for what happened, e.g. \"investigated\" or \"tests passing\"")
	}
	if err := checkLen("step", step, MaxStepLen); err != nil {
		return nil, err
	}
	if err := checkLen("note", note, MaxNoteLen); err != nil {
		return nil, err
	}
	var answers []Question
	from, _, err := s.changeItem(ctx, "progress", id, a, progressArgs{step, note}, func(tx querier, op *Op) error {
		cur, err := s.getItem(ctx, tx, id, GetOptions{lock: true})
		if err != nil {
			return err
		}
		op.meets(cur)
		if answers, err = newAnswers(ctx, tx, cur.ID, a, op); err != nil {
			return err
		}
		now := op.At
		if err := s.addProgressTx(ctx, tx, cur.ID, now, a, step, strings.TrimSpace(note)); err != nil {
			return err
		}
		return touch(ctx, tx, cur.ID, op.stamp(cur), a)
	})
	if err != nil {
		return nil, err
	}
	it, err := s.getItem(ctx, from, id, GetOptions{Progress: true})
	if err != nil {
		return nil, err
	}
	it.NewAnswers = answers
	return it, nil
}

// PullResult is the item, fully loaded, and a ready-to-use brief.
type PullResult struct {
	Item  *Item  `json:"item"`
	Brief string `json:"brief"`
}

// pullWait is how long Pull waits for the newest state of the online list.
const pullWait = 1500 * time.Millisecond

// Pull is "let's work on this now". It moves a to-do to in_progress or a
// handoff to picked_up, logs who pulled it, and returns a brief.
func (s *Service) Pull(ctx context.Context, id string, a Author) (*PullResult, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	if s.copy != nil && a.Type == AuthorAgent {
		// So that two devices rarely start the same work.
		wait, cancel := context.WithTimeout(ctx, pullWait)
		defer cancel()
		if changed, err := s.copy.CatchUp(wait); err == nil {
			s.publishAll(nil, changed)
		}
	}
	from, _, err := s.changeItem(ctx, "pull", id, a, nil, func(tx querier, op *Op) error {
		cur, err := s.getItem(ctx, tx, id, GetOptions{lock: true})
		if err != nil {
			return err
		}
		op.meets(cur)
		if cur.Status.Closed() && op.replay {
			return s.noteSynced(ctx, tx, cur.ID, op, fmt.Sprintf("Started on another device while this was already %s. It stays %s.", cur.Status, cur.Status))
		}
		if cur.Status.Closed() {
			return invalid("status", "item is %s. To work on it again, set its status to open with update_item first", cur.Status)
		}
		now := op.At
		target, step := StatusInProgress, "pulled"
		if cur.Kind == KindHandoff {
			target, step = StatusPickedUp, "picked up"
		}
		note := ""
		if cur.Status == target {
			note = "was already " + string(target)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todo_for_ai.items SET status = ?, updated_at = ?, updated_by = ?::jsonb WHERE id = ?`,
			target, dbTime(op.stamp(cur)), authorJSON(a), cur.ID); err != nil {
			return err
		}
		return s.addProgressTx(ctx, tx, cur.ID, now, a, step, note)
	})
	if err != nil {
		return nil, err
	}
	item, err := s.getItem(ctx, from, id, GetOptions{Context: true, Progress: true})
	if err != nil {
		return nil, err
	}
	return &PullResult{Item: item, Brief: Brief(item)}, nil
}

// Complete marks an item done. The final note is required: what was done
// and where (commit, PR, files), so the next reader knows the outcome.
func (s *Service) Complete(ctx context.Context, id, note string, a Author) (*Item, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, invalid("note", "a final note is required: what was done and where (commit, PR, files)")
	}
	if err := checkLen("note", note, MaxNoteLen); err != nil {
		return nil, err
	}
	from, _, err := s.changeItem(ctx, "complete", id, a, progressArgs{Note: note}, func(tx querier, op *Op) error {
		cur, err := s.getItem(ctx, tx, id, GetOptions{lock: true})
		if err != nil {
			return err
		}
		op.meets(cur)
		if cur.Status == StatusDone && op.replay {
			return s.noteSynced(ctx, tx, cur.ID, op, "Also finished on another device: "+note)
		}
		if cur.Status == StatusDone {
			return invalid("status", "item is already done")
		}
		now := op.At
		if _, err := tx.ExecContext(ctx,
			`UPDATE todo_for_ai.items SET status = 'done', completed_at = ?, updated_at = ?, updated_by = ?::jsonb WHERE id = ?`,
			dbTime(now), dbTime(op.stamp(cur)), authorJSON(a), cur.ID); err != nil {
			return err
		}
		if err := closeQuestions(ctx, tx, cur.ID, now); err != nil {
			return err
		}
		return s.addProgressTx(ctx, tx, cur.ID, now, a, "done", note)
	})
	if err != nil {
		return nil, err
	}
	return s.getItem(ctx, from, id, GetOptions{Progress: true})
}

// Convert turns a to-do into a handoff or back, mapping the status.
func (s *Service) Convert(ctx context.Context, id string, to Kind, a Author) (*Item, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	if to != KindTodo && to != KindHandoff {
		return nil, invalid("kind", "must be \"todo\" or \"handoff\"")
	}
	from, _, err := s.changeItem(ctx, "convert", id, a, to, func(tx querier, op *Op) error {
		cur, err := s.getItem(ctx, tx, id, GetOptions{lock: true})
		if err != nil {
			return err
		}
		op.meets(cur)
		if cur.Kind == to && op.replay {
			return nil // on both devices
		}
		if cur.Kind == to {
			return invalid("kind", "item is already a %s", to)
		}
		st := cur.Status
		switch {
		case to == KindHandoff && (st == StatusInProgress || st == StatusBlocked):
			st = StatusOpen // waiting for someone to pick it up
		case to == KindTodo && st == StatusPickedUp:
			st = StatusInProgress
		}
		now := op.At
		if _, err := tx.ExecContext(ctx,
			`UPDATE todo_for_ai.items SET kind = ?, status = ?, updated_at = ?, updated_by = ?::jsonb WHERE id = ?`,
			to, st, dbTime(op.stamp(cur)), authorJSON(a), cur.ID); err != nil {
			return err
		}
		return s.addProgressTx(ctx, tx, cur.ID, now, a, "converted", string(cur.Kind)+" → "+string(to))
	})
	if err != nil {
		return nil, err
	}
	return s.getItem(ctx, from, id, GetOptions{})
}

// Brief renders an item as Markdown an agent can start working from.
// Most useful parts first: what it is, the context, then the history.
func Brief(it *Item) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", it.Title)
	meta := []string{it.ID, string(it.Kind), string(it.Status)}
	if it.Priority != PriorityNormal {
		meta = append(meta, string(it.Priority)+" priority")
	}
	if it.Project != nil {
		meta = append(meta, "project: "+it.Project.Name)
	}
	if len(it.Tags) > 0 {
		meta = append(meta, "tags: "+strings.Join(it.Tags, ", "))
	}
	fmt.Fprintf(&b, "%s\n\n", strings.Join(meta, " · "))
	if it.Kind == KindHandoff {
		fmt.Fprintf(&b, "Handed off by %s", it.CreatedBy.Name)
		if it.For != "" {
			fmt.Fprintf(&b, " for %s", it.For)
		}
		b.WriteString(".\n\n")
	}
	if it.Summary != "" {
		fmt.Fprintf(&b, "**Summary:** %s\n\n", it.Summary)
	}
	if strings.TrimSpace(it.Notes) != "" {
		fmt.Fprintf(&b, "**Notes:** %s\n\n", strings.TrimSpace(it.Notes))
	}
	if it.Context != nil && strings.TrimSpace(*it.Context) != "" {
		fmt.Fprintf(&b, "## Context (v%d)\n\n%s\n\n", it.ContextVersion, strings.TrimSpace(*it.Context))
	}
	WriteLinks(&b, it.Links)
	WriteQuestions(&b, it.Questions)
	if len(it.Progress) > 0 {
		b.WriteString("## Progress\n\n")
		for _, p := range it.Progress {
			fmt.Fprintf(&b, "- %s · %s · %s", p.At.Format("2006-01-02 15:04"), p.Author.Name, p.Step)
			if p.Note != "" {
				fmt.Fprintf(&b, ": %s", p.Note)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("## When you work on this\n\n" +
		"- Something missing? Look in the linked items and the answered questions first. If the decision is the user's, use ask_question.\n" +
		"- Record steps with add_progress as you go.\n" +
		"- If you learn something the next agent needs, update the context (mode \"append\").\n" +
		"- When finished, call complete_item with a final note: what was done and where (commit, PR, files).\n")
	return b.String()
}

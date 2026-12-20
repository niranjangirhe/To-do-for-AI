package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// Service is the entry point for every operation.
type Service struct {
	db  *store.DB
	now func() time.Time
	ls  listeners
}

// New returns a Service backed by db.
func New(db *store.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ---------- validation helpers ----------

func validateAuthor(a Author) error {
	if a.Type != AuthorHuman && a.Type != AuthorAgent {
		return invalid("author.type", "must be %q or %q", AuthorHuman, AuthorAgent)
	}
	if strings.TrimSpace(a.Name) == "" {
		return invalid("author.name", "is required (e.g. \"claude-code\", \"codex\", or the person's name)")
	}
	return nil
}

func authorJSON(a Author) string {
	b, _ := json.Marshal(a)
	return string(b)
}

func parseAuthor(s string) Author {
	var a Author
	_ = json.Unmarshal([]byte(s), &a)
	return a
}

func checkLen(field, v string, max int) error {
	if n := len([]rune(v)); n > max {
		return invalid(field, "is %d characters; the limit is %d. Shorten it and retry", n, max)
	}
	return nil
}

func validStatus(k Kind, s Status) error {
	if slices.Contains(statusesByKind[k], s) {
		return nil
	}
	names := make([]string, 0, len(statusesByKind[k]))
	for _, st := range statusesByKind[k] {
		names = append(names, string(st))
	}
	return invalid("status", "%q is not valid for a %s; use one of: %s", s, k, strings.Join(names, ", "))
}

func validPriority(p Priority) error {
	switch p {
	case PriorityLow, PriorityNormal, PriorityHigh:
		return nil
	}
	return invalid("priority", "must be low, normal, or high")
}

func normalizeTags(tags []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if err := checkLen("tags", t, MaxTagLen); err != nil {
			return nil, err
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) > MaxTags {
		return nil, invalid("tags", "at most %d tags", MaxTags)
	}
	slices.Sort(out)
	return out, nil
}

// ---------- shared write helpers ----------

func (s *Service) addProgressTx(ctx context.Context, q querier, itemID string, at time.Time, a Author, step, note string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO progress (item_id, at, author, step, note) VALUES (?, ?, ?, ?, ?)`,
		itemID, formatTime(at), authorJSON(a), step, note)
	return err
}

func touch(ctx context.Context, q querier, id string, at time.Time, a Author) error {
	_, err := q.ExecContext(ctx, `UPDATE items SET updated_at = ?, updated_by = ? WHERE id = ?`,
		formatTime(at), authorJSON(a), id)
	return err
}

// syncFTS rewrites the search row for one item from its current state.
func syncFTS(ctx context.Context, q querier, id string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM items_fts WHERE item_id = ?`, id); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `
		INSERT INTO items_fts (item_id, title, notes, summary, context)
		SELECT i.id, i.title, i.notes, i.summary,
		       COALESCE((SELECT body FROM context_versions cv
		                 WHERE cv.item_id = i.id AND cv.version = i.context_version), '')
		FROM items i WHERE i.id = ?`, id)
	return err
}

func setTags(ctx context.Context, q querier, id string, tags []string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM tags WHERE item_id = ?`, id); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := q.ExecContext(ctx, `INSERT INTO tags (item_id, tag) VALUES (?, ?)`, id, t); err != nil {
			return err
		}
	}
	return nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

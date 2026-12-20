package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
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

// SessionHeader and SessionNameHeader say which chat of an agent made a
// request (its session/thread ID and its title), so chats can be told apart.
// The bridge sets them from the agent's environment. Values are
// percent-encoded, since titles may hold any characters.
const (
	SessionHeader     = "X-Todo-Session"
	SessionNameHeader = "X-Todo-Session-Name"
)

// SessionFromHeader reads and cleans the chat ID and name from headers.
func SessionFromHeader(h http.Header) (id, name string) {
	dec := func(v string) string {
		if d, err := url.PathUnescape(v); err == nil {
			return d
		}
		return v
	}
	return CleanSession(dec(h.Get(SessionHeader)), dec(h.Get(SessionNameHeader)))
}

// CleanSession tidies the chat ID and name an agent reported: trimmed, one
// line, no control characters, within the limits.
func CleanSession(id, name string) (string, string) {
	return cleanLine(id, MaxSessionIDLen), cleanLine(name, MaxSessionNameLen)
}

func cleanLine(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}

// sessionMatch is a SQL condition that a JSON author column was written by
// the chat given as id, or whose name contains the given text (any case).
// It takes the value twice: append sessionArgs(v).
func sessionMatch(col string) string {
	return "(json_extract(" + col + ", '$.session_id') = ? OR " +
		"instr(lower(COALESCE(json_extract(" + col + ", '$.session_name'), '')), lower(?)) > 0)"
}

func sessionArgs(v string) []any {
	v = strings.TrimSpace(v)
	return []any{v, v}
}

func authorJSON(a Author) string {
	a.SessionID, a.SessionName = CleanSession(a.SessionID, a.SessionName)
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

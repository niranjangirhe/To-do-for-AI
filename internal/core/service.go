package core

import (
	"context"
	"crypto/rand"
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
	db   *store.DB // where the list is
	copy Copy      // a copy of it on this computer; may be nil

	now func() time.Time
	ls  listeners

	replay *replaying // set only in the Service that Replay makes

	origin string // names this server to the others; empty without Sync
}

// New returns a Service backed by db.
func New(db *store.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// Copy is a copy of an online list on this computer. Neither reading from
// it nor saving to it takes a connection: changes wait in a queue until they
// can be made online too.
type Copy interface {
	// Reader is the copy, or nil while it isn't complete yet. As somebody
	// reads, the copy also looks for changes if it hasn't for a while.
	Reader() store.Querier
	// Save runs fn in a transaction of the copy and puts the change that it
	// returns in the queue. It fails with ErrCopyNotComplete, before running
	// fn, while the copy isn't complete.
	Save(ctx context.Context, fn func(tx store.Querier) (*Op, error)) error
	// CatchUp waits until the copy has everything that was saved online
	// before the call, and returns the ids of what is new in it. It fails at
	// once, with ErrCopyNotComplete, while the copy isn't complete.
	CatchUp(ctx context.Context) (changed []string, err error)
	// Sent waits until a change from the queue is online. It returns false
	// if it isn't before ctx ends.
	Sent(ctx context.Context, op string) bool
	// Use sets who is told of changes that no CatchUp returned, and what
	// makes a change in the online list, in a transaction there.
	Use(changed func(), send func(ctx context.Context, tx store.Querier, op *Op) error)
}

// ErrCopyNotComplete means the list wasn't fetched for the first time yet.
var ErrCopyNotComplete = errors.New("the copy of the online list isn't complete yet")

// NewWithCopy is New for an online list with a copy on this computer.
func NewWithCopy(online *store.DB, c Copy) *Service {
	s := New(online)
	s.copy, s.origin = c, rand.Text()
	c.Use(func() { s.publish(s.event(EventListChanged, "", Author{})) }, s.send)
	return s
}

// reader is where to read the list.
func (s *Service) reader() querier {
	if s.copy != nil {
		if r := s.copy.Reader(); r != nil {
			return r
		}
	}
	return s.db.Reader()
}

// querier runs SQL, inside or outside a transaction.
type querier = store.Querier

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
	return "(" + col + "->>'session_id' = ? OR " +
		"strpos(lower(COALESCE(" + col + "->>'session_name', '')), lower(?)) > 0)"
}

func sessionArgs(v string) []any {
	v = strings.TrimSpace(v)
	return []any{v, v}
}

func authorJSON(a Author) string {
	a.SessionID, a.SessionName = CleanSession(a.SessionID, a.SessionName)
	a.Name = strings.ReplaceAll(a.Name, "\x00", "") // jsonb refuses it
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
		`INSERT INTO todo_for_ai.progress (item_id, at, author, step, note) VALUES (?, ?, ?::jsonb, ?, ?)`,
		itemID, dbTime(at), authorJSON(a), step, note)
	return err
}

func touch(ctx context.Context, q querier, id string, at time.Time, a Author) error {
	_, err := q.ExecContext(ctx, `UPDATE todo_for_ai.items SET updated_at = ?, updated_by = ?::jsonb WHERE id = ?`,
		dbTime(at), authorJSON(a), id)
	return err
}

func setTags(ctx context.Context, q querier, id string, tags []string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM todo_for_ai.tags WHERE item_id = ?`, id); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := q.ExecContext(ctx, `INSERT INTO todo_for_ai.tags (item_id, tag) VALUES (?, ?)`, id, t); err != nil {
			return err
		}
	}
	return nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

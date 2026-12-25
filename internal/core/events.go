package core

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"time"
)

// EventType says what changed.
type EventType string

const (
	EventItemCreated    EventType = "item.created"
	EventItemUpdated    EventType = "item.updated"
	EventItemDeleted    EventType = "item.deleted"
	EventProjectCreated EventType = "project.created"
	// Questions for the user. ItemID and QuestionID are both set.
	EventQuestionAsked    EventType = "question.asked"
	EventQuestionAnswered EventType = "question.answered"
	EventQuestionClosed   EventType = "question.closed" // withdrawn
	// EventListChanged: anything may have changed, such as after a copy or
	// while the connection to the other devices was down.
	EventListChanged EventType = "list.changed"
	// EventSyncChanged: not the list, but how the exchange with the online
	// one is going. See GET /api/v1/sync.
	EventSyncChanged EventType = "sync.changed"
)

// Event is published after every committed write, also one by another device
// on the same online database (see Sync), so live views can refresh.
// It says what changed, not the new data: listeners fetch what they need.
type Event struct {
	Type       EventType `json:"type"`
	ItemID     string    `json:"item_id,omitempty"`
	QuestionID string    `json:"question_id,omitempty"`
	Author     Author    `json:"author"`
	At         time.Time `json:"at"`
}

type listeners struct {
	mu   sync.RWMutex
	next int
	fns  map[int]func(Event)
}

// OnChange registers fn to be called after every committed write. fn must
// not block (hand off to a channel). The returned func unregisters it.
func (s *Service) OnChange(fn func(Event)) (unsubscribe func()) {
	s.ls.mu.Lock()
	defer s.ls.mu.Unlock()
	if s.ls.fns == nil {
		s.ls.fns = map[int]func(Event){}
	}
	id := s.ls.next
	s.ls.next++
	s.ls.fns[id] = fn
	return func() {
		s.ls.mu.Lock()
		delete(s.ls.fns, id)
		s.ls.mu.Unlock()
	}
}

func (s *Service) event(t EventType, itemID string, a Author) Event {
	return Event{Type: t, ItemID: strings.TrimSpace(itemID), Author: a, At: s.now().UTC()}
}

func (s *Service) publish(e Event) {
	s.ls.mu.RLock()
	defer s.ls.mu.RUnlock()
	for _, fn := range s.ls.fns {
		fn(e)
	}
}

// ActivityEntry is one thing that happened to an item: a progress step
// (created, status change, pulled, agent steps, done) or a context edit.
type ActivityEntry struct {
	At        time.Time `json:"at"`
	Author    Author    `json:"author"`
	ItemID    string    `json:"item_id"`
	ItemTitle string    `json:"item_title"`
	ItemKind  Kind      `json:"item_kind"`
	Type      string    `json:"type"` // "progress" or "context"
	Step      string    `json:"step,omitempty"`
	Note      string    `json:"note,omitempty"`
	Version   int       `json:"version,omitempty"` // context version
}

// ActivityFilter narrows the feed.
type ActivityFilter struct {
	ItemID    string
	ProjectID string
	Session   string    // chat ID, or part of a chat name
	Before    time.Time // only entries strictly older (for paging)
	Limit     int
}

// Activity returns recent activity across items, newest first.
func (s *Service) Activity(ctx context.Context, f ActivityFilter) ([]ActivityEntry, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	// The first version of the context is part of creating the item, which has
	// a step of its own, unless it was written later.
	where := []string{"(a.version <> 1 OR a.at <> i.created_at)"}
	args := []any{}
	if f.ItemID != "" {
		where = append(where, "a.item_id = ?")
		args = append(args, f.ItemID)
	}
	if f.ProjectID != "" {
		where = append(where, "i.project_id = ?")
		args = append(args, f.ProjectID)
	}
	if v := strings.TrimSpace(f.Session); v != "" {
		where = append(where, sessionMatch("a.author"))
		args = append(args, sessionArgs(v)...)
	}
	if !f.Before.IsZero() {
		where = append(where, "a.at < ?")
		args = append(args, dbTime(f.Before))
	}
	args = append(args, limit)
	rows, err := s.reader().QueryContext(ctx, `
		SELECT a.at, a.author, a.item_id, i.title, i.kind, a.type, a.step, a.note, a.version
		FROM (
			SELECT at, author, item_id, 'progress' AS type, step, note, 0 AS version, id AS seq FROM todo_for_ai.progress
			UNION ALL
			SELECT created_at, author, item_id, 'context' AS type, '' AS step, '' AS note, version, 0::bigint FROM todo_for_ai.context_versions
		) a
		JOIN todo_for_ai.items i ON i.id = a.item_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY a.at DESC, a.seq DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActivityEntry{}
	for rows.Next() {
		var e ActivityEntry
		var author string
		var step, note sql.NullString
		if err := rows.Scan(&e.At, &author, &e.ItemID, &e.ItemTitle, &e.ItemKind, &e.Type, &step, &note, &e.Version); err != nil {
			return nil, err
		}
		e.At, e.Author = e.At.UTC(), parseAuthor(author)
		e.Step, e.Note = step.String, note.String
		out = append(out, e)
	}
	return out, rows.Err()
}

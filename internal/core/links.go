package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Links say how items belong together, so that an agent opening one branch
// of split work finds the others. They are information only: a link never
// blocks work, changes a status or enforces an order.
//
// A link is stored once and shown on both items, so the two sides can't
// disagree. Siblings are not stored: they are the items with the same parent.

// LinkRelation is what a linked item is to the item it is shown on.
type LinkRelation string

const (
	RelParent  LinkRelation = "parent"  // the other item is this one's parent
	RelChild   LinkRelation = "child"   // the other item is a child of this one
	RelSibling LinkRelation = "sibling" // same parent; never stored
	RelAfter   LinkRelation = "after"   // this item comes after the other
	RelBefore  LinkRelation = "before"  // this item comes before the other
	RelRelated LinkRelation = "related"
)

// Link is one linked item, as seen from the item it is listed on.
type Link struct {
	Relation LinkRelation `json:"relation"`
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Kind     Kind         `json:"kind"`
	Status   Status       `json:"status"`
	// OpenQuestions as in ItemSummary: with one, the item needs the user.
	OpenQuestions int `json:"open_questions,omitempty"`
	// CreatedBy and CreatedAt say who linked the two, and when. Nil for a
	// sibling: nobody links those.
	CreatedBy *Author    `json:"created_by,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
}

// LinkInput asks for a link from an item to the item ID.
type LinkInput struct {
	Relation LinkRelation `json:"relation"`
	ID       string       `json:"id"`
}

// MaxLinksPerWrite keeps one write from linking an item to everything.
const MaxLinksPerWrite = 50

// linksFor returns an item's linked items: parent, children, siblings, then
// what it comes after and before, then related ones. Finished ones too.
func linksFor(ctx context.Context, q querier, id string) ([]Link, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT x.rel, i.id, i.title, i.kind, i.status,
			(SELECT count(*) FROM todo_for_ai.questions qu WHERE qu.item_id = i.id AND qu.status = 'open'),
			x.created_by, CASE WHEN x.created_by IS NULL THEN NULL ELSE x.created_at END
		FROM (
			SELECT CASE l.type WHEN 'parent' THEN 'parent' WHEN 'after' THEN 'after' ELSE 'related' END AS rel,
			       l.to_id AS other, l.created_at, l.created_by
			FROM todo_for_ai.links l WHERE l.from_id = ?
			UNION ALL
			SELECT CASE l.type WHEN 'parent' THEN 'child' WHEN 'after' THEN 'before' ELSE 'related' END,
			       l.from_id, l.created_at, l.created_by
			FROM todo_for_ai.links l WHERE l.to_id = ?
			UNION ALL
			SELECT 'sibling', s.from_id, s.created_at, NULL::jsonb
			FROM todo_for_ai.links mine
			JOIN todo_for_ai.links s ON s.to_id = mine.to_id AND s.type = 'parent' AND s.from_id <> mine.from_id
			WHERE mine.from_id = ? AND mine.type = 'parent'
		) x
		JOIN todo_for_ai.items i ON i.id = x.other
		ORDER BY array_position(ARRAY['parent', 'child', 'sibling', 'after', 'before', 'related'], x.rel), x.created_at, i.id`,
		id, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		var by sql.NullString
		var at sql.NullTime
		if err := rows.Scan(&l.Relation, &l.ID, &l.Title, &l.Kind, &l.Status, &l.OpenQuestions, &by, &at); err != nil {
			return nil, err
		}
		if by.Valid && at.Valid {
			a, t := parseAuthor(by.String), at.Time.UTC()
			l.CreatedBy, l.CreatedAt = &a, &t
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// addLink links itemID to in.ID and returns the other item's id. Two items
// have one link: a new one replaces what was between them. An item has one
// parent: a new one replaces the old. Linking twice changes nothing.
func addLink(ctx context.Context, tx querier, itemID string, in LinkInput, a Author, at time.Time) (string, error) {
	other := strings.TrimSpace(in.ID)
	if other == "" {
		return "", invalid("links", "each link needs the id of the other item")
	}
	if other == itemID {
		return "", invalid("links", "an item can't be linked to itself")
	}
	from, to, typ := itemID, other, ""
	switch LinkRelation(strings.ToLower(strings.TrimSpace(string(in.Relation)))) {
	case RelParent:
		typ = "parent"
	case RelChild:
		from, to, typ = other, itemID, "parent"
	case RelAfter:
		typ = "after"
	case RelBefore:
		from, to, typ = other, itemID, "after"
	case RelRelated:
		typ = "related"
		if to < from {
			from, to = to, from
		}
	case RelSibling:
		return "", invalid("links", "siblings aren't linked directly: give both items the same parent")
	default:
		return "", invalid("links", "relation %q is not valid; use parent, child, after, before or related", in.Relation)
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.items WHERE id = ?`, other).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("item %q, which the link names, %w. Use list_items to find the right id", other, ErrNotFound)
	}
	var same int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM todo_for_ai.links WHERE from_id = ? AND to_id = ? AND type = ?`, from, to, typ).Scan(&same); err != nil {
		return "", err
	}
	if same > 0 {
		return other, nil
	}
	if typ == "parent" {
		// Would the child become its own ancestor?
		up := to
		for range 100 {
			var next string
			err := tx.QueryRowContext(ctx,
				`SELECT to_id FROM todo_for_ai.links WHERE from_id = ? AND type = 'parent'`, up).Scan(&next)
			if isNoRows(err) {
				break
			} else if err != nil {
				return "", err
			}
			if next == from {
				return "", invalid("links", "%s is already above %s, so it can't go below it", from, to)
			}
			up = next
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM todo_for_ai.links WHERE from_id = ? AND type = 'parent'`, from); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM todo_for_ai.links WHERE (from_id = ? AND to_id = ?) OR (from_id = ? AND to_id = ?)`,
		from, to, to, from); err != nil {
		return "", err
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO todo_for_ai.links (from_id, to_id, type, created_by, created_at) VALUES (?, ?, ?, ?::jsonb, ?)`,
		from, to, typ, authorJSON(a), dbTime(at))
	return other, err
}

// removeLink removes whatever link is between two items.
func removeLink(ctx context.Context, tx querier, itemID, other string) error {
	other = strings.TrimSpace(other)
	res, err := tx.ExecContext(ctx,
		`DELETE FROM todo_for_ai.links WHERE (from_id = ? AND to_id = ?) OR (from_id = ? AND to_id = ?)`,
		itemID, other, other, itemID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return invalid("unlink", "%s isn't linked to %s. Siblings share a parent: unlink the parent instead", itemID, other)
	}
	return nil
}

// changeLinks applies link changes to an item and returns the other items
// they touched, so that views showing those can refresh.
func (s *Service) changeLinks(ctx context.Context, tx querier, itemID string, link []LinkInput, unlink []string, op *Op) ([]string, error) {
	if len(link)+len(unlink) > MaxLinksPerWrite {
		return nil, invalid("links", "at most %d link changes at a time", MaxLinksPerWrite)
	}
	var touched []string
	for _, other := range unlink {
		if err := removeLink(ctx, tx, itemID, other); err != nil && !(op.replay && refused(err)) {
			return nil, err
		}
		touched = append(touched, strings.TrimSpace(other))
	}
	// The second would silently replace the first.
	asked := map[string]LinkRelation{}
	for _, in := range link {
		id := strings.TrimSpace(in.ID)
		if rel, twice := asked[id]; twice && rel != in.Relation && id != "" {
			return nil, invalid("links", "%s is given twice, as %q and %q, but two items have one link. Keep the one that says more; a part whose parent it is needs only \"parent\", and \"after\" is for another part it builds on", id, rel, in.Relation)
		}
		asked[id] = in.Relation
	}
	for _, in := range link {
		other, err := addLink(ctx, tx, itemID, in, op.Author, op.At)
		if op.replay && refused(err) {
			why := "it was deleted on another device"
			if !errors.Is(err, ErrNotFound) {
				why = "with the links made on another device it would go in a circle"
			}
			if err := s.noteSynced(ctx, tx, itemID, op, fmt.Sprintf("The link to %s (%s) was left out: %s.", in.ID, in.Relation, why)); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		touched = append(touched, other)
	}
	return touched, nil
}

// refused is whether err is about the change, not about the database.
func refused(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve) || errors.Is(err, ErrNotFound)
}

// linkEvents says that the items on the other side of changed links changed.
func (s *Service) linkEvents(first Event, touched []string, a Author) []Event {
	events := []Event{first}
	seen := map[string]bool{first.ItemID: true}
	for _, id := range touched {
		if !seen[id] {
			seen[id] = true
			events = append(events, s.event(EventItemUpdated, id, a))
		}
	}
	return events
}

// linkWords is how each relation reads in front of the other item.
var linkWords = map[LinkRelation]string{
	RelParent: "parent", RelChild: "child", RelSibling: "sibling (same parent)",
	RelAfter: "comes after", RelBefore: "comes before", RelRelated: "related to",
}

// WriteLinks renders an item's linked items as Markdown for an agent.
func WriteLinks(b *strings.Builder, links []Link) {
	if len(links) == 0 {
		return
	}
	b.WriteString("## Linked items\n\n")
	for _, l := range links {
		fmt.Fprintf(b, "- %s: %s · %s · %s — %s\n", linkWords[l.Relation], l.ID, l.Kind, l.Status, l.Title)
	}
	b.WriteString("\n")
}

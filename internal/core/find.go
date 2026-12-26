package core

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Match says how a search found an item. As ListFilter.Match it picks which
// of them to list.
type Match string

const (
	// For words.
	MatchBest    Match = "best"    // every word is in the title, summary or notes
	MatchContext Match = "context" // some of the words are only in the context
	MatchAll     Match = "all"     // both, best first
	// For an ID.
	MatchID       Match = "id"       // the item with that ID
	MatchLinked   Match = "linked"   // linked to it
	MatchMentions Match = "mentions" // has the ID in its text
)

var (
	wordMatches = []Match{MatchBest, MatchContext, MatchAll}
	idMatches   = []Match{MatchID, MatchLinked, MatchMentions}
)

// SearchInfo is what an app needs to offer the other matches.
type SearchInfo struct {
	// ID is set when the search was for an ID, and is that ID.
	ID string `json:"id,omitempty"`
	// Match is what the list holds. It can differ from what was asked for:
	// "best" is the item itself for an ID, and "context" when only that has any.
	Match Match `json:"match"`
	// Counts has the number of items for each match, after the filters.
	Counts map[Match]int `json:"counts"`
}

const idDigits = 6 // after "td_"

var (
	// A whole ID, also inside a start prompt or a link.
	wholeID = regexp.MustCompile(`\btd_[` + idAlphabet + `]{` + strconv.Itoa(idDigits) + `}\b`)
	// An ID that is still being typed, alone.
	typedID = regexp.MustCompile(`^td_[a-z0-9]*$`)
)

// idIn is the item ID that q asks for; "" if q is words.
func idIn(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if typedID.MatchString(q) {
		return q
	}
	return wholeID.FindString(q)
}

// found is one item that a search found.
type found struct {
	id      string
	match   Match
	level   int // lower is better
	closed  bool
	updated time.Time
}

// search finds the items for f.Query, best first. where and args are the
// filters. Without f.Match, for agents and older apps, it lists everything it
// found; info is then nil.
func search(ctx context.Context, r querier, f ListFilter, where []string, args []any) ([]found, *SearchInfo, error) {
	id := idIn(f.Query)
	var by map[Match][]found
	var err error
	if id != "" {
		if f.Match != "" {
			where, args = nil, nil // an ID is looked up everywhere
		}
		by, err = searchID(ctx, r, id, where, args)
	} else {
		by, err = searchWords(ctx, r, f, where, args)
	}
	if err != nil {
		return nil, nil, err
	}
	if f.Match == "" {
		if id != "" {
			return append(by[MatchID], by[MatchMentions]...), nil, nil
		}
		return by[MatchAll], nil, nil
	}
	kinds := wordMatches
	if id != "" {
		kinds = idMatches
	}
	info := &SearchInfo{ID: id, Match: f.Match, Counts: map[Match]int{}}
	for _, k := range kinds {
		info.Counts[k] = len(by[k])
	}
	if !slices.Contains(kinds, info.Match) {
		info.Match = kinds[0]
	}
	if info.Match == MatchBest && len(by[MatchBest]) == 0 && len(by[MatchContext]) > 0 {
		info.Match = MatchContext
	}
	return by[info.Match], info, nil
}

func searchWords(ctx context.Context, r querier, f ListFilter, where []string, args []any) (map[Match][]found, error) {
	query, qargs := matchAll(f.Query)
	where = append(slices.Clone(where), "s.everything @@ "+query)
	args = append(slices.Clone(args), qargs...)
	body := `''`
	if f.Phrase {
		body = `COALESCE((SELECT cv.body FROM todo_for_ai.context_versions cv WHERE cv.item_id = i.id AND cv.version = i.context_version), '')`
	}
	rows, err := r.QueryContext(ctx, `
		SELECT i.id, i.status, i.updated_at, i.title, i.summary, i.notes, `+body+`
		FROM todo_for_ai.items i JOIN todo_for_ai.item_search s ON s.item_id = i.id
		WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	phrase := spaced(f.Query)
	var all []found
	var titles, texts []string
	for rows.Next() {
		var h found
		var status Status
		var title, summary, notes, context string
		if err := rows.Scan(&h.id, &status, &h.updated, &title, &summary, &notes, &context); err != nil {
			return nil, err
		}
		h.closed = status.Closed()
		has := func(s string) bool { return strings.Contains(spaced(s), phrase) }
		h.match, h.level = MatchBest, 0
		switch {
		case has(title):
		case !f.Phrase:
			h.match, h.level = MatchContext, 3 // until the check below
		case has(summary) || has(notes):
			h.level = 2
		case has(context):
			h.match, h.level = MatchContext, 3
		default:
			continue // the words are there, but not as typed
		}
		all = append(all, h)
		titles = append(titles, searchText(title))
		texts = append(texts, searchText(title, summary, notes))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if !f.Phrase && len(all) > 0 {
		if err := matchTexts(ctx, r, query, qargs, all, titles, texts); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(all, func(a, b found) int {
		return cmp.Or(cmp.Compare(a.level, b.level), compareBool(a.closed, b.closed), b.updated.Compare(a.updated), cmp.Compare(b.id, a.id))
	})
	by := map[Match][]found{MatchAll: all}
	for _, h := range all {
		by[h.match] = append(by[h.match], h)
	}
	return by, nil
}

// matchTexts sets how well each item matches: with its title alone, or with
// its title, summary and notes. The index only has all of an item together.
func matchTexts(ctx context.Context, r querier, query string, qargs []any, all []found, titles, texts []string) error {
	const vector = `(to_tsvector('pg_catalog.simple', t.%) || to_tsvector('pg_catalog.english', t.%))`
	of := func(column string) string { return strings.ReplaceAll(vector, "%", column) }
	rows, err := r.QueryContext(ctx, `
		WITH q AS (SELECT `+query+` AS q)
		SELECT t.n, `+of("title")+` @@ q.q, `+of("body")+` @@ q.q
		FROM q, unnest(?::text[], ?::text[]) WITH ORDINALITY AS t(title, body, n)`, append(slices.Clone(qargs), titles, texts)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		var inTitle, inText bool
		if err := rows.Scan(&n, &inTitle, &inText); err != nil {
			return err
		}
		h := &all[n-1]
		switch {
		case h.level == 0:
		case inTitle:
			h.match, h.level = MatchBest, 1
		case inText:
			h.match, h.level = MatchBest, 2
		}
	}
	return rows.Err()
}

func searchID(ctx context.Context, r querier, id string, where []string, args []any) (map[Match][]found, error) {
	by := map[Match][]found{}
	add := func(m Match, query string, args ...any) error {
		rows, err := r.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			h := found{match: m}
			if err := rows.Scan(&h.id); err != nil {
				return err
			}
			by[m] = append(by[m], h)
		}
		return rows.Err()
	}
	const newest = ` ORDER BY i.status IN ('done', 'cancelled'), i.updated_at DESC, i.id DESC`
	if err := add(MatchID, `SELECT i.id FROM todo_for_ai.items i WHERE i.id = ?`, id); err != nil {
		return nil, err
	}
	if len(by[MatchID]) == 1 {
		links, err := linksFor(ctx, r, id)
		if err != nil {
			return nil, err
		}
		for _, l := range links {
			// Siblings aren't linked to it, only to the same parent.
			if l.Relation != RelSibling && !slices.ContainsFunc(by[MatchLinked], func(h found) bool { return h.id == l.ID }) {
				by[MatchLinked] = append(by[MatchLinked], found{id: l.ID, match: MatchLinked})
			}
		}
	}
	// Until it has all its characters, the IDs that start like it.
	prefix := ""
	if len(id) < len("td_")+idDigits {
		prefix = ":*"
		if len(by[MatchID]) == 0 {
			if err := add(MatchID, `SELECT i.id FROM todo_for_ai.items i WHERE left(i.id, ?::int) = ?`+newest, len(id), id); err != nil {
				return nil, err
			}
		}
	}
	// The index has an ID as two words.
	word := "td"
	if rest := strings.TrimPrefix(id, "td_"); rest != "" {
		word += " & " + clipWord(rest) + prefix
	}
	where = append(slices.Clone(where), "s.everything @@ to_tsquery('pg_catalog.simple', ?)", "i.id <> ?")
	args = append(slices.Clone(args), word, id)
	err := add(MatchMentions, `
		SELECT i.id FROM todo_for_ai.items i JOIN todo_for_ai.item_search s ON s.item_id = i.id
		WHERE `+strings.Join(where, " AND ")+newest, args...)
	return by, err
}

// spaced is text's words with a space before each, to look for a phrase in.
// The last word of a phrase may be the start of a longer one.
func spaced(text string) string {
	ws := words(text)
	if len(ws) == 0 {
		return ""
	}
	return " " + strings.Join(ws, " ")
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

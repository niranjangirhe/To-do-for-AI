package core

import (
	"context"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// words splits text into lowercase words of letters and digits, without
// accents ("Café-menu" gives "cafe", "menu").
func words(s string) []string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return strings.FieldsFunc(b.String(), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

const (
	maxWordRunes   = 100     // Postgres refuses very long words
	maxQueryWords  = 100     // more than anyone types
	maxSearchBytes = 200_000 // per item; a tsvector holds at most 1 MB
)

// searchText is what gets indexed for some text: its distinct words. Doing
// the splitting here, not in Postgres, makes parts of file names, URLs and
// ids findable, and gives the index and the queries the same words.
func searchText(texts ...string) string {
	seen := map[string]bool{}
	var b strings.Builder
	for _, t := range texts {
		for _, w := range words(t) {
			w = clipWord(w)
			if seen[w] {
				continue
			}
			if b.Len()+len(w) > maxSearchBytes {
				return b.String()
			}
			seen[w] = true
			b.WriteString(w)
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func clipWord(w string) string {
	if r := []rune(w); len(r) > maxWordRunes {
		return string(r[:maxWordRunes])
	}
	return w
}

// Words are indexed as written ("simple") and as English stems, and a query
// word may match either: "migrat" and "migrations" both find "migration".
const vectorSQL = `(to_tsvector('pg_catalog.simple', ?) || to_tsvector('pg_catalog.english', ?))`

// matchAll is a tsquery expression, with its arguments, that needs every
// word of text to match: the last one as a prefix, as it may still be being
// typed, the others whole ("it" doesn't match "item"). Words hold only letters and
// digits, so typed text can never be a query syntax error. Empty if text
// has no words.
func matchAll(text string) (string, []any) {
	ws := words(text)
	if len(ws) > maxQueryWords {
		ws = ws[:maxQueryWords]
	}
	terms := make([]string, 0, len(ws))
	args := make([]any, 0, 2*len(ws))
	for i, w := range ws {
		w = clipWord(w)
		if i == len(ws)-1 {
			w += ":*"
		}
		terms = append(terms, `(to_tsquery('pg_catalog.simple', ?) || to_tsquery('pg_catalog.english', ?))`)
		args = append(args, w, w)
	}
	if len(terms) == 0 {
		return "", nil
	}
	return "(" + strings.Join(terms, " && ") + ")", args
}

// syncSearch rewrites the search row for one item from its current state.
func syncSearch(ctx context.Context, q querier, id string) error {
	var title, notes, summary, body string
	if err := q.QueryRowContext(ctx, `
		SELECT i.title, i.notes, i.summary, COALESCE(cv.body, '')
		FROM todo_for_ai.items i
		LEFT JOIN todo_for_ai.context_versions cv ON cv.item_id = i.id AND cv.version = i.context_version
		WHERE i.id = ?`, id).Scan(&title, &notes, &summary, &body); err != nil {
		return err
	}
	head, all := searchText(title, summary), searchText(title, summary, notes, body)
	_, err := q.ExecContext(ctx, `
		INSERT INTO todo_for_ai.item_search (item_id, headline, everything)
		VALUES (?, `+vectorSQL+`, `+vectorSQL+`)
		ON CONFLICT (item_id) DO UPDATE SET headline = excluded.headline, everything = excluded.everything`,
		id, head, head, all, all)
	return err
}

var stopwords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "this": true, "that": true,
	"from": true, "into": true, "are": true, "was": true, "will": true, "should": true,
	"add": true, "when": true, "what": true, "not": true, "but": true, "can": true,
	"use": true, "via": true, "our": true, "its": true, "all": true, "any": true,
}

// keywords is the set of meaningful words used to compare two items.
func keywords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range words(s) {
		if len(w) < 3 || stopwords[w] {
			continue
		}
		out[strings.TrimSuffix(w, "s")] = true
	}
	return out
}

// Similarity threshold for the duplicate check: share of the smaller item's
// keywords that also appear in the other item.
const similarThreshold = 0.6

// findSimilar returns up to 3 open items whose title+summary overlap
// heavily with text. Used to warn agents about likely duplicates.
func (s *Service) findSimilar(ctx context.Context, from querier, text, projectID, excludeID string) ([]ItemSummary, error) {
	kw := keywords(text)
	if len(kw) < 2 {
		return nil, nil
	}
	terms := make([]string, 0, len(kw))
	for w := range kw {
		terms = append(terms, w)
	}
	sort.Strings(terms)
	if len(terms) > maxQueryWords {
		terms = terms[:maxQueryWords]
	}
	for i, w := range terms {
		terms[i] = clipWord(w) + ":*"
	}
	anyWord := strings.Join(terms, " | ")

	q := `
		SELECT i.id, i.kind, i.title, i.summary, COALESCE(p.name, ''), i.status, i.priority, i.updated_at
		FROM (SELECT to_tsquery('pg_catalog.simple', ?) || to_tsquery('pg_catalog.english', ?) AS any_word) q
		JOIN todo_for_ai.item_search s ON s.headline @@ q.any_word
		JOIN todo_for_ai.items i ON i.id = s.item_id
		LEFT JOIN todo_for_ai.projects p ON p.id = i.project_id
		WHERE i.id != ? AND i.status NOT IN ('done', 'cancelled')`
	args := []any{anyWord, anyWord, excludeID}
	if projectID != "" {
		q += ` AND i.project_id = ?`
		args = append(args, projectID)
	}
	q += ` ORDER BY ts_rank(s.headline, q.any_word) DESC, i.id LIMIT 20`

	rows, err := from.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type scored struct {
		it    ItemSummary
		score float64
	}
	var hits []scored
	for rows.Next() {
		var it ItemSummary
		if err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Summary, &it.Project, &it.Status, &it.Priority, &it.UpdatedAt); err != nil {
			return nil, err
		}
		it.UpdatedAt = it.UpdatedAt.UTC()
		other := keywords(it.Title + " " + it.Summary)
		if len(other) == 0 {
			continue
		}
		shared := 0
		for w := range kw {
			if other[w] {
				shared++
			}
		}
		score := float64(shared) / float64(min(len(kw), len(other)))
		if shared >= 2 && score >= similarThreshold {
			hits = append(hits, scored{it, score})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := []ItemSummary{}
	for i := 0; i < len(hits) && i < 3; i++ {
		out = append(out, hits[i].it)
	}
	return out, nil
}

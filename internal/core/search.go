package core

import (
	"context"
	"sort"
	"strings"
	"unicode"
)

// words splits text into lowercase words of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// ftsQuery turns free text into a safe FTS5 query: each word becomes a
// quoted prefix term, so user input can never be an FTS syntax error.
// sep is " " (all words must match) or " OR " (any word).
func ftsQuery(text, sep string) string {
	ws := words(text)
	terms := make([]string, 0, len(ws))
	for _, w := range ws {
		terms = append(terms, `"`+w+`"*`)
	}
	return strings.Join(terms, sep)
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
func (s *Service) findSimilar(ctx context.Context, text, projectID, excludeID string) ([]ItemSummary, error) {
	kw := keywords(text)
	if len(kw) < 2 {
		return nil, nil
	}
	terms := make([]string, 0, len(kw))
	for w := range kw {
		terms = append(terms, w)
	}
	sort.Strings(terms)

	q := `
		SELECT i.id, i.kind, i.title, i.summary, COALESCE(p.name, ''), i.status, i.priority, i.updated_at
		FROM items_fts f
		JOIN items i ON i.id = f.item_id
		LEFT JOIN projects p ON p.id = i.project_id
		WHERE items_fts MATCH ? AND i.id != ? AND i.status NOT IN ('done', 'cancelled')`
	args := []any{"{title summary} : (" + ftsQuery(strings.Join(terms, " "), " OR ") + ")", excludeID}
	if projectID != "" {
		q += ` AND i.project_id = ?`
		args = append(args, projectID)
	}
	q += ` ORDER BY bm25(items_fts) LIMIT 20`

	rows, err := s.db.Reader().QueryContext(ctx, q, args...)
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
		var updated string
		if err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Summary, &it.Project, &it.Status, &it.Priority, &updated); err != nil {
			return nil, err
		}
		it.UpdatedAt = parseTime(updated)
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

package core

import (
	"context"
	"strings"
	"testing"
)

func TestIDIn(t *testing.T) {
	for q, want := range map[string]string{
		"td_n3a0yg": "td_n3a0yg", " TD_N3A0YG ": "td_n3a0yg", "td_": "td_", "td_n3": "td_n3", "td_nothing": "td_nothing",
		"Start the to-do td_n3a0yg":                "td_n3a0yg",
		"http://127.0.0.1:47821/items/td_n3a0yg?x": "td_n3a0yg",
		"n3a0yg": "", "td": "", "the td_config file": "", "xtd_n3a0yg": "", "": "",
	} {
		if got := idIn(q); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}

func TestSearch(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	add := func(title, summary, context string) string {
		return mustCreate(t, s, CreateInput{Title: title, Summary: summary, Context: context, Repo: "github.com/acme/web", Author: claude}).ID
	}
	names := map[string]string{}
	// Oldest first: without ranking, the last one would come first.
	phrase := add("Online list: make it instant", "A local copy.", "")
	names[phrase] = "phrase"
	donePhrase := add("Online list: make it instant again", "Finished.", "")
	names[donePhrase] = "done"
	title := add("Make it instant: the online list", "Another order of words.", "")
	names[title] = "title"
	text := add("Faster start", "Make the online list open instantly, it is slow.", "")
	names[text] = "text"
	mine := mustCreate(t, s, CreateInput{Title: "Mine", Notes: "online: list, make it instant", Author: human}).ID
	names[mine] = "notes"
	quote := add("Search", "Put the right one first.", "They typed “online list: make it instant”, which is "+phrase+".")
	names[quote] = "context"
	add("Items listened to", "Making onlineness instantly.", "")
	if _, err := s.Complete(ctx, donePhrase, "Done in a test.", claude); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, text, UpdateInput{Link: []LinkInput{{RelParent, phrase}}, Author: claude}); err != nil {
		t.Fatal(err)
	}

	list := func(f ListFilter) (string, *SearchInfo) {
		t.Helper()
		res, err := s.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, i := range res.Items {
			got = append(got, names[i.ID])
		}
		return strings.Join(got, " "), res.Search
	}
	const q = "online list: make it instant"
	type counts = map[Match]int
	for _, c := range []struct {
		name  string
		f     ListFilter
		want  string
		match Match
		n     counts
	}{
		{"best", ListFilter{Query: q, Match: MatchBest, IncludeClosed: true}, "phrase done title text notes", MatchBest, counts{"best": 5, "context": 1, "all": 6}},
		{"still typing", ListFilter{Query: "online list: mak", Match: MatchBest, IncludeClosed: true}, "phrase done title text notes", MatchBest, nil},
		{"context", ListFilter{Query: q, Match: MatchContext, IncludeClosed: true}, "context", MatchContext, nil},
		{"all", ListFilter{Query: q, Match: MatchAll, IncludeClosed: true}, "phrase done title text notes context", MatchAll, nil},
		{"without a match, all", ListFilter{Query: q, IncludeClosed: true}, "phrase done title text notes context", "", nil},
		{"not done", ListFilter{Query: q, Match: MatchBest}, "phrase title text notes", MatchBest, counts{"best": 4, "context": 1, "all": 5}},
		{"phrase", ListFilter{Query: "ONLINE list make it inst", Match: MatchAll, Phrase: true, IncludeClosed: true}, "phrase done notes context", MatchAll, counts{"best": 3, "context": 1, "all": 4}},
		{"no project", ListFilter{Query: q, Match: MatchBest, ProjectID: NoProject}, "notes", MatchBest, counts{"best": 1, "context": 0, "all": 1}},
		{"only in a context", ListFilter{Query: "they typed", Match: MatchBest}, "context", MatchContext, counts{"best": 0, "context": 1, "all": 1}},
		{"nothing", ListFilter{Query: "zebra", Match: MatchBest}, "", MatchBest, counts{"best": 0, "context": 0, "all": 0}},
		{"of an ID, for words", ListFilter{Query: "mine", Match: MatchLinked}, "notes", MatchBest, nil},

		{"id", ListFilter{Query: phrase, Match: MatchBest}, "phrase", MatchID, counts{"id": 1, "linked": 1, "mentions": 1}},
		{"id in a prompt", ListFilter{Query: "Start the to-do " + phrase, Match: MatchID}, "phrase", MatchID, nil},
		{"id, whatever the filters", ListFilter{Query: donePhrase, Match: MatchBest, ProjectID: NoProject}, "done", MatchID, nil},
		{"being typed", ListFilter{Query: phrase[:8], Match: MatchBest}, "phrase", MatchID, nil},
		{"linked", ListFilter{Query: phrase, Match: MatchLinked}, "text", MatchLinked, nil},
		{"mentions", ListFilter{Query: strings.ToUpper(phrase), Match: MatchMentions}, "context", MatchMentions, nil},
		{"unknown id", ListFilter{Query: "td_nothing", Match: MatchBest}, "", MatchID, counts{"id": 0, "linked": 0, "mentions": 0}},
		{"id, for an agent", ListFilter{Query: phrase}, "phrase context", "", nil},
	} {
		got, info := list(c.f)
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if (info == nil) != (c.match == "") || (info != nil && info.Match != c.match) {
			t.Errorf("%s: %+v, want match %q", c.name, info, c.match)
			continue
		}
		for k, n := range c.n {
			if info.Counts[k] != n {
				t.Errorf("%s: %d %s, want %d", c.name, info.Counts[k], k, n)
			}
		}
	}
	if _, err := s.List(ctx, ListFilter{Query: "x", Match: "other"}); err == nil {
		t.Error("an unknown match was accepted")
	}

	// Pages follow the order.
	var paged []string
	for cursor := ""; ; {
		res, err := s.List(ctx, ListFilter{Query: q, Match: MatchAll, IncludeClosed: true, Limit: 4, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range res.Items {
			paged = append(paged, names[i.ID]+":"+string(i.Match))
		}
		if cursor = res.NextCursor; cursor == "" {
			break
		}
	}
	if got := strings.Join(paged, " "); got != "phrase:best done:best title:best text:best notes:best context:context" {
		t.Errorf("pages: %s", got)
	}
}

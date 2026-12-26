package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
)

type tools struct{ svc *core.Service }

// Shared descriptions, kept short: every agent session loads them.
const (
	descID   = "Item id, e.g. td_8f2k3x"
	descRepo = "Git remote URL of the current repository (git remote get-url origin)"
)

func (t *tools) register(s *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	notDestructive := func() *mcp.ToolAnnotations {
		f := false
		return &mcp.ToolAnnotations{DestructiveHint: &f}
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_items",
		Description: "List items as id, title and summary. Pass repo for the current project's items; omit it for all items. Finished items are hidden unless include_done.",
		Annotations: readOnly,
	}, t.listItems)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_item",
		Description: "Get one item with notes, context, linked items, questions and progress. Use skip_context / skip_progress to save tokens.",
		Annotations: readOnly,
	}, t.getItem)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_item",
		Description: "Create a to-do or a handoff. Returns the id and any similar open items (possible duplicates).",
		Annotations: notDestructive(),
	}, t.createItem)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_item",
		Description: "Change an item's title, notes, summary, status, priority, tags, recipient, project or links. Only the fields given change. To finish an item use complete_item.",
		Annotations: notDestructive(),
	}, t.updateItem)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_context",
		Description: "Save a new version of an item's context (Markdown). Every version is kept. mode \"append\" (default) adds to the end; \"replace\" rewrites it.",
		Annotations: notDestructive(),
	}, t.updateContext)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_progress",
		Description: "Append a step to an item's progress timeline.",
		Annotations: notDestructive(),
	}, t.addProgress)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "pull_item",
		Description: "Start working on an item: marks it in progress (handoffs: picked up) and returns a brief with its full context.",
		Annotations: notDestructive(),
	}, t.pullItem)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_item",
		Description: "Mark an item done with a final note: what was done and where (commit, PR, files).",
		Annotations: notDestructive(),
	}, t.completeItem)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "ask_question",
		Description: "Ask the user a question about an item, when the decision is theirs and the item and its context don't answer it. One question per call. The item shows up as needing the user; keep working on what doesn't depend on the answer.",
		Annotations: notDestructive(),
	}, t.askQuestion)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "answer_question",
		Description: "Answer a question for the user. Only when the user tells you to: it is recorded as answered on their behalf. With withdraw, close a question that is no longer needed instead.",
		Annotations: notDestructive(),
	}, t.answerQuestion)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_projects",
		Description: "List projects and their git remotes.",
		Annotations: readOnly,
	}, t.listProjects)
}

// ---------- list_items ----------

type listIn struct {
	Repo        string   `json:"repo,omitempty" jsonschema:"Git remote URL; limits results to that project"`
	Query       string   `json:"query,omitempty" jsonschema:"Words to search for in title, notes, summary and context, best match first; or an item id"`
	Kind        string   `json:"kind,omitempty" jsonschema:"todo or handoff"`
	Status      []string `json:"status,omitempty" jsonschema:"Only these statuses: open, in_progress, blocked, picked_up, done, cancelled"`
	IncludeDone bool     `json:"include_done,omitempty" jsonschema:"Include done and cancelled items"`
	Session     string   `json:"session,omitempty" jsonschema:"Chat ID or part of a chat name: only items that chat created or changed"`
	Limit       int      `json:"limit,omitempty" jsonschema:"Max results (default 20, max 100)"`
	Cursor      string   `json:"cursor,omitempty" jsonschema:"next_cursor from the previous page"`
}

func (t *tools) listItems(ctx context.Context, req *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, any, error) {
	f := core.ListFilter{
		Repo: in.Repo, Query: in.Query, Kind: core.Kind(in.Kind),
		IncludeClosed: in.IncludeDone, Limit: in.Limit, Cursor: in.Cursor, Session: in.Session,
	}
	for _, s := range in.Status {
		f.Statuses = append(f.Statuses, core.Status(s))
	}
	res, err := t.svc.List(ctx, f)
	if err != nil {
		return nil, nil, toolError(err)
	}
	var b strings.Builder
	scope := "all projects"
	if res.Project != nil {
		scope = "project " + res.Project.Name
	} else if in.Repo != "" {
		scope = "this repo (no items saved yet)"
	}
	n := len(res.Items)
	plural := "s"
	if n == 1 {
		plural = ""
	}
	fmt.Fprintf(&b, "%d item%s · %s", n, plural, scope)
	if !in.IncludeDone && len(in.Status) == 0 {
		b.WriteString(" · open only")
	}
	b.WriteString("\n")
	for _, it := range res.Items {
		b.WriteString(summaryLine(it))
		b.WriteString("\n")
	}
	if res.NextCursor != "" {
		fmt.Fprintf(&b, "More: call again with cursor %q\n", res.NextCursor)
	}
	return text(strings.TrimRight(b.String(), "\n")), nil, nil
}

// ---------- get_item ----------

type getIn struct {
	ID           string `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
	SkipContext  bool   `json:"skip_context,omitempty" jsonschema:"Leave out the context"`
	SkipProgress bool   `json:"skip_progress,omitempty" jsonschema:"Leave out the progress timeline"`
}

func (t *tools) getItem(ctx context.Context, req *mcp.CallToolRequest, in getIn) (*mcp.CallToolResult, any, error) {
	it, err := t.svc.Get(ctx, in.ID, core.GetOptions{Context: !in.SkipContext, Progress: !in.SkipProgress})
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(Render(it)), nil, nil
}

// ---------- create_item ----------

type createIn struct {
	Title    string   `json:"title" jsonschema:"Short title"`
	Summary  string   `json:"summary" jsonschema:"1-3 sentences: what and why (max 400 characters)"`
	Kind     string   `json:"kind,omitempty" jsonschema:"todo (default) or handoff"`
	Context  string   `json:"context,omitempty" jsonschema:"Markdown with everything the next agent needs. Mention files by path; don't paste contents"`
	Notes    string   `json:"notes,omitempty" jsonschema:"Short note for the user"`
	Repo     string   `json:"repo,omitempty" jsonschema:"Git remote URL of the current repository (git remote get-url origin)"`
	Tags     []string `json:"tags,omitempty"`
	Priority string   `json:"priority,omitempty" jsonschema:"low, normal (default) or high"`
	For      string   `json:"for,omitempty" jsonschema:"Handoffs: intended agent, e.g. codex"`
	Links    []linkIn `json:"links,omitempty" jsonschema:"Items this one belongs with, e.g. its parent when work is split"`
}

// linkIn is one link, read as "the other item is this one's <relation>" or
// "this item comes <relation> it".
type linkIn struct {
	ID       string `json:"id" jsonschema:"The other item's id"`
	Relation string `json:"relation" jsonschema:"What the other item is to this one: parent, child or related; or after / before if this one comes after / before it"`
}

func linkInputs(in []linkIn) []core.LinkInput {
	out := make([]core.LinkInput, 0, len(in))
	for _, l := range in {
		out = append(out, core.LinkInput{ID: l.ID, Relation: core.LinkRelation(l.Relation)})
	}
	return out
}

// linkLine lists an item's links in one line, e.g. "parent td_8f2k3x, child td_4t7m2c".
func linkLine(links []core.Link) string {
	parts := make([]string, 0, len(links))
	for _, l := range links {
		parts = append(parts, string(l.Relation)+" "+l.ID)
	}
	return strings.Join(parts, ", ")
}

func (t *tools) createItem(ctx context.Context, req *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, any, error) {
	res, err := t.svc.Create(ctx, core.CreateInput{
		Kind: core.Kind(in.Kind), Title: in.Title, Summary: in.Summary, Context: in.Context,
		Notes: in.Notes, Repo: in.Repo, Tags: in.Tags, Priority: core.Priority(in.Priority),
		For: in.For, Links: linkInputs(in.Links), Author: authorFrom(req),
	})
	if err != nil {
		return nil, nil, toolError(err)
	}
	it := res.Item
	var b strings.Builder
	fmt.Fprintf(&b, "Created %s (%s", it.ID, it.Kind)
	if it.Project != nil {
		fmt.Fprintf(&b, " in project %s", it.Project.Name)
	}
	b.WriteString(").")
	if len(it.Links) > 0 {
		fmt.Fprintf(&b, " Linked: %s.", linkLine(it.Links))
	}
	if res.NotOnline {
		b.WriteString(" It is saved on this computer, but not online yet: other devices see it when there is a connection again. Tell the user.")
	}
	if len(res.Similar) > 0 {
		b.WriteString("\n\nSimilar open items. If the new item duplicates one, cancel the new one (update_item status cancelled) and update the existing one instead:\n")
		for _, s := range res.Similar {
			b.WriteString(summaryLine(s))
			b.WriteString("\n")
		}
	}
	return text(strings.TrimRight(b.String(), "\n")), nil, nil
}

// ---------- update_item ----------

type updateIn struct {
	ID       string    `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
	Title    *string   `json:"title,omitempty"`
	Summary  *string   `json:"summary,omitempty"`
	Notes    *string   `json:"notes,omitempty"`
	Status   *string   `json:"status,omitempty" jsonschema:"to-do: open, in_progress, blocked, cancelled. handoff: open, picked_up, cancelled"`
	Priority *string   `json:"priority,omitempty" jsonschema:"low, normal or high"`
	Tags     *[]string `json:"tags,omitempty" jsonschema:"Replaces all tags"`
	For      *string   `json:"for,omitempty" jsonschema:"Handoffs: intended agent"`
	Repo     *string   `json:"repo,omitempty" jsonschema:"Move to the project for this git remote"`
	Link     []linkIn  `json:"link,omitempty" jsonschema:"Links to add. A new parent replaces the old one"`
	Unlink   []string  `json:"unlink,omitempty" jsonschema:"Ids of items to unlink from this one"`
}

func (t *tools) updateItem(ctx context.Context, req *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, any, error) {
	u := core.UpdateInput{
		Title: in.Title, Summary: in.Summary, Notes: in.Notes, Tags: in.Tags,
		For: in.For, Repo: in.Repo, Link: linkInputs(in.Link), Unlink: in.Unlink, Author: authorFrom(req),
	}
	if in.Status != nil {
		st := core.Status(*in.Status)
		u.Status = &st
	}
	if in.Priority != nil {
		p := core.Priority(*in.Priority)
		u.Priority = &p
	}
	it, err := t.svc.Update(ctx, in.ID, u)
	if err != nil {
		return nil, nil, toolError(err)
	}
	out := "Updated. " + itemHeader(it)
	if len(in.Link)+len(in.Unlink) > 0 {
		if len(it.Links) == 0 {
			out += "\nNo linked items."
		} else {
			out += "\nLinked: " + linkLine(it.Links) + "."
		}
	}
	return text(out), nil, nil
}

// ---------- update_context ----------

type contextIn struct {
	ID      string  `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
	Context string  `json:"context" jsonschema:"Markdown to append, or the full new context with mode replace"`
	Mode    string  `json:"mode,omitempty" jsonschema:"append (default) or replace"`
	Summary *string `json:"summary,omitempty" jsonschema:"New summary, if the picture changed"`
}

func (t *tools) updateContext(ctx context.Context, req *mcp.CallToolRequest, in contextIn) (*mcp.CallToolResult, any, error) {
	mode := core.ContextMode(in.Mode)
	if mode == "" {
		mode = core.ContextAppend
	}
	it, err := t.svc.UpdateContext(ctx, in.ID, in.Context, mode, in.Summary, authorFrom(req))
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(withAnswers(fmt.Sprintf("Saved context v%d for %s.", it.ContextVersion, it.ID), it)), nil, nil
}

// ---------- add_progress ----------

type progressIn struct {
	ID   string `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
	Step string `json:"step" jsonschema:"Short name for what happened, e.g. investigated, tests passing"`
	Note string `json:"note,omitempty" jsonschema:"Details"`
}

func (t *tools) addProgress(ctx context.Context, req *mcp.CallToolRequest, in progressIn) (*mcp.CallToolResult, any, error) {
	it, err := t.svc.AddProgress(ctx, in.ID, in.Step, in.Note, authorFrom(req))
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(withAnswers(fmt.Sprintf("Added to %s (%d progress entries).", it.ID, len(it.Progress)), it)), nil, nil
}

// ---------- pull_item ----------

type idIn struct {
	ID string `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
}

func (t *tools) pullItem(ctx context.Context, req *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
	res, err := t.svc.Pull(ctx, in.ID, authorFrom(req))
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(res.Brief), nil, nil
}

// ---------- complete_item ----------

type completeIn struct {
	ID   string `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
	Note string `json:"note" jsonschema:"What was done and where (commit, PR, files)"`
}

func (t *tools) completeItem(ctx context.Context, req *mcp.CallToolRequest, in completeIn) (*mcp.CallToolResult, any, error) {
	it, err := t.svc.Complete(ctx, in.ID, in.Note, authorFrom(req))
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(fmt.Sprintf("Done: %s — %s", it.ID, it.Title)), nil, nil
}

// ---------- ask_question, answer_question ----------

type askIn struct {
	ID       string `json:"id" jsonschema:"Item id, e.g. td_8f2k3x"`
	Question string `json:"question" jsonschema:"The question, with the options if there are any. The user reads it without your chat"`
}

func (t *tools) askQuestion(ctx context.Context, req *mcp.CallToolRequest, in askIn) (*mcp.CallToolResult, any, error) {
	q, err := t.svc.Ask(ctx, in.ID, in.Question, authorFrom(req))
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(fmt.Sprintf("Asked %s on %s. The answer will be in get_item and pull_item, and mentioned after your next add_progress or update_context. "+
		"If no work can continue without it, set the item's status to blocked and tell the user.", q.ID, q.ItemID)), nil, nil
}

type answerIn struct {
	QuestionID string `json:"question_id" jsonschema:"Question id, e.g. q_4t7m2c"`
	Answer     string `json:"answer,omitempty" jsonschema:"The user's answer, in their words"`
	Withdraw   bool   `json:"withdraw,omitempty" jsonschema:"Close the question without an answer"`
}

func (t *tools) answerQuestion(ctx context.Context, req *mcp.CallToolRequest, in answerIn) (*mcp.CallToolResult, any, error) {
	if in.Withdraw {
		q, err := t.svc.Withdraw(ctx, in.QuestionID, authorFrom(req))
		if err != nil {
			return nil, nil, toolError(err)
		}
		return text(fmt.Sprintf("Withdrew %s on %s.", q.ID, q.ItemID)), nil, nil
	}
	q, err := t.svc.Answer(ctx, in.QuestionID, in.Answer, authorFrom(req))
	if err != nil {
		return nil, nil, toolError(err)
	}
	return text(fmt.Sprintf("Answered %s on %s, recorded as on the user's behalf.", q.ID, q.ItemID)), nil, nil
}

// withAnswers adds the answers the calling chat hasn't seen to a result.
func withAnswers(msg string, it *core.Item) string {
	if note := core.NewAnswersNote(it.NewAnswers); note != "" {
		return msg + "\n\n" + note
	}
	return msg
}

// ---------- list_projects ----------

type noIn struct{}

func (t *tools) listProjects(ctx context.Context, req *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, any, error) {
	ps, err := t.svc.ListProjects(ctx)
	if err != nil {
		return nil, nil, toolError(err)
	}
	if len(ps) == 0 {
		return text("No projects yet. Projects are created automatically when you pass repo to create_item."), nil, nil
	}
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "- %s · %s", p.ID, p.Name)
		if p.GitRemote != "" {
			fmt.Fprintf(&b, " · %s", p.GitRemote)
		}
		b.WriteString("\n")
	}
	return text(strings.TrimRight(b.String(), "\n")), nil, nil
}

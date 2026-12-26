// Package mcpserver exposes the core as MCP tools and prompts.
//
// Tool results are compact Markdown text rather than JSON: agents read it as
// easily, and it costs fewer tokens.
package mcpserver

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// AgentHeader lets a client (the `todo mcp` bridge, or an agent config)
// say which agent is calling. Used for the author of every write.
const AgentHeader = "X-Todo-Agent"

// SessionHeader and SessionNameHeader say which chat of the agent is calling.
// See core.SessionFromHeader.
const (
	SessionHeader     = core.SessionHeader
	SessionNameHeader = core.SessionNameHeader
)

// New builds the MCP server.
func New(svc *core.Service, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "todo-for-ai", Title: "To-do for AI", Version: version},
		&mcp.ServerOptions{
			Instructions: Instructions,
			// No logging capability: we don't send log messages to clients.
			Capabilities: &mcp.ServerCapabilities{},
		})
	t := &tools{svc: svc}
	t.register(s)
	registerPrompts(s)
	return s
}

// authorFrom works out which agent made a request: the X-Todo-Agent header
// first (set by the bridge or the agent's config), then the client's own
// name, then "unknown-agent".
func authorFrom(req *mcp.CallToolRequest) core.Author {
	a := core.Author{Type: core.AuthorAgent}
	var h http.Header
	if req.Extra != nil {
		h = req.Extra.Header
	}
	if name := strings.TrimSpace(h.Get(AgentHeader)); name != "" {
		a.Name = name
	} else if ci := req.ClientInfo(); ci != nil && ci.Name != "" {
		a.Name = ci.Name
	} else {
		a.Name = "unknown-agent"
	}
	a.Name = strings.ToLower(a.Name)
	if len(a.Name) > 60 {
		a.Name = a.Name[:60]
	}
	a.SessionID, a.SessionName = core.SessionFromHeader(h)
	return a
}

// who shows an author with its chat, e.g. "claude-code (Build the macOS app)".
func who(a core.Author) string {
	if a.SessionName != "" {
		return a.Name + " (" + a.SessionName + ")"
	}
	return a.Name
}

// text wraps Markdown in a tool result.
func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// toolError turns core errors into messages an agent can act on. Validation
// and not-found errors are shown as is; anything else is an internal error.
func toolError(err error) error {
	var ve *core.ValidationError
	if errors.As(err, &ve) || errors.Is(err, core.ErrNotFound) {
		return err
	}
	if errors.Is(err, store.ErrNewerSchema) {
		return errors.New(store.Explain(err, "").Message + " Tell the user")
	}
	if store.IsUnavailable(err) {
		return errors.New("the database that keeps the to-do list can't be reached right now. Retry once in a few seconds; if it fails again, tell the user")
	}
	if store.IsFull(err) {
		return errors.New(store.FullMessage + " Tell the user")
	}
	return fmt.Errorf("internal error: %v. Retry once; if it fails again, tell the user To-do for AI reported an error", err)
}

func ago(t time.Time) string { return t.UTC().Format("2006-01-02") }

func summaryLine(it core.ItemSummary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- %s · %s · %s", it.ID, it.Kind, it.Status)
	if it.Priority != core.PriorityNormal {
		fmt.Fprintf(&b, " · %s", it.Priority)
	}
	if it.Project != "" {
		fmt.Fprintf(&b, " · %s", it.Project)
	}
	if it.OpenQuestions == 1 {
		b.WriteString(" · 1 open question")
	} else if it.OpenQuestions > 1 {
		fmt.Fprintf(&b, " · %d open questions", it.OpenQuestions)
	}
	switch it.Match {
	case core.MatchContext:
		b.WriteString(" · found in its context")
	case core.MatchMentions:
		b.WriteString(" · only mentions this id")
	}
	fmt.Fprintf(&b, " · %s — %s", ago(it.UpdatedAt), it.Title)
	if it.Summary != "" {
		fmt.Fprintf(&b, "\n  %s", strings.ReplaceAll(it.Summary, "\n", " "))
	}
	return b.String()
}

func itemHeader(it *core.Item) string {
	meta := []string{it.ID, string(it.Kind), string(it.Status)}
	if it.Priority != core.PriorityNormal {
		meta = append(meta, string(it.Priority)+" priority")
	}
	if it.Project != nil {
		meta = append(meta, "project: "+it.Project.Name)
	}
	if len(it.Tags) > 0 {
		meta = append(meta, "tags: "+strings.Join(it.Tags, ", "))
	}
	if it.For != "" {
		meta = append(meta, "for: "+it.For)
	}
	return strings.Join(meta, " · ")
}

// Render shows an item fully (the parts that were loaded).
func Render(it *core.Item) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n%s\n", it.Title, itemHeader(it))
	fmt.Fprintf(&b, "Created %s by %s · updated %s by %s\n\n",
		ago(it.CreatedAt), who(it.CreatedBy), ago(it.UpdatedAt), who(it.UpdatedBy))
	if it.Summary != "" {
		fmt.Fprintf(&b, "**Summary:** %s\n\n", it.Summary)
	}
	if strings.TrimSpace(it.Notes) != "" {
		fmt.Fprintf(&b, "**Notes:** %s\n\n", strings.TrimSpace(it.Notes))
	}
	if it.Context != nil {
		if strings.TrimSpace(*it.Context) == "" {
			b.WriteString("## Context\n\n(none)\n\n")
		} else {
			fmt.Fprintf(&b, "## Context (v%d)\n\n%s\n\n", it.ContextVersion, strings.TrimSpace(*it.Context))
		}
	}
	core.WriteLinks(&b, it.Links)
	core.WriteQuestions(&b, it.Questions)
	if len(it.Progress) > 0 {
		b.WriteString("## Progress\n\n")
		for _, p := range it.Progress {
			fmt.Fprintf(&b, "- %s · %s · %s", p.At.UTC().Format("2006-01-02 15:04"), who(p.Author), p.Step)
			if p.Note != "" {
				fmt.Fprintf(&b, ": %s", p.Note)
			}
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

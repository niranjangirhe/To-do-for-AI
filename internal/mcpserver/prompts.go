package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Prompts become slash commands in clients that support them
// (e.g. /mcp__todo-for-ai__save-for-later in Claude Code).
func registerPrompts(s *mcp.Server) {
	add := func(p *mcp.Prompt, build func(args map[string]string) string) {
		s.AddPrompt(p, func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			return &mcp.GetPromptResult{
				Description: p.Description,
				Messages: []*mcp.PromptMessage{{
					Role:    "user",
					Content: &mcp.TextContent{Text: build(req.Params.Arguments)},
				}},
			}, nil
		})
	}

	add(&mcp.Prompt{
		Name:        "save-for-later",
		Description: "Save what we just discussed as a to-do, with full context",
		Arguments:   []*mcp.PromptArgument{{Name: "what", Description: "What to save (default: the current topic)"}},
	}, func(a map[string]string) string {
		what := strings.TrimSpace(a["what"])
		if what == "" {
			what = "what we've just been discussing"
		}
		return "Save " + what + " as a to-do with To-do for AI (create_item). " +
			"Write a summary of 1-3 sentences, and a context with the goal, the decisions we made and why, " +
			"options we rejected, the files involved (by path), constraints, acceptance criteria and open questions. " +
			"Pass repo if we're in a git repository. Then tell me the id."
	})

	add(&mcp.Prompt{
		Name:        "pull",
		Description: "Pick up a saved to-do or handoff and start working on it",
		Arguments:   []*mcp.PromptArgument{{Name: "item", Description: "Item id, or words to find it"}},
	}, func(a map[string]string) string {
		item := strings.TrimSpace(a["item"])
		find := "List the open items for this repository (list_items with repo) and ask me which one to pick up."
		if strings.HasPrefix(item, "td_") {
			find = "Pull item " + item + " (pull_item)."
		} else if item != "" {
			find = "Find the item about \"" + item + "\" (list_items with query, and repo if in a git repository). If more than one matches, ask me which; then pull it (pull_item)."
		}
		return find + " Read the brief, tell me in a few lines what you're about to do, then start. " +
			"Record meaningful steps with add_progress and finish with complete_item."
	})

	add(&mcp.Prompt{
		Name:        "handoff",
		Description: "Hand off unfinished work so another agent can continue",
		Arguments:   []*mcp.PromptArgument{{Name: "for", Description: "Agent to hand off to, e.g. codex (default: any)"}},
	}, func(a map[string]string) string {
		to := strings.TrimSpace(a["for"])
		forPart := ""
		if to != "" {
			forPart = " Set for to \"" + to + "\"."
		}
		return "Create a handoff (create_item with kind \"handoff\") for the work in progress." + forPart +
			" Context: what's done, what's left, current state (branch, last commit, uncommitted files from git status, failing tests, commands to run) and gotchas. " +
			"If the next agent may work in another copy of the repo, commit the work in progress to a branch wip/<item-id>, push it, and name the branch in the context. " +
			"Pass repo. Then tell me the id."
	})
}

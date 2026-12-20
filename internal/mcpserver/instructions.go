package mcpserver

// Instructions are sent to every agent when it connects, so every agent
// session pays for them in tokens. Keep them short: TestTokenBudget fails if
// they grow past the budget.
const Instructions = `To-do for AI: a to-do list shared by the user and their agents. Each item keeps the context needed to do the work later, in any agent.

When to create an item (create_item):
- The user asks to save something for later ("note this down", "add a to-do").
- You find something worth doing that is outside the current task. Mention it to the user and file it rather than doing it.
- A session is ending with work unfinished: create a handoff (kind "handoff") so another agent can continue.

Always pass repo: the output of ` + "`git remote get-url origin`" + ` when you are in a git repository. It files the item under the right project.

Writing good items:
- summary (required): 1-3 sentences on what and why. Lists show only title + summary, so make it enough to choose the item.
- context: Markdown with everything the next agent needs and can't easily rediscover: goal, decisions and why, rejected options, files involved, constraints, acceptance criteria, open questions. Mention files by path; never paste file contents.
- Handoffs: what's done, what's left, current state (branch, last commit, uncommitted files, failing tests, commands to run), gotchas. If the next agent may work in another copy of the repo, commit work in progress to a branch wip/<item-id>, push it, and name the branch in the context.
- create_item reports similar open items. If one is the same thing, update that one instead.

Working on an item:
- pull_item when starting: it marks the item in progress and returns a brief.
- add_progress for meaningful steps. Progress is append-only.
- update_context with mode "append" for new findings; keep summary current when the picture changes.
- complete_item with a final note: what was done and where (commit, PR, files).

Use list_items (summaries only) to find items; get_item only for the one you need.`

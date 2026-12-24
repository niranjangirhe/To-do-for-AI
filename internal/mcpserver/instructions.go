package mcpserver

// Instructions are sent to every agent when it connects, so every agent
// session pays for them in tokens. Keep them short: TestTokenBudget fails if
// they grow past the budget. Some agents cut them off, so the first 512
// characters hold the rules that matter most.
//
// The longer guide is the skill in internal/agents/skill, which agents load
// only when they need it. These must do without it.
const Instructions = `To-do for AI: a to-do list for the user and their agents. Others see only what an item says, not your chat.
- Before you start working on an item, mark it as running (pull_item). Then read it, its links and answers, and start.
- Something missing? Look there, then in others by summary (list_items), then ask_question if the user must decide. Answer it only if the user says so.
- Write decisions in the context at once.
- Split work: link parts to a parent.
- Finish: complete_item, what was done and where.
If you have the todo-for-ai skill, load it before you work on an item.

Create an item (create_item) when the user wants something saved for later, or you find work worth doing outside the current task (tell the user).
Create a handoff (kind "handoff") only when the user asks for one, or when your context window is almost full; then tell the user. Other unfinished work stays in its item: write where it stands in the context.
Always pass repo, the output of ` + "`git remote get-url origin`" + `, in a git repository: it files the item under the right project.

Writing items:
- summary: 1-3 sentences on what and why. Lists show only this and the title.
- context: Markdown with what the next agent can't easily rediscover: goal, decisions and why, rejected options, files by path (never their contents), constraints, how to tell it's done.
- Handoffs: what's done, what's left, branch, last commit, uncommitted files, failing tests, commands to run. If the next agent may use another copy of the repo, push the work to a branch wip/<item-id> and name it.
- If create_item reports an item that is the same thing, update that one instead.

Working:
- Several items: mark each one as running when you begin it. To only read one, use get_item.
- add_progress for meaningful steps; update_context (append) for findings; keep the summary current.
- Before complete_item, get_item once more: others may have left notes or answers.
- A decision is the user's and nobody asked? Ask, don't work around it.
- Need something from another agent's item? Read it; if it isn't there, add a note to its context and go on with a stated assumption.

list_items finds items; get_item only the one you need.`

package mcpserver

// Instructions are sent to every agent when it connects, so every agent
// session pays for them in tokens. Keep them short: TestTokenBudget fails if
// they grow past the budget. Some agents cut them off, so the first 512
// characters hold the rules that matter most.
//
// The longer guide is the skill in internal/agents/skill, which agents load
// only when they need it. These must do without it.
const Instructions = `To-do for AI: a to-do list shared by the user and their agents. Other agents see only what is written in an item, not your chat.
- Start: pull_item. Read the brief, its linked items and answered questions.
- Look there first, then ask. Only for a decision that is the user's: ask_question. Never answer one unless the user tells you to.
- Write decisions others need into the context as you make them.
- Splitting work: link the parts to one parent.
- Finish: complete_item, saying what was done and where.
If you have the todo-for-ai skill, load it before you work on an item.

Create an item (create_item) when the user wants something saved for later, or you find work worth doing outside the current task (tell the user). If a session ends with work unfinished, create one with kind "handoff".
Always pass repo, the output of ` + "`git remote get-url origin`" + `, in a git repository: it files the item under the right project.

Writing items:
- summary: 1-3 sentences on what and why. Lists show only this and the title.
- context: Markdown with what the next agent can't easily rediscover: goal, decisions and why, rejected options, files by path (never their contents), constraints, how to tell it's done.
- Handoffs: what's done, what's left, branch, last commit, uncommitted files, failing tests, commands to run. If the next agent may use another copy of the repo, push the work to a branch wip/<item-id> and name it.
- If create_item reports an item that is the same thing, update that one instead.

Working:
- add_progress for meaningful steps; update_context (append) for findings; keep the summary current.
- Need something from another agent's item? Read it; if it isn't there, add a note to its context and go on with a stated assumption.

list_items finds items; get_item only the one you need.`

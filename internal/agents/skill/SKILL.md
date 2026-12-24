---
name: todo-for-ai
description: How to work well with To-do for AI, the to-do list the user shares with their agents (MCP server "todo-for-ai", item ids like td_8f2k3x). Use when starting or finishing a to-do, saving work for later, handing work off, splitting work between agents, needing something from another to-do, or wanting to ask the user a question about a to-do.
---

# Working with To-do for AI

The list is shared by the user and several agents. The next agent on an item sees only what is written in it, not your chat. Write for that agent.

## Start

1. `pull_item` with the id. It marks the item in progress and returns a brief.
2. Read all of it: the context, the linked items, the answered questions, and the progress so far.
3. If the work leans on a linked item (an API, a design, a decision), `get_item` that one too before you begin.

## Look first, then ask

When something is missing, look in this order:

1. this item's context and answered questions
2. its linked items: parent, siblings, what it comes after
3. the repository

Then, if it is still missing:

- **Yours to decide:** a detail that is easy to change later. Decide, and note it in the context.
- **Another agent's to know**, such as a response format: `update_context` on *that* agent's item with a short note saying what you need and which item needs it. The agent working there reads it and replies in the same place. Nobody is notified, so carry on with a stated assumption.
- **The user's to decide:** money, accounts, taste, scope, anything hard to undo. `ask_question` on your item.

## Ask the user

- One question per call. The user reads it in an app, without your chat, so include what they need to decide.
- Offer the options and say which you would pick: "Send receipts from Resend or Amazon SES? Resend is quicker to set up; SES is cheaper above about 50,000 a month. I'd start with Resend."
- Keep working on what doesn't depend on the answer. You are told about new answers in the results of `add_progress` and `update_context`.
- Only if nothing can continue: set the status to `blocked`, and tell the user in your chat too.
- A question that no longer matters: `answer_question` with `withdraw`.
- **Never answer a question yourself.** `answer_question` with an answer is only for when the user told you the answer, or told you to answer. Use their words.

## While you work

- `add_progress` for steps that matter to a reader, not for every command.
- `update_context` (append) as soon as you decide something others depend on: names, formats, addresses, versions. Don't wait until the end.
- Update the summary when it no longer describes the item.

## Split work

When parts can be done separately, for example by different agents:

1. Keep one parent item for the whole.
2. `create_item` for each part, with `links: [{"id": "<parent>", "relation": "parent"}]`. Parts with the same parent show each other as siblings.
3. Where one part builds on another, add `{"id": "<other>", "relation": "after"}`.
4. Write what the parts share (formats, names, who does what) in the parent's context.

Links are information. They don't block or order anything.

## Save something for later

Create an item when the user asks for it, or when you find work worth doing outside the current task; then tell the user. Don't create one for what you are about to do now, or for a passing thought.

- **Summary:** what and why, in 1-3 sentences. Lists show only the title and this.
- **Context:** the goal, decisions and why, what was rejected, files by path, constraints, how to tell it is done, open points. Never paste file contents or secrets.
- Pass `repo`. If `create_item` reports a similar item that is the same thing, update that one and cancel yours.

## Hand off

When a session ends with work unfinished, create an item with kind `handoff`: what is done, what is left, the branch and last commit, uncommitted files, failing tests, commands to run, and traps you found. If the next agent may work in another copy of the repository, commit to a branch `wip/<item-id>`, push it and name it.

## Finish

`complete_item` with a note another agent can use: what was done, where (commit, PR, files), how it was checked, and what was left out. Save leftover work as its own item first. Open questions are closed when the item is finished, so deal with them before.

## Example

"Build a small shop: front end, back end and deployment, each by its own agent."

- The first agent creates "Shop" with the shared decisions, then three parts with "Shop" as their parent. "Front end" and "Deployment" come after "Back end".
- The front-end agent pulls its item and needs the format of the product list. It opens the linked "Back end" item and finds the format in the context, so it asks nobody.
- The format of errors isn't there. It adds to the back end's context: "Front end (td_a1b2c3) needs the error format. Assuming `{error: {message}}` until this says otherwise." It goes on.
- The back-end agent sees the note at its next look, and writes the format below it.
- Which payment provider to use is the user's decision, so the back-end agent asks with `ask_question`, and builds the catalogue meanwhile. The other agents can read the answer too.

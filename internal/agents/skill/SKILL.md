---
name: todo-for-ai
description: What Fetchup (formerly To-do for AI) is for and how to work with it. It is the to-do list the user shares with their agents (MCP server "todo-for-ai", item ids like td_8f2k3x). Use when starting or finishing a to-do, saving work for later, looking for what was decided or done before, splitting work between agents, or wanting to ask the user a question about a to-do.
---

# Working with Fetchup

## What it is for

One to-do list for the user and all their agents. It carries work from one chat to the next: whoever opens an item, today or in a month, in this agent or another, can go on without the user explaining it again.

An item holds:

- a **title** and **summary**: what and why. Lists show only these.
- the **context**: everything needed to do the work, such as the goal, decisions and constraints
- **links** to the items it belongs with
- **questions** for the user, with their answers
- the **progress** so far

Use it when:

- the user names an item or asks what there is to do: find it and start
- the user wants something kept for later: save it
- a task is too big for one chat or one agent: split it
- you need to know what was decided or done elsewhere: look it up
- a decision on an item is the user's: ask there

Don't use it as your own checklist for the task at hand.

The next agent sees only what is written in the item, not your chat. Write for that agent.

## Start

**Before you start working on an item, mark it as running. Then start working.**

1. Mark it as running: `pull_item` with the id. The user sees that you are on it, and you get a brief.
2. Read all of it: the context, the linked items, the answered questions, and the progress so far.
3. If the work leans on a linked item (an API, a design, a decision), `get_item` that one too before you begin.

The user's list must show what is really going on:

- Working through several items? Mark each one as running when you begin it, not all at the start.
- Already working on an item that isn't marked, or one you created yourself? Mark it now.
- Reading an item to look something up isn't starting it: use `get_item`.

## Look first, then ask

When something is missing, look in this order:

1. this item's context and answered questions
2. its linked items: parent, siblings, what it comes after
3. other items: `list_items` with a word or two about what you need, and `repo`. Pick the relevant ones by their summaries and `get_item` only those. Add `include_done`: finished items hold decisions too.

Then, if it is still missing:

- **Yours to decide:** a detail that is easy to change later. Decide, and note it in the context.
- **Another agent's to know**, such as a response format: `update_context` on *that* agent's item with a short note saying what you need and which item needs it. The agent working there reads it and replies in the same place. Nobody is notified, so carry on with a stated assumption.
- **The user's to decide:** money, accounts, taste, scope, anything hard to undo. `ask_question` on your item.

## Ask the user

- One question per call. The user reads it in an app, without your chat, so include what they need to decide.
- Offer the options and say which you would pick: "Send receipts from Resend or Amazon SES? Resend is quicker to set up; SES is cheaper above about 50,000 a month. I'd start with Resend."
- Your part touches a decision that is the user's and nobody has asked yet? Ask it now, even if you can work around it. A note that it is undecided doesn't reach the user; a question does.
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
5. Ask the decisions you already know are the user's, each on the part that needs it. The answer can then be there before the work starts.

Links are information. They don't block or order anything.

## Save something for later

Create an item when the user asks for it, or when you find work worth doing outside the current task; then tell the user. Don't create one for what you are about to do now, or for a passing thought.

- **Summary:** what and why, in 1-3 sentences. Lists show only the title and this.
- **Context:** the goal, decisions and why, what was rejected, files by path, constraints, how to tell it is done, open points. Never paste file contents or secrets.
- Pass `repo`. If `create_item` reports a similar item that is the same thing, update that one and cancel yours.

## Finish

First `get_item` once more: while you worked, other agents may have left notes for you, or the user an answer. Deal with those.

Then `complete_item` with a note another agent can use: what was done, where (commit, PR, files), how it was checked, and what was left out. Save leftover work as its own item first. Open questions are closed when the item is finished, so deal with them before.

## Hand off, rarely

Create an item with kind `handoff` only when:

- the user asks for one, or
- your context window is almost full and the work isn't finished. Then tell the user that you did, and give them the id.

Otherwise, work that isn't finished stays in its own item: write where it stands in the context, and don't complete it.

A handoff says what is done, what is left, the branch and last commit, uncommitted files, failing tests, commands to run, and traps you found. If the next agent works in another copy of the repository, commit to a branch `wip/<item-id>`, push it and name it.

## Example

"Build a small shop: front end, back end and deployment, each by its own agent."

- The first agent creates "Shop" with the shared decisions, then three parts with "Shop" as their parent. "Front end" and "Deployment" come after "Back end".
- The front-end agent pulls its item and needs the format of the product list. It opens the linked "Back end" item and finds the format in the context, so it asks nobody.
- The format of errors isn't there. It adds to the back end's context: "Front end (td_a1b2c3) needs the error format. Assuming `{error: {message}}` until this says otherwise." It goes on.
- The back-end agent sees the note at its next look, and writes the format below it.
- Which payment provider to use is the user's decision, so the back-end agent asks with `ask_question`, and builds the catalogue meanwhile. The other agents can read the answer too.

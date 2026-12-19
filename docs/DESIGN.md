# To-do for AI: Design Decisions

This document records what we decided while brainstorming. It is the source of truth for V1 scope.
For the step-by-step build plan, see [PLAN.md](./PLAN.md). For use cases and marketing angles, see [USE-CASES.md](./USE-CASES.md).

---

## 1. Vision

A to-do list that people use **through their AI apps** and that **AI agents use for themselves**.

- Connects to Claude Code, Codex, Antigravity (and other MCP-capable agents) through **plugins/connectors**, and also has a **CLI**.
- People: "save this idea for later", "what's pending in this project?", "let's pick up X".
- Agents: file out-of-scope findings, ask the user questions, save state before a session ends, and **hand off half-done work to another agent**.

## 2. The item

There is a single data model. An item is either a **to-do** or a **handoff**, set by `kind`.

| Field | For | Description |
|---|---|---|
| `id` | both | Short, unique id (e.g. `td_8f2k`). |
| `kind` | both | `todo` or `handoff`. A field rather than a tag, because it changes how the item behaves (template, statuses, default views). |
| `title` | human | Short title. |
| `notes` | human | Short human-readable notes. |
| `summary` | agent | **Required** for anything an agent writes. 1–3 sentences, with a length limit. Shown in lists so an agent can tell which item it wants without opening it. Must be updated when the context changes significantly. |
| `context` | agent | One Markdown document (`context.md`), **text only in V1**. Editable, and **every version is kept**. Files are mentioned by path in the text (see §5). |
| `progress` | both | Append-only timeline (see §3). |
| `status` | both | Fixed set (see §3). |
| `project` | both | Optional parent project (see §6). An item without a project is independent. |
| `tags` | both | Free-form labels. |
| `for` | handoff | Optional intended recipient (e.g. `codex`), or anyone. |
| `created_by`, `created_at`, `updated_at`, `completed_at` | both | Audit fields (see §4). |

## 3. Status and progress

**Status** is a fixed set so filtering stays simple:

- to-do: `open → in_progress → done`, plus `blocked`, `cancelled`
- handoff: `open → picked_up → done`, plus `cancelled`

**Progress** is a free-form, **append-only** timeline. Agents name their own steps.

```
{ at, author, step, note }
```

- The **first entry is created automatically** ("created").
- The **last entry is required** when the item is marked done: *what was done and where* (commit, PR, files).
- In between, agents add whatever steps make sense ("investigated", "API done", "tests failing on X").
- Agents **never rewrite** progress; they only add to it.

## 4. Author / audit

Every write records who made it: create, context edit, progress entry, status change.

```
{ type: human | agent, name: claude-code | codex | antigravity | <user>, model?, session_id?, machine? }
```

- This is **self-reported** and used **only for audit**.
- **No RBAC / permissions for now** (deferred).

## 5. Files: text only in V1

**V1 stores no files.** Context is Markdown text only. No images, videos, audio, or other uploads.

- To point at a file, the context **mentions its path** as text (e.g. `src/sync/queue.ts`, or a path inside the repo). Nothing is copied or checked.
- Files that live only outside the repo (Downloads, clipboard, an agent's temp folder) may not be available to the next agent. This is a known V1 limitation.

### Later: attachments (design kept for after V1)

**Rule: never put file contents through the model.** Files are added by **path**, and the tool (CLI or local MCP server) reads the bytes from disk itself. If the only way to attach something is for the model to regenerate its contents as tokens, **skip it**.

| Where the file is | What we do |
|---|---|
| Inside the project repository | **Reference by relative path.** Record the commit SHA and a content hash so we can tell later if it changed. No copy. |
| Outside the repo (Downloads, Desktop, an agent's temp/upload folder, a drag-and-drop path) | **Copy into the local file store** (content-addressed by SHA-256). This prevents it from being lost between agents. |
| Clipboard (e.g. a screenshot) | The **CLI reads the clipboard directly** (`todo attach <id> --clipboard`) and stores it. No model tokens involved. |
| Only inside the conversation (no file on disk anywhere) | **Skip**, or ask the user to save it to a file first. |

- Every attachment needs a short **description**, because many agents can't view video/audio, and the description lets them decide whether to open it.
- Retrieval works like the list: **attachment details first** (name, type, size, description); files are **only materialized on pull**, as paths on disk, never as inline bytes.
- Handoffs can include **uncommitted changes as a `.patch` attachment**, so work in progress moves between agents without a commit.

## 6. Projects

- Items can belong to an optional **project**, or stand alone.
- A project can be linked to a **git remote URL**, so an agent working in a repo finds its project automatically.

## 7. Retrieval

- **List** returns only: `id, kind, title, summary, project, status, updated_at`. Filters: all items, a specific project, `kind`, `status`, text search.
- **Get** returns the full item: notes, context, progress.
- **Pull** is "let's work on this now": returns a ready-to-use brief, sets status (`in_progress` / `picked_up`), and adds a progress entry.

Picking an item by its summary is a lightweight **index the agent reads**, not vector search. Semantic search can come later.

## 8. Handoff

A handoff is an item with `kind: handoff`, used to pass **halfway work from one agent to another**, files included.

- **Template:** what's done, what's left, current state (branch, last commit, `git status`, failing tests, commands to run), gotchas.
- **Uncommitted work in V1:** since there are no attachments, the agent handing off **commits work in progress to a branch** (e.g. `wip/<item-id>`) and records the branch name in the context. Patch attachments come later (§5).
- **Lifecycle:** `open → picked_up (by whom) → done`. Pickup is recorded in progress.
- **Conversion:** a handoff can become a to-do, and a to-do can create a handoff mid-work.
- V1 handoffs work between agents **on the same machine** (shared local store). Handoffs across machines need sync (deferred).

## 9. Architecture (V1)

**Local-first.** Agents run on the user's machine and the repo is on disk, so V1 is local:

```
            ┌─────────────── user's machine ───────────────┐
 Claude Code ─┐                                             │
 Codex ───────┼─ MCP (stdio) ─┐                             │
 Antigravity ─┘               ├─► core library ─► SQLite DB │
 Terminal / scripts ── CLI ───┘                             │
            └──────────────────────────────────────────────┘
```

- **Core library:** data model, storage, rules (summary required, append-only progress, versioned context).
- **Store:** `~/.todo-for-ai/` with a single SQLite database.
- **MCP server (local, stdio):** the main way agents connect. Includes built-in instructions telling agents *when* to create items and *how* to write good context and summaries.
- **CLI:** the same operations for people and scripts; also a fallback for agents.
- **Plugins:** thin per-agent packages (MCP config + instructions + slash commands such as `/save-for-later`, `/pull`, `/handoff`).

## 10. Deferred (not in V1)

- **Attachments:** images, video, audio, and other files, including patch files for handoffs (design in §5)
- RBAC / permissions
- Team collaboration (shared lists, assigning items to teammates)
- Hosted server, sync between machines, use from claude.ai / ChatGPT / mobile
- Background / scheduled agents working through the queue
- Web or mobile UI for people
- Semantic / vector search
- Staleness check on pull (diff referenced files since capture)
- Secret redaction
- Sub-tasks, dependencies, "claimed by agent X" locks
- Session-start hooks that show pending items

## 11. Proposed for V1, not yet confirmed

These came up while brainstorming, and the plan includes them as small steps. Confirm or drop:

- **Inbox:** agent-created items land in an inbox for the user to accept or dismiss, so the list doesn't get cluttered.
- **Search** across title, notes, summary, and context.
- **Export** everything to Markdown/JSON.
- **Context editing:** agents may edit `context.md` directly (every version kept), not just append progress.

Added after the use-case brainstorm (see [USE-CASES.md](./USE-CASES.md)). Items 1 and 2 are recommended first because they support the two strongest use cases:

1. **Questions for the human:** an item can be marked as waiting on the user, with the question in it. `todo ls --needs-me` shows everything waiting on the user. Supports the agent → human use case.
2. **Duplicate check on create:** before creating an item, search existing summaries and warn "looks similar to td_x". The cheapest protection against agent clutter.
3. **Priority:** `low`, `normal`, `high`, so "what should I work on next?" has an answer.
4. **Templates by type:** idea, bug, question, handoff. They lead agents to write better, consistent context.
5. **Start an agent from an item in one step:** e.g. `claude "$(todo pull td_x)"`. Mostly documentation.

These barely change the data model: one status or field, a `priority` field, and a `template` field.

## 12. Open decision: where items are stored

| Option | Pros | Cons |
|---|---|---|
| **One SQLite database** in `~/.todo-for-ai/` (current plan) | One list across all projects; simple queries, versions and search; safe concurrent writes | Sharing with a team needs a server (V2) |
| **Markdown files inside each repo** (e.g. `.todo/`, like Backlog.md) | Team sharing through git almost for free, even in V1; readable without the tool | Personal items with no repo need another home; versions and search are harder; merge conflicts |
| **Both:** database for personal items, optional per-repo folder for shared project items | Best of both | More work and two code paths |

Decide before Phase 1, because it shapes the storage layer.

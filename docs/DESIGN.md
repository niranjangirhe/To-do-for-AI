# To-do for AI: Design Decisions

This document records what we decided while brainstorming. It is the source of truth for V1 scope.
For the step-by-step build plan, see [PLAN.md](./PLAN.md).

---

## 1. Vision

A to-do list that people use **through their AI apps** and that **AI agents use for themselves**.

- Connects to Claude Code, Codex, Antigravity (and other MCP-capable agents) through **plugins/connectors**, and also has a **CLI**.
- People: "save this idea for later", "what's pending in this project?", "let's pick up X".
- Agents: file out-of-scope findings, save state before a session ends, and **hand off half-done work to another agent, files included**.

## 2. The item

There is a single data model. An item is either a **to-do** or a **handoff**, set by `kind`.

| Field | For | Description |
|---|---|---|
| `id` | both | Short, unique id (e.g. `td_8f2k`). |
| `kind` | both | `todo` or `handoff`. A field rather than a tag, because it changes how the item behaves (template, statuses, default views). |
| `title` | human | Short title. |
| `notes` | human | Short human-readable notes. |
| `summary` | agent | **Required** for anything an agent writes. 1–3 sentences, with a length limit. Shown in lists so an agent can tell which item it wants without opening it. Must be updated when the context changes significantly. |
| `context` | agent | One main Markdown document (`context.md`). Editable, and **every version is kept**. |
| `attachments` | agent | Files that belong to the context (see §5). Each has a **description**. |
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

Every write records who made it: create, context edit, progress entry, attachment, status change.

```
{ type: human | agent, name: claude-code | codex | antigravity | <user>, model?, session_id?, machine? }
```

- This is **self-reported** and used **only for audit**.
- **No RBAC / permissions for now** (deferred).

## 5. Attachments and files

**Rule: never put file contents through the model.** Files are added by **path**, and the tool (CLI or local MCP server) reads the bytes from disk itself. If the only way to attach something is for the model to regenerate its contents as tokens, **skip it**.

| Where the file is | What we do |
|---|---|
| Inside the project repository | **Reference by relative path.** Record the commit SHA and a content hash so we can tell later if it changed. No copy. |
| Outside the repo (Downloads, Desktop, an agent's temp/upload folder, a drag-and-drop path) | **Copy into the local file store** (content-addressed by SHA-256). This prevents it from being lost between agents. |
| Clipboard (e.g. a screenshot) | The **CLI reads the clipboard directly** (`todo attach <id> --clipboard`) and stores it. No model tokens involved. |
| Only inside the conversation (no file on disk anywhere) | **Skip**, or ask the user to save it to a file first. |

- Every attachment needs a short **description**, because many agents can't view video/audio, and the description lets them decide whether to open it.
- Retrieval works like the list: **attachment details first** (name, type, size, description); files are **only materialized on pull**, as paths on disk, never as inline bytes.
- Handoffs can include **uncommitted changes as a `.patch` attachment**. This is how work in progress moves between agents.

## 6. Projects

- Items can belong to an optional **project**, or stand alone.
- A project can be linked to a **git remote URL**, so an agent working in a repo finds its project automatically.

## 7. Retrieval

- **List** returns only: `id, kind, title, summary, project, status, updated_at`. Filters: all items, a specific project, `kind`, `status`, text search.
- **Get** returns the full item: notes, context, progress, attachment details.
- **Pull** is "let's work on this now": returns a ready-to-use brief, materializes attachments to disk and returns their paths, sets status (`in_progress` / `picked_up`), and adds a progress entry.

Picking an item by its summary is a lightweight **index the agent reads**, not vector search. Semantic search can come later.

## 8. Handoff

A handoff is an item with `kind: handoff`, used to pass **halfway work from one agent to another**, files included.

- **Template:** what's done, what's left, current state (branch, last commit, uncommitted changes as a patch, failing tests, commands to run), gotchas.
- **Lifecycle:** `open → picked_up (by whom) → done`. Pickup is recorded in progress.
- **Conversion:** a handoff can become a to-do, and a to-do can create a handoff mid-work.
- V1 handoffs work between agents **on the same machine** (shared local store). Handoffs across machines need sync (deferred).

## 9. Architecture (V1)

**Local-first.** Agents run on the user's machine, and attachments must be read from disk by path, so V1 is local:

```
            ┌─────────────── user's machine ───────────────┐
 Claude Code ─┐                                             │
 Codex ───────┼─ MCP (stdio) ─┐                             │
 Antigravity ─┘               ├─► core library ─► SQLite DB │
 Terminal / scripts ── CLI ───┘                 └► file store│
            └──────────────────────────────────────────────┘
```

- **Core library:** data model, storage, rules (summary required, append-only progress, versioned context).
- **Store:** `~/.todo-for-ai/` with a SQLite database plus `files/` (content-addressed attachments).
- **MCP server (local, stdio):** the main way agents connect. Includes built-in instructions telling agents *when* to create items and *how* to write good context and summaries.
- **CLI:** the same operations for people and scripts; also a fallback for agents.
- **Plugins:** thin per-agent packages (MCP config + instructions + slash commands such as `/save-for-later`, `/pull`, `/handoff`).

## 10. Deferred (not in V1)

- RBAC / permissions / teams
- Hosted server, sync between machines, use from claude.ai / ChatGPT / mobile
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
- **Attachment limits:** maximum file size (suggest 50 MB) and blocking risky files by default (`.env`, private keys).
- **Context editing:** agents may edit `context.md` directly (every version kept), not just append progress.

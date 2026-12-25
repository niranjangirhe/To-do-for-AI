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
| `questions` | both | Questions for the user, each answered on its own (see §12). |
| `links` | both | Other items this one belongs with: parent, children, what it comes after or before, related ones (see §13). |
| `status` | both | Fixed set (see §3). |
| `project` | both | Optional parent project (see §6). An item without a project is independent. |
| `tags` | both | Free-form labels. |
| `for` | handoff | Optional intended recipient (e.g. `codex`), or anyone. |
| `created_by`, `created_at`, `updated_at`, `completed_at` | both | Audit fields (see §4). |

## 3. Status and progress

**Status** is a fixed set so filtering stays simple:

- to-do: `open → in_progress → done`, plus `blocked`, `cancelled`. `blocked` means only that work can't continue. Whether an item needs the user is a separate matter: it does while it has an open question (§12).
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

**Rule: never put file contents through the model.** Files are added by **path**, and the CLI or the local server reads the bytes from disk itself. If the only way to attach something is for the model to regenerate its contents as tokens, **skip it**.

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
- The server can't see which folder an agent is working in, so the **client sends the repo's git remote URL**: the CLI detects it from the current folder, and MCP tools take it as a parameter (the agent instructions tell agents to pass it).

## 7. Retrieval

- **List** returns only: `id, kind, title, summary, project, status, updated_at`. Filters: all items, a specific project, `kind`, `status`, text search.
- **Get** returns the full item: notes, context, progress.
- **Pull** is "let's work on this now": returns a ready-to-use brief, sets status (`in_progress` / `picked_up`), and adds a progress entry.

Picking an item by its summary is a lightweight **index the agent reads**, not vector search. Semantic search can come later.

## 8. Handoff

A handoff is an item with `kind: handoff`, used to pass **halfway work from one agent to another**.

- **Template:** what's done, what's left, current state (branch, last commit, `git status`, failing tests, commands to run), gotchas.
- **Uncommitted work in V1:**
  - **Default:** the handoff records the git state as text: branch, last commit, and which files have uncommitted changes. If the next agent works **in the same folder on the same machine** (the common case), the changes are already on disk, so nothing else is needed.
  - **If the next agent may work elsewhere** (another copy of the repo, a cloud agent, another machine), the agent handing off **commits the work in progress to a temporary branch** (e.g. `wip/<item-id>`), pushes it, and writes the branch name in the handoff. The agent instructions tell agents to do this; no special feature is needed.
  - Patch attachments come later (§5).
- **Lifecycle:** `open → picked_up (by whom) → done`. Pickup is recorded in progress.
- **Conversion:** a handoff can become a to-do, and a to-do can create a handoff mid-work.
- In V1, agents hand off through the **local server**, so handoffs are between agents on the same machine. Because the design is server-based, handoffs across machines will work once a hosted server is supported (deferred).

## 9. Architecture (V1)

**One server that everything talks to.** The user installs a **desktop app** (macOS in V1; Windows in V2). The app sets up the **MCP connection** for agents and installs the **CLI**. Agents and the CLI all talk to the one server that the app runs on this computer.

```
                 ┌──────── To-do for AI server (local in V1, hosted later) ────────┐
 Claude Code ─┐  │  /mcp   MCP over HTTP                                           │
 Codex ───────┼──┤                             ──► core ──► Postgres database      │
 Antigravity ─┘  │  /api   REST API                                                │
 CLI ────────────┘  (the CLI calls the API using the server URL)                   │
                 └─────────────────────────────────────────────────────────────────┘
```

- **Server:** runs in the background on `http://127.0.0.1:<port>` and starts automatically at login. It exposes:
  - `/mcp`: an **MCP server over HTTP**, the main way agents connect. It includes built-in instructions telling agents *when* to create items and *how* to write good context and summaries.
  - `/api`: a **REST API** with the same operations, used by the CLI and anything else.
- **Core:** inside the server. Data model and rules (summary required, append-only progress, versioned context, author on every write).
- **Database:** **Postgres**, one per install: a private one the server runs itself (default), or an online one by address. See [POSTGRES-PLAN.md](./POSTGRES-PLAN.md).
- **CLI:** a thin client that calls the REST API. The port and access token come from `config.toml`. If the local server isn't running, the CLI starts it. The CLI detects the current project from the git remote.
- **Plugins:** thin per-agent packages (server URL + token, instructions, and slash commands such as `/save-for-later`, `/pull`, `/handoff`).

### Apps

| Release | What ships |
|---|---|
| **V1** | **macOS app** |
| **V2** | **Windows app**, and a separate **web app / hosted server** version |

- **The desktop apps include the server and MCP built in.** Installing the app is all a user does: it adds the MCP connection to their agents and puts the `todo` CLI on the PATH.
- **The app always uses its own server** on this computer (`127.0.0.1`). The list is in that server's own database or in an online one. A "remote" mode, for a server at a URL, existed up to 0.2.0 and was removed on 2026-12-23.
- **Switching lists must not mean reconfiguring every agent.** Agents are set up once to use the app's built-in MCP (the `todo mcp` bridge), which forwards to the server. Connecting an agent straight to the server's URL stays available as an option.
- **The web/server version (V2) is the same server** in a hosted, multi-user setup (accounts, TLS). That is why the server is built to work the same way locally and hosted.

**Security (even without RBAC):**
- The server only listens on `127.0.0.1`.
- A **local access token** is generated at install time and required on every request. Any program or web page on the computer can reach `localhost`, so the address alone isn't protection.
- Requests from browsers on other sites are blocked (Origin/Host checks).

**Fallback for agents that can't connect by URL:** if an agent only supports MCP servers it starts itself, `todo mcp` runs a small bridge that the agent starts and that forwards to the server.

**Storage decision (changed 2026-12-22):** Postgres only, replacing SQLite from 0.2.0. The well-known online databases are mostly Postgres, so the list can live on this computer or online with the same code ([POSTGRES-PLAN.md](./POSTGRES-PLAN.md)). We considered Markdown files inside each repo (like Backlog.md). That would make team sharing through git easy, but it doesn't fit a server that agents and the CLI reach by URL, personal items without a repo would need another home, and versions and search are harder. Team sharing will come through a hosted server instead.

## 10. Deferred (not in V1)

- **Attachments:** images, video, audio, and other files, including patch files for handoffs (design in §5)
- RBAC / permissions
- Team collaboration (shared lists, assigning items to teammates)
- **Windows app (V2).**
- **Web app / hosted server version (V2):** TLS, accounts, multi-user auth, handoffs across machines, use from claude.ai / ChatGPT / mobile. The V1 server design already allows this; only the hosting part is deferred.
- Background / scheduled agents working through the queue
- Web or mobile UI for people
- Semantic / vector search
- Staleness check on pull (diff referenced files since capture)
- Secret redaction
- "Claimed by agent X" locks, and dependencies that block or order work. Items can be linked as parent and child or as coming after one another since 0.6, for information only (§13).
- Session-start hooks that show pending items

## 11. Proposed for V1, not yet confirmed

These came up while brainstorming, and the plan includes them as small steps. Confirm or drop:

- **Inbox:** agent-created items land in an inbox for the user to accept or dismiss, so the list doesn't get cluttered.
- **Search** across title, notes, summary, and context.
- **Export** everything to Markdown/JSON.
- **Context editing:** agents may edit `context.md` directly (every version kept), not just append progress.

Added after the use-case brainstorm (see [USE-CASES.md](./USE-CASES.md)). Items 1 and 2 are recommended first because they support the two strongest use cases:

1. **Questions for the human:** built in 0.6 as records of their own, see §12.
2. **Duplicate check on create:** before creating an item, search existing summaries and warn "looks similar to td_x". The cheapest protection against agent clutter.
3. **Priority:** `low`, `normal`, `high`, so "what should I work on next?" has an answer.
4. **Templates by type:** idea, bug, question, handoff. They lead agents to write better, consistent context.
5. **Start an agent from an item in one step:** e.g. `claude "$(todo pull td_x)"`. Mostly documentation.

These barely change the data model: one status or field, a `priority` field, and a `template` field.

## 12. Questions for the user (0.6)

Decided with the user on 2026-12-24. Up to 0.5 a question was just the last progress note of a `blocked` to-do, so a to-do could hold one question and the answer wasn't tied to it.

- A **question** is its own record and belongs to exactly one item. An item can have several, each answered on its own.
- Questions are **for the user only**. Agent-to-agent questions were considered and rejected: an app can't wake an idle agent. Agents share what they know through an item's context instead.
- Any agent can read an item's questions and answers: `get_item` and `pull_item` list them.
- The user answers in an app. **An agent answers only when the user tells it to**, and the answer is then recorded as given on the user's behalf (`on_behalf`). The server can't check that the user said so; it is a rule in the agent instructions.

```
{ id: q_…, item_id, question, status: open | answered | closed,
  asked_by, asked_at, answer, answered_by, answered_at, on_behalf, closed_at }
```

| What happens | Result |
|---|---|
| An agent asks (`ask_question`, `POST /items/{id}/questions`) | The question is `open`. The item's status doesn't change. |
| An item has an open question | It is in "Needs you" in every app, whatever its status. Lists and `links` return `open_questions` so apps needn't fetch every item. |
| Someone answers (`answer_question`, `POST /questions/{id}/answer`) | `answered`. Answering the last open question of a `blocked` to-do makes it `open` again; with other questions still open it stays `blocked`, and `in_progress` stays as it is. |
| The answer is changed (answer again) | The new answer replaces the old one on the question. The earlier one stays in progress. |
| An agent withdraws a question | `closed`, without an answer. |
| The item is completed or cancelled | Its open questions become `closed`. Answered ones stay as they are. |
| A finished item is opened again (Undo) | The questions that finishing it closed are `open` again. Withdrawn ones stay `closed`. |
| The item is deleted | Its questions go with it. |

- Asking, answering and withdrawing also write a progress entry (`question`, `answer`, `question withdrawn`), so the timeline and the activity feed tell the whole story.
- **Agents hear about answers while they work**, not only when they open the item: the result of `add_progress` and `update_context` ends with a short line for each answer given since that chat last wrote to the item. "That chat" is the chat ID the bridge reports, or the agent's name when there is none. Nothing extra is stored for this.
- Live events: `question.asked`, `question.answered` and `question.closed`, each with `item_id` and `question_id`.
- A to-do that is `blocked` without a question record still counts as needing the user, as before 0.6.

## 13. Links between items (0.6)

Decided with the user on 2026-12-24. When work splits into branches (front end, back end and deployment, each with its own agent), every item shows which others belong with it, so an agent can look there before asking the user.

- **Related to**, **comes after** (shown as "comes before" on the other item) and **parent / child**. Items with the same parent show as **siblings**.
- **Information only.** A link never blocks work, changes a status, locks anything or enforces an order. The user explicitly doesn't want complex rules.
- A link is **stored once** and shown on both items, so the two sides can't disagree. Siblings aren't stored; they are derived from the parent.
- Links may cross projects. Finished items still show, with their status.

| Rule | Why |
|---|---|
| Two items have one link. A new one replaces what was between them; the same one twice changes nothing. | "Related" and "comes after" at once would say nothing more. |
| An item has one parent. A new parent replaces the old. | Siblings stay well defined. |
| Refused: a link to itself, to an item that doesn't exist, and a parent that is already below its child. | These make no sense. Nothing else is checked. |
| Deleting an item removes its links, not the linked items. | |

- `get_item` and `pull_item` list the linked items with relation, id, kind, status and title. The REST API returns the same as `links` on an item.
- Agents add links with `links` on `create_item` and with `link` / `unlink` on `update_item`: `{ id, relation }`, where `relation` says what the other item is to this one (`parent`, `child`, `related`) or that this one comes `after` / `before` it. The REST API takes the same fields on `POST /items` and `PATCH /items/{id}`.
- Linking writes no progress entry and doesn't touch the other item. Both items get a live `item.updated` event.
- Copying a list keeps a link when the items at both its ends are in the destination.

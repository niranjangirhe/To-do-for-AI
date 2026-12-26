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

- `get_item` and `pull_item` list the linked items with relation, id, kind, status and title. The REST API returns the same as `links` on an item, with `created_by` and `created_at`: who linked the two and when. A sibling has neither, as nobody links those.
- Agents add links with `links` on `create_item` and with `link` / `unlink` on `update_item`: `{ id, relation }`, where `relation` says what the other item is to this one (`parent`, `child`, `related`) or that this one comes `after` / `before` it. The REST API takes the same fields on `POST /items` and `PATCH /items/{id}`.
- Linking writes no progress entry and doesn't touch the other item. Both items get a live `item.updated` event.
- Copying a list keeps a link when the items at both its ends are in the destination.

## 14. Numbered changes

The base for a copy of an online list on each computer (0.6): a device asks "what changed after number N?" and gets only that. Migration `0004_changes.sql`; read by the copy (section 15).

- **`list_state`** has one row: a random id of the list and the number of the last change. **`changes`** has the last number of each to-do and project, also of deleted ones. **`applied_ops`** holds the ids of changes that devices sent, so that one sent twice is applied once.
- **Triggers in the database** fill them, not the program. A server of an older version that is still running, on this or another device, is counted too.
- A to-do counts as changed with everything that belongs to it: context, progress, tags, questions, and links at both ends.
- One transaction gets one number. The triggers run right before the commit and lock the counter until it is done, so numbers follow the order of the commits: who has seen number N has missed nothing below it. A plain sequence or a time can't promise that.
- The price: commits to one list wait for each other for the length of one commit.
- What was there before the upgrade is change 1. A restored backup is a new list with a new id. A copy of the database made at the provider (a branch in Neon) keeps the id, so a local copy must remember the server's address as well.

## 15. A copy of the online list on each computer

From 0.6 on every online list has one. `sync = "off"` in `config.toml` is the way out if it has a problem: the server then works online directly, as before. Normally it works on a copy of the online list in the local Postgres (`internal/replica`). Reading and saving take no connection; changes are sent right after they are saved. The online list stays the one true version.

- **Where:** a database of its own, `copy_<hash>`, next to the one of a list that is only on this computer. The name comes from the online address without its password (user, host, port, database; Neon's pooled and direct host count as one). Same tables and migrations, so the same queries work. Its number triggers are off, and `todo_replica.state` holds the online list's id and the last number the copy has.
- **Receiving:** one statement asks for everything after that number, so it is one round trip and one moment. Everything is stored in one transaction together with the new number. Of a changed to-do's old steps and context versions only the keys are sent, as they never change; missing ones are fetched. The first download is the same from number 0, and until it is done the server reads and saves online.
- **All of it again** if the online list has another id or a lower number, if the copy's tables were upgraded, or if the changes don't fit. A copy that can't be opened is made anew. If unsent changes are or may be in it, it is kept under the name `…_kept_<time>` and the log says so.
- **When it looks:** at the start, on a notice from another device, after a save, and when somebody reads and the last look is over 30 seconds ago. There is no timer, so Neon can sleep. Without a connection it tries again after 1 second, then ever later, up to a minute. A connection that says nothing for 30 seconds is given up.
- **Saving:** the change and a line in the queue (`todo_replica.outbox`) are written in one transaction. The line is the change itself (`core.Op`: who, when, what, and which new ids it made), not the rows it led to, so it can be made again on top of newer rows.
- **Sending:** in order, one online transaction per change, together with its id in `applied_ops`. If the answer gets lost it is sent again, and the id shows that it is there. A line leaves the queue only when its id was seen in the same answer as the rows.
- **Receiving while something waits:** what the queue touches is fetched too and put back to what it is online, then the waiting changes are made again on top. So the copy always shows the online list plus one's own changes. Steps that aren't online yet have numbers from 2^52 on.
- **Agents** wait up to 1.5 seconds for the newest state when they take an item, and up to 3 seconds for a new handoff to be online; otherwise `create_item` says that it isn't yet. They hear of an answer when it gets here, not by when it was given (`todo_replica.arrived`).
- **Without a connection** the server also starts, once the copy is complete, and reading works. `/health` then only reports trouble with the local database. If that one can't be used, the server works online, as with `sync = "off"`.
- **An online list of a newer version** can still be read as it last was; the copy stops following it.
- **Can't be noticed:** the provider put the online list back to an earlier state, and it has passed the copy's number again since.

### When two devices change the same thing

"Later" is what gets online later; clocks are not compared. The rules are in `internal/core` (`Replay` and what it calls). A note is a step called "synced".

| Both devices… | Result |
|---|---|
| change different fields | both are kept |
| change the same field, or set a parent | the later one counts |
| append to the context | both, one after the other |
| replace the context | the later one is current; the other stays as an old version, with a note |
| add steps | all are kept |
| answer a question | the later answer counts, both are in the timeline |
| answer it / close it | it stays closed, the answer is kept as a step |
| finish it | finished once, the second note is kept |
| start it or change its status / finish it | it stays finished, with a note |
| link to it / delete it, or link in a circle | the link is left out, with a note |
| make the same project | one project, by its git remote |
| give two new things the same random id | the later one gets another id |
| change it / delete it | it stays deleted; the change is put aside, and the to-do is kept in `todo_replica.gone` to restore it |
| append so much that the context gets too long | the later change is put aside |

**Put aside** (`todo_replica.aside`) means: out of the queue, with the reason, for the user to decide. The changes after it go on. Being offline, a full or read-only online database, or one of a newer version never puts anything aside: the queue waits.

**Speed:** one change takes about 9 round trips, on Neon from India 0.8 seconds: 100 made without a connection are online after about 80 seconds. Several in one transaction would save few round trips, unless it kept to-dos locked for many seconds for servers that work online directly. Meanwhile the list works as always.

**A full disk** refuses the save and says so (HTTP 507, `full`); reading goes on. Syncing goes on by itself when there is room.

**Limits:** `applied_ops` is never trimmed. With `sync = "off"`, or if the local database fails, unsent changes stay in the copy and aren't shown until it is used again; `todo sync`, `todo reset` and `todo uninstall` still count them.

### What the user sees

The server writes the sentences, so the Mac, Windows and web apps say the same. `GET /api/v1/sync` gives the state (`synced`, `syncing`, `offline`, `first`, `update`, `problem`, `direct`), how many changes wait, the last sync, the problem and what was put aside. The event `sync.changed` says that this changed, and only this: apps don't load the list again for it.

| State | Shown |
|---|---|
| all is sent | nothing; "Synced just now" in Settings › Your List |
| changes wait | nothing for 3 seconds, then "Syncing 1 change…" |
| no connection | "Offline. 3 changes will sync later." |
| first download | "Getting your list: 40%" |
| wrong password, database gone | "Can’t sync with your online list.", and why in Settings |
| online list of a newer version | "Update To-do for AI to sync." |
| the local database can't be used | "Working without the copy on this computer." |
| something was put aside | "1 change needs you" |

- **Where:** under the sidebar on the Mac and Windows, a click opens Settings › Your List; a bar with a dialog on the web, where "Syncing" is only in the menu, which also has Sync to open the dialog when all is well.
- **Buttons:** Sync now (`POST /sync`), Download again (`POST /sync/download`, refused while something waits), and for each change put aside Restore, Try again or Discard (`POST /sync/changes/{id}/restore|retry|discard`). Restore makes the to-do again with its history, the change included, and works without a connection.
- **Sync now** also works during the first download and doesn't count as a save. A save makes the download look once more, so counting it kept the download from ever finishing.

### Nothing is lost by leaving

Whatever could lose or hide unsent changes first tries to send them, and then refuses with their number (`cmd/todo/unsent.go`; JSON code `unsent`). The apps turn that into a question.

- **Switching the list:** `--leave-unsent` goes on. The changes stay in the copy and are sent when that list is used again. If all of it is online, the copy is deleted.
- **`todo reset` and `todo uninstall --delete-data`:** `--discard-unsent` goes on, and the changes are gone.
- **`todo sync`** sends now and says what is left.
- A `postgres` folder that only holds a copy doesn't count as a list on this computer.
- **`todo uninstall` with `TODO_FOR_AI_HOME` set** leaves agent entries, the `todo` command and the service alone on every system. They belong to the installed app.

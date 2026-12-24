# To-do for AI: Plan from 0 to V1

This plan builds what [DESIGN.md](./DESIGN.md) describes. Each phase ends with something that works and can be tested.

**V1 goal:** a **macOS app** (Windows app and the web/server version come in V2; see DESIGN §9). The app runs a **local server** (MCP over HTTP + REST API, one Postgres database) or connects to a server URL, sets up MCP for agents, and installs a **CLI**. Claude Code, Codex, and Antigravity connect to the server by URL and can create, list, pull, update, and complete **to-dos** and **handoffs**, with titles, notes, summaries, versioned **text** context (Markdown; no file uploads in V1), and append-only progress.

---

## Phase 0: Foundations

**Decisions**
- [x] Storage: **Postgres**, private on this computer or online ([POSTGRES-PLAN.md](./POSTGRES-PLAN.md); SQLite until 0.1.1).
- [x] Tech stack: **Go**, official MCP Go SDK, Postgres via `pgx` (see [MCP-SERVER-PLAN.md](./MCP-SERVER-PLAN.md) §1).
- [ ] Default port, config file location and format (server URL + token), data folder location per OS.
- [ ] Confirm the "Proposed for V1" items in DESIGN.md §11 (inbox, search, export, context editing, questions for the human, duplicate check, priority, templates, one-step start).
- [x] License: **MIT** ([LICENSE](../LICENSE)).

**Research spikes** (write up findings in `docs/research/`)
- [ ] **MCP over HTTP support in each agent:** can Claude Code, Codex, and Antigravity connect to an MCP server by URL, and how is a token passed (header)? Antigravity especially. Agents that can't will use the `todo mcp` bridge.
- [ ] **Plugin/connector format for each agent:** how MCP servers are configured, and how slash commands / instructions are packaged.
- [ ] **Mac app packaging:** app shell technology, how the app runs the server in the background and at login (`SMAppService` / launchd), putting `todo` on the PATH, signing and notarization. (Windows in V2.)

**Repo setup**
- [ ] Project skeleton, linting/formatting, test runner, CI (lint + test on macOS/Windows/Linux).

**Done when:** decisions are recorded, the research notes exist, and CI runs on an empty project.

## Phase 1: Core and database

- [ ] Data model from DESIGN §2: `Item` (`kind`, title, notes, summary, status, project, tags, `for`, audit fields), `Project`, `ContextVersion`, `ProgressEntry`, `Author`.
- [ ] Database schema + migrations; data folder can be overridden for tests.
- [ ] Rules enforced in the core, not in each interface:
  - summary required for agent writes, with a length limit
  - valid statuses per `kind`
  - progress is append-only; first entry is automatic; a final note is required when marking done
  - every context edit creates a new version
  - every write records its author
- [ ] Operations: create, get, list (filters: project / kind / status / text search; summary-only results), update fields, update context (replace / append), add progress, set status, complete, delete.
- [ ] Projects: create/list; find or create a project from a **git remote URL** sent by the client.
- [ ] Convert between to-do and handoff.
- [ ] Unit tests for all of the above.

**Done when:** the core passes tests for the full item lifecycle with no interface on top.

## Phase 2: Server (REST API + MCP over HTTP)

**Server basics**
- [ ] HTTP server listening on `127.0.0.1:<port>`; `GET /health`.
- [ ] **Local access token**: generated on first run, stored in the config file, required on every request.
- [ ] Origin/Host checks so web pages on other sites can't call the server.
- [ ] Author on every write: from the MCP client's name (`claude-code`, `codex`, ...) or a header sent by the CLI, with an explicit override.

**REST API (`/api`)**, used by the CLI:
- [ ] Items: create, list, get, update, delete; context (get versions, replace, append); progress (add); pull; complete; convert.
- [ ] Projects: list, find by git remote URL.
- [ ] Errors that agents can act on (e.g. "summary is required").

**MCP over HTTP (`/mcp`)**, used by agents:
- [ ] Tools:
  - `list_items`: summary-only results; filters for project (by git remote URL), all, kind, status, search
  - `get_item`: full item; option to leave out context or progress
  - `create_item`: to-do or handoff; summary required; optional git remote URL to set the project
  - `update_item`: title, notes, summary, tags, project, status
  - `update_context`: replace or append; creates a new version
  - `add_progress`
  - `pull_item`: brief + status change
  - `complete_item`: final note required
  - `list_projects`
- [ ] **Server instructions** for agents: when to create items (user asks to save for later; out-of-scope findings; before a session ends with work left), how to write a good summary and context, pass the repo's git remote URL, mention files by path instead of pasting their contents, keep summaries current, always finish with a final note.
- [ ] MCP prompts: `save-for-later`, `pull`, `handoff`.

**Tests**
- [ ] API tests and MCP integration tests (MCP client against the running server) for the full lifecycle: create → list → pull → progress → complete.
- [ ] Token and Origin checks reject bad requests.

**Done when:** the server runs locally and an MCP client and plain HTTP calls can both run the full lifecycle in tests.

## Phase 3: CLI

A thin client for the REST API. Commands (names to finalize):

```
todo add <title> [--notes] [--summary] [--context-file] [--project] [--tag] [--kind handoff] [--for <agent>]
todo ls [--all | --project <p>] [--kind] [--status] [--search <q>] [--json]
todo show <id> [--json]
todo pull <id>                 # prints the brief and sets status
todo context <id> [--file | --stdin] [--append]
todo progress <id> <step> [note]
todo done <id> --note "<what was done and where>"
todo update <id> --status <status>   # `todo status` (no id) shows the install: server, mode, agents
todo convert <id> --to todo|handoff
todo handoff [--for <agent>]   # create a handoff from the current repo state (see Phase 4)
todo projects
todo export [--format md|json]
todo server start|stop|status  # manage the local server
todo mcp                       # stdio bridge for agents that can't connect by URL
todo setup <agent|all>         # configure agents (built; see Phase 6)
todo config show | set …       # database, user name (built)
todo uninstall [--delete-data] # remove agent entries and CLI link (built)
```

- [ ] Server URL and token from the config file, `TODO_FOR_AI_URL` / `TODO_FOR_AI_TOKEN`, or `--server <url>`.
- [ ] If the configured server is local and not running, start it.
- [ ] Detect the current project from the git remote and send it with requests.
- [ ] Author: human by default; `TODO_FOR_AI_AUTHOR=agent:codex` lets agents that call the CLI identify themselves.
- [ ] `todo pull <id> | <agent>` works as a pipe; `--json` output on read commands.
- [ ] `todo mcp` bridge: speaks MCP over stdio to the agent and forwards to the server.
- [ ] Tests for the main commands against a test server.

**Done when:** every operation works from the terminal against the local server, and the same CLI works against a server at another URL.

## Phase 4: Handoff flow

- [ ] Handoff template in `context.md`: done / left / current state / how to continue / gotchas.
- [ ] `todo handoff` captures git state as text: branch, last commit, files with uncommitted changes.
- [ ] Uncommitted work (DESIGN §8): by default, just recorded, since the next agent usually works in the same folder. Agent instructions explain when to commit to a `wip/<item-id>` branch instead (next agent works elsewhere) and to record the branch name.
- [ ] Pickup: `pull_item` on a handoff → `picked_up` with "picked up by X" in progress, plus the recorded git state (and WIP branch, if any) in the brief.
- [ ] Convert an unclaimed handoff into a to-do.
- [ ] End-to-end tests: (a) same folder: agent A hands off with uncommitted changes, agent B pulls and continues; (b) WIP branch: agent B checks out the branch from the handoff.

**Done when:** half-finished work moves between two agents on the same machine, in both cases.

## Phase 5: Installer and background service

- [ ] **macOS app** that bundles the `todo` binary, puts the CLI on the PATH, and sets up MCP for agents.
- [x] ~~Connection mode setting: local or remote.~~ Removed on 2026-12-23; the app always runs its own server.
- [ ] Signed and notarized `.dmg`, plus clean uninstall.
- [ ] *(V2: Windows app.)*
- [ ] First run: create the data folder, database, config file, and access token.
- [ ] Upgrades keep data and run database migrations safely.
- [ ] Manual test on each OS: install → server running after reboot → CLI works → uninstall.

**Done when:** a new user installs the app on their OS and `todo ls` works without any other setup.

## Phase 6: Agent integrations (plugins/connectors)

For each agent: server URL + token, instructions, slash commands where supported, and a setup guide.

- [ ] **Claude Code** plugin: MCP server by URL, `/save-for-later`, `/pull`, `/handoff`.
- [ ] **Codex**: MCP config entry + `AGENTS.md` snippet.
- [ ] **Antigravity**: MCP config + instructions (or the `todo mcp` bridge, depending on Phase 0 research).
- [x] `todo setup <agent>`: adds the `todo mcp` bridge to Claude Code, Codex or Antigravity (`--remove`, `--status`). Formats in `docs/research/agents.md`.
- [ ] Manual test in each agent: capture → pull in another agent → handoff back.

**Done when:** a new user can connect each of the three agents in under five minutes using the docs.

## Phase 7: Hardening and V1 release

- [ ] Many clients at once: several agents and the CLI using the server together (load tests).
- [ ] Backup/export and restore.
- [ ] Logging for the server, and a `todo server status` that shows problems clearly.
- [ ] Security review: token handling, Origin/Host checks, listening on 127.0.0.1 only.
- [ ] Smoke test against a server on another machine (by URL) to confirm the design works for future hosting.
- [ ] Docs: README update, quick start, data model, REST API and MCP tool reference, per-agent guides.
- [ ] Release `1.0.0` installers.
- [ ] Dogfood: use it to manage the remaining work on this project.

## V1 definition of done

- [ ] Installing the **macOS app** gives the **CLI**, MCP for agents, and either a **local background server** or a connection to a **server URL**.
- [ ] Agents connect **by URL (MCP over HTTP)**; the CLI uses the **REST API**; both go through the same server and database.
- [ ] To-dos and handoffs work end to end.
- [ ] Lists show **title + summary**; full context only on request.
- [ ] Context is **versioned**; progress is **append-only** with a required final note.
- [ ] Every write records its **author**.
- [ ] Items can belong to a **project** found from the git remote, or stand alone.
- [ ] Context is **text only**; files are mentioned by path. No uploads.
- [ ] Requests need the **local access token**.
- [ ] Setup guides work for **Claude Code, Codex, and Antigravity**.

## After V1

See DESIGN §10: **hosted server** (accounts, TLS, handoffs across machines, use from claude.ai / ChatGPT / mobile), **attachments** (images, video, audio, files, handoff patches), team collaboration and RBAC, web UI, semantic search, staleness checks, secret redaction, sub-tasks and dependencies.

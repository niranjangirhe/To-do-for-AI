# To-do for AI: Plan from 0 to V1

This plan builds what [DESIGN.md](./DESIGN.md) describes. Each phase ends with something that works and can be tested.

**V1 goal:** a local-first tool where Claude Code, Codex, and Antigravity can create, list, pull, update, and complete **to-dos** and **handoffs**, with titles, notes, summaries, versioned **text** context (Markdown; no file uploads in V1), and append-only progress, through an **MCP server**, a **CLI**, and per-agent **plugins**.

---

## Phase 0: Foundations

**Decisions**
- [ ] Choose the tech stack. *Recommendation:* TypeScript on Node.js (best MCP SDK support, easy `npx` install, cross-platform), for the CLI and MCP server.
- [ ] Choose where items are stored (DESIGN §12): one SQLite database, Markdown files in each repo, or both.
- [ ] Confirm the "Proposed for V1" items in DESIGN.md §11 (inbox, search, export, context editing, questions for the human, duplicate check, priority, templates, one-step start).
- [ ] Choose a license.

**Research spikes** (write up findings in `docs/research/`)
- [ ] **Plugin/connector format for each agent**: how MCP servers are configured, and how slash commands / instructions are packaged for Claude Code, Codex, and Antigravity.

**Repo setup**
- [ ] Project skeleton, linting/formatting, test runner, CI (lint + test on macOS/Windows/Linux).

**Done when:** decisions are recorded, the research notes exist, and CI runs on an empty project.

## Phase 1: Core library and storage

- [ ] Data model from DESIGN §2: `Item` (`kind`, title, notes, summary, status, project, tags, `for`, audit fields), `Project`, `ContextVersion`, `ProgressEntry`, `Author`.
- [ ] Storage as chosen in Phase 0 (current plan: SQLite schema + migrations); store at `~/.todo-for-ai/` (can be overridden with an environment variable for tests).
- [ ] Rules enforced in the core, not in each interface:
  - summary required for agent writes, with a length limit
  - valid statuses per `kind`
  - progress is append-only; first entry is automatic; a final note is required when marking done
  - every context edit creates a new version
  - every write records its author
- [ ] Operations: create, get, list (filters: project / kind / status / text search; summary-only results), update fields, update context (replace / append), add progress, set status, complete, delete.
- [ ] Projects: create/list; **detect the project from the git remote** of the current directory.
- [ ] Convert between to-do and handoff.
- [ ] Unit tests for all of the above.

**Done when:** the core library passes tests for the full item lifecycle with no interface on top.

## Phase 2: CLI

Commands (names to finalize):

```
todo add <title> [--notes] [--summary] [--context-file] [--project] [--tag] [--kind handoff] [--for <agent>]
todo ls [--all | --project <p>] [--kind] [--status] [--search <q>] [--json]
todo show <id> [--json]
todo pull <id>                 # prints the brief and sets status
todo context <id> [--file | --stdin] [--append]
todo progress <id> <step> [note]
todo done <id> --note "<what was done and where>"
todo status <id> <status>
todo convert <id> --to todo|handoff
todo handoff [--for <agent>]   # create a handoff from the current repo state (see Phase 4)
todo projects
todo export [--format md|json]
todo mcp                       # start the MCP server
todo setup <agent>             # install the integration (see Phase 5)
```

- [ ] Author for CLI writes: human by default; an environment variable (e.g. `TODO_FOR_AI_AUTHOR=agent:codex`) lets agents that call the CLI identify themselves.
- [ ] `todo pull <id> | <agent>` works as a pipe.
- [ ] `--json` output on read commands for scripting.

**Done when:** every core operation is usable from the terminal, with tests for the main commands.

## Phase 3: MCP server

- [ ] Local stdio server (`todo mcp`) using the shared core and store.
- [ ] Tools:
  - `list_items`: summary-only results; filters for project (defaults to the detected project), all, kind, status, search
  - `get_item`: full item; option to leave out context or progress
  - `create_item`: to-do or handoff; summary required
  - `update_item`: title, notes, summary, tags, project, status
  - `update_context`: replace or append; creates a new version
  - `add_progress`
  - `pull_item`: brief + file paths + status change
  - `complete_item`: final note required
  - `list_projects`
- [ ] Author detected from the MCP client's name (`claude-code`, `codex`, ...), with an explicit override.
- [ ] **Server instructions** for agents: when to create items (user asks to save for later; out-of-scope findings; before a session ends with work left), how to write a good summary and context, mention files by path instead of pasting their contents, keep summaries current, always finish with a final note.
- [ ] MCP prompts: `save-for-later`, `pull`, `handoff`.
- [ ] Integration tests with an in-memory MCP client.

**Done when:** an MCP client can run the full lifecycle (create → list → pull → progress → complete) in tests.

## Phase 4: Handoff flow

- [ ] Handoff template in `context.md`: done / left / current state / how to continue / gotchas.
- [ ] Capture git state automatically as text: branch, last commit, `git status`.
- [ ] Uncommitted work: the handing-off agent commits it to a WIP branch (e.g. `wip/<item-id>`), and the branch name is recorded in the context. Instructions tell agents to do this.
- [ ] Pickup: `pull_item` on a handoff → `picked_up` with "picked up by X" in progress, and instructions for checking out the WIP branch.
- [ ] Convert an unclaimed handoff into a to-do.
- [ ] End-to-end test: agent A creates a handoff with a WIP branch; agent B pulls it, checks out the branch, and completes it.

**Done when:** half-finished work, including uncommitted changes via a WIP branch, moves between two agents on the same machine.

## Phase 5: Agent integrations (plugins/connectors)

For each agent: MCP configuration, instructions, slash commands where supported, and a setup guide.

- [ ] **Claude Code** plugin: MCP server, `/save-for-later`, `/pull`, `/handoff`.
- [ ] **Codex**: MCP config entry + `AGENTS.md` snippet.
- [ ] **Antigravity**: MCP config + instructions.
- [ ] `todo setup <agent>`: writes or prints the config for that agent.
- [ ] Manual test in each agent: capture → pull in another agent → handoff back.

**Done when:** a new user can connect each of the three agents in under five minutes using the docs.

## Phase 6: Hardening and V1 release

- [ ] Concurrency: CLI and several MCP servers writing to the same database (WAL mode, busy timeouts, tests).
- [ ] Backup/export and safe schema migrations between versions.
- [ ] Error messages that agents can act on (e.g. "summary is required").
- [ ] Docs: README update, quick start, data model, MCP tool reference, per-agent guides.
- [ ] Packaging and install (e.g. `npx todo-for-ai` / npm), version `1.0.0`.
- [ ] Dogfood: use it to manage the remaining work on this project.

## V1 definition of done

- [ ] To-dos and handoffs work end to end through **CLI and MCP**.
- [ ] Lists show **title + summary**; full context only on request.
- [ ] Context is **versioned**; progress is **append-only** with a required final note.
- [ ] Every write records its **author**.
- [ ] Items can belong to a **project** detected from git, or stand alone.
- [ ] Context is **text only**; files are mentioned by path. No uploads.
- [ ] Setup guides work for **Claude Code, Codex, and Antigravity**.

## After V1

See DESIGN §10: **attachments** (images, video, audio, files, handoff patches), sync and hosted server (use from claude.ai / ChatGPT / mobile, handoffs across machines), web UI, semantic search, staleness checks, secret redaction, teams and RBAC, sub-tasks and dependencies.

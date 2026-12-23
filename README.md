# To-do for AI

> A to-do list that you **and** your AI agents share, where each to-do can carry the full context needed to do the work later.

**Status:** pre-alpha. The server, MCP bridge, web viewer and Mac app are being built. See [Repository layout](#repository-layout) to find your way around the code.

---

## The idea

A normal to-do app stores a **title** and maybe a short **note**:

```
[ ] Book hospital appointment
    Dr. Rao, City Hospital, around 10am on Tuesday
```

That note is enough for a person. It isn't enough for an AI agent.

When you're working with an AI coding agent (Claude Code, Codex, Antigravity, …) and get an idea you can't act on yet, such as a feature for next month, the useful part isn't the title. It's the **context** from that moment:

- why you want it
- what you and the agent already discussed and decided
- which files, APIs, and constraints are involved
- the approaches you considered and rejected
- what "done" looks like

Today that context is lost when the chat ends. **To-do for AI** keeps it.

```
[ ] Add offline sync to the mobile app            ← title (for humans)
    Do it after the v2 release.                   ← note (for humans)
    ┌──────────────────────────────────────────┐
    │ Context pack (for AI)                    │  ← can be long and structured
    │ • goal, motivation, constraints          │
    │ • decisions made + alternatives rejected │
    │ • relevant files / symbols / endpoints   │
    │ • acceptance criteria                    │
    │ • excerpts from the original session     │
    └──────────────────────────────────────────┘
```

When you're ready to do the work, you pull the to-do into any agent and it starts with all of that context instead of a blank chat.

## How it works

### 1. Capture: "note this down for later"

You're in a session with your agent:

> "We won't do offline sync until after v2, but save everything we just worked out as a to-do."

The agent calls To-do for AI (through MCP, the CLI, or the API) and creates a to-do with:

- a short **title** and a human-readable **note**
- a **context pack**: a detailed, structured write-up the agent produces from the conversation and the codebase

You can also create to-dos yourself in the app, like any other to-do, and optionally attach context.

### 2. Park

The to-do sits in your list with due dates, tags, priority, and project like any other task. You can read the note at a glance and open the full context when you want to.

### 3. Pull: "let's do this now"

Weeks later, in any supported agent:

> "Pull the offline sync to-do and let's start."

The agent fetches the to-do with its context pack and picks up where the earlier session stopped. The context can come from a different agent than the one doing the work: capture with Claude Code, carry it out with Codex.

### 4. Update & close

As work proceeds, the agent can append progress notes, record new decisions, split the to-do into sub-tasks, and mark it done, so the to-do stays an accurate record for you and the next agent.

## Core concepts

| Concept | Description |
|---|---|
| **To-do** | A task with title, note, status, due date, priority, tags, and project. Shared by people and agents. |
| **Context pack** | Long-form structured context attached to a to-do: summary, goals, decisions, constraints, references (files, URLs, commits), acceptance criteria, open questions, and raw excerpts. Versioned. |
| **Project** | Groups to-dos, for example per repository or product. Can be linked to a git remote so agents find the right to-dos automatically. |
| **Activity log** | Append-only history of who (a person or which agent) created, edited, pulled, or completed a to-do. |
| **Author** | Every change records whether it came from a person or an agent, and which one. |

### Sketch of a to-do

```jsonc
{
  "id": "td_8f2k",
  "title": "Add offline sync to the mobile app",
  "note": "Do it after the v2 release.",
  "status": "open",              // open | in_progress | blocked | done
  "project": "acme-mobile",
  "tags": ["feature", "sync"],
  "due": "2027-02-01",
  "created_by": { "type": "agent", "name": "claude-code" },
  "context": {
    "version": 3,
    "summary": "Queue writes locally and reconcile on reconnect…",
    "goals": ["…"],
    "decisions": [{ "decision": "Use last-write-wins per field", "why": "…" }],
    "rejected": [{ "option": "CRDTs", "why": "too heavy for v1" }],
    "references": [
      { "type": "file", "path": "src/data/store.ts" },
      { "type": "url",  "href": "https://…" }
    ],
    "acceptance_criteria": ["…"],
    "open_questions": ["…"],
    "transcript_excerpts": ["…"]
  }
}
```

## Interfaces

To-do for AI should work with whatever agent you use, so it offers several ways in, all backed by the same store:

- **MCP server**: native tools for Claude Code, Codex, Antigravity, Cursor, and other MCP clients (`create_todo`, `list_todos`, `get_todo`, `pull_todo`, `update_context`, `complete_todo`, …).
- **CLI**: `todo add`, `todo ls`, `todo pull <id>`, `todo done <id>`. Useful for scripts and for agents that work best with shell commands.
- **HTTP API**: for integrations, other apps, and a sync server.
- **Human UI**: a clean to-do app (web first, then mobile) where people manage the same list and read or edit the context.

### Where your list is kept

By default on your own computer: the app runs a small private Postgres database in its data folder (`postgres/`). There is nothing to set up, it works offline, and only programs on your computer can reach it.

Setup asks where to keep it. You can change that later in **Settings › Your List** (**Your list** on Windows):

- **Only on this Mac** or **this PC**: the default.
- **Online, for all your devices**: an online Postgres database you own, such as Neon or Supabase. Paste the address your provider shows, press **Test Connection**, then **Use This List…**. The app asks whether to bring your to-dos along.

From a terminal, the same is done with these commands (they read the address from standard input, so it doesn't end up in your shell's history or the process list):

```sh
todo config test database online --stdin   # changes nothing
todo config set database online --stdin    # tests, saves and restarts the server
todo config set database local             # back to this computer
todo copy --from local --dry-run           # what would be copied into the list in use
todo copy --from local
```

With `--to online` or `--to local`, `todo copy` copies out of the list in use instead.

About an online list:

- The connection is always encrypted, also to a Postgres you host yourself.
- On Supabase, use the **Session pooler** address; the direct one needs IPv6.
- It is a separate list. Switching never deletes anything, and copies to-dos only if you choose that. If the new list doesn't open, the old setting is put back.
- **Copying happens once**; it doesn't keep two lists in step. Either everything is copied or nothing. Only to-dos that aren't there yet are copied: one copied before is recognised even if it was edited since, and so is one that says exactly the same (title, summary, notes, status, project and context). What is already there stays as it is.
- If the database can't be reached, the app and `todo status` say so and the server keeps trying. It never falls back to the local list.
- Changes made on another device show up by themselves while you use the list. After about five quiet minutes some databases (Neon) go to sleep, and the live connection ends so that they can; you see what changed when you return to the list. That goes for notifications too. Every device needs a version that does this.
- On Supabase, live changes need the Session pooler address (port 5432), not the transaction pooler (port 6543).
- Anyone with the address can read and change the whole list, so this is for one person's devices.
- The address, with its password, is kept in `config.toml` in the data folder, readable only by you. It is never shown again, logged or sent to the web page.

### Uninstalling the Mac app

Use **Settings › General › Uninstall…**. It stops the server and takes it out of Login Items, removes To-do for AI from Claude Code, Codex and Antigravity, removes the `todo` command (an admin password may be needed for `/usr/local/bin/todo`), and moves the app to the Trash. Your items stay in `~/Library/Application Support/todo-for-ai/` unless you tick "Also delete all my items, settings and logs".

Without the app, `todo uninstall` does the same from a terminal (`--delete-data` to delete the items too). If you only drag the app to the Trash, macOS removes the login item, but agents keep an entry pointing at a `todo` that no longer exists. Remove those with `claude mcp remove todo-for-ai`, or by deleting the `todo-for-ai` entry in `~/.codex/config.toml` and `~/.gemini/config/mcp_config.json`, plus `sudo rm /usr/local/bin/todo`.

### The Windows app

Download `To-do-for-AI-<version>-windows-setup.exe` from the [latest release](https://github.com/niranjangirhe/To-do-for-AI/releases/latest) and run it. It installs for your user only (no admin password) and puts To-do for AI in the Start menu and the tray. The first window sets up the server, the `todo` command and your agents, and asks where to keep your list. The installer isn't signed yet, so Windows shows "Windows protected your PC" the first time: choose **More info › Run anyway**.

The app updates itself from GitHub releases. Your items are kept in `%LOCALAPPDATA%\todo-for-ai`.

To uninstall, use **Settings › General › Uninstall…** (tick the box to delete your items too), or remove "To-do for AI" in Windows Settings › Apps, which keeps your items. Both stop the server and its database, remove the startup task, the `todo` command and the To-do for AI entry in each agent.

## Repository layout

Everything ships as **one Go program, `todo`**: it runs the local server, the MCP bridge agents launch, and the CLI. The apps sit on top of it.

```
cmd/todo/            The `todo` program's entry point and commands (serve, mcp, setup, open, …)
internal/            The Go code behind it (only this repo can import it)
  core/                Business rules: items, projects, handoffs, search
  store/               Postgres schema, migrations and connections
  localpg/             Runs the private Postgres that keeps the list on this computer
  pgtest/              Gives tests a real Postgres
  tools/fetchpg/       Downloads and trims the Postgres we bundle
  server/              HTTP server that wires everything together
  api/                 REST API at /api/v1 (viewer, CLI, Mac app)
  mcpserver/           MCP tools and instructions for agents
  bridge/              `todo mcp`: stdio bridge that forwards to the server
  localserver/         Starts the local server and keeps it on the right version
  auth/                Access tokens and browser sign-in links
  config/              config.toml (port, token, database)
  filelock/            lets one process at a time write a file
  agents/              Adds To-do for AI to Claude Code, Codex and Antigravity
  webui/               Serves the built viewer from inside the binary
  testutil/            Test helpers
apps/
  viewer/            Web viewer (React + Vite). Built into internal/webui/static/app and embedded in `todo`
  mac/               Mac menu-bar app (Swift). Bundles `todo` and runs it as a launchd service
marketing-website/   Public website (React + Vite), deployed to GitHub Pages on its own
docs/                Design docs and plans
scripts/             Build scripts (build-mac-app.sh)
```

Build outputs are not committed: `build/` (Postgres), `todo` (the binary) and `dist/` (the Mac app) in the root, and `internal/webui/static/app/`.

### Building

| Command | What it does |
|---|---|
| `make build` | Builds the viewer, then `./todo` with the viewer embedded |
| `make postgres` | Downloads the Postgres we bundle into `build/postgres/` (once) |
| `make test` | Runs the Go tests, against that Postgres |
| `make install` | Builds and installs `todo` to `~/.local/bin` |
| `make dev-web` | Runs the viewer with live reload, using the local server's API |
| `make mac-app` | Builds `dist/To-do for AI.app` |

Plain `go build ./cmd/todo` also works without Node: it embeds a placeholder page instead of the viewer.

Releases are made by pushing a version tag (`git tag v0.2.0 && git push origin v0.2.0`); see [docs/RELEASING.md](docs/RELEASING.md).

## Design principles

1. **People and agents are both first-class.** It should be pleasant to use as a plain to-do app, and every operation is available to agents.
2. **Context is the product.** Rich, structured, versioned context that is easy for agents to write and to read later.
3. **Agent-agnostic.** No lock-in to one vendor. Capture in one agent, carry out in another.
4. **Beyond one repo.** To-dos can belong to a repository, but they don't have to. Your list spans projects, and personal tasks can live alongside them.
5. **Local-first, your data.** Works offline with a local store; sync is optional. Export to plain Markdown/JSON at any time.
6. **Token-aware.** Agents can fetch a short summary first and load the full context only when needed.

## Prior art (and how this differs)

I looked for existing tools as of December 2026. The space is active, and several projects overlap with parts of this idea:

| Project | What it is | Overlap | Difference |
|---|---|---|---|
| [Backlog.md](https://github.com/MrLesk/Backlog.md) | Markdown task files + Kanban in a git repo, with CLI, web UI, and MCP for Claude Code / Codex / Gemini / Cursor | Very close: agent-managed tasks with rich descriptions | Repo-scoped project board; not a personal, cross-project to-do app built around saving context |
| [Beads](https://github.com/steveyegge/beads) | Git-synced, dependency-aware issue graph as "memory" for coding agents | Persistent agent memory between sessions | Built mainly for the agent's own work queue, not people's to-do lists |
| [Taskmaster AI](https://github.com/eyaltoledano/claude-task-master) | Parses PRDs into task trees via MCP | Agent-created tasks | Focused on planning or splitting a spec now, not saving an idea for later |
| [Shrimp Task Manager](https://mcpservers.org/servers/cjo4m06/mcp-shrimp-task-manager) | MCP task planner with memory across sessions | Agent task memory | Agent-workflow tool; no human to-do experience |
| [ai-todo](https://github.com/fxstein/ai-todo) | MCP server that keeps tasks in a `TODO.md` in the repo | Persistent agent tasks | Lightweight; little structured context |
| [mindpm](https://mcpservers.org/servers/umitkavala/mindpm), [Task Orchestrator](https://mcpservers.org/en/servers/jpicklyk/task-orchestrator) | SQLite / work-item-graph MCP servers for project memory | Persistent context for agents | Developer project-management tools rather than a to-do app |
| Linear / Jira / Todoist + MCP | Human trackers with MCP connectors | People and agents share one list | Built for people; no structured context for agents |

**The gap To-do for AI aims to fill:** a to-do app for people that agents can use too, where saving a large, structured context now and handing it to any agent later is the main feature, and which isn't limited to a single repository.

## Roadmap (draft)

- [ ] **v0.1 – Core:** data model, local store, CLI
- [ ] **v0.2 – MCP server:** create / list / get / pull / update / complete; setup guides for Claude Code, Codex, Antigravity
- [ ] **v0.3 – Context packs:** schema, versioning, summary-first retrieval, Markdown export
- [ ] **v0.4 – Human UI:** web app for managing to-dos and reading/editing context
- [ ] **v0.5 – Sync & API:** optional server, auth, multi-device
- [ ] **Later:** mobile app, reminders, sharing with teammates, linking to git repos/branches/PRs, importing from Backlog.md / GitHub Issues

## Open questions

- Storage: a single local DB, files in a folder (git-friendly), or both?
- How should a context pack be structured: fixed schema, free-form Markdown, or a mix?
- How do we keep context fresh when the codebase changes between capture and pull (staleness checks against referenced files/commits)?
- Privacy: what may be stored from transcripts, and how are secrets redacted?
- Tech stack (TypeScript vs. Python vs. Go) for the CLI + MCP server.

## Contributing

Ideas and feedback are welcome. Open an issue to discuss.

## License

TBD.

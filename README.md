# Fetchup

> A to-do list that you **and** your AI agents share, where each to-do can carry the full context needed to do the work later. Formerly To-do for AI.

**[Website](https://fetchup.dev/)** · **[Guides](https://fetchup.dev/guides/)** · **[Download for Mac or Windows](https://github.com/niranjangirhe/To-do-for-AI/releases/latest)**

![The Mac app: to-dos grouped into Needs you, Running and Ready to start, with a question from Claude Code waiting for an answer](marketing-website/public/screenshots/mac-main.webp)

## Install

**Mac** (macOS 14 or later, Apple Silicon or Intel)

1. Download `Fetchup-<version>.dmg` from the [latest release](https://github.com/niranjangirhe/To-do-for-AI/releases/latest) and drag **Fetchup** into Applications.
2. Open it and click **Set Up**.

**Windows** (10 or 11)

1. Download `Fetchup-<version>-windows-setup.exe` from the [latest release](https://github.com/niranjangirhe/To-do-for-AI/releases/latest) and run it. It isn't signed yet: if Windows shows "Windows protected your PC", choose **More info › Run anyway**.
2. Follow the setup window.

Setup connects Claude Code, Codex, Antigravity and Antigravity IDE, installs the `todo` command, and asks where to keep your list. Both apps update themselves.

### Without the app (Mac or Linux, from source)

You can also run Fetchup without the desktop app and use the list in your browser. There is no ready-made download for this yet, so you build it yourself. You need Git, `make`, [Go](https://go.dev/dl/) 1.27 or later and [Node](https://nodejs.org) 22.12 or later.

```sh
git clone https://github.com/niranjangirhe/To-do-for-AI.git
cd To-do-for-AI
make install      # puts todo in ~/.local/bin, with its own Postgres in ~/.local/lib/todo-for-ai
todo setup all    # connects the agents you have installed
todo open         # opens your list in the browser
```

If `todo` isn't found, add `~/.local/bin` to your `PATH`.

- **It runs on your computer only.** This isn't a website you can sign in to from elsewhere. To use one list on several computers, see [Where your list is kept](#where-your-list-is-kept).
- **The server doesn't start at login.** It starts when you run `todo open` or when an agent needs it. `todo server stop` stops it.
- **It doesn't update itself.** Run `git pull` and `make install` again, then `todo open`.
- **What only the apps have:** the menu bar or tray panel, Quick Add from anywhere, and desktop notifications.
- **To remove it:** run `todo uninstall`, then `rm -rf ~/.local/bin/todo ~/.local/lib/todo-for-ai`. Your to-dos are kept unless you add `--delete-data`.

Don't install this next to the Mac app: they would share one list and one server.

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

Today that context is lost when the chat ends. **Fetchup** keeps it.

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

### 1. Save it for later

You're in a session with your agent:

> "We won't do offline sync until after v2, but save everything we just worked out as a to-do."

The agent creates a to-do with a short title and summary, and writes the context: goals, decisions, rejected options, files, and what "done" means. You can also add to-dos yourself, in the app, with Quick Add from anywhere, or with `todo add`.

### 2. Pick it up in any agent

Weeks later, choose **Copy Prompt** in the app and paste it into an agent:

> Start the to-do td_8f2k3x

The agent gets the to-do with its full context and carries on. It doesn't have to be the agent that saved it: save with Claude Code, carry it out with Codex.

### 3. Answer when an agent asks

When an agent needs a decision from you, it asks a question on the to-do. The to-do moves to **Needs you** and you get a notification with a reply box. A to-do can hold several questions; you answer each on its own and can change an answer later. The agent can go on with the rest meanwhile, and every other agent sees the answers too.

An answer doesn't wake an agent that has stopped, so the app offers the prompt to paste when you want the work to continue.

### 4. Split work between agents

"Three agents should build this: front end, back end and deployment." The agent makes a to-do for each part and links them. Whoever opens one sees the others and their status, and looks there before asking you. Links only inform; they don't block or order anything.

### 5. Hand off unfinished work

Out of usage halfway through? Ask your agent for a handoff. It writes down what's done, what's left and where the code is, so another agent can continue.

## What's in a to-do

| Part | What it is |
|---|---|
| **Title and notes** | For you: short and readable at a glance. |
| **Summary** | For agents: a few sentences, so they can find the right to-do without reading them all. |
| **Context** | For agents: Markdown with everything needed to do the work. Every version is kept. |
| **Questions** | What agents ask you, with your answers. |
| **Links** | The to-dos it belongs with: parent, child, comes after or before, related. |
| **Progress** | Steps added as the work goes on. Nothing is overwritten. |
| **Status, priority, tags** | A to-do is open, in progress, blocked (needs you), done or cancelled. |
| **Project** | Usually one per repository, linked to its git remote so agents find the right to-dos. |
| **Author** | Every change records whether you or an agent made it, and which chat it came from. |

## Ways to use it

- **Mac and Windows apps**: native windows, a menu bar or tray panel, Quick Add (⌃⌥Space on Mac, Win+Alt+N on Windows) and notifications.
- **Web page**: `todo open` shows the same list in your browser, with a command palette (⌘K or Ctrl+K).
- **MCP server**: the tools agents use are `create_item`, `list_items`, `get_item`, `pull_item`, `update_item`, `update_context`, `add_progress`, `ask_question`, `answer_question`, `complete_item` and `list_projects`. Setup adds it to the agents above, with a short [guide](internal/agents/skill/SKILL.md) that teaches them to use the list well. In another MCP client, add a server that runs `todo mcp --agent <name>`.
- **Terminal**: `todo add "Title" --summary "…"`, `todo status`, `todo setup all` and more; `todo help` lists them.
- **REST API**: at `/api/v1` on the local server, with the access token from `config.toml`.

### Where your list is kept

By default on your own computer: the app runs a small private Postgres database in its data folder (`postgres/`). There is nothing to set up, it works offline, and only programs on your computer can reach it.

Setup asks where to keep it. You can change that later in **Settings › Your List** (**Your list** on Windows):

- **Only on this Mac** or **this PC**: the default.
- **Online, for all your devices**: an online Postgres database you own, such as Neon or Supabase. Paste the address your provider shows, press **Test Connection**, then **Use This List…**. The app asks whether to bring your to-dos along.

From a terminal, the same is done with these commands (they read the address from standard input, so it doesn't end up in your shell's history or the process list):

```sh
todo config test database online --stdin   # changes nothing
todo config set database online --stdin    # tests, saves and restarts the server
todo sync                                  # exchange changes with the online list now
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
- The app keeps a copy of it on each computer, so it is as fast as a local list and also works without a connection. What you change is sent in the background, and what waits is shown at the bottom left. If a to-do you changed was deleted on another device meanwhile, the app asks whether to restore it. `todo sync` exchanges changes right away. This copy is not the list "Only on this Mac": that one stays separate.
- A new version can change how the list is stored. Older versions then can't open it, so update the app on all your devices. A backup is saved first, in `backups/` in the data folder.
- Changes made on another device show up by themselves while you use the list. After about five quiet minutes some databases (Neon) go to sleep, and the live connection ends so that they can; you see what changed when you return to the list. That goes for notifications too. Every device needs a version that does this.
- On Supabase, live changes need the Session pooler address (port 5432), not the transaction pooler (port 6543).
- Anyone with the address can read and change the whole list, so this is for one person's devices.
- The address, with its password, is kept in `config.toml` in the data folder, readable only by you. It is never shown again, logged or sent to the web page.

### Uninstalling the Mac app

Use **Settings › General › Uninstall…**. It stops the server, takes the server and the app out of Login Items, removes Fetchup from Claude Code, Codex and Antigravity, removes the `todo` command (an admin password may be needed for `/usr/local/bin/todo`), and moves the app to the Trash. Your items stay in `~/Library/Application Support/todo-for-ai/` unless you choose **Delete everything**.

Without the app, `todo uninstall` does the same from a terminal (`--delete-data` to delete the items too). If you only drag the app to the Trash, macOS removes the login items, but agents keep an entry pointing at a `todo` that no longer exists. Remove those with `claude mcp remove todo-for-ai`, or by deleting the `todo-for-ai` entry in `~/.codex/config.toml` and `~/.gemini/config/mcp_config.json`, plus `sudo rm /usr/local/bin/todo`.

### The Windows app

The [installer](#install) works for your user only (no admin password) and puts Fetchup in the Start menu and the tray. The first window sets up the server, the `todo` command and your agents, and asks where to keep your list.

The app updates itself from GitHub releases. Your items are kept in `%LOCALAPPDATA%\todo-for-ai`.

To uninstall, use **Settings › General › Uninstall…** (tick the box to delete your items too), or remove "Fetchup" in Windows Settings › Apps, which keeps your items. Both stop the server and its database, remove the startup task, the `todo` command and the Fetchup entry in each agent.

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
  agents/              Adds Fetchup to Claude Code, Codex and Antigravity
  webui/               Serves the built viewer from inside the binary
  testutil/            Test helpers
apps/
  viewer/            Web viewer (React + Vite). Built into internal/webui/static/app and embedded in `todo`
  mac/               Mac app (Swift). Bundles `todo` and runs it as a launchd service
  windows/           Windows app (C#, WPF). Bundles `todo` and runs it as a scheduled task
marketing-website/   Public website (React + Vite), deployed to GitHub Pages on its own
docs/                Design docs and plans
scripts/             Build and release scripts for both apps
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
| `make mac-app` | Builds `dist/Fetchup.app` |

Plain `go build ./cmd/todo` also works without Node: it embeds a placeholder page instead of the viewer.

Releases are made by pushing a version tag (`git tag v0.2.0 && git push origin v0.2.0`); see [docs/RELEASING.md](docs/RELEASING.md).

## Design principles

1. **People and agents are both first-class.** It should be pleasant to use as a plain to-do app, and every operation is available to agents.
2. **Context is the product.** Rich, structured, versioned context that is easy for agents to write and to read later.
3. **Agent-agnostic.** No lock-in to one vendor. Capture in one agent, carry out in another.
4. **Beyond one repo.** To-dos can belong to a repository, but they don't have to. Your list spans projects, and personal tasks can live alongside them.
5. **Local-first, your data.** Works offline on your own computer; an online database is optional, and it is yours.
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

**The gap Fetchup aims to fill:** a to-do app for people that agents can use too, where saving a large, structured context now and handing it to any agent later is the main feature, and which isn't limited to a single repository.

## What's next

Planned for 0.6:

- several questions on one to-do, each with its own answer
- links between to-dos (related, comes after, part of)
- a guide that teaches agents to use the list well

Later: sharing a list with teammates. Today an online list is for one person's devices.

## Contributing

Ideas and feedback are welcome. Open an issue to discuss.

## License

Fetchup is under the [MIT license](LICENSE). The apps also contain software made by others, under their own licenses. The full texts are in the apps, under **Settings › General › Licenses**:

| Software | License | In |
|---|---|---|
| [PostgreSQL](https://www.postgresql.org) | PostgreSQL License | both apps |
| [Snowball](https://snowballstem.org) | BSD-3-Clause | both apps |
| [OpenSSL](https://www.openssl.org) | Apache-2.0 | both apps |
| [ICU](https://icu.unicode.org) | Unicode License | both apps |
| [libxml2](https://gitlab.gnome.org/GNOME/libxml2) | MIT | both apps |
| [LZ4](https://github.com/lz4/lz4) (library) | BSD-2-Clause | both apps |
| [Zstandard](https://github.com/facebook/zstd) | BSD-3-Clause | both apps |
| [zlib](https://zlib.net) | zlib | both apps |
| [GNU libiconv](https://www.gnu.org/software/libiconv/) | LGPL-2.1-or-later | both apps |
| [GNU gettext](https://www.gnu.org/software/gettext/) (libintl) | LGPL-2.1-or-later | Windows |
| [MIT Kerberos](https://web.mit.edu/kerberos/) | MIT and others | Mac |
| [Sparkle](https://sparkle-project.org) | MIT and others | Mac |
| [Velopack](https://velopack.io) | MIT | Windows |
| [.NET](https://dotnet.microsoft.com) | MIT | Windows |
| Windows SDK for .NET, Visual C++ runtime | Microsoft's terms | Windows |

The Go modules are listed in [go.mod](go.mod) and the web page's packages in [package.json](apps/viewer/package.json).

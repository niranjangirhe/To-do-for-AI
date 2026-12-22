# MCP Server: Build Plan (draft for review)

> **Database superseded:** since 0.2.0 the list is in Postgres, not SQLite. The SQLite parts below are history; see [POSTGRES-PLAN.md](./POSTGRES-PLAN.md).

**Status:** proposal. Nothing here is built yet. Each decision below needs a yes / change from you before code starts.

Scope: the first working slice of V1. That means the **core + SQLite store + MCP server over HTTP**, running as `todo serve`. The REST API and CLI come right after and reuse the same core (PLAN.md Phases 2–3). The design rules come from [DESIGN.md](./DESIGN.md) and stay unchanged.

**Goal for "seamless":** once it's installed, an agent always has the tools, every call is fast, the tools cost very few tokens, and the user never has to fix a token, a port or a config by hand.

---

## 1. Decisions

### 1.1 Language: **Go** (decided 2026-12-20)

The product is an **always-on background program** bundled inside a desktop app (macOS in V1, Windows in V2), plus a **CLI that agents call often**, plus a hosted server version in V2. That shape decides the language more than anything else.

| | **Go** | **TypeScript (Node or Bun)** |
|---|---|---|
| Shipping | One static binary per OS (~15 MB). Cross-compiles from one machine. No runtime to install. | Node: you ship a runtime, or use a single-executable build that's still ~60–100 MB. Bun `--compile` gives one binary, but Bun on Windows is the least tested part. |
| SQLite | `modernc.org/sqlite` is pure Go: no C compiler, no native module per OS/arch. FTS5 included. | `better-sqlite3` is a native module, so it needs a prebuilt build per OS/arch/Node version (a common install failure). `node:sqlite` / `bun:sqlite` avoid that, but are newer. |
| Idle memory (runs all day) | ~10–20 MB | ~50–80 MB |
| CLI startup (agents call `todo …` often) | ~5 ms | ~50–150 ms |
| MCP SDK | Official `modelcontextprotocol/go-sdk` (v1.7, maintained with Google). Supports spec 2026-07-28 down to 2024-11-05, Streamable HTTP, stdio, tools, prompts, instructions. | Official TS SDK, the reference SDK. New spec features land there first. |
| Background service | `kardianos/service`: one library for launchd, systemd and Windows Service. | Several separate tools per OS. |
| Future web UI / sharing types with the marketing site | Separate code (the UI would be TS anyway) | Same language as the web UI |

**Recommendation: Go.** Single binary, no native-module install failures, low idle memory and instant CLI map directly onto "seamless". The TS SDK being first to get new spec features matters less, because we only use tools, prompts and instructions, which are stable.

**If you'd rather stay in TypeScript** (one language with the website and future UI): Node 22+ with the official TS SDK, `node:sqlite`, and a single-executable build. The plan below still applies; only the library names change.

### 1.2 Stack

| Area | Choice | Why |
|---|---|---|
| Go version | 1.24+ | Standard library router supports method + path patterns, so no web framework is needed |
| MCP | `github.com/modelcontextprotocol/go-sdk` v1.7+ | Official; Streamable HTTP + stdio from one server definition |
| HTTP | `net/http` (standard library) | Few dependencies, and `/mcp`, `/api` and `/health` live in one mux |
| Database | SQLite via `modernc.org/sqlite` | Pure Go, cross-compiles, FTS5 for search |
| Migrations | Plain numbered `.sql` files embedded in the binary, applied in a transaction at startup | No migration tool to install; upgrades migrate automatically |
| Search | SQLite **FTS5** over title, notes, summary, context | Fast text search without another service |
| IDs | `td_` + 6 random base32 chars for every item (to-dos and handoffs), retried on collision | Short enough for people to type (`todo pull td_8f2k3x`). One prefix, so converting a to-do to a handoff keeps its id |
| Config | `config.toml` in the OS config folder | Easy for people to read and edit |
| Logging | `log/slog`, JSON lines to a rotating file in the data folder | `todo server status` / `todo doctor` can show recent errors |
| Tests | `go test`, with a real SQLite file in a temp folder, plus MCP client tests against the running server | Tests the same path real agents use |

**Folders** (from `os.UserConfigDir()`): `~/Library/Application Support/todo-for-ai/` on macOS, `%APPDATA%\todo-for-ai\` on Windows, `~/.config/todo-for-ai/` (XDG) on Linux. One folder holds `todo.db`, `config.toml` and `logs/`. Overridable with `TODO_FOR_AI_HOME` (needed for tests).

**Port:** a fixed default, `127.0.0.1:47821` (unlikely to clash, easy to document). Agents have the URL baked into their config, so the port must **not** move silently. If it's taken, the server refuses to start and says so clearly. The user can change it in `config.toml`, and `todo setup` rewrites agent configs.

### 1.3 One binary, several roles

```
todo serve          # the background server: /mcp, /api, /health
todo mcp            # stdio bridge: an agent starts it, it forwards to the server (and starts the server if needed)
todo <command>      # CLI (next phase)
```

Same binary, so versions never drift apart between server, bridge and CLI. The Mac app (and later the Windows app) bundles this binary.

**Connection mode** lives in `config.toml` and is set from the app:

```toml
mode = "local"                       # "local": the app runs `todo serve` on this computer
# mode = "remote"
# server_url = "https://todo.example.com"
# token = "…"
```

`todo mcp` and the CLI read it on every start, so switching between local and remote never means editing agent configs.

### 1.4 MCP surface

**Transport:** Streamable HTTP at `/mcp`, in the SDK's **stateless** mode. The newest spec (2026-07-28) drops the session handshake. Stateless means no session state on the server to lose, so a server restart never breaks an agent that's mid-session. Older clients negotiate down to 2025-11-25 / 2025-06-18 automatically.

**Tools (9, kept deliberately small):**

| Tool | Purpose | Token notes |
|---|---|---|
| `list_items` | Filters: `repo` (git remote), `all`, `kind`, `status`, `query`, `limit`/`cursor` | Returns only `id, kind, title, summary, project, status, updated_at`. Default limit 20. |
| `get_item` | Full item | `include: [notes, context, progress]`, so the agent can skip heavy parts |
| `create_item` | To-do or handoff; `summary` required; `repo` sets the project | Returns `id` plus **possible duplicates** (similar summaries), not the whole item |
| `update_item` | title, notes, summary, tags, project, status | |
| `update_context` | `mode: replace \| append`; each call saves a new version | |
| `add_progress` | Append `{step, note}` | |
| `pull_item` | "Work on this now": returns a ready-to-use brief, sets status, logs pickup | Brief is plain Markdown, ready to act on |
| `complete_item` | Final note required (what was done, and where) | |
| `list_projects` | | |

**Server instructions** (sent once at connect): when to create items, how to write a summary and context, always pass `repo`, mention files by path and never paste their contents, keep the summary current, always finish with a final note. **Target: under ~600 tokens**, because every agent session pays for them.

**Prompts:** `save-for-later`, `pull`, `handoff`. In clients that show them, these become slash commands.

**Errors:** every error says what to do next, e.g. `summary is required for agent writes (max 400 chars). Add a 1–3 sentence summary and retry.` Agents fix those on their own.

### 1.5 Database schema (first cut)

```
projects(id, name, git_remote_normalized UNIQUE, created_at)
items(id, kind, title, notes, summary, status, priority, project_id, for_agent,
      created_by_json, created_at, updated_at, completed_at, current_context_version)
context_versions(item_id, version, body, author_json, created_at)   -- every version kept
progress(id, item_id, at, author_json, step, note)                  -- insert only
tags(item_id, tag)
items_fts  (FTS5 over title, notes, summary, current context)
```

- **WAL mode**, `busy_timeout`, **one writer connection** + a small pool of readers. SQLite serialises writes anyway; doing it in our code means no "database is locked" errors.
- Append-only progress is enforced in the core (no update/delete path exists), plus a trigger as a safety net.

---

## 2. Bottlenecks, and how we handle them

Ordered by how badly each one would hurt "seamless".

### B1. The server isn't running when the agent starts
**Effect:** the agent connects to a dead URL and silently has **no tools**. The user just sees an agent that "forgot" the to-do list.
**Solutions:**
- The installer registers a login service (launchd / systemd user / Windows Service) that restarts the server on crash.
- `todo mcp` (stdio bridge) **starts the server if it's down**, then forwards. Agents that start their own MCP process always work.
- `/health` + `todo doctor`: checks server, port, token, and each agent's config, with a fix for each problem.
- **Open choice:** make the bridge the *default* setup for agents (most robust, the agent starts it), with direct URL as the option. Or the reverse, as DESIGN.md says now. See question Q3.

### B2. Passing the access token differs per agent, and sometimes fails
What I found:
- **Claude Code:** HTTP server with a static `Authorization` header in its config. Fine.
- **Codex:** `url` + `bearer_token_env_var`, i.e. the token must be in an **environment variable**. If Codex is launched from somewhere that doesn't have that variable (a GUI app, a new shell), every call fails with **401**.
- **Antigravity:** `serverUrl` + `headers`. Remote servers are supported, but there are reports of the bearer token **not being sent** on the first request.

**Solutions:** `todo setup <agent>` writes the right config for each agent, so the user never handles the token. For Codex and Antigravity, default to the **stdio bridge** (`todo mcp` reads the token from our own config file, so no env var or header is needed). Use direct URL where it's proven to work. Verify each agent by hand before release (PLAN Phase 6).

### B3. Knowing which agent made a change (author)
With the stateless spec there's no session handshake, so the client's name may not be available on every call.
**Solution:** `todo setup` adds an `X-Todo-Agent: codex` header (or passes `--agent codex` to the bridge). Fall back to client info when the client sends it, then to `agent:unknown`. Tools also accept an explicit `author` override.

### B4. Token cost: tools that are expensive to *have*
Every session in every agent loads the tool list and instructions, even if they're never used. Large tool sets are the main reason users remove MCP servers.
**Solutions:** 9 tools with short descriptions; instructions under ~600 tokens; lists return summaries only, 20 at a time; `get_item` lets the agent skip parts. Measure it: a test fails if the tool list + instructions grow past a set token budget.

### B5. Large context, in both directions
- *Writing:* the agent produces context as output tokens. That's slow and costly if it rewrites the whole thing on each change.
  → `update_context` supports `append`; instructions say "append, don't rewrite" for small changes; size cap (e.g. 64 KB) with a clear error.
- *Reading:* a 30 KB context dropped into a session uses up the agent's context window.
  → Summary first; `get_item` with `include`; `pull_item` returns a brief that puts summary, next steps and acceptance criteria first.

### B6. Agents don't call the tools at the right time
**Effect:** the product only works if agents actually save things when the user says "save this for later", and pull when asked.
**Solutions:** clear server instructions and tool descriptions (the most effective lever); prompts / slash commands for explicit use; a small **eval script** that runs real agents on scripted conversations and checks the right tool was called.

### B7. Finding the right project
Agents send git remotes in different forms: `git@github.com:a/b.git`, `https://github.com/a/b`, `ssh://…`.
**Solution:** normalize to `host/owner/repo` (lowercase, no `.git`, no credentials) before lookup. If a folder has no remote, the item has no project (allowed by DESIGN), and the instructions say so.

### B8. Clutter from agent-created items
**Solution:** duplicate check on `create_item` (FTS match on summary/title in the same project) returns "looks similar to td_x" **without blocking**. The agent decides. The inbox idea (DESIGN §11) can come later if this isn't enough.

### B9. Several agents writing at once
**Solution:** single writer connection + WAL (B1.5). Local load is small (a few agents, a few writes per minute), so this isn't a real bottleneck. A load test in Phase 7 confirms it.

### B10. Other programs on the computer reaching `localhost`
**Solution:** listen on `127.0.0.1` only; token on every request (constant-time compare); reject requests whose `Host` isn't `127.0.0.1:<port>` / `localhost:<port>` (stops DNS-rebinding attacks from web pages) and requests carrying an unexpected `Origin`.

### B11. The MCP spec keeps changing
The spec changed transports twice in 2025–2026.
**Solution:** rely on the official SDK for version negotiation; keep our tool code independent of the transport; run integration tests against the oldest and newest versions the SDK supports.

### B12. Upgrades
**Solution:** migrations embedded and run at startup in a transaction; back up `todo.db` to `todo.db.bak-<version>` before migrating; the server refuses to open a database from a *newer* version.

---

## 3. Build order

Each step ends with something that runs and is tested.

1. ✅ **Skeleton**: Go module, `cmd/todo`, `internal/{core,store,mcpserver,server,config}`, lint (golangci-lint), CI on macOS / Windows / Linux.
2. ✅ **Store**: schema, migrations, WAL, writer/reader split, FTS5. Tests.
3. ✅ **Core**: items, projects, context versions, progress, statuses per kind, all DESIGN rules, git-remote normalization, duplicate check. Tests for the full lifecycle without any interface.
4. ✅ **Server shell**: `todo serve`, config + token generation on first run, `/health`, token / Host / Origin checks, logging. Tests for rejections.
5. ✅ **MCP tools**: the 9 tools, instructions, prompts, actionable errors. Integration tests with the Go SDK's MCP client: create → list → pull → progress → complete, plus a handoff round trip.
6. ✅ **Token budget test**: measures tool list + instructions and fails past the budget.
7. ✅ **Stdio bridge**: `todo mcp`, starts the server if it's down.
8. **Manual check in real agents**: Claude Code (URL), Codex and Antigravity (bridge, and URL if it works). Record findings in `docs/research/agents.md`.

**Then:** REST API + CLI (PLAN Phases 2–3) on the same core, then installer + login service.

---

## 4. Questions for you

- ~~**Q1. Language:**~~ Decided: **Go**.
- **Q2. Proposed V1 extras** (DESIGN §11). I'd build these now because they're cheap and support the main use cases: **duplicate check**, **search**, **priority**, **context editing (replace + append)**. And defer: **inbox**, **templates**, **questions for the human**. Agree?
- **Q3. Default connection for agents:** with the app's local/remote switch, the **bridge (the app's built-in MCP) becomes the default for every agent**: it follows the switch automatically, and direct URL stays an option. (Updated after the decision to ship desktop apps.)
- **Q4. Port** `47821`, and the folder locations above: OK?
- **Q5. License** (PLAN Phase 0 still open): MIT, Apache-2.0, or decide later?

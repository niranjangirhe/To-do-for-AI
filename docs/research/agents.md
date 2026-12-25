# Agent MCP configs: what we found

Checked by hand on macOS, 2026-12-20. `todo setup <agent>` writes these entries; see docs/MAC-APP-PLAN.md D3.

## Claude Code (`claude` 2.x)

- **Where:** user scope, stored in `~/.claude.json` (top-level `mcpServers`). Claude Code rewrites this file often while it runs.
- **How we add it:** run `claude mcp add --scope user todo-for-ai -- <todo> mcp --agent claude-code` when the `claude` command is found (so we don't race Claude Code's own writes). Otherwise we edit `~/.claude.json` directly.
- **Check:** `claude mcp get todo-for-ai` shows `Status: ✔ Connected`.
- **Verified:** yes. Saving and pulling items works (this project's own items are tracked this way).

## Codex (`codex-cli` 0.142)

- **Where:** `~/.codex/config.toml`, or `$CODEX_HOME/config.toml`.
- **Format:**
  ```toml
  [mcp_servers.todo-for-ai]
  command = "/usr/local/bin/todo"
  args = ["mcp", "--agent", "codex"]
  ```
  Other keys exist (`env`, `env_vars`, `cwd`, `enabled`, `startup_timeout_sec`); we don't need them.
- **How we add it:** a text edit of our own table only. The user's file has comments, plugins and other servers, and re-encoding the TOML would drop comments and reorder it. `codex mcp add` exists but isn't needed.
- **Verified:** config format yes. A save/pull session in Codex still needs a manual check (PLAN Phase 6).

## Antigravity

- **Where:** `~/.gemini/config/mcp_config.json` in current versions (a `~/.gemini/config/.migrated` marker is present). Older docs and installs use `~/.gemini/antigravity/mcp_config.json`. We write to the current path when `~/.gemini/config/` exists, else to the older one.
- **Format:**
  ```json
  { "mcpServers": { "todo-for-ai": { "command": "/usr/local/bin/todo", "args": ["mcp", "--agent", "antigravity"] } } }
  ```
- **Verified:** yes. With this entry Antigravity connected and cached our 9 tools and instructions in `~/.gemini/antigravity/mcp/todo-for-ai/`.
- **Note:** use the stdio bridge, not `serverUrl` + `headers` (there are reports of the bearer header not being sent on the first request).

## Windows

Checked on Windows 11 (23H2), 2026-12-22. Config files are in the same places as on macOS, under `%USERPROFILE%`.

- **Claude Code** 2.1.233: native installer puts `claude.exe` in `%USERPROFILE%\.local\bin`; an npm install gives `claude.cmd` in `%APPDATA%\npm`. Config `~/.claude.json`.
- **Codex** (npm): `codex.cmd` and `codex.ps1` in `%APPDATA%\npm`. PATHEXT can make `codex.ps1` the first match, which `exec.Command` can't start, so detection only accepts `.exe`, `.cmd`, `.bat` and `.com`. Config `~/.codex/config.toml`.
- **Antigravity** 2.41: installed in `%LOCALAPPDATA%\Programs\antigravity\Antigravity.exe`; CLI `~/.gemini/bin/agy.exe`. Config `~/.gemini/config/mcp_config.json` (with the `.migrated` marker, as on macOS).
- **Antigravity IDE** 2.10: a separate app, in `%LOCALAPPDATA%\Programs\Antigravity IDE\Antigravity IDE.exe`, with a data folder `~/.gemini/antigravity-ide/` that holds its own `mcp_config.json`. The current IDE doesn't use that file: its logs show it starting `~/.gemini/bin/agy.exe --hub --app_data_dir=antigravity`, which reads Antigravity's `~/.gemini/config/mcp_config.json`. `todo setup antigravity-ide` writes both files. The shared one has room for one entry, so with both apps set up the IDE's work is signed "antigravity"; removing one app keeps the entry for the other. Checked on 2026-12-25 with that start command and only the IDE set up: it ran our bridge as `antigravity-ide`. Typing "Start the to-do td_…" in the IDE's own chat worked the same day (`agy` 1.6.4, both apps set up, signed "antigravity"). Not tried on a Mac, nor in the chat with only the IDE set up.
- **Job objects:** commands started by the Claude desktop app run in a job object that doesn't allow breakaway (and doesn't end its processes on close). A server started by `todo mcp` tries to leave the agent's job (`CREATE_BREAKAWAY_FROM_JOB`) and starts inside it when that's refused; the scheduled task (WINDOWS-APP-PLAN W2) avoids the case entirely.
- **Verified:** detection of all four on a real install, and config formats. Antigravity's CLI worked through three to-dos on 2026-12-25 (see the end of this file). Claude Code and Codex did the same that day.

## Skills: how the agent guide reaches agents (2026-12-25)

One source, `internal/agents/skill/SKILL.md`, built into `todo`. `todo setup` (which the apps' setup runs) installs it as a file:

| Agent | Folder |
|---|---|
| Claude Code | `~/.claude/skills/todo-for-ai/`, or in `$CLAUDE_CONFIG_DIR` |
| Codex, Antigravity, Antigravity IDE | `~/.agents/skills/todo-for-ai/` (shared) |

- **Updates:** the bridge (`todo mcp --agent …`) refreshes a guide we installed when its version differs. It never adds one: that waits for Set Up.
- **The user's own changes are kept:** `.installed-by-todo-for-ai` holds the hash of what we wrote. A file that doesn't match is never overwritten or removed.
- **Removal:** with the agent, or on uninstall. The shared folder stays while another agent that reads it is set up.
- An agent set up before 0.6 works without the guide; its status has `needs_guide`, and the apps offer to add it.

**Why not over MCP.** The skills extension (SEP-2640, `io.modelcontextprotocol/skills`) would need no file, but as of today:
- Claude Code loads such skills from 2.1.331, but not in `claude -p`, the Agent SDK, GitHub Actions or cloud sessions, and organizations can turn them off (https://code.claude.com/docs/en/mcp). Its docs advise against offering one skill both ways, because it can appear twice.
- We found no statement that Codex or Antigravity load them.
- `todo mcp` would have to forward three more methods, which go-sdk 1.9.1 doesn't know.

Look again when all three agents support it. Antigravity IDE says it opened the guide before starting a to-do from its own chat (Windows, 2026-12-25); `agy` 1.5.31, started with the IDE's data folder (`--app_data_dir=antigravity`), read it from `~/.agents/skills`.

**Tested with the real agents (2026-12-25):** Claude Code 2.1.267 and Codex 0.167 (the one inside the ChatGPT app) each loaded the guide by themselves when given only "Start the to-do td_…". Antigravity followed the same rules in one run (marked the to-do as running, read the linked ones, asked the one open decision, recorded its contract for the others); its chat files hold the guide's text, so it loaded it, from `.agents/skills` in the project.

**On Windows (2026-12-25):** Antigravity's CLI (`agy` 1.5.31), given only "Start the to-do td_…", opened `~/.agents/skills/todo-for-ai/SKILL.md` as its first step in every run. It worked through three linked to-dos: marked each as running before anything else, read the linked ones, asked the open decisions (tax, budget, provider) with options, and looked at the to-do again before finishing. With `-p` nobody can click Allow, so `agy` refuses shell commands, and in some runs also reading the guide, unless `--settings` names a file with rules under `permissions.allow`. Command rules matched only the exact command line. `TODO_FOR_AI_HOME` set for `agy` reaches the bridge, so a test run can use a separate list.

Claude Code 2.1.358 and Codex 0.177.1 (the CLI inside the Codex app) passed the same test on Windows that day, each with a back end and a front end to-do: guide first, marked as running, linked to-dos read, the tax question asked and its answer used, a last look before finishing. To repeat it against a separate list:

- Claude Code: `claude -p "Start the to-do td_…" --strict-mcp-config --mcp-config <file>`, where the file's `todo-for-ai` entry sets `TODO_FOR_AI_HOME` in `env`.
- Codex: `codex exec --ignore-user-config -s workspace-write`, with the server, its `env` and `default_tools_approval_mode="approve"` passed as `-c mcp_servers.todo-for-ai.…`. On Windows add `-c windows.sandbox="unelevated"`; without a sandbox setting Codex refuses every shell command, and so can't read the guide.

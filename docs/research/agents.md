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
- **Antigravity IDE** 2.10: a separate app, in `%LOCALAPPDATA%\Programs\Antigravity IDE\Antigravity IDE.exe`, with its own data folder `~/.gemini/antigravity-ide/` (chats, "brain", and its own `mcp_config.json`). Its code reads `mcp_config.json` relative to a data folder; which folder wasn't visible in the bundled code or logs, so `todo setup antigravity-ide` writes `~/.gemini/antigravity-ide/mcp_config.json`. **Not yet verified** with a save-and-pull test in the IDE.
- **Job objects:** commands started by the Claude desktop app run in a job object that doesn't allow breakaway (and doesn't end its processes on close). A server started by `todo mcp` tries to leave the agent's job (`CREATE_BREAKAWAY_FROM_JOB`) and starts inside it when that's refused; the scheduled task (WINDOWS-APP-PLAN W2) avoids the case entirely.
- **Verified:** detection of all four on a real install, and config formats. Save-and-pull sessions in Codex, Antigravity and Antigravity IDE on Windows still need a manual check.

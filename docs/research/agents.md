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

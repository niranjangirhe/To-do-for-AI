# macOS App: Build Plan (draft for review)

**Status:** shell decided 2026-12-20 (**SwiftUI + Go core**); all other recommendations approved the same day (§5).

**Goal:** installing the app is all a user does. After dragging it into Applications and opening it once:
the server runs (also after a reboot), Claude Code / Codex / Antigravity can save and pull items with no manual setup, `todo` works in a terminal, the list shows in the app, and switching to Remote mode doesn't touch any agent config.

Tracked as to-do `td_r1088w`. Background: DESIGN.md §9, PLAN.md Phase 5–6.

---

## 1. What it looks like

**Menu bar** (always there, the app's main surface):

```
 ✓ To-do for AI ───────────────────────────
   ● Running · local · v0.4.0
   Open list…                         ⌘O
   Quick add…                         ⌘N
   ───────────────────────────────────────
   Agents ▸   ✓ Claude Code
              ✓ Codex
              ○ Antigravity (not installed)
   Connection ▸ ● Local  ○ Remote…
   ───────────────────────────────────────
   Settings…                          ⌘,
   Quit To-do for AI                  ⌘Q
```

**Window** ("Open list…"): the existing web viewer in a `WKWebView`, the same pages as `todo open`. A Dock icon shows only while the window is open.

**First run:** one screen: *"To-do for AI is set up"* with a check per step (data folder, server running, agents connected, `todo` command installed), and a button to open the list. Each step that needs a permission asks there, not by surprise later.

**Settings:** Connection (Local / Remote: URL + token, with a "Test connection" button), Agents (on/off per agent), Start at login, Command-line tool (installed at …), Uninstall….

---

## 2. Decisions

### D1. Shell: **SwiftUI menu-bar app, thin; the logic lives in Go** (decided)

The Swift app holds only what is truly Mac-specific: menu bar, window, login item, permission prompts, updates. Everything a Windows app or a CLI-only user would also need goes into the `todo` binary as commands, and the app calls them:

| New `todo` command | Does | Used by |
|---|---|---|
| `todo setup <agent>` / `--remove` / `--status --json` | Add, remove or check the `todo mcp` bridge in an agent's config | App (Agents menu), CLI users, Windows app later |
| `todo config set mode local` / `mode remote --url … --token …` | Change connection mode, after checking the remote server answers | App (Connection), CLI |
| `todo status --json` | Mode, server URL, running?, version, schema, agents set up | App (menu status line) |
| `todo uninstall [--delete-data]` | Remove agent entries it added, the CLI link, and (only when asked) data | App (Uninstall…), CLI |

That also covers PLAN Phase 6's `todo setup <agent>`. The app's Swift code stays a few hundred lines; the Windows app later is a second thin shell over the same commands.

### D2. Who runs the server: **a launchd agent registered by the app** (`SMAppService`)

- The app bundles `Contents/Library/LaunchAgents/ai.todo-for-ai.server.plist`, which runs the **bundled** binary: `Contents/MacOS/todo serve --quiet`, with `KeepAlive` (restart if it crashes) and `RunAtLoad`.
- The app registers it with `SMAppService.agent(plistName:)` on first run. macOS shows it under *Login Items* ("To-do for AI"), and the user can turn it off there.
- **Benefit:** the server runs at login **without the app open**, and launchd restarts it if it dies. The app is only a remote control for it.
- In **Remote** mode the app unregisters the agent (no local server), and registers it again when switching back.
- **Upgrades:** a new app version has a new bundled binary. On launch the app asks launchd to restart the agent; the new server runs migrations on open (already the case). Data stays in `~/Library/Application Support/todo-for-ai/`.

### D3. Agents: **the `todo mcp` bridge in each agent's own config**

Each agent is pointed at **one stable path**: the CLI link (D4), e.g. `/usr/local/bin/todo mcp --agent codex`. Not the path inside the app bundle, so moving or updating the app doesn't break agent configs.

| Agent | Where `todo setup` writes | How |
|---|---|---|
| Claude Code | user scope (`~/.claude.json`) | run `claude mcp add --scope user todo-for-ai -- todo mcp --agent claude-code` if `claude` is found, else edit the JSON |
| Codex | `~/.codex/config.toml` (or `$CODEX_HOME`) | `[mcp_servers.todo-for-ai]` with `command` + `args`, edited as text so the user's comments and order stay |
| Antigravity | `~/.gemini/config/mcp_config.json` (older installs: `~/.gemini/antigravity/mcp_config.json`) | `mcpServers.todo-for-ai` with `command` + `args` |

- Edits are **merge-only**: read, change our one entry, write atomically, keep a `.bak` the first time. Never touch other entries.
- Exact file paths and formats for Codex and Antigravity get **verified by hand** first (step 1 below); findings go in `docs/research/agents.md`.
- Agents not installed show as "not installed" and are skipped.

### D4. CLI on the PATH: **symlink `/usr/local/bin/todo` → the bundled binary** (one admin prompt)

- `/usr/local/bin` is on every Mac's default PATH, so the command works in any new terminal, and agents launched from GUI apps find it too.
- Making the link needs an admin password once (standard macOS prompt), during first run.
- **Fallback** if the user declines: `~/.local/bin/todo` plus a line added to `~/.zprofile`. The app says so plainly.
- Existing dev installs (`make install` → `~/.local/bin/todo`) are detected and replaced with a link, so there is **one binary per machine** (see B2).

### D5. The window: **WKWebView + the one-time sign-in link**

The app runs `POST /api/v1/auth/link` with the token (as `todo open` does), loads the returned link in its web view, and the session cookie lives in the app's own web data store. Works the same in Remote mode with the remote token. Links in context Markdown open in the default browser, not inside the app.

### D6. Building without full Xcode: **SwiftPM + a build script**

Only the Command Line Tools are installed, and that's enough:
- `apps/mac/` holds a Swift package (`Package.swift`, `Sources/TodoForAI/…`).
- `scripts/build-mac-app.sh` (run by `make mac-app`): builds the web viewer and a **universal** `todo` (arm64 + amd64 via `lipo`), builds the Swift app, assembles `To-do for AI.app` (Info.plist, LaunchAgent plist, icon, binary), signs it, makes the `.dmg`, and (with credentials) notarizes it with `xcrun notarytool` and staples it.
- No `.xcodeproj` to maintain; CI can build it on a macOS runner.

### D7. Minimum macOS: **14 (Sonoma)**

`SMAppService` and `MenuBarExtra` need 13; 14 adds `@Observable` and the newer settings APIs, which keeps the Swift code small. 14+ covers most active Macs.

### D8. Updates: **Sparkle**, added in the release step

Sparkle (via SwiftPM) is the usual way for apps outside the App Store: checks an appcast feed, verifies an EdDSA signature, replaces the app. Updating the app updates the bundled `todo`, and the CLI link follows automatically.

---

## 3. Bottlenecks, and how we handle them

### B1. Two things can start the server: launchd and the bridge
Today `todo mcp` starts a detached server if none answers. With the app, launchd owns it, so a bridge-started copy would hold the port and launchd's copy would exit.
**Solution:** the bridge first waits briefly for the server (launchd usually has it up already), and only starts one itself when no app-managed service is registered (CLI-only installs). `serve` already exits cleanly when the port is taken, and the plist sets `KeepAlive: {SuccessfulExit: false}` so a clean exit isn't a restart loop.

### B2. Different `todo` versions fighting over the server
`localserver` replaces a running server of another version. If `~/.local/bin/todo` (dev) and the app's binary differ, each would keep replacing the other's server.
**Solution:** one binary per machine (D4 replaces the dev install with a link). Also: a server started by launchd is never replaced by a **newer-or-older** bridge; the bridge only reports the version mismatch in `todo status`. For development, `make install` gets a `TODO_FOR_AI_HOME` side-by-side option.

### B3. Signing is required for login items and for other people to open the app
`SMAppService` and Gatekeeper expect a properly signed app; notarization needs an **Apple Developer ID** ($99/year).
**Solution:** for development, an ad-hoc signed build works on this Mac (you approve it once in Login Items). For the `.dmg` others download, we need your Developer ID (question Q1).

### B4. Dragging the app to the Trash leaves things behind
macOS removes the login item when the app is gone, but not the CLI link or agent configs.
**Solution:** an **Uninstall…** button (runs `todo uninstall`, then quits and moves the app to Trash). If the app is simply trashed, the dangling CLI link and agent entries fail with a clear "To-do for AI was removed; reinstall or run …" message, since the link target is gone. Documented in the README.

### B5. Remote mode while launchd keeps the local server alive
**Solution:** switching to Remote unregisters the launchd agent and stops the server; the bridge and CLI read `config.toml` on every start, so agents follow with no change (already built).

### B6. Agent config files change format
**Solution:** `todo setup --status` checks the entry is still there and readable; the Agents menu shows a warning with a "Fix" action. Golden-file tests for each format.

---

## 4. Build order

1. ✅ **Verify agent configs by hand**: Codex and Antigravity config paths/formats, and that each launches `todo mcp`. Write `docs/research/agents.md`.
2. ✅ **Go: `todo setup` / `status` / `config set` / `uninstall`** with tests (temp home folders, golden files). Bridge change for B1/B2: when the app's launchd agent (`ai.todo-for-ai.server`) is loaded, the bridge only asks launchd to start it and never starts or replaces a server itself.
3. ✅ **Swift app skeleton**: Swift package in `apps/mac/`, menu bar with status (reads `todo status --json` every 15 s and after each action), Agents toggles (`todo setup` / `--remove`), Open list window (D5, sign-in via `todo open --print`), and `scripts/build-mac-app.sh` (`make mac-app`) producing a universal, ad-hoc signed `dist/To-do for AI.app` (~29 MB).
   Notes: the list window is an AppKit `NSWindow` hosting SwiftUI, not a SwiftUI `Window` scene: on macOS 14 a `Window` scene opens by itself at launch, and the Dock icon must show only while the list is open. `--show-list` (launch argument) and reopening the app from Finder both open the list.
4. ✅ **launchd service** (D2): `apps/mac/LaunchAgents/ai.todo-for-ai.server.plist` (runs `todo serve --quiet --service`; `--service` logs to `logs/server.log` and exits cleanly in remote mode), registered by `ServerService.swift` in local mode and unregistered in remote mode. New `todo server start | stop | restart`: the app runs `restart` once when the server is another version (app upgrade, or an older `todo` holding the port), and stops any other server before registering.
   Notes: launchd holds a start back ~10 s after a run that ended quickly, so the bridge waits up to 15 s for a managed server. Tested: register, upgrade, `kill -9` (launchd restarts it), remote → local.
5. ✅ **First run + Settings**: setup screen (shown on first launch; the server starts by itself, while agent setup and the CLI link wait for "Set Up" because they change other programs or need a password), Settings window (General: server start/stop/restart, Login Items, CLI tool, data folder; Agents; Connection: Local/Remote with Test Connection), Quick add (⌘N), and menu items for Connection and Stop/Start Server (Q4). New Go commands: `todo add`, `todo config test`, `--token-stdin` (keeps tokens out of the process list), and `todo cli install [--user]`. The admin step is one `ln -sfn` through `osascript … with administrator privileges`; if the user declines, `todo cli install --user` makes `~/.local/bin/todo` and adds it to `~/.zprofile`. Either way a `make install` copy at `~/.local/bin/todo` becomes a link (B2), and set-up agents are pointed at the link.
   Notes: windows (list, settings, quick add, setup) are AppKit `NSWindow`s in `Windows.swift`; the Dock icon shows while any is open. Launch arguments `--show-setup`, `--show-settings` and `--quick-add` open them for testing.
   Fix: an SMAppService registration is tied to the app's code signature. After a rebuild or update launchd refuses it ("needs LWCR update", exit 78) while SMAppService still says enabled, so the app saves the path plus cdhash it registered with, and registers again when that changes (and once per launch if a start fails). Recovery after a rebuild takes ~25 s (launchd throttle).
6. ✅ **Uninstall** (B4): Settings › General › Uninstall… opens a sheet (option: also delete items, settings and logs; off by default). In order, the app unregisters the launchd service (so nothing restarts the server), removes `/usr/local/bin/todo` if it links into an app bundle (admin prompt only when the folder isn't writable), and runs `todo uninstall [--delete-data --yes]`, which removes agent entries, the `~/.local/bin/todo` link, the `~/.zprofile` PATH block it added (only while `~/.local/bin` is otherwise empty), and with the option the data folder. A summary lists what was done and any problems; then the app clears its own UserDefaults and web data, moves itself to the Trash and quits ("Keep App and Quit" when there were problems).
   Notes: a dragged-to-Trash app leaves agent entries pointing at a missing `todo`; the README says how to remove them. The planned "To-do for AI was removed" message from a dangling link isn't possible (the shell fails before any of our code runs).
7. **Release** (mostly done; see `docs/RELEASING.md`): v0.1.0 was released by hand on 2026-12-20. Since then: app icon (`apps/mac/Icon/`, drawn in code, `scripts/make-icon.sh`), Sparkle 2.11.0 (menu item "Check for Updates…", daily checks, feed at `https://niranjangirhe.github.io/To-do-for-AI/appcast.xml`, EdDSA key in the login Keychain under account `todo-for-ai`), `scripts/release.sh` (build, `.dmg`, update zip, signature, appcast), and `.github/workflows/release.yml` (runs it on a `v*` tag, creates the GitHub release, commits the feed and redeploys Pages).
   Notes: ad-hoc builds skip the hardened runtime, because its library validation refuses Sparkle.framework when nothing has a team ID (the app crashed at launch). v0.1.0 has no Sparkle, so its users update by hand once.
   Left: the `SPARKLE_PRIVATE_KEY` repository secret (the user sets it), the first tag-built release, and Developer ID signing + notarization (decided 2026-12-20: stay ad-hoc until there is a Developer ID).
8. **Manual test** on a clean macOS user account: install → reboot → server up → each agent saves and pulls → Remote mode → uninstall.

Steps 1–2 are plain Go and useful on their own (CLI users, Windows later).

---

## 5. Questions (answered 2026-12-20: all recommendations)

- **Q1. Apple Developer ID:** not set up yet. Build ad-hoc signed apps (this Mac only) until there is one; signing and notarization are wired so adding the credentials is the only change.
- **Q2. CLI location:** `/usr/local/bin/todo` with one admin prompt; `~/.local/bin` + `~/.zprofile` as the fallback.
- **Q3. Sparkle auto-update:** in V1.
- **Q4. Quit:** leaves the server running for agents; "Stop server" is a separate menu item.
- **Q5. Minimum macOS:** 14 (Sonoma).
- **Q6. Bundle ID / name:** `ai.todo-for-ai.app`, "To-do for AI".

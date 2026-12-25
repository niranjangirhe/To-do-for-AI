# macOS App: Build Plan (draft for review)

**Status:** shell decided 2026-12-20 (**SwiftUI + Go core**); all other recommendations approved the same day (§5). Remote mode, mentioned below, was removed on 2026-12-23: the app always runs its own server.

**Goal:** installing the app is all a user does. After dragging it into Applications and opening it once:
the server runs (also after a reboot), Claude Code / Codex / Antigravity can save and pull items with no manual setup, `todo` works in a terminal, the list shows in the app, and switching lists doesn't touch any agent config.

Tracked as to-do `td_r1088w`. Background: DESIGN.md §9, PLAN.md Phase 5–6.

---

## 1. What it looks like

The approved look is in `docs/UI-DESIGN.md`. In short:

**Menu bar** (always there): an icon with the number of to-dos that need you. A click opens a drawn panel: what needs you, what is running, Open To-do for AI, Quick Add, Agents and Server, Settings, Quit. "Agents and Server", or a right-click on the icon, opens a normal menu with everything else: status, agents on/off, where the list is, start/stop the server, updates.

**Window:** a native three-column window: a sidebar (Overview, the four groups, projects), the list, and the chosen to-do with its question and reply box, progress and notes for the agent. Double-click opens a to-do in its own window; swiping a row shows Copy and Done. The Dock icon and the main menu show only while a window is open.

**Quick Add** (⌃⌥Space from any app, changeable or off in Settings) and **notifications** (only when an agent asks something; you can reply in the notification; off switch in Settings).

**First run:** a page of the main window, in two steps. First *"To-do for AI is set up"* with a check per step (data folder, server running, agents connected, `todo` command installed, notifications). Then *where your list should be kept*: on this Mac (one click), or online, with the connection fields right there. It switches at once if the list in use is empty, and otherwise asks whether to bring its to-dos along. Until this is finished, setup comes back at the next launch. An empty list on this Mac also offers "Use an Online List…". Each step that needs a permission asks there, not by surprise later.

**Settings:** a page of the main window, with Back to where you were (`Pages.swift`). Your List (on this Mac, or in an online database), Agents (on/off per agent), Open at login, Command-line tool (installed at …), Uninstall….

---

## 2. Decisions

### D1. Shell: **SwiftUI menu-bar app, thin; the logic lives in Go** (decided)

The Swift app holds only what is truly Mac-specific: menu bar, window, login item, permission prompts, updates. Everything a Windows app or a CLI-only user would also need goes into the `todo` binary as commands, and the app calls them:

| New `todo` command | Does | Used by |
|---|---|---|
| `todo setup <agent>` / `--remove` / `--status --json` | Add, remove or check the `todo mcp` bridge in an agent's config | App (Agents menu), CLI users, Windows app later |
| `todo config set database local` / `online --stdin` | Change where the list is kept, after testing it | App (Your List), CLI |
| `todo status --json` | Database, server URL, running?, version, schema, agents set up | App (menu status line) |
| `todo uninstall [--delete-data]` | Remove agent entries it added, the CLI link, and (only when asked) data | App (Uninstall…), CLI |

That also covers PLAN Phase 6's `todo setup <agent>`. The app's Swift code stays a few hundred lines; the Windows app later is a second thin shell over the same commands.

### D2. Who runs the server: **a launchd agent registered by the app** (`SMAppService`)

- The app bundles `Contents/Library/LaunchAgents/ai.todo-for-ai.server.plist`, which runs the **bundled** binary: `Contents/MacOS/todo serve --quiet`, with `KeepAlive` (restart if it crashes) and `RunAtLoad`.
- The app registers it with `SMAppService.agent(plistName:)` on first run. macOS shows it under *Login Items* ("To-do for AI"), and the user can turn it off there.
- **Benefit:** the server runs at login **without the app open**, and launchd restarts it if it dies. The app is only a remote control for it.
- **The app opens at login too**, in the menu bar only, through a login item of its own (`LoginItem.swift`, since 0.6; see "Changes in 0.6").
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

### D5. The window: **native SwiftUI over the REST API** (changed 2026-12; was a `WKWebView` with the web viewer)

The web view felt like a web page: swiping sideways went "back", clicks needed care, and nothing followed the system's look. The window is now drawn by the app and talks to the same REST API as every other client.

- **Address and token** come from `config.toml` in the data folder that `todo status --json` reports. They are read again when the list changes and when the server answers 401. The app never logs them, and follows redirects only on the same host.
- **Live updates** come from `/api/v1/events` (SSE), reconnecting with growing pauses. There is **no polling**: an online database (Neon) could never go to sleep. The app fetches again when its window comes to the front.
- **One store** (`ListStore`) feeds the window, the panel, the count and the notifications. Marking something done shows at once and can be undone (toast, ⌘Z).
- **AppKit owns the app** (`Main.swift`, `Windows.swift`, `MainMenu.swift`, `StatusItem.swift`); SwiftUI draws what is inside the windows. SwiftUI's own `MenuBarExtra` and `Window` scenes can't do the count, the right-click menu, or "Dock icon only while a window is open".
- **Liquid Glass** is used on macOS 26; 14 and 15 get system materials in the same layout. Building needs the macOS 26 SDK (the build script checks).
- **"Open List in Browser"** still opens the web viewer with a one-time sign-in link.
- **Uninstall** still removes the web data of older versions.

### D6. Building without full Xcode: **SwiftPM + a build script**

Only the Command Line Tools are installed, and that's enough:
- `apps/mac/` holds a Swift package (`Package.swift`, `Sources/TodoForAI/…`).
- `scripts/build-mac-app.sh` (run by `make mac-app`): builds the web viewer and a **universal** `todo` (arm64 + amd64 via `lipo`), builds the Swift app, assembles `To-do for AI.app` (Info.plist, LaunchAgent plist, icon, binary), signs it, makes the `.dmg`, and (with credentials) notarizes it with `xcrun notarytool` and staples it.
- The package has two parts: `TodoCore` (API client, groups, wording, Markdown, forms; no UI) and the app. `scripts/test-mac-app.sh` tests `TodoCore`; with `TODO_TEST_HOME=<data folder of a test server>` it also runs a round against that server.
- No `.xcodeproj` to maintain; CI can build it on a macOS runner.

### D7. Minimum macOS: **14 (Sonoma)**

`SMAppService` needs 13; 14 adds `@Observable` and the newer settings APIs, which keeps the Swift code small. 14+ covers most active Macs.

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

### B7. A second copy of the app, for development, next to the real one
The launchd service, Login Items, the CLI link, agent configs and updates belong to the user's account, not to a data folder, so a test copy could take them over.
**Solution:** when `TODO_FOR_AI_HOME` is set, the app is a *side-by-side copy* (`Instance.isSideBySide`): it leaves all of those alone, says so in Settings, starts its own `todo serve`, and has the global shortcut off. Start the executable directly with that variable (not with `open`), from a copy with another bundle ID and no `Contents/Library/LaunchAgents`. Debug builds of such a copy also read test commands from `debug.cmd` in their data folder (`DebugDriver.swift`); release builds don't contain this.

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

9. ✅ **Native redesign** (`td_2c88hf`, D5): the window, menu-bar panel, Quick Add, notifications, main menu and shortcuts from `docs/UI-DESIGN.md`. The notes above about the web view, the `Window` scene and Quick Add on ⌘N describe the versions before it (⌘N is now New To-do; Quick Add is ⇧⌘N and ⌃⌥Space).
   Notes: swipe actions, search and the toolbar are SwiftUI's own; `TableTuning` turns off the list's system highlight and sticky headings, which SwiftUI has no setting for. Not tried yet: macOS 14 and 15, and a notification on a signed build.

Steps 1–2 are plain Go and useful on their own (CLI users, Windows later).

---

## 5. Questions (answered 2026-12-20: all recommendations)

- **Q1. Apple Developer ID:** not set up yet. Build ad-hoc signed apps (this Mac only) until there is one; signing and notarization are wired so adding the credentials is the only change.
- **Q2. CLI location:** `/usr/local/bin/todo` with one admin prompt; `~/.local/bin` + `~/.zprofile` as the fallback.
- **Q3. Sparkle auto-update:** in V1.
- **Q4. Quit:** leaves the server running for agents; "Stop server" is a separate menu item.
- **Q5. Minimum macOS:** 14 (Sonoma).
- **Q6. Bundle ID / name:** `ai.todo-for-ai.app`, "To-do for AI".

## Changes in 0.6 (2026-12-25)

- **Opening the app always shows its window, in front:** setup the first time, "Welcome back" after a reinstall, else the list. Only a reply to a notification, logging in and `--background` start it quietly. The app is no longer an `LSUIElement`: macOS didn't make such an app active when it was opened, so its window could end up behind the others. It starts as an ordinary app and becomes menu-bar only when no window is open.
- **Welcome back** (`WelcomeBack.swift`): use the existing list, or start fresh. Start fresh runs `todo reset`: it deletes the list on this Mac with all backups and forgets the online address. An online list is never deleted, and nothing is deleted without an answer.
- **How a reinstall is recognised** (`LaunchKind.swift`): the app folder's file number and date differ from the last run, and Sparkle didn't announce an update. A newer version dragged over the old one can't be told apart, so it asks once too, and so does the first launch after 0.5, which recorded nothing.
- **The app opens at login** (`LoginItem.swift`, rules in `TodoCore/OpenAtLogin.swift`), on by default, as decided by the user on 2026-12-25. Before, only the server did.
  - It is `SMAppService.mainApp`, registered once and remembered (`openAtLoginDecided`). If it is gone later, someone removed it, and the app doesn't add it again; only the switch in Settings › General does. Switched off in System Settings (`.requiresApproval`), the page says so with a button to Login Items, because an app can't lift that itself.
  - A login launch is recognised by its Apple event (`oapp` with `lgit`), as `mainApp` can't pass `--background`. No window and no Dock icon then; an unanswered "Welcome back" waits until the window is opened.
  - `disableRelaunchOnLogin` keeps "Reopen windows when logging back in" from opening the app a second way, with a window or against the switch.
  - Update checks start a minute after a login launch, when the network is there. Sparkle puts an update found right after its start in front of everything, so without a window the app keeps it until the window is opened (`Updater.swift`).
  - Only the installed app registers (in an Applications folder), never a test copy, a build or the disk image. Uninstalling removes the login item and the memory of it.
- **⌘Return sends the answer being written; a click on To-do › Mark as Done doesn't.** Both did, so the click sent half-typed answers.
- **Uninstall** offers "Keep my list" or "Delete everything", and says that an online list stays in the user's database.
- **No system dialogs:** the app draws its questions itself (`Confirm.swift`; `AppDialog` on Windows). Still from others: Sparkle's update window, and what only macOS can ask (admin password, notifications, opening a downloaded app).
- **The .dmg** has a background, an arrow and placed icons (`scripts/make-dmg.py`). It writes the Finder's layout file itself, so CI needs no extra tools, screen or permissions.
- **Agents in setup** start ticked if they are installed, and "Set Up" connects only the ticked ones. An agent that is already connected is disconnected at once when unticked, as in Settings. Same on Windows (`Core/Agents.cs`).
- **Agents set up before 0.6** get an Add Guide button (`needs_guide` in `todo status --json`).

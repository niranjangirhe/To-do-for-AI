# Windows App: Build Plan (draft for review)

**Status:** 2026-12-22. Decided by the user: Q1 WPF + .NET 10, Q2 scheduled task with startup-entry fallback, Q4 unsigned for now, Q7 yes to setting up this PC. Q3, Q5, Q6 and Q8 follow the recommendations unless the user says otherwise (§5). Remote mode, mentioned in the build notes below, was removed on 2026-12-23: the app always runs its own server.

**Goal:** installing the app is all a user does. After running the installer and opening the app once, the server runs (also after a reboot), Claude Code, Codex and Antigravity can save and pull items with no manual setup, `todo` works in a new terminal, the list shows in the app, and switching lists doesn't touch any agent config.

**Your list settings:** built on 2026-12-23, like the ones on the Mac. How they work and what was checked: [WINDOWS-YOUR-LIST.md](WINDOWS-YOUR-LIST.md).

Tracked as to-do `td_273df1`. Model: [MAC-APP-PLAN.md](MAC-APP-PLAN.md). Background: DESIGN.md §9.

---

## 1. What it looks like

**Tray icon** (notification area). Left click opens a panel with what needs you and what is running; double click opens the list; right click shows the menu:

```
 Fetchup
   ● Running · on this PC · v0.2.0
   Open list
   Quick add…                         Win+Alt+N
   Open in browser
   ─────────────────────────────────────────
   Agents      ▸  ✓ Claude Code
                  ✓ Codex
                  ○ Antigravity (not installed)
   Your list   ▸  ● Only on this PC   ○ Online, for all your devices…
   Stop server
   ─────────────────────────────────────────
   Settings…
   Check for updates…
   Quit Fetchup
```

**List window:** native, as drawn in [UI-DESIGN.md](UI-DESIGN.md) (§6 below). Until 0.2 it was the web viewer in a WebView2 control; "Open in browser" still opens that viewer.

**First run, Settings, Quick Add, Uninstall:** same screens and the same rules as the Mac app (MAC-APP-PLAN §1 and steps 5-6). Changes to agent configs wait for the "Set up" click. Setup and Settings stay windows of their own here. Setup's second step asks where the list is kept, as on the Mac; closing the window at any point counts as seen.

**Launch arguments:** `--show-list`, `--show-setup`, `--show-settings`, `--quick-add`, `--check-for-updates`. Windows itself starts the app with `-ToastActivated` when a notification is used while it isn't running.

---

## 2. Decisions to make

Each has a recommendation. None is approved yet.

### W1. Shell technology. Recommendation: C# / .NET 10 with WPF, WebView2 and a tray icon

| | WPF (.NET 10) | WinUI 3 | Tauri | Wails (Go) |
|---|---|---|---|---|
| Language | C# | C# | Rust + web | Go + web |
| Tray icon | mature (WinForms `NotifyIcon` or H.NotifyIcon) | no built-in tray; same third-party library | built in | v2: none; v3 has it but is still beta |
| Native forms (Settings, Setup) | yes | yes, newer look | HTML | HTML |
| Download size | ~35-45 MB installer, self-contained | ~45-60 MB, needs Windows App SDK runtime too | ~5-10 MB | ~10-15 MB |
| Idle memory (tray only) | ~40-60 MB | ~50-80 MB | ~20-40 MB | ~15-30 MB |
| Updater fit | Velopack has first-class .NET support | Velopack works; MSIX is the native path | own updater | none built in |

WebView2 was the plan for the list window in every option. The redesign (§6) replaced it with native WPF.

Why WPF: it's the closest match to "thin native shell" from D1 of the Mac plan, the tray and window support are mature, and Velopack (W3) is built around .NET. The cost is size: a self-contained .NET app is several times bigger than a Go or Rust shell. A framework-dependent build is ~2 MB but makes users install the .NET Desktop Runtime first, which breaks "install once".

The main alternative is Wails v3: the shell would be Go, like the rest of the project, and Settings/Setup would be web pages next to the viewer. It's smaller and one language fewer, but v3 is still beta and its tray support is new. Worth revisiting if size matters more than maturity.

### W2. Who keeps the server running. Decided: a per-user scheduled task, with the tray app as fallback supervisor

**Tested 2026-12-22** as a standard (non-admin) user with `Register-ScheduledTask`: a task with an "At log on" trigger for the user, an interactive principal at limited run level and restart-on-failure (999 tries, 1 minute apart) registered, ran on demand (result 0) and unregistered, with no admin prompt. So the scheduled task is the primary path; the server depends on the startup entry only on machines where policy blocks the task.

**Also tested:** Task Scheduler does **not** restart a task whose program exits with an error. "Restart on failure" only covers a task that fails to start (a test task exiting with code 1 ran once in 2.5 minutes). So `todo serve --service` supervises itself on Windows: it runs the server as a child process, restarts it after a crash (1 s, doubling to 30 s), and stops when the child exits cleanly (asked to shut down, port taken, remote mode). The child is in a job object that ends it with its supervisor, so ending the task never leaves an orphan server. If the supervisor itself is killed, the next `todo mcp` bridge or the tray app starts the task again.

**Live test (2026-12-22, this PC):** `todo server enable` registered the task and started the supervisor and its server child. Killing the child: the supervisor restarted it after 1 s. Killing the supervisor: the child ended too (job object). `todo server start` then brought both back through the task. `todo server disable` removed the task and both processes.
Testing gotcha: run these tests from a normal terminal, not from a program installed as a Windows package (the Claude desktop app is one). Windows gives packaged apps a private copy of `%LOCALAPPDATA%`, so a config created from inside one isn't the config the scheduled task sees, and the CLI's token is then refused (401). Our own app installs with Velopack, not as a package, so this doesn't affect users.

Built (2026-12-22): `todo server enable [--exe path]` registers the task "To-do for AI Server (<user name>)" (task names are shared by all accounts on a machine) to run `todow.exe serve --quiet --service`, and `todo server disable` removes it. `service_windows.go` implements `localserver.Service` with `schtasks` (`/Query /XML` to read the Enabled flag, since status text is translated; `/Run`; `/End`), always without a console window.

The Mac app uses a launchd agent: the server runs at login without the app open, and restarts if it dies. The Windows equivalents:

- **Scheduled task** (per user, "At log on" trigger, "Restart on failure"). Closest to launchd: runs without the tray app, and Windows restarts it. **Check:** whether a normal user can register a logon task for their own account without admin. `schtasks /SC ONLOGON` is known to need admin; the Task Scheduler COM API with an interactive-token principal may not. Not tested yet because it changes this PC's settings (§5 Q7).
- **Startup entry** (`HKCU\...\Run`) that starts the tray app, which then starts and watches the server. Never needs admin. The server is only restarted while the tray app runs, and stays down after a crash if the user quit the app.
- **Windows Service:** ruled out. Installing one needs admin, and by default it runs as another account that can't see the user's data folder.

Either way, `service_windows.go` implements `localserver.Service` so that `todo mcp` bridges ask the task (or the app) to start the server and never start a second copy (Mac plan B1/B2).

Console windows: `todo.exe` must stay a console program for the CLI and the `todo mcp` stdio bridge, but a console program started by the scheduler or the Run key opens a black window. Plan: build the same Go code a second time as `todow.exe` with `-ldflags -H=windowsgui` (no console), and use it only for `serve`. Same version, same code, ~15 MB more.

### W3. Installer and updates. Recommendation: Velopack

Per-user install to `%LOCALAPPDATA%`, no admin, one tool for the installer and the updates.

- **Velopack:** installer, delta updates and update checks in one. Built for .NET, open source, no admin.
- **Inno Setup + WinSparkle:** both mature, but two tools, and the Inno installer is per-machine unless configured carefully.
- **MSIX:** clean install and uninstall, but packaged apps run in a container with a virtualized `%APPDATA%`, which agents launched outside the package wouldn't see, and sideloading needs a trusted signing certificate. Not a fit.

The locked-file problem drives the rest of this choice (§3 B1).

### W4. Code signing. Recommendation: ship unsigned at first

Unsigned downloads get the SmartScreen "Windows protected your PC" screen (More info › Run anyway), like the Mac app's ad-hoc signing today. Options when it's time:

- Microsoft Trusted Signing (Azure Artifact Signing): monthly fee, identity check; eligibility for individuals depends on country. **Check** before choosing.
- OV code-signing certificate from a CA: yearly fee, now issued on a hardware token or cloud HSM.

The build script will have a signing step that is skipped when no credentials are set, as on Mac.

### W5. Data folder. Recommendation: move to `%LOCALAPPDATA%\todo-for-ai`

Today it's `%APPDATA%\todo-for-ai` (roaming), from `os.UserConfigDir()`. In a domain with roaming profiles that folder is copied between machines at sign-in and sign-out, which is wrong for a SQLite database that's open all day and for a machine-specific token. No Windows user has data yet (this PC has no `todo-for-ai` folder), so the move costs one small migration: if the old folder exists and the new one doesn't, move it once.

### W6. Windows versions. Recommendation: Windows 10 22H2 and Windows 11, x64 first

ARM64 builds are cheap (Go and .NET both cross-compile), but there's no ARM64 machine to test on. x64 builds run on Windows 11 ARM through emulation. Add a native ARM64 build when someone can test it.

### W7. Where to build and test. Proposal: this PC, with Windows Sandbox for clean installs

This PC: Windows 11 Pro 23H2 (build 22631), x64, standard (non-admin) user, WebView2 159, Node and Git installed. Claude Code 2.1.233, Codex (npm) and Antigravity are all installed, so agent setup can be checked against real installs.

Set up on 2026-12-22: Go 1.27.5 and .NET SDK 10.0.405 (winget), Windows Sandbox enabled (reboot pending). On this PC `go vet` and all Go tests pass, the viewer builds with npm, and `todo.exe` builds at 21.5 MB (no `-s -w`); a `-H=windowsgui` build (`todow.exe`) builds too.

Windows 11 Pro includes **Windows Sandbox**, a throwaway clean Windows desktop. It's the right place for install, uninstall and update tests, so nothing runs against the user's real agent configs (to-do "Care on the user's machine"). It needs the optional feature turned on once (admin, reboot). A second local user account works too.

---

## 3. Bottlenecks

### B1. Windows won't replace a running `todo.exe`

Every open agent chat holds a `todo mcp` process, so the binary agents point at is almost always in use. Stopping the server doesn't help.

Plan: agents point at a stable copy outside the versioned app folder, `%LOCALAPPDATA%\Programs\todo-for-ai\bin\todo.exe`, which is also the folder added to the user PATH (B2). To update it, the app renames the running file to `todo.exe.old-<version>` (Windows allows renaming a running exe) and copies the new one in. Running bridges keep the old copy until their chat restarts; old copies are deleted on a later launch when no longer locked. Antigravity's own updater does the same thing on this PC (`~/.gemini/bin/agy.exe.old.<hash>`).

A bridge of an older version still talks to the newer server, because the server owned by the scheduled task is never replaced by a bridge (Mac plan B2). The bridge only reports the mismatch in `todo status`.

### B2. CLI on the PATH without admin or symlinks

Symlinks on Windows need admin or Developer Mode. So `todo cli install` on Windows copies (B1) instead of linking, and adds the `bin` folder to the user PATH (`HKCU\Environment`), then broadcasts `WM_SETTINGCHANGE` so new terminals see it. Already-open terminals don't; the setup screen says so. Uninstall removes only the PATH entry it added.

### B3. Console windows

Covered in W2: the shell starts `todo.exe` with `CreateNoWindow`, and the scheduled task and Run key use `todow.exe`.

### B4. Processes ended together with the agent

A server started by a `todo mcp` bridge (when the app isn't installed) can be inside the agent's job object and die when the agent closes. Done: `startDetached` in `detach_windows.go` starts it with `CREATE_BREAKAWAY_FROM_JOB`, and without it when the job forbids breakaway (CreateProcess then fails with access denied). Tests run a helper in a kill-on-close job: with breakaway allowed the child outlives it; without, the child still starts but ends with the job. The Claude desktop app's job is the second kind (no breakaway, but no kill-on-close either). With the scheduled task this matters less, because bridges don't start the server.

### B5. Agent commands are often shims

`claude` here is a native `claude.exe` (`~/.local/bin`), but an npm install gives `claude.cmd`. Codex here is npm (`codex.cmd` / `codex.ps1`). `.cmd` shims run through `cmd.exe`, which has its own quoting rules; paths with spaces (a user folder like `C:\Users\Jane Doe`) need testing. Our own `todo.exe` path goes into JSON/TOML, not through a shell, except for `claude mcp add`.

### B6. Encoding

`todo` prints UTF-8. The shell reads stdout as UTF-8 and writes stdin (tokens via `--token-stdin`) without a BOM.

---

## 4. Build order

1. **Plan reviewed by the user** (this document, §5).
2. **Verify agent configs on Windows by hand.** Found so far on this PC:
   - Claude Code: `~/.claude.json`, `claude.exe` in `~/.local/bin`.
   - Codex: `~/.codex/config.toml` exists; CLI from npm.
   - Antigravity: installed in `%LOCALAPPDATA%\Programs\antigravity`, CLI `~/.gemini/bin/agy.exe`, config `~/.gemini/config/mcp_config.json` (with the `.migrated` marker, as on Mac). There's also an **Antigravity IDE** (`%LOCALAPPDATA%\Programs\Antigravity IDE`) with its own `~/.gemini/antigravity-ide/mcp_config.json`. Done: it's a separate app (2.10 vs Antigravity 2.41) with its own data folder, now a fourth agent, `antigravity-ide`, written to that file. The path is inferred and still needs a save-and-pull test in the IDE.
   Then a save-and-pull test in each agent; results go in `docs/research/agents.md`.
   Found while checking: `todo status --json` reports an agent entry that connects by URL (as made by the copy-paste setup prompt, `claude mcp add --transport http …`) as configured with the problem " doesn't exist; run `todo setup claude-code` again", because the entry has no `command`. `Status()` in `internal/agents/agents.go` should recognise URL entries and say so plainly.
3. **Go changes**, with tests on Windows CI. Done on branch `windows-app` (2026-12-22): the service and supervisor (W2), `todo cli install` copying to the `bin` folder with rename-then-replace and the user PATH entry, `stableTodoPath()` and `status --json` reporting that copy, uninstall removing the task, copies and PATH entry (and waiting for the server to stop), the data folder move (W5), and URL-type agent entries reported plainly and never rewritten by `todo cli install`. Then (same day): agent detection on Windows (`%LOCALAPPDATA%\Programs` and Program Files, `.exe`/`.cmd`/`.bat` shims, `%APPDATA%\npm` and `~/.local/bin`), Antigravity IDE as a fourth agent, and B4. The live task test passed. Left: save-and-pull tests per agent, and the Antigravity IDE config path. The original list:
   - `service_windows.go` (scheduled task or tray app as the `localserver.Service`; narrow the build tag of `service_other.go`).
   - `todo cli install` for Windows: copy to the stable `bin` folder (rename-then-replace), user PATH entry; `cliLinks()` and `status --json` report it.
   - `stableTodoPath()` returns that stable path.
   - Agent detection: Windows install folders, `.exe` / `.cmd` / `.ps1` extensions, no Unix execute bits.
   - Uninstall: Windows app paths in `removeAppLink`; `stopLocalServer` waits for the server to exit before `--delete-data` (as `stopAndWait` does).
   - Data folder move to `%LOCALAPPDATA%` (W5), with the one-time migration.
   - `todow.exe` build (W2).
4. **Shell skeleton** in `apps/windows/`: tray icon and menu, status polling (`todo status --json` every 15 s and after each action), list window, build script (`scripts/build-windows-app.ps1`: viewer `npm ci && npm run build`, `go build` with `-X main.version=…`, `dotnet publish`).
   Done on branch `windows-app` (2026-12-22). `apps/windows/TodoForAI` is a WPF app on .NET 10:
   - `TodoCli.cs` runs `todo.exe` with no console window and reads UTF-8.
   - `AppState.cs` polls `todo status --json` every 15 s and after each action.
   - `TrayIcon.cs` uses the WinForms `NotifyIcon`. Left click opens the list. Right click shows the status line, any problem, Open list, Agents (on/off per agent), Connection (Local; Remote waits for Settings), Start/Stop server and Quit. The icon turns into a warning sign when something is wrong.
   - (Replaced, see §6) `ListWindow` loads the viewer in WebView2, signed in with `todo open --print`. Other sites open in the default browser. Its web data lives in `%LOCALAPPDATA%\TodoForAI\WebView2`, apart from the items.
   - Only one copy runs per user. Starting it again shows the list. `--show-list` works at launch.
   - `scripts/make-icon.sh` (on a Mac) makes `AppIcon.ico` from the drawings in `apps/mac/Icon/`.
   Checked on this PC: the build script ran, the list window opened signed in, and status read "local, running, no problem". The test server and folders were removed afterwards. The tray menu was not clicked through on screen yet.
   Size is over the W1 estimate: the self-contained app folder is 186 MB, about 80 MB zipped, against 35-45 MB planned. The biggest parts are the .NET runtime, WPF, WinForms (13 MB, only for the tray icon) and two 15 MB copies of `todo`. .NET doesn't support trimming WPF apps. Ways to cut it, for step 8: replace WinForms with a small tray library (H.NotifyIcon) or our own `Shell_NotifyIcon` call, ship framework-dependent with Velopack installing the .NET Desktop Runtime, or make `todow.exe` a small launcher instead of a second full copy.
5. **Server startup and recovery** (W2): register, kill test, reboot test, remote → local.
   Done on branch `windows-app` (2026-12-22), except the reboot test. `todo status --json` now reports `service_exe`, the program the scheduled task runs. The app's `AppState` works like the Mac app's:
   - In local mode it runs `todo server enable --exe <its own todow.exe>` when there is no task, or when the task runs another copy (an older install, a moved folder).
   - In remote mode it runs `todo server disable`.
   - Every 15 s it restarts a server of another version (once per version) and starts a stopped one (at most once a minute).
   - If the task stops working, it registers the task again, once per launch.
   - Unlike the Mac app, it doesn't start the server again after the user picks Stop server. On the Mac, the next status check (15 s later) starts it again, which looks like a bug there.
   - Fallback: if Windows refuses the task, the app keeps the server running while it is open. The startup entry below opens it at sign-in.
   - The app itself opens in the tray at sign-in, without a window (`--background`), through `HKCU\...\Run`. The user decided on 2026-12-25 that this is on by default. The installed app writes the entry once. If the entry is gone later, someone removed it, and the app doesn't add it again. Task Manager's switch (`...\Explorer\StartupApproved\Run`) is only lifted when the user ticks the box in Settings › General. Test copies and build folders never touch the entry; uninstalling removes it.
   Live test on this PC, run from a normal terminal:
   - A task left pointing at another copy of `todow.exe` was replaced within 2 s of starting the app.
   - Killing the server: the supervisor restarted it at once.
   - Killing the supervisor: the server ended with it, and the app started the task again 11 s later.
   - Switching to a second server on port 47900 as "remote": the app removed the task within 13 s. Switching back to local: the app registered it again within 15 s.
   - Everything was removed afterwards.
   Not tested yet:
   - the reboot test (needs a sign-out or restart with the app installed);
   - the fallback (needs a PC where policy blocks tasks);
   - Stop server from the tray menu (needs a click on the tray icon).
5b. **Postgres (version 0.2).** Done on branch `windows-app` (2026-12-22), after merging `main` (v0.2.0):
   - `scripts/build-windows-app.ps1` puts the bundled Postgres in `postgres\` beside `todo.exe` (87 MB unpacked).
   - `fetchpg` had dropped `libpq.dll`: Go's `debug/pe` skips DLLs a program imports by number, and names were matched case by case. It now reads the import tables itself. It also bundles the Visual C++ runtime DLLs (`vcruntime140.dll`, `vcruntime140_1.dll`, `msvcp140.dll`) from System32, since a fresh Windows may not have them. CI had passed only because the GitHub Windows runner has its own Postgres on the PATH; CI now hides it.
   - `todo cli install` writes `postgres-location.txt` beside the copied `todo.exe`, so the copy agents run can start a server with the app's Postgres.
   - `todo server stop`, `restart`, `disable` and `todo uninstall` wait until Postgres has exited. Uninstall and disable stop the server cleanly before ending the task.
   - Postgres stays in the supervisor's job object (the job doesn't allow breakaway, so `pg_ctl` doesn't make its own). Ending the task ends Postgres at once; that is safe (write-ahead log) but is only the fallback, after a clean stop.
   - A copy run with `TODO_FOR_AI_HOME` never touches the per-user task, the `todo` command on the PATH or agent entries, so it can be tested beside a real install.
   - `config.moveHome` keeps the old data folder while `postgres\data\postmaster.pid` exists.
   Tested on this PC with the packaged copy and a test data folder: Postgres killed (back in about 2 s), `todo.exe` killed (the next start stops the leftover Postgres and starts a fresh one), a second server on the same folder (it waits, then reports "another Fetchup server is using the local database"), Stop server (no `postgres.exe` left), items kept throughout. Not tested: an elevated terminal (this account isn't an administrator), reboot.
6. **First run, Settings, Quick Add.** Done. Settings has General (server, starts at log on, open at sign-in, command-line tool, data folder, updates, uninstall), Agents, and Your list ([WINDOWS-YOUR-LIST.md](WINDOWS-YOUR-LIST.md)), which replaced the first Connection tab. Quick Add was checked on screen with a test data folder.
7. **Uninstall.** Settings → Uninstall runs `todo uninstall` (with `--delete-data --yes` if the box is ticked), removes the startup entry and the app's registry settings, then runs Velopack's `Update.exe uninstall --silent` a few seconds after the app quits. Uninstalling from Apps & features runs the same `todo uninstall` through Velopack's uninstall hook (items kept).
8. **Installer, updates, release.** Velopack 1.2.161, package id `TodoForAI`, Start menu shortcut only. Installed in `%LOCALAPPDATA%\TodoForAI\current`; no admin. The app checks GitHub releases a minute after launch, then daily, and on Check for updates. Before installing an update it runs `todo server disable` (clean stop, task removed so agents can't start the server from the old folder), ends anything still running from the app folder, then lets Velopack swap the folder; the new version registers the task again and refreshes the `todo` copy. The `v*` tag workflow has a `windows` job that adds the installer, `releases.win.json` and the update packages to the release the Mac job made; `appcast.xml` is untouched. Size: installer 131 MB, installed 271 MB.
9. **Clean-machine test** in Windows Sandbox or a new user account: install, reboot, each agent saves and pulls, Remote and back, update with agents open, uninstall. Not done yet: Windows Sandbox needs a reboot of this PC first.

---

## 5. Questions for the user

- **Q1. Shell:** WPF + .NET 10 (recommended), WinUI 3, Tauri, or Wails v3?
- **Q2. Server keeper:** scheduled task if it works without admin, else startup entry + tray supervision (recommended)? Or always the startup entry, which is simpler but doesn't restart a crashed server once the app is quit?
- **Q3. Installer and updates:** Velopack (recommended)?
- **Q4. Signing:** ship unsigned for now (recommended), or set up Trusted Signing / a certificate first?
- **Q5. Data folder:** move to `%LOCALAPPDATA%\todo-for-ai` before the first Windows release (recommended)?
- **Q6. Windows versions:** Windows 10 22H2+ and 11, x64 only at first (recommended)?
- **Q7. This PC:** may I install Go and the .NET 10 SDK with `winget`, turn on Windows Sandbox for clean-install tests, and try registering (then removing) a test scheduled task to answer W2?
- **Q8. Quit:** leave the server running, with "Stop server" as a separate item, as on Mac (recommended)?

---

## 6. The native redesign (to-do `td_zsezjz`)

**Status:** 2026-12-22. Built on a Mac: it compiles and its logic is tested, but **none of it has run on Windows yet**. The checklist below is for the first run.

### How it is built

- `apps/windows/TodoForAI/Core/` has everything that isn't WPF: the REST client and its event stream, the list with optimistic changes and Undo, grouping and wording, the forms, the tray panel's content, notification text, Markdown. No WPF types, so it runs anywhere.
- `Hub.cs` joins it to the app: one connection for the window, tray panel, Quick add and notifications. It reads the address and token from `config.toml` in the data folder that `todo status` names, after every status check. It doesn't poll the server: it follows the event stream and loads again when a window gets the focus, after sleep and after a reconnect.
- `ListWindow` is the design's window. Its title bar is its own (`WindowFrame.cs`, WPF's `WindowChrome`), with Mica on Windows 11 22H2 and later and a plain colour elsewhere. Under 720 wide it has one column; from 720 to 1040 the navigation pane shows icons only.
- `Themes/` has the colours for light, dark and high contrast, always used as `DynamicResource`. WPF's `ThemeMode` still styles menus, combo boxes, scroll bars and Settings; its accent brushes are overridden with the design's green.
- `Notifications.cs` shows toasts with a reply box without a package: two keys under `HKCU\Software\Classes` (`AppUserModelId\velopack.TodoForAI` and a `CLSID`) and a COM object in the app. If that fails, the tray icon shows a plain balloon. Uninstalling removes the keys.
- `Hotkey.cs` is Win+Alt+N. Settings says so when another app has it (OneNote's desktop app may), and can turn it off.
- WebView2 is gone. Its old folder, `%LOCALAPPDATA%\TodoForAI\WebView2`, is deleted at the next start and on uninstall.
- The app now targets `net10.0-windows10.0.19041.0` for the notification API, which adds 25 MB unpacked. It still starts on Windows 10 1809.

Different from the drawing: a row that needs you shows the agent's question, as on the web page, not the name of its last step.

Decided while building, because it wasn't drawn: "Open in browser" in the More, row and tray menus (for a look at the list outside the app); Enter sends an answer and Shift+Enter starts a new line; Quick add closes when you click elsewhere and keeps what you typed; editing the context warns when someone changed them meanwhile; the window remembers its size.

Added later (`td_n3a0yg`), the same as on the Mac: Activity in the navigation pane and earlier versions of the context (`HistoryModel.cs`, with its own line diff in `LineDiff.cs`), so neither needs the web viewer any more. What an open to-do shows and where long text is cut off is in `docs/UI-DESIGN.md`.

### Checks without Windows

`dotnet run --project apps/windows/TodoForAI.Tests` runs on any computer in about a second. It tests the logic, and reads every XAML file for what the compiler doesn't see: resource keys that don't exist or come too late, binding paths that don't exist, two-way bindings to read-only properties, setters for names not in their template, and text with too little contrast. With `-- -server <data folder>` it also tests against a running server: list, create, edit, done, Undo, answer, delete, live events, wrong token, server gone. It creates and deletes items, so give it a test server; it refuses port 47821. That list needs, in one project, a to-do that asks something, one that runs, one that is ready, one that is done and one that is cancelled, and more than 100 older steps.

### To check on Windows

In this order: the first ones are the most likely to be wrong. If a window doesn't open, look in `logs\app.log` in the data folder: errors are written there and shown once.

1. **Every window opens**, light and dark: list, New to-do, Edit, Delete's question, Quick add, tray panel, Settings (three pages), Setup (`TodoForAI.exe --show-setup`).
2. **Title bar.**
   - Drag, double click, resize from each edge and corner, Alt+Space, right click on the bar.
   - Pause over Maximize: the Snap layouts menu appears. Click Maximize and Restore.
   - Maximised: nothing is cut off at the edges, and the close button works in the very corner. Also with an auto-hide taskbar and on a second screen with another scale.
   - No second set of buttons shows behind ours. Mica shows in the title bar and the navigation pane; on Windows 10 there is a plain colour.
3. **Notifications.** With the list closed, have an agent ask something.
   - The notification has a box and Send. Type and send: the to-do is answered, and a second notification offers Copy prompt.
   - Click the notification itself: the to-do opens.
   - Quit the app with a notification waiting in the notification centre, then answer it: the app starts without opening a window and saves the answer.
   - Have the agent ask a second question on the same to-do: a new notification replaces the first. If the agent sets the status before it writes the question, the notification still shows the question (the app waits 3 seconds).
   - Answer in the list instead: the notification goes away.
   - Stop the server and send an answer: the list opens with the text in the to-do's box.
   - Start the app while something already waits: no notification. Turn them off in Settings: none.
4. **Tray icon.** Left click opens the panel beside the icon, a second click closes it, a click elsewhere closes it. With the taskbar at the top or side, from the hidden icons, on a second screen. Double click opens the list. Right click: every command is there and works.
5. **Win+Alt+N** from another app: the box has the focus. Enter adds. Ctrl+Enter adds and copies the prompt. Esc closes, and the text is still there next time. With the server stopped, adding starts it. Turn the shortcut off in Settings.
6. **List.** Click a row, tick it, Undo; arrow keys; right click on another row acts on that row; the row you ticked stays open. Scroll a long list. An agent's change appears by itself.
7. **Activity and long text** (never seen on a real PC so far). Click Activity in the navigation pane: newest first, a click opens that to-do beside it, scrolling to the end loads older entries without a jump, an agent's change appears on top and the chosen entry stays chosen. In a to-do: the copy button beside the ID; a long note, answer and your own notes are cut to five lines, and "Show more" stays open when an agent adds something; with 11 steps there is a "Show more", with 10 there isn't. Open the context, then "Earlier versions": choose one, tick and untick "Show what changed", a very long text scrolls smoothly, Esc closes. All of it at the narrowest width and in dark mode.
8. **A to-do.** Send an answer; Shift+Enter; Show the context (use `apps/shared/markdown-sample.md`: every Markdown element, with tables that wrap and tables that scroll sideways in a narrow window); the mouse wheel scrolls over that text.
9. **Forms.** Ctrl+N, Tab stays inside, Esc asks before losing text, a title over 200 characters shows the error under the field, the project list, all fields in Edit.
10. **Narrow.** Snap the window to a third or quarter: one column, click opens the to-do, Back and Esc return, the menu button opens the views, the search button opens a box. Drag the width through 720 and 1040.
11. **Keys:** Ctrl+N, Ctrl+Shift+C, Ctrl+Enter, Ctrl+F, Ctrl+Z (also while typing), F2, F5, Delete, Esc.
12. **Taskbar.** The number on the button; none at zero. Right click on it: New to-do, with the app running and not running.
12. **States.** Stop the server (Start brings the list back), a wrong token, an online database that goes away (the last copy stays with a notice, changes are off) and comes back, an empty list.
13. **Search and its badges.** Checked on 2026-12-27 on a GitHub Windows Server 2025 machine, up to 175% scale. Left for a real PC: Narrator's voice, 200%, Snap.
    - Ctrl+F, type two words: the badges appear under the heading, the best match is first and open. Click Context, All, Exact phrase, Not done; the one that is on has a green border and text. Clicking the one that is on leaves it on.
    - `Project: All` opens a menu below it. A long project name is cut, not the badge. Badges wrap onto more lines in a narrow window and at 200% scale.
    - "… more in the context  Show" after the last result: Show works with the mouse, the line itself can't be chosen, and the arrow keys pass it without getting stuck.
    - Paste "Start the to-do td_…": only that to-do. `td_nothing`: "No to-do has this ID."
    - A word that only a finished to-do has, then Not done: "Nothing found … with these filters." and Clear filters.
    - Tab goes from the search box over its Clear button to every badge and then the list; Space switches a badge and the focus stays on it. Narrator says name, number and whether it is on.
    - All of it in dark and in a high-contrast theme.
14. **First start.** Checked in the same way, with an agent's call instead of a real agent. With a new, empty list: "Try it out" names the connected agents, Copy prompt copies, and pasting it into a new chat makes the to-do appear by itself. With no agent connected the button is Connect an agent and opens Settings, Agents. Finish the only to-do: "Nothing here right now.", not "Try it out".
15. **Theme changes while running:** light to dark, a high-contrast theme and back.
16. **Narrator** reads rows, buttons, messages and errors. 125%, 150% and 200% scale.
17. **Update** from 0.2: the app comes back, the `WebView2` folder is gone. **Uninstall** (Settings, and Apps & features): the app folder is really gone after Settings → Uninstall too (`Updater.RemoveAppAfterQuit`: its quoting for `cmd.exe` was fixed without a Windows PC to try it on), the `CLSID` and `AppUserModelId` keys and the settings are gone; the to-dos are kept.

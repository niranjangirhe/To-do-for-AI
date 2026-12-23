# Windows: the "Your List" settings

The Windows app has these settings since 2026-12-23: Settings › Your list. They do the same as the ones on the Mac and are not released yet; the next release brings both. To-do: `td_dwx17n`.

## How it is built

- `Core/YourListModel.cs` has everything the tab says and does, without WPF, so the app tests cover it (`YourListTests.cs`). `Core/ListPlace.cs` has the two places and their wording.
- `YourListPage.xaml` is the tab. The last step of `SetupWindow.xaml` shows the same page with `IsSetup`: no copying from other lists, and it only asks if the list in use has to-dos (`AskIfNeeded`). An empty list on this PC links to the tab with Online chosen. `MoveDialog.xaml` is the question before a switch, drawn over the settings or setup window. Enter switches and Esc cancels.
- `AppState.cs` runs the commands below, one at a time. Status checks and the list window pause while it switches.
- `Hub.cs` identifies the list by server address and database, because the address stays the same after a switch.
- The server doesn't ask an online database by itself whether it is still there, so that one which sleeps when unused can sleep. The app asks when the settings or list window gets the focus.

## Designs to refer to

- Mac designs for these screens: https://claude.ai/artifact/MioTCG5FXcjBosVqHm3thF
- The approved designs of the whole app (Mac, Windows, web): https://claude.ai/artifact/X3FzLCZqEvcrLTpM72DW4a
- The Mac app as built: the pictures below. **Where they differ from the designs, follow the pictures**: switching changed after the user tried it.

Use the Mac designs as a reference, not as a template. Keep the same choices, order, wording and safety, and design the Windows version with the look and controls the Windows app already has ([WINDOWS-APP-PLAN.md](WINDOWS-APP-PLAN.md) §6). Say "this PC" where the Mac says "this Mac".

The designs and pictures 1, 2 and 8 can still show a third choice, "A list someone shares with you". It was removed on 2026-12-23 (`td_gzjya5`); don't build it.

The links open only for people they are shared with; the pictures are enough to work from.

| | |
|---|---|
| ![List on this Mac](images/your-list/1-this-mac.png) | ![Form for an online database](images/your-list/2-online-form.png) |
| The choices | The form for an online database |
| ![Switching to an empty list](images/your-list/3-switch-to-empty-list.png) | ![Switching when some to-dos are new](images/your-list/4-switch-with-new-to-dos.png) |
| Switching to an empty list | Switching when the other list has some of them |
| ![After switching](images/your-list/5-after-switching.png) | ![The copy failed](images/your-list/6-copy-failed.png) |
| After switching | Switched, but the copy failed |
| ![Online list unreachable](images/your-list/7-unreachable.png) | ![Dark](images/your-list/8-dark.png) |
| The online list can't be reached | Dark |

## What the screen does

1. **Status first.** One sentence on where the list is and whether it works. If it doesn't: the reason, what to do, **Try Again**, and the technical message behind **Details**.
2. **Two choices**, with "In use now" on the current one: Only on this PC / Online, for all your devices.
3. **Online:** paste the address or fill in the parts. A password pasted with the address moves to the password field at once. **Test Connection**, then **Use This List…**.
4. **Switching always asks first**, and says how many to-dos the other list doesn't have:
   - *Bring my N to-dos along* or *Start with an empty list* (*Only switch* if the other list has to-dos).
   - Bringing them is preselected if the other list is empty, or already has some of the same to-dos. Not for an unrelated list.
   - If there is nothing new, say so and only offer **Switch**.
5. **If a test or a switch fails, nothing changes**, and the screen says so. If the switch worked but the copy failed, say where the to-dos are safe and offer **Try Again**.
6. **Advanced** copies to-dos from another list into the one in use.

## Commands

The app keeps no logic of its own: it runs `todo`, always with `--json`.

| Step | Command |
|---|---|
| Where the list is now | `todo status --json`: `database` (`local` or a host), `provider`, `online_address` (no password), `running`, `problem`, `problem_detail` |
| Test | `todo config test database online --stdin`, or `… local` |
| Count what could come along | `todo copy --to online --stdin --dry-run`, or `--to local --dry-run` |
| Switch | `todo config set database online --stdin`, or `… local` |
| Bring to-dos along, after the switch | `todo copy --from local`, or `--from online` |

- **The address goes in on standard input only**, never as an argument: arguments show in the process list. Send JSON: `{"address": "…", "password": "…"}`, or `host`, `port`, `database`, `user`, `password`. Without `--stdin`, the saved online address is used. Without a password, the saved one is used if host and user are the same.
- Success: exit code 0 and `{"ok": true, "items": 3, "skipped": 6, "projects": 1, "has_list": true, "provider": "Neon"}` (the fields that apply).
- Failure: exit code 1 and `{"ok": false, "code": "wrong_password", "message": "…", "detail": "…"}` on **standard output**; standard error is empty. Show `message`; put `detail` behind Details.

## Learned on the Mac

- **Make whole rows clickable**, not only the radio button or the arrow of Advanced. This was the user's first complaint.
- **Don't say "nothing is copied by switching".** Someone moving online expects their to-dos to come along. That was the second.
- The server's address stays the same after a switch, so the list window must treat a changed `database` as **another list**: drop its rows, selection, undo and notification state, and load again.
- Pause status checks and the list window while switching; the server is away for a moment.
- Run the test and the count one after the other. Both may start the local database, and one could stop it under the other.
- To Neon, a switch took about 7 seconds and a copy about 4 with a 250 ms round trip, now and then 10 seconds more. Show that something is happening, and allow up to two minutes.
- Which to-dos are copied is decided by `todo`: those with neither the same ID nor the same contents in the other list.

## Checked on Windows

On 2026-12-23, with the installed app in Windows Sandbox (Windows 11) and a second Postgres as the online database. The Go tests that run the real program (`cmd/todo/dbconfig_test.go`) now run on Windows too.

- [x] Switching restarts the server under the scheduled task
- [ ] The same with the startup entry, on a PC that refuses the scheduled task
- [x] A switch that fails goes back to the list that worked
- [x] An agent that stays connected follows the switch
- [x] Copying from the local database while the online one is in use
- [x] No console window appears, and the password isn't in the process list or the logs
- [x] The online database goes away and comes back while the app is open
- [x] Keyboard, light and dark, 100% scaling, a small window
- [x] Names for screen readers, read through UI Automation
- [ ] Narrator by ear
- [ ] 200% scaling
- [ ] A real Neon or Supabase database from the Windows app
- [ ] Windows 10

Use a separate `TODO_FOR_AI_HOME` with its own port and an empty test database. Never test against the user's real list.

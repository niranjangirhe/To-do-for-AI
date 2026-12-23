# Where the list is kept: settings plan

Status: **approved on 2026-12-23. Go part, Mac and Windows screens built.** Checked against a real Neon project the same day. Not released yet: Mac and Windows ship together. Windows: [WINDOWS-YOUR-LIST.md](WINDOWS-YOUR-LIST.md). Left: the check against Supabase (step 4). To-do: `td_dwx17n`. The web page gets no settings in the next release; that part is `td_r3fwj5`.

Mockups (Mac): https://claude.ai/artifact/MioTCG5FXcjBosVqHm3thF

Scope of this plan: the shared Go part and the Mac screens. Windows and web use the same commands and wording afterwards.

## The screen

Settings gets a **Your List** tab in place of Connection. It says where the list is now, then offers two choices:

| Choice | Means | Asks for |
|---|---|---|
| Only on this Mac | Local server, local database (default) | Nothing |
| Online, for all your devices | Local server, online Postgres | Address and password |

Setup asks the same as its last step, and an empty local list offers the online one (`td_myhw7j`, 2026-12-23). Both reuse this form.

A third choice, "A list someone shares with you" (a remote server), was planned and built, then removed on 2026-12-23 at the user's request (`td_gzjya5`), in the apps and in `todo`.

Switching between the list on this Mac and the online one asks, before it happens, whether to bring along the to-dos the other list doesn't have (with their number). This is preselected if the other list is empty or already shares to-dos with this one, not for an unrelated list. If the copy fails after the switch, the screen says so and offers Try Again. Copying is also under Advanced.

## Decisions

| | Proposal | Why |
|---|---|---|
| Password | Stays in `config.toml`, readable only by the user, as the access tokens are | The Mac app is signed ad hoc by default, so macOS may ask for Keychain access again after each update. Can move to the Keychain once releases use a Developer ID |
| Same to-do in both lists when copying (same ID, or the same contents) | Keep the one already in the destination, and count it as skipped | Never overwrites. "Newer wins" could undo an edit without anyone noticing |
| Copying from an older database version | Refuse, and ask to open that list once with this version first | The source must not be changed by a copy |
| Self-hosted Postgres at home | Encryption required there too; a self-signed certificate is accepted | Already how `store.ParseAddress` works |
| Web page | Not in the next release (user, 2026-12-23). Decide when `td_r3fwj5` starts | The Mac app uses the `todo` command, so nothing here depends on it |

## Shared part in Go

New commands, all with `--json`. Addresses and passwords arrive on standard input only.

- `todo config test database`: connects, checks sign-in, encryption, permission and version, and counts the to-dos. Changes nothing, so it can't use `store.Open`, which creates tables.
- `todo config set database online | local`: tests, saves, then restarts the server. If the new server reports a problem, the old setting is put back and the server restarted.
- `todo copy --from local | online [--dry-run]`: copies into the list in use, or with `--to` out of it, in one transaction. `--dry-run` gives the counts for the confirmation.

Details:
- Switching to this Mac keeps the online address under another key (`saved_database_url`), so switching back needs no retyping. An older `todo` ignores that key.
- Errors get a code (wrong password, host not found, no answer, no encryption, no permission, newer version). The apps turn the code into a sentence that says what to do; the driver's text goes under Details, with the password removed.
- Copying from the local database while the online one is in use means starting the local Postgres for the length of the copy. It must respect the folder lock in `localpg`.
- Copy keeps IDs, authors, dates, all context versions, progress and tags. Projects match by git remote. Search data is rebuilt.

- `/health` reports an online database that stops answering after the start, from the last query that failed. A working database is never pinged, so Neon can sleep; the loss shows at the next request.

## Order of work

1. Go: test, set, switch back on failure, with tests.
2. Go: copy, with tests for duplicates, shared git remotes, an interrupted copy and an unchanged source.
3. Mac: the Your List tab and the unreachable state, then the copy section.
4. Check with a separate test project on Neon and on Supabase, never the live list. The user creates these or approves it.
5. README and release notes. Releasing needs separate approval.

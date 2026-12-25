# Postgres

Since 0.2.0, Postgres is the only database. The user decided this on 2026-12-22: the well-known online providers are mostly Postgres, and one database beats two. There is no import from SQLite in the app.

## Decisions

| | Choice | Why |
|---|---|---|
| Version | **18.7** (newest at the time) | User's choice. 17 would have been a smaller download |
| Source | `embedded-postgres-binaries` by zonky.io, Maven Central, pinned by checksum in `internal/tools/fetchpg` | Ready-made for Mac (universal), Windows x64, Linux |
| Where the list is | On this computer (default), or `database_url` in `config.toml` | Same code for both; screens come with `td_dwx17n` |
| Online database unreachable | The server starts, says why, and keeps retrying | Falling back to the local list would put items in two places |
| Driver | `pgx` through `database/sql`, no named prepared statements | Works behind connection poolers |
| Schema | Own schema `todo_for_ai`, names always in full | Supabase publishes `public` through its API; poolers don't keep `search_path` |
| Online encryption | Required except for 127.0.0.1. The certificate is checked only with `sslmode=verify-full` | Supabase signs with its own authority, which computers don't know |

## Measured on an Apple silicon Mac

| | |
|---|---|
| Added to the app | 129 MB on disk, about 32 MB compressed (the full package is 326 MB) |
| Memory, idle | about 14 MB |
| First start (creates the database) | 1 to 6 s |
| Later starts | about 0.2 s |

Half of the size is language data for ICU, which Postgres links to but we don't use.

## How the local database runs (`internal/localpg`)

- `todo serve` takes its port, answers `/health`, then opens the database. Other requests wait for it.
- Folder `postgres/` in the data folder: `data/`, `password` (random), `postgres.log`, `lock`. It listens on 127.0.0.1 only, on a new free port at each start.
- The `lock` file is held from before Postgres starts until after it stops, so two servers never use one folder, and a new version waits for the old one to finish.
- Postgres dies: restarted within about 2 s. `todo` is killed: Postgres stays, and the next `todo` stops it and starts its own. A pid file left from before a reboot is checked against the running program first.
- Creating the database happens under another name and ends with a rename, so an interrupted first run starts over.

## Several servers on one database

Two changes at the same moment can wait for each other, or one deletes what the other links to. Postgres then refuses one of them, and the server makes it again (`store.IsCollision`).

Every change locks its item's row first, and a new project for a repository is created once even when two devices do it together. Schema upgrades run in one transaction under a lock. An older `todo` refuses a newer database.

Change events are still per server: the viewer on one device doesn't refresh by itself for changes made on another.

From 0.6 on the local Postgres also runs with an online list and keeps a copy of it in a second database, with a queue of the changes that aren't online yet: `DESIGN.md`, section 15. So that folder can hold changes that are nowhere else.

## Schema changes and backups

Using an online list of an older version in Settings › Your List, setup or `todo config set database` asks first (`--upgrade`), because older versions on other computers can't open it after that. A new version of the app upgrades the list it already uses without asking.

A failed upgrade is undone by Postgres itself. Before a list, local or online, goes to a newer schema, the server saves it to `backups/` in the data folder of the computer that upgrades it (`internal/store/backup.go`). If that fails, the list isn't upgraded.

- The file is gzipped text, one JSON object per line: a head with the schema version, one line per row, and an end with the number of rows, so a file that is cut off is noticed. We ship no `pg_dump`, and the bundled one couldn't read every online server anyway.
- It holds the list as it was when the upgrade began. What another device writes in the seconds until the tables are locked is in the upgraded list, but not in the file.
- Only the user can read the files. They are kept until the user deletes them, starts fresh or removes the app with its data. A new list and a start without an upgrade make none.
- `todo restore <file> --to local|online` puts one back, into an empty list only, and upgrades it to the current schema.

A new migration may meet devices that are writing. It must not wait for a lock while it holds one that they need; see the start of the trigger part in `0004_changes.sql`.

Neon ignores settings sent when connecting, such as `default_transaction_read_only`: set them per transaction.

## Before the next major Postgres version

Postgres 19 can't open an 18 data folder. `localpg` refuses with a message. Moving on needs a conversion step: start the old version, copy the rows into a new database, keep the old folder. Postgres 18 gets fixes until late 2030.

## Not covered

- Windows on ARM: no package exists; x64 runs under emulation. Not tried.
- Real Supabase projects: not tried yet. Neon is, straight and through its pooler, with Postgres 18 (2026-12-25): backup, restore, migration `0004` and the change numbers. Run it with `TODO_TEST_ONLINE` (`internal/store/changes_test.go`).

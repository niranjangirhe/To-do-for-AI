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

Every change locks its item's row first, and a new project for a repository is created once even when two devices do it together. Schema upgrades run in one transaction under a lock. An older `todo` refuses a newer database.

Change events are still per server: the viewer on one device doesn't refresh by itself for changes made on another.

## Before the next schema change

A failed upgrade is undone by Postgres itself. A copy of the local list before upgrading (SQLite had one) doesn't exist yet; add it with the first migration after `0001`.

## Before the next major Postgres version

Postgres 19 can't open an 18 data folder. `localpg` refuses with a message. Moving on needs a conversion step: start the old version, copy the rows into a new database, keep the old folder. Postgres 18 gets fixes until late 2030.

## Not covered

- Windows on ARM: no package exists; x64 runs under emulation. Not tried.
- Real Supabase and Neon projects: not tried yet.

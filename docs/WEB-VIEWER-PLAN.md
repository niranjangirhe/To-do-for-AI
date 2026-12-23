# REST API + Local Web Viewer: Build Plan (draft for review)

**Status:** decisions approved 2026-12-20 (all recommendations). Steps 0–7 built. On 2026-12-22 the pages were rebuilt to the approved redesign (`UI-DESIGN.md`, to-do `td_h9ehqa`), which also adds the editing planned in D5. **Section 6 describes the viewer as it is now**; section 1 is the first version, kept for the record.

**Goal:** see what is happening. A browser page served by the server already running on your Mac (`http://127.0.0.1:47821`) that shows every item, its summary, context and how it changed, its progress timeline, and which agent did what, **updating live as agents work**.

Two things are built here, in this order:
1. **REST API (`/api/v1`)**: the viewer, the CLI and the Mac app all need it (PLAN.md Phase 2). It reuses the core, so the rules stay in one place.
2. **Local web viewer**: pages served at `/` by the same server, inside the same `todo` binary.

**Not this:** the hosted multi-user web/server version (accounts, TLS) stays in V2. But the same pages will later show inside the **Mac app window**, the **Windows app**, and the **V2 web version**, so this is built once.

---

## 1. What it looks like (first version)

```
┌───────────────────────────────────────────────────────────────────────────────┐
│ To-do for AI                         [ search…            ]   ● live          │
├──────────────┬────────────────────────────────────────────────────────────────┤
│ All items  12│  Open · In progress · Blocked · Done            Kind: All ▾   │
│ Handoffs    2│ ───────────────────────────────────────────────────────────────│
│              │  ● Add offline sync to the mobile app          in progress     │
│              │    Queue writes locally and reconcile…   mobile · codex · 2m   │
│ PROJECTS     │  ○ Fix login redirect                          open · high     │
│ mobile      5│    Users land on 404 after OAuth.        web · claude-code · 1h│
│ web         4│  ⇄ Finish the export command                   handoff → codex │
│ No project  3│    JSON done; Markdown half done…        cli · claude-code · 3h│
│              │                                                                 │
│ ACTIVITY     │                                                                 │
│ codex pulled │                                                                 │
│  td_8f2k · 2m│                                                                 │
│ claude-code  │                                                                 │
│  created · 1h│                                                                 │
└──────────────┴────────────────────────────────────────────────────────────────┘
```

Item page: title, status, project, tags; summary and notes; **context rendered as Markdown** with a **version history** (who changed it, when, and a diff between versions); the **progress timeline** with an author badge on each entry.

---

## 2. Decisions

### D1. Frontend stack: **React 19 + Vite + TypeScript** (same as the marketing site)

- Lives in `apps/viewer/`. `vite build` output is **embedded in the Go binary** (`go:embed`), so it's still **one file to ship** and the Mac app needs nothing extra.
- **Styling:** plain CSS reusing the marketing site's colours and type (paper / ink / green), so the product and site look like one thing. No component library.
- **Small dependencies only:** a tiny router (`wouter`, ~2 KB) for real URLs (`/items/td_8f2k3x`, so `todo open td_8f2k3x` can deep-link), a Markdown renderer (`marked`) with a sanitizer (`DOMPurify`), and a small text-diff library for context versions. No state-management library: a small fetch hook plus live events is enough.
- **Dev loop:** `vite dev` on port 5173 proxies `/api` to the local server, so UI changes reload instantly.

### D2. REST API shape: **`/api/v1`, JSON, same rules as MCP**

| Method + path | Does |
|---|---|
| `GET /api/v1/items` | List summaries. Query: `repo`, `project_id`, `kind`, `status`, `q`, `include_done`, `limit`, `cursor` |
| `POST /api/v1/items` | Create (returns item + similar items) |
| `GET /api/v1/items/{id}` | Full item. `?include=context,progress` |
| `PATCH /api/v1/items/{id}` | Update fields / status |
| `DELETE /api/v1/items/{id}` | Delete |
| `PUT /api/v1/items/{id}/context` | New context version (`mode`: replace / append) |
| `GET /api/v1/items/{id}/context/versions[/{v}]` | Version list / one version's text |
| `POST /api/v1/items/{id}/progress` | Add a progress step |
| `POST /api/v1/items/{id}/pull` · `/complete` · `/convert` | Workflow actions |
| `GET /api/v1/projects` · `POST /api/v1/projects` | Projects |
| `GET /api/v1/activity` | Recent activity across all items (feed) |
| `GET /api/v1/events` | Live updates (Server-Sent Events) |

- **Versioned (`/v1`)** because the CLI or app may be a different version from the server. MCP doesn't need this: the protocol negotiates versions itself.
- **Errors** are JSON with the same agent-friendly messages: `{"error": {"code": "invalid", "field": "summary", "message": "…"}}` with 400 / 401 / 404.
- **Author:** the CLI sends `X-Todo-Author: human:niranjan` or `agent:codex`; viewer actions are `human:<your name>`. Your name defaults to your macOS user name, editable in `config.toml` (`user_name`).

### D3. Signing in from a browser: **one-time link** (`todo open`)

A browser can't send the access token by itself, and the server must not accept requests from just any web page.
- `todo open [item-id]` (and later the Mac app's "Open" button) asks the server for a **one-time code** (valid 60 s, single use) and opens `http://127.0.0.1:47821/auth?code=…`.
- The server swaps the code for a **session cookie** (`HttpOnly`, `SameSite=Strict`) and redirects to the page.
- Opening the URL without a session shows: *"Open this from the To-do for AI app, or run `todo open`."*
- Cross-site requests are already blocked (`CrossOriginProtection`, Host check), which also covers cookie-based requests.
- The hosted V2 version gets real accounts instead; this design doesn't get in the way of that.

### D4. Live updates: **Server-Sent Events** (`/api/v1/events`)

- After every write, the core publishes a small event (`{type: "item.updated", id, author, at}`). The server fans it out to open viewer tabs, and the page refetches just that item.
- SSE is plain HTTP, one direction, reconnects by itself, and needs no library on either side. Polling every few seconds would be simpler but laggy and wasteful; WebSockets would be more than this needs.
- One server process owns the database, so an in-memory publisher is enough. A hosted multi-instance server (V2) would need a shared one; not now.

### D5. Scope of the first version: **read-only + live** (recommended)

- **First:** list, filters, search, item page, context versions with diff, progress timeline, activity feed, live updates.
- **Next step, right after (built with the redesign, section 6):** human actions in the viewer: create an item, edit fields, change status, add a progress note, complete with a note.
- Read-only first gets you visibility sooner and keeps the first version small. The API supports editing from day one, so adding it is UI work only.

---

## 3. Bottlenecks, and how we handle them

### B1. The Go build now depends on a Node build
`go build` embeds `internal/webui/static/app`, which only exists after `npm run build`.
**Solution:** a placeholder page is embedded when `internal/webui/static/app` is missing, so plain `go build` and `go test` always work. `make build` (and CI) runs the web build first, then the Go build. Built files are **not** committed.

### B2. Agent-written context is untrusted text
Context can contain HTML or scripts copied from web pages or issues. Rendering it as-is in the viewer would be an XSS hole on a page that can change your data.
**Solution:** Markdown is rendered with raw HTML **disabled**, then sanitized (DOMPurify). Links open in a new tab with `rel="noopener noreferrer"`. A strict Content-Security-Policy header (no inline scripts, same-origin only) as a second layer.

### B3. A running server older than the binary (gap found last turn)
After rebuilding or upgrading `todo`, the server that's already running stays on the old version, so new API routes or the viewer would 404.
**Solution (step 0 below):** `/health` already reports the version. The bridge, CLI and `todo open` compare it with their own; if the local server is older, they ask it to shut down (`POST /api/v1/admin/shutdown`, token-only) and start the new one.

### B4. Activity feed without a separate history table
Progress already records created / status changes / pulls / done / agent steps. Context edits live in `context_versions`. Field edits (title, tags) aren't recorded anywhere yet.
**Solution:** the activity feed combines progress entries and context versions (one query, newest first). Field edits stay invisible for now. If that turns out to matter, add an `events` table later.

### B5. Live updates and long-lived connections
SSE keeps one HTTP connection open per viewer tab.
**Solution:** the server has no write timeout on that route, sends a heartbeat every 25 s, and closes idle streams on shutdown. Browsers reconnect by themselves, and the page refetches on reconnect so nothing is missed.

### B6. The dev server and the security checks
In development the page comes from Vite (port 5173), not the server.
**Solution:** Vite proxies `/api` with the Host rewritten to `127.0.0.1:47821`, and a dev-only `todo open --dev` sets the cookie for the proxy. Production has no dev exceptions.

---

## 4. Build order

Each step ends with something that runs and is tested.

0. ✅ **Restart outdated local server** (B3): version check in bridge, plus the shutdown endpoint. Tests.
1. ✅ **Core additions**: event publisher (after each committed write), activity query, `user_name` in config.
2. ✅ **REST API v1**: all routes in §2-D2, JSON errors, author header. HTTP tests for the full lifecycle (same scenarios as the MCP tests).
3. ✅ **Browser sign-in**: one-time codes, session cookies, `/auth`, `todo open [id]`. Tests for expiry, single use, cookie flags, cross-site rejection.
4. ✅ **Live events**: `/api/v1/events` SSE. Test: a write shows up on a connected stream.
5. ✅ **Web scaffold**: `apps/viewer/` (React + Vite + TS), shared styles, embed + placeholder, `Makefile`, CI builds web then Go.
6. ✅ **Pages**: list with filters and search, item page (safe Markdown, version history with diff, progress timeline), activity feed, live updates.
7. ✅ **Try it with real data**: install the new `todo`, use To-do for AI from your Claude Code, and watch the viewer.

**Then:** editing in the viewer (D5) → CLI (PLAN Phase 3) → Mac app (which shows these same pages in its window).

---

## 5. Questions for you

- **Q1. Stack:** React 19 + Vite + TypeScript in `apps/viewer/`, embedded in the binary, styled like the marketing site. OK?
- **Q2. First version scope:** read-only + live updates, with editing as the very next step (recommended), or include editing from the start?
- **Q3. Sign-in:** `todo open` one-time link → session cookie. OK?
- **Q4. Live updates:** Server-Sent Events (recommended), or simple polling?
- **Q5. Your name on viewer actions:** default to your macOS user name (editable in config). OK?

---

## 6. The redesign (built 2026-12-22)

One screen for everyone; the Simple / Advanced switch is gone. Views along the top, cards in groups, the to-do beside the list from 900 px wide and as its own page below that. Phones (640 px and less) get their own layout.

### Addresses

A to-do always has its own address. The query says which list is around it, so Back, reload and new tabs keep it. Old links keep working.

| Address | Shows |
|---|---|
| `/` or `?view=open` | Overview: Needs you, Running, Ready to start |
| `?view=blocked`, `active`, `ready`, `done` | One group |
| `?view=all` | Everything, finished too |
| `?view=activity` | What happened lately |
| `?project=<id>` or `none`, `?kind=handoff`, `?q=`, `?session=` | Filters, which combine with any view |
| `/items/<id>` + any of the above | The to-do beside that list, or as a page when narrow |
| `/items/<id>?full=1` | Always as a page |

### Decided for what the design didn't draw

- **Projects:** a quiet button by the page title, and in the palette. "No project" is filtered in the page; the server has no such filter.
- **Handoffs, everything, activity, shortcuts:** the "…" menu by the title, and the palette. On phones that menu also holds projects and theme.
- **Phone views:** one row under the title that scrolls sideways. The chosen view is always scrolled into sight.
- **Notes for the agent** holds the version history and diffs. **Details** (closed at first) holds priority, project, tags, who created and changed it, and the chats that worked on it, with their "everything from this chat" link and resume command.
- **Connection:** a small dot by the name. A banner appears only when the list is stopped, unreachable or signed out, says from when the copy is, and goes away by itself.
- **Theme:** the sun button: same as this device, light or dark. `public/theme.js` applies it before the first paint.
- **Edit** is a dialog, on phones too. It sends only what changed, asks before throwing changes away, and says so if an agent changed its notes in the meantime.
- **Delete** is in the edit dialog and the palette, and asks first.
- **Single letters** (N, C, E, / and ?) can be switched off in the shortcuts window. ⌘Z or Ctrl Z also works while Undo is offered.

### How it works

| File | Does |
|---|---|
| `words.ts` | The words for groups, names, steps and questions, the same on Mac and Windows |
| `urls.ts` | Reads and writes the addresses above |
| `live.tsx` | The event stream, retries, and `useQuery`: refetches on every change, focus and reconnect |
| `actions.tsx` | Every change, shown at once and laid over the server's data until that is as new; Undo; messages |
| `List.tsx`, `ItemView.tsx`, `Forms.tsx`, `Palette.tsx` | The screens |

- **Cards** are one real link stretched over the card, with the circle and copy button above it, so new-tab clicks work and nothing interactive is nested.
- **Last step, question and handoff name** aren't in list results, so those rows are fetched one by one, four at a time, and again only when they change.
- **Hidden tabs** close their event stream after 5 seconds. Browsers allow about six connections to one plain-http address across all tabs, so a seventh tab would otherwise never load. It also keeps an online database from being kept awake.
- **Copying** tries the clipboard API, then the old copy command (which works on plain `http`), then shows the text selected.
- **Typed text is kept** when something fails: answers and new to-dos are drafts in the tab's session storage.
- **Agent text** is shown as text, or as Markdown with raw HTML shown literally and the result sanitized. Links open only http and https addresses; pictures become links, so nothing loads from elsewhere.

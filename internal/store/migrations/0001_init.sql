-- Initial schema. See docs/DESIGN.md §2–§6.

CREATE TABLE projects (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    git_remote  TEXT UNIQUE,              -- normalized host/owner/repo, or NULL
    created_at  TEXT NOT NULL
);

CREATE TABLE items (
    id              TEXT PRIMARY KEY,
    kind            TEXT NOT NULL CHECK (kind IN ('todo', 'handoff')),
    title           TEXT NOT NULL,
    notes           TEXT NOT NULL DEFAULT '',
    summary         TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL,
    priority        TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    project_id      TEXT REFERENCES projects (id) ON DELETE SET NULL,
    for_agent       TEXT NOT NULL DEFAULT '',
    created_by      TEXT NOT NULL,        -- JSON author
    updated_by      TEXT NOT NULL,        -- JSON author
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    completed_at    TEXT,
    context_version INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX items_project_updated ON items (project_id, updated_at DESC);
CREATE INDEX items_status_updated ON items (status, updated_at DESC);

-- Every version of an item's context is kept.
CREATE TABLE context_versions (
    item_id    TEXT NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    body       TEXT NOT NULL,
    author     TEXT NOT NULL,             -- JSON author
    created_at TEXT NOT NULL,
    PRIMARY KEY (item_id, version)
);

-- Append-only timeline. Rows are removed only when their item is deleted.
CREATE TABLE progress (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id TEXT NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    at      TEXT NOT NULL,
    author  TEXT NOT NULL,                -- JSON author
    step    TEXT NOT NULL,
    note    TEXT NOT NULL DEFAULT ''
);

CREATE INDEX progress_item ON progress (item_id, id);

CREATE TRIGGER progress_append_only
BEFORE UPDATE ON progress
BEGIN
    SELECT RAISE(ABORT, 'progress is append-only');
END;

CREATE TABLE tags (
    item_id TEXT NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (item_id, tag)
);

-- Full-text search over the text people and agents search for.
-- Kept in sync by the core inside the same transaction as each write.
CREATE VIRTUAL TABLE items_fts USING fts5 (
    item_id UNINDEXED,
    title,
    notes,
    summary,
    context,
    tokenize = 'porter unicode61'
);

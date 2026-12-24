-- Links between items. See docs/DESIGN.md §13.
--
-- Each link is stored once and shown on both items:
--   related: from_id and to_id belong together (either order)
--   after:   from_id comes after to_id
--   parent:  to_id is the parent of from_id
-- Links say how items belong together. They never block or order work.

CREATE TABLE todo_for_ai.links (
    from_id    text COLLATE "C" NOT NULL REFERENCES todo_for_ai.items (id) ON DELETE CASCADE,
    to_id      text COLLATE "C" NOT NULL REFERENCES todo_for_ai.items (id) ON DELETE CASCADE,
    type       text NOT NULL CHECK (type IN ('related', 'after', 'parent')),
    created_by jsonb NOT NULL,            -- author
    created_at timestamptz NOT NULL,
    PRIMARY KEY (from_id, to_id),
    CHECK (from_id <> to_id)
);

-- Two items have one link at most, whichever way round it was written.
CREATE UNIQUE INDEX links_pair ON todo_for_ai.links (LEAST(from_id, to_id), GREATEST(from_id, to_id));
-- An item has one parent at most.
CREATE UNIQUE INDEX links_one_parent ON todo_for_ai.links (from_id) WHERE type = 'parent';
CREATE INDEX links_to ON todo_for_ai.links (to_id);

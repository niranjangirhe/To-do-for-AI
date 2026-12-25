-- Numbered changes, so that a device can ask "what changed after number N?".
-- See docs/DESIGN.md §14.
--
-- Triggers fill these tables, not the program: a server of an older version
-- that is still running on another device writes here too.

-- One row. A list restored from a backup gets a new list_id: its numbers
-- start over, so a copy made of the old one can't go on from there.
CREATE TABLE todo_for_ai.list_state (
    one         boolean PRIMARY KEY DEFAULT true CHECK (one),
    list_id     text NOT NULL DEFAULT gen_random_uuid()::text,
    last_change bigint NOT NULL
);

-- The number of the last change to each to-do, with everything that belongs
-- to it, and to each project. Rows of deleted ones stay.
CREATE TABLE todo_for_ai.changes (
    kind    text NOT NULL CHECK (kind IN ('item', 'project')),
    id      text COLLATE "C" NOT NULL,
    change  bigint NOT NULL,
    deleted boolean NOT NULL DEFAULT false,
    PRIMARY KEY (kind, id)
);

CREATE INDEX changes_change ON todo_for_ai.changes (change);

-- Changes sent by a device that are already in the list, by the id the
-- device gave them. One that is sent twice is applied once.
CREATE TABLE todo_for_ai.applied_ops (
    id text COLLATE "C" PRIMARY KEY,
    at timestamptz NOT NULL
);

-- The number of this transaction. Taking it locks the counter until the
-- commit, and the triggers run only right before that: numbers follow the
-- order of the commits, and who sees number N has seen all before it.
CREATE FUNCTION todo_for_ai.this_change() RETURNS bigint
LANGUAGE plpgsql AS $$
DECLARE
    n bigint := NULLIF(pg_catalog.current_setting('todo_for_ai.this_change', true), '')::bigint;
BEGIN
    IF n IS NULL THEN
        UPDATE todo_for_ai.list_state SET last_change = last_change + 1 RETURNING last_change INTO STRICT n;
        PERFORM pg_catalog.set_config('todo_for_ai.this_change', n::text, true);  -- until the end of the transaction
    END IF;
    RETURN n;
END;
$$;

CREATE FUNCTION todo_for_ai.item_did_change(item text) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO todo_for_ai.changes AS c (kind, id, change, deleted)
    VALUES ('item', item, todo_for_ai.this_change(), NOT EXISTS (SELECT 1 FROM todo_for_ai.items i WHERE i.id = item))
    ON CONFLICT (kind, id) DO UPDATE SET change = excluded.change, deleted = excluded.deleted
    WHERE c.change <> excluded.change OR c.deleted <> excluded.deleted;
$$;

CREATE FUNCTION todo_for_ai.note_item() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM todo_for_ai.item_did_change(COALESCE(NEW.id, OLD.id));
    RETURN NULL;
END;
$$;

CREATE FUNCTION todo_for_ai.note_part_of_item() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM todo_for_ai.item_did_change(COALESCE(NEW.item_id, OLD.item_id));
    RETURN NULL;
END;
$$;

-- A link shows on the items at both its ends.
CREATE FUNCTION todo_for_ai.note_link() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN
        PERFORM todo_for_ai.item_did_change(OLD.from_id), todo_for_ai.item_did_change(OLD.to_id);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        PERFORM todo_for_ai.item_did_change(NEW.from_id), todo_for_ai.item_did_change(NEW.to_id);
    END IF;
    RETURN NULL;
END;
$$;

CREATE FUNCTION todo_for_ai.note_project() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO todo_for_ai.changes AS c (kind, id, change, deleted)
    VALUES ('project', COALESCE(NEW.id, OLD.id), todo_for_ai.this_change(),
            NOT EXISTS (SELECT 1 FROM todo_for_ai.projects p WHERE p.id = COALESCE(NEW.id, OLD.id)))
    ON CONFLICT (kind, id) DO UPDATE SET change = excluded.change, deleted = excluded.deleted
    WHERE c.change <> excluded.change OR c.deleted <> excluded.deleted;
    RETURN NULL;
END;
$$;

-- Other devices may be writing right now. Wait for them, but only while
-- holding nothing they could wait for: otherwise their change would fail.
-- Nearly every write begins with items, so that is the one to wait for; if
-- another table is still taken after it, let go of all and start again.
DO $$
DECLARE
    until timestamptz := clock_timestamp() + interval '30 seconds';
BEGIN
    LOOP
        BEGIN
            LOCK TABLE todo_for_ai.items IN EXCLUSIVE MODE;
            LOCK TABLE todo_for_ai.projects, todo_for_ai.context_versions, todo_for_ai.progress, todo_for_ai.tags,
                       todo_for_ai.questions, todo_for_ai.links IN EXCLUSIVE MODE NOWAIT;
            EXIT;
        EXCEPTION WHEN lock_not_available THEN  -- this undoes both locks
            IF clock_timestamp() > until THEN
                RAISE;
            END IF;
        END;
        PERFORM pg_sleep(0.02 + random() * 0.05);
    END LOOP;
END;
$$;

CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.projects
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_project();
CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.items
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_item();
CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.context_versions
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_part_of_item();
CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.progress
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_part_of_item();
CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.tags
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_part_of_item();
CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.questions
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_part_of_item();
CREATE CONSTRAINT TRIGGER note_change AFTER INSERT OR UPDATE OR DELETE ON todo_for_ai.links
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION todo_for_ai.note_link();

-- What is there already is change number 1.
INSERT INTO todo_for_ai.list_state (last_change) VALUES (1);
INSERT INTO todo_for_ai.changes (kind, id, change) SELECT 'project', id, 1 FROM todo_for_ai.projects;
INSERT INTO todo_for_ai.changes (kind, id, change) SELECT 'item', id, 1 FROM todo_for_ai.items;

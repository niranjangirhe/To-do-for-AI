-- Questions an agent asks the user about one item. See docs/DESIGN.md §12.
--
-- A question is open until it is answered, or closed without an answer:
-- withdrawn by an agent, or its item was finished first.

CREATE TABLE todo_for_ai.questions (
    id          text COLLATE "C" PRIMARY KEY,
    item_id     text COLLATE "C" NOT NULL REFERENCES todo_for_ai.items (id) ON DELETE CASCADE,
    question    text NOT NULL,
    status      text NOT NULL CHECK (status IN ('open', 'answered', 'closed')),
    asked_by    jsonb NOT NULL,           -- author
    asked_at    timestamptz NOT NULL,
    answer      text NOT NULL DEFAULT '',
    answered_by jsonb,                    -- author; NULL until answered
    answered_at timestamptz,
    on_behalf   boolean NOT NULL DEFAULT false,  -- an agent answered because the user told it to
    closed_at   timestamptz
);

CREATE INDEX questions_item ON todo_for_ai.questions (item_id, asked_at, id);
CREATE INDEX questions_open ON todo_for_ai.questions (item_id) WHERE status = 'open';

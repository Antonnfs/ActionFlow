-- +goose Up
CREATE TABLE tasks (
    id           uuid        PRIMARY KEY,
    workspace_id uuid        NOT NULL,
    meeting_id   uuid,
    title        text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    description  text        CHECK (char_length(description) <= 5000),
    assignee_id  uuid,
    status       text        NOT NULL CHECK (status IN ('pending', 'in_progress', 'completed', 'cancelled')),
    priority     text        NOT NULL CHECK (priority IN ('low', 'normal', 'high')),
    source       text        NOT NULL CHECK (source IN ('manual', 'ai')),
    due_at       timestamptz,
    version      integer     NOT NULL CHECK (version > 0),
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT tasks_ai_requires_meeting CHECK (source <> 'ai' OR meeting_id IS NOT NULL)
);

-- Default list ordering, unfiltered.
CREATE INDEX tasks_workspace_created_idx
    ON tasks (workspace_id, created_at DESC, id DESC);

-- List filtered by status.
CREATE INDEX tasks_workspace_status_created_idx
    ON tasks (workspace_id, status, created_at DESC, id DESC);

-- List filtered by meeting: the primary "action items of this meeting" query.
CREATE INDEX tasks_workspace_meeting_created_idx
    ON tasks (workspace_id, meeting_id, created_at DESC, id DESC)
    WHERE meeting_id IS NOT NULL;

-- Create idempotency records. Deliberately no foreign key to tasks: the snapshot
-- must survive later updates and deletion of the task.
CREATE TABLE idempotency_keys (
    workspace_id    uuid        NOT NULL,
    operation       text        NOT NULL,
    idempotency_key text        NOT NULL CHECK (octet_length(idempotency_key) BETWEEN 1 AND 128),
    request_hash    bytea       NOT NULL,
    task_snapshot   jsonb       NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, operation, idempotency_key)
);

-- +goose Down
DROP TABLE idempotency_keys;
DROP TABLE tasks;

-- +goose Up
-- Transactional outbox: one row per committed task mutation, written in the
-- same transaction as the change. Nothing publishes these rows yet; a future
-- relay reads unpublished rows, publishes them at least once and sets
-- published_at.
--
-- Events are thin: payload holds only the names of the changed fields (or
-- {}), never task content, so the outbox holds no personal data beyond IDs.
--
-- Deliberately no foreign key to tasks: a TaskDeleted event must outlive the
-- hard-deleted task it describes.
CREATE TABLE outbox_events (
    event_id       uuid        PRIMARY KEY,
    workspace_id   uuid        NOT NULL,
    aggregate_type text        NOT NULL CHECK (aggregate_type = 'task'),
    aggregate_id   uuid        NOT NULL,
    event_type     text        NOT NULL CHECK (event_type IN ('TaskCreated', 'TaskUpdated', 'TaskDeleted')),
    -- Task version the event describes; consumers use it to drop stale or
    -- duplicate deliveries per aggregate.
    version        integer     NOT NULL CHECK (version > 0),
    occurred_at    timestamptz NOT NULL,
    payload        jsonb       NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    -- NULL until a relay has published the event.
    published_at   timestamptz
);

-- Supports a future relay polling unpublished events in occurrence order.
-- Partial, so the index only holds the (normally small) unpublished backlog.
-- occurred_at comes from the application clock and is not a global commit
-- order across replicas; per-aggregate ordering must rely on version.
CREATE INDEX outbox_events_unpublished_idx
    ON outbox_events (occurred_at, event_id)
    WHERE published_at IS NULL;

-- +goose Down
DROP TABLE outbox_events;

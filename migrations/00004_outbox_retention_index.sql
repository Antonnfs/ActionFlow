-- +goose Up
-- Supports the retention job (DELETE ... WHERE occurred_at < cutoff) for all
-- outbox rows, published or not; outbox_events_unpublished_idx only covers
-- the unpublished backlog. Plain CREATE INDEX for the same reason as 00002.
CREATE INDEX outbox_events_occurred_idx
    ON outbox_events (occurred_at);

-- +goose Down
DROP INDEX outbox_events_occurred_idx;

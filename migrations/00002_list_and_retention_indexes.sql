-- +goose Up
-- List filtered by assignee ("my action items"): without this, the planner
-- scans all of a workspace's rows via tasks_workspace_created_idx and filters
-- them. Partial, because unassigned tasks are never matched by this filter.
-- Plain CREATE INDEX (goose runs each migration in a transaction); on a large
-- production table this should be CREATE INDEX CONCURRENTLY in a goose
-- migration marked to run outside a transaction.
CREATE INDEX tasks_workspace_assignee_created_idx
    ON tasks (workspace_id, assignee_id, created_at DESC, id DESC)
    WHERE assignee_id IS NOT NULL;

-- Supports the retention job (DELETE ... WHERE created_at < cutoff) for
-- idempotency records; see internal/postgres/retention.go. (Comment updated
-- after the job was added; the SQL is unchanged.)
CREATE INDEX idempotency_keys_created_idx
    ON idempotency_keys (created_at);

-- +goose Down
DROP INDEX idempotency_keys_created_idx;
DROP INDEX tasks_workspace_assignee_created_idx;

/** Shortened from internal/postgres/store.go. Values are always bind parameters. */
export const taskSql = {
  none: 'No SQL ran. The request stopped before the database.',

  create: `BEGIN;

INSERT INTO idempotency_keys
  (workspace_id, operation, idempotency_key,
   request_hash, task_snapshot)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (…) DO NOTHING;

INSERT INTO tasks (id, workspace_id, …)
VALUES ($1, $2, …);

INSERT INTO outbox_events
  (event_id, workspace_id, …)
VALUES ($1, $2, …);

COMMIT;`,

  knownKey: `BEGIN;

INSERT INTO idempotency_keys (…)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (…) DO NOTHING;
-- 0 rows: this key is already known

SELECT request_hash, task_snapshot
FROM idempotency_keys
WHERE workspace_id = $1
  AND operation = $2
  AND idempotency_key = $3;

COMMIT;
-- no task and no event were added`,

  read: `SELECT id, workspace_id, …
FROM tasks
WHERE id = $1 AND workspace_id = $2;`,

  readBeforeRefusal: `SELECT id, workspace_id, …
FROM tasks
WHERE id = $1 AND workspace_id = $2;

-- refused here: nothing was written`,

  update: `SELECT id, workspace_id, …
FROM tasks
WHERE id = $1 AND workspace_id = $2;

BEGIN;

UPDATE tasks
SET …, version = version + 1
WHERE id = $1 AND workspace_id = $2
  AND version = $3
RETURNING …;

INSERT INTO outbox_events (…)
VALUES ($1, $2, …);

COMMIT;`,

  list: `SELECT id, workspace_id, …
FROM tasks
WHERE workspace_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;
-- one extra row tells whether there is more`,

  createWithoutKey: `BEGIN;

INSERT INTO tasks (id, workspace_id, …)
VALUES ($1, $2, …);

INSERT INTO outbox_events (…)
VALUES ($1, $2, …);

COMMIT;`,

  remove: `BEGIN;

DELETE FROM tasks
WHERE id = $1 AND workspace_id = $2
  AND version = $3;

INSERT INTO outbox_events (…)
VALUES ($1, $2, …);

COMMIT;`,

  refusedRemove: `BEGIN;

DELETE FROM tasks
WHERE id = $1 AND workspace_id = $2
  AND version = $3;
-- 0 rows match

ROLLBACK;`,

  staleUpdate: `-- Refused by one of two checks; the API does
-- not say which:

-- 1. early: the version read here is newer
SELECT … FROM tasks
WHERE id = $1 AND workspace_id = $2;

-- 2. final: 0 rows match, then ROLLBACK
UPDATE tasks
SET …, version = version + 1
WHERE id = $1 AND workspace_id = $2
  AND version = $3;`,
} as const;

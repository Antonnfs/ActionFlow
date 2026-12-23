/** Shortened from internal/demoevents/store.go. */
export const historySql = `-- demo-events, as the read-only role demo_reader
SELECT event_id, aggregate_id, event_type,
  version, occurred_at, payload,
  published_at IS NOT NULL
FROM outbox_events
WHERE workspace_id = $1 AND aggregate_id = $2
ORDER BY version, occurred_at
LIMIT $3;`;

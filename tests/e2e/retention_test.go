//go:build e2e

package e2e

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// TestRetentionCommand runs the one-shot `actionflow retention` command from
// the built image (as an external scheduler would) and checks that an expired
// idempotency record is deleted, so the same key creates a new task, while a
// fresh record and the tasks themselves are kept.
func TestRetentionCommand(t *testing.T) {
	requireCompose(t)
	requireDB(t)
	ws := newWorkspace(t)
	body := `{"title":"Synthetic retention task"}`

	expired := mustCreate(t, ws, body, "Idempotency-Key", "e2e-retention-expired")
	mustCreate(t, ws, `{"title":"Synthetic fresh task"}`, "Idempotency-Key", "e2e-retention-fresh")

	// Age one record past the default 30-day period. This is the only write
	// the suite makes outside the API, and only to its own workspace.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := db.Exec(ctx, `UPDATE idempotency_keys SET created_at = now() - interval '31 days'
		WHERE workspace_id = $1 AND idempotency_key = 'e2e-retention-expired'`, ws); err != nil {
		t.Fatal(err)
	}

	// The migrate service has the app environment without a metrics listener.
	out, err := compose("run", "--rm", "--no-deps", "migrate", "retention").CombinedOutput()
	if err != nil {
		t.Fatalf("actionflow retention: %v\n%s", err, out)
	}
	expectLogSequence(t, out, "retention purge done")

	var keys []string
	rows, err := db.Query(ctx, `SELECT idempotency_key FROM idempotency_keys WHERE workspace_id = $1`, ws)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0] != "e2e-retention-fresh" {
		t.Fatalf("idempotency keys left = %v, want [e2e-retention-fresh]", keys)
	}

	// The task itself survives; only the deduplication record expired.
	expectStatus(t, get(t, "/v1/tasks/"+expired.ID, ws), http.StatusOK)
	again := create(t, ws, body, "Idempotency-Key", "e2e-retention-expired")
	expectStatus(t, again, http.StatusCreated)
	if again.header.Get("Idempotent-Replayed") != "" {
		t.Fatal("expired key was replayed after the retention run")
	}
}

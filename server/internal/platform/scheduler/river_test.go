package scheduler

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestListJobsWithAttemptErrors(t *testing.T) {
	dsn := os.Getenv("GRA_SCHEDULER_TEST_DSN")
	if dsn == "" {
		t.Skip("set GRA_SCHEDULER_TEST_DSN to run the PostgreSQL scheduler test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1 // The temporary table is only visible on this connection.
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	_, err = pool.Exec(ctx, `
		CREATE TEMP TABLE river_job AS
		SELECT id, 'generic_task' AS kind, state, 'default' AS queue,
		       1::smallint AS attempt, 3::smallint AS max_attempts,
		       jsonb_build_object('payload', jsonb_build_object('tenant_id', tenant, 'config_id', 'sync-1')) AS args,
		       now() AS created_at, now() AS attempted_at, NULL::timestamptz AS finalized_at, errors
		FROM (VALUES
			(1::bigint, 'tenant-a', 'completed', ARRAY[]::jsonb[]),
			(2::bigint, 'tenant-a', 'retryable', ARRAY['{"attempt":1,"error":"upstream timeout"}'::jsonb]),
			(3::bigint, 'tenant-b', 'retryable', ARRAY['{"attempt":1,"error":"unrelated failure"}'::jsonb])
		) AS jobs(id, tenant, state, errors)`)
	if err != nil {
		t.Fatal(err)
	}
	s := New(pool)
	jobs, total, err := s.ListJobs(ctx, "tenant-a", "", "", 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(jobs) != 2 || jobs[0].ID != 2 || jobs[1].ID != 1 {
		t.Fatalf("unexpected job list: total=%d jobs=%+v", total, jobs)
	}
	var attempts []struct {
		Attempt int    `json:"attempt"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(jobs[0].Errors, &attempts); err != nil {
		t.Fatalf("parse failed job errors: %v", err)
	}
	if len(attempts) != 1 || attempts[0].Attempt != 1 || attempts[0].Error != "upstream timeout" {
		t.Fatalf("unexpected failed job errors: %+v", attempts)
	}
	if string(jobs[1].Errors) != "[]" {
		t.Fatalf("completed job errors: got %s, want []", jobs[1].Errors)
	}
}

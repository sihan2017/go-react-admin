package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

// GenericJobArgs allows registering dynamic named background jobs with JSON payloads.
type GenericJobArgs struct {
	TaskName string          `json:"task_name"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

func (GenericJobArgs) Kind() string { return "generic_task" }

// Handler executes a named background task.
type Handler func(ctx context.Context, payload json.RawMessage) error

// JobSummary represents a recent River job execution row.
type JobSummary struct {
	ID          int64           `json:"id"`
	Kind        string          `json:"kind"`
	State       string          `json:"state"`
	Queue       string          `json:"queue"`
	Attempt     int             `json:"attempt"`
	MaxAttempts int             `json:"max_attempts"`
	Args        json.RawMessage `json:"args"`
	CreatedAt   time.Time       `json:"created_at"`
	AttemptedAt *time.Time      `json:"attempted_at,omitempty"`
	FinalizedAt *time.Time      `json:"finalized_at,omitempty"`
	Errors      json.RawMessage `json:"errors,omitempty"`
}

type genericWorker struct {
	river.WorkerDefaults[GenericJobArgs]
	sched *Scheduler
}

func (w *genericWorker) Work(ctx context.Context, job *river.Job[GenericJobArgs]) error {
	w.sched.mu.RLock()
	h, ok := w.sched.handlers[job.Args.TaskName]
	w.sched.mu.RUnlock()
	if !ok {
		return fmt.Errorf("scheduler: no handler registered for task %q", job.Args.TaskName)
	}
	return h(ctx, job.Args.Payload)
}

// Scheduler wraps River over PostgreSQL for background & periodic jobs.
type Scheduler struct {
	pool     *pgxpool.Pool
	client   *river.Client[pgx.Tx]
	workers  *river.Workers
	mu       sync.RWMutex
	handlers map[string]Handler
	periodic []*river.PeriodicJob
	started  bool
}

func New(pool *pgxpool.Pool) *Scheduler {
	s := &Scheduler{
		pool:     pool,
		workers:  river.NewWorkers(),
		handlers: make(map[string]Handler),
	}
	river.AddWorker(s.workers, &genericWorker{sched: s})
	return s
}

// RegisterTask binds a task name to its handler.
func (s *Scheduler) RegisterTask(name string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[name] = h
}

// AddPeriodic registers a periodic job (must be called before Start).
func (s *Scheduler) AddPeriodic(interval time.Duration, taskName string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	pj := river.NewPeriodicJob(
		river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) {
			return GenericJobArgs{TaskName: taskName, Payload: raw}, nil
		},
		&river.PeriodicJobOpts{RunOnStart: false},
	)
	s.periodic = append(s.periodic, pj)
	return nil
}

// Start creates and starts the River client.
func (s *Scheduler) Start(ctx context.Context) error {
	client, err := river.NewClient(riverpgxv5.New(s.pool), &river.Config{
		Logger: slog.Default(),
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 10},
		},
		// Directory syncs against large OA upstreams can run for many minutes;
		// River's 60s default would cancel them mid-transaction.
		JobTimeout:   30 * time.Minute,
		Workers:      s.workers,
		PeriodicJobs: s.periodic,
	})
	if err != nil {
		return fmt.Errorf("create river client: %w", err)
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	s.mu.Lock()
	s.client = client
	s.started = true
	s.mu.Unlock()
	return nil
}

// Started reports whether jobs can be inserted and executed.
func (s *Scheduler) Started() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.started && s.client != nil
}

// Stop gracefully shuts down the River client.
func (s *Scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	client := s.client
	s.client = nil
	s.started = false
	s.mu.Unlock()
	if client == nil {
		return nil
	}
	return client.Stop(ctx)
}

// Enqueue schedules a one-off background task immediately.
func (s *Scheduler) Enqueue(ctx context.Context, taskName string, payload any) (int64, error) {
	return s.enqueue(ctx, taskName, payload, nil)
}

// EnqueueUnique inserts one job for the exact task and payload. A duplicate
// insert returns the existing job, including after an earlier completion.
func (s *Scheduler) EnqueueUnique(ctx context.Context, taskName string, payload any) (int64, error) {
	return s.enqueue(ctx, taskName, payload, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}})
}

func (s *Scheduler) enqueue(ctx context.Context, taskName string, payload any, opts *river.InsertOpts) (int64, error) {
	s.mu.RLock()
	client := s.client
	started := s.started
	s.mu.RUnlock()
	if !started || client == nil {
		return 0, fmt.Errorf("scheduler not started")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	res, err := client.Insert(ctx, GenericJobArgs{TaskName: taskName, Payload: raw}, opts)
	if err != nil {
		return 0, err
	}
	return res.Job.ID, nil
}

// JobDetail is the full execution record shown in the admin job inspector.
type JobDetail struct {
	ID          int64                    `json:"id"`
	Kind        string                   `json:"kind"`
	State       string                   `json:"state"`
	Queue       string                   `json:"queue"`
	Attempt     int                      `json:"attempt"`
	MaxAttempts int                      `json:"max_attempts"`
	Priority    int                      `json:"priority"`
	TaskName    string                   `json:"task_name"`
	Args        json.RawMessage          `json:"args"`
	Errors      []rivertype.AttemptError `json:"errors"`
	Metadata    json.RawMessage          `json:"metadata,omitempty"`
	Tags        []string                 `json:"tags"`
	CreatedAt   time.Time                `json:"created_at"`
	ScheduledAt time.Time                `json:"scheduled_at"`
	AttemptedAt *time.Time               `json:"attempted_at,omitempty"`
	FinalizedAt *time.Time               `json:"finalized_at,omitempty"`
	AttemptedBy []string                 `json:"attempted_by"`
	CanRetry    bool                     `json:"can_retry"`
	CanCancel   bool                     `json:"can_cancel"`
}

// GetJob returns the full River job row including per-attempt errors.
func (s *Scheduler) GetJob(ctx context.Context, id int64) (*JobDetail, error) {
	if s.client == nil {
		return nil, fmt.Errorf("scheduler not started")
	}
	row, err := s.client.JobGet(ctx, id)
	if err != nil {
		if errors.Is(err, rivertype.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	detail := &JobDetail{
		ID: row.ID, Kind: row.Kind, State: string(row.State), Queue: row.Queue,
		Attempt: row.Attempt, MaxAttempts: row.MaxAttempts, Priority: row.Priority,
		Args: json.RawMessage(row.EncodedArgs), Metadata: json.RawMessage(row.Metadata),
		Errors: row.Errors, Tags: row.Tags, CreatedAt: row.CreatedAt,
		ScheduledAt: row.ScheduledAt, AttemptedAt: row.AttemptedAt,
		FinalizedAt: row.FinalizedAt, AttemptedBy: row.AttemptedBy,
	}
	if detail.Errors == nil {
		detail.Errors = []rivertype.AttemptError{}
	}
	if detail.Tags == nil {
		detail.Tags = []string{}
	}
	var args struct {
		TaskName string `json:"task_name"`
	}
	_ = json.Unmarshal(row.EncodedArgs, &args)
	detail.TaskName = args.TaskName
	detail.CanRetry = row.State != rivertype.JobStateRunning
	detail.CanCancel = row.State == rivertype.JobStateAvailable ||
		row.State == rivertype.JobStateScheduled ||
		row.State == rivertype.JobStatePending ||
		row.State == rivertype.JobStateRetryable ||
		row.State == rivertype.JobStateRunning
	return detail, nil
}

// RetryJob makes a finalized or failed job available to workers again.
func (s *Scheduler) RetryJob(ctx context.Context, id int64) error {
	if s.client == nil {
		return fmt.Errorf("scheduler not started")
	}
	if _, err := s.client.JobRetry(ctx, id); err != nil {
		if errors.Is(err, rivertype.ErrNotFound) {
			return fmt.Errorf("job %d not found", id)
		}
		return err
	}
	return nil
}

// CancelJob cancels a queued or running job.
func (s *Scheduler) CancelJob(ctx context.Context, id int64) error {
	if s.client == nil {
		return fmt.Errorf("scheduler not started")
	}
	if _, err := s.client.JobCancel(ctx, id); err != nil {
		if errors.Is(err, rivertype.ErrNotFound) {
			return fmt.Errorf("job %d not found", id)
		}
		return err
	}
	return nil
}

// ListRegisteredTasks returns all registered task names.
func (s *Scheduler) ListRegisteredTasks() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.handlers))
	for k := range s.handlers {
		out = append(out, k)
	}
	return out
}

// ListJobs counts and pages only the tenant's jobs. The payload includes the
// tenant identity for every task exposed through the administrative API.
func (s *Scheduler) ListJobs(ctx context.Context, tenant, state, config string, offset, limit int) ([]JobSummary, int64, error) {
	filter := `WHERE args->'payload'->>'tenant_id' = $1
		AND ($2 = '' OR state::text = $2)
		AND ($3 = '' OR args->'payload'->>'config_id' = $3)`
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM river_job `+filter, tenant, state, config).Scan(&total); err != nil {
		return nil, 0, err
	}
	// River stores errors as jsonb[]. Return a single JSON array for JobSummary.Errors.
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, state::text, queue, attempt, max_attempts, args, created_at,
		       attempted_at, finalized_at, array_to_json(errors) AS errors
		FROM river_job `+filter+` ORDER BY id DESC LIMIT $4 OFFSET $5`, tenant, state, config, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list := make([]JobSummary, 0)
	for rows.Next() {
		var job JobSummary
		if err := rows.Scan(&job.ID, &job.Kind, &job.State, &job.Queue, &job.Attempt, &job.MaxAttempts, &job.Args, &job.CreatedAt, &job.AttemptedAt, &job.FinalizedAt, &job.Errors); err != nil {
			return nil, 0, err
		}
		list = append(list, job)
	}
	return list, total, rows.Err()
}

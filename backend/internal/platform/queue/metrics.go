package queue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

// Metrics measures worker outcomes, not a parallel queue state machine. A failed
// attempt stays a historical failure even if an operator retries it successfully.
type metricsMiddleware struct {
	river.MiddlewareDefaults
	db *pgxpool.Pool
}
type metricArgs map[string]any

func (metricArgs) Kind() string { return "metrics" }

func (m *metricsMiddleware) Work(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
	started := time.Now()
	var workErr error
	var panicValue any
	func() {
		defer func() {
			if v := recover(); v != nil {
				panicValue = v
				workErr = errors.New("job panicked")
			}
		}()
		workErr = doInner(ctx)
	}()
	// A worker cancellation must not prevent recording its observed outcome.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	tx, err := m.db.Begin(recordCtx)
	if err != nil {
		return fmt.Errorf("record job metrics: %w", err)
	}
	defer tx.Rollback(recordCtx)
	outcome := "completed"
	if workErr != nil {
		outcome = "failed"
	}
	at := time.Now().UTC()
	duration := float64(time.Since(started).Microseconds()) / 1000
	if err = recordMetric(recordCtx, tx, job, outcome, at, duration); err != nil {
		return fmt.Errorf("record job metrics: %w", err)
	}
	if workErr == nil {
		// River's supported transactional completion commits outcome and counters
		// together. A cleaner cannot remove a completed job before metrics commit.
		if _, err = river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, &river.Job[metricArgs]{JobRow: job}); err != nil {
			return err
		}
	}
	if err = tx.Commit(recordCtx); err != nil {
		return err
	}
	if panicValue != nil {
		panic(panicValue)
	}
	return workErr
}
func recordMetric(ctx context.Context, tx pgx.Tx, job *rivertype.JobRow, outcome string, at time.Time, duration float64) error {
	if job.AttemptedAt == nil {
		return fmt.Errorf("job has no attempt timestamp")
	}
	_, err := tx.Exec(ctx, `WITH receipt AS (
 INSERT INTO job_metric_receipts(job_id,attempt,attempted_at,queue,job_kind,outcome,recorded_at,duration_ms)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING *
 ) INSERT INTO job_metrics_daily(day,queue,job_kind,completed_count,failed_count,retry_count,total_duration_ms)
 SELECT (recorded_at AT TIME ZONE 'UTC')::date,queue,job_kind,(outcome='completed')::int,(outcome='failed')::int,(attempt>1)::int,duration_ms FROM receipt
 ON CONFLICT(day,queue,job_kind) DO UPDATE SET completed_count=job_metrics_daily.completed_count+EXCLUDED.completed_count,failed_count=job_metrics_daily.failed_count+EXCLUDED.failed_count,retry_count=job_metrics_daily.retry_count+EXCLUDED.retry_count,total_duration_ms=job_metrics_daily.total_duration_ms+EXCLUDED.total_duration_ms,updated_at=now()`, job.ID, job.Attempt, job.AttemptedAt, job.Queue, job.Kind, outcome, at, duration)
	return err
}

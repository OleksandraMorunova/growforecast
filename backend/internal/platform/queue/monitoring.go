package queue

import (
	"context"
	"github.com/jackc/pgx/v5"
	opsjobs "growforecast/internal/modules/ops/jobs"
	"time"
)

func (a *Adapter) Stats(ctx context.Context, period string) (opsjobs.Statistics, error) {
	if period == "" {
		period = "24h"
	}
	dur := 24 * time.Hour
	step := "1 hour"
	switch period {
	case "24h":
	case "7d":
		dur = 7 * 24 * time.Hour
		step = "1 day"
	case "30d":
		dur = 30 * 24 * time.Hour
		step = "1 day"
	default:
		return opsjobs.Statistics{}, opsjobs.ErrInvalidFilter
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	snapshot, err := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return opsjobs.Statistics{}, err
	}
	defer snapshot.Rollback(ctx)
	until := time.Now().UTC()
	since := until.Add(-dur)
	out := opsjobs.Statistics{Period: period, Since: since, Until: until, Series: []opsjobs.StatPoint{}, RetentionNote: "Processing metrics count durably recorded worker outcomes since the hardening deployment. Failed means failed attempts (including permanent cancellation); retries are finished attempts numbered above one. Abrupt process termination before outcome recording is not counted. Average duration covers recorded outcomes. Deleted pre-deployment history cannot be reconstructed. Created counts retained River rows only. Current states remain separate from historical outcomes."}
	// Whole UTC days use compact persistent aggregates. Boundary days use
	// receipts; the predicates are disjoint, preserving exact rolling windows.
	boundary := since.Truncate(24 * time.Hour).Add(24 * time.Hour)
	today := until.Truncate(24 * time.Hour)
	err = snapshot.QueryRow(ctx, `WITH metrics AS (
      SELECT completed_count c,failed_count f,retry_count r,total_duration_ms d FROM job_metrics_daily WHERE day >= ($3::timestamptz AT TIME ZONE 'UTC')::date AND day < ($4::timestamptz AT TIME ZONE 'UTC')::date
      UNION ALL
      SELECT (outcome='completed')::int,(outcome='failed')::int,(attempt>1)::int,duration_ms FROM job_metric_receipts WHERE recorded_at >= $1 AND recorded_at < $2 AND (recorded_at < $3 OR recorded_at >= $4)
    ) SELECT coalesce(sum(c),0),coalesce(sum(f),0),coalesce(sum(r),0),sum(d)/nullif(sum(c+f),0) FROM metrics`, since, until, boundary, today).Scan(&out.Completed, &out.Failed, &out.Retries, &out.AverageDurationMS)
	if err != nil {
		return out, err
	}
	if err = snapshot.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE created_at >= $1 AND created_at < $2`, since, until).Scan(&out.Created); err != nil {
		return out, err
	}
	if total := out.Completed + out.Failed; total > 0 {
		rate := float64(out.Failed) * 100 / float64(total)
		out.FailureRate = &rate
	}
	// Receipts are kept 35 days, longer than the maximum chart window.
	rows, err := snapshot.Query(ctx, `WITH buckets AS(SELECT d,least(d+$3::interval,$2::timestamptz) end_at FROM generate_series($1::timestamptz,$2::timestamptz-interval '1 microsecond',$3::interval)d) SELECT b.d,count(j.job_id) FILTER(WHERE j.outcome='completed'),count(j.job_id) FILTER(WHERE j.outcome='failed') FROM buckets b LEFT JOIN job_metric_receipts j ON j.recorded_at>=b.d AND j.recorded_at<b.end_at GROUP BY b.d ORDER BY b.d`, since, until, step)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var x opsjobs.StatPoint
		if err = rows.Scan(&x.At, &x.Completed, &x.Failed); err != nil {
			return out, err
		}
		out.Series = append(out.Series, x)
	}
	return out, rows.Err()
}

func (a *Adapter) Workers(ctx context.Context) (opsjobs.WorkerHealth, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	now := time.Now().UTC()
	out := opsjobs.WorkerHealth{Status: "unknown", CheckedAt: now, Workers: []opsjobs.Worker{}, Queues: []opsjobs.QueueHealth{}}
	var last *time.Time
	if err := a.db.QueryRow(ctx, `SELECT max(last_seen_at),count(*) FILTER(WHERE last_seen_at>=now()-interval '120 seconds' AND last_seen_at<=now()+interval '10 seconds') FROM worker_heartbeats WHERE worker_name <> 'river-worker'`).Scan(&last, &out.ActiveWorkers); err != nil {
		return out, err
	}
	out.LastHeartbeat = last

	rows, err := a.db.Query(ctx, `SELECT worker_name,started_at,last_seen_at,(SELECT count(*) FROM river_job j WHERE j.state='running' AND j.attempted_by[array_upper(j.attempted_by,1)]=w.worker_name) FROM worker_heartbeats w WHERE worker_name <> 'river-worker' ORDER BY last_seen_at DESC LIMIT 100`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x opsjobs.Worker
		if err = rows.Scan(&x.ID, &x.StartedAt, &x.LastHeartbeat, &x.Running); err != nil {
			rows.Close()
			return out, err
		}
		x.Status = heartbeatState(now, &x.LastHeartbeat)
		if out.LastHeartbeat == nil {
			t := x.LastHeartbeat
			out.LastHeartbeat = &t
		}
		out.Workers = append(out.Workers, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	err = a.db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state='running'),count(*) FILTER(WHERE state IN('available','retryable') AND scheduled_at<=now()),extract(epoch FROM(now()-min(scheduled_at) FILTER(WHERE state IN('available','retryable') AND scheduled_at<=now()))) FROM river_job WHERE state IN('running','available','pending','retryable')`).Scan(&out.Running, &out.Backlog, &out.OldestPendingSeconds)
	if err != nil {
		return out, err
	}
	if out.LastHeartbeat != nil {
		out.Status = "offline"
		for _, w := range out.Workers {
			if w.Status == "healthy" {
				out.Status = "healthy"
				break
			}
			if w.Status == "warning" {
				out.Status = "warning"
			}
		}
	}
	if out.Status == "healthy" && out.OldestPendingSeconds != nil && *out.OldestPendingSeconds > 300 {
		out.Status = "warning"
	}
	rows, err = a.db.Query(ctx, `SELECT queue,count(*) FILTER(WHERE state IN('available','pending') AND scheduled_at<=now()),count(*) FILTER(WHERE state='running'),count(*) FILTER(WHERE state='retryable'),count(*) FILTER(WHERE state='scheduled') FROM river_job WHERE state IN('available','pending','running','retryable','scheduled') GROUP BY queue ORDER BY queue LIMIT 100`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var q opsjobs.QueueHealth
		if err = rows.Scan(&q.Queue, &q.Pending, &q.Running, &q.Retryable, &q.Scheduled); err != nil {
			return out, err
		}
		out.Queues = append(out.Queues, q)
	}
	return out, rows.Err()
}

func heartbeatState(now time.Time, last *time.Time) string {
	if last == nil {
		return "unknown"
	}
	age := now.Sub(*last)
	if age < -10*time.Second {
		return "unknown"
	}
	if age <= 60*time.Second {
		return "healthy"
	}
	if age <= 120*time.Second {
		return "warning"
	}
	return "offline"
}

package queue

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	opsjobs "growforecast/internal/modules/ops/jobs"
	"growforecast/migrations"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDurableMetricsRealWorker(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("dedicated _test database required")
	}
	ctx := context.Background()
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = migrations.Run(ctx, db, "up"); e != nil {
		t.Fatal(e)
	}
	if e = Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	q := fmt.Sprintf("metrics_%d", time.Now().UnixNano())
	ws := river.NewWorkers()
	river.AddWorker(ws, &monitoringWorker{})
	client, e := river.NewClient(riverpgxv5.New(db), &river.Config{Workers: ws, Queues: map[string]river.QueueConfig{q: {MaxWorkers: 1}}, Middleware: []rivertype.Middleware{&metricsMiddleware{db: db}}, FetchCooldown: 10 * time.Millisecond, FetchPollInterval: 10 * time.Millisecond})
	if e != nil {
		t.Fatal(e)
	}
	if e = client.Start(ctx); e != nil {
		t.Fatal(e)
	}
	defer client.Stop(ctx)
	ids := []int64{}
	defer func() {
		for _, id := range ids {
			client.JobDelete(ctx, id)
		}
		db.Exec(ctx, `DELETE FROM job_metric_receipts WHERE queue=$1`, q)
		db.Exec(ctx, `DELETE FROM job_metrics_daily WHERE queue=$1`, q)
	}()
	for _, fail := range []bool{false, true} {
		j, e := client.Insert(ctx, monitoringArgs{Fail: fail}, &river.InsertOpts{Queue: q, MaxAttempts: 1})
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, j.Job.ID)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		if e = db.QueryRow(ctx, `SELECT count(*) FROM job_metric_receipts WHERE queue=$1`, q).Scan(&n); e != nil {
			t.Fatal(e)
		}
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("outcomes not persisted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = client.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	completed, e := client.JobGet(ctx, ids[0])
	if e != nil || completed.State != "completed" {
		t.Fatal("transactional completion failed", completed, e)
	}
	// Replaying a receipt must not increase counters.
	tx, e := db.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = recordMetric(ctx, tx, completed, "completed", time.Now(), 999); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	var successes, failures int
	var duration float64
	if e = db.QueryRow(ctx, `SELECT completed_count,failed_count,total_duration_ms FROM job_metrics_daily WHERE queue=$1`, q).Scan(&successes, &failures, &duration); e != nil || successes != 1 || failures != 1 || duration >= 999 {
		t.Fatal("metrics doubled", successes, failures, duration, e)
	}
	for _, id := range ids {
		if _, e = client.JobDelete(ctx, id); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.QueryRow(ctx, `SELECT completed_count,failed_count FROM job_metrics_daily WHERE queue=$1`, q).Scan(&successes, &failures); e != nil || successes != 1 || failures != 1 {
		t.Fatal("metrics disappeared with River rows", e)
	}
	for _, period := range []string{"24h", "7d", "30d"} {
		s, e := NewAdapter(db, client).Stats(ctx, period)
		if e != nil || s.Completed < 1 || s.Failed < 1 {
			t.Fatal("historical stats missing", s, e)
		}
	}
}

func TestGracefulStopFinishesInFlightJob(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("dedicated test database required")
	}
	ctx := context.Background()
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = migrations.Run(ctx, db, "up"); e != nil {
		t.Fatal(e)
	}
	if e = Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	q := fmt.Sprintf("shutdown_%d", time.Now().UnixNano())
	started, release := make(chan struct{}), make(chan struct{})
	ws := river.NewWorkers()
	river.AddWorker(ws, &monitoringWorker{Started: started, Release: release})
	client, e := river.NewClient(riverpgxv5.New(db), &river.Config{Workers: ws, Queues: map[string]river.QueueConfig{q: {MaxWorkers: 1}}, FetchCooldown: 10 * time.Millisecond, FetchPollInterval: 10 * time.Millisecond})
	if e != nil {
		t.Fatal(e)
	}
	if e = client.Start(ctx); e != nil {
		t.Fatal(e)
	}
	released := false
	defer func() {
		if !released {
			close(release)
		}
		stop, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		client.Stop(stop)
	}()
	job, e := client.Insert(ctx, monitoringArgs{}, &river.InsertOpts{Queue: q})
	if e != nil {
		t.Fatal(e)
	}
	defer client.JobDelete(ctx, job.Job.ID)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start")
	}
	stopped := make(chan error, 1)
	go func() {
		stop, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		stopped <- client.Stop(stop)
	}()
	select {
	case e = <-stopped:
		t.Fatal("stop returned before work finished", e)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	released = true
	if e = <-stopped; e != nil {
		t.Fatal(e)
	}
	result, e := client.JobGet(ctx, job.Job.ID)
	if e != nil || result.State != "completed" {
		t.Fatal("shutdown lost in-flight job", result, e)
	}
}

func TestLateRetryMetricsRemainIdempotentAcrossDays(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("dedicated test database required")
	}
	ctx := context.Background()
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = migrations.Run(ctx, db, "up"); e != nil {
		t.Fatal(e)
	}
	if e = Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	client, e := river.NewClient(riverpgxv5.New(db), &river.Config{})
	if e != nil {
		t.Fatal(e)
	}
	adapter := NewAdapter(db, client)
	before, e := adapter.Stats(ctx, "7d")
	if e != nil {
		t.Fatal(e)
	}
	q := fmt.Sprintf("late_retry_%d", time.Now().UnixNano())
	defer db.Exec(ctx, `DELETE FROM job_metrics_daily WHERE queue=$1`, q)
	defer db.Exec(ctx, `DELETE FROM job_metric_receipts WHERE queue=$1`, q)
	old := time.Now().UTC().Add(-48 * time.Hour)
	now := time.Now().UTC()
	job := &rivertype.JobRow{ID: -time.Now().UnixNano(), Attempt: 1, AttemptedAt: &old, Queue: q, Kind: "metrics_fixture"}
	tx, e := db.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if e = recordMetric(ctx, tx, job, "failed", old, 10); e != nil {
		t.Fatal(e)
	}
	// Repeated aggregation at a later time must not move/double-count a receipt.
	if e = recordMetric(ctx, tx, job, "failed", now, 999); e != nil {
		t.Fatal(e)
	}
	job.Attempt = 2
	job.AttemptedAt = &now
	if e = recordMetric(ctx, tx, job, "completed", now, 20); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	after, e := adapter.Stats(ctx, "7d")
	if e != nil {
		t.Fatal(e)
	}
	if after.Completed-before.Completed != 1 || after.Failed-before.Failed != 1 || after.Retries-before.Retries != 1 {
		t.Fatal("late retry changed prior history or doubled boundaries", before, after)
	}
	sum := func(s []opsjobs.StatPoint) int64 {
		var n int64
		for _, p := range s {
			n += p.Completed + p.Failed
		}
		return n
	}
	if sum(after.Series)-sum(before.Series) != 2 {
		t.Fatal("chart and summary disagree")
	}
}

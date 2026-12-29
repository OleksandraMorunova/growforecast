package queue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertest"
	"github.com/riverqueue/river/rivertype"
	opsjobs "growforecast/internal/modules/ops/jobs"
	"growforecast/migrations"
)

type monitoringArgs struct {
	Fail     bool   `json:"fail"`
	TicketID int64  `json:"ticket_id"`
	Password string `json:"password"`
}

func (monitoringArgs) Kind() string { return "ops_monitor_fixture" }

type monitoringWorker struct {
	river.WorkerDefaults[monitoringArgs]
	Started chan struct{}
	Release chan struct{}
}

func (w *monitoringWorker) Work(ctx context.Context, j *river.Job[monitoringArgs]) error {
	if w.Started != nil {
		close(w.Started)
		select {
		case <-w.Release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if j.Args.Fail {
		return errors.New("provider rejected password=do-not-expose token=private-token")
	}
	return nil
}

func TestMonitoringRedaction(t *testing.T) {
	t.Setenv("SMTP_PASSWORD", "opaque-test-provider-password")
	s := SanitizeError("timeout; password=hello api_key=top-secret Bearer long-token https://user:pass@example.test/?token=abc opaque-test-provider-password")
	for _, secret := range []string{"hello", "top-secret", "long-token", "user:pass", "opaque-test-provider-password"} {
		if strings.Contains(s, secret) {
			t.Errorf("error contains secret %q: %s", secret, s)
		}
	}
	raw := []byte(`{"ticket_id":123,"event":"ticket_created","password":"secret","api_key":"hidden","nested":{"access_token":"abc"},"template":"private message"}`)
	b, _ := json.Marshal(MonitoringArgs(raw))
	for _, secret := range []string{`"secret"`, `"hidden"`, `"abc"`, "private message"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("arguments exposed %s", secret)
		}
	}
	if !strings.Contains(string(b), `"ticket_id":123`) {
		t.Fatal("safe identifier missing")
	}
}

func TestMonitoringWithPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url != "" {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
			t.Fatal("TEST_DATABASE_URL must name a dedicated database ending in _test")
		}
	}
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrations.Run(ctx, db, "up"); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	client, err := river.NewClient(riverpgxv5.New(db), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	adapter := NewAdapter(db, client)
	stamp := time.Now().UnixNano()
	queue := fmt.Sprintf("ops_test_%d", stamp)
	var adminID int64
	if err = db.QueryRow(ctx, `INSERT INTO ops_admins(email,provider,totp_enabled) VALUES($1,'google',true) RETURNING id`, fmt.Sprintf("jobs-%d@example.test", stamp)).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, `DELETE FROM ops_audit_log WHERE admin_id=$1`, adminID)
	defer db.Exec(ctx, `DELETE FROM ops_admins WHERE id=$1`, adminID)
	actor := opsjobs.Actor{AdminID: adminID, IP: "127.0.0.1", UserAgent: "monitoring-test"}
	ids := []int64{}
	defer func() {
		for _, id := range ids {
			_, _ = client.JobDelete(ctx, id)
		}
	}()
	fixture := func(fail bool) *rivertype.JobRow {
		t.Helper()
		tx, e := db.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		w := rivertest.NewWorker[monitoringArgs](t, riverpgxv5.New(nil), nil, &monitoringWorker{})
		result, e := w.Work(ctx, t, tx, monitoringArgs{Fail: fail, TicketID: 42, Password: "not-visible"}, &river.InsertOpts{Queue: queue, MaxAttempts: 1})
		if fail {
			if e == nil {
				t.Fatal("expected worker failure")
			}
		} else if e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		metricsTx, e := db.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		outcome := "completed"
		if fail {
			outcome = "failed"
		}
		if e = recordMetric(ctx, metricsTx, result.Job, outcome, time.Now().UTC(), 10); e != nil {
			t.Fatal(e)
		}
		if e = metricsTx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		ids = append(ids, result.Job.ID)
		return result.Job
	}
	completed := fixture(false)
	failed := fixture(true)
	if completed.State != rivertype.JobStateCompleted || failed.State != rivertype.JobStateDiscarded {
		t.Fatal("unexpected native states")
	}
	scheduled, err := client.Insert(ctx, monitoringArgs{}, &river.InsertOpts{Queue: queue, ScheduledAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, scheduled.Job.ID)
	held, err := client.Insert(ctx, monitoringArgs{}, &river.InsertOpts{Queue: queue, Pending: true})
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, held.Job.ID)
	list, err := adapter.List(ctx, ListFilter{Queue: queue, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 4 || len(list.Items) != 2 {
		t.Fatalf("pagination: %#v", list)
	}
	next, err := adapter.List(ctx, ListFilter{Queue: queue, Page: 2, PageSize: 2})
	if err != nil || len(next.Items) != 2 || next.Items[0].ID == list.Items[0].ID {
		t.Fatal("pagination repeats rows", err)
	}
	filtered, err := adapter.List(ctx, ListFilter{Queue: queue, Status: "discarded", Type: "ops_monitor_fixture", From: time.Now().UTC().Format(time.DateOnly), To: time.Now().UTC().Format(time.DateOnly)})
	if err != nil || filtered.Total != 1 {
		t.Fatal("filter failed", err)
	}
	for _, f := range []ListFilter{{ID: "bad"}, {Status: "invalid"}, {From: "2000-01-01", To: "2020-01-01"}, {PageSize: 101}} {
		if _, e := adapter.List(ctx, f); !errors.Is(e, opsjobs.ErrInvalidFilter) {
			t.Fatal("invalid filter accepted", f, e)
		}
	}
	detail, err := adapter.Get(ctx, failed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Errors) != 1 || detail.DurationMS == nil || strings.Contains(detail.LastError, "do-not-expose") {
		t.Fatalf("unsafe/incomplete details: %#v", detail)
	}
	payload, _ := json.Marshal(detail.Arguments)
	if strings.Contains(string(payload), "not-visible") {
		t.Fatal("password exposed")
	}
	for _, period := range []string{"24h", "7d", "30d"} {
		stats, e := adapter.Stats(ctx, period)
		if e != nil {
			t.Fatal(e)
		}
		if stats.Completed < 1 || stats.Failed < 1 || len(stats.Series) == 0 || stats.RetentionNote == "" {
			t.Fatal("missing stats", stats)
		}
	}
	if e := adapter.Retry(ctx, completed.ID, actor); !errors.Is(e, opsjobs.ErrIneligible) {
		t.Fatal("completed job retried", e)
	}
	if e := adapter.Cancel(ctx, completed.ID, actor); !errors.Is(e, opsjobs.ErrIneligible) {
		t.Fatal("completed job cancelled", e)
	}
	if e := adapter.Cancel(ctx, scheduled.Job.ID, actor); e != nil {
		t.Fatal(e)
	}
	if e := adapter.Cancel(ctx, held.Job.ID, actor); e != nil {
		t.Fatal("pending cancellation", e)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- adapter.Retry(ctx, failed.ID, actor) }()
	}
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, opsjobs.ErrIneligible) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("duplicate retry allowed", success, conflicts)
	}
	var audits int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM ops_audit_log WHERE admin_id=$1 AND action='job_retried' AND metadata->>'previous_state'='discarded' AND metadata->>'job_id'=$2`, adminID, fmt.Sprint(failed.ID)).Scan(&audits); err != nil || audits != 1 {
		t.Fatal("retry not audited exactly once", err, audits)
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM ops_audit_log WHERE admin_id=$1 AND action='job_cancelled'`, adminID).Scan(&audits); err != nil || audits != 2 {
		t.Fatal("cancellations not audited", err, audits)
	}
	// An audit FK failure must also roll back the River state change.
	rollback := fixture(true)
	badActor := actor
	badActor.AdminID = -1
	if e := adapter.Retry(ctx, rollback.ID, badActor); e == nil {
		t.Fatal("invalid actor accepted")
	}
	badActor.AdminID = 9223372036854775807
	if e := adapter.Retry(ctx, rollback.ID, badActor); e == nil {
		t.Fatal("missing audit actor accepted")
	}
	row, e := client.JobGet(ctx, rollback.ID)
	if e != nil || row.State != rivertype.JobStateDiscarded {
		t.Fatal("audit failure did not roll back action", e)
	}
	workerID := fmt.Sprintf("test_worker_%d", stamp)
	_, err = db.Exec(ctx, `INSERT INTO worker_heartbeats(worker_name,started_at,last_seen_at) VALUES($1,now(),now())`, workerID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, `DELETE FROM worker_heartbeats WHERE worker_name=$1`, workerID)
	health, err := adapter.Workers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if health.ActiveWorkers < 1 || health.LastHeartbeat == nil {
		t.Fatal("heartbeat not detected", health)
	}
}

func TestRunningJobsCannotBeManuallyMutated(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url != "" {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
			t.Fatal("TEST_DATABASE_URL must name a dedicated database ending in _test")
		}
	}
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	queue := fmt.Sprintf("running_test_%d", time.Now().UnixNano())
	w := &monitoringWorker{Started: make(chan struct{}), Release: make(chan struct{})}
	workers := river.NewWorkers()
	river.AddWorker(workers, w)
	client, err := river.NewClient(riverpgxv5.New(db), &river.Config{Workers: workers, Queues: map[string]river.QueueConfig{queue: {MaxWorkers: 1}}, LeaderElectionDisabled: true})
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := client.Insert(ctx, monitoringArgs{}, &river.InsertOpts{Queue: queue})
	if err != nil {
		t.Fatal(err)
	}
	defer client.JobDelete(ctx, inserted.Job.ID)
	if err = client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(w.Release)
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if e := client.Stop(stop); e != nil {
			t.Error(e)
		}
	}()
	select {
	case <-w.Started:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not start")
	}
	adapter := NewAdapter(db, client)
	actor := opsjobs.Actor{AdminID: 1}
	if e := adapter.Cancel(ctx, inserted.Job.ID, actor); !errors.Is(e, opsjobs.ErrIneligible) {
		t.Fatal("running cancellation accepted", e)
	}
	if e := adapter.Retry(ctx, inserted.Job.ID, actor); !errors.Is(e, opsjobs.ErrIneligible) {
		t.Fatal("running retry accepted", e)
	}
}

func TestHeartbeatStates(t *testing.T) {
	now := time.Now()
	if heartbeatState(now, nil) != "unknown" {
		t.Fatal("missing heartbeat reported healthy")
	}
	for _, tt := range []struct {
		age  time.Duration
		want string
	}{{30 * time.Second, "healthy"}, {90 * time.Second, "warning"}, {3 * time.Minute, "offline"}, {-time.Minute, "unknown"}} {
		last := now.Add(-tt.age)
		if got := heartbeatState(now, &last); got != tt.want {
			t.Fatalf("age %s got %s want %s", tt.age, got, tt.want)
		}
	}
}

func TestRiverLogsAreRedacted(t *testing.T) {
	var b bytes.Buffer
	logger := slog.New(monitoringLogHandler{next: slog.NewJSONHandler(&b, nil)})
	logger.Error("job failed", "error", errors.New("provider password=private-log-value"), "api_key", "private-key-value", "job_args", map[string]string{"token": "private-args-value"})
	for _, value := range []string{"private-log-value", "private-key-value", "private-args-value"} {
		if strings.Contains(b.String(), value) {
			t.Fatalf("secret exposed in River logs: %s", value)
		}
	}
}

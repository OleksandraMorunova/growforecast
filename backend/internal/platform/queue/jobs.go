package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"growforecast/internal/modules/ops/analytics"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"
	appauth "growforecast/internal/modules/app/auth"
	"growforecast/internal/modules/app/subscription"
	opsauth "growforecast/internal/modules/ops/auth"
	"growforecast/internal/modules/support"
	mail "growforecast/internal/platform/email"
)

const (
	QueueEmail       = "email"
	QueueMaintenance = "maintenance"
)

type SupportEmailArgs struct {
	TicketID  int64  `json:"ticket_id" river:"unique"`
	MessageID int64  `json:"message_id,omitempty" river:"unique"`
	Event     string `json:"event" river:"unique"`
	Audience  string `json:"audience" river:"unique"`
}

func (SupportEmailArgs) Kind() string { return "send_support_email" }
func (SupportEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEmail, MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type NotificationArgs struct {
	UserID   int64  `json:"user_id" river:"unique"`
	Template string `json:"template" river:"unique"`
	EntityID int64  `json:"entity_id" river:"unique"`
}

func (NotificationArgs) Kind() string { return "send_notification" }
func (NotificationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEmail, MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type AggregateAnalyticsArgs struct {
	Day string `json:"day,omitempty" river:"unique"`
}

func (AggregateAnalyticsArgs) Kind() string { return "aggregate_analytics" }
func (AggregateAnalyticsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMaintenance, MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 24 * time.Hour}}
}

type CleanupExpiredSessionsArgs struct{}

func (CleanupExpiredSessionsArgs) Kind() string { return "cleanup_expired_sessions" }
func (CleanupExpiredSessionsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMaintenance, MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour}}
}

type ExpireComplimentaryAccessArgs struct{}

func (ExpireComplimentaryAccessArgs) Kind() string { return "expire_complimentary_access" }
func (ExpireComplimentaryAccessArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMaintenance, MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour}}
}

type SupportEmailWorker struct {
	river.WorkerDefaults[SupportEmailArgs]
	DB         *pgxpool.Pool
	Sender     mail.Sender
	AppBaseURL string
}

func (w *SupportEmailWorker) Work(ctx context.Context, job *river.Job[SupportEmailArgs]) error {
	key := fmt.Sprintf("%s:ticket_%d:message_%d:%s", job.Args.Event, job.Args.TicketID, job.Args.MessageID, job.Args.Audience)
	var delivered *time.Time
	err := w.DB.QueryRow(ctx, `INSERT INTO notification_deliveries(notification_key,job_id,attempts) VALUES($1,$2,1) ON CONFLICT(notification_key) DO UPDATE SET job_id=EXCLUDED.job_id,attempts=notification_deliveries.attempts+1,updated_at=now() RETURNING delivered_at`, key, job.ID).Scan(&delivered)
	if err != nil {
		return err
	}
	if delivered != nil {
		return nil
	}
	message, err := (&support.Service{DB: w.DB, AppBaseURL: w.AppBaseURL, Recipients: &opsauth.Directory{DB: w.DB}}).Message(ctx, support.Notification(job.Args))
	if err != nil {
		return river.JobCancel(err)
	}
	if err = w.Sender.Send(ctx, message); err != nil {
		_, _ = w.DB.Exec(ctx, `UPDATE notification_deliveries SET last_error=$2,updated_at=now() WHERE notification_key=$1`, key, safeError(err))
		if mail.IsPermanent(err) {
			return river.JobCancel(err)
		}
		return err
	}
	_, err = w.DB.Exec(ctx, `UPDATE notification_deliveries SET delivered_at=now(),last_error=NULL,updated_at=now() WHERE notification_key=$1`, key)
	return err
}

type NotificationWorker struct {
	river.WorkerDefaults[NotificationArgs]
	DB     *pgxpool.Pool
	Sender mail.Sender
}

func (w *NotificationWorker) Work(ctx context.Context, job *river.Job[NotificationArgs]) error {
	var recipient string
	if err := w.DB.QueryRow(ctx, `SELECT email FROM users WHERE id=$1`, job.Args.UserID).Scan(&recipient); err != nil {
		return river.JobCancel(err)
	}
	if err := w.Sender.Send(ctx, mail.Message{To: []string{recipient}, Subject: "GrowForecast notification", Text: job.Args.Template}); err != nil {
		if mail.IsPermanent(err) {
			return river.JobCancel(err)
		}
		return err
	}
	return nil
}

type CleanupExpiredSessionsWorker struct {
	river.WorkerDefaults[CleanupExpiredSessionsArgs]
	DB *pgxpool.Pool
}

func (w *CleanupExpiredSessionsWorker) Work(ctx context.Context, _ *river.Job[CleanupExpiredSessionsArgs]) error {
	tx, err := w.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := appauth.CleanupExpiredSessions(ctx, tx); err != nil {
		return err
	}
	if err = opsauth.CleanupExpiredSessions(ctx, tx); err != nil {
		return err
	}
	// Receipts only serve exact rolling-window boundaries and deduplication;
	// daily aggregates survive this cleanup and River retention.
	if _, err = tx.Exec(ctx, `DELETE FROM job_metric_receipts WHERE recorded_at<now()-interval '35 days'`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type ExpireComplimentaryAccessWorker struct {
	river.WorkerDefaults[ExpireComplimentaryAccessArgs]
	DB *pgxpool.Pool
}

func (w *ExpireComplimentaryAccessWorker) Work(ctx context.Context, _ *river.Job[ExpireComplimentaryAccessArgs]) error {
	return subscription.NewService(w.DB).ExpireComplimentaryAccess(ctx)
}

type AggregateAnalyticsWorker struct {
	river.WorkerDefaults[AggregateAnalyticsArgs]
	DB *pgxpool.Pool
}

func (w *AggregateAnalyticsWorker) Work(ctx context.Context, job *river.Job[AggregateAnalyticsArgs]) error {
	day := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")
	if job.Args.Day != "" {
		day = job.Args.Day
	}
	return (&analytics.Service{DB: w.DB}).Aggregate(ctx, day)
}

func Workers(db *pgxpool.Pool, sender mail.Sender, baseURL string) *river.Workers {
	ws := river.NewWorkers()
	river.AddWorker(ws, &SupportEmailWorker{DB: db, Sender: sender, AppBaseURL: baseURL})
	river.AddWorker(ws, &NotificationWorker{DB: db, Sender: sender})
	river.AddWorker(ws, &CleanupExpiredSessionsWorker{DB: db})
	river.AddWorker(ws, &ExpireComplimentaryAccessWorker{DB: db})
	river.AddWorker(ws, &AggregateAnalyticsWorker{DB: db})
	return ws
}

type Retention struct{ Completed, Cancelled, Discarded time.Duration }

func Client(db *pgxpool.Pool, workers *river.Workers, working bool, retention ...Retention) (*river.Client[pgx.Tx], error) {
	keep := Retention{Completed: 7 * 24 * time.Hour, Cancelled: 14 * 24 * time.Hour, Discarded: 30 * 24 * time.Hour}
	if len(retention) > 0 {
		keep = retention[0]
	}
	cfg := &river.Config{Workers: workers, CompletedJobRetentionPeriod: keep.Completed, CancelledJobRetentionPeriod: keep.Cancelled, DiscardedJobRetentionPeriod: keep.Discarded, SoftStopTimeout: 30 * time.Second, Logger: slog.New(monitoringLogHandler{next: slog.Default().Handler()})}
	if working {
		cfg.Middleware = []rivertype.Middleware{&metricsMiddleware{db: db}}
		cfg.Queues = map[string]river.QueueConfig{QueueEmail: {MaxWorkers: 10}, QueueMaintenance: {MaxWorkers: 2}}
		cfg.PeriodicJobs = []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return CleanupExpiredSessionsArgs{}, nil }, &river.PeriodicJobOpts{ID: "cleanup-expired-sessions", RunOnStart: true}), river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return ExpireComplimentaryAccessArgs{}, nil }, &river.PeriodicJobOpts{ID: "expire-complimentary-access", RunOnStart: true}), river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return AggregateAnalyticsArgs{Day: time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")}, nil
		}, &river.PeriodicJobOpts{ID: "aggregate-analytics", RunOnStart: true})}
	} else {
		cfg.SkipUnknownJobCheck = false
		cfg.LeaderElectionDisabled = true
	}
	return river.NewClient(riverpgxv5.New(db), cfg)
}
func Migrate(ctx context.Context, db *pgxpool.Pool) error {
	lock, err := db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer lock.Release()
	const migrationLock int64 = 734982143001
	if _, err = lock.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLock); err != nil {
		return err
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, e := lock.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, migrationLock); e != nil {
			_ = lock.Conn().Close(unlockCtx)
		}
	}()
	m, err := rivermigrate.New(riverpgxv5.New(db), nil)
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}
func safeError(err error) string {
	s := err.Error()
	if len(s) > 1000 {
		s = s[:1000]
	}
	return SanitizeError(s)
}
func SanitizedArgs(raw []byte) any {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return map[string]any{}
	}
	return redact(v)
}
func redact(v any) any {
	switch value := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range value {
			lower := strings.ToLower(k)
			if strings.Contains(lower, "password") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "credential") {
				out[k] = "[redacted]"
			} else {
				out[k] = redact(x)
			}
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i := range value {
			out[i] = redact(value[i])
		}
		return out
	default:
		return value
	}
}

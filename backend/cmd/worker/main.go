package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/platform/config"
	dbinfra "growforecast/internal/platform/db"
	mail "growforecast/internal/platform/email"
	jobs "growforecast/internal/platform/queue"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "load configuration:", err)
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "growforecast-worker", "environment", cfg.Environment))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database configuration failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	if err = dbinfra.CheckDB(ctx, db); err != nil {
		slog.Error("database unavailable", "error", err)
		os.Exit(1)
	}
	if err = dbinfra.ApplyMigration(ctx, db); err != nil {
		slog.Error("application migration failed", "error", err)
		os.Exit(1)
	}
	if err = jobs.Migrate(ctx, db); err != nil {
		slog.Error("River migration failed", "error", err)
		os.Exit(1)
	}
	var sender mail.Sender = mail.LogSender{From: cfg.MailFrom, FromName: cfg.MailFromName, ReplyTo: cfg.SupportReplyTo}
	if cfg.MailTransport == "smtp" {
		sender = mail.SMTPSender{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.MailFrom, FromName: cfg.MailFromName, ReplyTo: cfg.SupportReplyTo, Security: cfg.SMTPSecurity}
	}
	client, err := jobs.Client(db, jobs.Workers(db, sender, cfg.AppBaseURL), true, jobs.Retention{Completed: cfg.JobCompletedRetention, Cancelled: cfg.JobCancelledRetention, Discarded: cfg.JobFailedRetention})
	if err != nil {
		slog.Error("configure River", "error", err)
		os.Exit(1)
	}
	slog.Info("River worker starting")
	if err = client.Start(ctx); err != nil {
		slog.Error("River worker start failed", "error", err)
		os.Exit(1)
	}
	go heartbeat(ctx, db, client.ID())
	<-client.Stopped()
	slog.Info("River worker stopped")
}

func heartbeat(ctx context.Context, db *pgxpool.Pool, workerID string) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		writeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, err := db.Exec(writeCtx, `INSERT INTO worker_heartbeats(worker_name,last_seen_at,started_at) VALUES($1,now(),now()) ON CONFLICT(worker_name) DO UPDATE SET last_seen_at=now()`, workerID)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("worker heartbeat failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/bootstrap"
	"growforecast/internal/platform/config"
	dbinfra "growforecast/internal/platform/db"
	"growforecast/internal/platform/logging"
	jobs "growforecast/internal/platform/queue"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load configuration: %v\n", err)
		os.Exit(1)
	}
	closeLog, err := configureLogger(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure logger: %v\n", err)
		os.Exit(1)
	}
	defer closeLog()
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
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	if err = jobs.Migrate(ctx, db); err != nil {
		slog.Error("River migration failed", "error", err)
		os.Exit(1)
	}
	opsConfig := bootstrap.Config{AppBaseURL: cfg.AppBaseURL, EncryptionKey: cfg.OpsEncryptionKey, GoogleClientID: cfg.GoogleClientID, GoogleClientSecret: cfg.GoogleClientSecret, AppleClientID: cfg.AppleClientID, AppleClientSecret: cfg.AppleClientSecret, MailFrom: cfg.MailFrom, MailFromName: cfg.MailFromName, SupportReplyTo: cfg.SupportReplyTo, MailTransport: cfg.MailTransport, SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPUsername: cfg.SMTPUsername, SMTPPassword: cfg.SMTPPassword, SMTPSecurity: cfg.SMTPSecurity}
	srv := &http.Server{Addr: cfg.Address, Handler: bootstrap.NewServer(db, cfg.AllowedOrigin, cfg.Environment == "production", opsConfig).Handler(), ReadHeaderTimeout: cfg.ReadHeaderTimeout, ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.WriteTimeout, IdleTimeout: cfg.IdleTimeout}
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("GrowForecast API listening", "address", cfg.Address)
		serverErrors <- srv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		slog.Info("shutdown requested")
	case err = <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			return
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err = srv.Shutdown(shutdown); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
}

func configureLogger(cfg config.Config) (func(), error) {
	level := new(slog.LevelVar)
	switch cfg.LogLevel {
	case "debug":
		level.Set(slog.LevelDebug)
	case "warn":
		level.Set(slog.LevelWarn)
	case "error":
		level.Set(slog.LevelError)
	default:
		level.Set(slog.LevelInfo)
	}

	writer := io.Writer(os.Stdout)
	closeLog := func() {}
	if cfg.LogDir != "" {
		location, err := time.LoadLocation(cfg.LogTimezone)
		if err != nil {
			return nil, fmt.Errorf("load log timezone: %w", err)
		}
		file, err := logging.NewDailyWriter(cfg.LogDir, "growforecast-api", location)
		if err != nil {
			return nil, err
		}
		writer = io.MultiWriter(os.Stdout, file)
		closeLog = func() { _ = file.Close() }
	}
	handler := slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(handler).With("service", "growforecast-api", "environment", cfg.Environment))
	return closeLog, nil
}

package config

import (
	"fmt"
	"net/mail"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Environment           string
	Address               string
	DatabaseURL           string
	AllowedOrigin         string
	LogLevel              string
	LogDir                string
	LogTimezone           string
	ReadHeaderTimeout     time.Duration
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	IdleTimeout           time.Duration
	ShutdownTimeout       time.Duration
	AppBaseURL            string
	OpsEncryptionKey      string
	GoogleClientID        string
	GoogleClientSecret    string
	AppleClientID         string
	AppleClientSecret     string
	MailFrom              string
	MailFromName          string
	SupportReplyTo        string
	MailTransport         string
	SMTPHost              string
	SMTPPort              int
	SMTPUsername          string
	SMTPPassword          string
	SMTPSecurity          string
	JobCompletedRetention time.Duration
	JobCancelledRetention time.Duration
	JobFailedRetention    time.Duration
}

func Load() (Config, error) {
	var err error
	cfg := Config{
		Environment: env("APP_ENV", "development"), Address: env("APP_ADDR", ":8080"),
		DatabaseURL:   env("DATABASE_URL", "postgres://growforecast:growforecast@localhost:5432/growforecast?sslmode=disable"),
		AllowedOrigin: env("APP_ALLOWED_ORIGIN", "http://localhost:3000"), LogLevel: env("LOG_LEVEL", "info"),
		LogDir: os.Getenv("LOG_DIR"), LogTimezone: env("LOG_TIMEZONE", "UTC"),
		AppBaseURL: env("APP_BASE_URL", "http://localhost:3000"), OpsEncryptionKey: os.Getenv("OPS_ENCRYPTION_KEY"),
		GoogleClientID: os.Getenv("GOOGLE_OPS_CLIENT_ID"), GoogleClientSecret: os.Getenv("GOOGLE_OPS_CLIENT_SECRET"),
		AppleClientID: os.Getenv("APPLE_OPS_CLIENT_ID"), AppleClientSecret: os.Getenv("APPLE_OPS_CLIENT_SECRET"),
		MailFrom: env("MAIL_FROM", "support@growforecast.local"), MailFromName: env("MAIL_FROM_NAME", "GrowForecast Support"), SupportReplyTo: os.Getenv("SUPPORT_REPLY_TO"),
		MailTransport: env("MAIL_TRANSPORT", "log"), SMTPHost: os.Getenv("SMTP_HOST"), SMTPUsername: os.Getenv("SMTP_USERNAME"), SMTPPassword: os.Getenv("SMTP_PASSWORD"), SMTPSecurity: env("SMTP_SECURITY", "starttls"),
	}
	if cfg.Environment == "production" && cfg.OpsEncryptionKey == "" {
		return Config{}, fmt.Errorf("OPS_ENCRYPTION_KEY is required in production")
	}
	if cfg.SMTPPort, err = integer("SMTP_PORT", 587); err != nil {
		return Config{}, err
	}
	if cfg.MailTransport != "log" && cfg.MailTransport != "smtp" {
		return Config{}, fmt.Errorf("MAIL_TRANSPORT must be log or smtp")
	}
	if cfg.Environment == "production" && cfg.MailTransport != "smtp" {
		return Config{}, fmt.Errorf("MAIL_TRANSPORT=smtp is required in production")
	}
	if cfg.MailTransport == "smtp" && (cfg.SMTPHost == "" || cfg.MailFrom == "") {
		return Config{}, fmt.Errorf("SMTP_HOST and MAIL_FROM are required for SMTP delivery")
	}
	if cfg.MailTransport == "smtp" {
		for _, value := range []string{cfg.MailFrom, cfg.SupportReplyTo} {
			if value == "" {
				continue
			}
			addr, e := mail.ParseAddress(value)
			if e != nil || addr.Address != value {
				return Config{}, fmt.Errorf("MAIL_FROM and SUPPORT_REPLY_TO must be plain email addresses")
			}
		}
		if (cfg.SMTPUsername == "") != (cfg.SMTPPassword == "") {
			return Config{}, fmt.Errorf("SMTP_USERNAME and SMTP_PASSWORD must be configured together")
		}
	}
	if cfg.Environment == "production" && cfg.SMTPSecurity == "none" {
		return Config{}, fmt.Errorf("production SMTP requires tls or starttls")
	}
	if cfg.SMTPSecurity != "starttls" && cfg.SMTPSecurity != "tls" && cfg.SMTPSecurity != "none" {
		return Config{}, fmt.Errorf("SMTP_SECURITY must be starttls, tls, or none")
	}
	if cfg.ReadHeaderTimeout, err = duration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ReadTimeout, err = duration("HTTP_READ_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.WriteTimeout, err = duration("HTTP_WRITE_TIMEOUT", 15*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.IdleTimeout, err = duration("HTTP_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = duration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.JobCompletedRetention, err = duration("JOB_COMPLETED_RETENTION", 7*24*time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.JobCancelledRetention, err = duration("JOB_CANCELLED_RETENTION", 14*24*time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.JobFailedRetention, err = duration("JOB_FAILED_RETENTION", 30*24*time.Hour); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func integer(name string, fallback int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 || parsed > 65535 {
		return 0, fmt.Errorf("%s must be a valid TCP port", name)
	}
	return parsed, nil
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
func duration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be positive", name)
	}
	return parsed, nil
}

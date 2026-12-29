package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	for _, name := range []string{"APP_ADDR", "DATABASE_URL", "APP_ALLOWED_ORIGIN", "HTTP_READ_TIMEOUT"} {
		t.Setenv(name, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != ":8080" || cfg.AllowedOrigin != "http://localhost:3000" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}
func TestLoadRejectsInvalidDuration(t *testing.T) {
	t.Setenv("HTTP_READ_TIMEOUT", "soon")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid duration error")
	}
}

func TestLoadRequiresSMTPInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("OPS_ENCRYPTION_KEY", "test-key")
	t.Setenv("MAIL_TRANSPORT", "log")
	if _, err := Load(); err == nil {
		t.Fatal("expected production log mail transport to be rejected")
	}
}

func TestLoadAcceptsSMTPConfiguration(t *testing.T) {
	t.Setenv("MAIL_TRANSPORT", "smtp")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "465")
	t.Setenv("SMTP_SECURITY", "tls")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SMTPHost != "smtp.example.com" || cfg.SMTPPort != 465 || cfg.SMTPSecurity != "tls" {
		t.Fatalf("unexpected SMTP configuration: %+v", cfg)
	}
}

func TestProductionSMTPConfigurationIsStrict(t *testing.T) {
	for _, tc := range []struct{ name, value string }{{"MAIL_TRANSPORT", "log"}, {"SMTP_HOST", ""}, {"SMTP_SECURITY", "none"}, {"SMTP_PORT", "0"}, {"MAIL_FROM", "invalid"}, {"SMTP_USERNAME", "user-without-password"}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_ENV", "production")
			t.Setenv("OPS_ENCRYPTION_KEY", "test-only")
			t.Setenv("MAIL_TRANSPORT", "smtp")
			t.Setenv("SMTP_HOST", "smtp.example.test")
			t.Setenv("SMTP_PORT", "587")
			t.Setenv("SMTP_SECURITY", "starttls")
			t.Setenv("MAIL_FROM", "sender@example.test")
			t.Setenv("SMTP_USERNAME", "")
			t.Setenv("SMTP_PASSWORD", "")
			t.Setenv(tc.name, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid production configuration accepted")
			}
		})
	}
}

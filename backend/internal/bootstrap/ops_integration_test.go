package bootstrap_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"growforecast/internal/bootstrap"
	opsauth "growforecast/internal/modules/ops/auth"
	dbinfra "growforecast/internal/platform/db"
	mail "growforecast/internal/platform/email"
	jobs "growforecast/internal/platform/queue"
)

// A valid post-2FA session fixture exercises module wiring without replacing OIDC.
func TestOpsModuleAuthorizationAndRouting(t *testing.T) {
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
	if err = dbinfra.ApplyMigration(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = jobs.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	token := fmt.Sprintf("ops-module-session-%d", stamp)
	var adminID int64
	err = db.QueryRow(ctx, `INSERT INTO ops_admins(email,provider,totp_enabled) VALUES($1,'google',true) RETURNING id`, fmt.Sprintf("ops-module-%d@example.test", stamp)).Scan(&adminID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, `DELETE FROM ops_admins WHERE id=$1`, adminID)
	_, err = db.Exec(ctx, `INSERT INTO ops_sessions(admin_id,token_hash,csrf_token,expires_at,last_2fa_at) VALUES($1,$2,'ops-module-csrf',now()+interval '1 hour',now())`, adminID, opsauth.HashToken(token))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(bootstrap.NewServer(db, "http://localhost:3000", false).Handler())
	defer server.Close()
	request := func(method, path string, authenticated bool, csrf string, want int, payload ...string) {
		t.Helper()
		body := ""
		if len(payload) > 0 {
			body = payload[0]
		}
		r, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if authenticated {
			r.AddCookie(&http.Cookie{Name: opsauth.OpsSessionCookie, Value: token})
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.StatusCode, want)
		}
	}
	for _, path := range []string{"/api/ops/auth/me", "/api/ops/dashboard", "/api/ops/nurseries", "/api/ops/users", "/api/ops/support", "/api/ops/audit", "/api/ops/errors", "/api/ops/security", "/api/ops/admins", "/api/ops/jobs", "/api/ops/jobs/stats?period=24h", "/api/ops/jobs/workers"} {
		request(http.MethodGet, path, false, "", http.StatusUnauthorized)
		request(http.MethodGet, path, true, "", http.StatusOK)
	}
	request(http.MethodPost, "/api/ops/jobs/1/retry", true, "", http.StatusForbidden)
	request(http.MethodGet, "/api/plants", true, "", http.StatusUnauthorized)
	client, err := jobs.Client(db, jobs.Workers(db, mail.LogSender{}, "http://localhost:3000"), false)
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := client.Insert(ctx, jobs.NotificationArgs{UserID: stamp, Template: "test"}, &river.InsertOpts{Queue: fmt.Sprintf("http_jobs_test_%d", stamp), ScheduledAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	defer client.JobDelete(ctx, inserted.Job.ID)
	jobPath := fmt.Sprintf("/api/ops/jobs/%d", inserted.Job.ID)
	request("GET", jobPath, true, "", 200)
	request("POST", jobPath+"/cancel", false, "", 401)
	request("POST", jobPath+"/cancel", true, "", 403)
	request("POST", jobPath+"/cancel", true, "ops-module-csrf", 200)
	request("POST", jobPath+"/retry", true, "ops-module-csrf", 200)
	request("POST", jobPath+"/retry", true, "ops-module-csrf", 409)
	request("GET", "/api/ops/jobs/stats?period=invalid", true, "", 422)
	request("GET", "/api/ops/jobs?status=invalid", true, "", 422)
	var auditCount int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM ops_audit_log WHERE admin_id=$1 AND target_id=$2 AND action IN('job_retried','job_cancelled') AND metadata ? 'previous_state'`, adminID, fmt.Sprint(inserted.Job.ID)).Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatal("HTTP actions missing audit", err, auditCount)
	}
	defer db.Exec(ctx, `DELETE FROM ops_audit_log WHERE admin_id=$1`, adminID)
	if _, err = db.Exec(ctx, `UPDATE ops_admins SET totp_enabled=false WHERE id=$1`, adminID); err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/ops/jobs/workers", true, "", 401)
	if _, err = db.Exec(ctx, `UPDATE ops_admins SET totp_enabled=true WHERE id=$1`, adminID); err != nil {
		t.Fatal(err)
	}

	// Exercise Ops mutations through the same customer services used by the app.
	email := fmt.Sprintf("ops-customer-%d@example.test", stamp)
	defer cleanupTestUsers(ctx, db, email)
	customer := newClient(t, server.URL)
	registered := customer.do("POST", "/api/auth/register", map[string]any{"name": "Ops customer", "email": email, "password": "Correct-customer-A1!"}, 201)
	workspace := customer.do("POST", "/api/onboarding", map[string]any{"name": "Ops test nursery", "country": "UA", "timezone": "Europe/Kyiv"}, 201)
	for _, path := range []string{"/api/ops/jobs", "/api/ops/jobs/stats", "/api/ops/jobs/workers", jobPath} {
		customer.do("GET", path, nil, 401)
	}
	customer.do("POST", jobPath+"/retry", nil, 401)

	nurseryID := int64(workspace["nursery"].(map[string]any)["id"].(float64))
	userID := int64(registered["user"].(map[string]any)["id"].(float64))
	request(http.MethodPut, fmt.Sprintf("/api/ops/nurseries/%d/plan", nurseryID), true, "ops-module-csrf", 204, `{"plan":"pro","reason":"Module regression test"}`)
	var plan string
	if err = db.QueryRow(ctx, `SELECT plan FROM subscriptions WHERE nursery_id=$1`, nurseryID).Scan(&plan); err != nil || plan != "pro" {
		t.Fatalf("plan mutation: %s, %v", plan, err)
	}
	request(http.MethodPut, fmt.Sprintf("/api/ops/users/%d/status", userID), true, "ops-module-csrf", 204, `{"status":"suspended","reason":"Module regression test"}`)
	customer.do("GET", "/api/auth/me", nil, 401)
	_, err = db.Exec(ctx, `UPDATE ops_admins SET is_active=false WHERE id=$1`, adminID)
	if err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/api/ops/jobs", true, "", http.StatusUnauthorized)
}

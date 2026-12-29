package api

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestErrorPersistenceDeadlinePreservesResponse(t *testing.T) {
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
	schema := fmt.Sprintf("logging_%d", time.Now().UnixNano())
	if _, e = db.Exec(ctx, `CREATE SCHEMA `+schema); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	scoped, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer scoped.Close()
	if _, e = scoped.Exec(ctx, `CREATE TABLE system_errors(id bigint,resolved_at timestamptz,source text,path text,code text,last_seen_at timestamptz,occurrence_count int,request_id text)`); e != nil {
		t.Fatal(e)
	}
	tx, e := scoped.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `LOCK system_errors IN ACCESS EXCLUSIVE MODE`); e != nil {
		t.Fatal(e)
	}
	router := &Router{DB: scoped}
	handler := router.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", "controlled-id")
		w.WriteHeader(503)
		w.Write([]byte(`{"error":"unavailable"}`))
	}))
	request := httptest.NewRequest("GET", "/api/health", nil)
	response := httptest.NewRecorder()
	started := time.Now()
	handler.ServeHTTP(response, request)
	elapsed := time.Since(started)
	if elapsed < 1800*time.Millisecond || elapsed > 3*time.Second {
		t.Fatal("persistence deadline not enforced", elapsed)
	}
	if response.Code != 503 || !strings.Contains(response.Body.String(), "unavailable") || response.Header().Get("X-Request-ID") != "controlled-id" {
		t.Fatal("response changed")
	}
}

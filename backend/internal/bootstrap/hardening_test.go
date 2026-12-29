package bootstrap_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/bootstrap"
	jobs "growforecast/internal/platform/queue"
	"growforecast/migrations"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAvailabilityAndCommitmentsAcrossSurfaces(t *testing.T) {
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
	if e = jobs.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(bootstrap.NewServer(db, "http://localhost:3000", false).Handler())
	defer srv.Close()
	c := newClient(t, srv.URL)
	email := fmt.Sprintf("consistency-%d@example.test", time.Now().UnixNano())
	c.do("POST", "/api/auth/register", map[string]any{"name": "Consistency", "email": email, "password": "Correct-horse-A1!"}, 201)
	on := c.do("POST", "/api/onboarding", map[string]any{"name": "Consistency nursery", "timezone": "UTC"}, 201)
	nid := int64(on["nursery"].(map[string]any)["id"].(float64))
	defer func() {
		for _, table := range []string{"commitments", "public_availability", "production_batches", "plants"} {
			db.Exec(ctx, `DELETE FROM `+table+` WHERE nursery_id=$1`, nid)
		}
		db.Exec(ctx, `DELETE FROM growing_areas WHERE site_id IN(SELECT id FROM sites WHERE nursery_id=$1)`, nid)
		db.Exec(ctx, `DELETE FROM nursery_members WHERE nursery_id=$1`, nid)
		cleanupTestUsers(ctx, db, email)
	}()
	p := c.do("POST", "/api/plants", map[string]any{"name": "Aster", "container_size": "1L", "default_grow_days": 30, "space_units": 2}, 201)
	pid := int64(p["id"].(float64))
	var sid, aid int64
	if e = db.QueryRow(ctx, `SELECT id FROM sites WHERE nursery_id=$1`, nid).Scan(&sid); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow(ctx, `INSERT INTO growing_areas(site_id,name,type,capacity_units) VALUES($1,'Bench','bench',150) RETURNING id`, sid).Scan(&aid); e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	ready := now.AddDate(0, 0, 7)
	today := now.Format(time.DateOnly)
	for _, status := range []string{"ready", "growing", "completed", "cancelled"} {
		_, e = db.Exec(ctx, `INSERT INTO production_batches(nursery_id,plant_id,growing_area_id,started_quantity,current_quantity,expected_yield,started_at,expected_ready_at,status,actual_ready_at,actual_ready_quantity) VALUES($1,$2,$3,100,100,0.8,$4,$5,$6,CASE WHEN $6='completed' THEN $4::date END,CASE WHEN $6='completed' THEN 80 END)`, nid, pid, aid, now.AddDate(0, 0, -30), ready, status)
		if e != nil {
			t.Fatal(e)
		}
	}
	dashboard := c.do("GET", "/api/forecast", nil, 200)
	row := dashboard["rows"].([]any)[0].(map[string]any)
	periods := row["periods"].([]any)
	if periods[0].(map[string]any)["quantity"] != float64(100) || periods[1].(map[string]any)["quantity"] != float64(180) {
		t.Fatal("dashboard status/date mismatch", periods)
	}
	for _, period := range periods {
		v := period.(map[string]any)
		details := c.doArray("GET", fmt.Sprintf("/api/forecast/drilldown?plant_id=%d&at=%s", pid, v["date"]), 200)
		sum := float64(0)
		for _, detail := range details {
			sum += detail.(map[string]any)["quantity"].(float64)
		}
		if sum != v["quantity"] {
			t.Fatal("drilldown differs", v, details)
		}
	}
	site := c.doArray("GET", fmt.Sprintf("/api/sites/%d/forecast", sid), 200)
	sitePeriods := site[0].(map[string]any)["periods"].([]any)
	for i := range periods {
		if sitePeriods[i].(map[string]any)["quantity"] != periods[i].(map[string]any)["quantity"] {
			t.Fatal("site differs")
		}
	}
	settings := c.do("PUT", "/api/public-availability", map[string]any{"enabled": true}, 200)
	public := c.do("GET", "/api/public/availability/"+settings["slug"].(string), nil, 200)
	if public["availability"].([]any)[0].(map[string]any)["quantity"] != float64(180) {
		t.Fatal("public total planned availability differs", public)
	}
	for i, quantity := range []int{70, 80} {
		c.do("POST", "/api/commitments", map[string]any{"plant_id": pid, "customer_name": fmt.Sprint(i), "quantity": quantity, "required_at": today}, 201)
	}
	values := c.doArray("GET", "/api/commitments", 200)
	second := values[1].(map[string]any)
	if second["net_available"] != float64(-50) || second["shortage"] != float64(50) || second["available_to_promise"] != float64(0) {
		t.Fatal("commitment totals", values)
	}
	id := int64(second["id"].(float64))
	c.do("PUT", fmt.Sprintf("/api/commitments/%d", id), map[string]any{"plant_id": pid, "customer_name": "fulfilled", "quantity": 80, "required_at": today, "status": "fulfilled"}, 200)
	values = c.doArray("GET", "/api/commitments", 200)
	if values[0].(map[string]any)["net_available"] != float64(30) || values[1].(map[string]any)["shortage"] != float64(0) {
		t.Fatal("fulfilled commitment still reserves", values)
	}
	if _, e = db.Exec(ctx, `UPDATE subscriptions SET status='active',plan='free' WHERE nursery_id=$1`, nid); e != nil {
		t.Fatal(e)
	}
	c.do("GET", "/api/commitments", nil, 403)
}

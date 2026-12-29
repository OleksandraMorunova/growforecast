package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/bootstrap"
	dbinfra "growforecast/internal/platform/db"
	jobqueue "growforecast/internal/platform/queue"
)

func cleanupTestUsers(ctx context.Context, pool *pgxpool.Pool, emails ...string) {
	_, _ = pool.Exec(ctx, `DELETE FROM support_messages WHERE ticket_id IN (SELECT t.id FROM support_tickets t JOIN nurseries n ON n.id=t.nursery_id JOIN users u ON u.id=n.owner_user_id WHERE u.email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM support_tickets WHERE nursery_id IN (SELECT n.id FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE u.email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM production_batches WHERE nursery_id IN (SELECT n.id FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE u.email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM plants WHERE nursery_id IN (SELECT n.id FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE u.email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM sites WHERE nursery_id IN (SELECT n.id FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE u.email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM subscriptions WHERE nursery_id IN (SELECT n.id FROM nurseries n JOIN users u ON u.id=n.owner_user_id WHERE u.email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM nurseries WHERE owner_user_id IN (SELECT id FROM users WHERE email=ANY($1))`, emails)
	_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email=ANY($1)`, emails)
}

type testClient struct {
	t          *testing.T
	base, csrf string
	client     *http.Client
}

func newClient(t *testing.T, base string) *testClient {
	jar, _ := cookiejar.New(nil)
	return &testClient{t: t, base: base, client: &http.Client{Jar: jar}}
}
func (c *testClient) do(method, path string, body any, status int) map[string]any {
	c.t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	res, err := c.client.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	if res.StatusCode != 204 {
		_ = json.NewDecoder(res.Body).Decode(&out)
	}
	if res.StatusCode != status {
		c.t.Fatalf("%s %s: got %d want %d: %#v", method, path, res.StatusCode, status, out)
	}
	if token, ok := out["csrf_token"].(string); ok {
		c.csrf = token
	}
	return out
}
func (c *testClient) doArray(method, path string, status int) []any {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, nil)
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	res, err := c.client.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out []any
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != status {
		c.t.Fatalf("%s %s: got %d want %d", method, path, res.StatusCode, status)
	}
	return out
}
func TestAuthenticationAndTenantIsolation(t *testing.T) {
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
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = dbinfra.ApplyMigration(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = jobqueue.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	emailA := fmt.Sprintf("tenant-a-%d@example.test", stamp)
	emailB := fmt.Sprintf("tenant-b-%d@example.test", stamp)
	defer cleanupTestUsers(ctx, pool, emailA, emailB)
	srv := httptest.NewServer(bootstrap.NewServer(pool, "http://localhost:3000", false).Handler())
	defer srv.Close()
	a, b := newClient(t, srv.URL), newClient(t, srv.URL)
	regA := a.do("POST", "/api/auth/register", map[string]any{"name": "Owner A", "email": emailA, "password": "Correct-horse-A1!"}, 201)
	if regA["user"].(map[string]any)["email"] != emailA {
		t.Fatal("registration returned wrong user")
	}
	duplicate := newClient(t, srv.URL)
	duplicate.do("POST", "/api/auth/register", map[string]any{"name": "Duplicate", "email": strings.ToUpper(emailA), "password": "Correct-horse-A1!"}, 422)
	bad := newClient(t, srv.URL)
	bad.do("POST", "/api/auth/login", map[string]any{"email": emailA, "password": "Wrong-password-9!"}, 401)
	bad.do("GET", "/api/plants", nil, 401)
	onA := a.do("POST", "/api/onboarding", map[string]any{"name": "Nursery A", "country": "UA", "timezone": "Europe/Kyiv"}, 201)
	b.do("POST", "/api/auth/register", map[string]any{"name": "Owner B", "email": emailB, "password": "Correct-horse-B2!"}, 201)
	onB := b.do("POST", "/api/onboarding", map[string]any{"name": "Nursery B", "timezone": "UTC"}, 201)
	sub := onB["subscription"].(map[string]any)
	if sub["status"] != "beta" || sub["plan"] != "free" {
		t.Fatalf("unexpected subscription: %#v", sub)
	}
	pa := a.do("POST", "/api/plants", map[string]any{"name": "Aster", "variety": "A", "container_size": "2L", "default_grow_days": 100, "space_units": 2}, 201)
	pb := b.do("POST", "/api/plants", map[string]any{"name": "Begonia", "variety": "B", "container_size": "1L", "default_grow_days": 30, "space_units": 1}, 201)
	aid := int64(pa["id"].(float64))
	bid := int64(pb["id"].(float64))
	nurseryA := int64(onA["nursery"].(map[string]any)["id"].(float64))
	nurseryB := int64(onB["nursery"].(map[string]any)["id"].(float64))
	var siteA, siteB int64
	if err = pool.QueryRow(ctx, `SELECT id FROM sites WHERE nursery_id=$1`, nurseryA).Scan(&siteA); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `SELECT id FROM sites WHERE nursery_id=$1`, nurseryB).Scan(&siteB); err != nil {
		t.Fatal(err)
	}
	areaA := a.do("POST", fmt.Sprintf("/api/sites/%d/areas", siteA), map[string]any{"name": "Greenhouse A", "type": "greenhouse", "capacity_units": 100, "is_active": true}, 201)
	areaB := b.do("POST", fmt.Sprintf("/api/sites/%d/areas", siteB), map[string]any{"name": "Field B", "type": "field", "capacity_units": 5000, "is_active": true}, 201)
	areaAID := int64(areaA["id"].(float64))
	areaBID := int64(areaB["id"].(float64))
	a.do("GET", fmt.Sprintf("/api/sites/%d", siteB), nil, 404)
	a.do("GET", fmt.Sprintf("/api/growing-areas/%d", areaBID), nil, 404)
	a.do("POST", fmt.Sprintf("/api/sites/%d/areas", siteB), map[string]any{"name": "Stolen", "type": "field", "capacity_units": 1, "is_active": true}, 404)
	ticket := a.do("POST", "/api/support", map[string]any{"subject": "Forecast question", "category": "forecast", "message": "Please help with this forecast."}, 201)
	ticketID := int64(ticket["id"].(float64))
	var notificationCount int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind='send_support_email' AND args->>'ticket_id'=$1`, fmt.Sprint(ticketID)).Scan(&notificationCount); err != nil || notificationCount != 2 {
		t.Fatal("support creation did not enqueue both notifications", notificationCount, err)
	}
	a.do("GET", fmt.Sprintf("/api/support/%d", ticketID), nil, 200)
	b.do("GET", fmt.Sprintf("/api/support/%d", ticketID), nil, 404)
	commitment := a.do("POST", "/api/commitments", map[string]any{"plant_id": aid, "customer_name": "Customer A", "quantity": 12, "required_at": "2026-03-01", "notes": "", "status": "active"}, 201)
	commitmentID := int64(commitment["id"].(float64))
	if got := b.doArray("GET", "/api/commitments", 200); len(got) != 0 {
		t.Fatal("commitments crossed nursery boundary")
	}
	b.do("DELETE", fmt.Sprintf("/api/commitments/%d", commitmentID), nil, 404)
	a.do("GET", "/api/ops/dashboard", nil, 401)
	a.do("GET", "/api/ops/jobs", nil, 401)
	list := a.do("GET", "/api/plants", nil, 200)
	_ = list
	a.do("GET", fmt.Sprintf("/api/plants/%d", bid), nil, 404)
	a.do("PUT", fmt.Sprintf("/api/plants/%d", bid), map[string]any{"name": "Stolen", "variety": "", "container_size": "1L", "default_grow_days": 20}, 404)
	a.do("DELETE", fmt.Sprintf("/api/plants/%d", bid), nil, 404)
	a.do("POST", "/api/batches", map[string]any{"plant_id": bid, "started_quantity": 100, "current_quantity": 90, "expected_yield": 0.9, "started_at": "2026-01-01", "expected_ready_at": "2026-02-01", "status": "growing", "notes": ""}, 404)
	a.do("POST", "/api/batches", map[string]any{"plant_id": aid, "growing_area_id": areaBID, "started_quantity": 10, "current_quantity": 10, "expected_yield": 0.9, "started_at": "2026-01-01", "expected_ready_at": "2026-02-01", "status": "growing", "notes": ""}, 404)
	placed := a.do("POST", "/api/batches", map[string]any{"plant_id": aid, "growing_area_id": areaAID, "started_quantity": 60, "current_quantity": 60, "expected_yield": 0.9, "started_at": "2026-01-01", "expected_ready_at": "2026-02-01", "status": "growing", "notes": ""}, 201)
	placedID := int64(placed["id"].(float64))
	a.do("PUT", fmt.Sprintf("/api/batches/%d/placement", placedID), map[string]any{"x": 8, "y": 12, "width": 56, "height": 30}, 200)
	b.do("PUT", fmt.Sprintf("/api/batches/%d/placement", placedID), map[string]any{"x": 0, "y": 0, "width": 100, "height": 100}, 404)
	capacity := a.do("GET", fmt.Sprintf("/api/sites/%d/capacity?at=2026-01-15", siteA), nil, 200)
	cap := capacity["capacity"].(map[string]any)
	if cap["used"].(float64) != 120 || cap["available"].(float64) != -20 {
		t.Fatalf("space units or over-capacity calculation is wrong: %#v", cap)
	}
	boundary := a.do("GET", fmt.Sprintf("/api/sites/%d/capacity?at=2026-02-01", siteA), nil, 200)["capacity"].(map[string]any)
	if boundary["used"].(float64) != 120 {
		t.Fatalf("expected_ready_at must remain occupied through its boundary date: %#v", boundary)
	}
	after := a.do("GET", fmt.Sprintf("/api/sites/%d/capacity?at=2026-02-02", siteA), nil, 200)["capacity"].(map[string]any)
	if after["used"].(float64) != 0 {
		t.Fatalf("batch leaked into capacity after ready date: %#v", after)
	}
	ba := a.do("POST", "/api/batches", map[string]any{"plant_id": aid, "started_quantity": 100, "current_quantity": 80, "expected_yield": 0.8, "started_at": "2026-01-01", "expected_ready_at": "2026-04-01", "status": "growing", "notes": ""}, 201)
	bb := b.do("POST", "/api/batches", map[string]any{"plant_id": bid, "started_quantity": 1000, "current_quantity": 1000, "expected_yield": 1.0, "started_at": "2026-01-01", "expected_ready_at": "2026-04-01", "status": "growing", "notes": ""}, 201)
	baid := int64(ba["id"].(float64))
	bbid := int64(bb["id"].(float64))
	a.do("GET", fmt.Sprintf("/api/batches/%d", bbid), nil, 404)
	a.do("DELETE", fmt.Sprintf("/api/batches/%d", bbid), nil, 404)
	a.do("PUT", fmt.Sprintf("/api/batches/%d", bbid), map[string]any{"plant_id": aid, "started_quantity": 1, "current_quantity": 1, "expected_yield": 1, "started_at": "2026-01-01", "expected_ready_at": "2026-01-02", "status": "growing", "notes": ""}, 404)
	a.do("POST", fmt.Sprintf("/api/batches/%d/complete", baid), map[string]any{"actual_ready_quantity": 50, "actual_ready_at": "2026-04-01"}, 200)
	forecast := a.do("GET", "/api/forecast", nil, 200)
	raw, _ := json.Marshal(forecast)
	if strings.Contains(string(raw), "Begonia") || strings.Contains(string(raw), "1000") {
		t.Fatalf("forecast leaked tenant B: %s", raw)
	}
	plan := a.do("POST", "/api/planner/calculate", map[string]any{"plant_id": aid, "target_quantity": 100, "required_at": "2027-01-01"}, 200)
	if plan["yield_source"] != "historical" || plan["required_start_quantity"].(float64) != 200 {
		t.Fatalf("planner did not use only A history: %#v", plan)
	}
	a.do("POST", "/api/auth/logout", nil, 204)
	a.do("GET", "/api/auth/me", nil, 401)
	login := newClient(t, srv.URL)
	login.do("POST", "/api/auth/login", map[string]any{"email": emailA, "password": "Correct-horse-A1!"}, 200)
	login.do("GET", "/api/plants", nil, 200)
}

func TestPlanLimitsAndTenantScopedUsage(t *testing.T) {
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
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = dbinfra.ApplyMigration(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = jobqueue.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	emailA := fmt.Sprintf("limit-a-%d@example.test", stamp)
	emailB := fmt.Sprintf("limit-b-%d@example.test", stamp)
	defer cleanupTestUsers(ctx, pool, emailA, emailB)
	srv := httptest.NewServer(bootstrap.NewServer(pool, "http://localhost:3000", false).Handler())
	defer srv.Close()
	a, b := newClient(t, srv.URL), newClient(t, srv.URL)
	a.do("POST", "/api/auth/register", map[string]any{"name": "Limit A", "email": emailA, "password": "Correct-limit-A1!"}, 201)
	onA := a.do("POST", "/api/onboarding", map[string]any{"name": "Limit Nursery A", "timezone": "UTC"}, 201)
	nurseryA := int64(onA["nursery"].(map[string]any)["id"].(float64))
	b.do("POST", "/api/auth/register", map[string]any{"name": "Limit B", "email": emailB, "password": "Correct-limit-B2!"}, 201)
	onB := b.do("POST", "/api/onboarding", map[string]any{"name": "Limit Nursery B", "timezone": "UTC"}, 201)
	nurseryB := int64(onB["nursery"].(map[string]any)["id"].(float64))
	_, err = pool.Exec(ctx, `UPDATE subscriptions SET status='active' WHERE nursery_id IN ($1,$2)`, nurseryA, nurseryB)
	if err == nil {
		_, err = pool.Exec(ctx, `INSERT INTO plants(nursery_id,name,variety,container_size,default_grow_days) SELECT $1,'Plant A '||n,'','1L',30 FROM generate_series(1,20)n`, nurseryA)
	}
	if err == nil {
		_, err = pool.Exec(ctx, `INSERT INTO plants(nursery_id,name,variety,container_size,default_grow_days) SELECT $1,'Plant B '||n,'','1L',30 FROM generate_series(1,5)n`, nurseryB)
	}
	if err != nil {
		t.Fatal(err)
	}
	planA := a.do("GET", "/api/account/plan", nil, 200)
	usageA := planA["usage"].(map[string]any)
	if usageA["plants"].(map[string]any)["current"].(float64) != 20 {
		t.Fatalf("wrong A usage: %#v", usageA)
	}
	if usageA["sites"].(map[string]any)["current"].(float64) != 1 {
		t.Fatalf("new nursery must have one Main Site: %#v", usageA)
	}
	planB := b.do("GET", "/api/account/plan", nil, 200)
	usageB := planB["usage"].(map[string]any)
	if usageB["plants"].(map[string]any)["current"].(float64) != 5 {
		t.Fatalf("usage leaked across tenants: %#v", usageB)
	}
	if planA["features"].(map[string]any)["commitments"].(bool) {
		t.Fatal("active Free plan unexpectedly has commitments")
	}
	a.do("POST", "/api/sites", map[string]any{"name": "Second Site", "timezone": "UTC", "is_active": true}, 409)
	var mainSiteA int64
	if err = pool.QueryRow(ctx, `SELECT id FROM sites WHERE nursery_id=$1`, nurseryA).Scan(&mainSiteA); err != nil {
		t.Fatal(err)
	}
	a.do("POST", fmt.Sprintf("/api/sites/%d/areas", mainSiteA), map[string]any{"name": "Greenhouse 1", "type": "greenhouse", "capacity_units": 100, "is_active": true}, 201)
	a.do("POST", fmt.Sprintf("/api/sites/%d/areas", mainSiteA), map[string]any{"name": "Greenhouse 2", "type": "greenhouse", "capacity_units": 100, "is_active": true}, 201)
	_, err = pool.Exec(ctx, `UPDATE subscriptions SET status='beta' WHERE nursery_id=$1`, nurseryB)
	if err != nil {
		t.Fatal(err)
	}
	betaPlan := b.do("GET", "/api/account/plan", nil, 200)
	if !betaPlan["beta_override"].(bool) || betaPlan["features"].(map[string]any)["commitments"].(bool) {
		t.Fatal("beta override must remain separate from the underlying Free entitlements")
	}
	_, err = pool.Exec(ctx, `UPDATE subscriptions SET status='active' WHERE nursery_id=$1`, nurseryB)
	if err != nil {
		t.Fatal(err)
	}
	denied := a.do("POST", "/api/plants", map[string]any{"name": "Plant 21", "variety": "", "container_size": "1L", "default_grow_days": 30}, 409)
	if denied["error"].(map[string]any)["code"] != "plan_limit_reached" {
		t.Fatalf("unexpected limit error: %#v", denied)
	}
	var plantID int64
	if err = pool.QueryRow(ctx, `SELECT id FROM plants WHERE nursery_id=$1 LIMIT 1`, nurseryA).Scan(&plantID); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO production_batches(nursery_id,plant_id,started_quantity,current_quantity,expected_yield,started_at,expected_ready_at,status) SELECT $1,$2,100,100,.8,current_date,current_date+30,'growing' FROM generate_series(1,10)`, nurseryA, plantID)
	if err != nil {
		t.Fatal(err)
	}
	batchBody := map[string]any{"plant_id": plantID, "started_quantity": 100, "current_quantity": 100, "expected_yield": .8, "started_at": time.Now().Format(time.DateOnly), "expected_ready_at": time.Now().AddDate(0, 0, 30).Format(time.DateOnly), "status": "growing", "notes": ""}
	a.do("POST", "/api/batches", batchBody, 409)
	_, err = pool.Exec(ctx, `UPDATE production_batches SET status='completed',actual_ready_at=current_date,actual_ready_quantity=current_quantity WHERE id=(SELECT id FROM production_batches WHERE nursery_id=$1 AND status='growing' LIMIT 1)`, nurseryA)
	if err != nil {
		t.Fatal(err)
	}
	a.do("POST", "/api/batches", batchBody, 201)
	var completedID int64
	if err = pool.QueryRow(ctx, `SELECT id FROM production_batches WHERE nursery_id=$1 AND status='completed' LIMIT 1`, nurseryA).Scan(&completedID); err != nil {
		t.Fatal(err)
	}
	a.do("PUT", fmt.Sprintf("/api/batches/%d", completedID), batchBody, 409)
	a.do("GET", "/api/forecast", nil, 200)
	a.do("POST", "/api/planner/calculate", map[string]any{"plant_id": plantID, "target_quantity": 50, "required_at": "2027-12-01", "yield_estimate": .8}, 200)
	var plantCount, batchCount int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM plants WHERE nursery_id=$1),(SELECT count(*) FROM production_batches WHERE nursery_id=$1)`, nurseryA).Scan(&plantCount, &batchCount); err != nil {
		t.Fatal(err)
	}
	if plantCount != 20 || batchCount != 11 {
		t.Fatalf("limit handling deleted data: plants=%d batches=%d", plantCount, batchCount)
	}
}

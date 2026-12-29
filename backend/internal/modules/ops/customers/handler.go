package customers

import (
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appsubscription "growforecast/internal/modules/app/subscription"
	opsaudit "growforecast/internal/modules/ops/audit"
	opsauth "growforecast/internal/modules/ops/auth"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	Plans    *appsubscription.Service
	Accounts *appauth.Repository
	DB       *pgxpool.Pool
}

func (s *Handler) OpsList(w http.ResponseWriter, r *http.Request, kind string) {
	q := "%" + strings.TrimSpace(r.URL.Query().Get("q")) + "%"
	switch kind {
	case "nurseries":
		rows, err := s.DB.Query(r.Context(), `SELECT n.id,n.name,u.name,u.email,COALESCE(sub.complimentary_plan,sub.plan),sub.status,1,(SELECT count(*) FROM sites WHERE nursery_id=n.id),(SELECT count(*) FROM plants WHERE nursery_id=n.id),(SELECT count(*) FROM production_batches WHERE nursery_id=n.id AND status IN ('growing','ready')),n.created_at FROM nurseries n JOIN users u ON u.id=n.owner_user_id JOIN subscriptions sub ON sub.nursery_id=n.id WHERE n.name ILIKE $1 OR u.email ILIKE $1 OR n.id::text=$2 ORDER BY n.created_at DESC LIMIT 100`, q, strings.Trim(r.URL.Query().Get("q"), " "))
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id, users, sites, plants, batches int64
			var name, owner, email, plan, status string
			var created time.Time
			_ = rows.Scan(&id, &name, &owner, &email, &plan, &status, &users, &sites, &plants, &batches, &created)
			items = append(items, map[string]any{"id": id, "name": name, "owner": owner, "email": email, "plan": plan, "status": status, "users": users, "sites": sites, "plants": plants, "active_batches": batches, "created_at": created})
		}
		httpx.WriteJSON(w, 200, items)
	case "users":
		rows, err := s.DB.Query(r.Context(), `SELECT u.id,u.name,u.email,COALESCE(n.id,0),COALESCE(n.name,''),COALESCE(sub.complimentary_plan,sub.plan,'free'),u.status,u.created_at,u.last_login_at FROM users u LEFT JOIN nurseries n ON n.owner_user_id=u.id LEFT JOIN subscriptions sub ON sub.nursery_id=n.id WHERE u.email<>'legacy-disabled@growforecast.invalid' AND (u.name ILIKE $1 OR u.email ILIKE $1) ORDER BY u.created_at DESC LIMIT 100`, q)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id, nurseryID int64
			var name, email, nursery, plan, status string
			var created time.Time
			var last *time.Time
			_ = rows.Scan(&id, &name, &email, &nurseryID, &nursery, &plan, &status, &created, &last)
			items = append(items, map[string]any{"id": id, "name": name, "email": email, "nursery_id": nurseryID, "nursery": nursery, "plan": plan, "status": status, "created_at": created, "last_login_at": last})
		}
		httpx.WriteJSON(w, 200, items)
	}
}

func (s *Handler) OpsPlan(w http.ResponseWriter, r *http.Request, id int64) {
	var in struct {
		Plan, Reason       string
		ComplimentaryUntil *time.Time `json:"complimentary_until"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if _, ok := map[string]bool{"free": true, "grower": true, "pro": true, "business": true}[in.Plan]; !ok || strings.TrimSpace(in.Reason) == "" {
		httpx.Validation(w, map[string]string{"reason": "A valid plan and reason are required"})
		return
	}
	old, err := s.Plans.ChangePlan(r.Context(), id, in.Plan, in.Reason, in.ComplimentaryUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w)
		return
	}

	if err != nil {
		httpx.Internal(w, err)
		return
	}
	opsaudit.Record(s.DB, r, opsauth.OpsCurrent(r).ID, "nursery_plan_changed", "nursery", fmt.Sprint(id), map[string]any{"previous_plan": old, "new_plan": in.Plan, "reason": in.Reason, "complimentary_until": in.ComplimentaryUntil})
	w.WriteHeader(204)
}

func (s *Handler) OpsUserStatus(w http.ResponseWriter, r *http.Request, id int64) {
	var in struct{ Status, Reason string }
	if !httpx.Decode(w, r, &in) {
		return
	}
	if (in.Status != "active" && in.Status != "suspended") || strings.TrimSpace(in.Reason) == "" {
		httpx.Validation(w, map[string]string{"reason": "Status and reason are required"})
		return
	}
	if err := s.Accounts.SetStatus(r.Context(), id, in.Status, in.Reason); err != nil {
		httpx.Internal(w, err)
		return
	}

	action := "user_reactivated"
	if in.Status == "suspended" {
		action = "user_suspended"
	}
	opsaudit.Record(s.DB, r, opsauth.OpsCurrent(r).ID, action, "user", fmt.Sprint(id), map[string]string{"reason": in.Reason})
	w.WriteHeader(204)
}

func (s *Handler) OpsNurseryRoute(w http.ResponseWriter, r *http.Request) {
	id, action, err := httpx.ParseIDPath(r.URL.Path, "/api/ops/nurseries/")
	if err != nil {
		httpx.NotFound(w)
		return
	}
	if action == "plan" && r.Method == http.MethodPut {
		s.OpsPlan(w, r, id)
		return
	}
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	var n map[string]any
	var name, owner, email, timezone, plan, status string
	var country *string
	var created time.Time
	var sites, users, plants, batches int
	err = s.DB.QueryRow(r.Context(), `SELECT n.name,u.name,u.email,n.country,n.timezone,COALESCE(CASE WHEN sub.complimentary_expires_at>now() THEN sub.complimentary_plan END,sub.plan),sub.status,n.created_at,(SELECT count(*) FROM sites WHERE nursery_id=n.id),1,(SELECT count(*) FROM plants WHERE nursery_id=n.id),(SELECT count(*) FROM production_batches WHERE nursery_id=n.id AND status IN ('growing','ready')) FROM nurseries n JOIN users u ON u.id=n.owner_user_id JOIN subscriptions sub ON sub.nursery_id=n.id WHERE n.id=$1`, id).Scan(&name, &owner, &email, &country, &timezone, &plan, &status, &created, &sites, &users, &plants, &batches)
	if err != nil {
		httpx.NotFound(w)
		return
	}
	definition, _ := appsubscription.DefinitionFor(plan)
	n = map[string]any{"id": id, "name": name, "owner": owner, "owner_email": email, "country": country, "timezone": timezone, "plan": plan, "status": status, "created_at": created, "usage": map[string]any{"sites": map[string]int{"current": sites, "limit": definition.MaxSites}, "users": map[string]int{"current": users, "limit": definition.MaxUsers}, "plants": map[string]int{"current": plants, "limit": definition.MaxPlants}, "active_batches": map[string]int{"current": batches, "limit": definition.MaxActiveBatches}}}
	httpx.WriteJSON(w, 200, n)
}

func (s *Handler) OpsUserRoute(w http.ResponseWriter, r *http.Request) {
	id, action, err := httpx.ParseIDPath(r.URL.Path, "/api/ops/users/")
	if err != nil {
		httpx.NotFound(w)
		return
	}
	if action == "status" && r.Method == http.MethodPut {
		s.OpsUserStatus(w, r, id)
		return
	}
	httpx.NotFound(w)
}

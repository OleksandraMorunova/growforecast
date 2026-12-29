package nursery

import (
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	Accounts *appauth.Repository
	DB       *pgxpool.Pool
	Plans    *appsubscription.Service
}

func (s *Handler) Onboarding(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	p := appauth.Current(r)
	if p.Nursery != nil {
		httpx.WriteError(w, 409, "nursery_exists", "Nursery is already configured", nil)
		return
	}
	var in struct {
		Name     string  `json:"name"`
		Country  *string `json:"country"`
		Timezone string  `json:"timezone"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	f := map[string]string{}
	if len(strings.TrimSpace(in.Name)) < 2 {
		f["name"] = "Nursery name must contain at least 2 characters"
	}
	if _, e := time.LoadLocation(in.Timezone); e != nil {
		f["timezone"] = "Choose a valid timezone"
	}
	if len(f) > 0 {
		httpx.Validation(w, f)
		return
	}
	n, sub, err := s.Accounts.CreateNursery(r.Context(), p.User.ID, in.Name, in.Country, in.Timezone)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	_, _ = s.DB.Exec(r.Context(), `INSERT INTO product_events(nursery_id,user_id,event_type) VALUES($1,$2,'nursery_created')`, n.ID, p.User.ID)
	p.Nursery = &n
	p.Subscription = &sub
	httpx.WriteJSON(w, 201, p)
}

func (s *Handler) NurserySettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		httpx.MethodNotAllowed(w)
		return
	}
	p := appauth.Current(r)
	if p.Nursery == nil {
		httpx.WriteError(w, 409, "onboarding_required", "Create a nursery first", nil)
		return
	}
	var in struct {
		Name     string  `json:"name"`
		Country  *string `json:"country"`
		Timezone string  `json:"timezone"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	f := map[string]string{}
	if len(strings.TrimSpace(in.Name)) < 2 {
		f["name"] = "Nursery name must contain at least 2 characters"
	}
	if _, e := time.LoadLocation(in.Timezone); e != nil {
		f["timezone"] = "Choose a valid timezone"
	}
	if len(f) > 0 {
		httpx.Validation(w, f)
		return
	}
	n, err := s.Accounts.UpdateNursery(r.Context(), p.Nursery.ID, in.Name, in.Country, in.Timezone)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, 200, n)
}

func (s *Handler) MembersCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && !s.RequireOwner(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, e := s.DB.Query(r.Context(), `SELECT u.id,u.name,u.email,nm.role,nm.created_at FROM nursery_members nm JOIN users u ON u.id=nm.user_id WHERE nm.nursery_id=$1 ORDER BY nm.role,u.name`, appauth.NurseryID(r))
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var name, email, role string
			var created time.Time
			if e = rows.Scan(&id, &name, &email, &role, &created); e != nil {
				httpx.Internal(w, e)
				return
			}
			out = append(out, map[string]any{"id": id, "name": name, "email": email, "role": role, "created_at": created})
		}
		httpx.WriteJSON(w, 200, out)
	case http.MethodPost:
		if !s.Plans.AllowCreate(w, r, appsubscription.ResourceUsers) {
			return
		}
		var in struct {
			Email string `json:"email"`
		}
		if !httpx.Decode(w, r, &in) {
			return
		}
		tag, e := s.DB.Exec(r.Context(), `INSERT INTO nursery_members(nursery_id,user_id,role) SELECT $1,u.id,'member' FROM users u WHERE lower(u.email)=lower($2) AND NOT EXISTS(SELECT 1 FROM nursery_members WHERE user_id=u.id)`, appauth.NurseryID(r), strings.TrimSpace(in.Email))
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		if tag.RowsAffected() == 0 {
			httpx.WriteError(w, 422, "member_unavailable", "No available GrowForecast account has that email", nil)
			return
		}
		httpx.WriteJSON(w, 201, map[string]any{"email": in.Email})
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) MemberItem(w http.ResponseWriter, r *http.Request) {
	if !s.RequireOwner(w, r) {
		return
	}
	if r.Method != http.MethodDelete {
		httpx.MethodNotAllowed(w)
		return
	}
	id, e := strconv.ParseInt(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/members/"), "/"), 10, 64)
	if e != nil {
		httpx.NotFound(w)
		return
	}
	tag, e := s.DB.Exec(r.Context(), `DELETE FROM nursery_members WHERE nursery_id=$1 AND user_id=$2 AND role='member'`, appauth.NurseryID(r), id)
	if e != nil {
		httpx.Internal(w, e)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.NotFound(w)
		return
	}
	_, _ = s.DB.Exec(r.Context(), `DELETE FROM sessions WHERE user_id=$1`, id)
	w.WriteHeader(204)
}

func (s *Handler) RequireOwner(w http.ResponseWriter, r *http.Request) bool {
	var ok bool
	_ = s.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM nurseries WHERE id=$1 AND owner_user_id=$2)`, appauth.NurseryID(r), appauth.Current(r).User.ID).Scan(&ok)
	if !ok {
		httpx.WriteError(w, 403, "owner_required", "Only the nursery owner can manage team members", nil)
	}
	return ok
}

package transport

import (
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appsite "growforecast/internal/modules/app/site"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	DB    *pgxpool.Pool
	Plans *appsubscription.Service
	Sites *appsite.Repository
}

func (s *Handler) SiteForecast(w http.ResponseWriter, r *http.Request, siteID int64) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	if !s.Plans.AllowFeature(w, r, appsubscription.FeatureSiteForecast) {
		return
	}
	var exists bool
	if e := s.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM sites WHERE id=$1 AND nursery_id=$2)`, siteID, appauth.NurseryID(r)).Scan(&exists); e != nil {
		httpx.Internal(w, e)
		return
	}
	if !exists {
		httpx.NotFound(w)
		return
	}
	out, e := s.Sites.ForecastRows(r.Context(), appauth.NurseryID(r), siteID)
	if e != nil {
		httpx.Internal(w, e)
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func (s *Handler) SiteComparison(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	if !s.Plans.AllowFeature(w, r, appsubscription.FeatureSiteComparison) {
		return
	}
	rows, e := s.DB.Query(r.Context(), `SELECT s.id,s.name,count(DISTINCT b.id) FILTER(WHERE b.status IN ('growing','ready')),coalesce(sum(b.current_quantity*p.space_units) FILTER(WHERE b.status IN ('growing','ready')),0),coalesce(avg(b.actual_ready_quantity::float/nullif(b.started_quantity,0)) FILTER(WHERE b.status='completed'),0),coalesce(avg(b.actual_ready_at-b.started_at) FILTER(WHERE b.status='completed'),0) FROM sites s LEFT JOIN growing_areas a ON a.site_id=s.id LEFT JOIN production_batches b ON b.growing_area_id=a.id AND b.nursery_id=s.nursery_id LEFT JOIN plants p ON p.id=b.plant_id WHERE s.nursery_id=$1 GROUP BY s.id ORDER BY s.name`, appauth.NurseryID(r))
	if e != nil {
		httpx.Internal(w, e)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var name string
		var active int
		var space, yield, grow float64
		if e = rows.Scan(&id, &name, &active, &space, &yield, &grow); e != nil {
			httpx.Internal(w, e)
			return
		}
		out = append(out, map[string]any{"site_id": id, "site_name": name, "active_batches": active, "space_used": space, "historical_yield": yield, "average_grow_days": grow})
	}
	httpx.WriteJSON(w, 200, out)
}

func atDate(r *http.Request) (time.Time, bool) {
	v := r.URL.Query().Get("at")
	if v == "" {
		return time.Now(), true
	}
	d, e := time.Parse(time.DateOnly, v)
	return d, e == nil
}

func (s *Handler) SitesCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		at, ok := atDate(r)
		if !ok {
			httpx.Validation(w, map[string]string{"at": "Date is invalid"})
			return
		}
		x, e := s.Sites.List(r.Context(), appauth.NurseryID(r), at)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, x)
	case http.MethodPost:
		var in appsite.SiteInput
		if !httpx.Decode(w, r, &in) {
			return
		}
		if f := in.Validate(); len(f) > 0 {
			httpx.Validation(w, f)
			return
		}
		if !s.Plans.AllowCreate(w, r, appsubscription.ResourceSites) {
			return
		}
		x, e := s.Sites.Create(r.Context(), appauth.NurseryID(r), in)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 201, x)
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) SiteItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/sites/"), "/"), "/")
	if len(parts) == 1 && parts[0] == "comparison" {
		s.SiteComparison(w, r)
		return
	}
	id, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil || id < 1 {
		httpx.NotFound(w)
		return
	}
	if len(parts) == 2 && parts[1] == "areas" {
		if r.Method == http.MethodGet {
			at, ok := atDate(r)
			if !ok {
				httpx.Validation(w, map[string]string{"at": "Date is invalid"})
				return
			}
			x, e := s.Sites.Areas(r.Context(), appauth.NurseryID(r), id, at, false)
			if errors.Is(e, appsite.ErrNotFound) {
				httpx.NotFound(w)
				return
			}
			if e != nil {
				httpx.Internal(w, e)
				return
			}
			httpx.WriteJSON(w, 200, x)
			return
		}
		if r.Method == http.MethodPost {
			var in appsite.AreaInput
			if !httpx.Decode(w, r, &in) {
				return
			}
			if f := in.Validate(); len(f) > 0 {
				httpx.Validation(w, f)
				return
			}
			x, e := s.Sites.CreateArea(r.Context(), appauth.NurseryID(r), id, in)
			if errors.Is(e, appsite.ErrNotFound) {
				httpx.NotFound(w)
				return
			}
			if e != nil {
				httpx.Internal(w, e)
				return
			}
			httpx.WriteJSON(w, 201, x)
			return
		}
	}
	if len(parts) == 2 && parts[1] == "capacity" && r.Method == http.MethodGet {
		at, ok := atDate(r)
		if !ok {
			httpx.Validation(w, map[string]string{"at": "Date is invalid"})
			return
		}
		x, e := s.Sites.Overview(r.Context(), appauth.NurseryID(r), id, at)
		if errors.Is(e, appsite.ErrNotFound) {
			httpx.NotFound(w)
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, x)
		return
	}
	if len(parts) == 2 && parts[1] == "forecast" {
		s.SiteForecast(w, r, id)
		return
	}
	if len(parts) != 1 {
		httpx.NotFound(w)
		return
	}
	at, _ := atDate(r)
	switch r.Method {
	case http.MethodGet:
		x, e := s.Sites.Get(r.Context(), appauth.NurseryID(r), id, at)
		if errors.Is(e, appsite.ErrNotFound) {
			httpx.NotFound(w)
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, x)
	case http.MethodPut:
		var in appsite.SiteInput
		if !httpx.Decode(w, r, &in) {
			return
		}
		if f := in.Validate(); len(f) > 0 {
			httpx.Validation(w, f)
			return
		}
		x, e := s.Sites.Update(r.Context(), appauth.NurseryID(r), id, in)
		if errors.Is(e, appsite.ErrNotFound) {
			httpx.NotFound(w)
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, x)
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) AreaItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/growing-areas/"), "/"), "/")
	id, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil || id < 1 {
		httpx.NotFound(w)
		return
	}
	if len(parts) == 2 && parts[1] == "boundary" {
		if r.Method != http.MethodPut {
			httpx.MethodNotAllowed(w)
			return
		}
		var in appsite.BoundaryInput
		if !httpx.Decode(w, r, &in) {
			return
		}
		if f := in.Validate(); len(f) > 0 {
			httpx.Validation(w, f)
			return
		}
		err := s.Sites.UpdateBoundary(r.Context(), appauth.NurseryID(r), id, in)
		if errors.Is(err, appsite.ErrNotFound) {
			httpx.NotFound(w)
			return
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "points": in.Points})
		return
	}
	at, ok := atDate(r)
	if !ok {
		httpx.Validation(w, map[string]string{"at": "Date is invalid"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		x, e := s.Sites.GetArea(r.Context(), appauth.NurseryID(r), id, at)
		if errors.Is(e, appsite.ErrNotFound) {
			httpx.NotFound(w)
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, x)
	case http.MethodPut:
		var in appsite.AreaInput
		if !httpx.Decode(w, r, &in) {
			return
		}
		if f := in.Validate(); len(f) > 0 {
			httpx.Validation(w, f)
			return
		}
		x, e := s.Sites.UpdateArea(r.Context(), appauth.NurseryID(r), id, in)
		if errors.Is(e, appsite.ErrNotFound) {
			httpx.NotFound(w)
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, x)
	default:
		httpx.MethodNotAllowed(w)
	}
}

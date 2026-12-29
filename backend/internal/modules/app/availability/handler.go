package availability

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	"growforecast/internal/modules/app/batch"
	"growforecast/internal/modules/app/forecast"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	AppBaseURL string
	DB         *pgxpool.Pool
	Plans      *appsubscription.Service
}

func (s *Handler) PublicAvailabilitySettings(w http.ResponseWriter, r *http.Request) {
	if !s.Plans.AllowFeature(w, r, appsubscription.FeaturePublicAvailability) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		var slug string
		var enabled bool
		e := s.DB.QueryRow(r.Context(), `SELECT slug,is_enabled FROM public_availability WHERE nursery_id=$1`, appauth.NurseryID(r)).Scan(&slug, &enabled)
		if errors.Is(e, pgx.ErrNoRows) {
			httpx.WriteJSON(w, 200, map[string]any{"enabled": false})
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"slug": slug, "enabled": enabled, "url": s.AppBaseURL + "/availability/" + slug})
	case http.MethodPut:
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if !httpx.Decode(w, r, &in) {
			return
		}
		token, e := appauth.RandomToken()
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		var slug string
		e = s.DB.QueryRow(r.Context(), `INSERT INTO public_availability(nursery_id,slug,is_enabled) VALUES($1,$2,$3) ON CONFLICT(nursery_id) DO UPDATE SET is_enabled=$3,updated_at=now() RETURNING slug`, appauth.NurseryID(r), token, in.Enabled).Scan(&slug)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"slug": slug, "enabled": in.Enabled, "url": s.AppBaseURL + "/availability/" + slug})
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) PublicAvailabilityView(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	slug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/public/availability/"), "/")
	rows, e := s.DB.Query(r.Context(), `SELECT n.name,p.id,concat_ws(' ',p.name,nullif(p.variety,''))||' / '||p.container_size,b.current_quantity,b.expected_yield,b.expected_ready_at,b.status FROM public_availability pa JOIN nurseries n ON n.id=pa.nursery_id JOIN plants p ON p.nursery_id=n.id LEFT JOIN production_batches b ON b.plant_id=p.id AND b.nursery_id=n.id AND b.status IN ('growing','ready') WHERE pa.slug=$1 AND pa.is_enabled ORDER BY p.name,p.id,b.id`, slug)
	if e != nil {
		httpx.Internal(w, e)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	nursery := ""
	positions := map[int64]int{}
	for rows.Next() {
		var pid int64
		var pn string
		var current *int
		var yield *float64
		var readyAt *time.Time
		var status *string
		if e = rows.Scan(&nursery, &pid, &pn, &current, &yield, &readyAt, &status); e != nil {
			httpx.Internal(w, e)
			return
		}
		index, exists := positions[pid]
		if !exists {
			index = len(out)
			positions[pid] = index
			out = append(out, map[string]any{"plant_id": pid, "plant_name": pn, "quantity": 0})
		}
		if current != nil && yield != nil && readyAt != nil && status != nil {
			q := forecast.AvailableQuantityAt(forecast.Batch{PlantID: pid, CurrentQuantity: *current, ExpectedQuantity: batch.ExpectedQuantity(*current, *yield), ExpectedReadyAt: *readyAt, Status: *status}, *readyAt)
			out[index]["quantity"] = out[index]["quantity"].(int) + q
		}
	}
	if e = rows.Err(); e != nil {
		httpx.Internal(w, e)
		return
	}
	if nursery == "" {
		httpx.NotFound(w)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"nursery": nursery, "availability": out})
}

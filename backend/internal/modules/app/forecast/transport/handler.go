package transport

import (
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appbatch "growforecast/internal/modules/app/batch"
	appforecast "growforecast/internal/modules/app/forecast"
	appplant "growforecast/internal/modules/app/plant"
	appsite "growforecast/internal/modules/app/site"
	appsubscription "growforecast/internal/modules/app/subscription"
	"time"

	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	Sites   *appsite.Repository
	Batches *appbatch.Repository
	DB      *pgxpool.Pool
	Plans   *appsubscription.Service
	Plants  *appplant.Repository
}

func (s *Handler) Forecast(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	telemetry.Event(s.DB, r, appauth.NurseryID(r), appauth.Current(r).User.ID, "forecast_viewed", nil)
	plants, err := s.Plants.List(r.Context(), appauth.NurseryID(r))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	batches, err := s.Batches.List(r.Context(), appauth.NurseryID(r), "")
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	fp := make([]appforecast.Plant, 0, len(plants))
	for _, p := range plants {
		fp = append(fp, appforecast.Plant{ID: p.ID, Name: p.DisplayName()})
	}
	fb := make([]appforecast.Batch, 0, len(batches))
	for _, b := range batches {
		fb = append(fb, appforecast.Batch{PlantID: b.PlantID, CurrentQuantity: b.CurrentQuantity, ExpectedQuantity: b.ExpectedQuantity, ExpectedReadyAt: b.ExpectedReadyAt, Status: b.Status})
	}
	now := time.Now()
	httpx.WriteJSON(w, 200, map[string]any{"generated_at": now, "rows": appforecast.Calculate(now, fp, fb)})
}

func (s *Handler) ForecastFeature(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	switch strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/forecast/"), "/") {
	case "drilldown":
		if !s.Plans.AllowFeature(w, r, appsubscription.FeatureForecastDrilldown) {
			return
		}
		pid, _ := strconv.ParseInt(r.URL.Query().Get("plant_id"), 10, 64)
		at := r.URL.Query().Get("at")
		target, e := time.Parse(time.DateOnly, at)
		if e != nil {
			httpx.Validation(w, map[string]string{"at": "Date is invalid"})
			return
		}
		rows, e := s.DB.Query(r.Context(), `SELECT b.id,b.status,b.current_quantity,b.expected_yield,b.expected_ready_at,coalesce(a.name,'Unassigned'),coalesce(s.name,'Unassigned') FROM production_batches b LEFT JOIN growing_areas a ON a.id=b.growing_area_id LEFT JOIN sites s ON s.id=a.site_id WHERE b.nursery_id=$1 AND b.plant_id=$2 AND b.status IN ('growing','ready') ORDER BY b.expected_ready_at`, appauth.NurseryID(r), pid)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var status, area, appsite string
			var current int
			var yield float64
			var readyAt time.Time
			if e = rows.Scan(&id, &status, &current, &yield, &readyAt, &area, &appsite); e != nil {
				httpx.Internal(w, e)
				return
			}
			b := appforecast.Batch{PlantID: pid, CurrentQuantity: current, ExpectedQuantity: appbatch.ExpectedQuantity(current, yield), ExpectedReadyAt: readyAt, Status: status}
			quantity := appforecast.AvailableQuantityAt(b, target)
			if quantity > 0 {
				out = append(out, map[string]any{"batch_id": id, "status": status, "quantity": quantity, "expected_ready_at": readyAt.Format(time.DateOnly), "site": appsite, "growing_area": area})
			}
		}
		if e = rows.Err(); e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 200, out)
	case "sites":
		if !s.Plans.AllowFeature(w, r, appsubscription.FeatureCombinedSiteForecast) {
			return
		}
		rows, e := s.DB.Query(r.Context(), `SELECT s.id,s.name FROM sites s WHERE s.nursery_id=$1 AND s.is_active ORDER BY s.name`, appauth.NurseryID(r))
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer rows.Close()
		type siteInfo struct {
			id   int64
			name string
		}
		sites := []siteInfo{}
		ids := []int64{}
		for rows.Next() {
			var site siteInfo
			if e = rows.Scan(&site.id, &site.name); e != nil {
				httpx.Internal(w, e)
				return
			}
			sites = append(sites, site)
			ids = append(ids, site.id)
		}
		if e = rows.Err(); e != nil {
			httpx.Internal(w, e)
			return
		}
		rows.Close()
		forecasts, e := s.Sites.Forecasts(r.Context(), appauth.NurseryID(r), ids)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		out := []map[string]any{}
		for _, site := range sites {
			out = append(out, map[string]any{"site_id": site.id, "site_name": site.name, "rows": forecasts[site.id]})
		}
		httpx.WriteJSON(w, 200, out)
	default:
		httpx.NotFound(w)
	}
}

package transport

import (
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appplanner "growforecast/internal/modules/app/planner"
	appplant "growforecast/internal/modules/app/plant"
	appsite "growforecast/internal/modules/app/site"
	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"net/http"
	"time"
)

type Handler struct {
	DB     *pgxpool.Pool
	Plants *appplant.Repository
	Sites  *appsite.Repository
}

func (s *Handler) Calculate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	var in appplanner.Input
	if !httpx.Decode(w, r, &in) {
		return
	}
	p, err := s.Plants.Get(r.Context(), appauth.NurseryID(r), in.PlantID)
	if errors.Is(err, appplant.ErrNotFound) {
		httpx.NotFound(w)
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	result, fields := appplanner.Calculate(in, appplanner.Data{HistoricalYield: p.HistoricalYield, HistoricalGrowDays: p.AverageGrowDays, DefaultGrowDays: p.DefaultGrowDays})
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	result.SpaceRequired = float64(result.RequiredStartQuantity) * p.SpaceUnits
	startAt, _ := time.Parse(time.DateOnly, result.RecommendedStartAt)
	sites, err := s.Sites.List(r.Context(), appauth.NurseryID(r), startAt)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for _, st := range sites {
		if !st.IsActive {
			continue
		}
		areas, err := s.Sites.Areas(r.Context(), appauth.NurseryID(r), st.ID, startAt, false)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		for _, a := range areas {
			if a.IsActive {
				result.CapacitySuggestions = append(result.CapacitySuggestions, appplanner.CapacitySuggestion{SiteID: st.ID, SiteName: st.Name, AreaID: a.ID, AreaName: a.Name, Available: a.Capacity.Available, Enough: a.Capacity.Available >= result.SpaceRequired})
			}
		}
	}
	telemetry.Event(s.DB, r, appauth.NurseryID(r), appauth.Current(r).User.ID, "planner_used", map[string]any{"plant_id": in.PlantID})
	httpx.WriteJSON(w, 200, result)
}

package dashboard

import (
	"fmt"
	"growforecast/internal/modules/ops/analytics"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
)

type Handler struct {
	Analytics *analytics.Service
}

func (s *Handler) OpsDashboard(w http.ResponseWriter, r *http.Request) {
	days := 30
	fmt.Sscanf(r.URL.Query().Get("days"), "%d", &days)
	if days != 7 && days != 30 && days != 90 {
		days = 30
	}
	httpx.WriteJSON(w, 200, s.Analytics.Dashboard(r.Context(), days))
}

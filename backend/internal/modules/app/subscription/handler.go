package subscription

import (
	appauth "growforecast/internal/modules/app/auth"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
)

type Handler struct {
	Plans *Service
}

func (s *Handler) AccountPlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	state, err := s.Plans.State(r.Context(), appauth.NurseryID(r))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, state)
}

func (s *Service) AllowCreate(w http.ResponseWriter, r *http.Request, resource Resource) bool {
	state, allowed, err := s.CanCreate(r.Context(), appauth.NurseryID(r), resource)
	if err != nil {
		httpx.Internal(w, err)
		return false
	}
	if allowed {
		return true
	}
	usage := state.Usage[resource]
	name := string(resource)
	if resource == ResourceActiveBatches {
		name = "active production batches"
	}
	httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "plan_limit_reached", "message": limitMessage(state.Plan.Name, usage.Limit, name), "resource": resource, "limit": usage.Limit, "current": usage.Current, "required_plan": NextPlan(state.Plan.Code)}})
	return false
}

func (s *Service) AllowFeature(w http.ResponseWriter, r *http.Request, feature Feature) bool {
	_, allowed, err := s.CanFeature(r.Context(), appauth.NurseryID(r), feature)
	if err != nil {
		httpx.Internal(w, err)
		return false
	}
	if allowed {
		return true
	}
	required := RequiredPlan(feature)
	definition, _ := DefinitionFor(required)
	httpx.WriteJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{"code": "feature_not_available", "message": string(feature) + " requires the " + definition.Name + " plan.", "required_plan": required}})
	return false
}

func limitMessage(plan string, limit int, resource string) string {
	return "You've reached the " + itoa(limit) + " " + resource + " limit on the " + plan + " plan."
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 10)
	for value > 0 {
		digits = append(digits, byte('0'+value%10))
		value /= 10
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

package transport

import (
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appbatch "growforecast/internal/modules/app/batch"
	appsite "growforecast/internal/modules/app/site"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	Batches *appbatch.Repository
	DB      *pgxpool.Pool
	Plans   *appsubscription.Service
	Sites   *appsite.Repository
}

func (s *Handler) BatchesCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.Batches.List(r.Context(), appauth.NurseryID(r), r.URL.Query().Get("status"))
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, 200, items)
	case http.MethodPost:
		var in appbatch.Input
		if !httpx.Decode(w, r, &in) {
			return
		}
		if fields := in.Validate(); len(fields) > 0 {
			httpx.Validation(w, fields)
			return
		}
		if in.GrowingAreaID != nil && !s.Sites.AreaBelongs(r.Context(), appauth.NurseryID(r), *in.GrowingAreaID) {
			httpx.NotFound(w)
			return
		}
		if !s.Plans.AllowCreate(w, r, appsubscription.ResourceActiveBatches) {
			return
		}
		b, err := s.Batches.Create(r.Context(), appauth.NurseryID(r), in)
		if httpx.HandleNotFound(w, err, appbatch.ErrNotFound) {
			return
		}
		telemetry.Event(s.DB, r, appauth.NurseryID(r), appauth.Current(r).User.ID, "batch_created", map[string]any{"batch_id": b.ID})
		httpx.WriteJSON(w, 201, b)
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) BatchItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/batches/"), "/"), "/")
	if len(parts) < 1 {
		httpx.NotFound(w)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		httpx.NotFound(w)
		return
	}
	if len(parts) == 2 {
		switch parts[1] {
		case "complete":
			s.Complete(w, r, id)
		case "cancel":
			s.Cancel(w, r, id)
		case "placement":
			s.UpdateBatchPlacement(w, r, id)
		default:
			httpx.NotFound(w)
		}
		return
	}
	switch r.Method {
	case http.MethodGet:
		b, err := s.Batches.Get(r.Context(), appauth.NurseryID(r), id)
		if httpx.HandleNotFound(w, err, appbatch.ErrNotFound) {
			return
		}
		httpx.WriteJSON(w, 200, b)
	case http.MethodPut:
		var in appbatch.Input
		if !httpx.Decode(w, r, &in) {
			return
		}
		if fields := in.Validate(); len(fields) > 0 {
			httpx.Validation(w, fields)
			return
		}
		if in.GrowingAreaID != nil && !s.Sites.AreaBelongs(r.Context(), appauth.NurseryID(r), *in.GrowingAreaID) {
			httpx.NotFound(w)
			return
		}
		existing, err := s.Batches.Get(r.Context(), appauth.NurseryID(r), id)
		if httpx.HandleNotFound(w, err, appbatch.ErrNotFound) {
			return
		}
		wasActive := existing.Status == "growing" || existing.Status == "ready"
		willBeActive := in.Status == "growing" || in.Status == "ready"
		if !wasActive && willBeActive && !s.Plans.AllowCreate(w, r, appsubscription.ResourceActiveBatches) {
			return
		}
		b, err := s.Batches.Update(r.Context(), appauth.NurseryID(r), id, in)
		if httpx.HandleNotFound(w, err, appbatch.ErrNotFound) {
			return
		}
		httpx.WriteJSON(w, 200, b)
	case http.MethodDelete:
		if httpx.HandleNotFound(w, s.Batches.Delete(r.Context(), appauth.NurseryID(r), id), appbatch.ErrNotFound) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) UpdateBatchPlacement(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method == http.MethodDelete {
		if httpx.HandleNotFound(w, s.Batches.ClearPlacement(r.Context(), appauth.NurseryID(r), id), appbatch.ErrNotFound) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPut {
		httpx.MethodNotAllowed(w)
		return
	}
	var in appbatch.PlacementInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if fields := in.Validate(); len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	if httpx.HandleNotFound(w, s.Batches.UpdatePlacement(r.Context(), appauth.NurseryID(r), id, in), appbatch.ErrNotFound) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "placement": in})
}

func (s *Handler) Complete(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	var in appbatch.CompleteInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	fields := map[string]string{}
	if in.ActualReadyQuantity < 0 {
		fields["actual_ready_quantity"] = "Actual ready quantity cannot be negative"
	}
	at, err := time.Parse(time.DateOnly, in.ActualReadyAt)
	if err != nil {
		fields["actual_ready_at"] = "Actual ready date is invalid"
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	b, err := s.Batches.Complete(r.Context(), appauth.NurseryID(r), id, in.ActualReadyQuantity, at)
	if httpx.HandleNotFound(w, err, appbatch.ErrNotFound) {
		return
	}
	telemetry.Event(s.DB, r, appauth.NurseryID(r), appauth.Current(r).User.ID, "batch_completed", map[string]any{"batch_id": id})
	httpx.WriteJSON(w, 200, b)
}

func (s *Handler) Cancel(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	b, err := s.Batches.Cancel(r.Context(), appauth.NurseryID(r), id)
	if httpx.HandleNotFound(w, err, appbatch.ErrNotFound) {
		return
	}
	httpx.WriteJSON(w, 200, b)
}

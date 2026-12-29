package jobs

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	opsauth "growforecast/internal/modules/ops/auth"
	"growforecast/internal/platform/httpx"
)

type Handler struct {
	DB     *pgxpool.Pool
	JobOps Operations
}

func report(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.NotFound(w)
	case errors.Is(err, ErrIneligible):
		httpx.WriteError(w, 409, "job_state_conflict", "The job state changed or this action is not eligible. Refresh and try again.", nil)
	case errors.Is(err, ErrInvalidFilter):
		httpx.Validation(w, map[string]string{"filters": ErrInvalidFilter.Error()})
	default:
		httpx.WriteError(w, 503, "monitoring_unavailable", "Job monitoring is temporarily unavailable", nil)
	}
}
func (s *Handler) OpsJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	q := r.URL.Query()
	page, err := strconv.Atoi(q.Get("page"))
	if q.Get("page") != "" && (err != nil || page < 1) {
		report(w, ErrInvalidFilter)
		return
	}
	size, err := strconv.Atoi(q.Get("page_size"))
	if q.Get("page_size") != "" && (err != nil || size < 1 || size > 100) {
		report(w, ErrInvalidFilter)
		return
	}
	result, err := s.JobOps.List(r.Context(), ListFilter{Page: page, PageSize: size, ID: q.Get("id"), Status: q.Get("status"), Type: q.Get("type"), Queue: q.Get("queue"), From: q.Get("from"), To: q.Get("to")})
	if err != nil {
		report(w, err)
		return
	}
	httpx.WriteJSON(w, 200, result)
}
func (s *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	result, err := s.JobOps.Stats(r.Context(), r.URL.Query().Get("period"))
	if err != nil {
		report(w, err)
		return
	}
	httpx.WriteJSON(w, 200, result)
}
func (s *Handler) Workers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	result, err := s.JobOps.Workers(r.Context())
	if err != nil {
		report(w, err)
		return
	}
	httpx.WriteJSON(w, 200, result)
}
func (s *Handler) OpsJobItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/ops/jobs/"), "/")
	if len(parts) < 1 || len(parts) > 2 {
		httpx.NotFound(w)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	action := ""
	if len(parts) == 2 {
		action = parts[1]
	}
	if err != nil || id < 1 {
		httpx.NotFound(w)
		return
	}
	if action == "" && r.Method == http.MethodGet {
		result, err := s.JobOps.Get(r.Context(), id)
		if err != nil {
			report(w, err)
			return
		}
		httpx.WriteJSON(w, 200, result)
		return
	}
	if action != "retry" && action != "cancel" {
		httpx.NotFound(w)
		return
	}
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	actor := Actor{AdminID: opsauth.OpsCurrent(r).ID, IP: httpx.ClientIP(r), UserAgent: r.UserAgent()}
	if action == "retry" {
		err = s.JobOps.Retry(r.Context(), id, actor)
	} else {
		err = s.JobOps.Cancel(r.Context(), id, actor)
	}
	if err != nil {
		report(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
}

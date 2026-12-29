package monitoring

import (
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	opsaudit "growforecast/internal/modules/ops/audit"
	opsauth "growforecast/internal/modules/ops/auth"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"time"
)

type Handler struct {
	DB *pgxpool.Pool
}

func (s *Handler) OpsErrors(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var in struct {
			ID       int64 `json:"id"`
			Resolved bool  `json:"resolved"`
		}
		if !httpx.Decode(w, r, &in) {
			return
		}
		_, err := s.DB.Exec(r.Context(), `UPDATE system_errors SET resolved_at=CASE WHEN $2 THEN now() ELSE NULL END WHERE id=$1`, in.ID, in.Resolved)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		opsaudit.Record(s.DB, r, opsauth.OpsCurrent(r).ID, "system_error_status_changed", "system_error", fmt.Sprint(in.ID), map[string]bool{"resolved": in.Resolved})
		w.WriteHeader(204)
		return
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id,level,source,code,message,occurrence_count,first_seen_at,last_seen_at,resolved_at FROM system_errors ORDER BY resolved_at NULLS FIRST,last_seen_at DESC LIMIT 250`)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var level, source, message string
		var code *string
		var count int
		var first, last time.Time
		var resolved *time.Time
		_ = rows.Scan(&id, &level, &source, &code, &message, &count, &first, &last, &resolved)
		items = append(items, map[string]any{"id": id, "level": level, "source": source, "code": code, "message": message, "occurrence_count": count, "first_seen_at": first, "last_seen_at": last, "resolved_at": resolved})
	}
	httpx.WriteJSON(w, 200, items)
}

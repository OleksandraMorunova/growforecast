package security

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

func (s *Handler) OpsSecurity(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var in struct {
			ID int64 `json:"id"`
		}
		if !httpx.Decode(w, r, &in) {
			return
		}
		_, err := s.DB.Exec(r.Context(), `UPDATE security_events SET reviewed_at=now(),reviewed_by=$2 WHERE id=$1`, in.ID, opsauth.OpsCurrent(r).ID)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		opsaudit.Record(s.DB, r, opsauth.OpsCurrent(r).ID, "security_event_reviewed", "security_event", fmt.Sprint(in.ID), nil)
		w.WriteHeader(204)
		return
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id,type,severity,user_id,nursery_id,admin_id,ip_address,created_at,reviewed_at FROM security_events ORDER BY reviewed_at NULLS FIRST,created_at DESC LIMIT 250`)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var typ, severity string
		var user, nursery, admin *int64
		var ip *string
		var at time.Time
		var reviewed *time.Time
		_ = rows.Scan(&id, &typ, &severity, &user, &nursery, &admin, &ip, &at, &reviewed)
		items = append(items, map[string]any{"id": id, "type": typ, "severity": severity, "user_id": user, "nursery_id": nursery, "admin_id": admin, "ip_address": ip, "created_at": at, "reviewed_at": reviewed})
	}
	httpx.WriteJSON(w, 200, items)
}

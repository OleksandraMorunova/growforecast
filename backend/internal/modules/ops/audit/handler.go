package audit

import (
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"time"
)

type Handler struct {
	DB *pgxpool.Pool
}

func Record(db *pgxpool.Pool, r *http.Request, adminID int64, action, targetType, targetID string, meta any) {
	data, _ := json.Marshal(meta)
	if string(data) == "null" {
		data = []byte("{}")
	}
	_, _ = db.Exec(r.Context(), `INSERT INTO ops_audit_log(admin_id,action,target_type,target_id,metadata,ip_address,user_agent) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::inet,$7)`, adminID, action, targetType, targetID, data, httpx.ClientIP(r), r.UserAgent())
}

func (s *Handler) OpsAuditList(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `SELECT l.id,COALESCE(a.email,'system'),l.action,l.target_type,l.target_id,l.metadata,l.ip_address,l.created_at FROM ops_audit_log l LEFT JOIN ops_admins a ON a.id=l.admin_id ORDER BY l.created_at DESC LIMIT 250`)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var admin, action string
		var targetType, targetID, ip *string
		var meta []byte
		var at time.Time
		_ = rows.Scan(&id, &admin, &action, &targetType, &targetID, &meta, &ip, &at)
		items = append(items, map[string]any{"id": id, "admin": admin, "action": action, "target_type": targetType, "target_id": targetID, "metadata": json.RawMessage(meta), "ip_address": ip, "created_at": at})
	}
	httpx.WriteJSON(w, 200, items)
}

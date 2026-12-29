package telemetry

import (
	"github.com/jackc/pgx/v5/pgxpool"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
)

func Security(db *pgxpool.Pool, r *http.Request, event, severity string, userID, adminID *int64) {
	_, _ = db.Exec(r.Context(), `INSERT INTO security_events(type,severity,user_id,admin_id,ip_address,user_agent) VALUES($1,$2,$3,$4,NULLIF($5,'')::inet,$6)`, event, severity, userID, adminID, httpx.ClientIP(r), r.UserAgent())
}

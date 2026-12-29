package telemetry

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/platform/httpx"
	"net/http"
)

// Event records production activity without importing customer domain models.
func Event(db *pgxpool.Pool, r *http.Request, nurseryID, userID int64, event string, metadata any) {
	var nursery any
	if nurseryID != 0 {
		nursery = nurseryID
	}
	_, _ = db.Exec(r.Context(), `INSERT INTO product_events(nursery_id,user_id,event_type,metadata) VALUES($1,$2,$3,$4)`, nursery, userID, event, httpx.JsonBytes(metadata))
}

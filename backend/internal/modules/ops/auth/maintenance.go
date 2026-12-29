package auth

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	dbinfra "growforecast/internal/platform/db"
)

// Directory exposes internal recipients to support without sharing Ops models.
type Directory struct{ DB *pgxpool.Pool }

func (d *Directory) Recipients(ctx context.Context, ticketID int64) ([]string, error) {
	rows, err := d.DB.Query(ctx, `SELECT email FROM ops_admins WHERE is_active AND ($1::bigint=0 OR id=(SELECT assigned_admin_id FROM support_tickets WHERE id=$1))`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	to := []string{}
	for rows.Next() {
		var email string
		if err = rows.Scan(&email); err != nil {
			return nil, err
		}
		to = append(to, email)
	}
	return to, nil
}
func CleanupExpiredSessions(ctx context.Context, db dbinfra.DBTX) error {
	_, err := db.Exec(ctx, `DELETE FROM ops_sessions WHERE expires_at<now(); DELETE FROM ops_oauth_states WHERE expires_at<now(); DELETE FROM ops_pending_logins WHERE expires_at<now()`)
	return err
}

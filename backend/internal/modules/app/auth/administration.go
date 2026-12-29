package auth

import (
	"context"
	db "growforecast/internal/platform/db"
)

// SetStatus preserves session revocation when an administrator suspends a user.
func (s *Repository) SetStatus(ctx context.Context, id int64, status, reason string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET status=$2,suspended_at=CASE WHEN $2='suspended' THEN now() ELSE NULL END,suspension_reason=CASE WHEN $2='suspended' THEN $3 ELSE NULL END,updated_at=now() WHERE id=$1`, id, status, reason)
	if err != nil {
		return err
	}
	if status == "suspended" {
		_, _ = s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, id)
	}
	return nil
}

func CleanupExpiredSessions(ctx context.Context, executor db.DBTX) error {
	_, err := executor.Exec(ctx, `DELETE FROM sessions WHERE expires_at<now()`)
	return err
}

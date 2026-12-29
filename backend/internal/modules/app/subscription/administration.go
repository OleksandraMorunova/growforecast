package subscription

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

// ChangePlan is the shared subscription mutation used by authorized Ops.
func (s *Service) ChangePlan(ctx context.Context, id int64, plan, reason string, complimentaryUntil *time.Time) (string, error) {
	var old string
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(complimentary_plan,plan) FROM subscriptions WHERE nursery_id=$1`, id).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return old, err
	}
	if complimentaryUntil != nil {
		_, err = s.pool.Exec(ctx, `UPDATE subscriptions SET complimentary_plan=$2,complimentary_expires_at=$3,complimentary_reason=$4,complimentary_granted_at=now(),updated_at=now() WHERE nursery_id=$1`, id, plan, complimentaryUntil, reason)
	} else {
		_, err = s.pool.Exec(ctx, `UPDATE subscriptions SET plan=$2,complimentary_plan=NULL,complimentary_expires_at=NULL,complimentary_reason=NULL,updated_at=now() WHERE nursery_id=$1`, id, plan)
	}
	return old, err
}

func (s *Service) ExpireComplimentaryAccess(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE subscriptions SET complimentary_plan=NULL,complimentary_expires_at=NULL,complimentary_reason=NULL,updated_at=now() WHERE complimentary_expires_at<=now()`)
	return err
}

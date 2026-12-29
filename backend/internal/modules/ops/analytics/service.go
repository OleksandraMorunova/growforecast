package analytics

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Service struct{ DB *pgxpool.Pool }

func (s *Service) Dashboard(ctx context.Context, days int) map[string]any {
	var totals map[string]any = map[string]any{}
	row := s.DB.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE email<>'legacy-disabled@growforecast.invalid'),(SELECT count(*) FROM nurseries),(SELECT count(*) FROM nurseries n WHERE EXISTS(SELECT 1 FROM product_events e WHERE e.nursery_id=n.id AND e.created_at>now()-interval '30 days')),(SELECT count(*) FROM plants),(SELECT count(*) FROM production_batches WHERE status IN ('growing','ready')),(SELECT count(*) FROM support_tickets WHERE status NOT IN ('resolved','closed')),(SELECT count(*) FROM system_errors WHERE resolved_at IS NULL),(SELECT count(*) FROM security_events WHERE reviewed_at IS NULL)`)
	var users, nurseries, active, plants, batches, tickets, errs, security int
	_ = row.Scan(&users, &nurseries, &active, &plants, &batches, &tickets, &errs, &security)
	totals = map[string]any{"users": users, "nurseries": nurseries, "active_nurseries": active, "plants": plants, "active_batches": batches, "open_tickets": tickets, "unresolved_errors": errs, "security_events": security}
	plans := map[string]int{}
	rows, _ := s.DB.Query(ctx, `SELECT COALESCE(complimentary_plan,plan),count(*) FROM subscriptions GROUP BY 1`)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var p string
			var n int
			_ = rows.Scan(&p, &n)
			plans[p] = n
		}
	}
	retention := map[string]int{}
	var today, last7, last30, returned int
	_ = s.DB.QueryRow(ctx, `SELECT count(DISTINCT nursery_id) FILTER(WHERE created_at>=current_date),count(DISTINCT nursery_id) FILTER(WHERE created_at>=now()-interval '7 days'),count(DISTINCT nursery_id) FILTER(WHERE created_at>=now()-interval '30 days') FROM product_events WHERE nursery_id IS NOT NULL`).Scan(&today, &last7, &last30)
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM (SELECT nursery_id,min(created_at) first_at,max(created_at) last_at FROM product_events WHERE nursery_id IS NOT NULL GROUP BY nursery_id HAVING max(created_at)>=min(created_at)+interval '7 days')x`).Scan(&returned)
	retention = map[string]int{"active_today": today, "active_7_days": last7, "active_30_days": last30, "returned_after_week": returned}
	funnel := map[string]int{}
	funnelRows, _ := s.DB.Query(ctx, `SELECT event_type,count(DISTINCT COALESCE(nursery_id,-user_id)) FROM product_events WHERE event_type=ANY($1) GROUP BY event_type`, []string{"user_registered", "nursery_created", "plant_created", "batch_created", "forecast_viewed", "planner_used"})
	if funnelRows != nil {
		defer funnelRows.Close()
		for funnelRows.Next() {
			var event string
			var count int
			_ = funnelRows.Scan(&event, &count)
			funnel[event] = count
		}
	}
	trendRows, _ := s.DB.Query(ctx, `SELECT d::date,COALESCE(count(e.id),0) FROM generate_series(current_date-$1::int+1,current_date,interval '1 day')d LEFT JOIN product_events e ON e.created_at>=d AND e.created_at<d+interval '1 day' GROUP BY d ORDER BY d`, days)
	trends := []map[string]any{}
	if trendRows != nil {
		defer trendRows.Close()
		for trendRows.Next() {
			var d time.Time
			var n int
			_ = trendRows.Scan(&d, &n)
			trends = append(trends, map[string]any{"date": d.Format("2006-01-02"), "events": n})
		}
	}
	return map[string]any{"totals": totals, "plans": plans, "trend": trends, "retention": retention, "funnel": funnel, "days": days}
}

func (s *Service) Aggregate(ctx context.Context, day string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO analytics_daily(day,event_type,event_count) SELECT $1::date,event_type,count(*) FROM product_events WHERE created_at >= $1::date AND created_at < $1::date+interval '1 day' GROUP BY event_type ON CONFLICT(day,event_type) DO UPDATE SET event_count=EXCLUDED.event_count,updated_at=now()`, day)
	return err
}

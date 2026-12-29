package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	opsjobs "growforecast/internal/modules/ops/jobs"
	"growforecast/internal/modules/support"
)

type Adapter struct {
	db     *pgxpool.Pool
	client *river.Client[pgx.Tx]
}

func NewAdapter(db *pgxpool.Pool, client *river.Client[pgx.Tx]) *Adapter {
	return &Adapter{db: db, client: client}
}
func (a *Adapter) EnqueueTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return a.client.InsertTx(ctx, tx, args, opts)
}
func (a *Adapter) EnqueueSupportTx(ctx context.Context, tx pgx.Tx, n support.Notification) error {
	_, err := a.client.InsertTx(ctx, tx, SupportEmailArgs(n), nil)
	return err
}

type ListFilter = opsjobs.ListFilter
type ListResult = opsjobs.ListResult
type Item = opsjobs.Item
type Detail = opsjobs.Detail

func (a *Adapter) List(ctx context.Context, f ListFilter) (ListResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if f.Page == 0 {
		f.Page = 1
	}
	if f.PageSize == 0 {
		f.PageSize = 50
	}
	if f.Page < 1 || f.Page > 10000 || f.PageSize < 1 || f.PageSize > 100 || len(f.Type) > 128 || len(f.Queue) > 128 {
		return ListResult{}, opsjobs.ErrInvalidFilter
	}
	where := []string{"1=1"}
	args := []any{}
	add := func(expr string, v any) { args = append(args, v); where = append(where, fmt.Sprintf(expr, len(args))) }
	if f.Status != "" {
		if !validState(f.Status) {
			return ListResult{}, opsjobs.ErrInvalidFilter
		}
		add("state=$%d", f.Status)
	}
	if f.Type != "" {
		add("kind=$%d", f.Type)
	}
	if f.Queue != "" {
		add("queue=$%d", f.Queue)
	}
	if f.ID != "" {
		id, err := strconv.ParseInt(f.ID, 10, 64)
		if err != nil || id <= 0 {
			return ListResult{}, opsjobs.ErrInvalidFilter
		}
		add("id=$%d", id)
	}
	if f.ID == "" || f.From != "" || f.To != "" {
		now := time.Now().UTC()
		until := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
		since := until.Add(-30 * 24 * time.Hour)
		if f.To != "" {
			t, err := time.Parse(time.DateOnly, f.To)
			if err != nil {
				return ListResult{}, opsjobs.ErrInvalidFilter
			}
			until = t.Add(24 * time.Hour)
			since = until.Add(-30 * 24 * time.Hour)
		}
		if f.From != "" {
			t, err := time.Parse(time.DateOnly, f.From)
			if err != nil {
				return ListResult{}, opsjobs.ErrInvalidFilter
			}
			since = t
		}
		if !until.After(since) || until.Sub(since) > 31*24*time.Hour {
			return ListResult{}, opsjobs.ErrInvalidFilter
		}
		add("created_at >= $%d", since)
		add("created_at < $%d", until)
	}
	out := ListResult{Items: []Item{}, Page: f.Page, PageSize: f.PageSize}
	clause := strings.Join(where, " AND ")
	if err := a.db.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE "+clause, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	query := fmt.Sprintf(`SELECT id,kind,queue,state,attempt,max_attempts,created_at,scheduled_at,attempted_at,finalized_at,CASE WHEN attempted_at IS NOT NULL AND finalized_at IS NOT NULL THEN greatest(0,extract(epoch FROM(finalized_at-attempted_at))*1000) END,coalesce(errors[array_upper(errors,1)]->>'error','') FROM river_job WHERE %s ORDER BY created_at DESC,id DESC LIMIT $%d OFFSET $%d`, clause, len(args)-1, len(args))
	rows, err := a.db.Query(ctx, query, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x Item
		if err = rows.Scan(&x.ID, &x.Type, &x.Queue, &x.Status, &x.Attempts, &x.MaxAttempts, &x.CreatedAt, &x.ScheduledAt, &x.LastAttemptAt, &x.CompletedAt, &x.DurationMS, &x.LastError); err != nil {
			rows.Close()
			return out, err
		}
		x.LastError = SanitizeError(x.LastError)
		out.Items = append(out.Items, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	err = a.db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state IN('available','pending')),count(*) FILTER(WHERE state='running'),count(*) FILTER(WHERE state='scheduled'),count(*) FILTER(WHERE state='retryable'),count(*) FILTER(WHERE state='discarded'),count(*) FILTER(WHERE state='completed'),count(*) FILTER(WHERE state='cancelled') FROM river_job`).Scan(&out.Overview.Pending, &out.Overview.Running, &out.Overview.Scheduled, &out.Overview.Retryable, &out.Overview.Failed, &out.Overview.Completed, &out.Overview.Cancelled)
	return out, err
}
func validState(s string) bool {
	switch s {
	case "available", "pending", "running", "scheduled", "retryable", "completed", "cancelled", "discarded":
		return true
	}
	return false
}
func (a *Adapter) Get(ctx context.Context, id int64) (Detail, error) {
	row, err := a.client.JobGet(ctx, id)
	if err != nil {
		if errors.Is(err, river.ErrNotFound) {
			return Detail{}, opsjobs.ErrNotFound
		}
		return Detail{}, err
	}
	history := []opsjobs.AttemptError{}
	last := ""
	for _, x := range row.Errors {
		last = SanitizeError(x.Error)
		history = append(history, opsjobs.AttemptError{At: x.At, Attempt: x.Attempt, Error: last})
	}
	var duration *float64
	if row.AttemptedAt != nil && row.FinalizedAt != nil {
		v := max(0, row.FinalizedAt.Sub(*row.AttemptedAt).Seconds()*1000)
		duration = &v
	}
	return Detail{ID: row.ID, Type: row.Kind, Queue: row.Queue, Status: string(row.State), Attempts: row.Attempt, MaxAttempts: row.MaxAttempts, CreatedAt: row.CreatedAt, ScheduledAt: row.ScheduledAt, StartedAt: row.AttemptedAt, FinalizedAt: row.FinalizedAt, DurationMS: duration, LastError: last, Errors: history, Arguments: MonitoringArgs(row.EncodedArgs)}, nil
}
func (a *Adapter) Retry(ctx context.Context, id int64, actor opsjobs.Actor) error {
	return a.action(ctx, id, actor, true)
}
func (a *Adapter) Cancel(ctx context.Context, id int64, actor opsjobs.Actor) error {
	return a.action(ctx, id, actor, false)
}
func (a *Adapter) action(ctx context.Context, id int64, actor opsjobs.Actor, retry bool) error {
	if actor.AdminID <= 0 {
		return opsjobs.ErrIneligible
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Lock only; River remains the sole writer of job lifecycle state. This serializes
	// operator actions with each other and with worker acquisition/completion.
	var state string
	err = tx.QueryRow(ctx, `SELECT state FROM river_job WHERE id=$1 FOR UPDATE`, id).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return opsjobs.ErrNotFound
	}
	if err != nil {
		return err
	}
	event := "job_cancelled"
	if retry {
		if state != "discarded" && state != "cancelled" {
			return opsjobs.ErrIneligible
		}
		_, err = a.client.JobRetryTx(ctx, tx, id)
		event = "job_retried"
	} else {
		if state != "available" && state != "pending" && state != "scheduled" && state != "retryable" {
			return opsjobs.ErrIneligible
		}
		_, err = a.client.JobCancelTx(ctx, tx, id)
	}
	if err != nil {
		return err
	}
	metadata, _ := json.Marshal(map[string]any{"job_id": id, "previous_state": state})
	_, err = tx.Exec(ctx, `INSERT INTO ops_audit_log(admin_id,action,target_type,target_id,metadata,ip_address,user_agent) VALUES($1,$2,'river_job',$3,$4,NULLIF($5,'')::inet,$6)`, actor.AdminID, event, strconv.FormatInt(id, 10), metadata, actor.IP, actor.UserAgent)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

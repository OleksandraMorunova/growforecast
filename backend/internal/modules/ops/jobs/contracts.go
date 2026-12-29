package jobs

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("job not found")
var ErrIneligible = errors.New("job state does not allow this action")
var ErrInvalidFilter = errors.New("invalid job filters: use a valid state, positive ID, and a date range of at most 31 days")

type Actor struct {
	AdminID       int64
	IP, UserAgent string
}
type Operations interface {
	List(context.Context, ListFilter) (ListResult, error)
	Get(context.Context, int64) (Detail, error)
	Retry(context.Context, int64, Actor) error
	Cancel(context.Context, int64, Actor) error
	Stats(context.Context, string) (Statistics, error)
	Workers(context.Context) (WorkerHealth, error)
}
type ListFilter struct {
	Page, PageSize                    int
	ID, Status, Type, Queue, From, To string
}
type Summary struct {
	Pending   int64 `json:"pending"`
	Running   int64 `json:"running"`
	Scheduled int64 `json:"scheduled"`
	Retryable int64 `json:"retryable"`
	Failed    int64 `json:"failed"`
	Completed int64 `json:"completed"`
	Cancelled int64 `json:"cancelled"`
}
type Item struct {
	ID            int64      `json:"id"`
	Type          string     `json:"type"`
	Queue         string     `json:"queue"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	MaxAttempts   int        `json:"max_attempts"`
	CreatedAt     time.Time  `json:"created_at"`
	ScheduledAt   time.Time  `json:"scheduled_at"`
	LastAttemptAt *time.Time `json:"last_attempt_at"`
	CompletedAt   *time.Time `json:"completed_at"`
	DurationMS    *float64   `json:"duration_ms"`
	LastError     string     `json:"last_error"`
}
type ListResult struct {
	Items    []Item  `json:"items"`
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
	Total    int64   `json:"total"`
	Overview Summary `json:"overview"`
}
type Detail struct {
	ID          int64          `json:"id"`
	Type        string         `json:"type"`
	Queue       string         `json:"queue"`
	Status      string         `json:"status"`
	Attempts    int            `json:"attempts"`
	MaxAttempts int            `json:"max_attempts"`
	CreatedAt   time.Time      `json:"created_at"`
	ScheduledAt time.Time      `json:"scheduled_at"`
	StartedAt   *time.Time     `json:"started_at"`
	FinalizedAt *time.Time     `json:"finalized_at"`
	DurationMS  *float64       `json:"duration_ms"`
	LastError   string         `json:"last_error"`
	Errors      []AttemptError `json:"errors"`
	Arguments   any            `json:"arguments"`
}
type AttemptError struct {
	At      time.Time `json:"at"`
	Attempt int       `json:"attempt"`
	Error   string    `json:"error"`
}
type Statistics struct {
	Period            string      `json:"period"`
	Since             time.Time   `json:"since"`
	Until             time.Time   `json:"until"`
	Completed         int64       `json:"completed"`
	Failed            int64       `json:"failed"`
	Created           int64       `json:"created"`
	Retries           int64       `json:"retries"`
	AverageDurationMS *float64    `json:"average_duration_ms"`
	FailureRate       *float64    `json:"failure_rate"`
	Series            []StatPoint `json:"series"`
	RetentionNote     string      `json:"retention_note"`
}
type StatPoint struct {
	At        time.Time `json:"at"`
	Completed int64     `json:"completed"`
	Failed    int64     `json:"failed"`
}
type Worker struct {
	ID            string    `json:"id"`
	StartedAt     time.Time `json:"started_at"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	Status        string    `json:"status"`
	Running       int64     `json:"running"`
}
type WorkerHealth struct {
	Status               string        `json:"status"`
	LastHeartbeat        *time.Time    `json:"last_heartbeat"`
	ActiveWorkers        int           `json:"active_workers"`
	Running              int64         `json:"running"`
	OldestPendingSeconds *float64      `json:"oldest_pending_seconds"`
	Backlog              int64         `json:"backlog"`
	Workers              []Worker      `json:"workers"`
	Queues               []QueueHealth `json:"queues"`
	CheckedAt            time.Time     `json:"checked_at"`
}
type QueueHealth struct {
	Queue     string `json:"queue"`
	Pending   int64  `json:"pending"`
	Running   int64  `json:"running"`
	Retryable int64  `json:"retryable"`
	Scheduled int64  `json:"scheduled"`
}

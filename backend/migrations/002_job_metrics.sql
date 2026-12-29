-- +goose Up
CREATE TABLE job_metrics_daily (
 day date NOT NULL, queue text NOT NULL, job_kind text NOT NULL,
 completed_count bigint NOT NULL DEFAULT 0, failed_count bigint NOT NULL DEFAULT 0,
 retry_count bigint NOT NULL DEFAULT 0, total_duration_ms double precision NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(day,queue,job_kind)
);
-- Receipts contain no arguments, credentials or business data. They provide
-- exact rolling-window boundaries and idempotent attempt accounting.
CREATE TABLE job_metric_receipts (
 job_id bigint NOT NULL, attempt integer NOT NULL, attempted_at timestamptz NOT NULL,
 queue text NOT NULL, job_kind text NOT NULL, outcome text NOT NULL CHECK(outcome IN ('completed','failed')),
 recorded_at timestamptz NOT NULL, duration_ms double precision NOT NULL CHECK(duration_ms>=0),
 PRIMARY KEY(job_id,attempt,attempted_at)
);
CREATE INDEX job_metric_receipts_recorded_idx ON job_metric_receipts(recorded_at);
-- +goose Down
DROP TABLE job_metric_receipts;
DROP TABLE job_metrics_daily;

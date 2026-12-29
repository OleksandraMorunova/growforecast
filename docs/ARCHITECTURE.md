# GrowForecast Architecture

## System shape

```text
Browser → Nuxt SSR application → Go JSON REST API → PostgreSQL
                                                   ↑
                                      River worker process
```

The monorepo contains `backend/`, `frontend/`, Docker Compose development services, and product/engineering documentation.

## Go backend and REST API

The backend is a modular monolith using Go `net/http` and pgx. HTTP handlers belong to their application modules; `internal/api` contains only global routing and middleware. `internal/bootstrap` constructs repositories, services, adapters, and handlers explicitly. The code avoids a web framework and a dependency-injection framework.

```text
internal/
  api/                    Global routes and middleware
  bootstrap/              Composition root and HTTP integration tests
  modules/
    app/
      auth/ nursery/ plant/ batch/ forecast/ history/ planner/
      site/ commitment/ subscription/ data/ availability/
    ops/
      auth/ dashboard/ analytics/ monitoring/ security/
      audit/ customers/ jobs/
    support/              Shared notifications and dispatch/recipient ports
  platform/
    db/ config/ email/ queue/ logging/ httpx/ telemetry/
```

Plant, batch, forecast, planner, site, and support HTTP adapters use `transport/` subpackages. This keeps domain imports acyclic: batch transport can use the site repository while site projections reuse the forecast service, without making the domain packages import each other's HTTP adapters. Other handlers remain with their owning module where no such cycle exists.

All application endpoints use `/api`. Registrations in `internal/api/router.go` cover health, customer auth/account/onboarding, plants, batches, forecast/drill-down, planner, commitments, import/export, public availability, team members, sites/growing areas, support, plan state, and `/api/ops/*` administration.

Ops customer administration reuses `app/subscription.Service.ChangePlan` and `app/auth.Repository.SetStatus`. Site and combined forecasts share `app/site.Repository.ForecastRows`. Dashboard and scheduled aggregation use `ops/analytics.Service`. Support notification composition is shared across the customer and Ops workflows; a recipient-directory contract is implemented by Ops auth. No duplicate customer models or repositories are introduced.

Customer modules do not import Ops, River, or `internal/api`. Support owns `Dispatcher` and `RecipientDirectory` ports; Ops jobs owns its monitoring DTOs and `Operations` port. The PostgreSQL/River adapter implements these contracts. Infrastructure adapters may import the contracts they implement; business packages do not import the queue adapter.

Refactor inventory (paths relative to `backend/internal`):

| Previous location | Current owner |
|---|---|
| `auth`, `plant`, `batch`, `forecast`, `history`, `planner`, `site`, `subscription` | Corresponding packages under `modules/app/` |
| Customer auth, nursery/team, CRUD, forecast, planner, and plan handlers in `api` | Corresponding customer modules and their transport adapters |
| Commitment handlers in `api/product_features.go` | `modules/app/commitment` |
| CSV/XLSX and public availability handlers in `api/product_features.go` | `modules/app/data`, `modules/app/availability` |
| Ops OAuth/TOTP, administrator management, and session lookup in `api/ops*.go` | `modules/ops/auth` |
| Ops customer administration and plan/status mutations | `modules/ops/customers`, reusing customer services |
| Ops dashboard, analytics, errors, security, audit, and job handlers | `modules/ops/dashboard`, `analytics`, `monitoring`, `security`, `audit`, `jobs` |
| `api/support.go` and support mail composition in `jobs` | `modules/support` and `modules/support/transport` |
| `db`, `config`, `email`, `jobs`, `logging` | `platform/db`, `config`, `email`, `queue`, `logging` |
| HTTP request/response helpers and telemetry writes in `api` | `platform/httpx`, `platform/telemetry` |
| Dependency construction and HTTP integration tests in `api` | `bootstrap` |

## Nuxt frontend

Nuxt owns SSR, routing, UI, metadata, forms, API interaction, and presentation using Vue, TypeScript, Tailwind, and Nuxt UI. `frontend/server/api/[...path].ts` proxies API traffic so SSR requests forward cookies. Global middleware protects `/app/**` and onboarding. Public routes include `/`, `/pricing`, and `/availability/:slug`; customer and Ops pages set `noindex` metadata.

## PostgreSQL, migrations, and sqlc

PostgreSQL stores customer identities/sessions, nurseries/memberships, subscriptions, plants, batches, sites, growing areas, commitments, public availability, Ops security data, telemetry, and support conversations.

Application migrations use Goose v3.26.0, embedded SQL, and `goose_db_version`. The unchanged cumulative schema is migration 001 (one baseline, not artificial historical splits). Migration 002 adds application-owned job metrics; 003 adds the consumed TOTP counter. Each migration runs transactionally. API/worker startup and `cmd/migrate` share a bounded advisory lock. River schema changes remain exclusively under `rivermigrate` and its separate lock.

Fresh databases run the ordered history. Nonempty unversioned application schemas refuse startup migration. After a backup, `make migrate-baseline` builds migration 001 in an isolated transaction-local reference schema and compares application tables, column types/defaults/nullability, constraints, indexes, triggers and policies against the real schema. A mismatch aborts without stamping version 1 or altering existing business rows. The reference schema is removed in the same transaction. Only verified adoption records version 1 through Goose; `make migrate` then applies increments. The baseline has no destructive down path. `make migrate-status`, `make migrate-create NAME=...`, and explicitly confirmed `make migrate-down CONFIRM_MIGRATE_DOWN=YES` support operations. Review and back up before rollback; rollback of 002 deletes operational metrics, not customer records.

Plant and batch SQL lives in `backend/queries`; `backend/sqlc.yaml` generates typed code into `backend/internal/platform/db`. Generated files were relocated without editing their contents. Newer features also use explicit pgx SQL in handlers/repositories, so sqlc does not cover every query. Foreign keys/checks reinforce application validation; a composite batch/plant foreign key prevents cross-nursery relationships. The modular refactor itself did not change schema; subsequent hardening increments are tracked separately.

## Customer authentication and tenancy

Passwords use bcrypt. Login creates an opaque random token; PostgreSQL stores its SHA-256 hash, CSRF token, and expiry. The cookie is `HttpOnly`, `SameSite=Lax`, and `Secure` in production. Sessions last 30 days unless revoked.

Middleware authenticates non-public routes and checks CSRF for mutations. Nuxt protection improves UX; Go remains authoritative. Email changes currently need no verification, and password reset/email verification do not exist.

A Nursery is the tenant. The principal is derived from session and membership, and handlers derive `nursery_id` from it. Queries scope IDs and relationships by nursery. The integration suite exercises representative cross-tenant plants, batches, sites, areas, commitments, support, forecast, history, and planner behavior; it is substantial coverage, not proof of every query.

## Subscriptions and calculations

Definitions and feature gates live in `internal/modules/app/subscription/capabilities.go`. PostgreSQL stores plan/status and optional expiring complimentary access. Go calculates usage for sites, members, plants, and active batches and enforces creation/features. Beta bypasses enforcement while leaving the plan definition unchanged.

Go services own historical yield, grow duration, availability, planner, and capacity. Ready batches contribute current quantity immediately; growing batches contribute expected quantity at `expected_ready_at`; completed/cancelled batches are excluded from availability. Completion stores history but does not prove sale/shipment, and no separate finished-stock ledger exists. See the unresolved lifecycle choice in `ROADMAP.md`. Commitments and drill-down call the shared availability rule. Reservations are deterministic by date/ID, keep negative cumulative net balances, and expose cumulative `shortage` separately from additive `uncovered_quantity`; row warnings use the latter. Dashboard/site forecasts are gross production; public availability preserves its total-active-production horizon and does not subtract reservations. Capacity uses current quantity × plant space units with inclusive occupancy dates.

Public, site, area and commitment projections now use `batch.ExpectedQuantity` and/or `forecast.AvailableQuantityAt`. Generated batch SQL still exposes its existing matching expected-quantity projection. Cross-surface HTTP tests cover ready/growing/completed/cancelled quantities and date boundaries. Combined site forecasts batch their reads; growing-area batch loading uses one query per site and propagates errors.

## Ops authentication

Ops is separate from customer auth. An administrator must already exist in `ops_admins`. Google/Apple OIDC supplies verified email and subject; persisted state/nonce records expire after ten minutes, and the callback binds only an allowlisted identity.

OIDC is followed by mandatory TOTP. TOTP secrets use AES-GCM with a key derived from `OPS_ENCRYPTION_KEY`. Recovery codes are one-time hashes. Verification creates a separate eight-hour Ops session with its own CSRF token. Ops actions write audit records. Controlled signed Google/Apple OIDC tests exercise actual discovery, JWKS verification, audience/expiry, state/nonce, verified-email, allowlist and subject checks. TOTP/recovery/session lifecycle tests use PostgreSQL. TOTP counters reject replay; administrator locking and pending-login consumption prevent concurrent session creation from one login. Live provider/device interoperability remains unverified.

## Email and support delivery

`internal/platform/email` supplies a development capture/log sender and a production SMTP sender supporting authentication, STARTTLS, implicit TLS, or development-only explicitly configured plaintext. Production config requires SMTP and encryption; credentials must be configured together and sender/reply-to addresses validated. A ten-second deadline bounds connection, TLS, authentication and message delivery. Context cancellation closes the connection. DATA-stage 5xx errors are permanent; a failed QUIT after DATA acceptance does not trigger resending. Controlled local TLS/STARTTLS SMTP tests cover auth, 4xx/5xx, invalid addresses, refusal and timeout. Live provider delivery/bounces remain unverified. SMTP 4xx and transport failures are retryable; SMTP 5xx recipient/configuration failures are permanent.

River v0.49.0 provides PostgreSQL-backed jobs. `platform/queue` implements the dispatch contract from `modules/support` and operations contract from `modules/ops/jobs`; it owns River calls and monitoring queries. Support records and notifications use `InsertTx`, so both commit or roll back together. Arguments contain identifiers and event/audience values instead of mail bodies. Session cleanup delegates to the separate customer/Ops auth modules within one transaction; complimentary expiry delegates to subscriptions, and analytics aggregation delegates to Ops analytics.

`cmd/worker` registers `send_support_email`, `send_notification`, `aggregate_analytics`, `cleanup_expired_sessions`, and `expire_complimentary_access` on `email` and `maintenance` queues. River leader election schedules hourly cleanup and daily aggregation. Its cleaner retains completed jobs for 7 days, cancelled jobs for 14 days, and discarded jobs for 30 days by default; environment durations override these values. Graceful shutdown uses a 30-second soft-stop window.

`notification_deliveries` suppresses delivery already recorded under a stable notification identity. A crash after SMTP accepts a message but before PostgreSQL records success can still duplicate mail on retry; SMTP does not guarantee exactly-once delivery. River remains authoritative for job state. `worker_heartbeats` exposes liveness, and `analytics_daily` retains daily counts beyond job history.

## Logging and monitoring

The API emits structured JSON to stdout and optional daily files in `LOG_DIR`. HTTP logs include method/path/status/size/duration. HTTP 5xx persistence uses a shared two-second deadline detached from request cancellation, carries an existing response request ID, and emits a generic structured fallback on database failure. Panic values are not logged. A PostgreSQL-lock test verifies the response survives persistence timeout. `system_errors`, `security_events`, `product_events`, and `ops_audit_log` provide first-party operational visibility surfaced in Ops. Hosted alerting, tracing, external analytics, and production log aggregation are not implemented.

## Ops jobs monitoring

`/ops/jobs` and `/ops/jobs/:id` use the existing Ops session, active allowlist, mandatory completed 2FA, and mutation CSRF checks. Jobs, Errors, and Health appear under System navigation; `/ops/health` presents the same worker telemetry. Customer sessions cannot authorize these APIs.

The administration contract and DTOs belong to `modules/ops/jobs`; PostgreSQL queries, River API calls, workers, scheduling, and retries remain in `platform/queue`. Monitoring does not maintain a second job state machine or change River-owned schema/indexes. It uses River's existing primary key, kind, state/queue/scheduled, and state/finalization indexes. Aggregate queries have an eight-second deadline; historical statistics accept only 24-hour, 7-day, or 30-day windows.

| Endpoint | Purpose |
|---|---|
| `GET /api/ops/jobs` | Current state counts plus newest-first, server-paginated job history; state, queue, kind, dates, and ID filters |
| `GET /api/ops/jobs/stats?period=24h\|7d\|30d` | Persisted worker outcomes, retry attempts, average attempt duration, failure rate and time buckets; created jobs remain a retained-row metric |
| `GET /api/ops/jobs/workers` | Instance heartbeats, active instance count, running jobs, oldest due backlog age, and queue counts |
| `GET /api/ops/jobs/{id}` | Sanitized arguments, last error, failed-attempt history, timestamps, and final-attempt duration |
| `POST /api/ops/jobs/{id}/retry` | Confirmed retry of discarded or cancelled jobs |
| `POST /api/ops/jobs/{id}/cancel` | Confirmed cancellation of available, pending, scheduled, or retryable jobs; running/terminal jobs are rejected |

Pending overview counts combine River `available` and `pending` (held) states; failed means `discarded`. Cancelled is separate from failed. Default history covers 30 days, explicit date windows are limited to 31 days, pages are capped at 100 rows, and ID lookup covers all retained history. No full-table job payload loading occurs.

Worker heartbeats are written every 30 seconds **after River starts**, keyed by the actual unique River client ID. Status is Healthy with a heartbeat at most 60 seconds old, Warning at 60–120 seconds, Offline after 120 seconds, and Unknown before an instance heartbeat is recorded. A due executable backlog older than five minutes also produces Warning. Held `pending` jobs are excluded from executable backlog. A reachable database alone never proves worker health. The old shared `river-worker` heartbeat cannot identify an instance and is ignored; deploy/restart the updated worker to enable instance health. Worker details show the latest 100 instances and 100 queues, while the active instance count is aggregated independently.

Retry/cancel locks the River job row for eligibility validation, invokes official `JobRetryTx`/`JobCancelTx`, and inserts the Ops audit record in the same transaction. Only River updates job state. Concurrent operator retries serialize; a second request sees the changed state and receives a conflict. Audit events `job_retried` and `job_cancelled` include administrator, job ID, previous state, and database timestamp. Audit failure rolls back the River action. Confirmation happens in the frontend; backend authorization and eligibility remain authoritative.

Historical processing metrics use application-owned `job_metrics_daily` and `job_metric_receipts`, not retained job state. River worker middleware inserts a receipt keyed by `(job_id, attempt, attempted_at)` and increments its UTC daily aggregate in one transaction. Repeated writes do not increase counters. Successful outcomes commit together with official `river.JobCompleteTx`; failed outcomes are persisted before returning the error to River. Later retries create new attempt receipts and never erase earlier failures. These tables have no foreign key to River jobs, so job cleanup cannot erase metrics.

Exact 24-hour/7-day/30-day windows combine full UTC days from aggregates with boundary-day receipts using disjoint predicates. Charts use the same receipts, retained for 35 days by session cleanup; daily counters persist. Completed means a recorded successful worker outcome; Failed means recorded failed attempts, including permanent worker cancellation; retries are recorded finished attempts numbered above one. Failure rate = failed / (completed + failed), and duration measures actual middleware execution time for these outcomes. Manual cancellation without execution does not contribute. Current discarded counts remain native River states in the overview/list.

Coverage starts with deployment of the instrumented worker. Nothing reconstructs deleted history. Abrupt process death before outcome recording, startup failures and unobserved attempts are not counted; these remain observable through River state/heartbeat rather than invented outcomes. A crash after a failed receipt commits but before River records failure can leave the receipt without a corresponding native error; it still represents the observed failed execution. Metrics persistence failure makes the attempt retryable, consistent with at-least-once execution. Created remains explicitly based on retained River rows, with incomplete older coverage. No backlog history snapshots exist.

The frontend polls every 20 seconds without overlapping refresh batches, pauses requests when hidden, and provides manual refresh. It includes loading, stale/API error, empty, no-failure, and no-match states. Unknown argument strings are redacted with an allowlist of safe notification fields; error text and River log attributes redact credentials, configured secret values, recognizable tokens, and URLs. Raw stack traces are not returned.

`platform/queue/monitoring_test.go` uses real PostgreSQL and official River test workers for outcomes, filtering, pagination, details, concurrent actions, audit rollback, and running-job protection. Bootstrap tests cover all monitoring routes, ordinary-customer denial, CSRF, active admins, and completed 2FA. `frontend/tests/ops-jobs.browser.mjs` checks browser interactions with an ephemeral post-2FA Ops fixture; its simulated jobs and action responses exist only in that browser and are never inserted as production data.

## Docker development

Compose defines PostgreSQL 17, Go API, River worker, and Nuxt. API and worker use official `rivermigrate` migrations; a PostgreSQL advisory lock serializes simultaneous migration startup. `make up` builds/starts the stack. PostgreSQL uses a named volume and logs may persist under `./logs`.

## Remaining architectural limitations

Several feature handlers still issue explicit SQL, including Ops read projections across customer tables. Modules share a PostgreSQL schema rather than enforcing ownership with separate schemas. Nursery creation and membership/session principal persistence still share the original customer auth repository. Subscription HTTP guards remain beside entitlement services. These are existing couplings, not newly duplicated implementations; further separation requires focused changes and integration tests.

`internal/bootstrap/integration_test.go` covers customer auth, tenant isolation, support scoping, and limits through the complete router. `ops_integration_test.go` covers protected Ops module routes, CSRF, separate session boundaries, and disabled admins. Route tests use a post-2FA fixture; `modules/ops/auth/security_test.go` additionally exercises controlled signed OIDC and real TOTP/recovery transitions. External Google/Apple interoperability remains a staging check.

# GrowForecast

GrowForecast is a multi-tenant nursery production-planning application. It connects plants and production batches to historical yield, future availability, production planning, customer commitments, and capacity across sites and growing areas.

## Local startup

Start the complete stack:

```bash
docker compose up -d --build
```

Open `http://localhost:3000`. The API listens on port `8080`, PostgreSQL on `5432`, and the River worker runs as a separate Compose service.

For separate processes:

```bash
docker compose up -d db
cd backend && go run ./cmd/api
cd backend && go run ./cmd/worker
cd frontend && npm install && npm run dev
```

Copy `.env.example` to `.env` for local overrides. Configuration covers the database, CORS and app URLs, HTTP timeouts, logging, Ops OIDC, `OPS_ENCRYPTION_KEY`, mail transport, and job retention. Development defaults to `MAIL_TRANSPORT=log`; production requires SMTP configuration. Job retention defaults are 168h completed, 336h cancelled, and 720h discarded.

## Database and migrations

The API and worker apply ordered Goose application migrations and separate official River migrations at startup. An existing unversioned database is deliberately refused until verified adoption. Back it up first, then run:

```bash
make migrate-baseline  # exact supported legacy schema only; mismatch aborts
make migrate
make migrate-status
```

Fresh databases need no baseline. Other commands:

```bash
make migrate-create NAME=describe_change
make migrate-down CONFIRM_MIGRATE_DOWN=YES  # explicit one-step rollback; back up first
```

Never edit an applied migration. The baseline cannot be rolled back destructively. Docker also includes `/growforecast-migrate`: use `docker compose run --rm backend /growforecast-migrate status|baseline|up` when Go is unavailable locally. River tables remain outside Goose.

After changing `backend/queries/*.sql`, regenerate sqlc output:

```bash
cd backend
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate
```

Reset local data only when intended:

```bash
make fresh CONFIRM_FRESH=YES
```

## Development seed

```bash
make seed
```

The seed refuses production mode and creates representative plants, batches, sites, growing areas, and this demo account:

```text
Email: demo@growforecast.local
Password: GrowForecastDemo123!
```

## Verification

```bash
make test
make typecheck
make build
```

Run PostgreSQL integration tests explicitly:

```bash
cd backend
# Create once: docker compose exec -T db createdb -U growforecast growforecast_hardening_test
TEST_DATABASE_URL='postgres://growforecast:growforecast@localhost:5432/growforecast_hardening_test?sslmode=disable' go test -count=1 ./...
```

Without explicit `TEST_DATABASE_URL`, database integration tests are skipped. Its database name must end in `_test`; tests never fall back to the application DSN. Migration compatibility tests create/drop temporary test databases and require a test role with CREATEDB permission. Never point these tests at development or production data.

## Ops bootstrap

After migrations, allowlist the first internal administrator:

```bash
make ops-admin EMAIL=admin@example.com PROVIDER=google NAME="Operations Admin"
```

Ops access is separate from customer authentication and requires configured Google or Apple OIDC plus TOTP.

Authorized administrators monitor background work at `/ops/jobs`. For worker troubleshooting:

```bash
docker compose logs -f worker
docker compose ps worker
```

System navigation contains Jobs, Errors, and Health. Jobs includes live River state counts, paginated/filterable history, failed jobs, sanitized details and retry history, and 24-hour/7-day/30-day statistics. Retry and cancellation require confirmation, backend Ops authorization/CSRF, valid state, and an atomic audit record. Running jobs cannot be cancelled from Ops.

`/ops/health` uses worker heartbeats, not database reachability. Rebuild/restart the worker after upgrading: each River client now records its own heartbeat after startup. Healthy means seen within 60 seconds; Warning means 60–120 seconds or an executable backlog over five minutes; Offline means over 120 seconds; Unknown means no identifiable instance heartbeat. Updates poll every 20 seconds while the tab is visible.

Current state counts use retained River rows (7 days completed, 14 cancelled, 30 discarded by default). Historical processing metrics use persistent daily counters plus 35-day idempotent attempt receipts. Failed attempts remain historical failures after retry; completed outcomes commit with River transactional completion. Exact rolling windows and charts survive job deletion. Coverage begins with instrumented workers, excludes abrupt death before outcome recording, and cannot reconstruct deleted history. Created counts alone remain retention-limited. There is no backlog history chart.

Monitoring APIs: `GET /api/ops/jobs`, `/api/ops/jobs/stats?period=24h`, `/api/ops/jobs/workers`, `/api/ops/jobs/{id}`, and `POST /api/ops/jobs/{id}/retry|cancel`. Date filters default to 30 days and permit windows up to 31 days; ID search covers all retained history.

Run backend integration coverage with `TEST_DATABASE_URL` as above, including `go test ./internal/platform/queue ./internal/bootstrap`. The browser check uses a temporary Ops test session and requires an explicitly named dedicated `_test` database in local Compose, a running API/Nuxt build configured for that same database, Chrome, and a Playwright Core installation outside application dependencies:

```bash
# Example isolated Nuxt build: PORT=3100 NUXT_API_BASE=http://localhost:8081/api node .output/server/index.mjs
TEST_DATABASE_NAME=growforecast_hardening_test PLAYWRIGHT_MODULE=/path/to/playwright-core/index.mjs OPS_TEST_BASE=http://localhost:3100 node frontend/tests/ops-jobs.browser.mjs
```

## Documentation

- [Product](docs/PRODUCT.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Pricing](docs/PRICING.md)
- [Roadmap](docs/ROADMAP.md)
- [Decisions](docs/DECISIONS.md)
- [Agent guide](AGENTS.md)

## Production SMTP

Set `APP_ENV=production`, `OPS_ENCRYPTION_KEY`, `MAIL_TRANSPORT=smtp`, `MAIL_FROM`, `SMTP_HOST`, `SMTP_PORT` (usually 587/465), and `SMTP_SECURITY=starttls|tls`. Configure `SMTP_USERNAME` and `SMTP_PASSWORD` together when authentication is required; `MAIL_FROM_NAME` and `SUPPORT_REPLY_TO` are optional. Credentials belong in the deployment environment. Production rejects log delivery and plaintext SMTP.

The complete SMTP operation has a ten-second deadline. Transport/4xx failures return to River's bounded retry policy; permanent 5xx failures cancel the job, visible under Cancelled and historical failed attempts in Ops. Successful DATA acceptance counts as delivery even if QUIT fails. Development log capture is not external delivery. A provider-accept/process-crash window can still duplicate mail; SMTP is not exactly-once.

Troubleshooting: check `/ops/jobs`, per-instance heartbeat, native job errors and worker logs. Missing older metrics before rollout are expected; an absent heartbeat is not proven database failure. A migration baseline mismatch requires manual schema review, not a forced version stamp. See [Architecture](docs/ARCHITECTURE.md) for metric semantics and [Roadmap](docs/ROADMAP.md) for the unresolved completed-stock decision.

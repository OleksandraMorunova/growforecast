# Roadmap and Verification Status

Statuses: **Completed and verified** means implementation exists and an applicable test passed; **Implemented but not fully verified** means important integration/external behavior lacks evidence; **Partially implemented** means the product area is incomplete; **Not implemented** means no usable implementation; **Planned** is approved future work.

This audit reflects repository state and checks run through the 2026-10-16 hardening iteration. A skipped database test is not verification.

| Feature | Status | Evidence and remaining work |
|---|---|---|
| Authentication | Completed and verified | bcrypt, register/login/logout, hashed sessions, CSRF, profile/password in `internal/modules/app/auth`, `modules/app/auth/handler.go`, `api/router_middleware.go`; database integration coverage. Email verification/reset absent. |
| Nursery workspaces | Completed and verified | Onboarding creates nursery, owner membership, Free Beta subscription, Main Site; integration-covered. |
| Tenant isolation | Completed and verified | Scoped repositories, composite FK, and cross-tenant assertions in `bootstrap/integration_test.go`; every new query still requires audit. |
| Plans and limits | Completed and verified | Central `internal/modules/app/subscription/capabilities.go`; unit and integration coverage for definitions and scoped usage. |
| Plants | Completed and verified | CRUD/images/API/UI; integration covers isolation and limits. |
| Batches | Completed and verified | CRUD, complete, cancel, placement, filters; domain and integration coverage. |
| Forecast | Completed and verified | `internal/modules/app/forecast/service.go`, API/dashboard, status/date unit tests, tenant integration. Remaining SQL projections need consistency monitoring. |
| Planner | Completed and verified | Historical/fallback Go service, API/UI, unit and tenant integration assertions. |
| Commitments | Implemented but not fully verified | CRUD, reservations, shortages, UI/gates in `modules/app/commitment/handler.go`; isolation test and shared-rule unit tests exist. Hardening adds deterministic allocation, negative net balances, cumulative/marginal shortage distinction, fulfillment and Free-plan denial tests. |
| CSV/XLSX | Completed and verified | Import/export route/UI and `modules/app/data/spreadsheet_test.go`. Production-sized and adversarial files need operational testing. |
| Public Availability | Implemented but not fully verified | Settings, slug route/page, gate exist; HTTP tests now cover publishing and total-active-production consistency. Disable/downgrade behavior and public SEO still need dedicated checks. |
| Sites | Completed and verified | CRUD, Main Site, limits, scoping, UI; integration covers ownership/limits. |
| Growing Areas | Completed and verified | CRUD, types, capacity/layout and scoped ownership; integration coverage. |
| Capacity Planning | Completed and verified | Backend model and UI use space units, inclusive dates, visible over-capacity; unit/integration boundary tests. |
| Ops Backoffice | Implemented but not fully verified | `/ops` dashboards/management and `/api/ops/*` exist; no comprehensive authorization/workflow browser suite. |
| Admin OAuth | Implemented but not fully verified | Google/Apple state, nonce, verified email, allowlist, subject binding in `modules/ops/auth/handler.go`; live providers unverified. |
| Admin 2FA | Implemented but not fully verified | Encrypted TOTP, setup/verify, recovery codes, separate sessions; controlled PostgreSQL lifecycle suite now covers setup, invalid/expired/replayed TOTP, recovery single use/regeneration and session expiry/logout/disable; external devices remain unverified. |
| Analytics | Partially implemented | Product events and Ops aggregates/retention exist; no external analytics or verified funnel instrumentation. |
| Background Jobs | Implemented but not fully verified | Existing River v0.49.0 infrastructure and worker remain. Transactional dispatch, cleanup, monitoring, concurrent retry/audit, running-job protection, and cancellation are integration-tested. Retention aging, multi-instance failover, and long-running shutdown scenarios still need staging verification. |
| Ops Jobs Monitoring | Completed and verified | `modules/ops/jobs`, `platform/queue/adapter.go`, `monitoring.go`, and `/ops/jobs` provide state overview, bounded pagination/filtering, details/history, atomic audited actions, per-instance heartbeat health, 24h/7d/30d statistics, lightweight charts, and visibility-aware polling. PostgreSQL tests, desktop/mobile browser checks, frontend typecheck/build, and Go vet pass. Historical processing metrics now persist independently of River rows; coverage starts with instrumented workers and excludes abrupt termination before recording. Created counts still use retained rows. No backlog snapshots exist. |
| Error Monitoring | Implemented but not fully verified | API/mail errors aggregate in `system_errors` with Ops resolve UI; a real PostgreSQL lock test verifies bounded API error persistence; alerting and broader fault injection remain absent. |
| Security Monitoring | Implemented but not fully verified | `security_events` and Ops review UI exist; event coverage and incident/alert workflow incomplete. |
| Support Tickets | Implemented but not fully verified | Tenant conversations, archive, Ops reply/status/assignment/audit and UI; isolation tested, full transitions/notifications not. |
| Email Notifications | Implemented but not fully verified | Support delivery is asynchronous through River with five bounded attempts, permanent SMTP error cancellation, stable delivery identities, and log/SMTP senders. Live SMTP delivery, bounces, and provider webhooks remain unverified/unimplemented. |
| SEO | Partially implemented | SSR landing/pricing/availability and application `noindex`; canonical/Open Graph coverage inconsistent and long-tail pages absent. |
| Production Deployment | Not implemented | Development Dockerfiles/Compose exist; no production infrastructure, pipeline, TLS/domain, backups, secrets platform, monitoring, or runbook. |
| Billing / Stripe | Planned | Prices/entitlements exist; checkout, Stripe, payments, invoices, webhooks, and automated lifecycle do not. |

## Modular backend refactor

The backend is organized into customer modules, Ops modules, shared support, platform infrastructure, and a composition root. All 53 route registrations are preserved. PostgreSQL integration tests cover customer auth, tenancy, limits, support scoping, and Ops session/CSRF boundaries after the move. No schema or product behavior changes are intended. Architectural coupling that remains is documented in `ARCHITECTURE.md`; live OIDC/TOTP verification is still outstanding.

## Known discrepancies and verification gaps

1. Go is authoritative for calculations, and commitments/drill-down use shared Go availability. The generated batch projection still expresses expected quantity in SQL. Public/site/area/commitment projections now use shared Go helpers; HTTP tests compare their documented horizons and status rules.
2. Production requires SMTP config, but live delivery has not been demonstrated. Development capture is not delivery, and SMTP cannot guarantee exactly-once delivery across a provider-accept/database-record crash window.
3. Ops OIDC/TOTP design lacks end-to-end evidence with external providers/devices.
4. SSR exists, but canonical and complete Open Graph metadata do not consistently meet the approved SEO standard.
5. Goose replaces cumulative execution with ordered history and explicit verified legacy baselining; baseline rollback deliberately refuses destruction.

## Verification priorities

1. Broader support transition coverage and public availability disable/downgrade tests; representative commitments, publishing and entitlement checks now pass.
2. Staging SMTP delivery/bounce and crash-window duplicate tests; controlled SMTP and native River temporary/permanent error tests now pass.
3. Real Google/Apple provider interoperability and independent security review; controlled OIDC/TOTP/recovery/CSRF/session tests now pass.
4. Resolve completed-stock and public-horizon product questions; existing cross-surface quantity tests now pass.
5. Production deployment, backup/restore, secrets, and monitoring definition and tests.

## Production hardening — 2026-10-16

Implemented with source-level and automated evidence:

- `migrations/runner.go`, `runner_test.go`, `cmd/migrate`: ordered Goose history, startup serialization, status/create/guarded-down commands; fresh, known baseline with preserved row, incompatible-schema rejection, repeated-up tests on separate temporary test databases.
- `migrations/002_job_metrics.sql`: daily aggregates and unique attempt receipts; `003_ops_totp_replay.sql`: consumed TOTP counter. River migrations remain official and integration-tested.
- `modules/ops/auth/security_test.go`: signed controlled Google/Apple discovery/JWKS/token flows, verified email, allowlist, state single use, nonce, subject binding, inactive admin, expiry/audience; real TOTP/recovery/session lifecycle. Mutation CSRF/customer denial remain covered in bootstrap tests. No live credentials required.
- `modules/app/commitment/service.go`: stable date/ID allocation, negative net balance, active-only reservations, zero-clamped presentation, cumulative and marginal shortages. Omitted update status preserves the existing status instead of causing a constraint error.
- `bootstrap/hardening_test.go`: dashboard/drill-down/site and public-total projections, lifecycle statuses, commitments/fulfillment and feature gate; existing suite covers tenant/capacity boundaries.
- `api/router_middleware_test.go`: real database lock proves two-second error-persistence deadline and response preservation; stdout fallback does not expose database error text or panic values.
- `platform/email/smtp_test.go`: real local TLS/STARTTLS SMTP, auth rejection, recipient rejection, DATA rejection, temporary errors, refusal, invalid address and total timeout. Production configuration rejects log transport/plaintext/incomplete credentials.
- `platform/queue/metrics_test.go`: actual River worker completion/failure, idempotent receipt replay, counters after official River job deletion. Ops historical counters/series use persisted outcomes; native current states/actions remain unchanged.
- Site/area projection formulas reuse Go helpers; combined forecasts and area batch loading avoid per-site/per-area query fan-out. Only the new receipt timestamp index is added, not speculative River indexes.

### Product decisions still required

**Batch completion and inventory:** currently `complete` records actual-ready output for weighted historical yield and removes the batch from forecast/public availability/capacity. There is no inventory ledger or shipment accounting; the operation does not prove plants were sold. Choose between (a) retaining this closed-production-record behavior with clearer workflow language, or (b) separating production completion from ready stock, transferring actual output into a minimal stock record and reducing it through an explicit shipment/adjustment operation. Option (b) changes the domain and needs approval; it is not implemented in this iteration.

**Public availability horizon:** current public quantities include all active planned production irrespective of expected-ready date. This behavior is preserved and documented; a date-specific available-to-promise public view would require a product decision. Dashboard/commitments/site quantities use explicit target dates. Dashboard remains gross availability, while commitments report reservations separately.

### Verification boundaries and residual work

- Real Google/Apple callback interoperability and SMTP provider delivery/bounces require staging. Automated checks use actual signed tokens/local SMTP, not live providers.
- Distributed River leader failover, retention aging under sustained load, hard-kill recovery and production-sized query plans require staging/load evidence. Default River leader election and periodic uniqueness are preserved.
- Persistent metrics count observed worker outcomes, not all possible crash/rescue failures; they cannot reconstruct history removed before deployment. Created-job history is still retention-limited. Receipt pruning depends on scheduled session cleanup remaining operational.
- Existing customer collection endpoints still return nursery-sized lists rather than general pagination. New Ops job list/stats remain bounded; no production-scale performance claim is made.
- Authentication attempt throttling/lockout and browser-origin binding for pre-session OAuth/2FA require a separate security review; this iteration does not claim comprehensive penetration-test coverage.

### Executed verification

- Uncached `TEST_DATABASE_URL=.../growforecast_hardening_test go test ./...` and `go vet ./...`; database tests run on the dedicated `_test` database, not skipped.
- `npm run typecheck` and `npm run build`.
- Ops Jobs browser regression against a separate API/Nuxt instance using the same dedicated test database: desktop/mobile, errors/loading/empty, filters/pagination, confirmation and hidden-tab polling.
- Docker builds and `docker compose up -d --build`; API health responds, all four services run and instance heartbeats/metrics persist.
- Explicit legacy development baseline after a restricted backup; before/after users/nurseries/plants/batches counts unchanged (89/89/39/22).
- `EXPLAIN (ANALYZE, BUFFERS)` on the small isolated dataset confirms daily PK range, receipt timestamp and existing commitment date index paths. This does not establish production-scale performance.
- Real River graceful-stop test waits for an in-flight worker; distributed failover/hard-kill behavior remains a staging limitation.

### Changed file inventory

- Migration/runtime tooling: `backend/migrations/{001_initial_schema.sql,002_job_metrics.sql,003_ops_totp_replay.sql,embed.go,runner.go,runner_test.go}`, `backend/cmd/migrate/main.go`, `backend/cmd/{api,worker}/main.go`, `backend/internal/platform/db/lifecycle.go`, `backend/{Dockerfile,go.mod,go.sum,sqlc.yaml}`, `Makefile`.
- HTTP/security/mail: `backend/internal/api/router_middleware{,_test}.go`, `backend/internal/modules/ops/auth/{handler.go,security_test.go}`, `backend/internal/platform/config/{config.go,config_test.go}`, `backend/internal/platform/email/{service.go,smtp_test.go}`.
- Calculations: `backend/internal/modules/app/commitment/{handler.go,service.go,service_test.go}`, `backend/internal/modules/app/availability/handler.go`, `backend/internal/modules/app/forecast/{service.go,transport/handler.go}`, `backend/internal/modules/app/site/{forecast.go,repository.go}`.
- Queue/testing: `backend/internal/platform/queue/{jobs.go,jobs_test.go,monitoring.go,monitoring_test.go,metrics.go,metrics_test.go,email_retry_test.go}`, `backend/internal/bootstrap/{integration_test.go,ops_integration_test.go,hardening_test.go}`.
- Frontend: `frontend/pages/{ops/jobs/index.vue,app/commitments/index.vue}`, `frontend/types/api.ts`, `frontend/tests/ops-jobs.browser.mjs`. Layout is preserved; metric semantics and row-shortage values are corrected.
- Documentation: `AGENTS.md`, `README.md`, `docs/{ARCHITECTURE,ROADMAP,DECISIONS,PRODUCT}.md`. Approved pricing is unchanged.

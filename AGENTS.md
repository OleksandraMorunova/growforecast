# GrowForecast Agent Guide

## Project overview

GrowForecast is a focused, multi-tenant production-planning SaaS for wholesale and production nurseries. It connects plants, production batches, historical outcomes, future availability, commitments, production space, and capacity planning. It must remain a nursery production tool rather than become a generic ERP.

Use the documentation set as follows:

- `docs/PRODUCT.md`: product behavior and user workflows.
- `docs/ARCHITECTURE.md`: implemented system design.
- `docs/PRICING.md`: approved plans and implementation comparison.
- `docs/ROADMAP.md`: implementation and verification status.
- `docs/DECISIONS.md`: approved product and architecture decisions.

## Technology and architecture

- Backend: Go, `net/http`, PostgreSQL, pgx, JSON REST, sqlc, Goose versioned SQL migrations; River-owned migrations remain managed by River.
- Frontend: Nuxt, Vue, TypeScript, Tailwind CSS, Nuxt UI.
- Local runtime: Docker Compose for PostgreSQL or the complete stack.

```text
Browser → Nuxt SSR → Go JSON API → PostgreSQL
                              ↑
                     River worker process
```

Nuxt owns routing, SSR/SSG, UI, forms, API interaction, SEO metadata, and presentation. Go owns authorization, validation, calculations, entitlements, persistence, and API responses. PostgreSQL is the durable source of tenant and operational data.

Business calculations must not be duplicated in Vue components or composables. Forecasting, historical yield, planner, commitment availability, and capacity rules belong in independently testable Go code. Handlers should parse and validate requests, call domain/repository code, and serialize responses. Repositories should query scoped data and map it to domain types.

Prefer explicit code and the Go standard library where practical. Small dependencies are acceptable when they reduce complexity. Do not add interfaces, factories, service layers, generic CRUD abstractions, frameworks, or dependency-injection machinery without a concrete need. Keep frontend API access centralized. Do not add Pinia without demonstrated shared-state needs.

Organize the backend as a modular monolith:

- `internal/modules/app/`: customer auth, nursery/team, plants, batches, forecast/history/planner, sites, commitments, subscriptions, data exchange, and public availability.
- `internal/modules/ops/`: internal auth, dashboard, analytics, customers, monitoring, security, audit, and jobs.
- `internal/modules/support/`: shared support notifications and dispatch/recipient contracts; `transport/` contains customer and Ops ticket endpoints.
- `internal/platform/`: PostgreSQL/sqlc, config, email, River queue adapters, logging, HTTP helpers, and telemetry writers.
- `internal/api/`: global route registration and middleware only.
- `internal/bootstrap/`: explicit dependency construction and integration tests.

Keep domain packages independent of HTTP adapters. Where a domain dependency would create a cycle, put its HTTP handlers in a `transport` subpackage. Customer modules must not import Ops, the global API, or River. Ops reuses customer services for plan changes and account suspension. Do not duplicate models or repositories. Cross-module read projections remain explicit; new mutations go through the owning module.

Use narrow contracts at infrastructure boundaries. Support owns its transaction dispatch contract, and Ops jobs owns its operations contract. `platform/queue` implements these ports; River types and River-owned table access stay there. Workers delegate business operations to their modules. Do not create parallel queue states or modify River-owned tables directly.

Public pages must use Nuxt SSR/SSG. Private `/app/**` and internal `/ops/**` pages must remain non-indexable.

## Tenancy, authorization, and entitlements

A Nursery is the tenant boundary. Backend code derives the current nursery from the authenticated session. Browser-supplied IDs never establish ownership. Every customer-owned query and mutation must enforce nursery scope, including joins and related-resource validation.

Customer and Ops sessions are separate. Customer authentication uses opaque hashed session tokens, bcrypt passwords, production-secure cookies, and CSRF validation for mutations. Ops requires an active allowlist entry, verified Google or Apple OIDC identity, and TOTP or a one-time hashed recovery code. Protected `/api/ops/*` endpoints enforce Ops authorization in Go; the public Ops authentication endpoints validate the OIDC and 2FA flow before creating that session.

Subscription features and limits are backend-authoritative. Definitions live in `backend/internal/modules/app/subscription`; frontend checks are presentation only. Beta is a temporary enforcement override and must not mutate plan definitions.

The production-space hierarchy is `Nursery → Site → Growing Area → Production Batch`. Sites are physical locations and count toward plan limits. Growing Areas are unlimited subdivisions. Plant `space_units` defines per-unit capacity. Growing and ready batches are active and occupy capacity; completed and cancelled batches do not. Completed history is retained, and downgrades never delete customer data.

## Coding and security conventions

- Use parameterized SQL only. Change `backend/queries/*.sql`, regenerate sqlc output, and never hand-edit generated files.
- Use Nuxt conventions, Composition API, and `<script setup lang="ts">`.
- Do not scatter API base URLs or backend-owned formulas through frontend code.
- Return consistent JSON errors without SQL, stack traces, internal paths, credentials, or implementation details.
- Provide understandable loading, empty, and error states.
- Keep the UI data-focused: tables, quantities, dates, statuses, warnings, and clear actions.
- Validate inputs in Go and enforce appropriate database constraints.
- Preserve request limits/timeouts, safe JSON handling, explicit CORS, CSRF, and secure production cookies.
- Store secrets in environment variables. Never commit `.env`, credentials, OAuth/SMTP secrets, tokens, TOTP secrets, or recovery codes.
- Never place passwords, tokens, credentials, TOTP secrets, sensitive request bodies, or mail contents in product events, security events, system errors, or audit metadata.
- Append-log sensitive Ops actions and preserve tenant isolation in all new relationships and bulk operations.

## Development workflow

Before every task:

1. Read `AGENTS.md`.
2. Read relevant documentation in `docs/`.
3. Check `docs/ROADMAP.md`.
4. Check `docs/DECISIONS.md`.
5. Inspect the existing implementation before changing it.

Common commands:

```bash
make up
make migrate
make seed
make test
make typecheck
make build
docker compose logs -f worker
```

`make fresh CONFIRM_FRESH=YES` destroys non-production local data. API/worker startup applies pending Goose migrations only to fresh or already versioned databases. Never edit an applied migration. Existing unversioned databases require a backup and explicit `make migrate-baseline`; catalog mismatch must fail. Down migrations require explicit confirmation. Regenerate sqlc after query changes:

```bash
cd backend
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate
```

After a task:

1. Run relevant tests.
2. Update `docs/ROADMAP.md`.
3. Update affected documentation.
4. Record significant approved decisions in `docs/DECISIONS.md`.
5. Report incomplete requirements.

Never mark functionality verified without running an appropriate test. File or route presence proves implementation, not correctness. Database integration tests require `TEST_DATABASE_URL`; a skip is not a pass. External OIDC and SMTP flows require integration or staging evidence.

Minimum routine checks:

```bash
cd backend && go test ./...
cd frontend && npm run typecheck
cd frontend && npm run build
```

Prioritize authorization and business tests: tenant isolation, entitlement boundaries, validation, historical yield, forecast dates/statuses, planner fallbacks, commitments, capacity, and lifecycle actions. Avoid tests of trivial getters or framework behavior.

## Documentation and AI-agent rules

- Separate current behavior, approved decisions, and planned work.
- Preserve approved decisions when implementation differs; record the discrepancy in `ROADMAP.md`.
- Reference source files when assigning status.
- Do not claim deployment, delivery, billing, analytics, or security behavior without evidence.
- Keep README operational; use the dedicated docs for product, architecture, pricing, roadmap, and decisions.
- Follow the user’s scope, inspect before editing, preserve unrelated work, and avoid adjacent features.
- Never silently resolve a product-policy discrepancy by changing code or documentation; surface it for a product decision.

## Production hardening safeguards

- Integration tests require an explicit `TEST_DATABASE_URL` whose database name ends in `_test`. Never fall back to `DATABASE_URL` or run destructive fixtures against development/customer data.
- Ops TOTP counters, recovery-code use, pending-login consumption, and session creation are transactional. Preserve replay rejection and subject binding when editing authentication.
- HTTP error persistence shares a two-second timeout; structured fallback must work without PostgreSQL. SMTP uses a ten-second whole-delivery deadline, verified TLS in production, and classified provider errors.
- `completed` currently removes a batch from availability/capacity and records production history. There is no separate finished-stock ledger. Do not equate completion with sale/shipment; see the unresolved lifecycle decision in `docs/ROADMAP.md`.
- Commitment allocation is ordered by required date then ID. Preserve negative net availability; cumulative shortage is not additive across rows. Use `uncovered_quantity` for additive per-commitment shortages.
- Persistent River metrics measure recorded worker outcomes, not current queue states. Keep receipt insertion and aggregate increments atomic/idempotent and successful completion transactional through River's official API. Never reconstruct deleted history or claim crash-complete metrics coverage.

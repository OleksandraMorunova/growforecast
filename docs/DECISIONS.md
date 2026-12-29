# Approved Decisions

Implementation status belongs in `ROADMAP.md`; this file records supported or explicitly approved decisions.

## Product and responsibilities

- GrowForecast is a focused nursery production-planning SaaS, not a generic ERP.
- Future availability is the primary operational view; avoid decorative metrics and unrelated modules.
- Free is permanent. Beta is a temporary override, not a different plan.
- Nuxt owns UI, routing, SSR/SSG, metadata, forms, API interaction, and presentation.
- Go owns authorization, validation, business calculations, entitlements, persistence, and API responses.
- PostgreSQL is the durable database. Backend authorization and validation are authoritative.
- Business calculations must not be duplicated in frontend code.

## Tenancy and data

- A Nursery is the tenant boundary; every nursery’s data must be isolated.
- Browser-supplied IDs never establish ownership.
- Downgrades and plan changes never automatically delete customer data.
- Completed production history is retained without a time limit.

## Production space

- The hierarchy is `Nursery → Site → Growing Area → Production Batch`.
- Sites are separate physical locations and count toward plan limits.
- Growing Areas are unlimited subdivisions and never count as Sites.
- `current_quantity × space_units` is active capacity use.
- Growing/ready batches occupy capacity; completed/cancelled batches do not.
- Occupancy includes start through expected-ready date, inclusive; over-capacity stays visible.

## Plans and access

- Static definitions and limits live in the backend entitlement package; subscription state lives in PostgreSQL.
- Go enforces limits. Only growing/ready batches count as active.
- Beta may bypass enforcement without changing Free entitlements.
- No forecast, storage, paid-history, or usage-based quotas are approved.
- Entitlements do not imply Stripe, invoices, or payment forms.

## Ops and support

- Customer and Ops authentication use separate sessions and cookies.
- `/ops` is internal and absent from customer/public navigation.
- Ops requires an allowlisted, verified Google/Apple identity plus TOTP or one-time recovery code. There is no Ops password login or public registration.
- Sensitive Ops changes are append-logged.
- Support uses tenant-scoped persistent conversations.
- Customer replies reopen `waiting_for_customer`/`resolved` tickets as `in_progress`; closed tickets reject replies.
- Development mail is capture-only. Production uses configured SMTP; failures must be observable without duplicating persisted conversations.
- Background work uses official River with the existing PostgreSQL database. API code depends on narrow job dispatch and operations contracts; River details remain in `internal/platform/queue`.
- Support notifications are transactionally enqueued with support records. A separate worker owns execution, while River owns lifecycle state, retries, scheduling, leader election, and retention.

## Security and engineering

- Use parameterized SQL, backend validation, environment secrets, request limits/timeouts, explicit CORS, CSRF, and safe cookies.
- Do not put passwords, tokens, credentials, TOTP secrets, recovery codes, or sensitive bodies in telemetry/audit metadata.
- Public availability may expose sellable quantities, never internal batch details.
- Prefer simple explicit code over speculative abstractions.
- Public acquisition pages use Nuxt SSR/SSG; private application and Ops pages remain non-indexable.
- “Verified” requires an applicable successful test; file presence proves only implementation.

## Modular monolith boundaries

- Customer features live in `internal/modules/app`, internal administration in `internal/modules/ops`, and shared ticket notification logic in `internal/modules/support`.
- `internal/platform` owns infrastructure adapters; `internal/api` owns global HTTP routing/middleware, and `internal/bootstrap` owns composition.
- Ops reuses customer services; model and repository ownership is not duplicated. Infrastructure-specific adapters implement narrow contracts owned by their consumers.
- Transport subpackages prevent HTTP dependencies from forming cycles between domain modules.

## Jobs operations

- Ops administers River's native lifecycle; queue execution remains in `platform/queue`.
- Manual retry/cancel validates a locked job and commits the official River transaction API action together with its audit record. Running jobs cannot be cancelled through Ops.
- Worker health is based on identifiable worker heartbeats, and job statistics describe retained records rather than invented lifetime metrics. No backlog trend is shown without historical snapshots.

## Production hardening implementation decisions

- Goose owns ordered application migrations; River continues to own its migrations. Existing unversioned schemas require explicit verified baseline adoption, never an automatic version stamp.
- Successful River execution and its durable metric receipt commit using River transactional completion. Historical failed-attempt counters remain after later successful retries. Current queue states remain River-authoritative.
- Operational receipt retention is 35 days, with compact daily counters retained separately. These records never contain job arguments or customer message bodies.
- Existing batch completion behavior is preserved pending a product decision about finished inventory. No decision that completed means sold/shipped or transferable stock has been approved.

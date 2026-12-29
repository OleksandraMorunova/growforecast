# Pricing and Entitlements

## Approved plans

| Plan | Monthly price | Sites | Users | Plants | Active batches |
|---|---:|---:|---:|---:|---:|
| Free | $0 | 1 | 1 | 20 | 10 |
| Grower | $19 | 1 | 2 | 500 | 250 |
| Pro | $29 | 3 | 5 | 2,000 | 750 |
| Business | $49 | 10 | 15 | 10,000 | 2,500 |

Free is permanent, not a trial. Grower is the primary recommended paid plan.

## Resource rules

- Sites are separate physical locations and count toward limits.
- Growing Areas are unlimited subdivisions on every plan.
- Only `growing` and `ready` batches count as active.
- Completed/cancelled batches do not count; completed history is retained indefinitely.
- Downgrades never delete users, sites, areas, plants, batches, commitments, or history.
- Over-limit nurseries keep read access but cannot create more of that resource until within limit or upgraded.
- There are no forecast, storage, paid-history, or usage-based quotas.

## Feature entitlements

| Feature | Free | Grower | Pro | Business |
|---|:---:|:---:|:---:|:---:|
| Forecast, planner, history, drill-down | ✓ | ✓ | ✓ | ✓ |
| Commitments and shortage warnings |  | ✓ | ✓ | ✓ |
| CSV/XLSX import/export |  | ✓ | ✓ | ✓ |
| Public availability |  | ✓ | ✓ | ✓ |
| Multiple sites, site/combined forecast |  |  | ✓ | ✓ |
| Site comparison |  |  |  | ✓ |

Growing Areas and completed history are unlimited independently of feature gates.

## Beta, complimentary access, and downgrades

`subscription.status = beta` temporarily bypasses feature and creation enforcement without changing the underlying plan. Ending beta restores that plan’s rules. Ops may grant an expiring complimentary plan while retaining the stored base plan.

Limits are enforced by Go. Frontend checks are presentation only. Plan changes never automatically delete data.

## Comparison with implementation

The approved price and limit table exactly matches `backend/internal/modules/app/subscription/capabilities.go`. Its usage query counts only growing/ready batches, and it calculates tenant-scoped sites, users, plants, and active batches. No numeric pricing discrepancy was found during the 2026-10-15 audit.

Implementation boundaries are recorded rather than treated as pricing changes:

- Stripe, checkout, invoices, payments, webhooks, and automated plan transitions are absent.
- The pricing page links to registration; it does not purchase a plan.
- Beta permits a Free Beta nursery to use implemented features outside final Free entitlements.

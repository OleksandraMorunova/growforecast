# GrowForecast Product

## Purpose and customers

GrowForecast is focused production-planning software for small and medium wholesale nurseries, plant growers, and nursery production teams. It turns batch records into a view of what is growing, what is ready, what should become sellable, how much to start, and whether production space is available.

It addresses fragmented production records, uncertain yield, unclear future availability, intuition-based production starts, customer promises without a shared forecast, and limited visibility into physical capacity. It is not intended to become an ERP, accounting, payroll, POS, ecommerce, purchasing, shipping, or agronomy-management suite.

## Core workflow

1. A user registers and creates a nursery workspace.
2. The nursery defines plants/products with variety, container size, default grow time, and space units.
3. Production batches record quantities, yield, dates, status, and optional placement in a growing area.
4. Completed batches provide outcomes for historical yield and grow-time calculations.
5. Active batches feed future availability and site forecasts.
6. The planner works backward from a sellable target and required date.
7. Commitments reserve future quantities and expose shortages.
8. Sites and growing areas describe physical space; active batches drive capacity use.
9. A nursery can publish simplified availability without production details.
10. Customers and internal Ops staff communicate through persistent tickets.

## Implemented functionality

### Plants

Plants are tenant-scoped definitions with create, list, view, update, delete, and image operations. A plant stores name, variety, container size, default grow days, and `space_units`. Lists expose historical yield, average grow time, and active-batch count when available.

### Production batches

Batches record started/current quantities, expected yield, start and expected-ready dates, status, notes, optional growing-area placement, and layout. States are `growing`, `ready`, `completed`, and `cancelled`. Completing records actual ready quantity/date. Only growing and ready batches are active. Completing currently removes a batch from availability and capacity while retaining its historical result. There is no separate finished-stock or shipment ledger; whether production completion should transfer ready inventory remains a product decision in `ROADMAP.md`.

### Historical yield

Completed batches supply actual quantities and dates. Go calculates weighted historical yield and average grow duration for plant views and planner decisions. Completed records have no product-defined retention limit.

### Future availability

The dashboard forecasts sellable quantity for Now, +2, +4, +8, and +12 weeks. Ready batches are available immediately; growing batches contribute expected quantity on and after `expected_ready_at`; completed and cancelled batches are excluded. Go owns the calculation.

### Production planner

The planner accepts plant, desired sellable quantity, required date, and optional yield estimate. It returns required starting quantity and recommended start date, identifying sources as historical, plant default, or user estimate.

### Customer commitments

Commitments store customer, plant, quantity, required date, notes, and status. CRUD/status behavior, future reservation calculations, availability, and shortage values are implemented and plan-gated. Active reservations allocate by required date then stable ID. `gross_expected` is production at that date; `committed` is the active cumulative allocation through that row; `net_available = gross_expected - committed` stays negative when short; available-to-promise is `max(0, net_available)` and cumulative shortage is `max(0, -net_available)`. `uncovered_quantity` is the marginal unmet portion of that specific commitment and is used for row warnings without counting earlier shortages again. Fulfilled/cancelled rows do not reserve stock. See `ROADMAP.md` for verification boundaries.

### Sites, Growing Areas, and capacity

A Nursery contains Sites; a Site contains unlimited Growing Areas; a batch may be assigned to an area. Sites are separate physical locations. Areas represent greenhouses, fields, propagation houses, shade houses, benches, or another subdivision.

Capacity uses generic nursery-defined units. `current_quantity × plant.space_units` is occupied capacity. Growing and ready batches occupy capacity; completed/cancelled do not. Future occupancy includes `started_at` through `expected_ready_at`, inclusive. Negative available capacity and occupancy above 100% remain visible. Site summaries, area details, placement layouts, site forecasts, combined forecasts, and plan-gated comparison are present.

### Public availability

Eligible plans can enable a slug-based page showing plant names and total active planned production without batch details. This preserved view includes future growing batches regardless of ready date and does not subtract commitments; it is not a date-specific available-to-promise value. It is implemented, while end-to-end and SEO verification remain incomplete.

### Import/export and team access

Eligible plans can import/export plant and batch data as CSV/XLSX. An owner can attach an existing GrowForecast account as a member, subject to plan limits, and remove members. A user currently belongs to one nursery. Team permissions are simple: team management is owner-only; most nursery operations are shared.

### Support tickets

Customers create tenant-scoped tickets with chronological messages. Replies to `waiting_for_customer` or `resolved` move a ticket to `in_progress`; closed tickets reject customer replies. Ops can inspect, assign, reply, and change status. Resolved/closed tickets leave the default list after one month.

Development mail uses explicit log capture. SMTP exists for configured environments; failures become operational errors without rolling back ticket data. Live delivery is not yet verified.

## Internal operations

The separate `/ops` application covers nurseries, users, plans, complimentary access, suspensions, support, errors, security events, audit events, and Ops administrators. Access uses an allowlisted Google or Apple OIDC identity followed by mandatory TOTP or a one-time recovery code.

## Planned or incomplete areas

- Production deployment infrastructure and runbooks.
- Stripe checkout, invoices, payments, and automated billing lifecycle.
- Long-tail SEO pages/tools beyond landing, pricing, and availability.
- External analytics; current events and Ops aggregates are first-party telemetry.
- End-to-end verification of external OIDC and SMTP.
- Email verification and password-reset workflows.

Detailed evidence is maintained in `ROADMAP.md`.

# Search, analytics and exports

## Filters
`plate` exact or authorized prefix; `address` city/street; `creator_id` internal UUID; `status`, `review_status`; date interval; evidence completeness; `has_wide_photo`, `has_plate_photo`; `sort`, `direction`, `cursor`, `limit`.

## Implementation
- Server-side query builder with allowlisted predicates and sort keys, prepared statements; search scope injected before all other filters.
- Stable order by requested field + ID. Never rely on client-side sorting of only one page.
- Index and EXPLAIN for common filters; privacy-sensitive searches logged and rate-limited.
- Aggregations restricted to authorized scope; suppress tiny regional buckets and round maps to coarse areas.
- Creator search only for staff supporting cases. No public plate/creator index.

## CSV
Only permissioned export, explicit purpose and audit. CSV quoting plus prevention of formula injection (`=`, `+`, `-`, `@`, tab, CR/LF at leading input). Row cap and expiry. Default export excludes personal contact, evidence object key, exact coordinates. Admin has a separate raw export right, not implied by dashboard permission.

## Example sort mapping
`created_at` → `cases.created_at`, `plate` → `cases.plate_normalized`, `address` → `cases.address_normalized`, `creator` → `users.display_name`, `status` → `cases.status`. Reject unknown keys with 400.

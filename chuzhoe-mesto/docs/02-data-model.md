# Data model

Authoritative draft in `db/schema.sql`. IDs are UUID; timestamps UTC, `timestamptz`. Plate stored as user-reported value, not verified fact. Vehicle plates are identifying data in context; strict protection.

## Entities
- users: identity and credentials, disabled state; contact data shown only to authorized roles.
- roles/role_assignments: RBAC and optional organization/geographical scope (scoping must be enforced in queries, never merely frontend).
- cases: owner, immutable report type (`parking` or `accessible_parking`), plate_raw / plate_normalized, narrative, geo, address, status, capture time, submission status.
- evidence: private object key, content hash, photo category (`plate`, `vehicle_rear` or `wide`), MIME, upload timestamp.
- case_events: domain history and user-visible timeline.
- audit_events: append-only administrative access history (actor, action, target, reason, time, request_id); do not log raw contents.
- export_jobs: permissioned, expiring file, filter hash, generated_by, reason, audit event.

## Search semantics
- Plate normalize uppercase, remove spaces/hyphens only for exact matching; preserve `plate_raw`. Do NOT aggressively transliterate scripts unless specified and tested.
- Fuzzy plate match off by default (false matches and privacy risk). Admin may search exact or prefix with minimum character length, throttled.
- Address search by normalized locality/street, fulltext where justified; sort by created, location, user, status.
- Creator search restricted to authorized staff, prefer internal ID; name/email searches logged and access-controlled.
- Duplicate hints: separate deterministic heuristic (plate + time window + distance) — hint only, never conclusive.

## Index and retention guidance
`cases(plate_normalized)`, `(creator_id, created_at DESC)`, `(status, created_at DESC)`, `(locality, created_at DESC)`; GIN `to_tsvector` only if tested. Delete/disassociate photos and person data per configured retention policy and legal review; do not assume a particular mandatory period. Avoid cascade deleting audit history without retention decisions.

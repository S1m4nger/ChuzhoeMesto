# Architecture

**Modular monolith**, no distributed event buses in MVP.

```mermaid
flowchart LR
  U[Reporter browser] --> UI[Vue 3 SPA]
  A[Admin browser] --> UI
  UI --> API[Go HTTP API]
  API --> AUTH[Auth / sessions / RBAC]
  API --> C[Case domain]
  API --> R[Review / search / stats]
  API --> X[Export / complaint drafts]
  C --> PG[(PostgreSQL)]
  R --> PG
  AUTH --> PG
  C --> S3[(Private S3/MinIO)]
  X --> S3
  API --> GEO[Optional external geocoder]
  API --> AUDIT[(Audit events in PG)]
```

## Modules
- `identity`: users, email verification, session revocation, roles, assigned scopes.
- `cases`: immutable case identifier, revisions, evidence metadata, sanitized plate, location, notes, draft workflow.
- `evidence`: presigned uploads only within authenticated case, MIME + magic bytes check, file limits, private originals, hash, derivative preview.
- `complaint`: templating + export package, no official submission automation.
- `admin`: scoped access, index-backed search, sortable table, aggregates, exports.
- `audit`: append-only record of sensitive access, change, export, role assignment.
- `notifications` (P1): reminders to finish/send and manual status updates.

## Suggested repository layout
```text
backend/cmd/api
backend/internal/{identity,cases,evidence,complaint,admin,audit,platform}
backend/migrations
frontend/src/{app,features/reporter,features/admin,shared}
contracts/openapi.yaml
db/schema.sql
tests/{api,e2e,security}
docs/
```

## Main flows
### Report
Login -> capture images -> manual plate -> geolocation permission/manual address -> review -> generate draft -> export -> link to official submission -> user marks submitted.
### Admin
Login + role + scope -> list(query, filters, sort, page) -> permission check in SQL -> detail (audited) -> review flag/status -> export if specifically authorized (audited with reason).

## Scalability
Indexes on normalised plate, created_at, status, creator_id, locality; cursor pagination preferred for high cardinality; analytical aggregates on precomputed daily rollups later; evidence stored outside PG; no blob data in SQL. Don't optimize early. Use Go contexts, timeouts, bounded upload sizes, and explicit error codes.

## Security boundaries
Frontend is untrusted. Every record read/write/search enforced by backend with object- and scope-level permissions. Photos are not public. Geocoder input leaks location to provider: show disclosure and allow manual address.

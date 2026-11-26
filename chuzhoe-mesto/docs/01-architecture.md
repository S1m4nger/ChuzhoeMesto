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

## Backend modules

| Package | Responsibility |
|---|---|
| `internal/app` | Configuration, dependency wiring, shared request middleware and health endpoints |
| `internal/identity` | Accounts, credentials and sessions. `http/` handles session cookies and auth routes. `postgres/` handles persistence and initial admin provisioning |
| `internal/cases` | Draft validation, plate normalization, revisions and status rules. `http/` handles draft and history routes. `postgres/` reads and changes owned cases |
| `internal/evidence` | Photo categories and limits, private storage port and preview processing. `http/` handles uploads, previews and deletions. `postgres/` handles metadata and retention |
| `internal/complaint` | Package requirements, report templates and ZIP generation. `http/` handles review, finalization, download and status routes. `postgres/` selects available photos |
| `internal/reporting` | Statistics and search rules. `http/` handles the admin routes. `postgres/` checks scope, reads cases and users, and records access in one transaction |
| `internal/audit` | Records reporter case access and changes inside the same transaction |
| `internal/platform` | Shared HTTP primitives, S3/MinIO adapter and common text validation |

Flows use a shared PostgreSQL database and private object storage. The case
transaction covers related case, evidence and audit changes.

## Frontend modules

| Directory under `frontend/src` | Responsibility |
|---|---|
| `features/auth` | Login and registration form, shared session types |
| `features/admin` | Admin entry point, statistics and search |
| `features/reporter` | Reporter entry point and shared reporter types |
| `features/reporter/draft` | Draft fields, case history and presentation |
| `features/reporter/evidence` | Photo selection, uploads and previews |
| `features/reporter/camera` | Guided capture and frame detection |
| `features/reporter/plate` | Browser-local OCR and plate formatting |
| `features/reporter/submission` | Complaint review, download and status UI |
| `shared` | HTTP client and global styles |

`main.ts` selects the reporter or admin entry point. Both use the same session API.

## Main flows
### Report
Login -> capture images -> manual plate -> geolocation permission/manual address -> review -> generate draft -> export -> link to official submission -> user marks submitted.
### Admin
Login -> role and scope check -> date, address and radius filters with access purpose -> aggregate snapshot and audit -> dashboard.

## Scalability
Indexes on normalised plate, created_at, status, creator_id, locality; cursor pagination preferred for high cardinality; analytical aggregates on precomputed daily rollups later; evidence stored outside PG; no blob data in SQL. Don't optimize early. Use Go contexts, timeouts, bounded upload sizes, and explicit error codes.

## Security boundaries
Frontend is untrusted. Every record read/write/search enforced by backend with object- and scope-level permissions. Photos are not public. Geocoder input leaks location to provider: show disclosure and allow manual address.

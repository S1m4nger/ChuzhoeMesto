# Operations

## Dev
Postgres + MinIO in compose; app and frontend built by Codex in Wave 1. Keep endpoints bound to localhost in development. Never expose demo credentials.

## Deployment
Reverse proxy with TLS, HTTP security headers, strict CORS and correct trusted-proxy setup; dedicated DB user and private object storage; backups and recovery drill; CSRF, session secrets and admin MFA. Persist audit logs outside disposable dev volumes. No debug routes.

## Observability
Metrics: requests count/latency/status, upload failures, successful draft packages, errors, admin export counts and RBAC denials. Logs structured, request IDs, redact plate/name/email/coordinates; audit events separate with actor and target IDs.

## Health
`/healthz` liveness; `/readyz` depends on DB and storage. Background jobs bounded and idempotent; exports expire automatically. migrations on deployment controlled, not auto-run from every replica.

## Risks
Third-party reverse geocoding licensing/quotas; mobile geolocation HTTPS requirement; photo permissions, large uploads and offline connectivity; uncertainty of official МВД destination path. Manual fallbacks required.

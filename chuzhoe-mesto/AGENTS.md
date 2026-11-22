# Instructions for Codex — ЧужоеМесто

Read README.md and docs/00-scope.md through docs/14-import-export.md before architectural changes. Reply to the user in Russian; code and identifiers in English. Prefer concrete working vertical slices to stubs. Plate is entered manually by the reporter and can be edited before confirmation. OCR/AI may assist with image quality, plate text extraction, or sign visibility only after user confirmation; it must not infer guilt, establish that the plate is genuine, or replace human review. Never label a case as proven violation; use "сообщение о предполагаемом нарушении". For photo or plate AI, prefer local/self-hosted processing; do not send personal data or evidence to an unapproved third-party provider.

## Boundaries
- Implement privacy-first private case management, not a public plate-tracking registry. No public search by plate, person, address or evidence; no unauthenticated bulk API.
- Authentication required before saving or submitting a case. Reporter accesses only own cases. Admin permission is role + scope + justification; all access to private records and exports is audited.
- Do not bypass ESIA or pretend to file an official МВД complaint automatically. Generate downloadable package and open verified official portal.
- MAX integration may launch the Mini App and deliver package instructions after the user requests it; never represent a bot message as official receipt or silently submit on the user's behalf.
- Evidence is private; serve via short-lived signed URLs or authenticated proxy. Strip unnecessary EXIF from derivative previews; retain original securely with access controls and integrity metadata. No exact GPS in public metrics.
- Limit uploads, retention and exports; rate-limit searches; redact sensitive columns in logs and analytics. Avoid real personal data in fixtures.
- Validate input server-side; use prepared SQL, CSRF-safe session design, Argon2id password hashing, secure cookies, RBAC, non-leaky error messages.

## Workflow
1. Investigate docs and existing code. Produce minimal plan. 2. Delegate independent modules (backend/frontend/admin/security/tests) using roles in .codex/agents; avoid editing same files in parallel. 3. Implement vertical slice and migrations. 4. Run tests, lint, static checks, compose healthchecks. 5. Report changed files, observed commands/results, remaining risk.

## Definition of done
No unimplemented endpoints presented as working. Every migration reversible or documented. Tests cover authorization isolation and filtering. All UI states include loading/empty/error. Accessibility basics: keyboard, labels, contrast. Do not introduce unnecessary microservices, payment APIs, MAX SDK, or paid cloud services in MVP.

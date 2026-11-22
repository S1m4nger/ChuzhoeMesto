# Security, privacy and abuse controls

This product handles potentially identifying plates, images, addresses, location and complainants. Design for least privilege, personal-data minimization, purpose limitation and retention. Do not enable tracking/search of arbitrary people.

## Authentication
- App account required to save report. Email/password with Argon2id, sensible password rules, optional email verification; rate-limit attempts; session rotation and logout revoke.
- Cookies HttpOnly, Secure (production), SameSite=Lax/Strict, CSRF protection on state changes; no storing JWT/access tokens in localStorage.
- Admin account provisioned separately by trusted operator; MFA preferred, not shared passwords; no demo admin exposed on Internet.
- App auth DOES NOT replace ESIA authentication for official МВД submission.

## Authorization
- Object-level: reporter can access own cases only. All admin list/detail/export queries enforce both role and assigned scope at DB/service layers.
- Admin search by plate/address/creator only for case handling, with logged reason for sensitive queries. Rate limits + query length + minimum search prefix and anomaly alerts.
- Private object store, short-lived signed URLs, prevent path traversal; prohibit direct client-provided object keys.
- Audit reads/downloads/exports/edits/role changes; immutable application semantics, retention and integrity review.

## Data protection
- Do not make plates, reporters, exact locations, or photos publicly searchable.
- Validate MIME magic bytes, file size and count; sanitize filenames, recompress preview; original hash SHA-256. Scan uploads if tool available. Reject SVG/HTML disguised as image.
- Strip EXIF from generated previews; store original protected; only use GPS with permission; allow manual address; avoid leaking coordinates to third-party geocoder without notice.
- Bound retention, allow delete/retraction request and a configured retention process; remove evidence from backups under documented lifecycle where feasible.
- Encryption in transit, managed secrets from env/secret store, no secrets in git/logs; backups encrypted.
- For demo: fake plates/photos and synthetic names only, never actual bystander footage.

## Threat model (minimum)
IDOR case detail/attachments; mass plate enumeration; SQL injection in sorting; forged status; malicious file upload; XSS in notes/address; CSRF; account enumeration/bruteforce; leaked export links; insider abuse; geocoder leakage; overly broad admin access; inaccurate inferred wrongdoing.

## Legal/product behavior
Display 'предполагаемое нарушение'; require review and confirmation of facts by reporter; do not automatically publish accusations or claim that the event is verified. Only official authorities decide outcomes. Include warning about deliberate false reports in plain neutral language.

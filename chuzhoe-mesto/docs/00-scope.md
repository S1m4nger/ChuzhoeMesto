# Scope, MVP and non-goals

## Problem and goal
A person witnessing a *possible* misuse of an accessible parking bay can gather complete materials and create a draft communication in 60–90 seconds, then submit independently on the appropriate official МВД website (authenticated via ESIA). Product does not judge guilt.

## User roles
- `reporter`: register/login; create and edit own drafts; upload evidence; manual plate and location; preview report; download report package; self-declare 'submitted'; maintain own timeline and responses.
- `moderator`: scoped internal queue with restricted filters and review; flags incomplete/duplicate claims; cannot submit to МВД as another person.
- `analyst`: aggregated, privacy-preserving stats only, no contact details or evidence by default.
- `admin`: scoped operational access, role assignment via secure flow and audit; never default unrestricted bulk exports.
- `superadmin`: bootstrap/role management only, strongly protected and audited.

## MVP P0
1. Responsive standalone web app, future MAX adapter deferred.
2. Email/password auth for application accounts (optional verified email); mandatory login before persisting report; development-only seeded users.
3. Guided capture: wide shot showing parked car and sign/marking, close shot with plate. User reviews each photo (no computer-vision assertions).
4. Manual plate input (required) with normalization and correction; optional separate visual proof of sign; timestamp UTC + local display and geolocation with permission; manual location fallback.
5. Reverse geocoding only with service that is allowed by license/rate limits; for demo manual address input is guaranteed fallback.
6. Complaint draft with precise human-editable facts, downloadable PDF/HTML + attachments ZIP, official portal link with user-facing disclaimer.
7. Owner history, internal states, optional manual external outcome status.
8. Admin table with server-side sorting, filtering, paging, detail review, aggregated metrics, safe exports and audit.
9. Security requirements from docs/05-security.md and tests from docs/10-test-plan.md.

## P1 if P0 complete
Duplicate hints using normalized plate + vicinity + time window for *authorized* reviewers; saved filter presets; charts; manual notifications; MAX bot adapter; geo clusters with k-anonymity.

## Non-goals
No automatic number plate recognition, image classification, public violator lookup, auto-filing via МВД, fine issuing, face detection, public heat maps of precise complaints, resale or sharing of raw data.

## Definition of done
A seeded demo account creates a report, downloads package; a different user cannot access it; scoped admin can search/sort/filter and record a review decision; audit log shows reads/exports; all steps reproducible locally. Measure flow time and API p95 using demo fixtures, not invented metrics.

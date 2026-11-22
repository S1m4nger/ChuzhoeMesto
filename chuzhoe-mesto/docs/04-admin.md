# Admin panel: operational specification

Private `/admin` application area; separate layout and permission checks. Every query is scoped, logged and rate-limited. No public registry.

## Dashboard
Cards: new cases today/7d, draft-to-ready completion, missing evidence, case status distribution, waiting for internal review, median time to assemble package. No figures invented in demo: calculate from seeded data. Charts by day and by coarse locality; suppress small-cell counts to reduce re-identification. No public case pins.

## Search & sorting
- Search fields: normalized plate (exact / explicit prefix, permissioned), address (city/street), case ID, creator ID/display (staff only), date interval, internal review state, user's self-reported external status, evidence count, missing fields.
- Sort: created/capture/update time, number, address, creator, status, completeness score; multi-column sorting secondary ID for stable paging.
- Filter chips, reset, save presets, URL-query synchronization (do not include PII in shareable links), 20/50/100 page sizes, cursor-pagination or validated limit/offset.
- Column customization: number, date, address, creator alias/ID, photos count, completeness, stage, internal review, last activity. Mask contact details by default.
- Quick actions: mark incomplete, request additional details (in-app), flag duplicate hint, mark internal reviewed, open detail, download permitted materials.
- Select rows: bulk only for low-risk internal review labels; never bulk export private media by default.

## Detail page
Evidence gallery with access expiry and watermark in previews; manually entered plate and form facts clearly marked as unverified; capture vs upload timestamps; route to source request only; timeline of changes and view/download audit. Admin may not edit reporter's submitted facts silently; corrections are new events with actor and reason.

## Analytics
Time-series of report creation and completion; status funnel; missing required photo categories; duplicate hints (aggregate), origin by coarse geography, export actions, review workload. Drill-down respects access scope. Charts use aggregates; strict cap on result counts. Per-creator ranking is not displayed by default (risk of profiling); creator filtering permitted for legitimate support operations only.

## Export
CSV/JSON anonymized aggregate by default. Raw row-level export requires dedicated permission, explicit reason, time-bound job, limited max rows, audit event, downloads expiring in 15 minutes; mask personal contacts and exclude photos unless separately authorized. Include filter/time window/created_at in export manifest, CSV injection protection (escape spreadsheet formula-leading characters).

## UX states
Loading/skeleton, empty state, no permission, expired session, rate limit, network error, validation, confirm destructive actions, keyboard-accessible table, mobile admin responsive. Case actions idempotent or concurrency-protected with revision field.

## Admin acceptance tests
Unauthorized user receives 403/404; moderator can't see outside scope; filtering combines AND; sorting stable; pagination doesn't leak cross-scope counts; export requires reason; audit tracks every detail view and export; case permissions hold after roles revoked.

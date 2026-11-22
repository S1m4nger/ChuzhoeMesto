# Delivery plan and priority

## P0 — executable vertical slices
1. Scaffold Go/Vue, migration runner, compose, CI, health/readiness, app shell.
2. Register/login/logout, create drafts, reporter isolation tests.
3. Camera/upload with two required photo categories and manual plate input; geolocation permission and manual fallback.
4. Complete editable case, generate HTML/PDF complaint and private ZIP package, user-provided external submission status.
5. Admin auth + scoped table with plate/address/creator filters, sortable columns, states, details and notes.
6. Aggregate analytics, audited exports, tests for access isolation; rehearse demo.

## P1 only if complete
Duplicate hints, review queues, saved filters, optional geocoder, MAX notification adapter behind interface.

## Demo acceptance
Two reporter accounts, one admin restricted scope, one analyst. Use fictional/consented test data. Reporter A cannot access B. Admin filters by number/creator/address and sees authorized results only. Downloads are private, exported file labelled demo. User submits *themselves*, no fake success acknowledgment.

## KPIs measured in demo
Median creation time; completion rate; incomplete-evidence rate; query p95 on seeded dataset; export success; coverage of RBAC routes. Record measured baselines and methodology, not guesses.

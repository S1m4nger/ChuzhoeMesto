# Testing strategy

## Unit
Plate normalization without false transliteration; location validation; status state machine; date/time zone; CSV escaping; completeness; allowed sort names; role/scope decisions; ZIP filenames; export expiry.

## Integration
Postgres migrations up/down; auth lifecycle; reporter A/B isolation; admin scope filter on list/detail/count/export; mutation audit; evidence authorization; admin query throttling; duplicate hint not asserting guilt.

## E2E
Mobile browser: login -> photo wide -> photo plate -> enter plate -> GPS denied/manual address -> preview -> package. Second user can't access first. Admin: filters number/address/creator -> sort -> detailed view -> review -> export with reason. Keyboard interaction and accessibility.

## Security
IDOR attempts with guessed UUID; SQL injection via sort; XSS in notes; upload SVG disguised as image; overlarge images; signed URL expiry; CSRF; rate limiting; enumeration; export URL leakage; role revocation and stale session; scraping protection. No real cases in fixtures.

## Acceptance fixtures
Synthetic 50 cases spanning statuses, 4 address groups, duplicated plate values only fictional, 5 mock reporters, 2 admins each assigned disjoint scope. Verify response totals scoped. Seed scripts must be explicit development-only.

# API contract v1

Prefix `/api/v1`. HTTPS required beyond localhost. JSON except upload/export. Sessions httpOnly Secure SameSite with CSRF protection, or carefully designed bearer flow; pick one, document it and test it. No tokens in localStorage.

| Method | Path | Access | Purpose |
|---|---|---|---|
| POST | `/auth/register` | anon | Create reporter account (rate limited) |
| POST | `/auth/login` | anon | Login |
| POST | `/auth/logout` | logged in | Revoke session |
| GET | `/me` | logged in | Own profile/permissions |
| POST | `/cases` | reporter | Create draft with a type selected for stopping or parking |
| GET | `/cases` | reporter | Own history only |
| GET | `/cases/{id}` | owner/scoped staff | Detail; staff access audited |
| PATCH | `/cases/{id}` | owner while draft | Update manual plate/address/details |
| POST | `/cases/{id}/evidence` | owner while draft | Limited multipart upload or presigned private upload |
| GET | `/cases/{id}/submission-preview` | owner | Review current facts and missing materials |
| POST | `/cases/{id}/finalize` | owner | Validate completeness; generate draft |
| GET | `/cases/{id}/package` | owner | Download private ZIP with text + attachments |
| POST | `/cases/{id}/submission-status` | owner | Self-reported external send/answer; no automatic claim |
| GET | `/admin/cases` | scoped moderator/admin | Server-side filtered/paged results |
| GET | `/admin/cases/{id}` | scoped moderator/admin | Case detail; audited |
| PATCH | `/admin/cases/{id}/review` | scoped moderator/admin | Internal review state |
| GET | `/admin/me` | admin/global | Session and dashboard access check |
| POST | `/admin/statistics` | admin/global | Audited aggregates by period, address and radius |
| POST | `/admin/search` | admin/global | Audited lookup by user UUID/name and exact saved plate |
| POST | `/admin/exports` | export permission | Asynchronous, audited, bounded export |
| GET | `/admin/audit` | audit permission | Audit log, paginated |

## Planned admin list query
`GET /api/v1/admin/cases?plate=А123ВС86&address=Ленина&creator_id=uuid&status=ready&from=2026-11-01&to=2026-11-23&sort=created_at&order=desc&limit=30&cursor=...`

Allowed `sort`: `created_at`, `captured_at`, `plate_normalized`, `address_normalized`, `creator_display`, `status`, `updated_at`. Sort allowlist used to avoid SQL injection. `plate` requires permission, rate limiting and exact match by default. Response does not expose precise GPS/contact data in rows unless role requires it.

```json
{
  "items": [{"id":"00000000-0000-0000-0000-000000000001","plate_display":"А123ВС86","address_short":"ул. Примерная","created_at":"2026-11-22T10:00:00Z","status":"ready","creator_display":"User #18","evidence_count":2,"review_flags":[]}],
  "next_cursor":null,"total_approx":1
}
```

## Error format
`{"error":{"code":"case_not_found","message":"Запись недоступна","request_id":"..."}}`. Return same not-found for inaccessible IDs; do not leak case existence.

## Statuses
`draft -> ready -> submitted_by_user -> external_response_recorded`; allow `draft/ready -> archived`. Internal review separate: `unreviewed / needs_more_info / reviewed / possible_duplicate`. Do not use 'confirmed violation' as an app state.

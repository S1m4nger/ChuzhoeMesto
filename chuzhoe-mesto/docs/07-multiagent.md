# Codex multiagent strategy

Use root `AGENTS.md` as shared contract, `.codex/config.toml` for concurrency and `.codex/agents/*.toml` for custom specializations. Parent Codex orchestrates and merges findings, NEVER ask two agents to edit the same path at once.

## Roles
- `architect`: architecture/ADR/contracts; read-mostly design first.
- `backend`: Go handlers/service/repositories/migrations.
- `frontend`: reporter camera/form/history UI.
- `admin`: admin views, filters and charts.
- `security`: read-only independent RBAC/privacy review.
- `qa`: automated tests and reproducible checks.

## Parallel phases
**Wave 0:** architect maps tables, API, state machine and file ownership; security reviews risky assumptions.
**Wave 1:** backend builds auth/cases; frontend builds reporter pages from contract; admin builds UI mocks against typed fixtures; qa writes acceptance tests. All work on independent paths.
**Wave 2:** backend integrates admin endpoints, frontend connects reporter API, admin connects real API. Security reviews cross-component data flows.
**Wave 3:** qa runs integration/E2E/security tests and produces red/green results. Parent handles remaining defects and does final build.

## Ownership
`backend/**` backend; `frontend/src/features/reporter/**` frontend; `frontend/src/features/admin/**` admin; `tests/**` qa; `docs/**` architect with approval; `contracts/**` frozen by parent after Wave 0; `frontend/src/shared/**` parent integrates. Security no edits.

## Quality gates
Do not claim features/tests pass without actual execution. Every agent returns: changed paths, tests run, failures, risks, API changes. Parent reviews branch/diff, validates and commits only after integration.

## Prompt example
"Сначала прочитай AGENTS.md и docs/. Используй architect и security для проверки схемы и границ доступа. Затем распараллель backend, frontend и admin, не допуская конфликта файлов. Попроси qa подготовить тесты. Реализуй Wave 1, собери общий результат, запусти проверки и сообщи незакрытые требования."

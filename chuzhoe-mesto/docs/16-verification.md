# Проверка первого рабочего сценария — 2026-11-22

Исторический отчёт. Команды и файлы приведены для версии проекта на момент проверки.

Проверено локально на синтетических данных. GitHub Actions пока не запускался:
workflow добавлен, но изменения не отправлялись в remote.

## Выполненные проверки

В `backend/`, с `GOMODCACHE=/tmp/chuzhoe-go-mod`,
`GOCACHE=/tmp/chuzhoe-go-build` и `TEST_DATABASE_URL` отдельной PostgreSQL:

- `go test -race -count=1 ./...` — успешно, включая PostgreSQL, итоговое время
  пакета `internal/app` 3.448s. Проверены сессии, изоляция владельцев, ошибки
  аудита, ограничения ввода и миграции up/down/up.
- `go vet ./...` — успешно.
- `go build ./...` — успешно.
- `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` — `No vulnerabilities found`
  после обновления pgx, x/text и x/crypto.

В `frontend/`:

- `npm run build` — успешно: vue-tsc и Vite 7.3.8.
- `npm audit --audit-level=low` — `found 0 vulnerabilities`.

Из корня приложения, через nginx Docker Compose:

- `API_URL=http://localhost:5173 python3 tests/api_smoke.py` — 117 проверок успешно:
  регистрация/вход/выход, сохранение, пагинация, IDOR, CSRF, cookie и отзыв сессии.
- `cd tests && npm test` — успешно в системном Chromium, мобильный viewport:
  регистрация, переход при задержанном запросе списка, создание, перезагрузка,
  выход. Ошибок JavaScript нет.
- `curl --silent --head http://localhost:5173/` — HTTP 200, присутствуют CSP,
  X-Frame-Options DENY, nosniff, Referrer-Policy и Cache-Control.
- `docker compose config --quiet` — успешно.
- `docker compose up -d --wait --no-build` — PostgreSQL, API и web healthy;
  одноразовый мигратор завершился успешно.

## Особенности окружения

Обычная `docker compose build` остановилась на сетевом таймауте proxy.golang.org
в сети BuildKit. Сборка успешно выполнена с временным override `build.network: host`
и явным `docker buildx bake --allow=network.host -f /tmp/chuzhoe-bake.json`;
файл bake получен через `docker compose ... build --print`. Это локальное
ограничение сети, а не настройка runtime. Образы API/мигратора собраны Go 1.27.3.
Для локальных портов и Docker требовался выход из sandbox.

## Границы результата

Проверен первый сценарий, а не весь будущий MVP. Фото, редактирование, пакет
обращения, scoped admin, аналитика и эксплуатационная подготовка остаются в плане.
Ограничения rate limiter и публичного размещения описаны в `15-bootstrap.md`.
Graphify MCP/готовый граф отсутствовали. Архитектура сверена с исходными docs/SQL;
API pgx 5.9.2 и Vue проверены через Context7, Argon2 — по официальной документации.

## Редактирование и приватные фотографии

- `go test -race -count=1 ./...` с отдельной PostgreSQL, `go vet ./...`
  и `go build ./...` прошли. Тесты проверяют в том числе сохранность
  оригинала, удаление EXIF из превью, ошибку аудита, очистку и откат миграций.
- Сборка веб-образа запустила `npm ci` и `npm run build`.
  `docker compose config --quiet` и `docker compose up -d --wait --no-build`
  прошли. PostgreSQL, MinIO, API и nginx готовы, миграция и создание бакета завершены.
- Через nginx: `API_URL=http://localhost:5173 python3 tests/api_smoke.py` —
  117 проверок, `API_URL=http://localhost:5173 python3 tests/evidence_smoke.py` —
  151 проверка. Проверены ревизии, ограничения файлов и изоляция пользователей.
- `cd tests && npm test` — мобильный Chromium прошёл редактирование,
  ручной адрес при отказе в GPS, две загрузки, замену фото и перезагрузку.
  Тест использует синтетические файлы, физическая камера не проверялась.
- `docker compose run --rm --no-deps api /evidence-cleanup` завершилась успешно.

MinIO собран из исходного релиза. Интерфейс SDK v7 сверялся через Context7,
архитектура — по исходникам и миграциям, поскольку готового графа и Graphify MCP нет.

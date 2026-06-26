# AI Project Instructions: Remarka

## Контекст проекта

Remarka - SaaS CRM для сервисных мастерских, стартовая вертикаль: СТО/автосервисы. MVP строится как onboarding-first CRM: tenant, users/RBAC, customers, service objects, orders, estimates, inventory, files, public approval links, notifications, dashboard.

Текущий репозиторий - backend/platform skeleton после очистки старого notification-service. Старый notification domain, proto, SDK, ClickHouse, provider/workers слой и старые SQL migrations не возвращать без явного запроса.

## Текущий стек

- Go module: `remarka`.
- HTTP: `chi`.
- Config: `viper` + `.env` через `godotenv`.
- DB: PostgreSQL.
- ORM: `gorm.io/gorm` + `gorm.io/driver/postgres`.
- Migrations: Atlas GORM Provider, `atlas.hcl`, `cmd/atlas-provider`.
- Cache/locks/rate limit: Redis.
- Events: Kafka/Redpanda через infrastructure/outbox pattern.
- Files: S3-compatible storage / MinIO.
- Observability: zap logs, Prometheus metrics, OpenTelemetry, Jaeger, dev profiler.
- API docs: static OpenAPI at `docs/openapi.yaml` served by `/api/docs` and `/api/openapi.yaml`.

## Локальный запуск

Основной dev запуск API идет через Air:

```bash
make dev-api
```

Не нужно вручную рестартовать API после изменений: Air сам пересобирает и перезапускает процесс.

Полный локальный старт:

```bash
cp .env.example .env
make docker-up
make dev-api
```

Полезные URLs:

- API health: `http://localhost:8080/health/live`
- API ready: `http://localhost:8080/health/ready`
- API docs: `http://localhost:8080/api/docs`
- Metrics: `http://localhost:8080/metrics`
- Kafka UI: `http://localhost:8090`
- MinIO console: `http://localhost:9001`
- Mailpit: `http://localhost:8025`
- Jaeger: `http://localhost:16686`

## Env naming

- `APP_NAME=remarka` - имя backend-приложения.
- `APP_ENV=local|production|test` - окружение backend-приложения.
- `DOCKER_PROJECT_NAME=remarka` - prefix container names в Docker Compose.
- Не использовать `APP_APP_NAME` и `APP_APP_ENV`.
- Credentials в examples держать как `change_me_*`, реальные secrets не коммитить.

## Архитектура каталогов

Текущая структура:

- `cmd/api` - HTTP API entrypoint.
- `cmd/worker` - worker entrypoint skeleton.
- `cmd/atlas-provider` - GORM schema provider для Atlas.
- `internal/api` - router, DTO, handlers, middleware.
- `internal/infra` - config, database, kafka, outbox, s3, telemetry, profiler.
- `internal/storage` - низкоуровневые PostgreSQL/Redis adapters.
- `internal/core` - domain-agnostic reusable services, например dedup/rate limit.
- `docs/sto/mvp-plan.md` - актуальный MVP-план.
- `docs/openapi.yaml` - текущий OpenAPI skeleton.
- `migrations/` - versioned SQL migrations, генерируемые Atlas.

Будущие бизнес-модули добавлять в `internal/modules/<module>`:

- `auth`
- `tenancy`
- `users`
- `customers`
- `serviceobjects`
- `orders`
- `catalog`
- `inventory`
- `estimates`
- `files`
- `notifications`
- `imports`
- `dashboard`

## Правила разработки

- Делать изменения маленькими, по текущему MVP-плану, без большого переписывания каркаса.
- Сначала API contract/OpenAPI, затем handlers/use cases/repositories, затем frontend client.
- Для доменных CRUD использовать GORM repositories.
- Для outbox relay, advisory locks, health checks, batch/analytics queries допустим raw SQL/pgx.
- Не использовать `AutoMigrate` для production-like flow. Миграции генерировать через Atlas:

```bash
make migrate-diff name=<migration_name>
make migrate-up
make migrate-status
```

- Destructive migrations (`DROP`, потеря данных, изменение типа с потерей данных) требуют ручного review.
- Tenant isolation обязательна в каждом repository/query будущих tenant-aware модулей.
- Auth/AuthZ закладывать с начала: sessions/JWT, RBAC middleware, rate limits.
- Все HTTP errors возвращать в едином формате `ErrorResponse` / `APIError`.
- Для публичных approval links не хранить raw token, только hash + expiry.
- Kafka использовать bounded: через outbox и конкретные события MVP, без имитации микросервисов.

## Что не делать без явного запроса

- Не возвращать старый notification-service API/domain/storage/workers/proto/sdk.
- Не возвращать ClickHouse, Firebase/push, SendGrid/Twilio/Vonage как обязательные зависимости MVP.
- Не добавлять Flutter/mobile app.
- Не добавлять AI-функции.
- Не писать ручные SQL migrations для доменных GORM-моделей, если это можно сгенерировать Atlas.
- Не создавать глобальный state вместо dependency injection.
- Не хардкодить secrets и production credentials.

## Проверки

Перед завершением backend-изменений запускать минимум:

```bash
gofmt -w <changed-go-files>
go test ./...
go vet ./...
docker compose config --quiet
```

Для Makefile/config/docs изменений дополнительно проверять:

```bash
git diff --check
```

Если менялись env/config, проверить, что `config.Load()` реально читает нужные env names, особенно `APP_NAME`, `APP_ENV`, `APP_POSTGRES_DSN`, `APP_KAFKA_BROKERS`.

## Стиль кода

- Production-ready Go: context cancellation, error wrapping, structured logging, graceful shutdown.
- Interfaces на границах модулей, не для каждой мелкой структуры.
- Комментарии только там, где объясняют причину или нетривиальный trade-off.
- Tests: unit для use cases, integration для adapters/storage/outbox.
- Именование должно отражать Remarka domain, не старый notifier/notification-service.
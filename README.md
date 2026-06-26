# Remarka

Backend-каркас Remarka: Go API, worker, PostgreSQL, Redis, Redpanda/Kafka, MinIO, Mailpit, Jaeger.

## Требования

- Go 1.25+
- Docker + Docker Compose
- Air для hot reload:

```bash
go install github.com/air-verse/air@latest
```

Опционально для миграций:

```bash
# Atlas CLI должен быть доступен как atlas
atlas version
```

## Быстрый старт

```bash
cp .env.example .env
make docker-up
make dev-api
```

API будет доступен:

- Health: http://localhost:8080/health/live
- Readiness: http://localhost:8080/health/ready
- Docs: http://localhost:8080/api/docs
- OpenAPI: http://localhost:8080/api/openapi.yaml
- Metrics: http://localhost:8080/metrics

## Локальные сервисы

- PostgreSQL: `localhost:5432`
- Redis: `localhost:6379`
- Kafka/Redpanda: `localhost:9092`
- Kafka UI: http://localhost:8090
- MinIO: http://localhost:9001
- Mailpit: http://localhost:8025
- Jaeger: http://localhost:16686

Порты заданы в `.env`. Если порт занят, поменяй значение в `.env` до запуска `make docker-up`.

## Команды

```bash
make dev-api       # API с hot reload
make dev-worker    # worker с hot reload
make docker-up     # поднять локальную инфраструктуру
make docker-down   # остановить инфраструктуру
make logs          # логи compose-сервисов
make test          # тесты
make vet           # go vet
make build         # собрать api и worker
```

## Миграции

Миграции генерируются через Atlas из GORM-моделей.

```bash
make migrate-diff name=create_tenants
make migrate-up
make migrate-status
```

`AutoMigrate` в production-like окружениях не используется.
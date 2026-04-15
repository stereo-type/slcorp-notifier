# Notification Service — План реализации

> Язык: Go 1.22+ | Статус отслеживается чекбоксами `- [ ]` / `- [x]`

---

## Содержание

- [Фаза 1 — MVP](#фаза-1--mvp)
- [Фаза 2 — Production-ready](#фаза-2--production-ready)
- [Фаза 3 — Scale](#фаза-3--scale)

---

## Фаза 1 — MVP

> Цель: принять запрос → поставить в Kafka → отправить Email (SendGrid) и Push (FCM) → сохранить статус

---

### Задача 1.1 — Инициализация проекта

**Структура директорий:**

- [x] Создать структуру директорий по ТЗ:
  ```
  mkdir -p cmd/api cmd/worker
  mkdir -p internal/{api/{handler,middleware,grpc},core/{notification,routing,template,scheduler,dedup},worker/{email,sms,push,inapp,bulk},provider/{email,sms,push},storage/{postgres,redis,clickhouse},domain,infra/{kafka,s3,telemetry,config}}
  mkdir -p pkg/{idempotency,pagination} proto/notification/v1 migrations deploy/{docker,k8s} config
  ```

**Go модуль и зависимости:**

- [x] Инициализировать модуль: `go mod init notification-service`
- [x] Установить основные зависимости:
  ```bash
  go get github.com/go-chi/chi/v5
  go get github.com/spf13/viper
  go get go.uber.org/zap
  go get github.com/go-playground/validator/v10
  go get github.com/jackc/pgx/v5
  go get github.com/golang-migrate/migrate/v4
  go get github.com/segmentio/kafka-go
  go get github.com/redis/go-redis/v9
  ```

**Инструменты качества кода:**

- [x] Установить `golangci-lint`:
  ```bash
  go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
  ```
- [x] Установить `goimports`:
  ```bash
  go install golang.org/x/tools/cmd/goimports@latest
  ```
- [x] Создать `.golangci.yml` в корне:
  ```yaml
  linters:
    enable:
      - errcheck       # не игнорировать ошибки
      - gosimple       # упрощение кода
      - govet          # встроенный анализатор
      - staticcheck    # углублённый статический анализ
      - unused         # неиспользуемый код
      - gosec          # проблемы безопасности
      - gocritic       # советы по улучшению
      - misspell       # опечатки в комментариях
      - goimports      # порядок импортов
      - revive         # стиль кода

  linters-settings:
    goimports:
      local-prefixes: notification-service

  issues:
    exclude-rules:
      - path: _test\.go
        linters:
          - gosec

  run:
    timeout: 5m
  ```

**Makefile:**

- [x] Создать `Makefile`:
  ```makefile
  .PHONY: build test lint fmt vet docker-up docker-down migrate-up migrate-down

  # Сборка
  build:
  	go build -o bin/api ./cmd/api
  	go build -o bin/worker ./cmd/worker

  # Тесты
  test:
  	go test ./... -v -race -count=1

  test-short:
  	go test ./... -short -count=1

  # Качество кода
  lint:
  	golangci-lint run ./...

  fmt:
  	gofmt -w .
  	goimports -w .

  vet:
  	go vet ./...

  # Всё вместе перед коммитом
  check: fmt vet lint test-short

  # Docker
  docker-up:
  	docker-compose -f deploy/docker-compose.yml up -d

  docker-down:
  	docker-compose -f deploy/docker-compose.yml down

  # Миграции
  migrate-up:
  	migrate -path migrations -database "$(DATABASE_URL)" up

  migrate-down:
  	migrate -path migrations -database "$(DATABASE_URL)" down
  ```

**Прочее:**

- [x] Добавить `.gitignore` (Go-шаблон + `.env` + `bin/`)
- [x] Создать `config/config.example.yaml` (структура из ТЗ раздел «Локальный запуск»)
- [x] Проверить: `make vet` и `make lint` выполняются без ошибок на пустом проекте
- [x] Коммит: `chore: init project structure`

---

### Задача 1.2 — Доменные модели

**Файлы:** `internal/domain/`

- [x] `internal/domain/channel.go` — тип `Channel string` + константы (`ChannelEmail`, `ChannelSMS`, `ChannelPush`, `ChannelInApp`)
- [x] `internal/domain/priority.go` — тип `Priority string` + константы (`Critical`, `High`, `Normal`, `Low`)
- [x] `internal/domain/status.go` — тип `Status string` + константы (`Queued`, `Dispatched`, `Delivered`, `Failed`, `Scheduled`)
- [x] `internal/domain/notification.go` — struct `Notification` (все поля из таблицы `notifications` в ТЗ раздел 7)
- [x] `internal/domain/message.go` — struct `Message` (то, что уходит в воркер: To, Subject, BodyHTML, BodyText, Attachments, Metadata)
- [x] `internal/domain/template.go` — struct `Template` (поля из таблицы `templates`)
- [x] `internal/domain/preference.go` — struct `UserPreference`, `QuietHours`, `OptOut`
- [x] `internal/domain/attachment.go` — struct `Attachment`
- [x] Написать unit-тесты на валидацию доменных типов (`internal/domain/*_test.go`)
- [x] Коммит: `feat: add domain models`

---

### Задача 1.3 — Конфигурация

**Файлы:** `internal/infra/config/`

- [x] `internal/infra/config/config.go` — struct `Config` (Server, Postgres, Redis, Kafka, S3, Providers)
- [x] `internal/infra/config/loader.go` — функция `Load() (*Config, error)` через `viper` (читает `config.yaml` + env-переменные)
- [x] Написать тест: загрузка конфига из тестового yaml-файла
- [x] Коммит: `feat: add config loader`

---

### Задача 1.4 — Docker Compose (локальная инфраструктура)

**Файл:** `deploy/docker-compose.yml`

- [x] Добавить сервисы: `postgres:15`, `redis:7`, `zookeeper`, `kafka` (confluentinc/cp-kafka), `kafka-ui` (опционально)
- [x] Прописать healthcheck для postgres и redis
- [x] Проверить: `docker-compose up -d` поднимает все сервисы без ошибок
- [x] Добавить `deploy/docker-compose.yml` в `.gitignore` для локальных оверрайдов (`.env`)
- [x] Коммит: `chore: add docker-compose for local dev`

---

### Задача 1.5 — Миграции PostgreSQL

**Файлы:** `migrations/`

- [x] Установить `golang-migrate` CLI: `go install github.com/golang-migrate/migrate/v4/cmd/migrate@latest`
- [x] `migrations/001_init.up.sql` — создать таблицы: `notifications`, `notification_channels`, `templates`, `user_preferences`, `user_quiet_hours`, `user_optouts`, `bulk_jobs`, `attachments`, `notification_attachments` (схемы из ТЗ раздел 7)
- [x] `migrations/001_init.down.sql` — DROP TABLE в обратном порядке
- [x] Добавить в `Makefile`: `migrate-up` и `migrate-down`
- [x] Проверить: `make migrate-up` выполняется без ошибок на локальном postgres
- [x] Коммит: `feat: add db migrations`

---

### Задача 1.6 — Storage layer (PostgreSQL / sqlc)

**Файлы:** `internal/storage/postgres/`

- [x] Установить `sqlc`: `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`
- [x] Создать `sqlc.yaml` (указать схему из migrations/, output в `internal/storage/postgres/`)
- [x] `internal/storage/postgres/queries/notifications.sql` — запросы: `CreateNotification`, `GetNotificationByID`, `GetNotificationByIdempotencyKey`, `UpdateNotificationStatus`, `ListNotificationsByUserID`
- [x] `internal/storage/postgres/queries/channels.sql` — `CreateNotificationChannel`, `UpdateChannelStatus`, `GetChannelsByNotificationID`
- [x] `internal/storage/postgres/queries/templates.sql` — `CreateTemplate`, `GetTemplateByID`, `GetActiveTemplateByTypeAndChannel`, `ListTemplates`, `UpdateTemplate`, `DeleteTemplate`
- [x] `internal/storage/postgres/queries/preferences.sql` — `UpsertUserPreference`, `GetPreferencesByUserID`, `UpsertQuietHours`, `GetQuietHours`, `UpsertOptOut`, `GetOptOutsByUserID`, `DeleteOptOut`
- [x] Запустить `sqlc generate`
- [x] `internal/storage/postgres/store.go` — интерфейс `NotificationStore` + реализация через pgx pool
- [x] Написать integration-тесты для store (против реального postgres через docker-compose)
- [x] Коммит: `feat: add postgres storage layer`

---

### Задача 1.7 — Redis (дедупликация и кэш)

**Файлы:** `internal/storage/redis/`

- [x] `internal/storage/redis/client.go` — инициализация `go-redis` клиента
- [x] `internal/storage/redis/idempotency.go` — `SetIfNotExists(key, value string, ttl time.Duration) (bool, error)` и `Get(key string) (string, error)`
- [x] `internal/storage/redis/cache.go` — `SetJSON(key string, v any, ttl time.Duration)` и `GetJSON(key string, v any) error`
- [x] Написать тесты с `miniredis` (mock redis)
- [x] Коммит: `feat: add redis client`

---

### Задача 1.8 — Kafka (producer и consumer)

**Файлы:** `internal/infra/kafka/`

- [x] `internal/infra/kafka/producer.go` — struct `Producer` с методом `Publish(ctx, topic string, key []byte, value []byte) error`
- [x] `internal/infra/kafka/consumer.go` — struct `Consumer` с методом `Consume(ctx context.Context, handler func(*Message) error) error` (с graceful shutdown)
- [x] `internal/infra/kafka/topics.go` — константы топиков: `TopicEmail`, `TopicSMS`, `TopicPush`, `TopicInApp`, `TopicBulk`, `TopicDLQ`
- [x] `internal/infra/kafka/message.go` — struct `KafkaMessage` (то, что сериализуется в JSON в Kafka, схема из ТЗ раздел 11)
- [x] Написать integration-тест: publish → consume одного сообщения
- [x] Коммит: `feat: add kafka producer and consumer`

---

### Задача 1.9 — Provider interface

**Файл:** `internal/provider/interface.go`

- [x] Объявить интерфейс `Provider` (Name, Channel, Send, HealthCheck) — точно по ТЗ раздел 8
- [x] Объявить интерфейс `Registry` (Get, Register)
- [x] `internal/provider/registry.go` — реализация `Registry` с slice провайдеров per channel + сортировка по приоритету
- [x] Написать unit-тест: регистрация двух провайдеров, проверка порядка
- [x] Коммит: `feat: add provider interface and registry`

---

### Задача 1.10 — Email провайдер (SendGrid)

**Файлы:** `internal/provider/email/`

- [x] Добавить зависимость: `github.com/sendgrid/sendgrid-go`
- [x] `internal/provider/email/sendgrid.go` — struct `SendGridProvider`, реализует `Provider`, метод `Send` формирует `mail.NewV3Mail` и отправляет через sendgrid API
- [x] Добавить `internal/provider/email/sendgrid_test.go` — mock HTTP сервер, проверить корректность запроса
- [x] Коммит: `feat: add sendgrid email provider`

---

### Задача 1.11 — Push провайдер (FCM)

**Файлы:** `internal/provider/push/`

- [x] Добавить зависимость: `firebase.google.com/go/v4`
- [x] `internal/provider/push/fcm.go` — struct `FCMProvider`, реализует `Provider`, метод `Send` отправляет через `messaging.Client.Send`
- [x] `internal/provider/push/fcm_test.go` — тест с mock FCM endpoint
- [x] Коммит: `feat: add fcm push provider`

---

### Задача 1.12 — Core: дедупликация

**Файл:** `internal/core/dedup/deduplicator.go`

- [x] Struct `Deduplicator` с зависимостью на redis idempotency store
- [x] Метод `Check(ctx, key string) (existingID string, isDuplicate bool, err error)` — проверяет redis
- [x] Метод `Register(ctx, key, notificationID string) error` — записывает в redis (TTL 24h)
- [x] Unit-тесты с miniredis: новый ключ → не дубль; повторный ключ → дубль с тем же ID
- [x] Коммит: `feat: add idempotency deduplicator`

---

### Задача 1.13 — Core: маршрутизация каналов

**Файл:** `internal/core/routing/resolver.go`

- [x] Struct `Resolver` с зависимостями: preferences store, redis cache
- [x] Метод `Resolve(ctx, userID, notifType string) ([]domain.Channel, error)`:
  - Загрузить `UserPreference` из кэша (Redis) или БД
  - Glob-matching по `TypePattern` (использовать `path.Match` или `gobwas/glob`)
  - Fallback на дефолтные каналы из конфига
  - Фильтровать opt-outs
- [x] Unit-тесты: без настроек → default; с glob-паттерном `order.*` → матчит `order.shipped`; opt-out исключает канал
- [x] Коммит: `feat: add channel routing resolver`

---

### Задача 1.14 — Core: notification service

**Файл:** `internal/core/notification/service.go`

- [x] Struct `Service` с зависимостями: postgres store, deduplicator, resolver, kafka producer, logger
- [x] Метод `Send(ctx context.Context, req *SendRequest) (*SendResponse, error)`:
  1. Проверить idempotency_key через deduplicator
  2. Resolve channels (если не указаны явно)
  3. Создать запись `Notification` в postgres (статус `queued`)
  4. Создать записи `NotificationChannel` в postgres
  5. Опубликовать в Kafka топик per channel (сериализовать в `KafkaMessage`)
  6. Вернуть `{notification_id, status, channels}`
- [x] Unit-тесты с моками store/producer: успешная отправка, дубликат возвращает существующий ID
- [x] Коммит: `feat: add notification send service`

---

### Задача 1.15 — Email Worker

**Файл:** `internal/worker/email/worker.go`

- [x] Struct `EmailWorker` (consumer, registry, store, logger, metrics)
- [x] Метод `Run(ctx) error` — цикл Consume из Kafka топика `notifications.email`:
  - Десериализовать `KafkaMessage`
  - Перебрать провайдеры из registry (failover)
  - Успех → `UpdateChannelStatus(Delivered, externalID)`
  - Все упали → `UpdateChannelStatus(Failed)` → publish в DLQ
- [x] Retry: 3 попытки с `time.Sleep(1s, 2s, 4s)` перед переходом к следующему провайдеру
- [x] Integration-тест: mock kafka + mock provider → проверить статус в store
- [x] Коммит: `feat: add email worker`

---

### Задача 1.16 — Push Worker

**Файл:** `internal/worker/push/worker.go`

- [x] Аналогично Email Worker, но топик `notifications.push`, канал `ChannelPush`
- [x] Тест: mock kafka + mock FCM provider
- [x] Коммит: `feat: add push worker`

---

### Задача 1.17 — API: middleware

**Файлы:** `internal/api/middleware/`

- [x] `internal/api/middleware/auth.go` — проверка заголовка `Authorization: Bearer <api_key>`, возврат 401 если отсутствует/невалиден (для MVP — проверка по статичному ключу из конфига)
- [x] `internal/api/middleware/request_id.go` — генерация `X-Request-ID` для каждого запроса
- [x] `internal/api/middleware/logger.go` — логирование каждого запроса (метод, путь, статус, латентность) через zap
- [x] Unit-тесты: 401 без заголовка, 200 с валидным ключом
- [x] Коммит: `feat: add api middleware`

---

### Задача 1.18 — API: handlers

**Файлы:** `internal/api/handler/`

- [x] `internal/api/handler/notification.go`:
  - `POST /v1/notifications` → `NotificationHandler.Send` → вызывает `core/notification.Service.Send`
  - `GET /v1/notifications/{id}` → `NotificationHandler.Get` → store + channel статусы
  - `GET /v1/notifications` → `NotificationHandler.List` (query: user_id, status, limit, cursor)
- [x] `internal/api/handler/health.go`:
  - `GET /healthz` → 200 OK
  - `GET /readyz` → проверка postgres + redis + kafka
- [x] Валидация request body через `go-playground/validator`
- [x] Unit-тесты хендлеров через `httptest`
- [x] Коммит: `feat: add api handlers`

---

### Задача 1.19 — API: роутер и точка входа

**Файлы:** `internal/api/router.go`, `cmd/api/main.go`

- [x] `internal/api/router.go` — собрать chi router, подключить middleware и handlers
- [x] `cmd/api/main.go` — загрузить конфиг, инициализировать зависимости (DB, Redis, Kafka, Providers, Services), запустить HTTP сервер с graceful shutdown
- [x] Проверить: `go run cmd/api/main.go` стартует без ошибок, `curl /healthz` возвращает 200
- [x] Коммит: `feat: add api entrypoint`

---

### Задача 1.20 — Worker: точка входа

**Файл:** `cmd/worker/main.go`

- [x] Загрузить конфиг, инициализировать зависимости
- [x] Запустить workers (Email, Push) в отдельных goroutine
- [x] Graceful shutdown по SIGTERM / SIGINT
- [x] Проверить: `go run cmd/worker/main.go` стартует без ошибок
- [x] Коммит: `feat: add worker entrypoint`

---

### Задача 1.21 — Метрики Prometheus

**Файлы:** `internal/infra/telemetry/metrics.go`, `internal/api/middleware/metrics.go`

- [x] Добавить зависимость `prometheus/client_golang`
- [x] Объявить счётчики/гистограммы: `notification_sent_total`, `notification_latency_seconds`, `worker_errors_total`, `worker_processing_duration_seconds`
- [x] Middleware для HTTP: счётчик запросов по методу/пути/статусу
- [x] `GET /metrics` endpoint для Prometheus scrape
- [x] Проверить: `curl /metrics` содержит объявленные метрики
- [x] Коммит: `feat: add prometheus metrics`

---

### Задача 1.22 — Dockerfiles

**Файлы:** `deploy/docker/`

- [x] `deploy/docker/Dockerfile.api` — multi-stage build: `golang:1.22-alpine` → `gcr.io/distroless/static`
- [x] `deploy/docker/Dockerfile.worker` — аналогично для worker
- [x] Проверить: `docker build -f deploy/docker/Dockerfile.api .` собирается без ошибок
- [x] Коммит: `chore: add dockerfiles`

---

### Задача 1.23 — End-to-end проверка Фазы 1

- [x] `docker-compose up -d` — поднять инфраструктуру
- [x] `make migrate-up` — применить миграции
- [x] `go run cmd/api/main.go` — запустить API
- [x] `go run cmd/worker/main.go` — запустить воркеры
- [x] `curl -X POST /v1/notifications` с тестовыми данными — получить `202 Accepted`
- [x] Проверить в БД: запись в `notifications` и `notification_channels`
- [x] Проверить в Kafka UI: сообщение в топике `notifications.email`
- [x] Коммит: `chore: phase 1 complete`

---

## Фаза 2 — Production-ready

> Предусловие: Фаза 1 полностью завершена

---

### Задача 2.1 — SMS канал (Twilio)

- [x] Добавить зависимость `kevinburke/twilio-go` или использовать HTTP клиент напрямую
- [x] `internal/provider/sms/twilio.go` — реализует `Provider`
- [x] `internal/provider/sms/vonage.go` — резервный провайдер
- [x] `internal/worker/sms/worker.go` — аналог Email Worker для топика `notifications.sms`
- [x] Зарегистрировать SMS провайдеры и воркер в `cmd/worker/main.go`
- [x] Тесты для провайдеров (mock HTTP)
- [x] Коммит: `feat: add sms channel`

---

### Задача 2.2 — In-App канал (WebSocket)

- [x] Добавить зависимость `gorilla/websocket`
- [x] `internal/worker/inapp/hub.go` — WebSocket hub: хранит соединения per user_id, broadcast сообщений
- [x] `internal/worker/inapp/worker.go` — читает из Kafka `notifications.inapp`, пушит в hub
- [x] `internal/api/handler/ws.go` — `GET /v1/ws` — WebSocket upgrade endpoint
- [x] Тест hub: подключиться, получить сообщение
- [x] Коммит: `feat: add in-app websocket channel`

---

### Задача 2.3 — Circuit Breaker + failover

- [x] Добавить зависимость `sony/gobreaker`
- [x] `internal/provider/circuit_breaker.go` — `CBProvider` обёртка; `NewRegistryWithCB` в registry.go
- [x] Обновить worker loop: если CB открыт — skip провайдер без retry, перейти к следующему
- [x] Метрика `provider_circuit_breaker_state{provider}` (0=closed, 1=open, 2=half-open)
- [x] Unit-тест: провайдер падает 5 раз → CB открывается → следующий провайдер используется
- [x] Коммит: `feat: add circuit breaker for providers`

---

### Задача 2.4 — User Preferences API

- [x] `internal/api/handler/preferences.go`:
  - [x] `GET /v1/preferences/{user_id}`
  - [x] `PUT /v1/preferences/{user_id}` — upsert channels, quiet_hours, opt_out
- [x] Обновить `Resolver` в `core/routing`: учитывать quiet_hours (если текущее время в тихих часах → set `schedule_at`)
- [x] `pkg/idempotency/` — вынести утилиту idempotency key хеширования
- [x] Тесты для preferences handler
- [x] Коммит: `feat: add user preferences api`

---

### Задача 2.5 — Шаблонизатор

**Файлы:** `internal/core/template/`

- [x] `internal/core/template/renderer.go` — struct `Renderer`, метод `Render(tpl *domain.Template, data map[string]any) (subject, bodyHTML, bodyText string, err error)` через `text/template`
- [x] Регистрация кастомных функций: `formatDate`, `formatPrice`, `truncate`, `upper`, `lower`
- [x] `internal/core/template/cache.go` — кэширование скомпилированных шаблонов в `sync.Map`
- [x] Тесты: рендер с переменными, кастомная функция `formatDate`
- [x] Коммит: `feat: add template renderer`

---

### Задача 2.6 — Templates CRUD API

- [x] `internal/api/handler/template.go`:
  - [x] `GET /v1/templates`
  - [x] `POST /v1/templates`
  - [x] `GET /v1/templates/{id}`
  - [x] `PUT /v1/templates/{id}` — создаёт новую версию (version+1)
  - [x] `DELETE /v1/templates/{id}` — soft delete (is_active=false)
  - [x] `POST /v1/templates/{id}/preview` — рендер с тестовыми данными
- [x] Тесты для CRUD
- [x] Коммит: `feat: add templates crud api`

---

### Задача 2.7 — Вложения (S3 presigned upload)

- [x] Добавить зависимость `aws-sdk-go-v2/s3`
- [x] `internal/infra/s3/client.go` — обёртка над S3 с методами `GeneratePresignedURL`, `GetObject`, `DeleteObject`
- [x] `internal/api/handler/attachment.go`:
  - [x] `POST /v1/attachments/presign` — создаёт запись в `attachments`, возвращает presigned PUT URL (TTL 30 мин)
- [x] Добавить MinIO в `docker-compose.yml` (S3-совместимый для локалки)
- [x] Тест: presign endpoint с mock S3 client
- [x] Коммит: `feat: add attachments with s3 presigned upload`

---

### Задача 2.8 — OpenTelemetry трейсинг

- [x] Добавить зависимости: `go.opentelemetry.io/otel`, `otel/sdk/trace`, `otel/exporters/otlp/otlptrace`
- [x] `internal/infra/telemetry/tracer.go` — инициализация OTel tracer, экспорт в Jaeger (localhost:4317 по умолчанию)
- [x] Добавить span в: notification service, kafka producer; ExtractFromKafkaHeaders для workers
- [x] Middleware для HTTP: извлекать/создавать trace context из заголовков (tracing.go)
- [x] Добавить Jaeger в `docker-compose.yml`
- [x] Коммит: `feat: add opentelemetry tracing`

---

### Задача 2.9 — Kubernetes + KEDA

**Файлы:** `deploy/k8s/`

- [x] `deploy/k8s/configmap.yaml` — ConfigMap для конфига сервиса
- [x] `deploy/k8s/api-deployment.yaml` — Deployment для API (2 реплики), Service, HPA по CPU
- [x] `deploy/k8s/worker-deployment.yaml` — Deployment для каждого воркера (email, sms, push, inapp)
- [x] `deploy/k8s/keda-scaledobject.yaml` — ScaledObject для email/sms/push workers (lag threshold 10)
- [x] Коммит: `chore: add kubernetes manifests`

---

### Задача 2.10 — End-to-end проверка Фазы 2

- [x] Все unit/integration тесты проходят (`go test ./... -short`): 17 пакетов, 0 FAIL
- [x] `go build ./...` и `go vet ./...` чистые
- [x] SMS канал: provider + worker реализованы и зарегистрированы
- [x] In-App: WebSocket hub, worker, endpoint реализованы и протестированы
- [x] Шаблонизатор: renderer с кастомными функциями, CRUD API, preview endpoint
- [x] Quiet hours: Resolver учитывает тихие часы, тест `TestResolver_QuietHours_ReturnsEnd`
- [x] Вложения: presign endpoint создаёт DB-запись и возвращает S3 URL
- [x] Circuit breaker: провайдеры обёрнуты в CB, workers скипают открытый CB
- [x] OTel трейсинг: spans в notification service, kafka producer, HTTP middleware
- [x] K8s манифесты: ConfigMap, Deployments, HPA, KEDA ScaledObjects
- [x] Коммит: `chore: phase 2 complete`

---

## Фаза 3 — Scale

> Предусловие: Фаза 2 полностью завершена

---

### Задача 3.1 — Bulk рассылки

- [ ] `internal/core/scheduler/bulk_service.go` — метод `CreateBulkJob`, создаёт запись в `bulk_jobs`, публикует в `notifications.bulk`
- [ ] `internal/worker/bulk/worker.go` — читает `notifications.bulk`:
  - Для каждого получателя: resolve channels → render template → CreateNotification → publish в channel topics
  - Обработка пачками (`batch_size=500`), пауза 100ms между пачками
  - При > 10% ошибок → статус `failed`, обновить `bulk_jobs`
- [ ] `internal/api/handler/notification.go` — добавить `POST /v1/notifications/bulk`
- [ ] `GET /v1/notifications/bulk/{bulk_id}` — статус bulk job
- [ ] Тесты: fan-out 10 получателей → 10 записей в `notifications`
- [ ] Коммит: `feat: add bulk notifications`

---

### Задача 3.2 — Scheduler (отложенная отправка)

- [ ] `internal/core/scheduler/scheduler.go` — горутина-тикер каждые 30 секунд:
  - SELECT из `notifications` WHERE `status='scheduled'` AND `scheduled_at <= NOW()`
  - Publish в соответствующие Kafka топики
  - UPDATE статус → `queued`
- [ ] Запустить scheduler в `cmd/worker/main.go`
- [ ] Тест: создать scheduled notification на +1 минуту → дождаться → проверить статус
- [ ] Коммит: `feat: add notification scheduler`

---

### Задача 3.3 — ClickHouse аналитика

- [ ] Добавить зависимость `ClickHouse/clickhouse-go/v2`
- [ ] `internal/storage/clickhouse/client.go` — инициализация ClickHouse клиента
- [ ] Миграция: создать таблицу `notification_events` (схема из ТЗ раздел 10)
- [ ] `internal/storage/clickhouse/writer.go` — метод `WriteEvent(ctx, event)` батч-записью
- [ ] Воркеры: после обновления статуса → async запись события в ClickHouse
- [ ] Добавить ClickHouse в `docker-compose.yml`
- [ ] Тест: после 5 уведомлений → SELECT COUNT(*) из ClickHouse = 5
- [ ] Коммит: `feat: add clickhouse analytics`

---

### Задача 3.4 — gRPC endpoint

**Файлы:** `proto/`, `internal/api/grpc/`

- [ ] `proto/notification/v1/notification.proto` — описать сервис: `SendNotification`, `GetNotification`, `GetBulkStatus`
- [ ] Сгенерировать Go-код: `protoc --go_out=. --go-grpc_out=.`
- [ ] `internal/api/grpc/server.go` — реализация gRPC сервера, вызывает те же core-сервисы что и REST
- [ ] Добавить gRPC порт (9090) в `cmd/api/main.go` (запускать параллельно с HTTP)
- [ ] Тест через `grpcurl` или `google.golang.org/grpc/test`
- [ ] Коммит: `feat: add grpc endpoint`

---

### Задача 3.5 — Go SDK

**Файлы:** `pkg/sdk/` (или отдельный модуль)

- [ ] `pkg/sdk/client.go` — struct `Client` с HTTP-клиентом, base URL, api key
- [ ] Методы: `Send(ctx, *SendRequest) (*SendResponse, error)`, `GetStatus(ctx, id string) (*Notification, error)`, `SendBulk(ctx, *BulkRequest) (*BulkResponse, error)`
- [ ] `pkg/sdk/models.go` — типы запросов/ответов
- [ ] Тест SDK: mock HTTP сервер → Send → проверить тело запроса и распарсить ответ
- [ ] Коммит: `feat: add go sdk`

---

### Задача 3.6 — End-to-end проверка Фазы 3

- [ ] Bulk: POST `/v1/notifications/bulk` с 100 получателями → все записи создаются → bulk статус `completed`
- [ ] Scheduler: создать с `schedule_at` в будущем → подождать → статус `delivered`
- [ ] ClickHouse: аналитика за период содержит все события
- [ ] gRPC: `grpcurl` вызов `SendNotification` работает
- [ ] SDK: пример в `examples/main.go` компилируется и работает
- [ ] Коммит: `chore: phase 3 complete`

---

## Итог

| Фаза | Задачи | Статус |
|------|--------|--------|
| Фаза 1 — MVP | 1.1 – 1.23 | `[x]` |
| Фаза 2 — Production-ready | 2.1 – 2.10 | `[x]` |
| Фаза 3 — Scale | 3.1 – 3.6 | `[ ]` |

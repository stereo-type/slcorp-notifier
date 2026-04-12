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

- [ ] Создать структуру директорий по ТЗ:
  ```
  mkdir -p cmd/api cmd/worker
  mkdir -p internal/{api/{handler,middleware,grpc},core/{notification,routing,template,scheduler,dedup},worker/{email,sms,push,inapp,bulk},provider/{email,sms,push},storage/{postgres,redis,clickhouse},domain,infra/{kafka,s3,telemetry,config}}
  mkdir -p pkg/{idempotency,pagination} proto/notification/v1 migrations deploy/{docker,k8s} config
  ```

**Go модуль и зависимости:**

- [ ] Инициализировать модуль: `go mod init notification-service`
- [ ] Установить основные зависимости:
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

- [ ] Установить `golangci-lint`:
  ```bash
  go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
  ```
- [ ] Установить `goimports`:
  ```bash
  go install golang.org/x/tools/cmd/goimports@latest
  ```
- [ ] Создать `.golangci.yml` в корне:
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

- [ ] Создать `Makefile`:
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

- [ ] Добавить `.gitignore` (Go-шаблон + `.env` + `bin/`)
- [ ] Создать `config/config.example.yaml` (структура из ТЗ раздел «Локальный запуск»)
- [ ] Проверить: `make vet` и `make lint` выполняются без ошибок на пустом проекте
- [ ] Коммит: `chore: init project structure`

---

### Задача 1.2 — Доменные модели

**Файлы:** `internal/domain/`

- [ ] `internal/domain/channel.go` — тип `Channel string` + константы (`ChannelEmail`, `ChannelSMS`, `ChannelPush`, `ChannelInApp`)
- [ ] `internal/domain/priority.go` — тип `Priority string` + константы (`Critical`, `High`, `Normal`, `Low`)
- [ ] `internal/domain/status.go` — тип `Status string` + константы (`Queued`, `Dispatched`, `Delivered`, `Failed`, `Scheduled`)
- [ ] `internal/domain/notification.go` — struct `Notification` (все поля из таблицы `notifications` в ТЗ раздел 7)
- [ ] `internal/domain/message.go` — struct `Message` (то, что уходит в воркер: To, Subject, BodyHTML, BodyText, Attachments, Metadata)
- [ ] `internal/domain/template.go` — struct `Template` (поля из таблицы `templates`)
- [ ] `internal/domain/preference.go` — struct `UserPreference`, `QuietHours`, `OptOut`
- [ ] `internal/domain/attachment.go` — struct `Attachment`
- [ ] Написать unit-тесты на валидацию доменных типов (`internal/domain/*_test.go`)
- [ ] Коммит: `feat: add domain models`

---

### Задача 1.3 — Конфигурация

**Файлы:** `internal/infra/config/`

- [ ] `internal/infra/config/config.go` — struct `Config` (Server, Postgres, Redis, Kafka, S3, Providers)
- [ ] `internal/infra/config/loader.go` — функция `Load() (*Config, error)` через `viper` (читает `config.yaml` + env-переменные)
- [ ] Написать тест: загрузка конфига из тестового yaml-файла
- [ ] Коммит: `feat: add config loader`

---

### Задача 1.4 — Docker Compose (локальная инфраструктура)

**Файл:** `deploy/docker-compose.yml`

- [ ] Добавить сервисы: `postgres:15`, `redis:7`, `zookeeper`, `kafka` (confluentinc/cp-kafka), `kafka-ui` (опционально)
- [ ] Прописать healthcheck для postgres и redis
- [ ] Проверить: `docker-compose up -d` поднимает все сервисы без ошибок
- [ ] Добавить `deploy/docker-compose.yml` в `.gitignore` для локальных оверрайдов (`.env`)
- [ ] Коммит: `chore: add docker-compose for local dev`

---

### Задача 1.5 — Миграции PostgreSQL

**Файлы:** `migrations/`

- [ ] Установить `golang-migrate` CLI: `go install github.com/golang-migrate/migrate/v4/cmd/migrate@latest`
- [ ] `migrations/001_init.up.sql` — создать таблицы: `notifications`, `notification_channels`, `templates`, `user_preferences`, `user_quiet_hours`, `user_optouts`, `bulk_jobs`, `attachments`, `notification_attachments` (схемы из ТЗ раздел 7)
- [ ] `migrations/001_init.down.sql` — DROP TABLE в обратном порядке
- [ ] Добавить в `Makefile`: `migrate-up` и `migrate-down`
- [ ] Проверить: `make migrate-up` выполняется без ошибок на локальном postgres
- [ ] Коммит: `feat: add db migrations`

---

### Задача 1.6 — Storage layer (PostgreSQL / sqlc)

**Файлы:** `internal/storage/postgres/`

- [ ] Установить `sqlc`: `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`
- [ ] Создать `sqlc.yaml` (указать схему из migrations/, output в `internal/storage/postgres/`)
- [ ] `internal/storage/postgres/queries/notifications.sql` — запросы: `CreateNotification`, `GetNotificationByID`, `GetNotificationByIdempotencyKey`, `UpdateNotificationStatus`, `ListNotificationsByUserID`
- [ ] `internal/storage/postgres/queries/channels.sql` — `CreateNotificationChannel`, `UpdateChannelStatus`, `GetChannelsByNotificationID`
- [ ] `internal/storage/postgres/queries/templates.sql` — `CreateTemplate`, `GetTemplateByID`, `GetActiveTemplateByTypeAndChannel`, `ListTemplates`, `UpdateTemplate`, `DeleteTemplate`
- [ ] `internal/storage/postgres/queries/preferences.sql` — `UpsertUserPreference`, `GetPreferencesByUserID`, `UpsertQuietHours`, `GetQuietHours`, `UpsertOptOut`, `GetOptOutsByUserID`, `DeleteOptOut`
- [ ] Запустить `sqlc generate`
- [ ] `internal/storage/postgres/store.go` — интерфейс `NotificationStore` + реализация через pgx pool
- [ ] Написать integration-тесты для store (против реального postgres через docker-compose)
- [ ] Коммит: `feat: add postgres storage layer`

---

### Задача 1.7 — Redis (дедупликация и кэш)

**Файлы:** `internal/storage/redis/`

- [ ] `internal/storage/redis/client.go` — инициализация `go-redis` клиента
- [ ] `internal/storage/redis/idempotency.go` — `SetIfNotExists(key, value string, ttl time.Duration) (bool, error)` и `Get(key string) (string, error)`
- [ ] `internal/storage/redis/cache.go` — `SetJSON(key string, v any, ttl time.Duration)` и `GetJSON(key string, v any) error`
- [ ] Написать тесты с `miniredis` (mock redis)
- [ ] Коммит: `feat: add redis client`

---

### Задача 1.8 — Kafka (producer и consumer)

**Файлы:** `internal/infra/kafka/`

- [ ] `internal/infra/kafka/producer.go` — struct `Producer` с методом `Publish(ctx, topic string, key []byte, value []byte) error`
- [ ] `internal/infra/kafka/consumer.go` — struct `Consumer` с методом `Consume(ctx context.Context, handler func(*Message) error) error` (с graceful shutdown)
- [ ] `internal/infra/kafka/topics.go` — константы топиков: `TopicEmail`, `TopicSMS`, `TopicPush`, `TopicInApp`, `TopicBulk`, `TopicDLQ`
- [ ] `internal/infra/kafka/message.go` — struct `KafkaMessage` (то, что сериализуется в JSON в Kafka, схема из ТЗ раздел 11)
- [ ] Написать integration-тест: publish → consume одного сообщения
- [ ] Коммит: `feat: add kafka producer and consumer`

---

### Задача 1.9 — Provider interface

**Файл:** `internal/provider/interface.go`

- [ ] Объявить интерфейс `Provider` (Name, Channel, Send, HealthCheck) — точно по ТЗ раздел 8
- [ ] Объявить интерфейс `Registry` (Get, Register)
- [ ] `internal/provider/registry.go` — реализация `Registry` с slice провайдеров per channel + сортировка по приоритету
- [ ] Написать unit-тест: регистрация двух провайдеров, проверка порядка
- [ ] Коммит: `feat: add provider interface and registry`

---

### Задача 1.10 — Email провайдер (SendGrid)

**Файлы:** `internal/provider/email/`

- [ ] Добавить зависимость: `github.com/sendgrid/sendgrid-go`
- [ ] `internal/provider/email/sendgrid.go` — struct `SendGridProvider`, реализует `Provider`, метод `Send` формирует `mail.NewV3Mail` и отправляет через sendgrid API
- [ ] Добавить `internal/provider/email/sendgrid_test.go` — mock HTTP сервер, проверить корректность запроса
- [ ] Коммит: `feat: add sendgrid email provider`

---

### Задача 1.11 — Push провайдер (FCM)

**Файлы:** `internal/provider/push/`

- [ ] Добавить зависимость: `firebase.google.com/go/v4`
- [ ] `internal/provider/push/fcm.go` — struct `FCMProvider`, реализует `Provider`, метод `Send` отправляет через `messaging.Client.Send`
- [ ] `internal/provider/push/fcm_test.go` — тест с mock FCM endpoint
- [ ] Коммит: `feat: add fcm push provider`

---

### Задача 1.12 — Core: дедупликация

**Файл:** `internal/core/dedup/deduplicator.go`

- [ ] Struct `Deduplicator` с зависимостью на redis idempotency store
- [ ] Метод `Check(ctx, key string) (existingID string, isDuplicate bool, err error)` — проверяет redis
- [ ] Метод `Register(ctx, key, notificationID string) error` — записывает в redis (TTL 24h)
- [ ] Unit-тесты с miniredis: новый ключ → не дубль; повторный ключ → дубль с тем же ID
- [ ] Коммит: `feat: add idempotency deduplicator`

---

### Задача 1.13 — Core: маршрутизация каналов

**Файл:** `internal/core/routing/resolver.go`

- [ ] Struct `Resolver` с зависимостями: preferences store, redis cache
- [ ] Метод `Resolve(ctx, userID, notifType string) ([]domain.Channel, error)`:
  - Загрузить `UserPreference` из кэша (Redis) или БД
  - Glob-matching по `TypePattern` (использовать `path.Match` или `gobwas/glob`)
  - Fallback на дефолтные каналы из конфига
  - Фильтровать opt-outs
- [ ] Unit-тесты: без настроек → default; с glob-паттерном `order.*` → матчит `order.shipped`; opt-out исключает канал
- [ ] Коммит: `feat: add channel routing resolver`

---

### Задача 1.14 — Core: notification service

**Файл:** `internal/core/notification/service.go`

- [ ] Struct `Service` с зависимостями: postgres store, deduplicator, resolver, kafka producer, logger
- [ ] Метод `Send(ctx context.Context, req *SendRequest) (*SendResponse, error)`:
  1. Проверить idempotency_key через deduplicator
  2. Resolve channels (если не указаны явно)
  3. Создать запись `Notification` в postgres (статус `queued`)
  4. Создать записи `NotificationChannel` в postgres
  5. Опубликовать в Kafka топик per channel (сериализовать в `KafkaMessage`)
  6. Вернуть `{notification_id, status, channels}`
- [ ] Unit-тесты с моками store/producer: успешная отправка, дубликат возвращает существующий ID
- [ ] Коммит: `feat: add notification send service`

---

### Задача 1.15 — Email Worker

**Файл:** `internal/worker/email/worker.go`

- [ ] Struct `EmailWorker` (consumer, registry, store, logger, metrics)
- [ ] Метод `Run(ctx) error` — цикл Consume из Kafka топика `notifications.email`:
  - Десериализовать `KafkaMessage`
  - Перебрать провайдеры из registry (failover)
  - Успех → `UpdateChannelStatus(Delivered, externalID)`
  - Все упали → `UpdateChannelStatus(Failed)` → publish в DLQ
- [ ] Retry: 3 попытки с `time.Sleep(1s, 2s, 4s)` перед переходом к следующему провайдеру
- [ ] Integration-тест: mock kafka + mock provider → проверить статус в store
- [ ] Коммит: `feat: add email worker`

---

### Задача 1.16 — Push Worker

**Файл:** `internal/worker/push/worker.go`

- [ ] Аналогично Email Worker, но топик `notifications.push`, канал `ChannelPush`
- [ ] Тест: mock kafka + mock FCM provider
- [ ] Коммит: `feat: add push worker`

---

### Задача 1.17 — API: middleware

**Файлы:** `internal/api/middleware/`

- [ ] `internal/api/middleware/auth.go` — проверка заголовка `Authorization: Bearer <api_key>`, возврат 401 если отсутствует/невалиден (для MVP — проверка по статичному ключу из конфига)
- [ ] `internal/api/middleware/request_id.go` — генерация `X-Request-ID` для каждого запроса
- [ ] `internal/api/middleware/logger.go` — логирование каждого запроса (метод, путь, статус, латентность) через zap
- [ ] Unit-тесты: 401 без заголовка, 200 с валидным ключом
- [ ] Коммит: `feat: add api middleware`

---

### Задача 1.18 — API: handlers

**Файлы:** `internal/api/handler/`

- [ ] `internal/api/handler/notification.go`:
  - `POST /v1/notifications` → `NotificationHandler.Send` → вызывает `core/notification.Service.Send`
  - `GET /v1/notifications/{id}` → `NotificationHandler.Get` → store + channel статусы
  - `GET /v1/notifications` → `NotificationHandler.List` (query: user_id, status, limit, cursor)
- [ ] `internal/api/handler/health.go`:
  - `GET /healthz` → 200 OK
  - `GET /readyz` → проверка postgres + redis + kafka
- [ ] Валидация request body через `go-playground/validator`
- [ ] Unit-тесты хендлеров через `httptest`
- [ ] Коммит: `feat: add api handlers`

---

### Задача 1.19 — API: роутер и точка входа

**Файлы:** `internal/api/router.go`, `cmd/api/main.go`

- [ ] `internal/api/router.go` — собрать chi router, подключить middleware и handlers
- [ ] `cmd/api/main.go` — загрузить конфиг, инициализировать зависимости (DB, Redis, Kafka, Providers, Services), запустить HTTP сервер с graceful shutdown
- [ ] Проверить: `go run cmd/api/main.go` стартует без ошибок, `curl /healthz` возвращает 200
- [ ] Коммит: `feat: add api entrypoint`

---

### Задача 1.20 — Worker: точка входа

**Файл:** `cmd/worker/main.go`

- [ ] Загрузить конфиг, инициализировать зависимости
- [ ] Запустить workers (Email, Push) в отдельных goroutine
- [ ] Graceful shutdown по SIGTERM / SIGINT
- [ ] Проверить: `go run cmd/worker/main.go` стартует без ошибок
- [ ] Коммит: `feat: add worker entrypoint`

---

### Задача 1.21 — Метрики Prometheus

**Файлы:** `internal/infra/telemetry/metrics.go`, `internal/api/middleware/metrics.go`

- [ ] Добавить зависимость `prometheus/client_golang`
- [ ] Объявить счётчики/гистограммы: `notification_sent_total`, `notification_latency_seconds`, `worker_errors_total`, `worker_processing_duration_seconds`
- [ ] Middleware для HTTP: счётчик запросов по методу/пути/статусу
- [ ] `GET /metrics` endpoint для Prometheus scrape
- [ ] Проверить: `curl /metrics` содержит объявленные метрики
- [ ] Коммит: `feat: add prometheus metrics`

---

### Задача 1.22 — Dockerfiles

**Файлы:** `deploy/docker/`

- [ ] `deploy/docker/Dockerfile.api` — multi-stage build: `golang:1.22-alpine` → `gcr.io/distroless/static`
- [ ] `deploy/docker/Dockerfile.worker` — аналогично для worker
- [ ] Проверить: `docker build -f deploy/docker/Dockerfile.api .` собирается без ошибок
- [ ] Коммит: `chore: add dockerfiles`

---

### Задача 1.23 — End-to-end проверка Фазы 1

- [ ] `docker-compose up -d` — поднять инфраструктуру
- [ ] `make migrate-up` — применить миграции
- [ ] `go run cmd/api/main.go` — запустить API
- [ ] `go run cmd/worker/main.go` — запустить воркеры
- [ ] `curl -X POST /v1/notifications` с тестовыми данными — получить `202 Accepted`
- [ ] Проверить в БД: запись в `notifications` и `notification_channels`
- [ ] Проверить в Kafka UI: сообщение в топике `notifications.email`
- [ ] Коммит: `chore: phase 1 complete`

---

## Фаза 2 — Production-ready

> Предусловие: Фаза 1 полностью завершена

---

### Задача 2.1 — SMS канал (Twilio)

- [ ] Добавить зависимость `kevinburke/twilio-go` или использовать HTTP клиент напрямую
- [ ] `internal/provider/sms/twilio.go` — реализует `Provider`
- [ ] `internal/provider/sms/vonage.go` — резервный провайдер
- [ ] `internal/worker/sms/worker.go` — аналог Email Worker для топика `notifications.sms`
- [ ] Зарегистрировать SMS провайдеры и воркер в `cmd/worker/main.go`
- [ ] Тесты для провайдеров (mock HTTP)
- [ ] Коммит: `feat: add sms channel`

---

### Задача 2.2 — In-App канал (WebSocket)

- [ ] Добавить зависимость `gorilla/websocket`
- [ ] `internal/worker/inapp/hub.go` — WebSocket hub: хранит соединения per user_id, broadcast сообщений
- [ ] `internal/worker/inapp/worker.go` — читает из Kafka `notifications.inapp`, пушит в hub
- [ ] `internal/api/handler/ws.go` — `GET /v1/ws` — WebSocket upgrade endpoint
- [ ] Тест hub: подключиться, получить сообщение
- [ ] Коммит: `feat: add in-app websocket channel`

---

### Задача 2.3 — Circuit Breaker + failover

- [ ] Добавить зависимость `sony/gobreaker`
- [ ] `internal/provider/registry.go` — обернуть каждый провайдер в `CircuitBreaker`
- [ ] Обновить worker loop: если CB открыт — skip провайдер без retry, перейти к следующему
- [ ] Метрика `provider_circuit_breaker_state{provider}` (0=closed, 1=open, 2=half-open)
- [ ] Unit-тест: провайдер падает 5 раз → CB открывается → следующий провайдер используется
- [ ] Коммит: `feat: add circuit breaker for providers`

---

### Задача 2.4 — User Preferences API

- [ ] `internal/api/handler/preferences.go`:
  - `GET /v1/preferences/{user_id}`
  - `PUT /v1/preferences/{user_id}` — upsert channels, quiet_hours, opt_out
- [ ] Обновить `Resolver` в `core/routing`: учитывать quiet_hours (если текущее время в тихих часах → set `schedule_at`)
- [ ] `pkg/idempotency/` — вынести утилиту idempotency key хеширования
- [ ] Тесты для preferences handler
- [ ] Коммит: `feat: add user preferences api`

---

### Задача 2.5 — Шаблонизатор

**Файлы:** `internal/core/template/`

- [ ] `internal/core/template/renderer.go` — struct `Renderer`, метод `Render(tpl *domain.Template, data map[string]any) (subject, bodyHTML, bodyText string, err error)` через `text/template`
- [ ] Регистрация кастомных функций: `formatDate`, `formatPrice`, `truncate`, `upper`, `lower`
- [ ] `internal/core/template/cache.go` — кэширование скомпилированных шаблонов в `sync.Map`
- [ ] Тесты: рендер с переменными, кастомная функция `formatDate`
- [ ] Коммит: `feat: add template renderer`

---

### Задача 2.6 — Templates CRUD API

- [ ] `internal/api/handler/template.go`:
  - `GET /v1/templates`
  - `POST /v1/templates`
  - `GET /v1/templates/{id}`
  - `PUT /v1/templates/{id}` — создаёт новую версию (version+1)
  - `DELETE /v1/templates/{id}` — soft delete (is_active=false)
  - `POST /v1/templates/{id}/preview` — рендер с тестовыми данными
- [ ] Тесты для CRUD
- [ ] Коммит: `feat: add templates crud api`

---

### Задача 2.7 — Вложения (S3 presigned upload)

- [ ] Добавить зависимость `aws-sdk-go-v2/s3`
- [ ] `internal/infra/s3/client.go` — обёртка над S3 с методами `GeneratePresignedURL`, `GetObject`, `DeleteObject`
- [ ] `internal/api/handler/attachment.go`:
  - `POST /v1/attachments/presign` — создаёт запись в `attachments`, возвращает presigned PUT URL (TTL 30 мин)
- [ ] Воркеры: при отправке email загружать вложения из S3 через `GetObject`, передавать провайдеру
- [ ] Добавить MinIO в `docker-compose.yml` (S3-совместимый для локалки)
- [ ] Тест: presign → загрузить файл → использовать в уведомлении
- [ ] Коммит: `feat: add attachments with s3 presigned upload`

---

### Задача 2.8 — OpenTelemetry трейсинг

- [ ] Добавить зависимости: `go.opentelemetry.io/otel`, `otel/sdk/trace`, `otel/exporters/otlp/otlptrace`
- [ ] `internal/infra/telemetry/tracer.go` — инициализация OTel tracer, экспорт в Jaeger (localhost:4317 по умолчанию)
- [ ] Добавить span в: API handler, notification service, kafka producer, worker consume loop, provider Send
- [ ] Middleware для HTTP: извлекать/создавать trace context из заголовков
- [ ] Добавить Jaeger в `docker-compose.yml`
- [ ] Проверить: trace в Jaeger UI виден сквозь все слои
- [ ] Коммит: `feat: add opentelemetry tracing`

---

### Задача 2.9 — Kubernetes + KEDA

**Файлы:** `deploy/k8s/`

- [ ] `deploy/k8s/configmap.yaml` — ConfigMap для конфига сервиса
- [ ] `deploy/k8s/api-deployment.yaml` — Deployment для API (2 реплики), Service, HPA по CPU
- [ ] `deploy/k8s/worker-deployment.yaml` — Deployment для каждого воркера (email, sms, push, inapp)
- [ ] `deploy/k8s/keda-scaledobject.yaml` — ScaledObject для email-worker (по ТЗ раздел 16)
- [ ] Проверить: `kubectl apply -f deploy/k8s/` применяется без ошибок (minikube)
- [ ] Коммит: `chore: add kubernetes manifests`

---

### Задача 2.10 — End-to-end проверка Фазы 2

- [ ] Проверить SMS: отправить уведомление с каналом `sms` → Twilio mock получает запрос
- [ ] Проверить In-App: подключиться по WebSocket → отправить уведомление → получить в WS
- [ ] Проверить шаблон: создать шаблон, отправить с `template_id` → письмо содержит рендеренный текст
- [ ] Проверить quiet hours: настроить тихие часы на текущее время → уведомление откладывается
- [ ] Проверить вложение: presign → upload → notification с attachment_id → provider получает файл
- [ ] Коммит: `chore: phase 2 complete`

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
| Фаза 1 — MVP | 1.1 – 1.23 | `[ ]` |
| Фаза 2 — Production-ready | 2.1 – 2.10 | `[ ]` |
| Фаза 3 — Scale | 3.1 – 3.6 | `[ ]` |

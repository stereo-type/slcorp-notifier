# Архитектурный анализ: Notification Service

## Обзор

**Notification Service** — высоконагруженный сервис многоканальной доставки уведомлений, реализованный на Go. Поддерживает каналы **email, SMS, push, in-app**. Спроектирован по принципам чистой архитектуры (Clean Architecture / Hexagonal) с явным разделением домена, бизнес-логики, инфраструктуры и транспортного уровня.

---

## Слоистая архитектура

```
┌─────────────────────────────────────────────────────────┐
│                    API / Transport                       │
│         HTTP (chi)  │  gRPC  │  WebSocket               │
├─────────────────────────────────────────────────────────┤
│                    Core Services                         │
│  NotificationService │ Resolver │ Deduplicator           │
│  RateLimiter │ Scheduler │ BulkService │ TemplateRenderer │
├─────────────────────────────────────────────────────────┤
│                    Domain                                │
│  Notification │ Channel │ Priority │ Status              │
│  Template │ Preference │ BulkJob │ Attachment            │
├─────────────────────────────────────────────────────────┤
│                    Infrastructure                        │
│  Kafka │ Outbox │ Telemetry │ Config │ S3               │
├─────────────────────────────────────────────────────────┤
│                    Storage                               │
│  PostgreSQL │ Redis │ ClickHouse                        │
├─────────────────────────────────────────────────────────┤
│                    Provider                              │
│  Registry │ CircuitBreaker │ SendGrid │ Twilio │ FCM     │
├─────────────────────────────────────────────────────────┤
│                    Workers                               │
│  Email │ SMS │ Push │ InApp │ Bulk │ DLQ               │
└─────────────────────────────────────────────────────────┘
```

---

## Компоненты

### 1. Доменный слой (`internal/domain`)

Чистые бизнес-объекты без зависимостей от инфраструктуры:

| Тип | Описание |
|-----|----------|
| `Notification` | Центральная сущность: id, user_id, type, priority, status, template_id, bulk_id, scheduled_at |
| `NotificationChannel` | Запись доставки по конкретному каналу (attempts, sent_at, delivered_at, opened_at) |
| `Channel` | Перечисление: `email`, `sms`, `push`, `inapp` |
| `Priority` | `critical`, `high`, `normal`, `low` |
| `Status` | Жизненный цикл уведомления: queued → sent / failed / permanently_failed |
| `Template` | Шаблон (subject, body_html, body_text, variables) с версионированием |
| `UserPreference` | Маппинг glob-паттерн → список каналов (например `order.*` → [email, push]) |
| `QuietHours` | Тихие часы с поддержкой таймзоны и ночных периодов (22:00–08:00) |
| `OptOut` | Отписка пользователя по glob-паттерну типа уведомлений |
| `BulkJob` | Массовая рассылка: статус, счётчики sent/failed/total |
| `Attachment` | Вложение с хранением в S3 (filename, content_type, size_bytes, storage_key) |

### 2.核心 сервисы (`internal/core`)

#### NotificationService (`core/notification`)

Главная точка входа для отправки уведомления. Пайплайн `Send()`:

```
1. Rate limit check  (Redis sliding window, 60 req/hour/user)
2. Idempotency check (Redis GET по idempotency_key)
3. Channel resolve   (UserPreference → glob match → opt-out filter → quiet hours)
4. Создать Notification + NotificationChannel записи
5. Собрать Outbox Events (по одному на канал)
6. Атомарно сохранить в PostgreSQL (bundle: notification + channels + outbox)
7. Зарегистрировать idempotency key в Redis
```

Критически важна атомарность шага 6 — гарантирует что событие не потеряется при падении до публикации в Kafka.

#### ChannelResolver (`core/routing`)

Определяет список каналов доставки для пользователя:

- Загружает `UserPreference` из PostgreSQL (кэш Redis 5 мин)
- Сопоставляет `notif.Type` с glob-паттернами (библиотека `gobwas/glob`)
- Фильтрует `OptOut` записи
- Проверяет `QuietHours` с учётом таймзоны и overnight-периодов
- Возвращает `ResolveResult{Channels, QuietHoursEnd}`

#### Deduplicator (`core/dedup`)

Redis-based идемпотентность с TTL 24 часа. Методы `Check` и `Register` разделены — проверка происходит до записи в БД, регистрация — после.

#### RateLimiter (`core/ratelimit`)

Redis pipeline: `INCR key` + `EXPIRE key window`. Fail-open: при ошибке Redis пропускает запрос. Текущий лимит: 60 уведомлений/час/пользователь.

#### Scheduler (`core/scheduler`)

Периодически (каждые 30 сек) выбирает scheduled уведомления (`scheduled_at <= now()`), публикует их в Kafka и переводит в `queued`. Поддерживает **distributed lock через Redis** для leader election — в кластере тикает ровно один инстанс.

#### BulkService (`core/scheduler`)

Создаёт `BulkJob`, публикует задание в `notifications.bulk`. BulkWorker разворачивает задание в индивидуальные уведомления.

#### TemplateRenderer (`core/template`)

Рендеринг шаблонов через `html/template` (Go stdlib) с LRU-кэшем скомпилированных шаблонов.

### 3. API слой (`internal/api`)

#### HTTP API (`chi` router)

```
POST   /notifications          # Отправить уведомление
GET    /notifications/{id}     # Статус уведомления
POST   /notifications/bulk     # Массовая рассылка
GET    /notifications/bulk/{id}

GET    /templates
POST   /templates
PUT    /templates/{id}

GET    /users/{id}/preferences
PUT    /users/{id}/preferences

POST   /attachments            # Загрузить вложение в S3

GET    /ws                     # WebSocket для in-app
GET    /health                 # Health check (postgres, redis, kafka)
GET    /metrics                # Prometheus
GET    /swagger/               # Swagger UI
```

Middleware стек (в порядке исполнения):
1. `RequestID` — генерация X-Request-ID
2. `Logger` — zap-логирование с latency и request_id
3. `Tracing` — OpenTelemetry span
4. `Metrics` — Prometheus HTTP counter/histogram
5. `Auth` — Bearer token (JWT или API key) через `MicahParks/keyfunc`

#### gRPC API

Сервис `NotificationService` (protobuf, `notification/v1`):
- `SendNotification` — отправить уведомление
- `GetNotification` — получить статус
- `SendBulkNotification` — массовая рассылка

#### WebSocket (`gorilla/websocket`)

`Hub` управляет соединениями per `user_id`. При новом подключении старое соединение вытесняется. InApp Worker читает из Kafka топик `notifications.inapp` и доставляет сообщения в hub.

### 4. Паттерн Outbox (`internal/infra/outbox`)

Решает проблему dual-write (запись в БД + публикация в Kafka):

```
┌──────────┐     транзакция      ┌───────────────┐
│  Service │ ─────────────────→  │   PostgreSQL   │
└──────────┘                     │  notifications │
                                 │  outbox_events │
                                 └───────┬───────┘
                                         │ polling 1s
                                 ┌───────▼───────┐
                                 │  Outbox Relay  │
                                 └───────┬───────┘
                                         │ publish
                                 ┌───────▼───────┐
                                 │     Kafka      │
                                 └───────────────┘
```

`Relay` каждую секунду читает `outbox_events WHERE processed_at IS NULL LIMIT 100`, публикует в Kafka, помечает как обработанные. Гарантирует at-least-once доставку.

### 5. Kafka топология

| Топик | Producer | Consumer |
|-------|----------|----------|
| `notifications.email` | Outbox Relay | EmailWorker |
| `notifications.sms` | Outbox Relay | SMSWorker |
| `notifications.push` | Outbox Relay | PushWorker |
| `notifications.inapp` | Outbox Relay | InAppWorker |
| `notifications.bulk` | BulkService | BulkWorker |
| `notifications.dlq` | Workers (при ошибке) | DLQWorker |
| `audit.events` | Workers | — |

### 6. Слой провайдеров (`internal/provider`)

#### Registry

Реестр провайдеров с поддержкой **failover по приоритету**. При регистрации провайдера указывается приоритет (1 = наивысший). `Get(channel)` возвращает провайдеров отсортированных по приоритету — worker перебирает их пока один не успешно отправит.

#### Circuit Breaker (`sony/gobreaker`)

`CBProvider` оборачивает любого провайдера. Настройки по умолчанию:
- Открывается после 5 последовательных ошибок
- Half-open через 30 секунд (1 пробный запрос)
- Состояние экспортируется в Prometheus gauge (`notifier_provider_cb_state`)

Зарегистрированные провайдеры:
- **Email**: SendGrid (`sendgrid-go`)
- **SMS**: Twilio, Vonage (failover)
- **Push**: Firebase FCM (`firebase.google.com/go/v4`)

### 7. Workers (`internal/worker`)

Каждый worker — Kafka consumer group с семантикой at-least-once:

**EmailWorker / SMSWorker / PushWorker** — единый паттерн:
1. Десериализовать `kafka.Message`
2. Рендерить шаблон если `template_id` задан
3. Отправить через `Registry` (failover по провайдерам)
4. При ошибке: `attempts++`, если `attempts >= max_attempts` → DLQ
5. Обновить `notification_channels` (статус, external_id, error_message)
6. Записать событие в ClickHouse (аналитика)

**DLQWorker** — читает `notifications.dlq`, делает последнюю попытку доставки. При исчерпании — `permanently_failed`.

**BulkWorker** — разворачивает `BulkMessage` в индивидуальные уведомления, публикует каждое в соответствующий топик, обновляет счётчики `bulk_jobs.sent/failed`.

**InAppWorker** — читает `notifications.inapp`, доставляет в Hub по `user_id`. Если пользователь не подключён — сообщение дропается (fire-and-forget для in-app).

### 8. Хранилища

#### PostgreSQL (`pgx/v5`)

Основное хранилище. Ключевые таблицы:

```sql
notifications           -- центральная таблица
notification_channels   -- запись по каждому каналу (с трекингом: sent_at, delivered_at, opened_at)
outbox_events           -- transactional outbox
templates               -- шаблоны с версионированием (UNIQUE type, channel, version)
user_preferences        -- glob-паттерны → каналы
user_quiet_hours        -- тихие часы (timezone + start/end TIME)
user_optouts            -- отписки по glob-паттерну
bulk_jobs               -- массовые рассылки
attachments             -- метаданные вложений
notification_attachments -- M2M
clients                 -- API клиенты (migration 003)
```

Индексы: `notifications(user_id, created_at DESC)`, `notifications(scheduled_at) WHERE status='scheduled'`, `notifications(bulk_id)`.

Pool: configurable `max_open_conns`, `max_idle_conns`, `conn_max_lifetime`.

#### Redis (`go-redis/v9`)

- **Идемпотентность**: `idempotency:{key}` → notification_id (TTL 24h), `SetNX`
- **Rate limiting**: `ratelimit:{user_id}` → counter (TTL = window)
- **Preferences cache**: `prefs:{user_id}` → JSON (TTL 5 min)
- **Distributed lock**: `scheduler:lock` (TTL 35s, leader election)

#### ClickHouse (`clickhouse-go/v2`)

Аналитическое хранилище событий доставки. Таблица `notification_events`:

```sql
event_time, notification_id, user_id, type,
channel, provider, status, latency_ms
```

Запись через `AsyncInsert` (неблокирующая). Используется SMS, Push, Email воркерами.

### 9. Observability

#### Метрики (Prometheus)

| Метрика | Тип | Лейблы |
|---------|-----|--------|
| `notifier_notifications_sent_total` | Counter | channel, type, priority, status |
| `notifier_notification_latency_seconds` | Histogram | channel, provider |
| `notifier_worker_queue_lag` | Gauge | topic, consumer_group |
| `notifier_worker_processing_duration_seconds` | Histogram | worker_type |
| `notifier_worker_errors_total` | Counter | worker_type |
| `notifier_provider_send_total` | Counter | provider, channel, status |
| `notifier_provider_latency_seconds` | Histogram | provider, channel |
| `notifier_provider_cb_state` | Gauge | provider (0=closed, 1=open, 2=half-open) |
| `notifier_http_requests_total` | Counter | method, path, status |
| `notifier_http_request_duration_seconds` | Histogram | method, path |

#### Трассировка (OpenTelemetry)

OTLP gRPC экспорт (опционально). Span создаётся в `notification.Send()` с атрибутами `user_id`, `type`, `priority`, `notification_id`. Middleware добавляет трассировку к HTTP и gRPC запросам.

#### Логирование (zap)

Структурированные JSON логи (production preset). Request ID пробрасывается через middleware.

### 10. Деплой (`deploy/`)

**Docker Compose** (`docker-compose.yml`) — локальная разработка с `air` (hot reload).

**Kubernetes** (`deploy/k8s/`):
- `api-deployment.yaml` — деплой API сервера
- `worker-deployment.yaml` — деплой воркеров
- `configmap.yaml` — конфигурация
- `keda-scaledobject.yaml` — **KEDA autoscaling** по Kafka consumer group lag

Два бинарника: `cmd/api/main.go` (HTTP + gRPC + outbox relay + inapp worker) и `cmd/worker/main.go` (email/sms/push/bulk/dlq workers).

---

## Поток данных: одиночное уведомление

```
Client
  │ POST /notifications
  ▼
HTTP Handler
  │ validate DTO → SendRequest
  ▼
NotificationService.Send()
  ├─ RateLimiter.Allow()          ← Redis
  ├─ Deduplicator.Check()         ← Redis
  ├─ Resolver.Resolve()           ← Redis cache → PostgreSQL
  ├─ Build Notification + Channels + OutboxEvents
  └─ store.CreateNotificationBundle() ── транзакция ──→ PostgreSQL
                                                        (notifications +
                                                         notification_channels +
                                                         outbox_events)
  │ response: notification_id
  ▼
Outbox Relay (polling 1s)
  └─ Publish to Kafka topic by channel
  ▼
Worker (Email / SMS / Push / InApp)
  ├─ Template render (if template_id)
  ├─ Provider.Send() via Registry  ← failover + circuit breaker
  ├─ Update notification_channels  → PostgreSQL
  └─ WriteEvent()                  → ClickHouse
```

## Поток данных: ошибка доставки

```
Worker
  └─ Provider.Send() → error
       │
       ├─ attempts < max_attempts → publish to DLQ (notifications.dlq)
       │
       └─ DLQWorker
            ├─ Provider.Send() → success → status=sent
            └─ Provider.Send() → error   → status=permanently_failed
```

---

## Ключевые архитектурные решения

### Transactional Outbox (vs. прямая публикация в Kafka)

**Проблема**: при прямой записи в Kafka после записи в БД — возможна потеря события при падении между двумя операциями.

**Решение**: `CreateNotificationBundle()` атомарно создаёт уведомление и события в outbox в одной транзакции. Relay публикует уже сохранённые события. Гарантия: уведомление либо будет доставлено, либо останется в outbox для повторной попытки.

### Fail-Open в RateLimiter и Deduplicator

При недоступности Redis rate limiter пропускает запрос (`true, err`). Приоритет доставки выше защиты от перегрузки — допустимо для уведомлений.

### Leader Election для Scheduler

Scheduler использует Redis `SET NX EX` для distributed lock. Только один pod в кластере активно тикает — предотвращает дублирование scheduled уведомлений без распределённой транзакции.

### Interface-first в Core

`NotificationService` зависит от интерфейсов `Deduplicator`, `ChannelResolver`, `RateLimiter` — не от конкретных реализаций. Это позволяет:
- Тестировать сервис с mock-зависимостями
- Подменять реализации (например Redis → in-memory для тестов)

### Provider Registry с Circuit Breaker

Failover прозрачен для воркеров: `Registry.Get(channel)` возвращает список провайдеров, воркер перебирает их в порядке приоритета. Circuit breaker предотвращает каскадные ошибки — при открытом CB запрос не уходит к внешнему провайдеру.

### KEDA Autoscaling

Воркеры масштабируются по Kafka consumer group lag — количество реплик растёт при накоплении очереди и уменьшается при её исчерпании. Это обеспечивает эластичность при пиковых нагрузках без избыточных ресурсов в спокойное время.

---

## Зависимости (ключевые)

| Категория | Библиотека |
|-----------|-----------|
| HTTP router | `go-chi/chi/v5` |
| gRPC | `google.golang.org/grpc` |
| WebSocket | `gorilla/websocket` |
| PostgreSQL | `jackc/pgx/v5` |
| Redis | `redis/go-redis/v9` |
| Kafka | `segmentio/kafka-go` |
| ClickHouse | `ClickHouse/clickhouse-go/v2` |
| S3 | `aws/aws-sdk-go-v2` |
| FCM (Push) | `firebase.google.com/go/v4` |
| Email | `sendgrid/sendgrid-go` |
| SMS | Twilio REST, Vonage (кастомные клиенты) |
| Circuit Breaker | `sony/gobreaker` |
| Glob matching | `gobwas/glob` |
| Tracing | `go.opentelemetry.io/otel` |
| Metrics | `prometheus/client_golang` |
| Logging | `go.uber.org/zap` |
| Config | `spf13/viper` |
| Validation | `go-playground/validator/v10` |
| Swagger | `swaggo/swag` + `swaggo/http-swagger` |
| JWT | `MicahParks/keyfunc` + `golang-jwt/jwt/v4` |

---

## Потенциальные улучшения

1. **Exactly-once семантика**: текущий at-least-once может привести к дублям при retry. Решение: idempotency key на уровне провайдера (если поддерживается).

2. **Backpressure для Outbox Relay**: при накоплении большой очереди в outbox 100 событий за тик может быть недостаточно. Адаптивный batch size или параллельная публикация.

3. **Dead letter monitoring**: нет алертинга на рост `permanently_failed`. Рекомендуется Prometheus alert по `notifier_notifications_sent_total{status="permanently_failed"}`.

4. **Template versioning в API**: нет endpoint для получения конкретной версии шаблона. БД поддерживает версионирование (UNIQUE type, channel, version), но API не экспонирует.

5. **InApp persistence**: сообщения для offline пользователей дропаются. Возможно хранение in-app сообщений в PostgreSQL с доставкой при следующем подключении.

6. **Scheduler jitter**: при нескольких подах в момент release lock мгновенно захватывается другим инстансом. Добавить случайный jitter при старте.

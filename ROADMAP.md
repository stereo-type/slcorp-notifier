# Дальнейший путь развития Notification Service

## Реализовано

- [x] **Outbox Pattern** — атомарная запись уведомлений + outbox-событий в одной транзакции; relay публикует в Kafka
- [x] **DLQ Consumer** — читает из notifications.dlq, повторяет попытки с exponential backoff, маркирует как permanently_failed
- [x] **Rate Limiting** — Redis sliding window (INCR + EXPIRE), HTTP 429 при превышении, 60 запросов/час по умолчанию
- [x] **ClickHouse analytics для SMS и Push** — EventWriter + writeEvent по образцу email worker



> Текущее состояние: все три фазы плана завершены. Ниже — честный взгляд на то,
> что осталось «за кадром» и куда двигаться дальше.

---

## 1. Технический долг из текущей реализации

### 1.1 Потеря тела сообщения при отложенной отправке

**Проблема.** Когда клиент создаёт scheduled-уведомление и передаёт `to`,
`subject`, `body_html`, `body_text` — эти поля нигде не сохраняются в БД.
Scheduler видит только `data` и `template_id`. Если шаблона нет, письмо
улетит пустым.

**Решение.** Хранить raw-контент в отдельной таблице `notification_content`
или в JSONB-поле `payload` в `notifications`. Альтернатива — требовать
`template_id` для всех scheduled-уведомлений и рендерить шаблон в момент
отправки.



# ВЫБИРАЮ:  JSONB

---

### ~~1.2 Двойная запись (Dual Write) без Outbox~~ ✅ РЕАЛИЗОВАНО

Transactional Outbox Pattern реализован:
- Таблица `outbox_events` (migration 000002)
- `CreateNotificationBundle` — атомарная запись в одной транзакции
- `outbox.Relay` — публикует в Kafka с интервалом 1 секунда

---

### ~~1.3 ClickHouse события только в email-воркере~~ ✅ РЕАЛИЗОВАНО

`EventWriter` + `WithEventWriter` + `writeEvent` добавлены в `sms/worker.go`
и `push/worker.go`. Оба воркера пишут события delivered/failed в ClickHouse.

---

### 1.4 Graceful shutdown воркеров

Текущие воркеры при отмене контекста прерывают обработку сразу. Если воркер
в середине `sendWithRetry` — сообщение будет перечитано при следующем старте
(at-least-once), но это создаёт дубли. Нужно дожидаться завершения текущего
сообщения перед остановкой.

---

### ~~1.5 DLQ без консьюмера~~ ✅ РЕАЛИЗОВАНО

`worker/dlq` реализован:
- N попыток повторной отправки с exponential backoff
- При исчерпании попыток — статус `permanently_failed`
- Добавлен `StatusPermanentlyFailed` в domain

---

### 1.6 Health check не проверяет Kafka

`/readyz` проверяет PostgreSQL и Redis, но не Kafka. При отвале брокера
сервис продолжит принимать запросы, которые тихо потеряются.

---

## 2. Недостающие функции из ТЗ

### ~~2.1 Rate Limiting (ТЗ 2.3)~~ ✅ РЕАЛИЗОВАНО

`core/ratelimit.Limiter` — Redis INCR + EXPIRE, 60/час по умолчанию.
Место интеграции — `notification.Service.Send`, HTTP 429 при превышении.

---

### 2.2 Slack / Webhook канал (ТЗ 2.2)

ТЗ явно упоминает Slack и Webhook как каналы доставки. Архитектура уже
готова — достаточно реализовать `Provider` интерфейс и `worker/webhook/`.

---

### 2.3 Частотные ограничения (Throttling)

Помимо rate limiting на пользователя, нужен глобальный throttle на провайдера
(SendGrid лимитирует запросы в секунду). Сейчас circuit breaker срабатывает
только на ошибки, не на rate limit ответы (HTTP 429).

---

### 2.4 Push: APNs (Apple Push)

Реализован только FCM. APNs нужен для iOS-пользователей. Библиотека:
`sideshow/apns2`.

---

## 3. Наблюдаемость

### 3.1 Grafana дашборды

Метрики уже экспортируются в Prometheus, но нет преднастроенных дашбордов.
Нужны как минимум:
- Throughput по каналам (email/sms/push)
- Error rate по провайдерам
- Circuit breaker state
- Kafka consumer lag
- Scheduler: сколько scheduled-уведомлений ожидает отправки

---

### 3.2 Алерты

Prometheus Alertmanager правила:
- `worker_errors_total` > порога за 5 минут
- Circuit breaker открыт > 2 минут
- Kafka lag > 1000 сообщений
- Scheduler backlog > 500 уведомлений

---

### 3.3 Structured logging correlation

Сейчас tracing (OTel) и logging (zap) живут независимо. Нужно добавлять
`trace_id` в каждый лог-запись через `zap.String("trace_id", span.SpanContext().TraceID().String())`.

---

## 4. Тестирование

### 4.1 Integration тесты

Все текущие тесты — unit с моками. Нет ни одного теста, который:
- Поднимает реальный PostgreSQL (testcontainers-go)
- Поднимает реальный Redis
- Отправляет HTTP запрос и проверяет запись в БД

Это главный риск: mock/prod расхождение.

---

### 4.2 Contract тесты для SDK

SDK тестируется против mock HTTP сервера, но не против реального API.
Pact или OpenAPI-валидация гарантируют, что SDK и сервер не разъедутся.

---

### 4.3 Load тесты

Нет базовых сценариев для k6 или vegeta. Не известно:
- Сколько RPS держит API под нагрузкой
- Где узкое место (PostgreSQL, Kafka, Redis)
- Как ведёт себя scheduler при 100k scheduled-уведомлений

---

## 5. Безопасность

### 5.1 Секреты не должны быть в конфиге

Сейчас `SENDGRID_API_KEY`, `POSTGRES_DSN` и т.д. передаются через env vars
напрямую. В production нужна интеграция с:
- HashiCorp Vault
- AWS Secrets Manager / GCP Secret Manager
- Kubernetes Secrets (с шифрованием at rest)

---

### 5.2 gRPC без аутентификации

gRPC-эндпоинт на порту 9090 принимает любые запросы без проверки
API-ключа. Нужен gRPC interceptor аналогичный HTTP middleware.

---

### 5.3 Audit Log

Каждый вызов `Send`, изменение настроек пользователя, изменение шаблона
должны писаться в `audit.events` (топик уже объявлен в `topics.go`, но
нигде не используется).

---

## 6. Масштабирование

### 6.1 KEDA для Bulk и Scheduler

Текущий `keda-scaledobject.yaml` охватывает только email/sms/push воркеры.
Bulk-воркер тоже должен скейлиться по `notifications.bulk` лагу.

Scheduler — особый случай: он должен быть singleton (leader election через
Redis или PostgreSQL advisory lock), иначе несколько реплик будут
дублировать отправки.

---

### 6.2 Партиционирование PostgreSQL

Таблица `notifications` через год вырастет до сотен миллионов строк.
Range partitioning по `created_at` (помесячно) + archival в S3 через
pg_partman.

---

### 6.3 Multi-region

Для глобального сервиса нужна:
- Репликация PostgreSQL (read replicas в других регионах)
- Kafka MirrorMaker 2 для cross-region репликации топиков
- GeoDNS для роутинга к ближайшему API-узлу

---

## 7. Developer Experience

### 7.1 Генерация OpenAPI клиентов

Swagger-spec уже есть (`docs/swagger.json`). Можно добавить `make generate`
который через `oapi-codegen` генерирует типизированный HTTP-клиент для
других языков (Python, TypeScript).

### 7.2 Примеры использования

Нет `examples/` директории. Минимум — `examples/send_email/main.go` с
использованием SDK. Идеально — docker-compose quickstart который в одну
команду поднимает всё и отправляет тестовое уведомление.

### 7.3 `sqlc` вместо raw SQL

Сейчас SQL-запросы разбросаны по store-файлам без типизации на уровне
компилятора. `sqlc` генерирует типизированные функции из `.sql` файлов —
ошибки в запросах ловятся до рантайма.

---

## Приоритеты

Если бы нужно было выбрать три вещи для немедленной реализации:

1. **Outbox Pattern** — без него возможна потеря уведомлений в production.
   Всё остальное — оптимизации.

2. **Integration тесты с testcontainers** — даёт уверенность что SQL,
   индексы и транзакции работают так, как ожидается.

3. **DLQ-консьюмер** — сейчас упавшие уведомления тихо умирают.
   Это первое, что заметит бизнес.

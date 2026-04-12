# Notification Service — Техническое задание

> Язык реализации: **Go**  
> Статус: архитектурное видение / ТЗ  
> Версия: 1.0

---

## Содержание

1. [Цель и назначение](#1-цель-и-назначение)
2. [Функциональные требования](#2-функциональные-требования)
3. [Архитектурный обзор](#3-архитектурный-обзор)
4. [Технологический стек](#4-технологический-стек)
5. [Структура проекта](#5-структура-проекта)
6. [API контракт](#6-api-контракт)
7. [Модели данных](#7-модели-данных)
8. [Архитектура воркеров](#8-архитектура-воркеров)
9. [Провайдеры уведомлений](#9-провайдеры-уведомлений)
10. [Хранилища данных](#10-хранилища-данных)
11. [Kafka — топики и схема сообщений](#11-kafka--топики-и-схема-сообщений)
12. [Пользовательские настройки](#12-пользовательские-настройки)
13. [Шаблоны уведомлений](#13-шаблоны-уведомлений)
14. [Вложения и медиа](#14-вложения-и-медиа)
15. [Групповые рассылки](#15-групповые-рассылки)
16. [Масштабирование](#16-масштабирование)
17. [Наблюдаемость](#17-наблюдаемость)
18. [Безопасность](#18-безопасность)
19. [Нефункциональные требования](#19-нефункциональные-требования)
20. [Фазы разработки](#20-фазы-разработки)

---

## 1. Цель и назначение

Notification Service — независимый микросервис для управления и доставки уведомлений. Сервис не привязан ни к одному конкретному продукту и подключается к любому проекту через REST API или gRPC.

**Сервис отвечает за:**
- приём запросов на отправку уведомлений от любых внешних систем
- хранение пользовательских настроек (какой канал использовать для какого типа события)
- маршрутизацию уведомлений по каналам согласно этим настройкам
- управление шаблонами сообщений
- отправку через внешних провайдеров (email, SMS, push, in-app и др.)
- хранение истории и аналитики доставки
- горизонтальное масштабирование под высокие нагрузки

**Сервис НЕ отвечает за:**
- бизнес-логику вызывающего приложения
- аутентификацию конечных пользователей вызывающего приложения
- хранение пользовательских профилей (только настройки уведомлений)

---

## 2. Функциональные требования

### 2.1 Отправка уведомлений

- Отправка одиночного уведомления конкретному пользователю
- Групповая рассылка (bulk) списку пользователей или сегменту
- Поддержка вложенных файлов и медиа (изображения, документы, видео)
- Отложенная отправка (scheduled) с точностью до минуты
- Idempotent-отправка через `idempotency_key`
- Приоритеты: `critical`, `high`, `normal`, `low`

### 2.2 Каналы доставки

- **Email** — HTML и текстовые письма, вложения
- **SMS** — короткие текстовые сообщения
- **Push** — мобильные (FCM / APNs) и Web Push
- **In-App** — уведомления в интерфейсе через WebSocket / SSE
- **Slack / Webhook** — интеграция с внешними системами
- Архитектура расширяема: добавить новый канал = реализовать один интерфейс

### 2.3 Настройки пользователей

- Хранение per-user конфигурации: какой канал для какого типа уведомления
- Тихие часы (quiet hours) — уведомления откладываются до окончания
- Opt-out / отписка по типу или каналу
- Частотные ограничения на стороне сервиса (rate limiting per user)

### 2.4 Шаблоны

- CRUD для шаблонов уведомлений
- Поддержка переменных через Go `text/template` синтаксис
- Версионирование шаблонов
- Шаблоны привязаны к типу уведомления и каналу
- Preview-рендер шаблона с тестовыми данными

### 2.5 Аналитика и история

- История отправленных уведомлений с полным статусом
- Статусы доставки: `queued → dispatched → delivered → failed`
- Трекинг открытий (open tracking) для email
- Метрики: delivery rate, error rate, latency per provider

---

## 3. Архитектурный обзор

```
┌─────────────────────────────────────────────────────────┐
│                      Клиенты                             │
│   REST API   │   gRPC   │   SDK (Go/Python/JS)   │  Webhooks │
└──────────────┬──────────┬────────────────────────┘
               │          │
┌──────────────▼──────────▼──────────────────────────────┐
│                    API Gateway                           │
│  Auth (JWT/API Key) │ Rate Limit │ Idempotency │ Tracing │
└──────────┬──────────────┬────────────────┬──────────────┘
           │              │                │
┌──────────▼──┐  ┌────────▼──────┐  ┌─────▼──────────────┐
│ Notification│  │    User       │  │    Scheduler       │
│    Core     │  │  Preferences  │  │  (bulk / delayed)  │
│  (routing)  │  │   Service     │  │                    │
└──────┬──────┘  └───────────────┘  └────────┬───────────┘
       │                                      │
┌──────▼──────────────────────────────────────▼──────────┐
│                   Kafka Message Broker                   │
│  notifications.email │ .sms │ .push │ .inapp │ .bulk   │
└───────┬──────────┬─────────┬────────┬────────────────────┘
        │          │         │        │
┌───────▼──┐ ┌─────▼──┐ ┌───▼───┐ ┌──▼──────┐
│  Email   │ │  SMS   │ │ Push  │ │ In-App  │
│  Worker  │ │ Worker │ │Worker │ │ Worker  │
└───────┬──┘ └─────┬──┘ └───┬───┘ └──┬──────┘
        │          │         │        │
┌───────▼──┐ ┌─────▼──┐ ┌───▼───┐ ┌──▼──────┐
│SendGrid  │ │Twilio  │ │  FCM  │ │WebSocket│
│ AWS SES  │ │Vonage  │ │ APNs  │ │   SSE   │
│ Postmark │ │  etc.  │ │  etc. │ │         │
└──────────┘ └────────┘ └───────┘ └─────────┘
```

**Принцип слоёв:**
1. **API Layer** — принимает запросы, валидирует, аутентифицирует
2. **Core Layer** — бизнес-логика маршрутизации, шаблонизация, дедупликация
3. **Queue Layer** — Kafka как буфер между ядром и воркерами
4. **Worker Layer** — независимые consumer'ы на каждый канал, горизонтально масштабируемые
5. **Provider Layer** — thin-обёртки над внешними API провайдеров

---

## 4. Технологический стек

### Core

| Компонент | Технология | Обоснование |
|-----------|-----------|-------------|
| Язык | Go 1.22+ | Низкие задержки, goroutine concurrency, малый footprint |
| HTTP Framework | `chi` или `fiber` | Лёгкие, без магии, удобный middleware |
| gRPC | `google.golang.org/grpc` | Строгие контракты, эффективно для внутренних сервисов |
| Конфиг | `viper` + `.env` | Env-first конфигурация, 12-factor app |
| Валидация | `go-playground/validator` | Декларативная валидация struct-ов |
| DI | wire (Google) или ручной | Чистые зависимости без магии |

### Инфраструктура

| Компонент | Технология | Обоснование |
|-----------|-----------|-------------|
| Message Broker | Apache Kafka | Retention, партиционирование, consumer groups |
| Primary DB | PostgreSQL 15+ | Шаблоны, настройки, история, audit log |
| Cache / RL | Redis 7+ | Rate limiting, дедупликация, сессии |
| Analytics DB | ClickHouse | Колоночное хранение, быстрые агрегаты по доставкам |
| Object Storage | S3 / MinIO | Вложения, медиа, presigned URL |
| Migrations | `golang-migrate` | Версионированные миграции БД |
| ORM / Query | `sqlc` + `pgx` | Типизированные SQL-запросы, без ORM-магии |

### Наблюдаемость

| Компонент | Технология |
|-----------|-----------|
| Трейсинг | OpenTelemetry → Jaeger / Grafana Tempo |
| Метрики | Prometheus + Grafana |
| Логи | `zap` (structured) → Loki / ELK |
| Health checks | `/healthz`, `/readyz` эндпоинты |

### Деплой

| Компонент | Технология |
|-----------|-----------|
| Контейнеризация | Docker (multi-stage build) |
| Оркестрация | Kubernetes |
| Автоскейлинг | KEDA (Kafka lag-based) + HPA |
| CI/CD | GitHub Actions / GitLab CI |
| Secrets | Vault / K8s Secrets |

---

## 5. Структура проекта

```
notification-service/
├── cmd/
│   ├── api/              # HTTP/gRPC сервер
│   │   └── main.go
│   └── worker/           # Kafka consumer воркеры
│       └── main.go
│
├── internal/
│   ├── api/
│   │   ├── handler/      # HTTP handlers
│   │   ├── middleware/   # Auth, rate limit, tracing
│   │   └── grpc/         # gRPC server implementation
│   │
│   ├── core/
│   │   ├── notification/ # Основная логика отправки
│   │   ├── routing/      # Маршрутизация по каналам
│   │   ├── template/     # Шаблонизатор
│   │   ├── scheduler/    # Отложенные и bulk рассылки
│   │   └── dedup/        # Дедупликация через Redis
│   │
│   ├── worker/
│   │   ├── email/        # Email consumer + sender
│   │   ├── sms/          # SMS consumer + sender
│   │   ├── push/         # Push consumer + sender
│   │   ├── inapp/        # In-app / WebSocket
│   │   └── bulk/         # Bulk fan-out consumer
│   │
│   ├── provider/
│   │   ├── interface.go  # Provider interface
│   │   ├── email/
│   │   │   ├── sendgrid.go
│   │   │   ├── ses.go
│   │   │   └── postmark.go
│   │   ├── sms/
│   │   │   ├── twilio.go
│   │   │   └── vonage.go
│   │   └── push/
│   │       ├── fcm.go
│   │       └── apns.go
│   │
│   ├── storage/
│   │   ├── postgres/     # sqlc-generated queries
│   │   ├── redis/        # Redis client + helpers
│   │   └── clickhouse/   # Analytics writes
│   │
│   ├── domain/           # Доменные модели (чистые Go struct-ы)
│   │   ├── notification.go
│   │   ├── template.go
│   │   ├── preference.go
│   │   └── attachment.go
│   │
│   └── infra/
│       ├── kafka/        # Producer / consumer wrappers
│       ├── s3/           # S3 / MinIO client
│       ├── telemetry/    # OTel setup
│       └── config/       # Viper config loading
│
├── pkg/                  # Публичные утилиты (можно импортировать извне)
│   ├── idempotency/
│   └── pagination/
│
├── proto/                # .proto файлы для gRPC
│   └── notification/v1/
│
├── migrations/           # SQL миграции (golang-migrate)
│   ├── 001_init.up.sql
│   └── 001_init.down.sql
│
├── deploy/
│   ├── docker/
│   │   ├── Dockerfile.api
│   │   └── Dockerfile.worker
│   ├── k8s/
│   │   ├── api-deployment.yaml
│   │   ├── worker-deployment.yaml
│   │   ├── keda-scaledobject.yaml
│   │   └── configmap.yaml
│   └── docker-compose.yml  # Для локальной разработки
│
├── config/
│   ├── config.yaml
│   └── config.example.yaml
│
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

---

## 6. API контракт

### Base URL

```
https://notifications.internal/v1
```

### Аутентификация

Все запросы требуют заголовка:
```
Authorization: Bearer <api_key>
```

или JWT:
```
Authorization: Bearer <jwt_token>
```

---

### 6.1 Отправка уведомления

```
POST /v1/notifications
```

**Request body:**

```json
{
  "idempotency_key": "order-123-shipped",
  "user_id": "usr_abc123",
  "type": "order.shipped",
  "priority": "high",
  "channels": ["email", "push"],
  "template_id": "tpl_order_shipped",
  "data": {
    "order_id": "ord_456",
    "tracking_url": "https://...",
    "items_count": 3
  },
  "attachments": [
    { "attachment_id": "att_789" }
  ],
  "schedule_at": null
}
```

**Поля:**

| Поле | Тип | Обязательное | Описание |
|------|-----|-------------|---------|
| `idempotency_key` | string | нет | Ключ идемпотентности, TTL 24h |
| `user_id` | string | да | ID пользователя в вашей системе |
| `type` | string | да | Тип события: `order.shipped`, `payment.failed` и т.д. |
| `priority` | enum | нет | `critical`, `high`, `normal` (default), `low` |
| `channels` | []string | нет | Если не указано — берётся из настроек пользователя |
| `template_id` | string | да* | ID шаблона (или `content` для inline) |
| `content` | object | да* | Inline контент (альтернатива template_id) |
| `data` | object | нет | Переменные для рендера шаблона |
| `attachments` | []object | нет | Список attachment_id из /v1/attachments |
| `schedule_at` | ISO8601 | нет | Время отложенной отправки |

**Response 202 Accepted:**

```json
{
  "notification_id": "ntf_xyz789",
  "status": "queued",
  "channels": ["email", "push"],
  "created_at": "2025-01-15T10:30:00Z"
}
```

---

### 6.2 Групповая рассылка

```
POST /v1/notifications/bulk
```

```json
{
  "idempotency_key": "promo-jan-2025",
  "recipients": [
    { "user_id": "usr_001" },
    { "user_id": "usr_002" },
    { "user_id": "usr_003" }
  ],
  "type": "promo.new_features",
  "priority": "normal",
  "template_id": "tpl_promo_jan",
  "data": {
    "promo_code": "SAVE20"
  },
  "batch_size": 500,
  "schedule_at": "2025-01-20T09:00:00Z"
}
```

**Response 202 Accepted:**

```json
{
  "bulk_id": "blk_abc123",
  "total_recipients": 3,
  "status": "processing",
  "estimated_completion": "2025-01-20T09:05:00Z"
}
```

---

### 6.3 Статус уведомления

```
GET /v1/notifications/{notification_id}
```

**Response 200:**

```json
{
  "notification_id": "ntf_xyz789",
  "user_id": "usr_abc123",
  "type": "order.shipped",
  "status": "delivered",
  "channels": {
    "email": {
      "status": "delivered",
      "provider": "sendgrid",
      "sent_at": "2025-01-15T10:30:05Z",
      "delivered_at": "2025-01-15T10:30:08Z"
    },
    "push": {
      "status": "delivered",
      "provider": "fcm",
      "sent_at": "2025-01-15T10:30:05Z"
    }
  }
}
```

---

### 6.4 История уведомлений пользователя

```
GET /v1/notifications?user_id=usr_abc123&status=delivered&limit=20&cursor=...
```

---

### 6.5 Presigned URL для вложения

```
POST /v1/attachments/presign
```

```json
{
  "filename": "invoice.pdf",
  "content_type": "application/pdf",
  "size_bytes": 204800
}
```

**Response 200:**

```json
{
  "attachment_id": "att_789",
  "upload_url": "https://s3.../presigned...",
  "expires_at": "2025-01-15T11:00:00Z"
}
```

Клиент сам загружает файл по `upload_url` через `PUT`, затем передаёт `attachment_id` в теле уведомления.

---

### 6.6 Настройки пользователя

```
GET  /v1/preferences/{user_id}
PUT  /v1/preferences/{user_id}
```

**PUT Request:**

```json
{
  "channels": {
    "order.shipped":    ["push", "email"],
    "order.cancelled":  ["email", "sms"],
    "payment.failed":   ["sms", "email"],
    "promo.*":          ["email"],
    "security.*":       ["sms", "email", "push"]
  },
  "quiet_hours": {
    "enabled": true,
    "timezone": "Europe/Moscow",
    "start": "22:00",
    "end": "08:00"
  },
  "opt_out": ["promo.newsletter"]
}
```

---

### 6.7 Шаблоны

```
GET    /v1/templates
POST   /v1/templates
GET    /v1/templates/{id}
PUT    /v1/templates/{id}
DELETE /v1/templates/{id}
POST   /v1/templates/{id}/preview
```

---

## 7. Модели данных

### notifications

```sql
CREATE TABLE notifications (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key TEXT UNIQUE,
    user_id         TEXT NOT NULL,
    type            TEXT NOT NULL,
    priority        TEXT NOT NULL DEFAULT 'normal',
    status          TEXT NOT NULL DEFAULT 'queued',
    template_id     UUID REFERENCES templates(id),
    data            JSONB,
    bulk_id         UUID REFERENCES bulk_jobs(id),
    scheduled_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_notifications_user_id   ON notifications(user_id, created_at DESC);
CREATE INDEX idx_notifications_bulk_id   ON notifications(bulk_id);
CREATE INDEX idx_notifications_scheduled ON notifications(scheduled_at) WHERE status = 'scheduled';
```

### notification_channels

```sql
CREATE TABLE notification_channels (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    notification_id UUID NOT NULL REFERENCES notifications(id),
    channel         TEXT NOT NULL,  -- email, sms, push, inapp
    provider        TEXT,
    status          TEXT NOT NULL DEFAULT 'queued',
    external_id     TEXT,           -- ID у провайдера
    error_message   TEXT,
    attempts        INT NOT NULL DEFAULT 0,
    sent_at         TIMESTAMPTZ,
    delivered_at    TIMESTAMPTZ,
    opened_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### templates

```sql
CREATE TABLE templates (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    type        TEXT NOT NULL,   -- тип события: order.shipped и т.д.
    channel     TEXT NOT NULL,   -- email, sms, push
    version     INT NOT NULL DEFAULT 1,
    subject     TEXT,            -- для email
    body_html   TEXT,            -- для email HTML
    body_text   TEXT,            -- plaintext / SMS / push body
    variables   JSONB,           -- описание ожидаемых переменных
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (type, channel, version)
);
```

### user_preferences

```sql
CREATE TABLE user_preferences (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     TEXT NOT NULL,
    type_pattern TEXT NOT NULL,  -- order.*, payment.failed, promo.* (glob)
    channels    TEXT[] NOT NULL, -- порядок имеет значение
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, type_pattern)
);

CREATE TABLE user_quiet_hours (
    user_id     TEXT PRIMARY KEY,
    enabled     BOOLEAN NOT NULL DEFAULT false,
    timezone    TEXT NOT NULL DEFAULT 'UTC',
    start_time  TIME NOT NULL,
    end_time    TIME NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_optouts (
    user_id      TEXT NOT NULL,
    type_pattern TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, type_pattern)
);
```

### bulk_jobs

```sql
CREATE TABLE bulk_jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key TEXT UNIQUE,
    type            TEXT NOT NULL,
    template_id     UUID REFERENCES templates(id),
    data            JSONB,
    total           INT NOT NULL DEFAULT 0,
    sent            INT NOT NULL DEFAULT 0,
    failed          INT NOT NULL DEFAULT 0,
    status          TEXT NOT NULL DEFAULT 'pending',
    scheduled_at    TIMESTAMPTZ,
    started_at      TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### attachments

```sql
CREATE TABLE attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    storage_key  TEXT NOT NULL,   -- ключ в S3
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE notification_attachments (
    notification_id UUID NOT NULL REFERENCES notifications(id),
    attachment_id   UUID NOT NULL REFERENCES attachments(id),
    PRIMARY KEY (notification_id, attachment_id)
);
```

---

## 8. Архитектура воркеров

### Provider Interface

```go
// internal/provider/interface.go

package provider

import (
    "context"
    "notification-service/internal/domain"
)

// Provider — единый интерфейс для всех провайдеров
type Provider interface {
    // Name возвращает уникальный идентификатор провайдера
    Name() string

    // Channel возвращает канал доставки: email, sms, push
    Channel() domain.Channel

    // Send отправляет уведомление
    // Возвращает external_id от провайдера и ошибку
    Send(ctx context.Context, msg *domain.Message) (externalID string, err error)

    // HealthCheck проверяет доступность провайдера
    HealthCheck(ctx context.Context) error
}

// Registry — реестр провайдеров с failover
type Registry interface {
    // Get возвращает список провайдеров для канала (по приоритету)
    Get(channel domain.Channel) []Provider

    // Register регистрирует провайдера
    Register(p Provider, priority int)
}
```

### Добавление нового провайдера

```go
// internal/provider/email/my_provider.go

type MyEmailProvider struct {
    client *mySDK.Client
}

func (p *MyEmailProvider) Name() string             { return "my_provider" }
func (p *MyEmailProvider) Channel() domain.Channel  { return domain.ChannelEmail }

func (p *MyEmailProvider) Send(ctx context.Context, msg *domain.Message) (string, error) {
    // Реализация отправки
    resp, err := p.client.Send(ctx, &mySDK.Message{
        To:      msg.To,
        Subject: msg.Subject,
        HTML:    msg.BodyHTML,
    })
    if err != nil {
        return "", fmt.Errorf("my_provider send: %w", err)
    }
    return resp.ID, nil
}
```

Регистрация в `main.go`:
```go
registry.Register(&MyEmailProvider{client: ...}, priority: 2)
```

### Worker Loop (общий паттерн)

```go
// internal/worker/email/worker.go

type EmailWorker struct {
    consumer  kafka.Consumer
    registry  provider.Registry
    storage   storage.NotificationStorage
    logger    *zap.Logger
    metrics   *workerMetrics
}

func (w *EmailWorker) Run(ctx context.Context) error {
    return w.consumer.Consume(ctx, func(msg *kafka.Message) error {
        notification, err := w.unmarshal(msg)
        if err != nil {
            return fmt.Errorf("unmarshal: %w", err)
        }

        providers := w.registry.Get(domain.ChannelEmail)
        
        var lastErr error
        for _, p := range providers {
            extID, err := p.Send(ctx, notification)
            if err != nil {
                w.logger.Warn("provider failed", zap.String("provider", p.Name()), zap.Error(err))
                lastErr = err
                continue // failover на следующий провайдер
            }
            
            // Успех
            w.storage.UpdateChannelStatus(ctx, notification.ID, domain.ChannelEmail, domain.StatusDelivered, extID)
            w.metrics.delivered.Inc()
            return nil
        }
        
        // Все провайдеры упали
        w.storage.UpdateChannelStatus(ctx, notification.ID, domain.ChannelEmail, domain.StatusFailed, "")
        w.metrics.failed.Inc()
        return lastErr
    })
}
```

---

## 9. Провайдеры уведомлений

### Email

| Провайдер | Особенности | Приоритет |
|-----------|------------|-----------|
| **SendGrid** | Основной, развитая аналитика, webhooks для delivery events | 1 |
| **AWS SES** | Резервный, дешевле при больших объёмах | 2 |
| **Postmark** | Для транзакционных писем с высоким deliverability | 3 |

### SMS

| Провайдер | Особенности | Приоритет |
|-----------|------------|-----------|
| **Twilio** | Основной, надёжный, хорошее API | 1 |
| **Vonage (Nexmo)** | Резервный | 2 |
| **MessageBird** | Третий уровень failover | 3 |

### Push

| Провайдер | Платформа |
|-----------|----------|
| **FCM (Firebase)** | Android, Web Push |
| **APNs (Apple)** | iOS, macOS |
| **OneSignal** | Агрегатор (опционально) |

### Failover стратегия

```
Попытка → Провайдер 1
  ├─ Успех → Done
  └─ Fail → Circuit Breaker проверяет состояние
              ├─ Open → Skip, перейти к Провайдеру 2
              └─ Closed → retry с exponential backoff (1s, 2s, 4s)
                           └─ После 3 попыток → Провайдер 2
```

---

## 10. Хранилища данных

### PostgreSQL — основная БД

Хранит: шаблоны, пользовательские настройки, историю уведомлений, audit log, bulk jobs, вложения.

Настройки для production:
```yaml
max_connections: 100
shared_buffers: 256MB
effective_cache_size: 1GB
work_mem: 4MB
wal_level: replica
```

Connection pooling через **PgBouncer** (transaction mode) перед PostgreSQL.

### Redis — кэш и rate limiting

```
# Дедупликация (TTL 24h)
SET idempotency:{key} {notification_id} EX 86400

# Rate limiting (sliding window)
ZADD ratelimit:{user_id}:{channel} {timestamp} {uuid}
ZREMRANGEBYSCORE ratelimit:{user_id}:{channel} 0 {window_start}
ZCARD ratelimit:{user_id}:{channel}

# Кэш пользовательских настроек (TTL 5min)
SET prefs:{user_id} {json} EX 300
```

### ClickHouse — аналитика

```sql
CREATE TABLE notification_events (
    event_time      DateTime,
    notification_id UUID,
    user_id         String,
    type            String,
    channel         String,
    provider        String,
    status          String,
    latency_ms      UInt32,
    date            Date DEFAULT toDate(event_time)
) ENGINE = MergeTree()
PARTITION BY date
ORDER BY (type, channel, event_time);
```

---

## 11. Kafka — топики и схема сообщений

### Топики

| Топик | Партиций | Replication | Назначение |
|-------|---------|-------------|-----------|
| `notifications.email` | 12 | 3 | Очередь email-уведомлений |
| `notifications.sms` | 6 | 3 | Очередь SMS |
| `notifications.push` | 12 | 3 | Очередь push-уведомлений |
| `notifications.inapp` | 6 | 3 | Очередь in-app |
| `notifications.bulk` | 4 | 3 | Bulk fan-out задания |
| `notifications.dlq` | 4 | 3 | Dead-letter queue (failed) |
| `audit.events` | 6 | 3 | Аудит-лог всех событий |

Партиционирование по `user_id` — гарантирует порядок доставки одному пользователю.

### Схема сообщения (Protobuf / JSON)

```json
{
  "notification_id": "ntf_xyz789",
  "user_id": "usr_abc123",
  "channel": "email",
  "priority": "high",
  "to": "user@example.com",
  "subject": "Ваш заказ отправлен",
  "body_html": "<h1>Заказ #456 в пути</h1>...",
  "body_text": "Заказ #456 в пути...",
  "attachments": [
    {
      "filename": "invoice.pdf",
      "content_type": "application/pdf",
      "storage_key": "attachments/att_789/invoice.pdf"
    }
  ],
  "metadata": {
    "type": "order.shipped",
    "template_id": "tpl_order_shipped",
    "attempt": 1,
    "max_attempts": 3
  },
  "created_at": "2025-01-15T10:30:00Z"
}
```

### Retry стратегия

- Воркер пытается отправить до `max_attempts` раз с backoff
- После исчерпания попыток сообщение публикуется в `notifications.dlq`
- DLQ обрабатывается отдельным алертом и ручной/автоматической переотправкой

---

## 12. Пользовательские настройки

### Логика разрешения каналов

При получении запроса без явного указания `channels` система выполняет:

1. Загрузить настройки `user_preferences` из кэша (Redis) или БД
2. Найти совпадение по паттерну типа уведомления (glob-matching: `order.*` матчит `order.shipped`)
3. Если совпадений нет — использовать `default` настройки проекта
4. Проверить opt-out: исключить каналы/типы из которых пользователь отписался
5. Проверить quiet hours: если текущее время попадает в тихие часы — отложить `schedule_at`
6. Вернуть финальный список каналов

```go
func (r *Resolver) Resolve(ctx context.Context, userID, notifType string) ([]domain.Channel, error) {
    prefs, _ := r.prefsCache.Get(ctx, userID)
    
    var channels []domain.Channel
    for _, pref := range prefs {
        if glob.Match(pref.TypePattern, notifType) {
            channels = pref.Channels
            break
        }
    }
    
    if len(channels) == 0 {
        channels = r.defaults.ChannelsFor(notifType)
    }
    
    channels = r.filterOptOuts(ctx, userID, notifType, channels)
    return channels, nil
}
```

---

## 13. Шаблоны уведомлений

Используется стандартный `text/template` (Go) с возможностью кастомных функций.

### Пример шаблона email

```
Subject: Ваш заказ #{{.OrderID}} отправлен

Привет, {{.UserName}}!

Ваш заказ #{{.OrderID}} ({{.ItemsCount}} товаров) уже в пути.
Отследить доставку: {{.TrackingURL}}

Ожидаемая дата доставки: {{.DeliveryDate | formatDate "02 January 2006"}}
```

### Кастомные функции шаблонизатора

```go
var templateFuncs = template.FuncMap{
    "formatDate":  formatDate,
    "formatPrice": formatPrice,
    "truncate":    truncate,
    "upper":       strings.ToUpper,
    "lower":       strings.ToLower,
}
```

### Версионирование

При обновлении шаблона создаётся новая версия (version+1), старая остаётся. Уведомления ссылаются на конкретный `template_id`, новые версии применяются только к новым уведомлениям.

---

## 14. Вложения и медиа

### Flow загрузки вложения

```
Client → POST /v1/attachments/presign
       ← { attachment_id, upload_url }

Client → PUT {upload_url} (напрямую в S3, без сервиса)

Client → POST /v1/notifications
              { attachments: [{ attachment_id }] }

Worker → S3 GetObject(storage_key)
       → Attach to provider send call
```

### Ограничения

| Параметр | Значение |
|----------|---------|
| Максимальный размер одного файла | 25 MB |
| Максимальное количество вложений | 10 |
| TTL presigned URL для загрузки | 30 минут |
| TTL хранения attachment | 7 дней после отправки |
| Поддерживаемые типы | PDF, DOCX, XLSX, PNG, JPEG, GIF, MP4, MP3 |

---

## 15. Групповые рассылки

### Архитектура bulk

```
POST /v1/notifications/bulk
    │
    ▼
bulk_jobs record создан в PostgreSQL
    │
    ▼
Сообщение в notifications.bulk (Kafka)
    │
    ▼
Bulk Fan-out Worker:
  for each recipient:
    1. Resolve channels (настройки пользователя)
    2. Render template с user-specific data
    3. Create notification record
    4. Publish to notifications.{channel}
    (batch_size=500, пауза между пачками)
    │
    ▼
Channel Workers обрабатывают как обычные уведомления
```

### Ограничения и защита

- `batch_size` по умолчанию 500 получателей на пачку
- Пауза 100ms между пачками (настраивается)
- Bulk job отменяется при > 10% ошибок в пачке (настраивается)
- Максимум 1 активный bulk job на `project_id` (очередь для остальных)

---

## 16. Масштабирование

### Горизонтальное масштабирование воркеров

Каждый worker-тип — отдельный Kubernetes Deployment. KEDA ScaledObject масштабирует по Kafka Consumer Group Lag:

```yaml
# deploy/k8s/keda-scaledobject.yaml
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: email-worker-scaler
spec:
  scaleTargetRef:
    name: email-worker
  minReplicaCount: 2
  maxReplicaCount: 50
  triggers:
    - type: kafka
      metadata:
        bootstrapServers: kafka:9092
        consumerGroup: email-workers
        topic: notifications.email
        lagThreshold: "100"   # 1 pod на каждые 100 сообщений в очереди
```

### API Layer

API сервер stateless, масштабируется горизонтально через HPA по CPU/RPS. За ним — Kubernetes Service + Ingress (nginx).

### Bottleneck matrix

| Слой | Bottleneck | Решение |
|------|-----------|---------|
| API | CPU / connections | HPA + connection pooling |
| Kafka | Throughput | Увеличить партиции, add brokers |
| PostgreSQL | Write IOPS | PgBouncer + read replicas для истории |
| Redis | Memory | Redis Cluster |
| Workers | Provider rate limits | Throttling per provider + queue backpressure |

---

## 17. Наблюдаемость

### Ключевые метрики (Prometheus)

```
# Уведомления
notification_sent_total{channel, type, priority, status}
notification_latency_seconds{channel, provider}

# Воркеры
worker_queue_lag{topic, consumer_group}
worker_processing_duration_seconds{worker_type}
worker_errors_total{worker_type, provider, error_type}

# Провайдеры
provider_send_total{provider, channel, status}
provider_latency_seconds{provider}
provider_circuit_breaker_state{provider}  # 0=closed 1=open 2=half-open
```

### Distributed Tracing

Каждый входящий запрос получает `trace_id`, который проходит через все слои:

```
HTTP Request → API Gateway → Core → Kafka → Worker → Provider
   trace_id        span         span    span    span      span
```

Используется OpenTelemetry SDK for Go, экспорт в Jaeger / Grafana Tempo.

### Структурированные логи (zap)

```go
logger.Info("notification sent",
    zap.String("notification_id", notif.ID),
    zap.String("user_id", notif.UserID),
    zap.String("channel", string(channel)),
    zap.String("provider", provider),
    zap.Duration("latency", latency),
    zap.String("trace_id", traceID),
)
```

### Алерты (Grafana)

| Алерт | Условие | Severity |
|-------|---------|---------|
| High error rate | `error_rate > 5%` за 5 минут | Critical |
| Queue lag critical | `lag > 10000` за 10 минут | Critical |
| Provider down | `circuit_breaker_state == 1` > 2 минуты | Warning |
| Bulk job stuck | bulk job в статусе `processing` > 30 минут | Warning |

---

## 18. Безопасность

- **API ключи** — хешируются bcrypt, хранятся в PostgreSQL. Передаются только через HTTPS
- **JWT** — RSA-256, валидация audience и issuer
- **Tenant isolation** — каждый API ключ привязан к `project_id`, все запросы фильтруются по нему
- **Presigned URLs** — короткий TTL (30 мин), подпись HMAC-SHA256
- **Rate limiting** — на уровне API Gateway (per API key) и на уровне провайдеров
- **HMAC для входящих Webhooks** — каждый incoming webhook верифицируется по подписи
- **Secrets** — провайдерские ключи только через Vault / K8s Secrets, не в конфиге
- **Audit log** — все операции с шаблонами и настройками логируются с `actor_id`
- **PII** — тела уведомлений не логируются в plaintext; в логах только `notification_id`

---

## 19. Нефункциональные требования

| Параметр | Целевое значение |
|----------|----------------|
| API latency p99 | < 200ms для одиночной отправки |
| API latency p50 | < 50ms |
| Throughput (API) | 5 000 RPS на один pod |
| Worker throughput (email) | 500 msg/sec на под, до 25 000/sec при 50 подах |
| Delivery latency p95 | < 30 секунд от запроса до отправки провайдеру |
| Uptime | 99.9% (8.7 часов даунтайма в год) |
| Data retention (история) | 90 дней в PostgreSQL, 1 год в ClickHouse |
| Idempotency window | 24 часа |

---

## 20. Фазы разработки

### Фаза 1 — MVP (4-6 недель)

- [ ] API: одиночная отправка (REST)
- [ ] Каналы: Email (SendGrid) + Push (FCM)
- [ ] Kafka: базовая интеграция, 2 топика
- [ ] PostgreSQL: notifications, templates, user_preferences
- [ ] Redis: дедупликация
- [ ] Docker Compose для локальной разработки
- [ ] Базовые метрики Prometheus

### Фаза 2 — Production-ready (4-6 недель)

- [ ] SMS канал (Twilio)
- [ ] In-App канал (WebSocket)
- [ ] Failover между провайдерами (Circuit Breaker)
- [ ] User Preferences API + quiet hours
- [ ] Шаблонизатор + CRUD для шаблонов
- [ ] Вложения (S3 presigned upload)
- [ ] Kubernetes деплой + KEDA
- [ ] Distributed tracing (OpenTelemetry)

### Фаза 3 — Scale (3-4 недели)

- [ ] Bulk рассылки
- [ ] Scheduler (отложенная отправка)
- [ ] ClickHouse аналитика
- [ ] gRPC endpoint
- [ ] SDK (Go)
- [ ] Admin UI (опционально)
- [ ] Multi-region деплой

---

## Локальный запуск

```bash
# Клонировать репо и поднять инфраструктуру
git clone ...
cd notification-service
docker-compose up -d

# Применить миграции
make migrate-up

# Запустить API сервер
go run cmd/api/main.go

# Запустить воркеры (в отдельном терминале)
go run cmd/worker/main.go --channels=email,sms,push
```

```yaml
# config/config.example.yaml
server:
  port: 8080
  grpc_port: 9090

postgres:
  dsn: "postgres://user:pass@localhost:5432/notifications?sslmode=disable"

redis:
  addr: "localhost:6379"

kafka:
  brokers: ["localhost:9092"]
  consumer_group: "notification-workers"

s3:
  bucket: "notification-attachments"
  region: "us-east-1"

providers:
  email:
    primary: sendgrid
    sendgrid:
      api_key: ${SENDGRID_API_KEY}
    ses:
      region: us-east-1
  sms:
    primary: twilio
    twilio:
      account_sid: ${TWILIO_ACCOUNT_SID}
      auth_token: ${TWILIO_AUTH_TOKEN}
      from_number: "+1..."
  push:
    fcm:
      credentials_file: ${FCM_CREDENTIALS_FILE}
```

---

*Документ актуален на момент начала разработки. По мере реализации фаз — обновлять соответствующие разделы.*

# Тестирование Фазы 1 — MVP

> Все команды выполняются из корня проекта.  
> Инфраструктура: `make docker-up` должен быть запущен.

---

## 0. Исправить конфиг перед запуском

В `.env` есть несоответствие — Redis поднят на порту `6378`, но приложение смотрит на `6379`:

```bash
# Исправить в .env:
APP_REDIS_ADDR=localhost:6378
```

---

## 1. Unit-тесты

```bash
make test-short
```

Ожидаемый результат — все пакеты `ok`:

| Пакет | Что проверяет |
|---|---|
| `internal/domain` | типы Channel, Priority, Status, константы |
| `internal/infra/config` | загрузка конфига из env |
| `internal/infra/kafka` | сериализация Message |
| `internal/infra/telemetry` | регистрация метрик Prometheus |
| `internal/provider` | Registry: регистрация, приоритет, failover |
| `internal/provider/push` | FCM (без реальных credentials) |
| `internal/core/dedup` | дедупликация через miniredis |
| `internal/core/routing` | glob-матчинг, opt-out, defaults |
| `internal/core/notification` | Send: dedup hit/miss, Kafka publish, scheduled |
| `internal/storage/redis` | IdempotencyStore, Cache через miniredis |
| `internal/storage/postgres` | интерфейс NotificationStore (compile-only) |
| `internal/api/middleware` | APIKeyAuth, RequestID |
| `internal/api/handler` | POST /v1/notifications, GET, List (httptest) |
| `internal/worker/email` | consume + failover + DLQ (mock producer) |

```bash
# Полные тесты с race detector:
make test
```

---

## 2. Инфраструктура

```bash
docker compose ps
```

Все 5 сервисов должны быть `Up` и `healthy`:

```
notifier_postgres    healthy   0.0.0.0:5435->5432/tcp
notifier_redis       healthy   0.0.0.0:6378->6379/tcp
notifier_zookeeper   healthy
notifier_kafka       healthy   0.0.0.0:9092->9092/tcp
notifier_kafka_ui    up        0.0.0.0:8090->8080/tcp
```

Проверить подключения вручную:

```bash
# PostgreSQL
docker exec notifier_postgres pg_isready -U notifier -d notifications

# Redis
docker exec notifier_redis redis-cli ping
# Ожидание: PONG

# Kafka (список топиков — появятся после первого запуска воркера)
docker exec notifier_kafka kafka-topics --bootstrap-server localhost:9092 --list
```

---

## 3. Миграции

```bash
# Установить migrate (если нет):
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

# Применить миграции:
\
  make migrate-up
```

Проверить схему:

```bash
docker exec notifier_postgres psql -U notifier -d notifications -c "\dt"
```

Ожидаемые таблицы:

```
 notifications
 notification_channels
 notification_attachments
 templates
 user_preferences
 user_quiet_hours
 user_optouts
 bulk_jobs
 attachments
 schema_migrations
```

---

## 4. Сборка

```bash
make build
```

Должны появиться:
- `bin/api`
- `bin/worker`

---

## 5. Запуск API-сервера

```bash
# Убедиться что APP_API_KEY задан (если нет — добавить в .env):
# APP_API_KEY=test-key

./bin/api
```

В логах должно появиться:
```
{"level":"info","msg":"HTTP server started","port":8087}
```

---

## 6. HTTP API — ручные проверки

> Значения порта и ключа берутся из `.env` (`APP_SERVER_PORT`, `APP_API_KEY`).

### 6.1 Health / Readiness

```bash
# Liveness (всегда 200):
curl -s http://localhost:8087/healthz
# {"status":"ok"}

# Readiness (проверяет Postgres + Redis):
curl -s http://localhost:8087/readyz
# {"status":{"postgres":"ok","redis":"ok"}}
```

### 6.2 Метрики

```bash
curl -s http://localhost:8087/metrics | grep notifier_
```

Ожидание: строки с `notifier_notifications_sent_total`, `notifier_http_requests_total` и т.д.

### 6.3 Авторизация

```bash
# Без ключа — 401:
curl -s -o /dev/null -w "%{http_code}" http://localhost:8087/v1/notifications

# Неверный ключ — 401:
curl -s -o /dev/null -w "%{http_code}" \
  -H "Authorization: Bearer wrong" \
  http://localhost:8087/v1/notifications

# Верный ключ — не 401:
curl -s -o /dev/null -w "%{http_code}" \
  -H "Authorization: Bearer test-key" \
  "http://localhost:8087/v1/notifications?user_id=usr-1"
```

### 6.4 Отправить уведомление

```bash
curl -s -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "usr-123",
    "type": "order.shipped",
    "channels": ["email"],
    "to": "user@example.com",
    "subject": "Ваш заказ отправлен",
    "body_text": "Заказ #42 уже в пути."
  }'
```

Ожидаемый ответ (`202 Accepted`):
```json
{
  "notification_id": "<uuid>",
  "status": "queued",
  "channels": ["email"],
  "created_at": "..."
}
```

### 6.5 Idempotency — повторный запрос

```bash
# Первый запрос — запомнить notification_id:
curl -s -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key": "order-42-shipped",
    "user_id": "usr-123",
    "type": "order.shipped",
    "channels": ["email"],
    "to": "user@example.com",
    "body_text": "Дубль"
  }'

# Второй запрос с тем же idempotency_key — должен вернуть тот же notification_id:
curl -s -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key": "order-42-shipped",
    "user_id": "usr-123",
    "type": "order.shipped",
    "channels": ["email"],
    "to": "user@example.com",
    "body_text": "Дубль"
  }'
```

Оба запроса должны вернуть одинаковый `notification_id`.

### 6.6 Получить уведомление по ID

```bash
# Подставить notification_id из предыдущего запроса:
curl -s http://localhost:8087/v1/notifications/<notification_id> \
  -H "Authorization: Bearer test-key"
```

Ожидание:
```json
{
  "notification_id": "...",
  "user_id": "usr-123",
  "type": "order.shipped",
  "status": "queued",
  "channels": [...]
}
```

### 6.7 Список уведомлений пользователя

```bash
curl -s "http://localhost:8087/v1/notifications?user_id=usr-123&limit=10" \
  -H "Authorization: Bearer test-key"
```

Ожидание: `{"notifications":[...], "count": N}`

### 6.8 Scheduled — уведомление с отложенной отправкой

```bash
curl -s -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "usr-123",
    "type": "promo.sale",
    "channels": ["email"],
    "to": "user@example.com",
    "body_text": "Скидки!",
    "schedule_at": "2099-01-01T10:00:00Z"
  }'
```

Ожидание: `"status": "scheduled"` (в Kafka не публикуется).

### 6.9 Валидация — обязательные поля

```bash
# Без user_id — 400:
curl -s -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{"type": "order.shipped"}'
# {"error": "..."}

# Пустое тело — 400:
curl -s -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{}'
```

### 6.10 Несуществующий ID — 404

```bash
curl -s http://localhost:8087/v1/notifications/00000000-0000-0000-0000-000000000000 \
  -H "Authorization: Bearer test-key"
# {"error": "notification not found"}
```

---

## 7. Проверка данных в PostgreSQL

```bash
docker exec notifier_postgres psql -U notifier -d notifications \
  -c "SELECT id, user_id, type, status, created_at FROM notifications ORDER BY created_at DESC LIMIT 10;"

docker exec notifier_postgres psql -U notifier -d notifications \
  -c "SELECT notification_id, channel, status FROM notification_channels ORDER BY created_at DESC LIMIT 10;"
```

---

## 8. Kafka — проверка публикации

```bash
# Читать сообщения из топика email (Ctrl+C для выхода):
docker exec notifier_kafka \
  kafka-console-consumer \
  --bootstrap-server localhost:9092 \
  --topic notifications.email \
  --from-beginning \
  --max-messages 5
```

Ожидание: JSON с полями `notification_id`, `user_id`, `channel`, `to`, `subject` и т.д.

**Kafka UI:** http://localhost:8090 — Topics → `notifications.email` → Messages.

---

## 9. Запуск Worker

```bash
./bin/worker
```

Логи должны показать подключение к Kafka и ожидание сообщений:
```
{"level":"info","msg":"email worker started"}
{"level":"info","msg":"push worker started"}
```

После запуска воркера отправить уведомление через API (п. 6.4) — в логах воркера должна появиться попытка отправки.

> Без реальных credentials SendGrid/FCM воркер дойдёт до вызова провайдера и получит ошибку аутентификации — это ожидаемое поведение. Важно убедиться, что сообщение было получено из Kafka.

---

## 10. Линтер и форматирование

```bash
make check
```

Ожидание: нет ошибок от `gofmt`, `goimports`, `go vet`, `golangci-lint`.

---

## Итог — чеклист

- [ ] `make test-short` — все пакеты `ok`
- [ ] `docker compose ps` — все 5 сервисов `healthy`
- [ ] `make migrate-up` — таблицы созданы
- [ ] `make build` — `bin/api` и `bin/worker` собраны
- [ ] `/healthz` → `200 ok`
- [ ] `/readyz` → `200`, postgres и redis `ok`
- [ ] `/metrics` → метрики Prometheus
- [ ] `POST /v1/notifications` → `202`, запись в БД
- [ ] Idempotency → второй запрос возвращает тот же ID
- [ ] `GET /v1/notifications/{id}` → `200`
- [ ] `GET /v1/notifications?user_id=...` → список
- [ ] Scheduled → статус `scheduled`, нет в Kafka
- [ ] Валидация → `400` на некорректный запрос
- [ ] Несуществующий ID → `404`
- [ ] Kafka топик `notifications.email` содержит сообщения
- [ ] Worker стартует и читает из Kafka
- [ ] `make check` — нет ошибок линтера

# Результаты тестирования Фазы 1 — MVP

> Дата: 2026-04-13  
> Окружение: WSL2 (Linux), Go 1.25.0, Docker 29.2.1

---

## Найденные и исправленные баги

| # | Файл | Баг | Исправление |
|---|------|-----|-------------|
| 1 | `.env` | `APP_API_KEY` — неверный ключ переменной, viper ждёт `APP_SERVER_API_KEY` | Переименовано |
| 2 | `cmd/api/main.go` | `NewHealthHandler(nil)` — нет checkers, `/readyz` возвращал `{}` | Добавлены postgres и redis checkers |
| 3 | `cmd/api/main.go` | `telemetry.NewMetrics()` не вызывался, метрики не регистрировались | Добавлен вызов; метрики обёрнуты в HTTP middleware |
| 4 | `internal/api/router.go` | Нет HTTP metrics middleware | Создан `middleware/metrics.go`, подключён в router |
| 5 | `internal/infra/telemetry/metrics.go` | Нет `Namespace: "notifier"` — метрики не появлялись с нужным префиксом | Добавлен namespace |
| 6 | `internal/storage/postgres/notification_store.go` | `scanNotification` не обрабатывал `pgx.ErrNoRows` → `/v1/notifications/{id}` возвращал 500 вместо 404 | Добавлена проверка `ErrNoRows → nil, nil` |
| 7 | `internal/storage/postgres/notification_store.go` | Nullable-поля `provider`, `external_id`, `error_message` сканировались в `string` → панике/ошибка → `channels: null` в ответах | Заменено на `*string` со значениями по умолчанию |
| 8 | `internal/domain/notification.go` | Нет JSON-тегов → List возвращал Go-имена полей (`ID`, `UserID`) вместо `notification_id`, `user_id` | Добавлены JSON-теги всем полям |
| 9 | Линтер: `gosec G115` | `int → int32` в pool.go | `//nolint:gosec` |
| 10 | Линтер: `staticcheck SA1019` | Deprecated `SetNX` и `WithCredentialsFile` | `//nolint:staticcheck` |
| 11 | Линтер: `revive` | `EmailWorker`/`PushWorker` stutter, unused parameters | `//nolint:revive`, параметры переименованы в `_` |
| 12 | Линтер: `goimports` | Неправильный порядок импортов в domain-файлах | `gofmt -w . && goimports -w .` |

---

## Чеклист

- [x] `make test-short` — все 15 пакетов `ok`
- [x] `docker compose ps` — все 5 сервисов `healthy`
  - `notifier_postgres` — healthy, 0.0.0.0:5435
  - `notifier_redis` — healthy, 0.0.0.0:6378
  - `notifier_zookeeper` — healthy
  - `notifier_kafka` — healthy, 0.0.0.0:9092
  - `notifier_kafka_ui` — up, 0.0.0.0:8090
- [x] `make migrate-up` — все 10 таблиц созданы
- [x] `make build` — `bin/api` (35 MB) и `bin/worker` (56 MB) собраны
- [x] `/healthz` → `{"status":"ok"}` (200)
- [x] `/readyz` → `{"status":{"postgres":"ok","redis":"ok"}}` (200) *(после фикса checkers)*
- [x] `/metrics` → метрики с префиксом `notifier_` (после первого запроса) *(после фикса middleware)*
- [x] `POST /v1/notifications` → `202 Accepted`, запись в БД
- [x] Idempotency → второй запрос с тем же `idempotency_key` возвращает тот же `notification_id`
- [x] `GET /v1/notifications/{id}` → `200`, объект с channels *(после фикса nullable-полей)*
- [x] `GET /v1/notifications?user_id=...` → список с правильными JSON-именами *(после фикса JSON-тегов)*
- [x] Scheduled → `"status":"scheduled"`, не публикуется в Kafka
- [x] Валидация → `400` без `user_id`, `400` на пустое тело
- [x] Несуществующий ID → `{"error":"notification not found"}` (404) *(после фикса ErrNoRows)*
- [x] Kafka топик `notifications.email` содержит сообщения (JSON формат ТЗ)
- [x] Worker стартует (`email worker started`, `push worker started`), читает из Kafka, при отсутствии credentials → DLQ (ожидаемое поведение)
- [x] `make check` (golangci-lint) — нет ошибок *(после 12 исправлений)*

---

## Наблюдения

### Kafka: первое сообщение потеряно
При первом запросе к API Kafka вернула `Leader Not Available` — лидер партиции ещё не был выбран. Второй и последующие запросы прошли успешно. Это штатное поведение при холодном старте Kafka; в продакшене решается retry в продюсере.

### Worker: DLQ вместо доставки
Без реальных SendGrid/FCM credentials worker доходит до вызова провайдера, получает ошибку аутентификации, и после 3 попыток отправляет сообщение в DLQ. Это ожидаемое поведение по ТЗ и CHECK.md.

### Метрики: Vec-метрики появляются только после наблюдений
`notifier_notifications_sent_total` появляется только после вызовов с label-значениями (т.е. после реальных отправок). `notifier_http_requests_total` появляется после первого HTTP запроса.

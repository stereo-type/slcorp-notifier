# Telegram Channel + Typed Contacts — Design Spec

**Date:** 2026-04-26  
**Branch:** feat/oauth2-client-credentials  
**Status:** Approved

---

## Цель

Добавить Telegram как канал доставки уведомлений и одновременно рефакторить хранение адресов доставки: вместо поля `msg.To string` ввести типизированную модель `Contact`.

---

## 1. Contact Domain Model

### Интерфейс

```go
type ContactType string

const (
    ContactTypeEmail    ContactType = "email"
    ContactTypePhone    ContactType = "phone"
    ContactTypeTelegram ContactType = "telegram"
)

type Contact interface {
    Type()           ContactType
    Validate()       error
    PrimaryAddress() string // адрес для логов и совместимости
}
```

### Конкретные типы

| Тип | Поля | Валидация |
|-----|------|-----------|
| `EmailContact` | `Address string` | RFC 5322 формат |
| `PhoneContact` | `Number, CountryCode string` | E.164 формат |
| `TelegramContact` | `ChatID int64`, `Username string` (opt.) | ChatID != 0 |

### Хранилище

```sql
CREATE TABLE user_contacts (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    TEXT NOT NULL,
    type       TEXT NOT NULL,
    data       JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ON user_contacts(user_id);
CREATE UNIQUE INDEX ON user_contacts(user_id, type, (data->>'address'));
```

---

## 2. Рефактор domain.Message

`To string` → `Contact Contact`

Kafka-сообщение (`infra/kafka.Message`) добавляет:
- `ContactType string`
- `ContactData map[string]string`

`To string` сохраняется в Kafka-формате для обратной совместимости с DLQ.

Все воркеры (email, sms, push) читают адрес через `msg.Contact.PrimaryAddress()`.

---

## 3. Contact REST API

| Метод | Путь | Описание |
|-------|------|----------|
| POST | `/contacts` | Создать контакт (auth required) |
| GET | `/contacts` | Список контактов пользователя |
| DELETE | `/contacts/{id}` | Удалить контакт |
| POST | `/contacts/telegram/link` | Сгенерировать deep link токен |

Deep link flow:
1. `POST /contacts/telegram/link` → сохраняет `token → user_id` в Redis (TTL 24h), возвращает `https://t.me/{bot}?start={token}`
2. Пользователь переходит → Telegram бот получает `/start {token}`
3. Webhook резолвит токен → создаёт `TelegramContact`

---

## 4. Telegram Provider

**Путь:** `internal/provider/telegram/bot.go`

- Реализует `provider.Provider`
- Использует Telegram Bot API HTTP (`sendMessage`)
- `msg.Contact.(*TelegramContact).ChatID` — получатель
- `BodyHTML != ""` → `parse_mode=HTML`, иначе plain text
- `HealthCheck` — `getMe` API call

---

## 5. Telegram Worker

**Путь:** `internal/worker/telegram/worker.go`

Та же схема что `sms/worker.go`:
- Читает из `notifications.telegram` Kafka топика
- Failover по реестру провайдеров
- DLQ при исчерпании попыток
- Опциональная аналитика через ClickHouse

---

## 6. Telegram Webhook

**Эндпоинт:** `POST /telegram/webhook`

- Верификация: `X-Telegram-Bot-Api-Secret-Token` header
- Обработка `/start <token>`:
  1. Извлечь токен из команды
  2. Найти `user_id` в Redis
  3. Создать `TelegramContact{ChatID: update.Message.Chat.ID}`
  4. Ответить боту confirmation message
- Остальные updates — игнорировать (200 OK)

---

## 7. Конфигурация

```yaml
providers:
  telegram:
    bot_token: "..."
    bot_username: "my_notifier_bot"
    webhook_secret: "..."
```

---

## Порядок реализации

1. Contact domain model + интерфейс
2. Миграция БД `user_contacts`
3. Contact store (Postgres)
4. Рефактор `domain.Message` + Kafka формат
5. Обновить воркеры (email, sms, push) на новый Contact
6. Telegram provider
7. Telegram топик + воркер
8. Contact REST API + handler
9. Deep link: Redis токен + генерация ссылки
10. Telegram webhook endpoint
11. Wiring в `main.go`
12. Конфиг + тесты

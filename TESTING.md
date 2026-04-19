# Тестирование отправки уведомлений

## Подготовка

Убедись, что сервис запущен (`make dev-api`). По умолчанию он работает на `http://localhost:8087`.

Возьми API-ключ из `.env` файла — переменная `APP_SERVER_API_KEY`. В текущем `.env` это значение `test-key`.

---

## 1. Проверить, что сервис живой

```bash
curl http://localhost:8087/healthz
curl http://localhost:8087/readyz
```

`readyz` должен вернуть `200 OK` — значит подключение к БД, Redis и Kafka в порядке.

---

## 2. Отправить одиночное уведомление

**Email:**
```bash
curl -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user-123",
    "channels": ["email"],
    "to": "test@example.com",
    "subject": "Привет!",
    "body_text": "Это тестовое уведомление.",
    "body_html": "<p>Это <b>тестовое</b> уведомление.</p>"
  }'
```

**SMS:**
```bash
curl -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user-123",
    "channels": ["sms"],
    "to": "+79991234567",
    "body_text": "Ваш код: 1234"
  }'
```

**Push:**
```bash
curl -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user-123",
    "channels": ["push"],
    "to": "<FCM_DEVICE_TOKEN>",
    "subject": "Новое сообщение",
    "body_text": "У вас новое сообщение"
  }'
```

Ответ будет `202 Accepted` с `notification_id` — сохрани его для проверки статуса.

---

## 3. Проверить статус доставки

```bash
curl http://localhost:8087/v1/notifications/<notification_id> \
  -H "Authorization: Bearer test-key"
```

Смотри на поле `status` у каждого канала: `queued` → `dispatched` → `delivered` (или `failed`).

---

## 4. Посмотреть историю уведомлений пользователя

```bash
curl "http://localhost:8087/v1/notifications?user_id=user-123&limit=10" \
  -H "Authorization: Bearer test-key"
```

---

## 5. Тест с шаблоном

Сначала создай шаблон:
```bash
curl -X POST http://localhost:8087/v1/templates \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "welcome",
    "channel": "email",
    "subject": "Добро пожаловать, {{name}}!",
    "body_html": "<p>Привет, {{name}}! Рады видеть тебя.</p>",
    "body_text": "Привет, {{name}}! Рады видеть тебя."
  }'
```

Потом отправь через шаблон:
```bash
curl -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user-123",
    "channels": ["email"],
    "to": "test@example.com",
    "template_id": "<id_шаблона>",
    "template_vars": { "name": "Иван" }
  }'
```

---

## 6. Тест массовой рассылки

```bash
curl -X POST http://localhost:8087/v1/notifications/bulk \
  -H "Authorization: Bearer test-key" \
  -H "Content-Type: application/json" \
  -d '{
    "recipients": [
      {"user_id": "user-1", "to": "user1@example.com"},
      {"user_id": "user-2", "to": "user2@example.com"}
    ],
    "channels": ["email"],
    "subject": "Важное объявление",
    "body_text": "Текст рассылки"
  }'
```

Статус рассылки:
```bash
curl http://localhost:8087/v1/notifications/bulk/<bulk_id> \
  -H "Authorization: Bearer test-key"
```

---

## Что смотреть в логах

Сервис запущен через `air`, логи видны прямо в терминале. При успешной отправке будет строчка с `dispatched`, при ошибке провайдера — `failed` с причиной.

Также можно смотреть темы Kafka через UI на `http://localhost:8090` (если поднят docker-compose).

---

> **Важно:** реальная доставка через Email/SMS/Push требует настроенных ключей провайдеров в `.env` (`PROVIDERS_EMAIL_SENDGRID_API_KEY` и т.д.). В dev-режиме без ключей запросы упадут на шаге воркера, но сам API примет их корректно.

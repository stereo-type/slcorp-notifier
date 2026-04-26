# Telegram Channel + Typed Contacts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Добавить Telegram как канал доставки уведомлений, рефакторив хранение адресов через типизированную модель Contact.

**Architecture:** Contact — интерфейс с конкретными типами (EmailContact, PhoneContact, TelegramContact), сериализуется в Kafka-сообщение. Notification service автоматически резолвит контакты из БД если не указаны явно. Telegram бот принимает webhook и регистрирует chat_id через deep link токены в Redis.

**Tech Stack:** Go, pgx/v5 (PostgreSQL JSONB), redis/go-redis v9, Telegram Bot API (raw HTTP), kafka-go, chi, go-playground/validator.

---

## Карта файлов

**Создать:**
- `internal/domain/contact.go` — Contact interface + EmailContact, PhoneContact, TelegramContact
- `migrations/000004_user_contacts.up.sql` — таблица user_contacts
- `migrations/000004_user_contacts.down.sql`
- `internal/storage/postgres/contact_store.go` — ContactStore (pgx)
- `internal/storage/postgres/contact_store_test.go`
- `internal/storage/redis/link.go` — TelegramLinkStore (deep link токены)
- `internal/provider/telegram/bot.go` — TelegramProvider (Bot API HTTP)
- `internal/provider/telegram/bot_test.go`
- `internal/worker/telegram/worker.go` — TelegramWorker (Kafka consumer)
- `internal/worker/telegram/worker_test.go`
- `internal/api/handler/contact.go` — ContactHandler (REST CRUD + deep link)
- `internal/api/handler/contact_test.go`
- `internal/api/handler/telegram_webhook.go` — TelegramWebhookHandler
- `internal/api/handler/telegram_webhook_test.go`

**Изменить:**
- `internal/domain/channel.go` — добавить ChannelTelegram
- `internal/domain/message.go` — добавить поле Contact
- `internal/infra/kafka/message.go` — добавить ContactType, ContactData
- `internal/infra/kafka/topics.go` — добавить TopicTelegram
- `internal/infra/config/config.go` — добавить TelegramConfig
- `internal/infra/config/loader.go` — загрузка telegram конфига
- `internal/core/notification/service.go` — добавить ContactStore lookup
- `internal/worker/email/worker.go` — kafkaToDomain заполняет Contact
- `internal/worker/sms/worker.go` — kafkaToDomain заполняет Contact
- `internal/worker/push/worker.go` — kafkaToDomain заполняет Contact
- `internal/api/router.go` — добавить маршруты контактов + webhook
- `cmd/api/main.go` — wire всех новых компонентов

---

## Task 1: Contact domain model + ChannelTelegram

**Files:**
- Create: `internal/domain/contact.go`
- Modify: `internal/domain/channel.go`
- Modify: `internal/domain/message.go`

- [ ] **Step 1: Добавить ChannelTelegram в channel.go**

В `internal/domain/channel.go` добавить константу и обновить IsValid:

```go
package domain

type Channel string

const (
	ChannelEmail    Channel = "email"
	ChannelSMS      Channel = "sms"
	ChannelPush     Channel = "push"
	ChannelInApp    Channel = "inapp"
	ChannelTelegram Channel = "telegram"
)

func (c Channel) IsValid() bool {
	switch c {
	case ChannelEmail, ChannelSMS, ChannelPush, ChannelInApp, ChannelTelegram:
		return true
	}
	return false
}
```

- [ ] **Step 2: Создать internal/domain/contact.go**

```go
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type ContactType string

const (
	ContactTypeEmail    ContactType = "email"
	ContactTypePhone    ContactType = "phone"
	ContactTypeTelegram ContactType = "telegram"
)

// Contact — типизированный адрес доставки уведомления.
type Contact interface {
	Type() ContactType
	Validate() error
	PrimaryAddress() string // строковый адрес для логов и совместимости с msg.To
}

// EmailContact — адрес email-доставки.
type EmailContact struct {
	Address string `json:"address"`
}

func (c *EmailContact) Type() ContactType      { return ContactTypeEmail }
func (c *EmailContact) PrimaryAddress() string { return c.Address }
func (c *EmailContact) Validate() error {
	if c.Address == "" || !strings.Contains(c.Address, "@") {
		return errors.New("invalid email address")
	}
	return nil
}

// PhoneContact — адрес SMS-доставки.
type PhoneContact struct {
	Number      string `json:"number"`
	CountryCode string `json:"country_code,omitempty"`
}

func (c *PhoneContact) Type() ContactType      { return ContactTypePhone }
func (c *PhoneContact) PrimaryAddress() string { return c.Number }
func (c *PhoneContact) Validate() error {
	if c.Number == "" {
		return errors.New("phone number is required")
	}
	return nil
}

// TelegramContact — адрес Telegram-доставки.
type TelegramContact struct {
	ChatID   int64  `json:"chat_id"`
	Username string `json:"username,omitempty"`
}

func (c *TelegramContact) Type() ContactType      { return ContactTypeTelegram }
func (c *TelegramContact) PrimaryAddress() string { return strconv.FormatInt(c.ChatID, 10) }
func (c *TelegramContact) Validate() error {
	if c.ChatID == 0 {
		return errors.New("telegram chat_id is required")
	}
	return nil
}

// ContactToKafka конвертирует Contact в пару (тип, данные) для Kafka-сообщения.
func ContactToKafka(c Contact) (contactType string, data map[string]string) {
	if c == nil {
		return "", nil
	}
	switch v := c.(type) {
	case *EmailContact:
		return string(ContactTypeEmail), map[string]string{"address": v.Address}
	case *PhoneContact:
		return string(ContactTypePhone), map[string]string{"number": v.Number, "country_code": v.CountryCode}
	case *TelegramContact:
		return string(ContactTypeTelegram), map[string]string{
			"chat_id":  strconv.FormatInt(v.ChatID, 10),
			"username": v.Username,
		}
	default:
		return string(c.Type()), nil
	}
}

// ContactFromKafka восстанавливает Contact из Kafka-данных.
// fallbackTo используется для обратной совместимости (старые сообщения без ContactType).
func ContactFromKafka(contactType, fallbackTo string, data map[string]string) Contact {
	switch ContactType(contactType) {
	case ContactTypeEmail:
		addr := data["address"]
		if addr == "" {
			addr = fallbackTo
		}
		return &EmailContact{Address: addr}
	case ContactTypePhone:
		num := data["number"]
		if num == "" {
			num = fallbackTo
		}
		return &PhoneContact{Number: num, CountryCode: data["country_code"]}
	case ContactTypeTelegram:
		chatID, _ := strconv.ParseInt(data["chat_id"], 10, 64)
		return &TelegramContact{ChatID: chatID, Username: data["username"]}
	default:
		return &EmailContact{Address: fallbackTo}
	}
}

// MarshalContact сериализует Contact в JSONB для хранения в БД.
func MarshalContact(c Contact) ([]byte, error) {
	inner, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Type ContactType     `json:"type"`
		Data json.RawMessage `json:"data"`
	}{Type: c.Type(), Data: inner})
}

// UnmarshalContact десериализует Contact из JSONB.
func UnmarshalContact(raw []byte) (Contact, error) {
	var env struct {
		Type ContactType     `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("unmarshal contact: %w", err)
	}
	switch env.Type {
	case ContactTypeEmail:
		var c EmailContact
		if err := json.Unmarshal(env.Data, &c); err != nil {
			return nil, err
		}
		return &c, nil
	case ContactTypePhone:
		var c PhoneContact
		if err := json.Unmarshal(env.Data, &c); err != nil {
			return nil, err
		}
		return &c, nil
	case ContactTypeTelegram:
		var c TelegramContact
		if err := json.Unmarshal(env.Data, &c); err != nil {
			return nil, err
		}
		return &c, nil
	default:
		return nil, fmt.Errorf("unknown contact type: %s", env.Type)
	}
}
```

- [ ] **Step 3: Добавить поле Contact в domain.Message**

В `internal/domain/message.go` добавить `Contact Contact`:

```go
package domain

import "github.com/google/uuid"

type Message struct {
	NotificationID uuid.UUID
	UserID         string
	Channel        Channel
	Priority       Priority
	To             string  // сохраняется для обратной совместимости провайдеров
	Contact        Contact // типизированный адрес доставки
	Subject        string
	BodyHTML       string
	BodyText       string
	Attachments    []MessageAttachment
	Metadata       MessageMetadata
}

type MessageAttachment struct {
	Filename    string
	ContentType string
	StorageKey  string
}

type MessageMetadata struct {
	Type        string
	TemplateID  string
	Attempt     int
	MaxAttempts int
}
```

- [ ] **Step 4: Написать тесты для Contact**

Создать `internal/domain/contact_test.go`:

```go
package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"notifier/internal/domain"
)

func TestEmailContact_Validate(t *testing.T) {
	require.NoError(t, (&domain.EmailContact{Address: "user@example.com"}).Validate())
	require.Error(t, (&domain.EmailContact{Address: ""}).Validate())
	require.Error(t, (&domain.EmailContact{Address: "notanemail"}).Validate())
}

func TestPhoneContact_Validate(t *testing.T) {
	require.NoError(t, (&domain.PhoneContact{Number: "+79001234567"}).Validate())
	require.Error(t, (&domain.PhoneContact{Number: ""}).Validate())
}

func TestTelegramContact_Validate(t *testing.T) {
	require.NoError(t, (&domain.TelegramContact{ChatID: 123456789}).Validate())
	require.Error(t, (&domain.TelegramContact{ChatID: 0}).Validate())
}

func TestTelegramContact_PrimaryAddress(t *testing.T) {
	c := &domain.TelegramContact{ChatID: 987654321}
	require.Equal(t, "987654321", c.PrimaryAddress())
}

func TestContactToKafka_Telegram(t *testing.T) {
	c := &domain.TelegramContact{ChatID: 111, Username: "testuser"}
	ct, data := domain.ContactToKafka(c)
	require.Equal(t, "telegram", ct)
	require.Equal(t, "111", data["chat_id"])
	require.Equal(t, "testuser", data["username"])
}

func TestContactFromKafka_Telegram(t *testing.T) {
	c := domain.ContactFromKafka("telegram", "", map[string]string{"chat_id": "999", "username": "bot"})
	tc, ok := c.(*domain.TelegramContact)
	require.True(t, ok)
	require.Equal(t, int64(999), tc.ChatID)
}

func TestContactFromKafka_Fallback(t *testing.T) {
	c := domain.ContactFromKafka("", "user@example.com", nil)
	ec, ok := c.(*domain.EmailContact)
	require.True(t, ok)
	require.Equal(t, "user@example.com", ec.Address)
}

func TestMarshalUnmarshalContact(t *testing.T) {
	original := &domain.TelegramContact{ChatID: 42, Username: "john"}
	raw, err := domain.MarshalContact(original)
	require.NoError(t, err)

	restored, err := domain.UnmarshalContact(raw)
	require.NoError(t, err)

	tc, ok := restored.(*domain.TelegramContact)
	require.True(t, ok)
	require.Equal(t, int64(42), tc.ChatID)
	require.Equal(t, "john", tc.Username)
}
```

- [ ] **Step 5: Запустить тесты**

```bash
go test ./internal/domain/...
```

Ожидаем: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/domain/
git commit -m "feat: add Contact interface with Email, Phone, Telegram types"
```

---

## Task 2: Kafka message format + Telegram topic

**Files:**
- Modify: `internal/infra/kafka/message.go`
- Modify: `internal/infra/kafka/topics.go`

- [ ] **Step 1: Добавить ContactType, ContactData в kafka.Message**

В `internal/infra/kafka/message.go`:

```go
package kafka

import "time"

type Message struct {
	NotificationID string            `json:"notification_id"`
	ChannelID      string            `json:"channel_id"`
	UserID         string            `json:"user_id"`
	Channel        string            `json:"channel"`
	Priority       string            `json:"priority"`
	To             string            `json:"to"`
	ContactType    string            `json:"contact_type,omitempty"`
	ContactData    map[string]string `json:"contact_data,omitempty"`
	Subject        string            `json:"subject,omitempty"`
	BodyHTML       string            `json:"body_html,omitempty"`
	BodyText       string            `json:"body_text,omitempty"`
	Attachments    []Attachment      `json:"attachments,omitempty"`
	Metadata       Metadata          `json:"metadata"`
	CreatedAt      time.Time         `json:"created_at"`
}

type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	StorageKey  string `json:"storage_key"`
}

type Metadata struct {
	Type        string `json:"type"`
	TemplateID  string `json:"template_id,omitempty"`
	Attempt     int    `json:"attempt"`
	MaxAttempts int    `json:"max_attempts"`
}
```

- [ ] **Step 2: Добавить TopicTelegram в topics.go**

В `internal/infra/kafka/topics.go`:

```go
package kafka

const (
	TopicEmail    = "notifications.email"
	TopicSMS      = "notifications.sms"
	TopicPush     = "notifications.push"
	TopicInApp    = "notifications.inapp"
	TopicTelegram = "notifications.telegram"
	TopicBulk     = "notifications.bulk"
	TopicDLQ      = "notifications.dlq"
	TopicAudit    = "audit.events"
)
```

- [ ] **Step 3: Обновить helpers kafkaToDomain во всех воркерах**

В `internal/worker/email/worker.go` заменить функцию `kafkaToDomain`:

```go
func kafkaToDomain(km *kafkamsg.Message) *domain.Message {
	notifID, _ := uuid.Parse(km.NotificationID)
	contact := domain.ContactFromKafka(km.ContactType, km.To, km.ContactData)
	return &domain.Message{
		NotificationID: notifID,
		UserID:         km.UserID,
		Channel:        domain.Channel(km.Channel),
		Priority:       domain.Priority(km.Priority),
		To:             contact.PrimaryAddress(),
		Contact:        contact,
		Subject:        km.Subject,
		BodyHTML:       km.BodyHTML,
		BodyText:       km.BodyText,
		Metadata: domain.MessageMetadata{
			Type:        km.Metadata.Type,
			TemplateID:  km.Metadata.TemplateID,
			Attempt:     km.Metadata.Attempt,
			MaxAttempts: km.Metadata.MaxAttempts,
		},
	}
}
```

Аналогично в `internal/worker/sms/worker.go` и `internal/worker/push/worker.go` — заменить `kafkaToDomain` на идентичный код.

- [ ] **Step 4: Проверить компиляцию**

```bash
go build ./...
```

Ожидаем: PASS (без ошибок)

- [ ] **Step 5: Commit**

```bash
git add internal/infra/kafka/ internal/worker/
git commit -m "feat: add ContactType/ContactData to Kafka message, update workers"
```

---

## Task 3: DB migration + Contact store

**Files:**
- Create: `migrations/000004_user_contacts.up.sql`
- Create: `migrations/000004_user_contacts.down.sql`
- Create: `internal/storage/postgres/contact_store.go`
- Create: `internal/storage/postgres/contact_store_test.go`

- [ ] **Step 1: Создать up-миграцию**

`migrations/000004_user_contacts.up.sql`:

```sql
CREATE TABLE IF NOT EXISTS user_contacts (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    TEXT NOT NULL,
    type       TEXT NOT NULL,
    data       JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_contacts_user_id ON user_contacts(user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_contacts_user_type ON user_contacts(user_id, type);
```

- [ ] **Step 2: Создать down-миграцию**

`migrations/000004_user_contacts.down.sql`:

```sql
DROP TABLE IF EXISTS user_contacts;
```

- [ ] **Step 3: Написать интеграционный тест для store**

`internal/storage/postgres/contact_store_test.go`:

```go
package postgres_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"notifier/internal/domain"
	"notifier/internal/storage/postgres"
)

func TestContactStore_CreateAndGet(t *testing.T) {
	db := testDB(t)
	store := postgres.NewContactStore(db)
	ctx := context.Background()

	userID := "user-contact-test-" + t.Name()
	contact := &domain.TelegramContact{ChatID: 123456789, Username: "testuser"}

	err := store.Upsert(ctx, userID, contact)
	require.NoError(t, err)

	got, err := store.GetByUserIDAndType(ctx, userID, domain.ContactTypeTelegram)
	require.NoError(t, err)

	tc, ok := got.(*domain.TelegramContact)
	require.True(t, ok)
	require.Equal(t, int64(123456789), tc.ChatID)
	require.Equal(t, "testuser", tc.Username)
}

func TestContactStore_ListByUserID(t *testing.T) {
	db := testDB(t)
	store := postgres.NewContactStore(db)
	ctx := context.Background()

	userID := "user-list-" + t.Name()

	require.NoError(t, store.Upsert(ctx, userID, &domain.EmailContact{Address: "a@b.com"}))
	require.NoError(t, store.Upsert(ctx, userID, &domain.TelegramContact{ChatID: 999}))

	contacts, err := store.ListByUserID(ctx, userID)
	require.NoError(t, err)
	require.Len(t, contacts, 2)
}

func TestContactStore_Delete(t *testing.T) {
	db := testDB(t)
	store := postgres.NewContactStore(db)
	ctx := context.Background()

	userID := "user-delete-" + t.Name()
	require.NoError(t, store.Upsert(ctx, userID, &domain.TelegramContact{ChatID: 555}))

	contacts, _ := store.ListByUserID(ctx, userID)
	require.NotEmpty(t, contacts)

	err := store.Delete(ctx, contacts[0].ID, userID)
	require.NoError(t, err)

	remaining, _ := store.ListByUserID(ctx, userID)
	require.Empty(t, remaining)
}

func TestContactStore_UpsertUpdates(t *testing.T) {
	db := testDB(t)
	store := postgres.NewContactStore(db)
	ctx := context.Background()

	userID := "user-upsert-" + t.Name()
	require.NoError(t, store.Upsert(ctx, userID, &domain.TelegramContact{ChatID: 1}))
	require.NoError(t, store.Upsert(ctx, userID, &domain.TelegramContact{ChatID: 2}))

	got, err := store.GetByUserIDAndType(ctx, userID, domain.ContactTypeTelegram)
	require.NoError(t, err)
	require.Equal(t, int64(2), got.(*domain.TelegramContact).ChatID)
}
```

- [ ] **Step 4: Создать contact_store.go**

`internal/storage/postgres/contact_store.go`:

```go
package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notifier/internal/domain"
)

type UserContact struct {
	ID      string
	UserID  string
	Contact domain.Contact
}

type ContactStore struct {
	pool *pgxpool.Pool
}

func NewContactStore(pool *pgxpool.Pool) *ContactStore {
	return &ContactStore{pool: pool}
}

// Upsert вставляет или обновляет контакт пользователя (один тип — один контакт).
func (s *ContactStore) Upsert(ctx context.Context, userID string, c domain.Contact) error {
	data, err := domain.MarshalContact(c)
	if err != nil {
		return fmt.Errorf("marshal contact: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO user_contacts (user_id, type, data)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, type) DO UPDATE SET data = EXCLUDED.data`,
		userID, string(c.Type()), data,
	)
	return err
}

// GetByUserIDAndType возвращает контакт заданного типа или pgx.ErrNoRows.
func (s *ContactStore) GetByUserIDAndType(ctx context.Context, userID string, contactType domain.ContactType) (domain.Contact, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT data FROM user_contacts WHERE user_id = $1 AND type = $2`,
		userID, string(contactType),
	).Scan(&raw)
	if err != nil {
		return nil, err
	}
	return domain.UnmarshalContact(raw)
}

// ListByUserID возвращает все контакты пользователя.
func (s *ContactStore) ListByUserID(ctx context.Context, userID string) ([]UserContact, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, data FROM user_contacts WHERE user_id = $1 ORDER BY created_at`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []UserContact
	for rows.Next() {
		var uc UserContact
		var raw []byte
		if err := rows.Scan(&uc.ID, &uc.UserID, &raw); err != nil {
			return nil, err
		}
		c, err := domain.UnmarshalContact(raw)
		if err != nil {
			return nil, err
		}
		uc.Contact = c
		result = append(result, uc)
	}
	return result, rows.Err()
}

// Delete удаляет контакт по id (проверяет принадлежность user_id).
func (s *ContactStore) Delete(ctx context.Context, contactID, userID string) error {
	id, err := uuid.Parse(contactID)
	if err != nil {
		return fmt.Errorf("invalid contact id: %w", err)
	}
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_contacts WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
```

- [ ] **Step 5: Запустить интеграционные тесты**

```bash
go test ./internal/storage/postgres/... -run TestContactStore -v
```

Ожидаем: PASS (или SKIP если APP_POSTGRES_DSN не задан)

- [ ] **Step 6: Commit**

```bash
git add migrations/ internal/storage/postgres/contact_store.go internal/storage/postgres/contact_store_test.go
git commit -m "feat: add user_contacts migration and ContactStore"
```

---

## Task 4: Notification service — Contact lookup

**Files:**
- Modify: `internal/core/notification/service.go`

- [ ] **Step 1: Добавить Contact в SendRequest**

В `internal/core/notification/service.go`, в структуре `SendRequest`:

```go
type SendRequest struct {
	IdempotencyKey string
	UserID         string
	Type           string
	Priority       domain.Priority
	Channels       []domain.Channel
	TemplateID     *uuid.UUID
	Data           map[string]any
	ScheduledAt    *time.Time
	Contact        domain.Contact  // опциональный явный контакт
	To             string          // устаревшее, используется если Contact == nil
	Subject        string
	BodyHTML       string
	BodyText       string
}
```

- [ ] **Step 2: Добавить ContactStore в Service**

В `internal/core/notification/service.go`:

```go
// ContactLookup находит контакт пользователя по типу.
type ContactLookup interface {
	GetByUserIDAndType(ctx context.Context, userID string, contactType domain.ContactType) (domain.Contact, error)
}

type Service struct {
	store        NotificationStore
	dedup        Deduplicator
	resolver     ChannelResolver
	rateLimiter  RateLimiter
	contactStore ContactLookup // nil — автолукап отключён
	logger       *zap.Logger
}

// WithContactStore подключает автоматический поиск контактов.
func (s *Service) WithContactStore(cs ContactLookup) *Service {
	s.contactStore = cs
	return s
}
```

- [ ] **Step 3: Добавить resolveContact + channelToContactType**

```go
func (s *Service) resolveContact(ctx context.Context, req *SendRequest, ch domain.Channel) domain.Contact {
	if req.Contact != nil {
		return req.Contact
	}
	if s.contactStore == nil {
		return nil
	}
	ct := channelToContactType(ch)
	if ct == "" {
		return nil
	}
	c, err := s.contactStore.GetByUserIDAndType(ctx, req.UserID, ct)
	if err != nil {
		return nil
	}
	return c
}

func channelToContactType(ch domain.Channel) domain.ContactType {
	switch ch {
	case domain.ChannelEmail:
		return domain.ContactTypeEmail
	case domain.ChannelSMS:
		return domain.ContactTypePhone
	case domain.ChannelTelegram:
		return domain.ContactTypeTelegram
	}
	return ""
}
```

- [ ] **Step 4: Обновить buildOutboxEvents — заполнить ContactType/ContactData**

В `buildOutboxEvents`, при формировании `kafkamsg.Message`:

```go
func (s *Service) buildOutboxEvents(ctx context.Context, notif *domain.Notification, channels []*domain.NotificationChannel, req *SendRequest) []*outboxpkg.Event {
	events := make([]*outboxpkg.Event, 0, len(channels))
	for _, ch := range channels {
		topic := channelToTopic(ch.Channel)
		if topic == "" {
			s.logger.Warn("unknown channel, skipping outbox event",
				zap.String("channel", string(ch.Channel)),
			)
			continue
		}

		contact := s.resolveContact(ctx, req, ch.Channel)
		contactType, contactData := domain.ContactToKafka(contact)

		to := req.To
		if contact != nil {
			to = contact.PrimaryAddress()
		}

		msg := kafkamsg.Message{
			NotificationID: notif.ID.String(),
			ChannelID:      ch.ID.String(),
			UserID:         notif.UserID,
			Channel:        string(ch.Channel),
			Priority:       string(notif.Priority),
			To:             to,
			ContactType:    contactType,
			ContactData:    contactData,
			Subject:        req.Subject,
			BodyHTML:       req.BodyHTML,
			BodyText:       req.BodyText,
			Metadata: kafkamsg.Metadata{
				Type:        notif.Type,
				Attempt:     1,
				MaxAttempts: 3,
			},
			CreatedAt: notif.CreatedAt,
		}
		if req.TemplateID != nil {
			msg.Metadata.TemplateID = req.TemplateID.String()
		}

		value, err := json.Marshal(msg)
		if err != nil {
			s.logger.Error("marshal outbox event payload",
				zap.String("channel", string(ch.Channel)),
				zap.Error(err),
			)
			continue
		}

		events = append(events, &outboxpkg.Event{
			ID:      uuid.New(),
			Topic:   topic,
			Key:     notif.UserID,
			Payload: value,
		})
	}
	return events
}
```

Обновить сигнатуру вызова `buildOutboxEvents` в методе `Send` — добавить `ctx`:

```go
outboxEvents = s.buildOutboxEvents(ctx, notif, channelRecs, req)
```

Также обновить `channelToTopic` — добавить Telegram:

```go
func channelToTopic(ch domain.Channel) string {
	switch ch {
	case domain.ChannelEmail:
		return kafkamsg.TopicEmail
	case domain.ChannelSMS:
		return kafkamsg.TopicSMS
	case domain.ChannelPush:
		return kafkamsg.TopicPush
	case domain.ChannelInApp:
		return kafkamsg.TopicInApp
	case domain.ChannelTelegram:
		return kafkamsg.TopicTelegram
	}
	return ""
}
```

- [ ] **Step 5: Проверить компиляцию**

```bash
go build ./internal/core/notification/...
```

- [ ] **Step 6: Commit**

```bash
git add internal/core/notification/
git commit -m "feat: notification service resolves Contact from store, adds Telegram topic routing"
```

---

## Task 5: Telegram config

**Files:**
- Modify: `internal/infra/config/config.go`
- Modify: `internal/infra/config/loader.go`

- [ ] **Step 1: Добавить TelegramConfig в config.go**

В `ProvidersConfig` добавить поле Telegram, в `Config` добавить его структуру:

```go
type ProvidersConfig struct {
	Email    EmailProvidersConfig    `mapstructure:"email"`
	SMS      SMSProvidersConfig      `mapstructure:"sms"`
	Push     PushProvidersConfig     `mapstructure:"push"`
	Telegram TelegramProvidersConfig `mapstructure:"telegram"`
}

type TelegramProvidersConfig struct {
	BotToken      string `mapstructure:"bot_token"`
	BotUsername   string `mapstructure:"bot_username"`
	WebhookSecret string `mapstructure:"webhook_secret"`
}
```

- [ ] **Step 2: Проверить что loader читает вложенные ключи**

```bash
go build ./internal/infra/config/...
```

Ожидаем: PASS (viper читает вложенные ключи через mapstructure автоматически)

- [ ] **Step 3: Commit**

```bash
git add internal/infra/config/
git commit -m "feat: add TelegramProvidersConfig"
```

---

## Task 6: Telegram provider (Bot API)

**Files:**
- Create: `internal/provider/telegram/bot.go`
- Create: `internal/provider/telegram/bot_test.go`

- [ ] **Step 1: Написать тест для провайдера**

`internal/provider/telegram/bot_test.go`:

```go
package telegram_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"notifier/internal/domain"
	"notifier/internal/provider/telegram"
)

func TestTelegramProvider_Send_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/sendMessage", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"result": map[string]any{"message_id": 42},
		})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("test-token", srv.URL)
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.TelegramContact{ChatID: 123456789},
		BodyText:       "Привет!",
	}

	extID, err := p.Send(context.Background(), msg)
	require.NoError(t, err)
	require.Equal(t, "42", extID)
}

func TestTelegramProvider_Send_WrongContact(t *testing.T) {
	p := telegram.NewProviderWithHost("token", "http://localhost")
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.EmailContact{Address: "a@b.com"},
	}
	_, err := p.Send(context.Background(), msg)
	require.Error(t, err)
}

func TestTelegramProvider_Send_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"ok":          false,
			"description": "Bad Request: chat not found",
		})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("test-token", srv.URL)
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.TelegramContact{ChatID: 0},
		BodyText:       "test",
	}
	_, err := p.Send(context.Background(), msg)
	require.Error(t, err)
}

func TestTelegramProvider_HealthCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/getMe", r.URL.Path)
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("test-token", srv.URL)
	require.NoError(t, p.HealthCheck(context.Background()))
}
```

- [ ] **Step 2: Запустить тест — убедиться что не компилируется**

```bash
go test ./internal/provider/telegram/... 2>&1 | head -5
```

Ожидаем: ошибка компиляции (пакет не существует)

- [ ] **Step 3: Создать internal/provider/telegram/bot.go**

```go
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"notifier/internal/domain"
	"notifier/internal/provider"
)

var _ provider.Provider = (*Provider)(nil)

// Provider отправляет уведомления через Telegram Bot API.
type Provider struct {
	token      string
	apiBaseURL string // https://api.telegram.org по умолчанию
	httpClient *http.Client
}

// NewProvider создаёт Telegram provider.
func NewProvider(botToken string) *Provider {
	return &Provider{
		token:      botToken,
		apiBaseURL: "https://api.telegram.org",
		httpClient: &http.Client{},
	}
}

// NewProviderWithHost создаёт provider с кастомным host (для тестов).
func NewProviderWithHost(botToken, baseURL string) *Provider {
	return &Provider{
		token:      botToken,
		apiBaseURL: baseURL,
		httpClient: &http.Client{},
	}
}

func (p *Provider) Name() string            { return "telegram-bot" }
func (p *Provider) Channel() domain.Channel { return domain.ChannelTelegram }

type sendMessageRequest struct {
	ChatID    int64  `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result,omitempty"`
	Description string          `json:"description,omitempty"`
}

type messageResult struct {
	MessageID int `json:"message_id"`
}

func (p *Provider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	tc, ok := msg.Contact.(*domain.TelegramContact)
	if !ok {
		return "", fmt.Errorf("telegram provider: expected *TelegramContact, got %T", msg.Contact)
	}

	text := msg.BodyText
	parseMode := ""
	if msg.BodyHTML != "" {
		text = msg.BodyHTML
		parseMode = "HTML"
	}

	body := sendMessageRequest{
		ChatID:    tc.ChatID,
		Text:      text,
		ParseMode: parseMode,
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("marshal sendMessage: %w", err)
	}

	url := fmt.Sprintf("%s/bot%s/sendMessage", p.apiBaseURL, p.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("telegram send: %w", err)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)
	var apiResp apiResponse
	if err := json.Unmarshal(rawBody, &apiResp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if !apiResp.OK {
		return "", fmt.Errorf("telegram api error: %s", apiResp.Description)
	}

	var result messageResult
	if err := json.Unmarshal(apiResp.Result, &result); err != nil {
		return "", fmt.Errorf("decode result: %w", err)
	}

	return strconv.Itoa(result.MessageID), nil
}

func (p *Provider) HealthCheck(ctx context.Context) error {
	url := fmt.Sprintf("%s/bot%s/getMe", p.apiBaseURL, p.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("telegram health check: %w", err)
	}
	defer resp.Body.Close()

	var apiResp apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return fmt.Errorf("decode health response: %w", err)
	}

	if !apiResp.OK {
		return fmt.Errorf("telegram health check failed: %s", apiResp.Description)
	}
	return nil
}
```

- [ ] **Step 4: Запустить тесты**

```bash
go test ./internal/provider/telegram/... -v
```

Ожидаем: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/provider/telegram/
git commit -m "feat: add Telegram Bot API provider"
```

---

## Task 7: Telegram Kafka worker

**Files:**
- Create: `internal/worker/telegram/worker.go`
- Create: `internal/worker/telegram/worker_test.go`

- [ ] **Step 1: Написать тест для воркера**

`internal/worker/telegram/worker_test.go`:

```go
package telegram_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/provider"
	"notifier/internal/worker/telegram"
)

// mockProvider имитирует provider.Provider.
type mockProvider struct {
	name    string
	sendErr error
	sent    []*domain.Message
}

func (m *mockProvider) Name() string                    { return m.name }
func (m *mockProvider) Channel() domain.Channel         { return domain.ChannelTelegram }
func (m *mockProvider) HealthCheck(_ context.Context) error { return nil }
func (m *mockProvider) Send(_ context.Context, msg *domain.Message) (string, error) {
	m.sent = append(m.sent, msg)
	return "ext-123", m.sendErr
}

type mockStore struct{ updated []uuid.UUID }

func (m *mockStore) UpdateChannelStatus(_ context.Context, id uuid.UUID, _ domain.Status, _, _, _ string) error {
	m.updated = append(m.updated, id)
	return nil
}
func (m *mockStore) UpdateNotificationStatus(_ context.Context, _ uuid.UUID, _ domain.Status) error {
	return nil
}

type mockProducer struct{ published int }

func (m *mockProducer) Publish(_ context.Context, _ string, _, _ []byte) error {
	m.published++
	return nil
}

type mockConsumer struct{ msg kafkamsg.ConsumedMessage }

func (m *mockConsumer) Consume(_ context.Context, h kafkamsg.HandlerFunc) error {
	return h(context.Background(), m.msg)
}

func buildKafkaMsg(chatID int64) kafkamsg.ConsumedMessage {
	km := kafkamsg.Message{
		NotificationID: uuid.New().String(),
		ChannelID:      uuid.New().String(),
		UserID:         "user-1",
		Channel:        "telegram",
		ContactType:    "telegram",
		ContactData:    map[string]string{"chat_id": "123456789"},
		BodyText:       "Hello!",
		Metadata:       kafkamsg.Metadata{Type: "test", MaxAttempts: 1},
		CreatedAt:      time.Now(),
	}
	raw, _ := json.Marshal(km)
	return kafkamsg.ConsumedMessage{Value: raw}
}

func TestTelegramWorker_DeliverSuccess(t *testing.T) {
	reg := provider.NewRegistry()
	mp := &mockProvider{name: "telegram-bot"}
	reg.Register(mp, 1)

	st := &mockStore{}
	prod := &mockProducer{}
	cons := &mockConsumer{msg: buildKafkaMsg(123456789)}

	w := telegram.New(cons, reg, st, prod, zap.NewNop())
	err := w.Run(context.Background())
	require.NoError(t, err)
	require.Len(t, mp.sent, 1)
	require.Equal(t, int64(123456789), mp.sent[0].Contact.(*domain.TelegramContact).ChatID)
}

func TestTelegramWorker_DLQOnFailure(t *testing.T) {
	reg := provider.NewRegistry()
	reg.Register(&mockProvider{name: "telegram-bot", sendErr: fmt.Errorf("fail")}, 1)

	prod := &mockProducer{}
	cons := &mockConsumer{msg: buildKafkaMsg(999)}

	w := telegram.New(cons, reg, &mockStore{}, prod, zap.NewNop())
	w.Run(context.Background())

	require.Equal(t, 1, prod.published)
}
```

Добавить `"fmt"` в импорты теста.

- [ ] **Step 2: Создать internal/worker/telegram/worker.go**

Полностью скопировать структуру `internal/worker/sms/worker.go`, адаптировав для Telegram:

```go
package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/provider"
	chstore "notifier/internal/storage/clickhouse"
)

type NotificationStore interface {
	UpdateChannelStatus(ctx context.Context, id uuid.UUID, status domain.Status, provider, externalID, errMsg string) error
	UpdateNotificationStatus(ctx context.Context, id uuid.UUID, status domain.Status) error
}

type KafkaConsumer interface {
	Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error
}

type KafkaProducer interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

type EventWriter interface {
	WriteEvent(ctx context.Context, event chstore.NotificationEvent) error
}

type TelegramWorker struct {
	consumer    KafkaConsumer
	registry    *provider.Registry
	store       NotificationStore
	producer    KafkaProducer
	eventWriter EventWriter
	logger      *zap.Logger
}

func New(
	consumer KafkaConsumer,
	registry *provider.Registry,
	store NotificationStore,
	producer KafkaProducer,
	logger *zap.Logger,
) *TelegramWorker {
	return &TelegramWorker{
		consumer: consumer,
		registry: registry,
		store:    store,
		producer: producer,
		logger:   logger,
	}
}

func (w *TelegramWorker) WithEventWriter(ew EventWriter) *TelegramWorker {
	w.eventWriter = ew
	return w
}

func (w *TelegramWorker) Run(ctx context.Context) error {
	w.logger.Info("telegram worker started")
	var wg sync.WaitGroup
	err := w.consumer.Consume(ctx, func(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
		wg.Add(1)
		defer wg.Done()
		return w.handle(ctx, msg)
	})
	wg.Wait()
	return err
}

func (w *TelegramWorker) handle(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
	var km kafkamsg.Message
	if err := json.Unmarshal(msg.Value, &km); err != nil {
		w.logger.Error("unmarshal kafka message", zap.Error(err))
		return nil
	}

	domainMsg := kafkaToDomain(&km)
	providers := w.registry.Get(domain.ChannelTelegram)

	channelID, err := uuid.Parse(km.ChannelID)
	if err != nil {
		w.logger.Error("parse channel_id", zap.Error(err))
		return nil
	}

	var lastErr error
	for _, p := range providers {
		extID, err := w.sendWithRetry(ctx, p, domainMsg, km.Metadata.MaxAttempts)
		if err != nil {
			if errors.Is(err, provider.ErrCircuitOpen) {
				w.logger.Debug("circuit breaker open, skipping provider",
					zap.String("provider", p.Name()),
				)
			} else {
				w.logger.Warn("provider failed",
					zap.String("provider", p.Name()),
					zap.Error(err),
				)
			}
			lastErr = err
			continue
		}

		notifID, _ := uuid.Parse(km.NotificationID)
		_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusDelivered, p.Name(), extID, "")
		_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusDelivered)
		w.writeEvent(ctx, &km, p.Name(), "delivered")
		w.logger.Info("telegram delivered",
			zap.String("notification_id", km.NotificationID),
			zap.String("provider", p.Name()),
			zap.String("external_id", extID),
		)
		return nil
	}

	notifID, _ := uuid.Parse(km.NotificationID)
	_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusFailed, "", "", fmt.Sprintf("%v", lastErr))
	_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusFailed)
	w.writeEvent(ctx, &km, "", "failed")
	_ = w.producer.Publish(ctx, kafkamsg.TopicDLQ, []byte(km.UserID), msg.Value)
	w.logger.Error("all providers failed, sent to DLQ",
		zap.String("notification_id", km.NotificationID),
		zap.Error(lastErr),
	)
	return lastErr
}

func (w *TelegramWorker) sendWithRetry(ctx context.Context, p provider.Provider, msg *domain.Message, maxAttempts int) (string, error) {
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	backoff := time.Second
	var lastErr error
	for i := 0; i < maxAttempts; i++ {
		extID, err := p.Send(ctx, msg)
		if err == nil {
			return extID, nil
		}
		if errors.Is(err, provider.ErrCircuitOpen) {
			return "", err
		}
		lastErr = err
		if i < maxAttempts-1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}
	}
	return "", lastErr
}

func (w *TelegramWorker) writeEvent(ctx context.Context, km *kafkamsg.Message, providerName, status string) {
	if w.eventWriter == nil {
		return
	}
	event := chstore.NotificationEvent{
		EventTime:      time.Now().UTC(),
		NotificationID: km.NotificationID,
		UserID:         km.UserID,
		Type:           km.Metadata.Type,
		Channel:        km.Channel,
		Provider:       providerName,
		Status:         status,
	}
	go func() {
		if err := w.eventWriter.WriteEvent(context.Background(), event); err != nil {
			w.logger.Warn("clickhouse write event failed", zap.Error(err))
		}
	}()
}

func kafkaToDomain(km *kafkamsg.Message) *domain.Message {
	notifID, _ := uuid.Parse(km.NotificationID)
	contact := domain.ContactFromKafka(km.ContactType, km.To, km.ContactData)
	return &domain.Message{
		NotificationID: notifID,
		UserID:         km.UserID,
		Channel:        domain.Channel(km.Channel),
		Priority:       domain.Priority(km.Priority),
		To:             contact.PrimaryAddress(),
		Contact:        contact,
		Subject:        km.Subject,
		BodyHTML:       km.BodyHTML,
		BodyText:       km.BodyText,
		Metadata: domain.MessageMetadata{
			Type:        km.Metadata.Type,
			TemplateID:  km.Metadata.TemplateID,
			Attempt:     km.Metadata.Attempt,
			MaxAttempts: km.Metadata.MaxAttempts,
		},
	}
}
```

- [ ] **Step 3: Запустить тесты**

```bash
go test ./internal/worker/telegram/... -v
```

Ожидаем: PASS

- [ ] **Step 4: Commit**

```bash
git add internal/worker/telegram/
git commit -m "feat: add Telegram Kafka worker"
```

---

## Task 8: Redis deep link token store

**Files:**
- Create: `internal/storage/redis/link.go`

- [ ] **Step 1: Создать link.go**

```go
package redis

import (
	"context"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const telegramLinkPrefix = "tg:link:"

// TelegramLinkStore хранит deep link токены для привязки Telegram.
type TelegramLinkStore struct {
	client *goredis.Client
}

func NewTelegramLinkStore(client *goredis.Client) *TelegramLinkStore {
	return &TelegramLinkStore{client: client}
}

// Save сохраняет токен → userID с заданным TTL.
func (s *TelegramLinkStore) Save(ctx context.Context, token, userID string, ttl time.Duration) error {
	return s.client.Set(ctx, telegramLinkPrefix+token, userID, ttl).Err()
}

// Get возвращает userID по токену. Ошибка если токен не найден или истёк.
func (s *TelegramLinkStore) Get(ctx context.Context, token string) (string, error) {
	userID, err := s.client.Get(ctx, telegramLinkPrefix+token).Result()
	if errors.Is(err, goredis.Nil) {
		return "", errors.New("link token not found or expired")
	}
	return userID, err
}

// Delete удаляет использованный токен.
func (s *TelegramLinkStore) Delete(ctx context.Context, token string) error {
	return s.client.Del(ctx, telegramLinkPrefix+token).Err()
}
```

- [ ] **Step 2: Собрать**

```bash
go build ./internal/storage/redis/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/storage/redis/link.go
git commit -m "feat: add TelegramLinkStore for deep link tokens"
```

---

## Task 9: Contact REST API handler

**Files:**
- Create: `internal/api/handler/contact.go`
- Create: `internal/api/handler/contact_test.go`

- [ ] **Step 1: Написать тесты**

`internal/api/handler/contact_test.go`:

```go
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/api/handler"
	"notifier/internal/domain"
	"notifier/internal/storage/postgres"
)

type mockContactStore struct {
	contacts []postgres.UserContact
	upserted []domain.Contact
}

func (m *mockContactStore) Upsert(_ context.Context, _ string, c domain.Contact) error {
	m.upserted = append(m.upserted, c)
	return nil
}

func (m *mockContactStore) ListByUserID(_ context.Context, _ string) ([]postgres.UserContact, error) {
	return m.contacts, nil
}

func (m *mockContactStore) Delete(_ context.Context, _, _ string) error { return nil }

type mockLinkStore struct{ token string }

func (m *mockLinkStore) Save(_ context.Context, token, _ string, _ time.Duration) error {
	m.token = token
	return nil
}

func TestContactHandler_Create_Telegram(t *testing.T) {
	store := &mockContactStore{}
	linkStore := &mockLinkStore{}
	h := handler.NewContactHandler(store, linkStore, "mybot", zap.NewNop())

	body, _ := json.Marshal(map[string]any{
		"type": "telegram",
		"data": map[string]any{"chat_id": 123456789, "username": "john"},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	rec := httptest.NewRecorder()

	h.Create(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Len(t, store.upserted, 1)
	tc := store.upserted[0].(*domain.TelegramContact)
	require.Equal(t, int64(123456789), tc.ChatID)
}

func TestContactHandler_GenerateLink(t *testing.T) {
	store := &mockContactStore{}
	linkStore := &mockLinkStore{}
	h := handler.NewContactHandler(store, linkStore, "mybot", zap.NewNop())

	req := httptest.NewRequest(http.MethodPost, "/v1/contacts/telegram/link", nil)
	req = req.WithContext(withUserID(req.Context(), "user-2"))
	rec := httptest.NewRecorder()

	h.GenerateLink(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	require.Contains(t, resp["link"], "t.me/mybot?start=")
	require.NotEmpty(t, linkStore.token)
}

func withUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, handler.ContextKeyUserID, userID)
}
```

- [ ] **Step 2: Создать contact.go**

`internal/api/handler/contact.go`:

```go
package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	"notifier/internal/storage/postgres"
)

type ContactStoreInterface interface {
	Upsert(ctx context.Context, userID string, c domain.Contact) error
	ListByUserID(ctx context.Context, userID string) ([]postgres.UserContact, error)
	Delete(ctx context.Context, contactID, userID string) error
}

type LinkStoreInterface interface {
	Save(ctx context.Context, token, userID string, ttl time.Duration) error
}

type ContactHandler struct {
	store       ContactStoreInterface
	linkStore   LinkStoreInterface
	botUsername string
	logger      *zap.Logger
}

func NewContactHandler(store ContactStoreInterface, linkStore LinkStoreInterface, botUsername string, logger *zap.Logger) *ContactHandler {
	return &ContactHandler{store: store, linkStore: linkStore, botUsername: botUsername, logger: logger}
}

type createContactRequest struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

// Create godoc
// @Summary Создать контакт
// @Tags contacts
// @Accept json
// @Produce json
// @Param request body createContactRequest true "Данные контакта"
// @Success 201
// @Security BearerAuth
// @Router /v1/contacts [post]
func (h *ContactHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(ContextKeyUserID).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "missing user_id")
		return
	}

	var req createContactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	contact, err := parseContactFromRequest(req.Type, req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := contact.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := h.store.Upsert(r.Context(), userID, contact); err != nil {
		h.logger.Error("upsert contact", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.WriteHeader(http.StatusCreated)
}

// List godoc
// @Summary Список контактов
// @Tags contacts
// @Produce json
// @Success 200
// @Security BearerAuth
// @Router /v1/contacts [get]
func (h *ContactHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(ContextKeyUserID).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "missing user_id")
		return
	}

	contacts, err := h.store.ListByUserID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type item struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Address string `json:"address"`
	}

	result := make([]item, 0, len(contacts))
	for _, uc := range contacts {
		result = append(result, item{
			ID:      uc.ID,
			Type:    string(uc.Contact.Type()),
			Address: uc.Contact.PrimaryAddress(),
		})
	}

	writeJSON(w, http.StatusOK, result)
}

// Delete godoc
// @Summary Удалить контакт
// @Tags contacts
// @Param id path string true "Contact ID"
// @Success 204
// @Security BearerAuth
// @Router /v1/contacts/{id} [delete]
func (h *ContactHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(ContextKeyUserID).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "missing user_id")
		return
	}

	contactID := r.PathValue("id")
	if contactID == "" {
		writeError(w, http.StatusBadRequest, "missing contact id")
		return
	}

	if err := h.store.Delete(r.Context(), contactID, userID); err != nil {
		writeError(w, http.StatusNotFound, "contact not found")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GenerateLink создаёт deep link для привязки Telegram.
// @Summary Сгенерировать Telegram deep link
// @Tags contacts
// @Produce json
// @Success 200
// @Security BearerAuth
// @Router /v1/contacts/telegram/link [post]
func (h *ContactHandler) GenerateLink(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(ContextKeyUserID).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "missing user_id")
		return
	}

	token := uuid.New().String()
	if err := h.linkStore.Save(r.Context(), token, userID, 24*time.Hour); err != nil {
		h.logger.Error("save link token", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	link := fmt.Sprintf("https://t.me/%s?start=%s", h.botUsername, token)
	writeJSON(w, http.StatusOK, map[string]string{"link": link})
}

func parseContactFromRequest(contactType string, data map[string]any) (domain.Contact, error) {
	switch domain.ContactType(contactType) {
	case domain.ContactTypeEmail:
		addr, _ := data["address"].(string)
		return &domain.EmailContact{Address: addr}, nil
	case domain.ContactTypePhone:
		num, _ := data["number"].(string)
		cc, _ := data["country_code"].(string)
		return &domain.PhoneContact{Number: num, CountryCode: cc}, nil
	case domain.ContactTypeTelegram:
		chatID, _ := data["chat_id"].(float64)
		username, _ := data["username"].(string)
		return &domain.TelegramContact{ChatID: int64(chatID), Username: username}, nil
	default:
		return nil, fmt.Errorf("unknown contact type: %s", contactType)
	}
}
```

- [ ] **Step 3: Добавить ContextKeyUserID в существующий middleware (если не существует)**

Проверить `internal/api/middleware/auth.go` — должен устанавливать `ContextKeyUserID` в context. Если ключ определён в другом месте:

```bash
grep -rn "ContextKeyUserID\|userID\|user_id" internal/api/middleware/ | head -10
```

Если ключ называется иначе — найти правильное имя и использовать его в ContactHandler.

- [ ] **Step 4: Запустить тесты**

```bash
go test ./internal/api/handler/... -run TestContactHandler -v
```

Ожидаем: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/handler/contact.go internal/api/handler/contact_test.go
git commit -m "feat: add ContactHandler (CRUD + Telegram deep link)"
```

---

## Task 10: Telegram webhook handler

**Files:**
- Create: `internal/api/handler/telegram_webhook.go`
- Create: `internal/api/handler/telegram_webhook_test.go`

- [ ] **Step 1: Написать тест**

`internal/api/handler/telegram_webhook_test.go`:

```go
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/api/handler"
	"notifier/internal/domain"
)

type mockWebhookLinkStore struct {
	data   map[string]string
	stored []domain.Contact
}

func (m *mockWebhookLinkStore) Get(_ context.Context, token string) (string, error) {
	if v, ok := m.data[token]; ok {
		return v, nil
	}
	return "", fmt.Errorf("not found")
}

func (m *mockWebhookLinkStore) Delete(_ context.Context, _ string) error { return nil }

type mockWebhookContactStore struct{ contacts []domain.Contact }

func (m *mockWebhookContactStore) Upsert(_ context.Context, _ string, c domain.Contact) error {
	m.contacts = append(m.contacts, c)
	return nil
}

func buildUpdate(chatID int64, text string) []byte {
	update := map[string]any{
		"update_id": 1,
		"message": map[string]any{
			"message_id": 10,
			"from":       map[string]any{"id": chatID, "username": "testuser"},
			"chat":       map[string]any{"id": chatID, "type": "private"},
			"text":       text,
		},
	}
	raw, _ := json.Marshal(update)
	return raw
}

func TestTelegramWebhook_StartCommand(t *testing.T) {
	linkStore := &mockWebhookLinkStore{
		data: map[string]string{"valid-token": "user-42"},
	}
	contactStore := &mockWebhookContactStore{}

	h := handler.NewTelegramWebhookHandler(linkStore, contactStore, "secret", zap.NewNop())

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildUpdate(999888777, "/start valid-token")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, contactStore.contacts, 1)
	tc := contactStore.contacts[0].(*domain.TelegramContact)
	require.Equal(t, int64(999888777), tc.ChatID)
}

func TestTelegramWebhook_InvalidSecret(t *testing.T) {
	h := handler.NewTelegramWebhookHandler(
		&mockWebhookLinkStore{data: map[string]string{}},
		&mockWebhookContactStore{},
		"secret", zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildUpdate(1, "/start tok")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "wrong-secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestTelegramWebhook_NonStartMessage(t *testing.T) {
	contactStore := &mockWebhookContactStore{}
	h := handler.NewTelegramWebhookHandler(
		&mockWebhookLinkStore{data: map[string]string{}},
		contactStore,
		"secret", zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildUpdate(1, "hello")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, contactStore.contacts)
}
```

- [ ] **Step 2: Создать telegram_webhook.go**

```go
package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"go.uber.org/zap"

	"notifier/internal/domain"
)

type WebhookLinkStore interface {
	Get(ctx context.Context, token string) (string, error)
	Delete(ctx context.Context, token string) error
}

type WebhookContactUpsert interface {
	Upsert(ctx context.Context, userID string, c domain.Contact) error
}

// TelegramWebhookHandler обрабатывает обновления от Telegram Bot API.
type TelegramWebhookHandler struct {
	linkStore    WebhookLinkStore
	contactStore WebhookContactUpsert
	secret       string
	logger       *zap.Logger
}

func NewTelegramWebhookHandler(
	linkStore WebhookLinkStore,
	contactStore WebhookContactUpsert,
	secret string,
	logger *zap.Logger,
) *TelegramWebhookHandler {
	return &TelegramWebhookHandler{
		linkStore:    linkStore,
		contactStore: contactStore,
		secret:       secret,
		logger:       logger,
	}
}

type telegramUpdate struct {
	UpdateID int `json:"update_id"`
	Message  *struct {
		MessageID int `json:"message_id"`
		From      *struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		} `json:"from"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

// Handle godoc
// @Summary Telegram webhook
// @Tags telegram
// @Accept json
// @Success 200
// @Router /telegram/webhook [post]
func (h *TelegramWebhookHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if h.secret != "" && r.Header.Get("X-Telegram-Bot-Api-Secret-Token") != h.secret {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var update telegramUpdate
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		// Telegram требует 200 даже при ошибках — иначе будет retry-шторм
		w.WriteHeader(http.StatusOK)
		return
	}

	if update.Message == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	text := strings.TrimSpace(update.Message.Text)
	if !strings.HasPrefix(text, "/start ") {
		w.WriteHeader(http.StatusOK)
		return
	}

	token := strings.TrimPrefix(text, "/start ")
	token = strings.TrimSpace(token)

	chatID := update.Message.Chat.ID
	username := ""
	if update.Message.From != nil {
		username = update.Message.From.Username
	}

	userID, err := h.linkStore.Get(r.Context(), token)
	if err != nil {
		h.logger.Warn("telegram link token not found or expired",
			zap.String("token", token),
			zap.Error(err),
		)
		w.WriteHeader(http.StatusOK)
		return
	}

	contact := &domain.TelegramContact{ChatID: chatID, Username: username}
	if err := h.contactStore.Upsert(r.Context(), userID, contact); err != nil {
		h.logger.Error("upsert telegram contact", zap.Error(err))
		w.WriteHeader(http.StatusOK)
		return
	}

	_ = h.linkStore.Delete(r.Context(), token)

	h.logger.Info("telegram contact registered",
		zap.String("user_id", userID),
		zap.Int64("chat_id", chatID),
	)

	w.WriteHeader(http.StatusOK)
}
```

- [ ] **Step 3: Запустить тесты**

```bash
go test ./internal/api/handler/... -run TestTelegramWebhook -v
```

Ожидаем: PASS

- [ ] **Step 4: Commit**

```bash
git add internal/api/handler/telegram_webhook.go internal/api/handler/telegram_webhook_test.go
git commit -m "feat: add Telegram webhook handler (deep link registration)"
```

---

## Task 11: Router + main.go wiring

**Files:**
- Modify: `internal/api/router.go`
- Modify: `cmd/api/main.go`

- [ ] **Step 1: Обновить router.go — добавить маршруты контактов и webhook**

Добавить параметры `contactHandler *handler.ContactHandler` и `telegramWebhook *handler.TelegramWebhookHandler` в `NewRouter`:

```go
func NewRouter(
	authSvc *auth.Service,
	adminKey string,
	logger *zap.Logger,
	metrics *telemetry.Metrics,
	profilerHandler *profiler.Handler,
	authHandler *handler.AuthHandler,
	adminHandler *handler.AdminHandler,
	notifHandler *handler.NotificationHandler,
	healthHandler *handler.HealthHandler,
	wsHandler *handler.WebSocketHandler,
	prefsHandler *handler.PreferencesHandler,
	templateHandler *handler.TemplateHandler,
	attachmentHandler *handler.AttachmentHandler,
	bulkHandler *handler.BulkHandler,
	contactHandler *handler.ContactHandler,
	telegramWebhook *handler.TelegramWebhookHandler,
) http.Handler {
```

В публичных эндпоинтах добавить webhook:
```go
// Telegram webhook — публичный, верифицируется по secret
r.Post("/telegram/webhook", telegramWebhook.Handle)
```

В JWT-группе добавить контакты:
```go
r.With(middleware.RequireScope("contacts:write")).Post("/v1/contacts", contactHandler.Create)
r.With(middleware.RequireScope("contacts:read")).Get("/v1/contacts", contactHandler.List)
r.With(middleware.RequireScope("contacts:write")).Delete("/v1/contacts/{id}", contactHandler.Delete)
r.With(middleware.RequireScope("contacts:write")).Post("/v1/contacts/telegram/link", contactHandler.GenerateLink)
```

- [ ] **Step 2: Добавить scope contacts в admin.go**

В `internal/api/handler/admin.go` добавить в `validScopes`:
```go
"contacts:read":  {},
"contacts:write": {},
```

- [ ] **Step 3: Обновить main.go — wire Telegram компонентов**

В `cmd/api/main.go`:

```go
// Contact store
contactStore := pgstore.NewContactStore(pool)

// Telegram link store
telegramLinkStore := redisstore.NewTelegramLinkStore(redisClient)

// Notification service — подключить contact store
notifService.WithContactStore(contactStore)

// Telegram provider + registry
if cfg.Providers.Telegram.BotToken != "" {
    tgProvider := tgprovider.NewProvider(cfg.Providers.Telegram.BotToken)
    registry.Register(tgProvider, 1)
}

// Telegram Kafka consumer + worker
tgConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicTelegram, cfg.Kafka.ConsumerGroup)
tgWorker := tgworker.New(tgConsumer, registry, store, kafkaProducer, logger)

// Handlers
contactHandler := handler.NewContactHandler(
    contactStore,
    telegramLinkStore,
    cfg.Providers.Telegram.BotUsername,
    logger,
)
telegramWebhookHandler := handler.NewTelegramWebhookHandler(
    telegramLinkStore,
    contactStore,
    cfg.Providers.Telegram.WebhookSecret,
    logger,
)

// Router (добавить новые handlers в вызов)
router := api.NewRouter(..., contactHandler, telegramWebhookHandler)
```

Запустить Telegram worker горутиной:
```go
go func() {
    if err := tgWorker.Run(ctx); err != nil {
        errCh <- fmt.Errorf("telegram worker: %w", err)
    }
}()
```

Добавить импорты:
```go
tgprovider "notifier/internal/provider/telegram"
tgworker   "notifier/internal/worker/telegram"
```

- [ ] **Step 4: Собрать всё**

```bash
go build ./...
```

Ожидаем: PASS (без ошибок компиляции)

- [ ] **Step 5: Запустить все тесты**

```bash
go test ./... 2>&1 | tail -20
```

Ожидаем: все PASS (или SKIP для интеграционных без ENV)

- [ ] **Step 6: Commit**

```bash
git add internal/api/router.go internal/api/handler/admin.go cmd/api/main.go
git commit -m "feat: wire Telegram channel (provider, worker, contact API, webhook) into main"
```

---

## Task 12: Обновить progress.md

- [ ] **Step 1: Отметить все шаги выполненными в docs/progress.md**

```bash
git add docs/progress.md
git commit -m "docs: mark Telegram channel implementation complete"
```

---

## Самопроверка плана

### Покрытие спека

| Требование | Задача |
|---|---|
| Contact interface + типы | Task 1 |
| DB user_contacts | Task 3 |
| Contact store CRUD | Task 3 |
| domain.Message.Contact | Task 1 |
| Kafka ContactType/ContactData | Task 2 |
| Notification service auto-lookup | Task 4 |
| Telegram provider Bot API | Task 6 |
| Telegram Kafka topic + worker | Task 7 |
| Contact REST API (CRUD) | Task 9 |
| Deep link token (Redis, 24h TTL) | Task 8, 9 |
| Telegram webhook + secret verify | Task 10 |
| ChannelTelegram константа | Task 1 |
| Конфиг BotToken/Username/Secret | Task 5 |
| Wiring main.go | Task 11 |

Все требования покрыты.

### Типовая согласованность

- `ContactFromKafka` (Task 1) используется в `kafkaToDomain` (Task 2, 7) — типы совпадают
- `ContactToKafka` (Task 1) вызывается в `buildOutboxEvents` (Task 4) — типы совпадают
- `ContactStore` из Task 3 реализует `ContactStoreInterface` (Task 9) и `WebhookContactUpsert` (Task 10) — методы совпадают
- `TelegramLinkStore` из Task 8 реализует `LinkStoreInterface` (Task 9) и `WebhookLinkStore` (Task 10)
- `NewRouter` получает `*handler.ContactHandler` и `*handler.TelegramWebhookHandler` (Tasks 9, 10, 11)

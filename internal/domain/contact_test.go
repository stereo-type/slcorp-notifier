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

func TestContactToKafka_Email(t *testing.T) {
	c := &domain.EmailContact{Address: "a@b.com"}
	ct, data := domain.ContactToKafka(c)
	require.Equal(t, "email", ct)
	require.Equal(t, "a@b.com", data["address"])
}

func TestContactFromKafka_Telegram(t *testing.T) {
	c := domain.ContactFromKafka("telegram", "", map[string]string{"chat_id": "999", "username": "bot"})
	tc, ok := c.(*domain.TelegramContact)
	require.True(t, ok)
	require.Equal(t, int64(999), tc.ChatID)
	require.Equal(t, "bot", tc.Username)
}

func TestContactFromKafka_Email(t *testing.T) {
	c := domain.ContactFromKafka("email", "", map[string]string{"address": "x@y.com"})
	ec, ok := c.(*domain.EmailContact)
	require.True(t, ok)
	require.Equal(t, "x@y.com", ec.Address)
}

func TestContactFromKafka_Fallback(t *testing.T) {
	c := domain.ContactFromKafka("", "user@example.com", nil)
	ec, ok := c.(*domain.EmailContact)
	require.True(t, ok)
	require.Equal(t, "user@example.com", ec.Address)
}

func TestContactFromKafka_EmailFallbackFromTo(t *testing.T) {
	c := domain.ContactFromKafka("email", "fallback@x.com", map[string]string{})
	ec, ok := c.(*domain.EmailContact)
	require.True(t, ok)
	require.Equal(t, "fallback@x.com", ec.Address)
}

func TestMarshalUnmarshalContact_Telegram(t *testing.T) {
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

func TestMarshalUnmarshalContact_Email(t *testing.T) {
	original := &domain.EmailContact{Address: "test@test.com"}
	raw, err := domain.MarshalContact(original)
	require.NoError(t, err)

	restored, err := domain.UnmarshalContact(raw)
	require.NoError(t, err)

	ec, ok := restored.(*domain.EmailContact)
	require.True(t, ok)
	require.Equal(t, "test@test.com", ec.Address)
}

func TestUnmarshalContact_UnknownType(t *testing.T) {
	_, err := domain.UnmarshalContact([]byte(`{"type":"unknown","data":{}}`))
	require.Error(t, err)
}

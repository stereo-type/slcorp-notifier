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

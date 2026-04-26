package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notifier/internal/domain"
)

// UserContact — контакт пользователя с идентификатором из БД.
type UserContact struct {
	ID      string
	UserID  string
	Contact domain.Contact
}

// ContactStore хранит типизированные контакты пользователей.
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

// GetByUserIDAndType возвращает контакт заданного типа. Ошибка pgx.ErrNoRows если не найден.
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

// ListByUserID возвращает все контакты пользователя упорядоченные по дате создания.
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

package postgres

import (
	"context"
	"fmt"
	"time"

	"notifier/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ClientStore struct {
	db *pgxpool.Pool
}

func NewClientStore(db *pgxpool.Pool) *ClientStore {
	return &ClientStore{db: db}
}

func (s *ClientStore) Create(ctx context.Context, c *domain.Client) error {
	row := s.db.QueryRow(ctx, `
		INSERT INTO clients (client_id, client_secret_hash, name, scopes)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, c.ClientID, c.ClientSecretHash, c.Name, c.Scopes)
	return row.Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
}

func (s *ClientStore) GetByClientID(ctx context.Context, clientID string) (*domain.Client, error) {
	var c domain.Client
	row := s.db.QueryRow(ctx, `
		SELECT id, client_id, client_secret_hash, name, scopes, revoked_at, created_at, updated_at
		FROM clients WHERE client_id = $1
	`, clientID)
	err := row.Scan(&c.ID, &c.ClientID, &c.ClientSecretHash, &c.Name, &c.Scopes,
		&c.RevokedAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("client not found: %w", err)
	}
	return &c, nil
}

func (s *ClientStore) Revoke(ctx context.Context, id string) error {
	now := time.Now()
	_, err := s.db.Exec(ctx, `
		UPDATE clients SET revoked_at = $1, updated_at = $1 WHERE id = $2
	`, now, id)
	return err
}

func (s *ClientStore) List(ctx context.Context) ([]*domain.Client, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, client_id, client_secret_hash, name, scopes, revoked_at, created_at, updated_at
		FROM clients ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clients []*domain.Client
	for rows.Next() {
		var c domain.Client
		if err := rows.Scan(&c.ID, &c.ClientID, &c.ClientSecretHash, &c.Name, &c.Scopes,
			&c.RevokedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		clients = append(clients, &c)
	}
	return clients, rows.Err()
}

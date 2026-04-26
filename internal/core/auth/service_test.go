package auth_test

import (
	"context"
	"testing"
	"time"

	"notifier/internal/core/auth"
	"notifier/internal/domain"

	"github.com/stretchr/testify/require"
)

type mockClientStore struct {
	client *domain.Client
	err    error
}

func (m *mockClientStore) GetByClientID(_ context.Context, _ string) (*domain.Client, error) {
	return m.client, m.err
}

func mustHash(password string) string {
	h, err := auth.HashSecret(password)
	if err != nil {
		panic(err)
	}
	return h
}

func TestAuthService_IssueToken_Success(t *testing.T) {
	store := &mockClientStore{
		client: &domain.Client{
			ID:               "uuid-1",
			ClientID:         "svc-1",
			ClientSecretHash: mustHash("secret123"),
			Name:             "Service 1",
			Scopes:           []string{"notifications:write"},
		},
	}
	svc := auth.NewService(store, "jwt-secret-key", time.Hour)

	token, expiresIn, err := svc.IssueToken(context.Background(), "svc-1", "secret123")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.EqualValues(t, 3600, expiresIn)
}

func TestAuthService_IssueToken_WrongSecret(t *testing.T) {
	store := &mockClientStore{
		client: &domain.Client{
			ClientSecretHash: mustHash("correct"),
		},
	}
	svc := auth.NewService(store, "jwt-secret-key", time.Hour)

	_, _, err := svc.IssueToken(context.Background(), "svc-1", "wrong")
	require.ErrorIs(t, err, auth.ErrInvalidCredentials)
}

func TestAuthService_IssueToken_RevokedClient(t *testing.T) {
	now := time.Now()
	store := &mockClientStore{
		client: &domain.Client{
			ClientSecretHash: mustHash("secret"),
			RevokedAt:        &now,
		},
	}
	svc := auth.NewService(store, "jwt-secret-key", time.Hour)

	_, _, err := svc.IssueToken(context.Background(), "svc-1", "secret")
	require.ErrorIs(t, err, auth.ErrClientRevoked)
}

func TestAuthService_ValidateClaims(t *testing.T) {
	store := &mockClientStore{
		client: &domain.Client{
			ClientSecretHash: mustHash("s"),
			Scopes:           []string{"notifications:write"},
		},
	}
	svc := auth.NewService(store, "jwt-secret-key", time.Hour)

	token, _, err := svc.IssueToken(context.Background(), "svc-1", "s")
	require.NoError(t, err)

	claims, err := svc.ValidateClaims(token)
	require.NoError(t, err)
	require.Equal(t, []string{"notifications:write"}, claims.Scopes)
}

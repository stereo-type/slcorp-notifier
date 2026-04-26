package postgres_test

import (
	"context"
	"testing"

	"notifier/internal/domain"
	"notifier/internal/storage/postgres"

	"github.com/stretchr/testify/require"
)

func TestClientStore_CreateAndGet(t *testing.T) {
	db := testDB(t)
	store := postgres.NewClientStore(db)
	ctx := context.Background()

	client := &domain.Client{
		ClientID:         "test-service-" + t.Name(),
		ClientSecretHash: "hashed-secret",
		Name:             "Test Service",
		Scopes:           []string{"notifications:write", "notifications:read"},
	}

	err := store.Create(ctx, client)
	require.NoError(t, err)
	require.NotEmpty(t, client.ID)

	got, err := store.GetByClientID(ctx, client.ClientID)
	require.NoError(t, err)
	require.Equal(t, client.ClientID, got.ClientID)
	require.Equal(t, []string{"notifications:write", "notifications:read"}, got.Scopes)
	require.Nil(t, got.RevokedAt)
}

func TestClientStore_Revoke(t *testing.T) {
	db := testDB(t)
	store := postgres.NewClientStore(db)
	ctx := context.Background()

	client := &domain.Client{
		ClientID:         "revoke-service-" + t.Name(),
		ClientSecretHash: "hashed",
		Name:             "Revoke Test",
		Scopes:           []string{"notifications:read"},
	}
	require.NoError(t, store.Create(ctx, client))

	err := store.Revoke(ctx, client.ID)
	require.NoError(t, err)

	got, err := store.GetByClientID(ctx, client.ClientID)
	require.NoError(t, err)
	require.NotNil(t, got.RevokedAt)
	require.True(t, got.IsRevoked())
}

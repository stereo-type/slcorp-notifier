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

	contacts, err := store.ListByUserID(ctx, userID)
	require.NoError(t, err)
	require.NotEmpty(t, contacts)

	err = store.Delete(ctx, contacts[0].ID, userID)
	require.NoError(t, err)

	remaining, err := store.ListByUserID(ctx, userID)
	require.NoError(t, err)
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

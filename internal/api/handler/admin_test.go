package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"notifier/internal/api/handler"
	"notifier/internal/domain"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

type stubAdminStore struct {
	created *domain.Client
	listed  []*domain.Client
	revoked string
}

func (s *stubAdminStore) Create(_ context.Context, c *domain.Client) error {
	c.ID = "new-uuid"
	s.created = c
	return nil
}

func (s *stubAdminStore) List(_ context.Context) ([]*domain.Client, error) {
	return s.listed, nil
}

func (s *stubAdminStore) Revoke(_ context.Context, id string) error {
	s.revoked = id
	return nil
}

func TestAdminHandler_CreateClient(t *testing.T) {
	store := &stubAdminStore{}
	h := handler.NewAdminHandler(store)

	body, _ := json.Marshal(map[string]any{
		"client_id":     "new-svc",
		"client_secret": "supersecret",
		"name":          "New Service",
		"scopes":        []string{"notifications:write"},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/clients", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.Create(rr, req)

	require.Equal(t, http.StatusCreated, rr.Code)
	require.Equal(t, "new-svc", store.created.ClientID)
	require.NotEmpty(t, store.created.ClientSecretHash)
	require.NotEqual(t, "supersecret", store.created.ClientSecretHash)
}

func TestAdminHandler_RevokeClient(t *testing.T) {
	store := &stubAdminStore{}
	h := handler.NewAdminHandler(store)

	req := httptest.NewRequest(http.MethodDelete, "/v1/admin/clients/some-uuid", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "some-uuid")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()

	h.Revoke(rr, req)

	require.Equal(t, http.StatusNoContent, rr.Code)
	require.Equal(t, "some-uuid", store.revoked)
}

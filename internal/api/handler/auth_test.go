package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"notifier/internal/api/handler"
	"notifier/internal/core/auth"
	"notifier/internal/domain"

	"github.com/stretchr/testify/require"
)

type stubClientStore struct {
	client *domain.Client
}

func (s *stubClientStore) GetByClientID(_ context.Context, _ string) (*domain.Client, error) {
	if s.client == nil {
		return nil, fmt.Errorf("not found")
	}
	return s.client, nil
}

func TestAuthHandler_Token_Success(t *testing.T) {
	hash, _ := auth.HashSecret("mysecret")
	store := &stubClientStore{client: &domain.Client{
		ClientID:         "svc",
		ClientSecretHash: hash,
		Scopes:           []string{"notifications:write"},
	}}
	svc := auth.NewService(store, "test-jwt-secret", time.Hour)
	h := handler.NewAuthHandler(svc)

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", "svc")
	form.Set("client_secret", "mysecret")

	req := httptest.NewRequest(http.MethodPost, "/v1/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.Token(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "access_token")
	require.Contains(t, rr.Body.String(), "Bearer")
}

func TestAuthHandler_Token_WrongGrantType(t *testing.T) {
	svc := auth.NewService(&stubClientStore{}, "secret", time.Hour)
	h := handler.NewAuthHandler(svc)

	form := url.Values{}
	form.Set("grant_type", "password")
	req := httptest.NewRequest(http.MethodPost, "/v1/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.Token(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestAuthHandler_Token_InvalidCredentials(t *testing.T) {
	store := &stubClientStore{client: nil}
	svc := auth.NewService(store, "secret", time.Hour)
	h := handler.NewAuthHandler(svc)

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", "bad")
	form.Set("client_secret", "bad")
	req := httptest.NewRequest(http.MethodPost, "/v1/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.Token(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

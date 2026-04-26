package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"notifier/internal/api/middleware"
	"notifier/internal/core/auth"
	"notifier/internal/domain"

	"github.com/stretchr/testify/require"
)

type stubGetter struct{ client *domain.Client }

func (s *stubGetter) GetByClientID(_ context.Context, _ string) (*domain.Client, error) {
	return s.client, nil
}

func makeToken(t *testing.T, scopes []string) string {
	t.Helper()
	hash, _ := auth.HashSecret("secret")
	store := &stubGetter{client: &domain.Client{
		ClientSecretHash: hash,
		Scopes:           scopes,
	}}
	svc := auth.NewService(store, "test-secret", time.Hour)
	token, _, err := svc.IssueToken(context.Background(), "", "secret")
	require.NoError(t, err)
	return token
}

func okHandler(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func newJWTSvc() *auth.Service {
	hash, _ := auth.HashSecret("secret")
	store := &stubGetter{client: &domain.Client{
		ClientSecretHash: hash,
		Scopes:           []string{"notifications:write", "notifications:read"},
	}}
	return auth.NewService(store, "test-secret", time.Hour)
}

func TestJWTAuth_MissingHeader(t *testing.T) {
	svc := auth.NewService(&stubGetter{}, "secret", time.Hour)
	h := middleware.JWTAuth(svc)(http.HandlerFunc(okHandler))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestJWTAuth_ValidToken(t *testing.T) {
	token := makeToken(t, []string{"notifications:write"})
	svc := newJWTSvc()

	h := middleware.JWTAuth(svc)(http.HandlerFunc(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestRequireScope_Allowed(t *testing.T) {
	token := makeToken(t, []string{"notifications:write"})
	svc := newJWTSvc()

	h := middleware.JWTAuth(svc)(
		middleware.RequireScope("notifications:write")(http.HandlerFunc(okHandler)),
	)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestRequireScope_Forbidden(t *testing.T) {
	token := makeToken(t, []string{"notifications:read"})
	svc := newJWTSvc()

	h := middleware.JWTAuth(svc)(
		middleware.RequireScope("notifications:write")(http.HandlerFunc(okHandler)),
	)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)
}

func TestRequestID_GeneratesID(t *testing.T) {
	handler := middleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := middleware.GetRequestID(r.Context())
		if id == "" {
			t.Error("request_id should not be empty")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Header().Get("X-Request-ID") == "" {
		t.Error("X-Request-ID header should be set")
	}
}

func TestRequestID_PreservesExistingID(t *testing.T) {
	handler := middleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "my-custom-id")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Header().Get("X-Request-ID") != "my-custom-id" {
		t.Errorf("want X-Request-ID=my-custom-id, got %q", rr.Header().Get("X-Request-ID"))
	}
}

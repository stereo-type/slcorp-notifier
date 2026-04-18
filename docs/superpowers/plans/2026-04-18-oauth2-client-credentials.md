# OAuth2 Client Credentials Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Заменить статический API-ключ на OAuth2 Client Credentials flow с JWT-токенами и scope-based авторизацией.

**Architecture:** Клиенты (сервисы/приложения) хранятся в PostgreSQL с bcrypt-хэшем секрета и списком scopes. Эндпоинт `POST /v1/oauth/token` принимает client_id + client_secret и выдаёт подписанный JWT. Middleware проверяет JWT и требуемый scope на каждом маршруте. Admin-эндпоинты защищены отдельным статическим ключом из конфига.

**Tech Stack:** `github.com/golang-jwt/jwt/v4` (уже в go.mod), `golang.org/x/crypto/bcrypt` (уже в go.mod), PostgreSQL, Chi router.

---

## Файловая карта

| Действие | Путь |
|----------|------|
| Create | `migrations/000003_clients.up.sql` |
| Create | `migrations/000003_clients.down.sql` |
| Create | `internal/domain/client.go` |
| Create | `internal/storage/postgres/client_store.go` |
| Create | `internal/storage/postgres/client_store_test.go` |
| Create | `internal/core/auth/service.go` |
| Create | `internal/core/auth/service_test.go` |
| Create | `internal/api/handler/auth.go` |
| Create | `internal/api/handler/auth_test.go` |
| Create | `internal/api/handler/admin.go` |
| Create | `internal/api/handler/admin_test.go` |
| Modify | `internal/api/middleware/auth.go` |
| Modify | `internal/api/middleware/auth_test.go` |
| Modify | `internal/api/router.go` |
| Modify | `internal/infra/config/config.go` |
| Modify | `internal/infra/config/loader.go` |
| Modify | `cmd/api/main.go` |
| Modify | `.env` и `.env.example` |

---

## Task 1: Миграция — таблица clients

**Files:**
- Create: `migrations/000003_clients.up.sql`
- Create: `migrations/000003_clients.down.sql`

- [ ] **Step 1: Написать up-миграцию**

```sql
-- migrations/000003_clients.up.sql
CREATE TABLE IF NOT EXISTS clients (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id         TEXT UNIQUE NOT NULL,
    client_secret_hash TEXT NOT NULL,
    name              TEXT NOT NULL,
    scopes            TEXT[] NOT NULL DEFAULT '{}',
    revoked_at        TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_clients_client_id ON clients(client_id);
```

- [ ] **Step 2: Написать down-миграцию**

```sql
-- migrations/000003_clients.down.sql
DROP TABLE IF EXISTS clients;
```

- [ ] **Step 3: Применить миграцию**

```bash
psql "$APP_POSTGRES_DSN" -f migrations/000003_clients.up.sql
```

Ожидаемый результат: `CREATE TABLE`, `CREATE INDEX`

- [ ] **Step 4: Commit**

```bash
git add migrations/000003_clients.up.sql migrations/000003_clients.down.sql
git commit -m "feat: add clients table migration"
```

---

## Task 2: Domain-модель клиента

**Files:**
- Create: `internal/domain/client.go`

- [ ] **Step 1: Написать структуру**

```go
// internal/domain/client.go
package domain

import "time"

type Client struct {
    ID               string
    ClientID         string
    ClientSecretHash string
    Name             string
    Scopes           []string
    RevokedAt        *time.Time
    CreatedAt        time.Time
    UpdatedAt        time.Time
}

func (c *Client) IsRevoked() bool {
    return c.RevokedAt != nil
}

func (c *Client) HasScope(scope string) bool {
    for _, s := range c.Scopes {
        if s == scope {
            return true
        }
    }
    return false
}
```

- [ ] **Step 2: Commit**

```bash
git add internal/domain/client.go
git commit -m "feat: add Client domain model"
```

---

## Task 3: Хранилище клиентов (PostgreSQL)

**Files:**
- Create: `internal/storage/postgres/client_store.go`
- Create: `internal/storage/postgres/client_store_test.go`

- [ ] **Step 1: Написать failing тест**

```go
// internal/storage/postgres/client_store_test.go
package postgres_test

import (
    "context"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
    "notifier/internal/domain"
    "notifier/internal/storage/postgres"
)

func TestClientStore_CreateAndGet(t *testing.T) {
    db := testDB(t) // используй существующий хелпер testDB из других тестов в пакете
    store := postgres.NewClientStore(db)
    ctx := context.Background()

    client := &domain.Client{
        ClientID:         "test-service",
        ClientSecretHash: "hashed-secret",
        Name:             "Test Service",
        Scopes:           []string{"notifications:write", "notifications:read"},
    }

    err := store.Create(ctx, client)
    require.NoError(t, err)
    require.NotEmpty(t, client.ID)

    got, err := store.GetByClientID(ctx, "test-service")
    require.NoError(t, err)
    require.Equal(t, "test-service", got.ClientID)
    require.Equal(t, []string{"notifications:write", "notifications:read"}, got.Scopes)
    require.Nil(t, got.RevokedAt)
}

func TestClientStore_Revoke(t *testing.T) {
    db := testDB(t)
    store := postgres.NewClientStore(db)
    ctx := context.Background()

    client := &domain.Client{
        ClientID:         "revoke-service",
        ClientSecretHash: "hashed",
        Name:             "Revoke Test",
        Scopes:           []string{"notifications:read"},
    }
    require.NoError(t, store.Create(ctx, client))

    err := store.Revoke(ctx, client.ID)
    require.NoError(t, err)

    got, err := store.GetByClientID(ctx, "revoke-service")
    require.NoError(t, err)
    require.NotNil(t, got.RevokedAt)
    require.True(t, got.IsRevoked())
}
```

- [ ] **Step 2: Запустить тест, убедиться что падает**

```bash
go test ./internal/storage/postgres/... -run TestClientStore -v
```

Ожидаемый результат: FAIL — `NewClientStore undefined`

- [ ] **Step 3: Реализовать хранилище**

```go
// internal/storage/postgres/client_store.go
package postgres

import (
    "context"
    "fmt"
    "time"

    "github.com/jackc/pgx/v5/pgxpool"
    "notifier/internal/domain"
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
```

- [ ] **Step 4: Запустить тесты, убедиться что проходят**

```bash
go test ./internal/storage/postgres/... -run TestClientStore -v
```

Ожидаемый результат: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/storage/postgres/client_store.go internal/storage/postgres/client_store_test.go
git commit -m "feat: add ClientStore with postgres implementation"
```

---

## Task 4: Auth Service (JWT выдача и валидация)

**Files:**
- Create: `internal/core/auth/service.go`
- Create: `internal/core/auth/service_test.go`

- [ ] **Step 1: Написать failing тесты**

```go
// internal/core/auth/service_test.go
package auth_test

import (
    "context"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
    "notifier/internal/core/auth"
    "notifier/internal/domain"
)

type mockClientStore struct {
    client *domain.Client
    err    error
}

func (m *mockClientStore) GetByClientID(_ context.Context, _ string) (*domain.Client, error) {
    return m.client, m.err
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

func mustHash(password string) string {
    h, err := auth.HashSecret(password)
    if err != nil {
        panic(err)
    }
    return h
}
```

- [ ] **Step 2: Запустить тест, убедиться что падает**

```bash
go test ./internal/core/auth/... -v
```

Ожидаемый результат: FAIL — `auth undefined`

- [ ] **Step 3: Реализовать сервис**

```go
// internal/core/auth/service.go
package auth

import (
    "context"
    "errors"
    "time"

    "github.com/golang-jwt/jwt/v4"
    "golang.org/x/crypto/bcrypt"
    "notifier/internal/domain"
)

var (
    ErrInvalidCredentials = errors.New("invalid client credentials")
    ErrClientRevoked      = errors.New("client is revoked")
)

type ClientGetter interface {
    GetByClientID(ctx context.Context, clientID string) (*domain.Client, error)
}

type Claims struct {
    Scopes []string `json:"scopes"`
    jwt.RegisteredClaims
}

type Service struct {
    store     ClientGetter
    jwtSecret []byte
    expiry    time.Duration
}

func NewService(store ClientGetter, jwtSecret string, expiry time.Duration) *Service {
    return &Service{store: store, jwtSecret: []byte(jwtSecret), expiry: expiry}
}

func HashSecret(secret string) (string, error) {
    h, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
    return string(h), err
}

func (s *Service) IssueToken(ctx context.Context, clientID, secret string) (token string, expiresIn int64, err error) {
    client, err := s.store.GetByClientID(ctx, clientID)
    if err != nil {
        return "", 0, ErrInvalidCredentials
    }
    if client.IsRevoked() {
        return "", 0, ErrClientRevoked
    }
    if err := bcrypt.CompareHashAndPassword([]byte(client.ClientSecretHash), []byte(secret)); err != nil {
        return "", 0, ErrInvalidCredentials
    }

    now := time.Now()
    exp := now.Add(s.expiry)
    claims := Claims{
        Scopes: client.Scopes,
        RegisteredClaims: jwt.RegisteredClaims{
            Subject:   clientID,
            IssuedAt:  jwt.NewNumericDate(now),
            ExpiresAt: jwt.NewNumericDate(exp),
            Issuer:    "notifier",
        },
    }
    t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    signed, err := t.SignedString(s.jwtSecret)
    if err != nil {
        return "", 0, err
    }
    return signed, int64(s.expiry.Seconds()), nil
}

func (s *Service) ValidateClaims(tokenStr string) (*Claims, error) {
    var claims Claims
    _, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
        if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, errors.New("unexpected signing method")
        }
        return s.jwtSecret, nil
    })
    if err != nil {
        return nil, err
    }
    return &claims, nil
}
```

- [ ] **Step 4: Запустить тесты**

```bash
go test ./internal/core/auth/... -v
```

Ожидаемый результат: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/core/auth/service.go internal/core/auth/service_test.go
git commit -m "feat: add JWT auth service with bcrypt validation"
```

---

## Task 5: OAuth token endpoint

**Files:**
- Create: `internal/api/handler/auth.go`
- Create: `internal/api/handler/auth_test.go`

- [ ] **Step 1: Написать failing тест**

```go
// internal/api/handler/auth_test.go
package handler_test

import (
    "context"
    "net/http"
    "net/http/httptest"
    "net/url"
    "strings"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
    "notifier/internal/api/handler"
    "notifier/internal/core/auth"
    "notifier/internal/domain"
    "notifier/internal/storage/postgres"
)

type stubClientStore struct {
    client *domain.Client
}

func (s *stubClientStore) GetByClientID(_ context.Context, _ string) (*domain.Client, error) {
    if s.client == nil {
        return nil, postgres.ErrNotFound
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

    req := httptest.NewRequest(http.MethodPost, "/v1/oauth/token",
        strings.NewReader(form.Encode()))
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
    req := httptest.NewRequest(http.MethodPost, "/v1/oauth/token",
        strings.NewReader(form.Encode()))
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
    req := httptest.NewRequest(http.MethodPost, "/v1/oauth/token",
        strings.NewReader(form.Encode()))
    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
    rr := httptest.NewRecorder()

    h.Token(rr, req)
    require.Equal(t, http.StatusUnauthorized, rr.Code)
}
```

- [ ] **Step 2: Запустить тест, убедиться что падает**

```bash
go test ./internal/api/handler/... -run TestAuthHandler -v
```

Ожидаемый результат: FAIL — `handler.NewAuthHandler undefined`

- [ ] **Step 3: Реализовать handler**

```go
// internal/api/handler/auth.go
package handler

import (
    "context"
    "encoding/json"
    "errors"
    "net/http"

    "notifier/internal/core/auth"
)

type tokenIssuer interface {
    IssueToken(ctx context.Context, clientID, secret string) (string, int64, error)
}

type AuthHandler struct {
    svc tokenIssuer
}

func NewAuthHandler(svc tokenIssuer) *AuthHandler {
    return &AuthHandler{svc: svc}
}

type tokenResponse struct {
    AccessToken string `json:"access_token"`
    TokenType   string `json:"token_type"`
    ExpiresIn   int64  `json:"expires_in"`
}

// Token godoc
// @Summary Получить OAuth2 токен
// @Description Выдаёт JWT токен по client_id и client_secret (grant_type=client_credentials)
// @Tags auth
// @Accept application/x-www-form-urlencoded
// @Produce json
// @Param grant_type formData string true "client_credentials"
// @Param client_id formData string true "Client ID"
// @Param client_secret formData string true "Client Secret"
// @Success 200 {object} tokenResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Router /v1/oauth/token [post]
func (h *AuthHandler) Token(w http.ResponseWriter, r *http.Request) {
    if err := r.ParseForm(); err != nil {
        writeError(w, http.StatusBadRequest, "invalid form data")
        return
    }
    if r.FormValue("grant_type") != "client_credentials" {
        writeError(w, http.StatusBadRequest, "unsupported grant_type, use client_credentials")
        return
    }
    clientID := r.FormValue("client_id")
    clientSecret := r.FormValue("client_secret")
    if clientID == "" || clientSecret == "" {
        writeError(w, http.StatusBadRequest, "client_id and client_secret are required")
        return
    }

    token, expiresIn, err := h.svc.IssueToken(r.Context(), clientID, clientSecret)
    if err != nil {
        if errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrClientRevoked) {
            writeError(w, http.StatusUnauthorized, err.Error())
            return
        }
        writeError(w, http.StatusInternalServerError, "internal error")
        return
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(tokenResponse{
        AccessToken: token,
        TokenType:   "Bearer",
        ExpiresIn:   expiresIn,
    })
}
```

- [ ] **Step 4: Запустить тесты**

```bash
go test ./internal/api/handler/... -run TestAuthHandler -v
```

Ожидаемый результат: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/handler/auth.go internal/api/handler/auth_test.go
git commit -m "feat: add OAuth2 token endpoint handler"
```

---

## Task 6: Admin handler (управление клиентами)

**Files:**
- Create: `internal/api/handler/admin.go`
- Create: `internal/api/handler/admin_test.go`

- [ ] **Step 1: Написать failing тест**

```go
// internal/api/handler/admin_test.go
package handler_test

import (
    "bytes"
    "context"
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "testing"

    "github.com/go-chi/chi/v5"
    "github.com/stretchr/testify/require"
    "notifier/internal/api/handler"
    "notifier/internal/domain"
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
```

- [ ] **Step 2: Запустить тест, убедиться что падает**

```bash
go test ./internal/api/handler/... -run TestAdminHandler -v
```

Ожидаемый результат: FAIL — `handler.NewAdminHandler undefined`

- [ ] **Step 3: Реализовать handler**

```go
// internal/api/handler/admin.go
package handler

import (
    "context"
    "encoding/json"
    "net/http"

    "github.com/go-chi/chi/v5"
    "notifier/internal/core/auth"
    "notifier/internal/domain"
)

type clientStore interface {
    Create(ctx context.Context, c *domain.Client) error
    List(ctx context.Context) ([]*domain.Client, error)
    Revoke(ctx context.Context, id string) error
}

type AdminHandler struct {
    store clientStore
}

func NewAdminHandler(store clientStore) *AdminHandler {
    return &AdminHandler{store: store}
}

type createClientRequest struct {
    ClientID     string   `json:"client_id"`
    ClientSecret string   `json:"client_secret"`
    Name         string   `json:"name"`
    Scopes       []string `json:"scopes"`
}

type createClientResponse struct {
    ID       string   `json:"id"`
    ClientID string   `json:"client_id"`
    Name     string   `json:"name"`
    Scopes   []string `json:"scopes"`
}

// Create godoc
// @Summary Создать OAuth2 клиента
// @Tags admin
// @Accept json
// @Produce json
// @Param request body createClientRequest true "Данные клиента"
// @Success 201 {object} createClientResponse
// @Failure 400 {object} dto.ErrorResponse
// @Router /v1/admin/clients [post]
func (h *AdminHandler) Create(w http.ResponseWriter, r *http.Request) {
    var req createClientRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeError(w, http.StatusBadRequest, "invalid request body")
        return
    }
    if req.ClientID == "" || req.ClientSecret == "" || req.Name == "" {
        writeError(w, http.StatusBadRequest, "client_id, client_secret and name are required")
        return
    }

    hash, err := auth.HashSecret(req.ClientSecret)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "internal error")
        return
    }

    client := &domain.Client{
        ClientID:         req.ClientID,
        ClientSecretHash: hash,
        Name:             req.Name,
        Scopes:           req.Scopes,
    }
    if err := h.store.Create(r.Context(), client); err != nil {
        writeError(w, http.StatusInternalServerError, "failed to create client")
        return
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusCreated)
    json.NewEncoder(w).Encode(createClientResponse{
        ID:       client.ID,
        ClientID: client.ClientID,
        Name:     client.Name,
        Scopes:   client.Scopes,
    })
}

// List godoc
// @Summary Список OAuth2 клиентов
// @Tags admin
// @Produce json
// @Success 200 {array} createClientResponse
// @Router /v1/admin/clients [get]
func (h *AdminHandler) List(w http.ResponseWriter, r *http.Request) {
    clients, err := h.store.List(r.Context())
    if err != nil {
        writeError(w, http.StatusInternalServerError, "failed to list clients")
        return
    }

    resp := make([]createClientResponse, 0, len(clients))
    for _, c := range clients {
        resp = append(resp, createClientResponse{
            ID:       c.ID,
            ClientID: c.ClientID,
            Name:     c.Name,
            Scopes:   c.Scopes,
        })
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(resp)
}

// Revoke godoc
// @Summary Отозвать OAuth2 клиента
// @Tags admin
// @Param id path string true "Client UUID"
// @Success 204
// @Failure 404 {object} dto.ErrorResponse
// @Router /v1/admin/clients/{id} [delete]
func (h *AdminHandler) Revoke(w http.ResponseWriter, r *http.Request) {
    id := chi.URLParam(r, "id")
    if err := h.store.Revoke(r.Context(), id); err != nil {
        writeError(w, http.StatusInternalServerError, "failed to revoke client")
        return
    }
    w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 4: Запустить тесты**

```bash
go test ./internal/api/handler/... -run TestAdminHandler -v
```

Ожидаемый результат: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/handler/admin.go internal/api/handler/admin_test.go
git commit -m "feat: add admin handler for client management"
```

---

## Task 7: Обновить middleware — JWT + scope

**Files:**
- Modify: `internal/api/middleware/auth.go`
- Modify: `internal/api/middleware/auth_test.go`

- [ ] **Step 1: Написать failing тест**

```go
// internal/api/middleware/auth_test.go
package middleware_test

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
    "notifier/internal/api/middleware"
    "notifier/internal/core/auth"
    "notifier/internal/domain"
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

func TestJWTAuth_MissingHeader(t *testing.T) {
    svc := auth.NewService(&stubGetter{}, "secret", time.Hour)
    h := middleware.JWTAuth(svc)(http.HandlerFunc(okHandler))
    rr := httptest.NewRecorder()
    h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
    require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestJWTAuth_ValidToken(t *testing.T) {
    token := makeToken(t, []string{"notifications:write"})
    hash, _ := auth.HashSecret("secret")
    svc := auth.NewService(&stubGetter{client: &domain.Client{
        ClientSecretHash: hash,
        Scopes:           []string{"notifications:write"},
    }}, "test-secret", time.Hour)

    h := middleware.JWTAuth(svc)(http.HandlerFunc(okHandler))
    req := httptest.NewRequest(http.MethodGet, "/", nil)
    req.Header.Set("Authorization", "Bearer "+token)
    rr := httptest.NewRecorder()
    h.ServeHTTP(rr, req)
    require.Equal(t, http.StatusOK, rr.Code)
}

func TestRequireScope_Allowed(t *testing.T) {
    token := makeToken(t, []string{"notifications:write"})
    hash, _ := auth.HashSecret("secret")
    svc := auth.NewService(&stubGetter{client: &domain.Client{
        ClientSecretHash: hash,
        Scopes:           []string{"notifications:write"},
    }}, "test-secret", time.Hour)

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
    hash, _ := auth.HashSecret("secret")
    svc := auth.NewService(&stubGetter{client: &domain.Client{
        ClientSecretHash: hash,
        Scopes:           []string{"notifications:read"},
    }}, "test-secret", time.Hour)

    h := middleware.JWTAuth(svc)(
        middleware.RequireScope("notifications:write")(http.HandlerFunc(okHandler)),
    )
    req := httptest.NewRequest(http.MethodGet, "/", nil)
    req.Header.Set("Authorization", "Bearer "+token)
    rr := httptest.NewRecorder()
    h.ServeHTTP(rr, req)
    require.Equal(t, http.StatusForbidden, rr.Code)
}
```

- [ ] **Step 2: Запустить тест, убедиться что падает**

```bash
go test ./internal/api/middleware/... -v
```

Ожидаемый результат: FAIL

- [ ] **Step 3: Переписать middleware**

```go
// internal/api/middleware/auth.go
package middleware

import (
    "context"
    "net/http"
    "strings"

    "notifier/internal/core/auth"
)

type contextKey string

const claimsKey contextKey = "jwt_claims"

type claimsValidator interface {
    ValidateClaims(token string) (*auth.Claims, error)
}

// JWTAuth проверяет Bearer JWT токен и кладёт claims в контекст.
func JWTAuth(svc claimsValidator) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            header := r.Header.Get("Authorization")
            if header == "" {
                http.Error(w, `{"error":"missing authorization header"}`, http.StatusUnauthorized)
                return
            }
            token := strings.TrimPrefix(header, "Bearer ")
            claims, err := svc.ValidateClaims(token)
            if err != nil {
                http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
                return
            }
            ctx := context.WithValue(r.Context(), claimsKey, claims)
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}

// RequireScope проверяет наличие нужного scope в claims из контекста.
func RequireScope(scope string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            claims, ok := r.Context().Value(claimsKey).(*auth.Claims)
            if !ok || claims == nil {
                http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
                return
            }
            for _, s := range claims.Scopes {
                if s == scope {
                    next.ServeHTTP(w, r)
                    return
                }
            }
            http.Error(w, `{"error":"insufficient scope"}`, http.StatusForbidden)
        })
    }
}

// AdminKeyAuth защищает admin-эндпоинты статическим ключом из конфига.
func AdminKeyAuth(adminKey string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
            if token != adminKey {
                http.Error(w, `{"error":"invalid admin key"}`, http.StatusUnauthorized)
                return
            }
            next.ServeHTTP(w, r)
        })
    }
}
```

- [ ] **Step 4: Запустить тесты**

```bash
go test ./internal/api/middleware/... -v
```

Ожидаемый результат: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/middleware/auth.go internal/api/middleware/auth_test.go
git commit -m "feat: replace static key middleware with JWT + scope middleware"
```

---

## Task 8: Config — добавить JWT поля, удалить APIKey

**Files:**
- Modify: `internal/infra/config/config.go`
- Modify: `internal/infra/config/loader.go`
- Modify: `.env`
- Modify: `.env.example`

- [ ] **Step 1: Обновить config.go**

Заменить в `ServerConfig`:
```go
type ServerConfig struct {
    Port         int           `mapstructure:"port"`
    GRPCPort     int           `mapstructure:"grpc_port"`
    ReadTimeout  time.Duration `mapstructure:"read_timeout"`
    WriteTimeout time.Duration `mapstructure:"write_timeout"`
    JWTSecret    string        `mapstructure:"jwt_secret"`
    JWTExpiry    time.Duration `mapstructure:"jwt_expiry"`
    AdminKey     string        `mapstructure:"admin_key"`
    OtelEndpoint string        `mapstructure:"otel_endpoint"`
}
```

(удаляем `APIKey string`)

- [ ] **Step 2: Обновить loader.go**

Заменить дефолты:
```go
v.SetDefault("server.jwt_secret", "change-me-in-production")
v.SetDefault("server.jwt_expiry", "1h")
v.SetDefault("server.admin_key", "")
```

(удалить `v.SetDefault("server.api_key", "")`)

- [ ] **Step 3: Обновить .env**

```
APP_SERVER_JWT_SECRET=dev-jwt-secret-change-in-prod
APP_SERVER_JWT_EXPIRY=1h
APP_SERVER_ADMIN_KEY=dev-admin-key
```

Удалить строку `APP_SERVER_API_KEY=test-key`

- [ ] **Step 4: Обновить .env.example** аналогично .env

- [ ] **Step 5: Проверить что компилируется**

```bash
go build ./...
```

Ожидаемый результат: ошибки компиляции в `main.go` (использует `cfg.Server.APIKey`) — исправим в следующем таске.

- [ ] **Step 6: Commit**

```bash
git add internal/infra/config/config.go internal/infra/config/loader.go .env .env.example
git commit -m "feat: replace APIKey config with JWT and admin key config"
```

---

## Task 9: Обновить Router и main.go

**Files:**
- Modify: `internal/api/router.go`
- Modify: `cmd/api/main.go`

- [ ] **Step 1: Переписать router.go**

```go
// internal/api/router.go
package api

import (
    "net/http"

    "github.com/go-chi/chi/v5"
    chimiddleware "github.com/go-chi/chi/v5/middleware"
    "github.com/prometheus/client_golang/prometheus/promhttp"
    "go.uber.org/zap"
    httpSwagger "github.com/swaggo/http-swagger"

    "notifier/internal/api/handler"
    "notifier/internal/api/middleware"
    "notifier/internal/core/auth"
    "notifier/internal/infra/telemetry"
)

func NewRouter(
    authSvc *auth.Service,
    adminKey string,
    logger *zap.Logger,
    metrics *telemetry.Metrics,
    authHandler *handler.AuthHandler,
    adminHandler *handler.AdminHandler,
    notifHandler *handler.NotificationHandler,
    healthHandler *handler.HealthHandler,
    wsHandler *handler.WebSocketHandler,
    prefsHandler *handler.PreferencesHandler,
    templateHandler *handler.TemplateHandler,
    attachmentHandler *handler.AttachmentHandler,
    bulkHandler *handler.BulkHandler,
) http.Handler {
    r := chi.NewRouter()

    r.Use(chimiddleware.Recoverer)
    r.Use(middleware.Tracing)
    r.Use(middleware.RequestID)
    r.Use(middleware.Logger(logger))
    r.Use(middleware.Metrics(metrics))

    // Публичные эндпоинты
    r.Get("/healthz", healthHandler.Healthz)
    r.Get("/readyz", healthHandler.Readyz)
    r.Handle("/metrics", promhttp.Handler())
    r.Get("/api/doc/*", httpSwagger.Handler(
        httpSwagger.URL("http://localhost:8087/docs/swagger.json"),
        httpSwagger.DeepLinking(true),
        httpSwagger.DocExpansion("none"),
        httpSwagger.DomID("swagger-ui"),
    ))
    r.Get("/docs/*", func(w http.ResponseWriter, r *http.Request) {
        http.StripPrefix("/docs/", http.FileServer(http.Dir("./docs"))).ServeHTTP(w, r)
    })

    // OAuth token — публичный
    r.Post("/v1/oauth/token", authHandler.Token)

    // Admin — статический ключ
    r.Group(func(r chi.Router) {
        r.Use(middleware.AdminKeyAuth(adminKey))
        r.Post("/v1/admin/clients", adminHandler.Create)
        r.Get("/v1/admin/clients", adminHandler.List)
        r.Delete("/v1/admin/clients/{id}", adminHandler.Revoke)
    })

    // API v1 — JWT авторизация
    jwtMW := middleware.JWTAuth(authSvc)
    r.Group(func(r chi.Router) {
        r.Use(jwtMW)

        r.With(middleware.RequireScope("notifications:write")).Post("/v1/notifications", notifHandler.Send)
        r.With(middleware.RequireScope("notifications:read")).Get("/v1/notifications", notifHandler.List)
        r.With(middleware.RequireScope("notifications:read")).Get("/v1/notifications/{id}", notifHandler.Get)
        r.With(middleware.RequireScope("notifications:read")).Get("/v1/ws", wsHandler.Connect)

        r.With(middleware.RequireScope("preferences:read")).Get("/v1/preferences/{user_id}", prefsHandler.Get)
        r.With(middleware.RequireScope("preferences:write")).Put("/v1/preferences/{user_id}", prefsHandler.Upsert)

        r.With(middleware.RequireScope("templates:read")).Get("/v1/templates", templateHandler.List)
        r.With(middleware.RequireScope("templates:write")).Post("/v1/templates", templateHandler.Create)
        r.With(middleware.RequireScope("templates:read")).Get("/v1/templates/{id}", templateHandler.GetByID)
        r.With(middleware.RequireScope("templates:write")).Put("/v1/templates/{id}", templateHandler.Update)
        r.With(middleware.RequireScope("templates:write")).Delete("/v1/templates/{id}", templateHandler.Delete)
        r.With(middleware.RequireScope("templates:read")).Post("/v1/templates/{id}/preview", templateHandler.Preview)

        r.With(middleware.RequireScope("attachments:write")).Post("/v1/attachments/presign", attachmentHandler.Presign)

        r.With(middleware.RequireScope("bulk:write")).Post("/v1/notifications/bulk", bulkHandler.SendBulk)
        r.With(middleware.RequireScope("notifications:read")).Get("/v1/notifications/bulk/{bulk_id}", bulkHandler.GetBulkStatus)
    })

    return r
}
```

- [ ] **Step 2: Обновить main.go — заменить APIKey на новые зависимости**

Найти место создания router (строка ~203) и заменить:

```go
// Инициализация auth
clientStore := postgres.NewClientStore(pool)
authSvc := auth.NewService(clientStore, cfg.Server.JWTSecret, cfg.Server.JWTExpiry)
authHandler := handler.NewAuthHandler(authSvc)
adminHandler := handler.NewAdminHandler(clientStore)

router := api.NewRouter(
    authSvc,
    cfg.Server.AdminKey,
    logger, metrics,
    authHandler, adminHandler,
    notifHandler, healthHandler, wsHandler,
    prefsHandler, templateHandler, attachmentHandler, bulkHandler,
)
```

Добавить импорты:
```go
"notifier/internal/core/auth"
```

- [ ] **Step 3: Проверить компиляцию**

```bash
go build ./cmd/api/...
```

Ожидаемый результат: компилируется без ошибок

- [ ] **Step 4: Запустить все тесты**

```bash
go test ./... 
```

Ожидаемый результат: все тесты проходят

- [ ] **Step 5: Commit**

```bash
git add internal/api/router.go cmd/api/main.go
git commit -m "feat: wire JWT auth and admin routes into router"
```

---

## Task 10: Обновить Swagger аннотации

**Files:**
- Modify: `cmd/api/main.go` (swagger header)

- [ ] **Step 1: Обновить заголовок main.go**

Заменить блок swagger-аннотаций:
```go
// @title Notification Service API
// @version 1.0
// @description Сервис для отправки уведомлений (email, push, SMS, in-app). Поддерживает дедупликацию, маршрутизацию и асинхронную обработку.
// @contact.name Support
// @contact.email support@example.com
// @license.name MIT
// @host localhost:8087
// @BasePath /
// @securityDefinitions.oauth2.application BearerAuth
// @tokenUrl /v1/oauth/token
// @scope.notifications:write Отправка уведомлений
// @scope.notifications:read Чтение уведомлений
// @scope.bulk:write Массовые рассылки
// @scope.templates:write Управление шаблонами
// @scope.templates:read Чтение шаблонов
// @scope.preferences:write Управление настройками
// @scope.preferences:read Чтение настроек
// @scope.attachments:write Загрузка вложений
```

- [ ] **Step 2: Обновить аннотацию `@Security` во всех handlers**

Заменить `// @Security ApiKeyAuth` на `// @Security BearerAuth` в файлах:
- `internal/api/handler/notification.go`
- `internal/api/handler/bulk.go`
- `internal/api/handler/preferences.go`
- `internal/api/handler/template.go`
- `internal/api/handler/attachment.go`

- [ ] **Step 3: Перегенерировать swagger docs**

```bash
swag init -g cmd/api/main.go -o docs
```

Ожидаемый результат: `docs/swagger.json` обновлён

- [ ] **Step 4: Запустить сервис и проверить Swagger UI**

```bash
make dev-api
```

Открыть `http://localhost:8087/api/doc/` — в разделе Authorize должна быть форма OAuth2 с полями client_id / client_secret.

- [ ] **Step 5: Commit**

```bash
git add docs/ cmd/api/main.go internal/api/handler/
git commit -m "feat: update swagger to OAuth2 client credentials scheme"
```

---

## Финальная проверка

- [ ] Получить токен:
```bash
curl -X POST http://localhost:8087/v1/oauth/token \
  -d "grant_type=client_credentials&client_id=svc&client_secret=secret"
```

- [ ] Создать первого клиента через admin:
```bash
curl -X POST http://localhost:8087/v1/admin/clients \
  -H "Authorization: Bearer dev-admin-key" \
  -H "Content-Type: application/json" \
  -d '{"client_id":"test-svc","client_secret":"mysecret","name":"Test","scopes":["notifications:write","notifications:read"]}'
```

- [ ] Получить токен для нового клиента и отправить уведомление:
```bash
TOKEN=$(curl -s -X POST http://localhost:8087/v1/oauth/token \
  -d "grant_type=client_credentials&client_id=test-svc&client_secret=mysecret" | jq -r .access_token)

curl -X POST http://localhost:8087/v1/notifications \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"user_id":"u1","channels":["email"],"to":"test@example.com","subject":"Hi","body_text":"Hello"}'
```

- [ ] Попытаться использовать токен без нужного scope — получить 403:
```bash
# Токен с notifications:read пытается создать уведомление
```

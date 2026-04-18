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

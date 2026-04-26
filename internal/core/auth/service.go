package auth

import (
	"context"
	"errors"
	"time"

	"notifier/internal/domain"

	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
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

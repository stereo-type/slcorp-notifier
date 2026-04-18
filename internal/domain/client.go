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

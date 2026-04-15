package idempotency

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Hash возвращает SHA-256 хэш конкатенации parts через разделитель ":".
func Hash(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, ":")))
	return hex.EncodeToString(h[:])
}

package idempotency_test

import (
	"testing"

	"notifier/pkg/idempotency"
)

func TestHash_Deterministic(t *testing.T) {
	h1 := idempotency.Hash("user1", "order.created", "2024-01-01")
	h2 := idempotency.Hash("user1", "order.created", "2024-01-01")
	if h1 != h2 {
		t.Errorf("expected same hash, got %s vs %s", h1, h2)
	}
}

func TestHash_DifferentInputs(t *testing.T) {
	h1 := idempotency.Hash("user1", "order.created")
	h2 := idempotency.Hash("user2", "order.created")
	if h1 == h2 {
		t.Error("expected different hashes for different inputs")
	}
}

func TestHash_Length(t *testing.T) {
	h := idempotency.Hash("a", "b")
	// SHA-256 hex = 64 chars
	if len(h) != 64 {
		t.Errorf("expected 64 char hex, got %d: %s", len(h), h)
	}
}

func TestHash_Empty(t *testing.T) {
	h := idempotency.Hash()
	if len(h) != 64 {
		t.Errorf("expected 64 char hex for empty input, got %d", len(h))
	}
}

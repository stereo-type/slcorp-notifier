package domain_test

import (
	"testing"

	"notification-service/internal/domain"
)

func TestChannelIsValid(t *testing.T) {
	tests := []struct {
		channel domain.Channel
		want    bool
	}{
		{domain.ChannelEmail, true},
		{domain.ChannelSMS, true},
		{domain.ChannelPush, true},
		{domain.ChannelInApp, true},
		{"telegram", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := tt.channel.IsValid(); got != tt.want {
			t.Errorf("Channel(%q).IsValid() = %v, want %v", tt.channel, got, tt.want)
		}
	}
}

func TestPriorityIsValid(t *testing.T) {
	tests := []struct {
		priority domain.Priority
		want     bool
	}{
		{domain.PriorityCritical, true},
		{domain.PriorityHigh, true},
		{domain.PriorityNormal, true},
		{domain.PriorityLow, true},
		{"urgent", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := tt.priority.IsValid(); got != tt.want {
			t.Errorf("Priority(%q).IsValid() = %v, want %v", tt.priority, got, tt.want)
		}
	}
}

func TestStatusIsValid(t *testing.T) {
	tests := []struct {
		status domain.Status
		want   bool
	}{
		{domain.StatusQueued, true},
		{domain.StatusScheduled, true},
		{domain.StatusDispatched, true},
		{domain.StatusDelivered, true},
		{domain.StatusFailed, true},
		{"pending", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := tt.status.IsValid(); got != tt.want {
			t.Errorf("Status(%q).IsValid() = %v, want %v", tt.status, got, tt.want)
		}
	}
}

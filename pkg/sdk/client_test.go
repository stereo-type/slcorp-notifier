package sdk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"notifier/pkg/sdk"
)

const testAPIKey = "test-api-key"

func TestSend_Success(t *testing.T) {
	notifID := "550e8400-e29b-41d4-a716-446655440000"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/notifications", r.URL.Path)
		assert.Equal(t, "Bearer "+testAPIKey, r.Header.Get("Authorization"))

		var body sdk.SendRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "user-1", body.UserID)
		assert.Equal(t, "order.shipped", body.Type)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(sdk.SendResponse{ //nolint:errcheck
			NotificationID: notifID,
			Status:         "queued",
			Channels:       []string{"email"},
			CreatedAt:      time.Now(),
		})
	}))
	defer srv.Close()

	client := sdk.New(srv.URL, testAPIKey)
	resp, err := client.Send(context.Background(), &sdk.SendRequest{
		UserID:  "user-1",
		Type:    "order.shipped",
		To:      "user@example.com",
		Subject: "Your order shipped",
	})

	require.NoError(t, err)
	assert.Equal(t, notifID, resp.NotificationID)
	assert.Equal(t, "queued", resp.Status)
	assert.Equal(t, []string{"email"}, resp.Channels)
}

func TestSend_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "user_id is required"}) //nolint:errcheck
	}))
	defer srv.Close()

	client := sdk.New(srv.URL, testAPIKey)
	_, err := client.Send(context.Background(), &sdk.SendRequest{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "user_id is required")
}

func TestGetStatus_Success(t *testing.T) {
	notifID := "550e8400-e29b-41d4-a716-446655440000"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/notifications/"+notifID, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sdk.Notification{ //nolint:errcheck
			NotificationID: notifID,
			UserID:         "user-1",
			Type:           "order.shipped",
			Status:         "delivered",
			CreatedAt:      time.Now(),
		})
	}))
	defer srv.Close()

	client := sdk.New(srv.URL, testAPIKey)
	notif, err := client.GetStatus(context.Background(), notifID)

	require.NoError(t, err)
	assert.Equal(t, notifID, notif.NotificationID)
	assert.Equal(t, "delivered", notif.Status)
}

func TestSendBulk_Success(t *testing.T) {
	bulkID := "660e8400-e29b-41d4-a716-446655440000"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/notifications/bulk", r.URL.Path)

		var body sdk.BulkRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "promo", body.Type)
		assert.Len(t, body.Recipients, 3)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(sdk.BulkResponse{ //nolint:errcheck
			BulkID: bulkID,
			Status: "pending",
			Total:  3,
		})
	}))
	defer srv.Close()

	client := sdk.New(srv.URL, testAPIKey)
	resp, err := client.SendBulk(context.Background(), &sdk.BulkRequest{
		Type: "promo",
		Recipients: []sdk.BulkRecipient{
			{UserID: "u1", To: "u1@example.com"},
			{UserID: "u2", To: "u2@example.com"},
			{UserID: "u3", To: "u3@example.com"},
		},
	})

	require.NoError(t, err)
	assert.Equal(t, bulkID, resp.BulkID)
	assert.Equal(t, "pending", resp.Status)
	assert.Equal(t, 3, resp.Total)
}

func TestGetBulkStatus_Success(t *testing.T) {
	bulkID := "660e8400-e29b-41d4-a716-446655440000"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/notifications/bulk/"+bulkID, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sdk.BulkStatus{ //nolint:errcheck
			BulkID:  bulkID,
			Status:  "completed",
			Total:   100,
			Sent:    95,
			Failed:  5,
		})
	}))
	defer srv.Close()

	client := sdk.New(srv.URL, testAPIKey)
	status, err := client.GetBulkStatus(context.Background(), bulkID)

	require.NoError(t, err)
	assert.Equal(t, "completed", status.Status)
	assert.Equal(t, 100, status.Total)
	assert.Equal(t, 95, status.Sent)
	assert.Equal(t, 5, status.Failed)
}

func TestWithTimeout(t *testing.T) {
	client := sdk.New("http://localhost", testAPIKey, sdk.WithTimeout(5*time.Second))
	assert.NotNil(t, client)
}

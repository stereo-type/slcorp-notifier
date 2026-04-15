package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"notifier/internal/api/dto"
	"notifier/internal/api/handler"
	"notifier/internal/domain"
)

// --- In-memory stub ---

type stubPrefsStore struct {
	prefs   []*domain.UserPreference
	qh      *domain.QuietHours
	optOuts []*domain.OptOut
	err     error
}

func (s *stubPrefsStore) UpsertUserPreference(_ context.Context, p *domain.UserPreference) error {
	if s.err != nil {
		return s.err
	}
	// Replace or append
	for i, existing := range s.prefs {
		if existing.UserID == p.UserID && existing.TypePattern == p.TypePattern {
			s.prefs[i] = p
			return nil
		}
	}
	s.prefs = append(s.prefs, p)
	return nil
}

func (s *stubPrefsStore) GetPreferencesByUserID(_ context.Context, userID string) ([]*domain.UserPreference, error) {
	if s.err != nil {
		return nil, s.err
	}
	var result []*domain.UserPreference
	for _, p := range s.prefs {
		if p.UserID == userID {
			result = append(result, p)
		}
	}
	return result, nil
}

func (s *stubPrefsStore) UpsertQuietHours(_ context.Context, qh *domain.QuietHours) error {
	if s.err != nil {
		return s.err
	}
	s.qh = qh
	return nil
}

func (s *stubPrefsStore) GetQuietHours(_ context.Context, _ string) (*domain.QuietHours, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.qh, nil
}

func (s *stubPrefsStore) UpsertOptOut(_ context.Context, o *domain.OptOut) error {
	if s.err != nil {
		return s.err
	}
	for _, existing := range s.optOuts {
		if existing.UserID == o.UserID && existing.TypePattern == o.TypePattern {
			return nil
		}
	}
	s.optOuts = append(s.optOuts, o)
	return nil
}

func (s *stubPrefsStore) GetOptOutsByUserID(_ context.Context, userID string) ([]*domain.OptOut, error) {
	if s.err != nil {
		return nil, s.err
	}
	var result []*domain.OptOut
	for _, o := range s.optOuts {
		if o.UserID == userID {
			result = append(result, o)
		}
	}
	return result, nil
}

func (s *stubPrefsStore) DeleteOptOut(_ context.Context, userID, typePattern string) error {
	if s.err != nil {
		return s.err
	}
	filtered := s.optOuts[:0]
	for _, o := range s.optOuts {
		if o.UserID != userID || o.TypePattern != typePattern {
			filtered = append(filtered, o)
		}
	}
	s.optOuts = filtered
	return nil
}

// --- helpers ---

func newChiRequest(method, url, userID string, body []byte) *http.Request {
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, url, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, url, nil)
	}
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("user_id", userID)
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	return r
}

// --- tests ---

func TestPreferencesHandler_Get_Empty(t *testing.T) {
	store := &stubPrefsStore{}
	h := handler.NewPreferencesHandler(store)

	r := newChiRequest(http.MethodGet, "/v1/preferences/user1", "user1", nil)
	w := httptest.NewRecorder()

	h.Get(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp dto.PreferencesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.UserID != "user1" {
		t.Errorf("expected user_id=user1, got %s", resp.UserID)
	}
	if len(resp.Channels) != 0 {
		t.Errorf("expected empty channels, got %v", resp.Channels)
	}
	if resp.QuietHours != nil {
		t.Errorf("expected nil quiet_hours")
	}
}

func TestPreferencesHandler_Get_WithData(t *testing.T) {
	store := &stubPrefsStore{
		prefs: []*domain.UserPreference{
			{
				ID:          "pref-1",
				UserID:      "user1",
				TypePattern: "order.*",
				Channels:    []domain.Channel{domain.ChannelEmail, domain.ChannelSMS},
				UpdatedAt:   time.Now().UTC(),
			},
		},
		qh: &domain.QuietHours{
			UserID:    "user1",
			Enabled:   true,
			Timezone:  "UTC",
			StartTime: "22:00",
			EndTime:   "08:00",
		},
		optOuts: []*domain.OptOut{
			{UserID: "user1", TypePattern: "promo.*"},
		},
	}
	h := handler.NewPreferencesHandler(store)

	r := newChiRequest(http.MethodGet, "/v1/preferences/user1", "user1", nil)
	w := httptest.NewRecorder()

	h.Get(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.PreferencesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Channels) != 1 {
		t.Fatalf("expected 1 channel rule, got %d", len(resp.Channels))
	}
	if resp.Channels[0].TypePattern != "order.*" {
		t.Errorf("unexpected type_pattern: %s", resp.Channels[0].TypePattern)
	}
	if resp.QuietHours == nil {
		t.Fatal("expected quiet_hours to be set")
	}
	if !resp.QuietHours.Enabled {
		t.Error("expected quiet_hours.enabled=true")
	}
	if len(resp.OptOuts) != 1 || resp.OptOuts[0] != "promo.*" {
		t.Errorf("unexpected opt_outs: %v", resp.OptOuts)
	}
}

func TestPreferencesHandler_Upsert_Channels(t *testing.T) {
	store := &stubPrefsStore{}
	h := handler.NewPreferencesHandler(store)

	reqBody, _ := json.Marshal(dto.UpsertPreferencesRequest{
		Channels: []dto.PreferenceRule{
			{TypePattern: "order.*", Channels: []string{"email", "sms"}},
		},
	})
	r := newChiRequest(http.MethodPut, "/v1/preferences/user1", "user1", reqBody)
	w := httptest.NewRecorder()

	h.Upsert(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.PreferencesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Channels) != 1 {
		t.Fatalf("expected 1 channel rule, got %d", len(resp.Channels))
	}
	if resp.Channels[0].TypePattern != "order.*" {
		t.Errorf("unexpected pattern: %s", resp.Channels[0].TypePattern)
	}
}

func TestPreferencesHandler_Upsert_QuietHours(t *testing.T) {
	store := &stubPrefsStore{}
	h := handler.NewPreferencesHandler(store)

	reqBody, _ := json.Marshal(dto.UpsertPreferencesRequest{
		QuietHours: &dto.QuietHoursDTO{
			Enabled:   true,
			Timezone:  "Europe/Moscow",
			StartTime: "23:00",
			EndTime:   "07:00",
		},
	})
	r := newChiRequest(http.MethodPut, "/v1/preferences/user2", "user2", reqBody)
	w := httptest.NewRecorder()

	h.Upsert(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	if store.qh == nil {
		t.Fatal("expected quiet hours to be stored")
	}
	if store.qh.StartTime != "23:00" {
		t.Errorf("unexpected start_time: %s", store.qh.StartTime)
	}
}

func TestPreferencesHandler_Upsert_OptOuts(t *testing.T) {
	store := &stubPrefsStore{}
	h := handler.NewPreferencesHandler(store)

	reqBody, _ := json.Marshal(dto.UpsertPreferencesRequest{
		OptOuts: []string{"promo.*", "newsletter.*"},
	})
	r := newChiRequest(http.MethodPut, "/v1/preferences/user3", "user3", reqBody)
	w := httptest.NewRecorder()

	h.Upsert(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp dto.PreferencesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.OptOuts) != 2 {
		t.Errorf("expected 2 opt-outs, got %d", len(resp.OptOuts))
	}
}

func TestPreferencesHandler_Upsert_InvalidBody(t *testing.T) {
	store := &stubPrefsStore{}
	h := handler.NewPreferencesHandler(store)

	r := newChiRequest(http.MethodPut, "/v1/preferences/user1", "user1", []byte("not-json"))
	w := httptest.NewRecorder()

	h.Upsert(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestPreferencesHandler_Upsert_EmptyTypePattern(t *testing.T) {
	store := &stubPrefsStore{}
	h := handler.NewPreferencesHandler(store)

	reqBody, _ := json.Marshal(dto.UpsertPreferencesRequest{
		Channels: []dto.PreferenceRule{
			{TypePattern: "", Channels: []string{"email"}},
		},
	})
	r := newChiRequest(http.MethodPut, "/v1/preferences/user1", "user1", reqBody)
	w := httptest.NewRecorder()

	h.Upsert(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

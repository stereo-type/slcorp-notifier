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
	"github.com/google/uuid"

	"notifier/internal/api/dto"
	"notifier/internal/api/handler"
	coretemplate "notifier/internal/core/template"
	"notifier/internal/domain"
)

// --- In-memory stub ---

type stubTemplateStore struct {
	templates map[uuid.UUID]*domain.Template
	err       error
}

func newStubTemplateStore() *stubTemplateStore {
	return &stubTemplateStore{templates: make(map[uuid.UUID]*domain.Template)}
}

func (s *stubTemplateStore) CreateTemplate(_ context.Context, t *domain.Template) error {
	if s.err != nil {
		return s.err
	}
	s.templates[t.ID] = t
	return nil
}

func (s *stubTemplateStore) GetTemplateByID(_ context.Context, id uuid.UUID) (*domain.Template, error) {
	if s.err != nil {
		return nil, s.err
	}
	t, ok := s.templates[id]
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (s *stubTemplateStore) ListTemplates(_ context.Context) ([]*domain.Template, error) {
	if s.err != nil {
		return nil, s.err
	}
	result := make([]*domain.Template, 0, len(s.templates))
	for _, t := range s.templates {
		result = append(result, t)
	}
	return result, nil
}

func (s *stubTemplateStore) UpdateTemplate(_ context.Context, t *domain.Template) error {
	if s.err != nil {
		return s.err
	}
	// Deactivate old version.
	if old, ok := s.templates[t.ID]; ok {
		old.IsActive = false
	}
	// Store as new entry with new ID.
	newID := uuid.New()
	now := time.Now().UTC()
	t.ID = newID
	t.CreatedAt = now
	t.UpdatedAt = now
	t.IsActive = true
	s.templates[newID] = t
	return nil
}

func (s *stubTemplateStore) DeleteTemplate(_ context.Context, id uuid.UUID) error {
	if s.err != nil {
		return s.err
	}
	if t, ok := s.templates[id]; ok {
		t.IsActive = false
	}
	return nil
}

// --- helpers ---

func newTemplateRequest(method, url string, idParam string, body []byte) *http.Request {
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, url, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, url, nil)
	}
	if idParam != "" {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", idParam)
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	}
	return r
}

func newTemplateHandler(store *stubTemplateStore) *handler.TemplateHandler {
	return handler.NewTemplateHandler(store, coretemplate.NewRenderer())
}

func sampleTemplate() *domain.Template {
	return &domain.Template{
		ID:        uuid.New(),
		Name:      "Welcome",
		Type:      "welcome",
		Channel:   domain.ChannelEmail,
		Version:   1,
		Subject:   "Hello {{.name}}",
		BodyHTML:  "<p>Hello {{.name}}</p>",
		BodyText:  "Hello {{.name}}",
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
}

// --- tests ---

func TestTemplateHandler_List_Empty(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodGet, "/v1/templates", "", nil)
	w := httptest.NewRecorder()

	h.List(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.ListTemplatesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != 0 {
		t.Errorf("expected count=0, got %d", resp.Count)
	}
}

func TestTemplateHandler_List_WithData(t *testing.T) {
	store := newStubTemplateStore()
	tpl := sampleTemplate()
	store.templates[tpl.ID] = tpl

	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodGet, "/v1/templates", "", nil)
	w := httptest.NewRecorder()

	h.List(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp dto.ListTemplatesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != 1 {
		t.Errorf("expected count=1, got %d", resp.Count)
	}
	if resp.Templates[0].Name != "Welcome" {
		t.Errorf("unexpected name: %s", resp.Templates[0].Name)
	}
}

func TestTemplateHandler_Create_OK(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	reqBody, _ := json.Marshal(dto.CreateTemplateRequest{
		Name:     "Order Confirmation",
		Type:     "order.confirm",
		Channel:  "email",
		Subject:  "Order {{.id}} confirmed",
		BodyHTML: "<p>Your order {{.id}} is confirmed</p>",
		BodyText: "Your order {{.id}} is confirmed",
	})
	r := newTemplateRequest(http.MethodPost, "/v1/templates", "", reqBody)
	w := httptest.NewRecorder()

	h.Create(w, r)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.TemplateResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Name != "Order Confirmation" {
		t.Errorf("unexpected name: %s", resp.Name)
	}
	if resp.Version != 1 {
		t.Errorf("expected version=1, got %d", resp.Version)
	}
	if !resp.IsActive {
		t.Error("expected is_active=true")
	}
	if resp.ID == "" {
		t.Error("expected non-empty id")
	}
	if len(store.templates) != 1 {
		t.Errorf("expected 1 stored template, got %d", len(store.templates))
	}
}

func TestTemplateHandler_Create_InvalidBody(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodPost, "/v1/templates", "", []byte("not-json"))
	w := httptest.NewRecorder()

	h.Create(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestTemplateHandler_Create_MissingRequired(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	reqBody, _ := json.Marshal(dto.CreateTemplateRequest{
		// Name missing
		Type:    "order",
		Channel: "email",
	})
	r := newTemplateRequest(http.MethodPost, "/v1/templates", "", reqBody)
	w := httptest.NewRecorder()

	h.Create(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestTemplateHandler_GetByID_OK(t *testing.T) {
	store := newStubTemplateStore()
	tpl := sampleTemplate()
	store.templates[tpl.ID] = tpl

	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodGet, "/v1/templates/"+tpl.ID.String(), tpl.ID.String(), nil)
	w := httptest.NewRecorder()

	h.GetByID(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.TemplateResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.ID != tpl.ID.String() {
		t.Errorf("expected id=%s, got %s", tpl.ID.String(), resp.ID)
	}
}

func TestTemplateHandler_GetByID_NotFound(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	id := uuid.New().String()
	r := newTemplateRequest(http.MethodGet, "/v1/templates/"+id, id, nil)
	w := httptest.NewRecorder()

	h.GetByID(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestTemplateHandler_GetByID_InvalidID(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodGet, "/v1/templates/bad-id", "bad-id", nil)
	w := httptest.NewRecorder()

	h.GetByID(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestTemplateHandler_Update_OK(t *testing.T) {
	store := newStubTemplateStore()
	tpl := sampleTemplate()
	store.templates[tpl.ID] = tpl
	oldID := tpl.ID

	h := newTemplateHandler(store)

	reqBody, _ := json.Marshal(dto.UpdateTemplateRequest{
		Name:     "Welcome v2",
		Type:     "welcome",
		Channel:  "email",
		Subject:  "Hello {{.name}}, welcome back!",
		BodyHTML: "<p>Hello {{.name}}, welcome back!</p>",
		BodyText: "Hello {{.name}}, welcome back!",
	})
	r := newTemplateRequest(http.MethodPut, "/v1/templates/"+oldID.String(), oldID.String(), reqBody)
	w := httptest.NewRecorder()

	h.Update(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.TemplateResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Version != 2 {
		t.Errorf("expected version=2, got %d", resp.Version)
	}
	if resp.Name != "Welcome v2" {
		t.Errorf("unexpected name: %s", resp.Name)
	}
	// Old version should be deactivated.
	if store.templates[oldID].IsActive {
		t.Error("expected old template to be deactivated")
	}
}

func TestTemplateHandler_Update_NotFound(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	id := uuid.New().String()
	reqBody, _ := json.Marshal(dto.UpdateTemplateRequest{
		Name:    "X",
		Type:    "y",
		Channel: "email",
	})
	r := newTemplateRequest(http.MethodPut, "/v1/templates/"+id, id, reqBody)
	w := httptest.NewRecorder()

	h.Update(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestTemplateHandler_Delete_OK(t *testing.T) {
	store := newStubTemplateStore()
	tpl := sampleTemplate()
	store.templates[tpl.ID] = tpl

	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodDelete, "/v1/templates/"+tpl.ID.String(), tpl.ID.String(), nil)
	w := httptest.NewRecorder()

	h.Delete(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d body=%s", w.Code, w.Body.String())
	}

	if store.templates[tpl.ID].IsActive {
		t.Error("expected template to be soft-deleted (is_active=false)")
	}
}

func TestTemplateHandler_Delete_InvalidID(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodDelete, "/v1/templates/bad", "bad", nil)
	w := httptest.NewRecorder()

	h.Delete(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestTemplateHandler_Preview_OK(t *testing.T) {
	store := newStubTemplateStore()
	tpl := sampleTemplate()
	tpl.Subject = "Hello {{.name}}"
	tpl.BodyHTML = "<p>Hello {{.name}}</p>"
	tpl.BodyText = "Hello {{.name}}"
	store.templates[tpl.ID] = tpl

	h := newTemplateHandler(store)

	reqBody, _ := json.Marshal(dto.PreviewTemplateRequest{
		Data: map[string]any{"name": "Alice"},
	})
	r := newTemplateRequest(http.MethodPost, "/v1/templates/"+tpl.ID.String()+"/preview", tpl.ID.String(), reqBody)
	w := httptest.NewRecorder()

	h.Preview(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp dto.PreviewTemplateResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Subject != "Hello Alice" {
		t.Errorf("unexpected subject: %q", resp.Subject)
	}
	if resp.BodyHTML != "<p>Hello Alice</p>" {
		t.Errorf("unexpected body_html: %q", resp.BodyHTML)
	}
	if resp.BodyText != "Hello Alice" {
		t.Errorf("unexpected body_text: %q", resp.BodyText)
	}
}

func TestTemplateHandler_Preview_NotFound(t *testing.T) {
	store := newStubTemplateStore()
	h := newTemplateHandler(store)

	id := uuid.New().String()
	reqBody, _ := json.Marshal(dto.PreviewTemplateRequest{Data: map[string]any{}})
	r := newTemplateRequest(http.MethodPost, "/v1/templates/"+id+"/preview", id, reqBody)
	w := httptest.NewRecorder()

	h.Preview(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestTemplateHandler_Preview_InvalidBody(t *testing.T) {
	store := newStubTemplateStore()
	tpl := sampleTemplate()
	store.templates[tpl.ID] = tpl

	h := newTemplateHandler(store)

	r := newTemplateRequest(http.MethodPost, "/v1/templates/"+tpl.ID.String()+"/preview", tpl.ID.String(), []byte("not-json"))
	w := httptest.NewRecorder()

	h.Preview(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

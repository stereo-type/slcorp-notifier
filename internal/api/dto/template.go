package dto

import (
	"time"
)

// CreateTemplateRequest — тело запроса POST /v1/templates.
type CreateTemplateRequest struct {
	Name      string         `json:"name" validate:"required"`
	Type      string         `json:"type" validate:"required"`
	Channel   string         `json:"channel" validate:"required"`
	Subject   string         `json:"subject"`
	BodyHTML  string         `json:"body_html"`
	BodyText  string         `json:"body_text"`
	Variables map[string]any `json:"variables"`
}

// UpdateTemplateRequest — тело запроса PUT /v1/templates/{id}.
type UpdateTemplateRequest struct {
	Name      string         `json:"name" validate:"required"`
	Type      string         `json:"type" validate:"required"`
	Channel   string         `json:"channel" validate:"required"`
	Subject   string         `json:"subject"`
	BodyHTML  string         `json:"body_html"`
	BodyText  string         `json:"body_text"`
	Variables map[string]any `json:"variables"`
}

// TemplateResponse — ответ с данными шаблона.
type TemplateResponse struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Type      string         `json:"type"`
	Channel   string         `json:"channel"`
	Version   int            `json:"version"`
	Subject   string         `json:"subject"`
	BodyHTML  string         `json:"body_html"`
	BodyText  string         `json:"body_text"`
	Variables map[string]any `json:"variables"`
	IsActive  bool           `json:"is_active"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// ListTemplatesResponse — ответ GET /v1/templates.
type ListTemplatesResponse struct {
	Templates []TemplateResponse `json:"templates"`
	Count     int                `json:"count"`
}

// PreviewTemplateRequest — тело запроса POST /v1/templates/{id}/preview.
type PreviewTemplateRequest struct {
	Data map[string]any `json:"data"`
}

// PreviewTemplateResponse — ответ POST /v1/templates/{id}/preview.
type PreviewTemplateResponse struct {
	Subject  string `json:"subject"`
	BodyHTML string `json:"body_html"`
	BodyText string `json:"body_text"`
}

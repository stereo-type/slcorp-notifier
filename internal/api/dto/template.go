package dto

import (
	"time"
)

// CreateTemplateRequest — тело запроса POST /v1/templates.
type CreateTemplateRequest struct {
	Name      string         `json:"name"      validate:"required"                              example:"Подтверждение заказа"`
	Type      string         `json:"type"      validate:"required"                              example:"order_confirmation"`
	Channel   string         `json:"channel"   validate:"required" enums:"email,sms,push,inapp" example:"email"`
	Subject   string         `json:"subject"                                                    example:"Ваш заказ #{{.OrderID}} подтверждён"`
	BodyHTML  string         `json:"body_html"                                                  example:"<p>Спасибо, {{.Name}}!</p>"`
	BodyText  string         `json:"body_text"                                                  example:"Спасибо, {{.Name}}!"`
	Variables map[string]any `json:"variables"`
}

// UpdateTemplateRequest — тело запроса PUT /v1/templates/{id}.
type UpdateTemplateRequest struct {
	Name      string         `json:"name"      validate:"required"                              example:"Подтверждение заказа v2"`
	Type      string         `json:"type"      validate:"required"                              example:"order_confirmation"`
	Channel   string         `json:"channel"   validate:"required" enums:"email,sms,push,inapp" example:"email"`
	Subject   string         `json:"subject"                                                    example:"Ваш заказ #{{.OrderID}} подтверждён"`
	BodyHTML  string         `json:"body_html"                                                  example:"<p>Спасибо, {{.Name}}!</p>"`
	BodyText  string         `json:"body_text"                                                  example:"Спасибо, {{.Name}}!"`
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

package dto

// ErrorResponse — общая структура для ошибок API.
type ErrorResponse struct {
	Error string `json:"error"`
}

// HealthResponse — ответ GET /healthz.
type HealthResponse struct {
	Status string `json:"status"`
}

// ReadyResponse — ответ GET /readyz.
type ReadyResponse struct {
	Status map[string]string `json:"status"`
}

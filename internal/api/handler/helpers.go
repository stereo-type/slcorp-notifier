package handler

import (
	"encoding/json"
	"net/http"

	"notifier/internal/api/dto"
)

// writeJSON — утилита для записи JSON ответа.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError — утилита для записи ошибки.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, dto.ErrorResponse{Error: msg})
}

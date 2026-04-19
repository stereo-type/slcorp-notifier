package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"notifier/internal/api/dto"
	"notifier/internal/core/scheduler"
	"notifier/internal/domain"
)

// BulkSender создаёт bulk задание.
type BulkSender interface {
	CreateBulkJob(ctx context.Context, req *scheduler.BulkSendRequest) (*domain.BulkJob, error)
}

// BulkQueryStore читает данные bulk заданий.
type BulkQueryStore interface {
	GetBulkJob(ctx context.Context, id uuid.UUID) (*domain.BulkJob, error)
}

// BulkHandler обрабатывает HTTP запросы bulk рассылок.
type BulkHandler struct {
	bulkSvc   BulkSender
	bulkStore BulkQueryStore
}

// NewBulkHandler создаёт BulkHandler.
func NewBulkHandler(bulkSvc BulkSender, bulkStore BulkQueryStore) *BulkHandler {
	return &BulkHandler{bulkSvc: bulkSvc, bulkStore: bulkStore}
}

// SendBulk обрабатывает POST /v1/notifications/bulk.
// SendBulk godoc
// @Summary Создать bulk рассылку
// @Description Создаёт задание для массовой отправки уведомлений группе пользователей.
// @Tags notifications
// @Accept json
// @Produce json
// @Param request body dto.SendBulkRequest true "Параметры bulk рассылки"
// @Success 202 {object} dto.SendBulkResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/notifications/bulk [post]
func (h *BulkHandler) SendBulk(w http.ResponseWriter, r *http.Request) {
	var req dto.SendBulkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := validate.Struct(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	recipients := make([]scheduler.Recipient, len(req.Recipients))
	for i, rec := range req.Recipients {
		recipients[i] = scheduler.Recipient{
			UserID: rec.UserID,
			To:     rec.To,
			Data:   rec.Data,
		}
	}

	svcReq := &scheduler.BulkSendRequest{
		IdempotencyKey: req.IdempotencyKey,
		Type:           req.Type,
		Data:           req.Data,
		Recipients:     recipients,
	}
	if req.TemplateID != nil {
		tid, err := uuid.Parse(*req.TemplateID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid template_id")
			return
		}
		svcReq.TemplateID = &tid
	}

	job, err := h.bulkSvc.CreateBulkJob(r.Context(), svcReq)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create bulk job failed")
		return
	}

	writeJSON(w, http.StatusAccepted, dto.SendBulkResponse{
		BulkID: job.ID.String(),
		Status: job.Status,
		Total:  job.Total,
	})
}

// GetBulkStatus обрабатывает GET /v1/notifications/bulk/{bulk_id}.
// GetBulkStatus godoc
// @Summary Статус bulk рассылки
// @Description Возвращает статус и счётчики bulk задания.
// @Tags notifications
// @Produce json
// @Param bulk_id path string true "UUID bulk задания"
// @Success 200 {object} dto.BulkStatusResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/notifications/bulk/{bulk_id} [get]
func (h *BulkHandler) GetBulkStatus(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "bulk_id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid bulk_id")
		return
	}

	job, err := h.bulkStore.GetBulkJob(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch failed")
		return
	}
	if job == nil {
		writeError(w, http.StatusNotFound, "bulk job not found")
		return
	}

	writeJSON(w, http.StatusOK, dto.BulkStatusResponse{
		BulkID:      job.ID.String(),
		Status:      job.Status,
		Total:       job.Total,
		Sent:        job.Sent,
		Failed:      job.Failed,
		CreatedAt:   job.CreatedAt,
		CompletedAt: job.CompletedAt,
	})
}

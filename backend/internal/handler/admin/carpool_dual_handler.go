package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *CarpoolHandler) DualTerms(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	userID, ok := queryInt64(c, "user_id")
	if !ok {
		return
	}
	items, total, err := h.service.DualTerms(c.Request.Context(), domain.CarpoolDualTermFilters{
		Page:     page,
		PageSize: pageSize,
		UserID:   userID,
		Status:   c.Query("status"),
	})
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *CarpoolHandler) PreviewDual(c *gin.Context) {
	userID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req service.CarpoolDualPreviewInput
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.service.PreviewDual(c.Request.Context(), userID, req)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *CarpoolHandler) OpenDual(c *gin.Context) {
	userID, ok := parseID(c, "id")
	if !ok {
		return
	}
	key, ok := operationKey(c)
	if !ok {
		return
	}
	var req service.CarpoolDualOpenInput
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.service.OpenDual(c.Request.Context(), userID, getAdminIDFromContext(c), req, key)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, result)
}

func (h *CarpoolHandler) RenewDual(c *gin.Context) {
	dualTermID, ok := parseID(c, "id")
	if !ok {
		return
	}
	key, ok := operationKey(c)
	if !ok {
		return
	}
	var req service.CarpoolDualRenewInput
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.service.RenewDual(c.Request.Context(), dualTermID, getAdminIDFromContext(c), req, key)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, result)
}

func (h *CarpoolHandler) TerminateDual(c *gin.Context) {
	dualTermID, ok := parseID(c, "id")
	if !ok {
		return
	}
	key, ok := operationKey(c)
	if !ok {
		return
	}
	var req service.CarpoolTerminateInput
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.service.TerminateDual(c.Request.Context(), dualTermID, getAdminIDFromContext(c), req, key)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *CarpoolHandler) DualPayments(c *gin.Context) {
	dualTermID, ok := parseID(c, "id")
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.service.DualPayments(c.Request.Context(), dualTermID, page, pageSize)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *CarpoolHandler) AddDualPayment(c *gin.Context) {
	dualTermID, ok := parseID(c, "id")
	if !ok {
		return
	}
	key, ok := operationKey(c)
	if !ok {
		return
	}
	var req domain.CarpoolPaymentInput
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.service.RecordDualPayment(c.Request.Context(), dualTermID, getAdminIDFromContext(c), req, key)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, result)
}

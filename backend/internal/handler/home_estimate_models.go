package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListHomeEstimateModels is registered only under admin settings.
func (h *GatewayHandler) ListHomeEstimateModels(c *gin.Context) {
	models, err := h.gatewayService.ListHomeEstimateModels(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, models)
	}
}

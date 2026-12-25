package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetHomeModelEstimateSettings(c *gin.Context) {
	settings, err := h.settingService.GetHomeModelEstimateSettings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *SettingHandler) UpdateHomeModelEstimateSettings(c *gin.Context) {
	var req struct {
		Automatic *bool                       `json:"automatic" binding:"required"`
		Models    []service.HomeModelEstimate `json:"models"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid home model estimates")
		return
	}
	settings := &service.HomeModelEstimateSettings{Automatic: *req.Automatic, Models: req.Models}
	if err := h.settingService.SetHomeModelEstimateSettings(c.Request.Context(), settings); !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *UsageHandler) GetHomeModelEstimateHistory(c *gin.Context) {
	history, err := h.usageService.GetHomeModelEstimateHistory(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, history)
	}
}

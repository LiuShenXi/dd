package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetFreeTrialSettings(c *gin.Context) {
	settings, err := h.settingService.GetFreeTrialSettings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *SettingHandler) UpdateFreeTrialSettings(c *gin.Context) {
	var req struct {
		Enabled      *bool   `json:"enabled" binding:"required"`
		GroupID      int64   `json:"group_id"`
		QuotaUSD     float64 `json:"quota_usd"`
		ValidityDays int     `json:"validity_days"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid free trial settings")
		return
	}
	card := &service.FreeTrialWeekCard{
		Enabled: *req.Enabled, GroupID: req.GroupID,
		QuotaUSD: req.QuotaUSD, ValidityDays: req.ValidityDays,
	}
	if err := h.settingService.SetFreeTrialSettings(c.Request.Context(), card); !response.ErrorFrom(c, err) {
		response.Success(c, card)
	}
}

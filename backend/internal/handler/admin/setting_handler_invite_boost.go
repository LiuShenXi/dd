package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetInviteBoostSettings(c *gin.Context) {
	settings, err := h.settingService.GetInviteBoostSettings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *SettingHandler) UpdateInviteBoostSettings(c *gin.Context) {
	var req struct {
		Enabled      *bool   `json:"enabled" binding:"required"`
		CardCount    int     `json:"card_count"`
		MinAmountUSD float64 `json:"min_amount_usd"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid invite boost settings")
		return
	}
	settings := service.InviteBoostSettings{Enabled: *req.Enabled, CardCount: req.CardCount, MinAmountUSD: req.MinAmountUSD}
	if err := h.settingService.SetInviteBoostSettings(c.Request.Context(), settings); !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

package admin

import (
	"encoding/json"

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
		Enabled        *bool           `json:"enabled" binding:"required"`
		CardCount      int             `json:"card_count"`
		MinAmountUSD   float64         `json:"min_amount_usd"`
		TrialAmountUSD json.RawMessage `json:"trial_amount_usd"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid invite boost settings")
		return
	}
	ctx := c.Request.Context()
	var trialAmount float64
	if req.TrialAmountUSD == nil {
		// An older editor can change the paid minimum without changing trial rewards.
		current, err := h.settingService.GetInviteBoostSettings(ctx)
		if response.ErrorFrom(c, err) {
			return
		}
		trialAmount = current.TrialAmountUSD
	} else if err := json.Unmarshal(req.TrialAmountUSD, &trialAmount); err != nil {
		response.BadRequest(c, "Invalid trial reward amount")
		return
	}
	settings := service.InviteBoostSettings{
		Enabled: *req.Enabled, CardCount: req.CardCount,
		MinAmountUSD: req.MinAmountUSD, TrialAmountUSD: trialAmount,
	}
	if err := h.settingService.SetInviteBoostSettings(ctx, settings); !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

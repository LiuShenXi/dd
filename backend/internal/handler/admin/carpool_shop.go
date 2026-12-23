package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *CarpoolHandler) ShopListings(c *gin.Context) {
	items, err := h.service.ShopListings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"items": items})
	}
}

func (h *CarpoolHandler) SaveShopListing(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var input service.CarpoolListingInput
	if !bindJSON(c, &input) {
		return
	}
	err := h.service.SaveShopListing(c.Request.Context(), getAdminIDFromContext(c), id, input)
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"success": true})
	}
}

func (h *CarpoolHandler) IssueVouchers(c *gin.Context) {
	var input service.CarpoolVoucherInput
	if !bindJSON(c, &input) {
		return
	}
	c.Header("Cache-Control", "no-store")
	codes, err := h.service.IssueVouchers(c.Request.Context(), getAdminIDFromContext(c), input)
	if !response.ErrorFrom(c, err) {
		response.Created(c, gin.H{"codes": codes})
	}
}

func (h *CarpoolHandler) Vouchers(c *gin.Context) {
	planID, err := strconv.ParseInt(c.DefaultQuery("plan_id", "0"), 10, 64)
	beforeID, beforeErr := strconv.ParseInt(c.DefaultQuery("before_id", "0"), 10, 64)
	if err != nil || planID < 0 || beforeErr != nil || beforeID < 0 {
		response.BadRequest(c, "Invalid plan_id or before_id")
		return
	}
	items, err := h.service.Vouchers(c.Request.Context(), planID, beforeID)
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"items": items})
	}
}

func (h *CarpoolHandler) RevokeVoucher(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	err := h.service.RevokeVoucher(c.Request.Context(), getAdminIDFromContext(c), id)
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"success": true})
	}
}

package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetManagedPages(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	pages, err := h.settingService.GetManagedPages(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"pages": pages})
	}
}

func (h *SettingHandler) UpdateManagedPage(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	var req struct {
		Path        string                      `json:"path" binding:"required"`
		Visible     *bool                       `json:"visible" binding:"required"`
		Title       string                      `json:"title"`
		Description string                      `json:"description"`
		Sections    []service.PublicPageSection `json:"sections"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid public page")
		return
	}
	pages, err := h.settingService.UpdateManagedPage(c.Request.Context(), service.ManagedPage{
		PublicPage: service.PublicPage{
			Path: req.Path, Title: req.Title, Description: req.Description, Sections: req.Sections,
		},
		Visible: *req.Visible,
	})
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"pages": pages})
	}
}

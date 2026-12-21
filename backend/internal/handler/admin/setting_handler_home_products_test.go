//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpdateHomeProductsSettingsCopy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newTestSettingRepo()
	h := &SettingHandler{settingService: service.NewSettingService(repo, nil)}
	put := func(payload string, status int) service.HomeProductsSettings {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/home-products", strings.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		h.UpdateHomeProductsSettings(c)
		require.Equal(t, status, rec.Code, rec.Body.String())
		var body struct {
			Data service.HomeProductsSettings `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Data
	}

	saved := put(`{
		"copy":{"title":"套餐","subtitle":"  95 折  "},"hide_contact":true,
		"gpt_carpool":{"copy":{"name":"专车","tagline":""},"hide_rules":true,"rules_markdown":"## 说明\n\n    示例  "},
		"dual_carpool":{"enabled":false,"copy":{"mark":"双"}},
		"claude_weekly":{"copy":{"price_unit":"每周"},"hide_rules":true,"rules_markdown":"**周卡**"}
	}`, http.StatusOK)
	require.Equal(t, "95 折", saved.Copy["subtitle"])
	require.Equal(t, service.HomeProductCopy{"name": "专车", "tagline": ""}, saved.GPTCarpool.Copy)

	// Older clients omit copy and visibility flags, sometimes entire cards.
	legacy := put(`{
		"gpt_carpool":{"enabled":true,"status":"pilot","rules":[]},
		"claude_weekly":{"enabled":true,"status":"pilot","rules":[],"plan_id":7},"contact":""
	}`, http.StatusOK)
	require.Equal(t, saved.Copy, legacy.Copy)
	require.True(t, legacy.HideContact)
	require.Equal(t, service.HomeProductStatusPilot, legacy.GPTCarpool.Status)
	require.Equal(t, saved.GPTCarpool.Copy, legacy.GPTCarpool.Copy)
	require.True(t, legacy.GPTCarpool.HideRules)
	require.Equal(t, "## 说明\n\n    示例  ", legacy.GPTCarpool.RulesMarkdown)
	require.Equal(t, "**周卡**", legacy.ClaudeWeekly.RulesMarkdown)
	require.Equal(t, saved.DualCarpool, legacy.DualCarpool)
	require.False(t, legacy.DualCarpool.Enabled)
	require.Equal(t, int64(7), legacy.ClaudeWeekly.PlanID)
	require.Equal(t, saved.ClaudeWeekly.Copy, legacy.ClaudeWeekly.Copy)
	require.True(t, legacy.ClaudeWeekly.HideRules)

	reset := put(`{
		"copy":{"subtitle":" "},"hide_contact":false,
		"gpt_carpool":{"copy":{},"hide_rules":false,"rules_markdown":""},
		"claude_weekly":{"copy":{},"hide_rules":false}
	}`, http.StatusOK)
	require.Equal(t, service.HomeProductCopy{"subtitle": ""}, reset.Copy)
	require.False(t, reset.HideContact)
	require.Empty(t, reset.GPTCarpool.Copy)
	require.False(t, reset.GPTCarpool.HideRules)
	require.Empty(t, reset.GPTCarpool.RulesMarkdown)
	require.Equal(t, legacy.ClaudeWeekly.RulesMarkdown, reset.ClaudeWeekly.RulesMarkdown)
	require.Empty(t, reset.ClaudeWeekly.Copy)
	require.False(t, reset.ClaudeWeekly.HideRules)
	require.Equal(t, saved.DualCarpool.Copy, reset.DualCarpool.Copy)
	require.Empty(t, put(`{"copy":{}}`, http.StatusOK).Copy)

	before := repo.values[service.SettingKeyHomeProductsSettings]
	for _, invalid := range []string{`{"copy":null}`, `{"copy":{"title":null}}`, `{"copy":{"subtitle":95}}`, `{"gpt_carpool":{"copy":{"price":"0"}}}`} {
		put(invalid, http.StatusBadRequest)
		require.Equal(t, before, repo.values[service.SettingKeyHomeProductsSettings])
	}
}

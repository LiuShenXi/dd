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

func TestFreeTrialSettingsHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newTestSettingRepo()
	h := &SettingHandler{settingService: service.NewSettingService(repo, nil)}
	r := gin.New()
	const path = "/api/v1/admin/settings/free-trial"
	r.GET(path, h.GetFreeTrialSettings)
	r.PUT(path, h.UpdateFreeTrialSettings)
	request := func(method, payload string, status int) service.FreeTrialWeekCard {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, rec.Body.String())
		var body struct {
			Data service.FreeTrialWeekCard `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Data
	}
	require.Equal(t, service.FreeTrialWeekCard{QuotaUSD: 5, ValidityDays: 28}, request(http.MethodGet, "", http.StatusOK))
	saved := request(http.MethodPut, `{"enabled":false,"group_id":0,"quota_usd":2.75,"validity_days":28}`, http.StatusOK)
	require.Equal(t, service.FreeTrialWeekCard{QuotaUSD: 2.75, ValidityDays: 28}, saved)
	for _, invalid := range []string{
		`{"enabled":true,"group_id":0,"quota_usd":1,"validity_days":7}`,
		`{"quota_usd":1,"validity_days":7}`,
		`{"enabled":false,"quota_usd":1.011,"validity_days":7}`,
		`{"enabled":false,"quota_usd":"5","validity_days":7}`,
		`{"enabled":false,"quota_usd":1,"validity_days":0}`,
		`{"enabled":false,"quota_usd":1,"validity_days":1.5}`,
		`{"enabled":false,"quota_usd":1,"validity_days":36501}`,
	} {
		request(http.MethodPut, invalid, http.StatusBadRequest)
	}
	require.Equal(t, saved, request(http.MethodGet, "", http.StatusOK))
}

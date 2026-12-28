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

func TestInviteBoostSettingsHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newTestSettingRepo()
	repo.values[service.SettingKeyAffiliateEnabled] = "false"
	h := &SettingHandler{settingService: service.NewSettingService(repo, nil)}
	r := gin.New()
	const path = "/api/v1/admin/settings/invite-boost"
	r.GET(path, h.GetInviteBoostSettings)
	r.PUT(path, h.UpdateInviteBoostSettings)
	request := func(method, payload string, status int) service.InviteBoostSettings {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, "payload %s, response %s", payload, rec.Body.String())
		var body struct {
			Data service.InviteBoostSettings `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Data
	}

	require.Equal(t, service.InviteBoostSettings{CardCount: 2, MinAmountUSD: 50, TrialAmountUSD: 30}, request(http.MethodGet, "", http.StatusOK))
	initial := request(http.MethodPut, `{"enabled":true,"card_count":2,"min_amount_usd":60}`, http.StatusOK)
	require.Equal(t, 30.0, initial.TrialAmountUSD)

	repo.values[service.SettingKeyInviteBoost] = `{"enabled":true,"card_count":2,"min_amount_usd":67.50}`
	legacy := request(http.MethodPut, `{"enabled":true,"card_count":3,"min_amount_usd":57.25}`, http.StatusOK)
	require.Equal(t, service.InviteBoostSettings{Enabled: true, CardCount: 3, MinAmountUSD: 57.25, TrialAmountUSD: 67.50}, legacy)
	require.Equal(t, legacy, request(http.MethodGet, "", http.StatusOK))

	saved := request(http.MethodPut, `{"enabled":true,"card_count":3,"min_amount_usd":57.25,"trial_amount_usd":29.75}`, http.StatusOK)
	require.Equal(t, service.InviteBoostSettings{Enabled: true, CardCount: 3, MinAmountUSD: 57.25, TrialAmountUSD: 29.75}, saved)
	require.Equal(t, "false", repo.values[service.SettingKeyAffiliateEnabled])
	for _, invalid := range []string{
		`{"card_count":2,"min_amount_usd":50}`,
		`{"enabled":true,"card_count":1,"min_amount_usd":100}`,
		`{"enabled":true,"card_count":2.5,"min_amount_usd":50}`,
		`{"enabled":true,"card_count":101,"min_amount_usd":50}`,
		`{"enabled":true,"card_count":3,"min_amount_usd":49.99}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50.001}`,
		`{"enabled":false,"card_count":2,"min_amount_usd":1000000.01}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":null}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":"30"}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":0}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":-1}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":30.001}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":1000000.01}`,
	} {
		request(http.MethodPut, invalid, http.StatusBadRequest)
	}
	require.Equal(t, saved, request(http.MethodGet, "", http.StatusOK))
	disabled := request(http.MethodPut, `{"enabled":false,"card_count":100,"min_amount_usd":1000000}`, http.StatusOK)
	require.Equal(t, service.InviteBoostSettings{CardCount: 100, MinAmountUSD: 1_000_000, TrialAmountUSD: 29.75}, disabled)
	require.Equal(t, disabled, request(http.MethodGet, "", http.StatusOK))
	lower := request(http.MethodPut, `{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":0.01}`, http.StatusOK)
	require.Equal(t, 0.01, lower.TrialAmountUSD)
	upper := request(http.MethodPut, `{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":1000000}`, http.StatusOK)
	require.Equal(t, 1_000_000.0, upper.TrialAmountUSD)
}

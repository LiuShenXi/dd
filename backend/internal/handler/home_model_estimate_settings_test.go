//go:build unit

package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type homeEstimateSettingsRepo struct {
	homeProductsSettingRepo
}

func (repo *homeEstimateSettingsRepo) Set(_ context.Context, key, value string) error {
	repo.values[key] = value
	return nil
}

func TestHomeModelEstimateSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &homeEstimateSettingsRepo{homeProductsSettingRepo{values: map[string]string{}}}
	settings := service.NewSettingService(repo, nil)
	usageRepo := &homeModelEstimatesRepo{err: errors.New("usage offline")}
	usage := service.NewUsageService(usageRepo, nil, nil, nil)
	public := NewUsageHandler(usage, nil, nil, settings, nil)
	editor := admin.NewSettingHandler(settings, nil, nil, nil, nil, nil, nil)
	const path = "/admin/settings/home-model-estimates"
	router := gin.New()
	router.GET(path, editor.GetHomeModelEstimateSettings)
	router.PUT(path, editor.UpdateHomeModelEstimateSettings)
	router.GET("/home/model-estimates", public.GetHomeModelEstimates)
	request := func(method, url, payload string, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, url, strings.NewReader(payload)))
		require.Equal(t, status, rec.Code, rec.Body.String())
		return rec.Body.String()
	}
	const rows = `[{"model":"my-model","estimated_tokens":440000000},{"model":"b","estimated_tokens":1},{"model":"c","estimated_tokens":1234},{"model":"d","estimated_tokens":5678},{"model":"e","estimated_tokens":11440000000}]`
	const manual = `{"automatic":false,"models":` + rows + `}`
	require.JSONEq(t, `{"code":0,"message":"success","data":{"automatic":true,"models":[]}}`, request(http.MethodGet, path, "", 200))
	// Prime both caches. A usage failure must not block a manual display.
	request(http.MethodGet, "/home/model-estimates", "", 503)
	request(http.MethodPut, path, strings.Replace(manual, "my-model", " my-model ", 1), 200)
	require.JSONEq(t, manual, repo.values[service.SettingKeyHomeModelEstimates])
	for _, invalid := range []string{
		`{}`, `{"automatic":false}`, `{"automatic":false,"models":[]}`,
		strings.Replace(manual, "my-model", "  ", 1),
		strings.Replace(manual, "my-model", strings.Repeat("x", 129), 1),
		strings.Replace(manual, "my-model", `a\nb`, 1),
		strings.Replace(manual, "440000000", "0", 1),
		strings.Replace(manual, "440000000", "null", 1),
		strings.Replace(manual, "440000000", "1.5", 1),
		strings.Replace(manual, "440000000", "9007199254740992", 1),
		strings.Replace(manual, `"models":[`, `"models":[{"model":"extra","estimated_tokens":1},`, 1),
	} {
		request(http.MethodPut, path, invalid, 400)
		require.JSONEq(t, manual, repo.values[service.SettingKeyHomeModelEstimates])
	}
	require.JSONEq(t, `{"code":0,"message":"success","data":{"budget_usd":500,"manual":true,"models":`+rows+`}}`,
		request(http.MethodGet, "/home/model-estimates?automatic=true", "", 200))
	// Enabling automatic mode only changes which data is published.
	request(http.MethodPut, path, `{"automatic":true}`, 200)
	require.JSONEq(t, `{"code":0,"message":"success","data":{"automatic":true,"models":`+rows+`}}`, request(http.MethodGet, path, "", 200))
	usageRepo.err = nil
	public.usageService = service.NewUsageService(usageRepo, nil, nil, nil)
	require.JSONEq(t, `{"code":0,"message":"success","data":{"budget_usd":500,"models":[{"model":"gpt-6.2-sol","estimated_tokens":1320000000}]}}`,
		request(http.MethodGet, "/home/model-estimates?manual=true", "", 200))
}

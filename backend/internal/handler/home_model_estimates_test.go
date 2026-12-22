package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type homeModelEstimatesRepo struct {
	service.UsageLogRepository
	err error
}

func (r *homeModelEstimatesRepo) GetHomeModelDailyUsage(_ context.Context, start, end time.Time) ([]service.HomeModelDailyUsage, error) {
	if r.err != nil {
		return nil, r.err
	}
	var rows []service.HomeModelDailyUsage
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		rows = append(rows, service.HomeModelDailyUsage{
			Date: day.Format(time.DateOnly), Model: "gpt-6.2-sol",
			Requests: 2163, Tokens: 24_000_000, ActualCost: 10,
		})
	}
	return rows, nil
}

func TestGetHomeModelEstimates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	get := func(repo *homeModelEstimatesRepo, query string) *httptest.ResponseRecorder {
		h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil, nil)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/home/model-estimates"+query, nil)
		h.GetHomeModelEstimates(c)
		return w
	}

	t.Run("publishes only fixed-budget estimates", func(t *testing.T) {
		for _, query := range []string{"", "?budget_usd=1&model=other&user_id=7&include_usage=true&date=2000-01-01"} {
			w := get(&homeModelEstimatesRepo{}, query)
			require.Equal(t, http.StatusOK, w.Code)
			require.JSONEq(t, `{"code":0,"message":"success","data":{
				"budget_usd":500,"models":[{"model":"gpt-6.2-sol","estimated_tokens":1320000000}]
			}}`, w.Body.String())
		}
	})

	t.Run("keeps repository errors private", func(t *testing.T) {
		err := errors.New("internal usage_logs query failed")
		w := get(&homeModelEstimatesRepo{err: err}, "")
		require.Equal(t, http.StatusServiceUnavailable, w.Code)
		require.NotContains(t, w.Body.String(), err.Error())
	})
}

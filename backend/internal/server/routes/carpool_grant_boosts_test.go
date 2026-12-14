package routes

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type boostGrantRouteRepo struct {
	service.CarpoolRepositoryAPI
	calls []domain.CarpoolOperation
}

func (r *boostGrantRouteRepo) GrantBoosts(_ context.Context, id int64, input service.CarpoolGrantBoostsInput, op domain.CarpoolOperation) (*domain.CarpoolBoostGrant, error) {
	r.calls = append(r.calls, op)
	if *input.ExpectedTotal != 3 {
		return nil, service.ErrCarpoolBoostTotalChanged
	}
	return &domain.CarpoolBoostGrant{
		TermID: id, UserID: 72, Count: input.Count, Reason: input.Reason,
		PreviousTotal: 3, Total: 3 + input.Count, Remaining: input.Count,
		AmountUSD: decimal.New(275, -1),
	}, nil
}

func TestCarpoolGrantBoostsAdminRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &boostGrantRouteRepo{}
	h := &handler.Handlers{Admin: &handler.AdminHandlers{
		Carpool: adminhandler.NewCarpoolHandler(service.NewCarpoolService(repo)),
	}}
	auth := func(c *gin.Context) {
		if c.GetHeader("X-Test-Role") != "admin" {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
		c.Next()
	}
	next := func(c *gin.Context) { c.Next() }
	router := gin.New()
	RegisterAdminRoutes(router.Group("/api/v1"), h, middleware.AdminAuthMiddleware(auth),
		middleware.AuditLogMiddleware(next), middleware.StepUpAuthMiddleware(next), nil, nil)
	const path = "/api/v1/admin/carpool/terms/11/boosts"
	const body = `{"count":2,"reason":"  补发  ","expected_total":3}`
	const key = "grant-test-11"
	for _, tc := range []struct {
		name, body, role, key string
		status                int
	}{
		{"non-admin", body, "user", key, 403},
		{"missing key", body, "admin", "", 400},
		{"missing total", `{"count":2,"reason":"a"}`, "admin", key, 400},
		{"negative total", `{"count":2,"reason":"a","expected_total":-1}`, "admin", key, 400},
		{"overflow", `{"count":1,"reason":"a","expected_total":2147483647}`, "admin", key, 400},
		{"zero", `{"count":0,"reason":"a","expected_total":3}`, "admin", key, 400},
		{"fraction", `{"count":0.5,"reason":"a","expected_total":3}`, "admin", key, 400},
		{"too many", `{"count":101,"reason":"a","expected_total":3}`, "admin", key, 400},
		{"blank", `{"count":1,"reason":"  ","expected_total":3}`, "admin", key, 400},
		{"long", strings.Replace(body, "补发", strings.Repeat("补", 201), 1), "admin", key, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := quotaRouteRequest(router, http.MethodPost, path, tc.body, tc.role, tc.key)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.Empty(t, repo.calls)
		})
	}

	w := quotaRouteRequest(router, http.MethodPost, path, body, "admin", key)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, `{"term_id":11,"user_id":72,"count":2,"reason":"补发","previous_total":3,"total":5,"remaining":2,"amount_usd":"27.5"}`, string(quotaRouteData(t, w)))
	require.Len(t, repo.calls, 1)
	op := repo.calls[0]
	require.Equal(t, int64(42), op.ActorID)
	require.Equal(t, key, op.Key)
	require.Equal(t, "grant_boosts", op.Kind)
	require.NotEmpty(t, op.Fingerprint)
	w = quotaRouteRequest(router, http.MethodPost, path, strings.Replace(body, "  补发  ", "补发", 1), "admin", key)
	require.Equal(t, http.StatusCreated, w.Code)
	require.Equal(t, op.Fingerprint, repo.calls[1].Fingerprint)
	w = quotaRouteRequest(router, http.MethodPost, path, `{"count":1,"reason":"stale","expected_total":2}`, "admin", "another")
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "CARPOOL_BOOST_TOTAL_CHANGED")
}

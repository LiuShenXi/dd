package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type dualRouteRepo struct {
	service.CarpoolRepositoryAPI
	now               time.Time
	listPlansScope    int64
	planVersionScope  int64
	planVersionOp     domain.CarpoolOperation
	planVersionInput  domain.CarpoolPlan
	concUserID        int64
	concScopeID       int64
	concValue         int
	lastDualCreate    domain.CreateCarpoolDualTermParams
	lastDualTermOp    domain.CarpoolOperation
	lastDualPayOp     domain.CarpoolOperation
	lastDualListInput domain.CarpoolDualTermFilters
	dualPlan          domain.CarpoolPlan
	dualTerm          domain.CarpoolDualTerm
}

func (r *dualRouteRepo) DatabaseNow(context.Context) (time.Time, error) { return r.now, nil }

func (r *dualRouteRepo) ListPlans(ctx context.Context, _ bool) ([]domain.CarpoolPlan, error) {
	r.listPlansScope = domain.CarpoolScope(ctx)
	return []domain.CarpoolPlan{r.dualPlan}, nil
}

func (r *dualRouteRepo) GetPreviewPlan(ctx context.Context, _, planID int64) (*domain.CarpoolPlan, error) {
	if domain.CarpoolScope(ctx) != domain.CarpoolDualScopeID || planID != r.dualPlan.ID {
		return nil, service.ErrCarpoolNotFound
	}
	p := r.dualPlan
	return &p, nil
}

func (r *dualRouteRepo) CreatePlanVersion(ctx context.Context, _ int64, next domain.CarpoolPlan, op domain.CarpoolOperation) (*domain.CarpoolPlan, error) {
	r.planVersionScope = domain.CarpoolScope(ctx)
	r.planVersionOp = op
	r.planVersionInput = next
	next.ID = 10
	next.Code = "four_seat"
	next.DurationDays = 28
	next.CycleDays = 7
	next.Version = 2
	return &next, nil
}

func (r *dualRouteRepo) UpdateUserCarpoolConcurrency(_ context.Context, userID, scopeID int64, concurrency int) (*domain.CarpoolUserConcurrencyResult, error) {
	r.concUserID = userID
	r.concScopeID = scopeID
	r.concValue = concurrency
	return &domain.CarpoolUserConcurrencyResult{UserID: userID, ScopeID: scopeID, Concurrency: concurrency}, nil
}

func (r *dualRouteRepo) GetDualTerm(_ context.Context, id int64) (*domain.CarpoolDualTerm, error) {
	if id != r.dualTerm.ID {
		return nil, service.ErrCarpoolNotFound
	}
	t := r.dualTerm
	return &t, nil
}

func (r *dualRouteRepo) CreateDualTerm(_ context.Context, params domain.CreateCarpoolDualTermParams) (*domain.CarpoolDualAdminTerm, error) {
	r.lastDualCreate = params
	userID := params.UserID
	if userID == 0 {
		userID = r.dualTerm.UserID
	}
	return &domain.CarpoolDualAdminTerm{
		ID:              88,
		UserID:          userID,
		UserEmail:       "dual@example.com",
		PlanID:          r.dualPlan.ID,
		PlanSnapshot:    r.dualPlan.Snapshot(),
		GPTTermID:       101,
		GeminiTermID:    102,
		GPTGroupID:      5,
		GeminiGroupID:   6,
		StartsAt:        r.now,
		ExpiresAt:       r.now.Add(28 * 24 * time.Hour),
		Status:          domain.CarpoolTermActive,
		PaymentNetCNY:   decimal.NewFromInt(490),
		UserConcurrency: 3,
		CreatedAt:       r.now,
	}, nil
}

func (r *dualRouteRepo) TerminateDualTerm(_ context.Context, dualTermID, _ int64, _ string, _ *time.Time, op domain.CarpoolOperation) (*domain.CarpoolDualAdminTerm, error) {
	r.lastDualTermOp = op
	return &domain.CarpoolDualAdminTerm{
		ID:              dualTermID,
		UserID:          r.dualTerm.UserID,
		Status:          domain.CarpoolTermTerminated,
		PaymentNetCNY:   decimal.NewFromInt(490),
		UserConcurrency: 3,
	}, nil
}

func (r *dualRouteRepo) ListDualTerms(_ context.Context, f domain.CarpoolDualTermFilters) ([]domain.CarpoolDualAdminTerm, int64, error) {
	r.lastDualListInput = f
	return nil, 0, nil
}

func (r *dualRouteRepo) ListDualPayments(_ context.Context, _ int64, _, _ int) ([]domain.CarpoolPayment, int64, error) {
	return nil, 0, nil
}

func (r *dualRouteRepo) RecordDualPayment(_ context.Context, dualTermID, actorID int64, input domain.CarpoolPaymentInput, op domain.CarpoolOperation) (*domain.CarpoolPayment, error) {
	r.lastDualPayOp = op
	return &domain.CarpoolPayment{
		ID:          77,
		TermID:      dualTermID,
		AmountCNY:   input.AmountCNY,
		PaymentKind: input.PaymentKind,
		PaidAt:      input.PaidAt,
		Channel:     input.Channel,
		RecordedBy:  actorID,
		RecordedAt:  r.now,
	}, nil
}

func TestCarpoolDualAndConcurrencyAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	plan := domain.CarpoolPlan{
		ID:                 9,
		Code:               "four_seat",
		Name:               "Four-seat",
		ListPriceCNY:       decimal.NewFromInt(490),
		WeeklyQuotaUSD:     decimal.NewFromInt(350),
		DurationDays:       28,
		CycleDays:          7,
		BoostRatio:         decimal.RequireFromString("0.10"),
		BoostCount:         2,
		DefaultConcurrency: 3,
		Enabled:            true,
		Version:            1,
	}
	repo := &dualRouteRepo{
		now:      now,
		dualPlan: plan,
		dualTerm: domain.CarpoolDualTerm{
			ID:           88,
			UserID:       42,
			PlanID:       9,
			PlanSnapshot: plan.Snapshot(),
			StartsAt:     now.Add(-5 * 24 * time.Hour),
			ExpiresAt:    now.Add(23 * 24 * time.Hour),
			Status:       domain.CarpoolTermActive,
		},
	}
	h := &handler.Handlers{Admin: &handler.AdminHandlers{
		Carpool: adminhandler.NewCarpoolHandler(service.NewCarpoolService(repo)),
	}}
	auth := func(c *gin.Context) {
		if c.GetHeader("X-Test-Role") != "admin" {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		c.Next()
	}
	next := func(c *gin.Context) { c.Next() }
	router := gin.New()
	RegisterAdminRoutes(router.Group("/api/v1"), h, middleware.AdminAuthMiddleware(auth),
		middleware.AuditLogMiddleware(next), middleware.StepUpAuthMiddleware(next), nil, nil)

	// 1. GET /admin/carpool/plans?scope_id=3
	w := quotaRouteRequest(router, http.MethodGet, "/api/v1/admin/carpool/plans?scope_id=3", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, domain.CarpoolDualScopeID, repo.listPlansScope)
	require.Contains(t, string(quotaRouteData(t, w)), `"default_concurrency":3`)

	// 2. POST /admin/carpool/plans/:id/versions?scope_id=3
	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/carpool/plans/9/versions?scope_id=3",
		`{"name":"Four-seat Dual","list_price_cny":"499","weekly_quota_usd":"360","boost_ratio":"0.1","boost_count":2,"default_concurrency":4,"enabled":true}`,
		"admin", "plan-dual-v2")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, domain.CarpoolDualScopeID, repo.planVersionScope)
	require.Equal(t, 4, repo.planVersionInput.DefaultConcurrency)
	require.Contains(t, string(quotaRouteData(t, w)), `"default_concurrency":4`)

	const catalog = "/api/v1/admin/carpool/plans"
	const payload = `{"name":"  ultra  ","list_price_cny":"1320.50","weekly_quota_usd":"1000","boost_ratio":"0.1","boost_count":2,"default_concurrency":5,"enabled":true}`
	w = quotaRouteRequest(router, http.MethodPost, catalog+"?scope_id=3", payload, "admin", "create-ultra")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, "ultra", repo.planVersionInput.Name)
	require.Equal(t, "plan_create", repo.planVersionOp.Kind)
	require.Equal(t, domain.CarpoolDualScopeID, repo.planVersionScope)
	w = quotaRouteRequest(router, http.MethodDelete, catalog+"/9?scope_id=3", "", "admin", "archive-ultra")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "plan_archive", repo.planVersionOp.Kind)
	require.Equal(t, domain.CarpoolDualScopeID, repo.planVersionScope)
	w = quotaRouteRequest(router, http.MethodDelete, catalog+"/9?scope_id=3", "", "admin", "")
	require.Equal(t, http.StatusBadRequest, w.Code)
	w = quotaRouteRequest(router, http.MethodPost, catalog, `{"name":"   ","default_concurrency":1}`, "admin", "invalid")
	require.Equal(t, http.StatusBadRequest, w.Code)
	w = quotaRouteRequest(router, http.MethodPost, catalog, payload, "user", "unauthorized")
	require.Equal(t, http.StatusForbidden, w.Code)

	// Scope 3 must be rejected on single-side ledger/terms/reset endpoints.
	for _, blocked := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/carpool/terms?scope_id=3"},
		{http.MethodGet, "/api/v1/admin/carpool/cycles?scope_id=3"},
		{http.MethodGet, "/api/v1/admin/carpool/ledger?scope_id=3"},
		{http.MethodPost, "/api/v1/admin/users/42/carpool/terms?scope_id=3"},
		{http.MethodGet, "/api/v1/admin/carpool/reset-batches?scope_id=3"},
	} {
		bw := quotaRouteRequest(router, blocked.method, blocked.path, `{}`, "admin", "k")
		require.Equal(t, http.StatusBadRequest, bw.Code, blocked.path)
	}

	// 3. PUT /admin/carpool/users/:id/concurrency?scope_id=1|2|3
	w = quotaRouteRequest(router, http.MethodPut, "/api/v1/admin/carpool/users/42/concurrency", `{"concurrency":0}`, "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"user_id":42,"scope_id":1,"concurrency":0}`, string(quotaRouteData(t, w)))

	w = quotaRouteRequest(router, http.MethodPut, "/api/v1/admin/carpool/users/42/concurrency?scope_id=2", `{"concurrency":3}`, "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"user_id":42,"scope_id":2,"concurrency":3}`, string(quotaRouteData(t, w)))

	w = quotaRouteRequest(router, http.MethodPut, "/api/v1/admin/carpool/users/42/concurrency?scope_id=3", `{"concurrency":4}`, "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"user_id":42,"scope_id":3,"concurrency":4}`, string(quotaRouteData(t, w)))

	w = quotaRouteRequest(router, http.MethodPut, "/api/v1/admin/carpool/users/42/concurrency?scope_id=3", `{"concurrency":0}`, "admin", "")
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "INVALID_DUAL_CARPOOL_CONCURRENCY")

	// Non-admin rejected
	w = quotaRouteRequest(router, http.MethodPut, "/api/v1/admin/carpool/users/42/concurrency?scope_id=3", `{"concurrency":4}`, "user", "")
	require.Equal(t, http.StatusForbidden, w.Code)

	// 4. GET /admin/carpool/dual/terms -> empty items array (never null)
	w = quotaRouteRequest(router, http.MethodGet, "/api/v1/admin/carpool/dual/terms?user_id=42&status=active", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var dualList struct {
		Items json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &dualList))
	require.JSONEq(t, `[]`, string(dualList.Items))
	require.NotNil(t, repo.lastDualListInput.UserID)
	require.Equal(t, int64(42), *repo.lastDualListInput.UserID)
	require.Equal(t, "active", repo.lastDualListInput.Status)

	// 5. POST /admin/users/:id/carpool/dual/preview
	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/users/42/carpool/dual/preview", `{"plan_id":9,"starts_at":null}`, "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var preview domain.CarpoolDualTermPreview
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &preview))
	require.Equal(t, 3, preview.DefaultConcurrency)
	require.Equal(t, "350", preview.GPTPreview.Plan.WeeklyQuotaUSD.String())
	require.Equal(t, "350", preview.GeminiPreview.Plan.WeeklyQuotaUSD.String())

	// 6. POST /admin/users/:id/carpool/dual/terms
	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/users/42/carpool/dual/terms", `{"plan_id":9,"gpt_group_id":5,"gemini_group_id":6}`, "admin", "")
	require.Equal(t, http.StatusBadRequest, w.Code) // missing Idempotency-Key

	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/users/42/carpool/dual/terms", `{"plan_id":9,"gpt_group_id":5,"gemini_group_id":6}`, "admin", "dual-open-1")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, "open_dual_term", repo.lastDualCreate.Operation.Kind)
	require.Equal(t, int64(7), repo.lastDualCreate.ActorID)
	require.Equal(t, int64(5), repo.lastDualCreate.GPTGroupID)
	require.Equal(t, int64(6), repo.lastDualCreate.GeminiGroupID)

	// 7. POST /admin/carpool/dual/terms/:id/renew
	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/carpool/dual/terms/88/renew", `{"plan_id":9}`, "admin", "dual-renew-1")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, "renew_dual_term", repo.lastDualCreate.Operation.Kind)
	require.Equal(t, int64(88), repo.lastDualCreate.RenewFromDualID)

	// 8. POST /admin/carpool/dual/terms/:id/terminate
	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/carpool/dual/terms/88/terminate", `{"reason":"   "}`, "admin", "dual-term-bad")
	require.Equal(t, http.StatusBadRequest, w.Code)

	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/carpool/dual/terms/88/terminate", `{"reason":"manual stop","effective_at":null}`, "admin", "dual-term-1")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "terminate_dual_term", repo.lastDualTermOp.Kind)

	// 9. GET & POST /admin/carpool/dual/terms/:id/payments
	w = quotaRouteRequest(router, http.MethodGet, "/api/v1/admin/carpool/dual/terms/88/payments", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var payList struct {
		Items json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &payList))
	require.JSONEq(t, `[]`, string(payList.Items))

	w = quotaRouteRequest(router, http.MethodPost, "/api/v1/admin/carpool/dual/terms/88/payments",
		`{"amount_cny":"490.00","payment_kind":"payment","paid_at":"2026-12-17T12:00:00Z","channel":"wechat","external_order_no":null,"notes":null}`,
		"admin", "dual-pay-1")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, "dual_payment", repo.lastDualPayOp.Kind)
	require.Contains(t, string(quotaRouteData(t, w)), `"term_id":88`)
}

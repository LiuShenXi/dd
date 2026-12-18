package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type dualHandlerRepo struct {
	service.CarpoolRepositoryAPI
	now               time.Time
	dualPlan          domain.CarpoolPlan
	dualTerm          domain.CarpoolDualTerm
	lastConcUserID    int64
	lastConcScopeID   int64
	lastConcValue     int
	lastOpenParams    domain.CreateCarpoolDualTermParams
	lastTerminateOp   domain.CarpoolOperation
	lastPaymentOp     domain.CarpoolOperation
	lastPlanVersionIn domain.CarpoolPlan
}

func (r *dualHandlerRepo) DatabaseNow(context.Context) (time.Time, error) {
	return r.now, nil
}

func (r *dualHandlerRepo) GetPreviewPlan(ctx context.Context, _, planID int64) (*domain.CarpoolPlan, error) {
	if domain.CarpoolScope(ctx) != domain.CarpoolDualScopeID || planID != r.dualPlan.ID {
		return nil, service.ErrCarpoolNotFound
	}
	p := r.dualPlan
	return &p, nil
}

func (r *dualHandlerRepo) GetDualTerm(_ context.Context, id int64) (*domain.CarpoolDualTerm, error) {
	if id != r.dualTerm.ID {
		return nil, service.ErrCarpoolNotFound
	}
	t := r.dualTerm
	return &t, nil
}

func (r *dualHandlerRepo) UpdateUserCarpoolConcurrency(_ context.Context, userID, scopeID int64, concurrency int) (*domain.CarpoolUserConcurrencyResult, error) {
	r.lastConcUserID = userID
	r.lastConcScopeID = scopeID
	r.lastConcValue = concurrency
	return &domain.CarpoolUserConcurrencyResult{UserID: userID, ScopeID: scopeID, Concurrency: concurrency}, nil
}

func (r *dualHandlerRepo) CreateDualTerm(_ context.Context, params domain.CreateCarpoolDualTermParams) (*domain.CarpoolDualAdminTerm, error) {
	r.lastOpenParams = params
	userID := params.UserID
	if userID == 0 {
		userID = r.dualTerm.UserID
	}
	return &domain.CarpoolDualAdminTerm{
		ID:              101,
		UserID:          userID,
		PlanID:          r.dualPlan.ID,
		PlanSnapshot:    r.dualPlan.Snapshot(),
		GPTTermID:       201,
		GeminiTermID:    202,
		GPTGroupID:      params.GPTGroupID,
		GeminiGroupID:   params.GeminiGroupID,
		StartsAt:        r.now,
		ExpiresAt:       r.now.Add(28 * 24 * time.Hour),
		Status:          domain.CarpoolTermActive,
		PaymentNetCNY:   decimal.NewFromInt(490),
		UserConcurrency: 3,
		CreatedAt:       r.now,
	}, nil
}

func (r *dualHandlerRepo) TerminateDualTerm(_ context.Context, dualTermID, _ int64, _ string, _ *time.Time, op domain.CarpoolOperation) (*domain.CarpoolDualAdminTerm, error) {
	r.lastTerminateOp = op
	return &domain.CarpoolDualAdminTerm{
		ID:              dualTermID,
		UserID:          r.dualTerm.UserID,
		Status:          domain.CarpoolTermTerminated,
		PaymentNetCNY:   decimal.Zero,
		UserConcurrency: 3,
	}, nil
}

func (r *dualHandlerRepo) RecordDualPayment(_ context.Context, dualTermID, actorID int64, input domain.CarpoolPaymentInput, op domain.CarpoolOperation) (*domain.CarpoolPayment, error) {
	r.lastPaymentOp = op
	return &domain.CarpoolPayment{
		ID:          55,
		TermID:      dualTermID,
		AmountCNY:   input.AmountCNY,
		PaymentKind: input.PaymentKind,
		PaidAt:      input.PaidAt,
		Channel:     input.Channel,
		RecordedBy:  actorID,
		RecordedAt:  r.now,
	}, nil
}

func (r *dualHandlerRepo) CreatePlanVersion(_ context.Context, _ int64, next domain.CarpoolPlan, _ domain.CarpoolOperation) (*domain.CarpoolPlan, error) {
	r.lastPlanVersionIn = next
	next.ID = 99
	next.Code = "four_seat"
	next.DurationDays = 28
	next.CycleDays = 7
	next.Version = 2
	next.SyncedUserIDs = []int64{42, 43}
	return &next, nil
}

type recordingAuthInvalidator struct {
	userIDs []int64
}

func (a *recordingAuthInvalidator) InvalidateReleaseAuthCache(_ context.Context, userIDs []int64, _ []int64) error {
	a.userIDs = append(a.userIDs, userIDs...)
	return nil
}

func TestCarpoolUpdateUserConcurrencyHandlerValidationAndAuthInvalidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &dualHandlerRepo{}
	svc := service.NewCarpoolService(repo)
	inv := &recordingAuthInvalidator{}
	svc.SetAuthInvalidator(inv)
	h := NewCarpoolHandler(svc)

	run := func(scopeID int64, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPut, "/admin/carpool/users/42/concurrency", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req.WithContext(domain.WithCarpoolScope(req.Context(), scopeID))
		c.Params = gin.Params{{Key: "id", Value: "42"}}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		h.UpdateUserConcurrency(c)
		return w
	}

	// Missing field must not silently coerce to 0 (unlimited) on scope 1.
	w := run(domain.CarpoolGlobalScopeID, `{}`)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// Scope 1 allows 0 (unlimited), rejects negative.
	w = run(domain.CarpoolGlobalScopeID, `{"concurrency":-1}`)
	require.Equal(t, http.StatusBadRequest, w.Code)

	w = run(domain.CarpoolGlobalScopeID, `{"concurrency":0}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, int64(42), repo.lastConcUserID)
	require.Equal(t, domain.CarpoolGlobalScopeID, repo.lastConcScopeID)
	require.Equal(t, 0, repo.lastConcValue)

	// Scope 2 rejects 0 with INVALID_GEMINI_CARPOOL_CONCURRENCY, accepts positive.
	w = run(domain.CarpoolGeminiScopeID, `{"concurrency":0}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "INVALID_GEMINI_CARPOOL_CONCURRENCY")

	w = run(domain.CarpoolGeminiScopeID, `{"concurrency":5}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, domain.CarpoolGeminiScopeID, repo.lastConcScopeID)
	require.Equal(t, 5, repo.lastConcValue)

	// Scope 3 rejects 0 with INVALID_DUAL_CARPOOL_CONCURRENCY, accepts positive.
	w = run(domain.CarpoolDualScopeID, `{"concurrency":0}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "INVALID_DUAL_CARPOOL_CONCURRENCY")

	w = run(domain.CarpoolDualScopeID, `{"concurrency":4}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, domain.CarpoolDualScopeID, repo.lastConcScopeID)
	require.Equal(t, 4, repo.lastConcValue)
	require.Equal(t, []int64{42, 42, 42}, inv.userIDs)
}

func TestCarpoolDualHandlersRefreshAuthAndPreview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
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
	repo := &dualHandlerRepo{
		now:      now,
		dualPlan: plan,
		dualTerm: domain.CarpoolDualTerm{
			ID:           50,
			UserID:       42,
			PlanID:       9,
			PlanSnapshot: plan.Snapshot(),
			StartsAt:     now.Add(-10 * 24 * time.Hour),
			ExpiresAt:    now.Add(18 * 24 * time.Hour),
			Status:       domain.CarpoolTermActive,
		},
	}
	svc := service.NewCarpoolService(repo)
	inv := &recordingAuthInvalidator{}
	svc.SetAuthInvalidator(inv)
	h := NewCarpoolHandler(svc)

	// Preview renewal sets starts_at to previous expires_at.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/admin/users/42/carpool/dual/preview", strings.NewReader(`{"plan_id":9,"renew_from_dual_term_id":50}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "42"}}
	h.PreviewDual(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var prevResp struct {
		Data domain.CarpoolDualTermPreview `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &prevResp))
	require.Equal(t, 3, prevResp.Data.DefaultConcurrency)
	require.True(t, prevResp.Data.StartsAt.Equal(repo.dualTerm.ExpiresAt))
	require.True(t, prevResp.Data.GPTPreview.Plan.WeeklyQuotaUSD.Equal(decimal.NewFromInt(350)))
	require.True(t, prevResp.Data.GeminiPreview.Plan.WeeklyQuotaUSD.Equal(decimal.NewFromInt(350)))

	// OpenDual & TerminateDual both refresh auth cache.
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/admin/users/42/carpool/dual/terms", strings.NewReader(`{"plan_id":9,"gpt_group_id":5,"gemini_group_id":6}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "open-dual-1")
	c.Params = gin.Params{{Key: "id", Value: "42"}}
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	h.OpenDual(c)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, "open_dual_term", repo.lastOpenParams.Operation.Kind)

	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/admin/carpool/dual/terms/50/terminate", strings.NewReader(`{"reason":"customer request"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "term-dual-1")
	c.Params = gin.Params{{Key: "id", Value: "50"}}
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	h.TerminateDual(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "terminate_dual_term", repo.lastTerminateOp.Kind)
	require.Equal(t, []int64{42, 42}, inv.userIDs)
}

func TestCarpoolPlanVersionReturnsOnlySyncCountAndRefreshesAffectedUsers(t *testing.T) {
	svc := service.NewCarpoolService(&dualHandlerRepo{})
	inv := &recordingAuthInvalidator{}
	svc.SetAuthInvalidator(inv)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/admin/carpool/plans/9/versions", strings.NewReader(`{"default_concurrency":5,"enabled":true}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "test-plan-version")
	c.Params = gin.Params{{Key: "id", Value: "9"}}
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	NewCarpoolHandler(svc).CreatePlanVersion(c)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, []int64{42, 43}, inv.userIDs)
	require.Contains(t, w.Body.String(), `"synced_user_count":2`)
	require.Contains(t, w.Body.String(), `"default_concurrency":5`)
	require.NotContains(t, w.Body.String(), "SyncedUserIDs")
	require.NotContains(t, w.Body.String(), "changed_users")
}

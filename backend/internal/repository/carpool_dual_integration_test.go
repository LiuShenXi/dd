//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestCarpoolDualMigration258IdempotentAndSeeds(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()

	// Model pre-258 schema in an isolated schema inside a rolled-back transaction so
	// current_schema() matches and every DDL/backfill statement in migration 258 runs for real.
	_, err = tx.ExecContext(ctx, `
		CREATE SCHEMA mig258_test;
		SET LOCAL search_path TO mig258_test;

		CREATE TABLE carpool_plans (
			id BIGSERIAL PRIMARY KEY,
			scope_id BIGINT NOT NULL DEFAULT 1 CHECK (scope_id IN (1, 2)),
			code VARCHAR(32) NOT NULL,
			name VARCHAR(100) NOT NULL,
			list_price_cny NUMERIC(20,2) NOT NULL,
			weekly_quota_usd NUMERIC(20,8) NOT NULL,
			duration_days INTEGER NOT NULL DEFAULT 28,
			cycle_days INTEGER NOT NULL DEFAULT 7,
			boost_ratio NUMERIC(10,8) NOT NULL DEFAULT 0.10000000,
			boost_count INTEGER NOT NULL DEFAULT 2,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			version INTEGER NOT NULL DEFAULT 1,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE (scope_id, code, version)
		);

		CREATE TABLE users (
			id BIGSERIAL PRIMARY KEY,
			email TEXT NOT NULL DEFAULT ''
		);

		CREATE TABLE groups (
			id BIGSERIAL PRIMARY KEY
		);

		CREATE TABLE carpool_terms (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id),
			scope_id BIGINT NOT NULL,
			plan_id BIGINT NOT NULL REFERENCES carpool_plans(id),
			plan_snapshot JSONB NOT NULL,
			status VARCHAR(24) NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL
		);

		INSERT INTO carpool_plans(scope_id,code,name,list_price_cny,weekly_quota_usd,duration_days,cycle_days,boost_ratio,boost_count,enabled,version) VALUES
			(1,'four_seat','Four-seat',350,500,28,7,0.10,2,TRUE,2),
			(1,'three_seat','Three-seat',455,650,28,7,0.10,2,TRUE,2),
			(1,'two_seat','Two-seat',695,1000,28,7,0.10,2,TRUE,2),
			(2,'four_seat','Four-seat',350,500,28,7,0.10,2,TRUE,1),
			(2,'three_seat','Three-seat',455,650,28,7,0.10,2,TRUE,1),
			(2,'two_seat','Two-seat',695,1000,28,7,0.10,2,TRUE,1);

		INSERT INTO users(id, email) VALUES (1001, 'gem3@example.com'), (1002, 'gem4@example.com');
		INSERT INTO carpool_terms(user_id, scope_id, plan_id, plan_snapshot, status, expires_at)
		SELECT 1001, 2, id, '{"code":"three_seat"}'::jsonb, 'active', NOW() + INTERVAL '14 days'
		  FROM carpool_plans WHERE scope_id=2 AND code='three_seat' LIMIT 1;
		INSERT INTO carpool_terms(user_id, scope_id, plan_id, plan_snapshot, status, expires_at)
		SELECT 1002, 2, id, '{"code":"four_seat"}'::jsonb, 'pending', NOW() + INTERVAL '28 days'
		  FROM carpool_plans WHERE scope_id=2 AND code='four_seat' LIMIT 1;
	`)
	require.NoError(t, err)

	migrationSQL, err := migrations.FS.ReadFile("258_dual_carpool_and_concurrency.sql")
	require.NoError(t, err)

	// First run
	_, err = tx.ExecContext(ctx, string(migrationSQL))
	require.NoError(t, err)

	var dualSummary string
	require.NoError(t, tx.QueryRowContext(ctx, `
		SELECT string_agg(code || ':' || list_price_cny::int::text || '/' || weekly_quota_usd::int::text || '/' || default_concurrency::text, ',' ORDER BY weekly_quota_usd)
		  FROM carpool_plans WHERE scope_id = 3 AND enabled
	`).Scan(&dualSummary))
	require.Equal(t, "four_seat:490/350/3,three_seat:637/455/4,two_seat:973/700/4", dualSummary)

	var gptConcs string
	require.NoError(t, tx.QueryRowContext(ctx, `
		SELECT string_agg(default_concurrency::text, ',' ORDER BY weekly_quota_usd)
		  FROM carpool_plans WHERE scope_id = 1
	`).Scan(&gptConcs))
	require.Equal(t, "2,3,3", gptConcs)

	var u1001, u1002 int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT gemini_carpool_concurrency FROM users WHERE id = 1001`).Scan(&u1001))
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT gemini_carpool_concurrency FROM users WHERE id = 1002`).Scan(&u1002))
	require.Equal(t, 3, u1001)
	require.Equal(t, 2, u1002)

	// Simulate admin edit then replay migration: edits must NOT be overwritten.
	_, err = tx.ExecContext(ctx, `UPDATE carpool_plans SET default_concurrency = 9 WHERE scope_id = 3 AND code = 'four_seat'`)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `UPDATE users SET gemini_carpool_concurrency = 8 WHERE id = 1001`)
	require.NoError(t, err)

	_, err = tx.ExecContext(ctx, string(migrationSQL))
	require.NoError(t, err)

	var preservedPlanConc, preservedUserConc int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT default_concurrency FROM carpool_plans WHERE scope_id = 3 AND code = 'four_seat'`).Scan(&preservedPlanConc))
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT gemini_carpool_concurrency FROM users WHERE id = 1001`).Scan(&preservedUserConc))
	require.Equal(t, 9, preservedPlanConc)
	require.Equal(t, 8, preservedUserConc)
}

func TestCarpoolSingleSideAutoConcurrencyAndManualOverride(t *testing.T) {
	ctx := context.Background()
	gemCtx := domain.WithCarpoolScope(ctx, domain.CarpoolGeminiScopeID)
	dualCtx := domain.WithCarpoolScope(ctx, domain.CarpoolDualScopeID)

	repo, userID, gptGroupID, gptFourID := newSyntheticCarpoolTermDependencies(t)
	_, err := integrationDB.ExecContext(ctx, `UPDATE groups SET subscription_type='standard',platform='openai' WHERE id=$1`, gptGroupID)
	require.NoError(t, err)

	client := testEntClient(t)
	geminiGroup := mustCreateGroup(t, client, &service.Group{Name: "gem-conc-" + uuid.NewString(), Platform: service.PlatformGemini})
	admin := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	svc := service.NewCarpoolService(repo)

	gptPlans, err := svc.Plans(ctx)
	require.NoError(t, err)
	var gptThreeID int64
	for _, p := range gptPlans {
		if p.Code == "three_seat" {
			gptThreeID = p.ID
		}
	}
	require.NotZero(t, gptThreeID)

	gemPlans, err := svc.Plans(gemCtx)
	require.NoError(t, err)
	var gemFourID, gemThreeID int64
	for _, p := range gemPlans {
		switch p.Code {
		case "four_seat":
			gemFourID = p.ID
		case "three_seat":
			gemThreeID = p.ID
		}
	}
	require.NotZero(t, gemFourID)
	require.NotZero(t, gemThreeID)

	// Open GPT four_seat -> users.concurrency = 2
	gptTerm, err := svc.Open(ctx, userID, admin.ID, service.CarpoolOpenInput{PlanID: gptFourID, GroupID: gptGroupID, Mode: "new"}, uuid.NewString())
	require.NoError(t, err)
	var gptConc int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT concurrency FROM users WHERE id=$1`, userID).Scan(&gptConc))
	require.Equal(t, 2, gptConc)

	gptAdminTerms, total, err := svc.Terms(ctx, domain.CarpoolTermFilters{UserID: &userID})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.NotNil(t, gptAdminTerms[0].UserConcurrency)
	require.Equal(t, 2, *gptAdminTerms[0].UserConcurrency)
	require.Nil(t, gptAdminTerms[0].DualTermID)

	// Renew GPT upgrading to three_seat -> users.concurrency = 3
	_, err = svc.Renew(ctx, gptTerm.ID, admin.ID, service.CarpoolRenewInput{PlanID: gptThreeID}, uuid.NewString())
	require.NoError(t, err)
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT concurrency FROM users WHERE id=$1`, userID).Scan(&gptConc))
	require.Equal(t, 3, gptConc)

	// Open Gemini four_seat -> users.gemini_carpool_concurrency = 2
	gemTerm, err := svc.Open(gemCtx, userID, admin.ID, service.CarpoolOpenInput{PlanID: gemFourID, GroupID: geminiGroup.ID, Mode: "new"}, uuid.NewString())
	require.NoError(t, err)
	var gemConc int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT gemini_carpool_concurrency FROM users WHERE id=$1`, userID).Scan(&gemConc))
	require.Equal(t, 2, gemConc)

	// Renew Gemini upgrading to three_seat -> users.gemini_carpool_concurrency = 3
	_, err = svc.Renew(gemCtx, gemTerm.ID, admin.ID, service.CarpoolRenewInput{PlanID: gemThreeID}, uuid.NewString())
	require.NoError(t, err)
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT gemini_carpool_concurrency FROM users WHERE id=$1`, userID).Scan(&gemConc))
	require.Equal(t, 3, gemConc)

	// Manual user concurrency overrides across all 3 scopes + auth cache outbox check.
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: userID, GroupID: &gptGroupID, Key: "sk-conc-" + uuid.NewString()})
	_, err = integrationDB.ExecContext(ctx, `DELETE FROM auth_cache_invalidation_outbox WHERE cache_key = encode(sha256(convert_to($1,'UTF8')),'hex')`, key.Key)
	require.NoError(t, err)

	res, err := svc.UpdateUserConcurrency(ctx, userID, admin.ID, 6)
	require.NoError(t, err)
	require.Equal(t, &domain.CarpoolUserConcurrencyResult{UserID: userID, ScopeID: 1, Concurrency: 6}, res)

	res, err = svc.UpdateUserConcurrency(gemCtx, userID, admin.ID, 7)
	require.NoError(t, err)
	require.Equal(t, &domain.CarpoolUserConcurrencyResult{UserID: userID, ScopeID: 2, Concurrency: 7}, res)

	res, err = svc.UpdateUserConcurrency(dualCtx, userID, admin.ID, 8)
	require.NoError(t, err)
	require.Equal(t, &domain.CarpoolUserConcurrencyResult{UserID: userID, ScopeID: 3, Concurrency: 8}, res)

	var c1, c2, c3 int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT concurrency, gemini_carpool_concurrency, dual_carpool_concurrency FROM users WHERE id=$1`, userID).Scan(&c1, &c2, &c3))
	require.Equal(t, 6, c1)
	require.Equal(t, 7, c2)
	require.Equal(t, 8, c3)

	var outboxCount int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM auth_cache_invalidation_outbox WHERE cache_key = encode(sha256(convert_to($1,'UTF8')),'hex')`, key.Key).Scan(&outboxCount))
	require.GreaterOrEqual(t, outboxCount, 3)
}

func TestCarpoolDualLifecycleAndIsolation(t *testing.T) {
	ctx := context.Background()
	gemCtx := domain.WithCarpoolScope(ctx, domain.CarpoolGeminiScopeID)
	dualCtx := domain.WithCarpoolScope(ctx, domain.CarpoolDualScopeID)

	repo, userID, gptGroupID, gptFourID := newSyntheticCarpoolTermDependencies(t)
	_, err := integrationDB.ExecContext(ctx, `UPDATE groups SET subscription_type='standard',platform='openai' WHERE id=$1`, gptGroupID)
	require.NoError(t, err)

	client := testEntClient(t)
	geminiGroup := mustCreateGroup(t, client, &service.Group{Name: "dual-gem-" + uuid.NewString(), Platform: service.PlatformGemini})
	admin := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	svc := service.NewCarpoolService(repo)

	dualPlans, err := svc.Plans(dualCtx)
	require.NoError(t, err)
	require.NotEmpty(t, dualPlans)
	var dualFour, dualThree, dualTwo domain.CarpoolPlan
	for _, p := range dualPlans {
		switch p.Code {
		case "four_seat":
			dualFour = p
		case "three_seat":
			dualThree = p
		case "two_seat":
			dualTwo = p
		}
	}
	require.NotZero(t, dualFour.ID)
	require.NotZero(t, dualThree.ID)
	require.Equal(t, 2, dualFour.DefaultConcurrency)
	require.Equal(t, 2, dualThree.DefaultConcurrency)
	require.Equal(t, 3, dualTwo.DefaultConcurrency)

	// Preview dual opening.
	preview, err := svc.PreviewDual(ctx, userID, service.CarpoolDualPreviewInput{PlanID: dualFour.ID})
	require.NoError(t, err)
	require.Equal(t, dualFour.DefaultConcurrency, preview.DefaultConcurrency)
	require.True(t, preview.GPTPreview.Plan.WeeklyQuotaUSD.Equal(dualFour.WeeklyQuotaUSD))
	require.True(t, preview.GeminiPreview.Plan.WeeklyQuotaUSD.Equal(dualFour.WeeklyQuotaUSD))

	// Open dual four_seat with payment.
	openKey := uuid.NewString()
	openInput := service.CarpoolDualOpenInput{
		PlanID:        dualFour.ID,
		GPTGroupID:    gptGroupID,
		GeminiGroupID: geminiGroup.ID,
		Payment: &domain.CarpoolPaymentInput{
			AmountCNY:   decimal.NewFromInt(490),
			PaymentKind: "payment",
			PaidAt:      time.Now().UTC(),
			Channel:     "wechat",
		},
	}
	dualTerm, err := svc.OpenDual(ctx, userID, admin.ID, openInput, openKey)
	require.NoError(t, err)
	require.NotZero(t, dualTerm.ID)
	require.NotZero(t, dualTerm.GPTTermID)
	require.NotZero(t, dualTerm.GeminiTermID)
	require.Equal(t, domain.CarpoolTermActive, dualTerm.Status)
	require.Equal(t, dualFour.DefaultConcurrency, dualTerm.UserConcurrency)
	require.True(t, dualTerm.PaymentNetCNY.Equal(decimal.NewFromInt(490)))
	require.NotNil(t, dualTerm.GPTTerm)
	require.NotNil(t, dualTerm.GeminiTerm)

	// Verify auto-concurrency written on users.dual_carpool_concurrency.
	var dualConc int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT dual_carpool_concurrency FROM users WHERE id=$1`, userID).Scan(&dualConc))
	require.Equal(t, dualFour.DefaultConcurrency, dualConc)

	// Idempotent replay returns exact same dual term; payload change conflicts.
	replayed, err := svc.OpenDual(ctx, userID, admin.ID, openInput, openKey)
	require.NoError(t, err)
	require.Equal(t, dualTerm.ID, replayed.ID)
	changedInput := openInput
	changedInput.PlanID = dualThree.ID
	_, err = svc.OpenDual(ctx, userID, admin.ID, changedInput, openKey)
	require.ErrorIs(t, err, service.ErrCarpoolIdempotencyConflict)

	// User details returns BOTH sides cleanly.
	gptDetails, err := svc.Details(ctx, userID)
	require.NoError(t, err)
	require.True(t, gptDetails.HasGemini)
	require.NotNil(t, gptDetails.Quota)
	require.True(t, gptDetails.Quota.AvailableUSD.Equal(dualFour.WeeklyQuotaUSD))

	gemDetails, err := svc.Details(gemCtx, userID)
	require.NoError(t, err)
	require.NotNil(t, gemDetails.Quota)
	require.True(t, gemDetails.Quota.AvailableUSD.Equal(dualFour.WeeklyQuotaUSD))

	// Single-side terms list shows dual_term_id link and does NOT double-count dual payment.
	for _, sc := range []context.Context{ctx, gemCtx} {
		terms, total, listErr := svc.Terms(sc, domain.CarpoolTermFilters{UserID: &userID})
		require.NoError(t, listErr)
		require.EqualValues(t, 1, total)
		require.NotNil(t, terms[0].DualTermID)
		require.Equal(t, dualTerm.ID, *terms[0].DualTermID)
		require.True(t, terms[0].PaymentNetCNY.IsZero())
	}

	// Single-side open during active dual must fail with overlap.
	_, err = svc.Open(ctx, userID, admin.ID, service.CarpoolOpenInput{PlanID: gptFourID, GroupID: gptGroupID, Mode: "new"}, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolOverlap)

	// Record refund on dual term and list payments + dual terms.
	refund, err := svc.RecordDualPayment(ctx, dualTerm.ID, admin.ID, domain.CarpoolPaymentInput{
		AmountCNY:   decimal.NewFromInt(50),
		PaymentKind: "refund",
		PaidAt:      time.Now().UTC(),
		Channel:     "wechat",
	}, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, dualTerm.ID, refund.TermID)

	dualPayments, payTotal, err := svc.DualPayments(ctx, dualTerm.ID, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 2, payTotal)
	require.Len(t, dualPayments, 2)

	dualList, listTotal, err := svc.DualTerms(ctx, domain.CarpoolDualTermFilters{UserID: &userID, Status: domain.CarpoolTermActive})
	require.NoError(t, err)
	require.EqualValues(t, 1, listTotal)
	require.Len(t, dualList, 1)
	require.True(t, dualList[0].PaymentNetCNY.Equal(decimal.NewFromInt(440)))
	require.NotNil(t, dualList[0].GPTTerm)
	require.NotNil(t, dualList[0].GPTTerm.CurrentCycle)
	require.NotNil(t, dualList[0].GeminiTerm)
	require.NotNil(t, dualList[0].GeminiTerm.CurrentCycle)

	policyRepo := NewClaudeConcurrencyPolicyRepository(integrationDB).(service.CarpoolConcurrencyPolicyRepository)
	testDualConcurrencyScopes(t, policyRepo, userID)

	// Renewal follows the concurrency value of the selected tier.
	renewPreview, err := svc.PreviewDual(ctx, userID, service.CarpoolDualPreviewInput{
		PlanID:              dualThree.ID,
		RenewFromDualTermID: dualTerm.ID,
	})
	require.NoError(t, err)
	require.True(t, renewPreview.StartsAt.Equal(dualTerm.ExpiresAt))
	require.Equal(t, dualThree.DefaultConcurrency, renewPreview.DefaultConcurrency)

	renewed, err := svc.RenewDual(ctx, dualTerm.ID, admin.ID, service.CarpoolDualRenewInput{PlanID: dualThree.ID}, uuid.NewString())
	require.NoError(t, err)
	require.True(t, renewed.StartsAt.Equal(dualTerm.ExpiresAt))
	require.Equal(t, dualThree.DefaultConcurrency, renewed.UserConcurrency)
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT dual_carpool_concurrency FROM users WHERE id=$1`, userID).Scan(&dualConc))
	require.Equal(t, dualThree.DefaultConcurrency, dualConc)

	// Terminate active dual term -> closes dual term AND both GPT & Gemini terms + cycles atomically.
	terminated, err := svc.TerminateDual(ctx, dualTerm.ID, admin.ID, service.CarpoolTerminateInput{Reason: "test terminate"}, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermTerminated, terminated.Status)
	require.Equal(t, domain.CarpoolTermTerminated, terminated.GPTTerm.Status)
	require.Equal(t, domain.CarpoolTermTerminated, terminated.GeminiTerm.Status)

	var closedCycles int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM carpool_cycles WHERE term_id IN ($1,$2) AND state='closing'`, dualTerm.GPTTermID, dualTerm.GeminiTermID).Scan(&closedCycles))
	require.Equal(t, 2, closedCycles)

	// After terminating the active dual term, policy falls back to the original single-product scopes.
	var openaiScope, geminiScope service.UserConcurrencyScope
	require.NoError(t, policyRepo.WithCarpoolConcurrencyLimit(ctx, userID, service.PlatformOpenAI, 2, 3, func(_ context.Context, scope service.UserConcurrencyScope, _ int) error {
		openaiScope = scope
		return nil
	}))
	require.NoError(t, policyRepo.WithCarpoolConcurrencyLimit(ctx, userID, service.PlatformGemini, 2, 3, func(_ context.Context, scope service.UserConcurrencyScope, _ int) error {
		geminiScope = scope
		return nil
	}))
	require.Equal(t, service.UserConcurrencyLegacy, openaiScope)
	require.Equal(t, service.UserConcurrencyGeminiCarpool, geminiScope)
}

// Exercise the SQL policy and the actual lease Lua scripts together. A slot on
// one side must not count towards, or be borrowed by, the other side.
func testDualConcurrencyScopes(t *testing.T, policy service.CarpoolConcurrencyPolicyRepository, userID int64) {
	t.Helper()
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer rdb.Close()
	cache := NewConcurrencyCache(rdb, 0, 0).(*concurrencyCache)
	defer cache.CloseScopeCache()
	limiter := service.NewConcurrencyService(cache)
	limiter.ConfigureCarpoolConcurrency(policy, 9, 8)

	acquire := func(platform string) *service.UserScopeLease {
		t.Helper()
		l, legacy, err := limiter.AcquireCarpoolUserLease(ctx, userID, platform, 0, nil)
		require.NoError(t, err)
		require.False(t, legacy)
		require.NotNil(t, l)
		return l
	}
	full := func(platform string) {
		t.Helper()
		l, legacy, err := limiter.AcquireCarpoolUserLease(ctx, userID, platform, 0, nil)
		require.ErrorIs(t, err, service.ErrCarpoolConcurrencyWaitTimeout)
		require.False(t, legacy)
		require.Nil(t, l)
	}
	check := func(scope service.UserConcurrencyScope, active, waiting int) {
		t.Helper()
		stats, err := cache.GetScopeStats(ctx, scope, userID)
		require.NoError(t, err)
		require.Equal(t, active, stats.Active)
		require.Equal(t, waiting, stats.Waiting)
	}
	setLimit := func(limit int) {
		t.Helper()
		_, err := integrationDB.ExecContext(ctx, `UPDATE users SET dual_carpool_concurrency=$1 WHERE id=$2`, limit, userID)
		require.NoError(t, err)
	}
	// Older workers use this scope during the blue-green overlap.
	_, err := integrationDB.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES ('carpool_dual_concurrency_mode','shared')`)
	require.NoError(t, err)
	clearMode := func() {
		_, err := integrationDB.ExecContext(ctx, `DELETE FROM settings WHERE key='carpool_dual_concurrency_mode'`)
		require.NoError(t, err)
	}
	defer clearMode()
	before := acquire(service.PlatformOpenAI)
	defer before.Release()
	during := acquire(service.PlatformGemini)
	defer during.Release()
	full(service.PlatformGemini)
	check(service.UserConcurrencyDualCarpool, 2, 0)
	before.Release()
	during.Release()
	clearMode()

	for _, limit := range []int{2, 3} {
		setLimit(limit)
		var gpt, gemini []*service.UserScopeLease
		for range limit {
			l := acquire(service.PlatformOpenAI)
			defer l.Release()
			gpt = append(gpt, l)
		}
		full(service.PlatformOpenAI)
		for range limit {
			l := acquire(service.PlatformGemini)
			defer l.Release()
			gemini = append(gemini, l)
		}
		full(service.PlatformGemini)
		check(service.UserConcurrencyDualGPT, limit, 0)
		check(service.UserConcurrencyDualGemini, limit, 0)
		check(service.UserConcurrencyDualCarpool, 0, 0)
		check(service.UserConcurrencyGeminiCarpool, 0, 0)

		gemini[0].Release()
		full(service.PlatformOpenAI)
		promoted, legacy, err := limiter.AcquireCarpoolUserLease(ctx, userID, service.PlatformOpenAI, 2*time.Second, func() error {
			check(service.UserConcurrencyDualGPT, limit, 1)
			check(service.UserConcurrencyDualGemini, limit-1, 0)
			gpt[0].Release()
			return nil
		})
		require.NoError(t, err)
		require.False(t, legacy)
		check(service.UserConcurrencyDualGPT, limit, 0)
		promoted.Release()
		for _, l := range append(gpt, gemini...) {
			l.Release()
		}
		check(service.UserConcurrencyDualGPT, 0, 0)
		check(service.UserConcurrencyDualGemini, 0, 0)
	}
}

func TestCarpoolPlanConcurrencySync(t *testing.T) {
	ctx := context.Background()
	gem := domain.WithCarpoolScope(ctx, domain.CarpoolGeminiScopeID)
	dual := domain.WithCarpoolScope(ctx, domain.CarpoolDualScopeID)
	repo, member, gptGroup, _ := newSyntheticCarpoolTermDependencies(t)
	client := testEntClient(t)
	admin := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	gemGroup := mustCreateGroup(t, client, &service.Group{Name: uuid.NewString(), Platform: service.PlatformGemini})
	_, err := integrationDB.ExecContext(ctx, "UPDATE groups SET subscription_type='standard',platform='openai' WHERE id=$1", gptGroup)
	require.NoError(t, err)
	svc := service.NewCarpoolService(repo)
	// Same tier code and same defaults across three products to expose scope leaks.
	code := "sync-" + uuid.NewString()[:8]
	createPlan := func(scope context.Context, tier string) int64 {
		var id int64
		require.NoError(t, integrationDB.QueryRowContext(ctx, `
			INSERT INTO carpool_plans(scope_id,code,name,list_price_cny,weekly_quota_usd,default_concurrency)
			VALUES ($1,$2,$2,350,500,2) RETURNING id`, domain.CarpoolScope(scope), tier).Scan(&id))
		return id
	}
	gptID, gemID, dualID := createPlan(ctx, code), createPlan(gem, code), createPlan(dual, code)
	open := func(scope context.Context, user, plan, group int64) int64 {
		term, err := svc.Open(scope, user, admin.ID, service.CarpoolOpenInput{PlanID: plan, GroupID: group, Mode: "new"}, uuid.NewString())
		require.NoError(t, err)
		return term.ID
	}
	termID := open(ctx, member, gptID, gptGroup)
	open(gem, member, gemID, gemGroup.ID)
	_, dualMember, _, _ := newSyntheticCarpoolTermDependencies(t)
	_, err = svc.OpenDual(ctx, dualMember, admin.ID, service.CarpoolDualOpenInput{PlanID: dualID, GPTGroupID: gptGroup, GeminiGroupID: gemGroup.ID}, uuid.NewString())
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, "UPDATE users SET concurrency=2,gemini_carpool_concurrency=2 WHERE id=$1", dualMember)
	require.NoError(t, err)
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: member, GroupID: &gptGroup, Key: "sk-sync-" + uuid.NewString()})
	outbox := func() int {
		var count int
		require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT count(*) FROM auth_cache_invalidation_outbox WHERE cache_key=encode(sha256(convert_to($1,'UTF8')),'hex')", key.Key).Scan(&count))
		return count
	}
	limits := func(id int64) [3]int {
		var v [3]int
		require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT concurrency,gemini_carpool_concurrency,coalesce(dual_carpool_concurrency,0) FROM users WHERE id=$1", id).Scan(&v[0], &v[1], &v[2]))
		return v
	}
	for _, kind := range []string{"manual", "other", "expired", "terminated", "future"} {
		_, id, _, _ := newSyntheticCarpoolTermDependencies(t)
		plan := gptID
		if kind == "other" {
			plan = createPlan(ctx, code+"-other")
		}
		term := open(ctx, id, plan, gptGroup)
		switch kind {
		case "manual":
			_, err = svc.UpdateUserConcurrency(ctx, id, admin.ID, 8)
		case "expired":
			_, err = integrationDB.ExecContext(ctx, "UPDATE carpool_terms SET starts_at=now()-interval '2 days',expires_at=now()-interval '1 day' WHERE id=$1", term)
		case "terminated":
			_, err = integrationDB.ExecContext(ctx, "UPDATE carpool_terms SET status='terminated',terminated_at=now() WHERE id=$1", term)
		case "future":
			_, err = integrationDB.ExecContext(ctx, "UPDATE carpool_terms SET status='pending',starts_at=now()+interval '1 day' WHERE id=$1", term)
		}
		require.NoError(t, err)
	}
	save := func(scope context.Context, plan int64, limit int, key string, expected ...int64) int64 {
		t.Helper()
		next, err := svc.CreatePlanVersion(scope, plan, admin.ID, service.CarpoolPlanVersionInput{
			ListPriceCNY: decimal.NewFromInt(360), WeeklyQuotaUSD: decimal.NewFromInt(550),
			BoostRatio: decimal.New(1, -1), BoostCount: 2, Enabled: true, DefaultConcurrency: limit,
		}, key)
		require.NoError(t, err)
		require.ElementsMatch(t, expected, next.SyncedUserIDs)
		return next.ID
	}
	before := outbox()
	priceOnly := save(ctx, gptID, 2, uuid.NewString())
	require.Equal(t, before, outbox())
	op := uuid.NewString()
	changed := save(ctx, priceOnly, 4, op, member)
	require.Greater(t, outbox(), before)
	require.Equal(t, [3]int{4, 2, 0}, limits(member))
	save(gem, gemID, 5, uuid.NewString(), member)
	require.Equal(t, [3]int{4, 5, 0}, limits(member))
	require.Equal(t, [3]int{2, 2, 2}, limits(dualMember))
	save(dual, dualID, 6, uuid.NewString(), dualMember)
	require.Equal(t, [3]int{2, 2, 6}, limits(dualMember))
	latest := save(ctx, changed, 3, uuid.NewString(), member)
	require.Equal(t, [3]int{3, 5, 0}, limits(member))
	require.Equal(t, changed, save(ctx, priceOnly, 4, op, member))
	require.Equal(t, [3]int{3, 5, 0}, limits(member))
	_, err = svc.UpdateUserConcurrency(ctx, member, admin.ID, 0)
	require.NoError(t, err)
	save(ctx, latest, 7, uuid.NewString())
	require.Equal(t, [3]int{0, 5, 0}, limits(member))
	original, err := repo.GetTerm(ctx, termID)
	require.NoError(t, err)
	require.Equal(t, gptID, original.PlanID)
	require.Equal(t, 2, original.PlanSnapshot.DefaultConcurrency)
	require.True(t, original.PlanSnapshot.WeeklyQuotaUSD.Equal(decimal.NewFromInt(500)))
}

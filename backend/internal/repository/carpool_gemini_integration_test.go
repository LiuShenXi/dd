//go:build integration

package repository

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestCarpoolGeminiAndGPTIndependent(t *testing.T) {
	ctx := context.Background()
	gem := domain.WithCarpoolScope(ctx, domain.CarpoolGeminiScopeID)
	repo, userID, groupID, gptPlan := newSyntheticCarpoolTermDependencies(t)
	_, err := integrationDB.ExecContext(ctx, `UPDATE groups SET subscription_type='standard',platform='openai' WHERE id=$1`, groupID)
	require.NoError(t, err)
	client := testEntClient(t)
	group := mustCreateGroup(t, client, &service.Group{Name: uuid.NewString(), Platform: service.PlatformGemini})
	admin := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	svc := service.NewCarpoolService(repo)
	plans, err := svc.Plans(gem)
	require.NoError(t, err)
	require.NotEmpty(t, plans)
	plan := plans[0]
	require.NotEqual(t, gptPlan, plan.ID)
	gpt, err := svc.Open(ctx, userID, admin.ID, service.CarpoolOpenInput{PlanID: gptPlan, GroupID: groupID, Mode: "new"}, uuid.NewString())
	require.NoError(t, err)
	gptKey := mustCreateApiKey(t, client, &service.APIKey{UserID: userID, GroupID: &groupID, Key: "sk-test-" + uuid.NewString()})
	input := service.CarpoolOpenInput{PlanID: plan.ID, GroupID: group.ID, Mode: "new"}
	_, err = svc.Open(ctx, userID, admin.ID, input, uuid.NewString())
	require.Error(t, err)
	_, err = svc.Open(gem, userID, admin.ID, service.CarpoolOpenInput{PlanID: plan.ID, GroupID: groupID, Mode: "new"}, uuid.NewString())
	require.Error(t, err)
	term, err := svc.Open(gem, userID, admin.ID, input, uuid.NewString())
	require.NoError(t, err)
	require.NotEqual(t, gpt.ID, term.ID)
	_, err = svc.Open(gem, userID, admin.ID, input, uuid.NewString())
	require.Error(t, err)
	gemKey := mustCreateApiKey(t, client, &service.APIKey{UserID: userID, GroupID: &group.ID, Key: "sk-test-" + uuid.NewString()})
	keys := NewAPIKeyRepository(client, integrationDB)
	for _, key := range []*service.APIKey{gptKey, gemKey} {
		projected, err := keys.GetByKeyForAuth(ctx, key.Key)
		require.NoError(t, err)
		require.True(t, projected.Group.IsCarpoolType())
		require.ElementsMatch(t, []int64{groupID, group.ID}, projected.User.AllowedGroups)
	}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	keyService := service.NewAPIKeyService(keys, nil, nil, nil, nil, nil, cfg)
	router := gin.New()
	router.POST("/test", middleware.APIKeyAuthWithSubscriptionGoogle(keyService, nil, cfg), func(c *gin.Context) { c.Status(204) })
	req := httptest.NewRequest(http.MethodPost, "/test", nil)
	req.Header.Set("x-goog-api-key", gemKey.Key)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	require.Equal(t, 204, resp.Code)
	snap, err := repo.Admit(ctx, userID, gemKey.ID, group.ID, uuid.NewString(), time.Now())
	require.NoError(t, err)
	require.Equal(t, term.ID, snap.TermID)
	cost := decimal.NewFromInt(11)
	require.NoError(t, repo.PersistKnownUsage(ctx, *snap, cost, []byte(`{"usage":11}`)))
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = repo.ApplyUsageDebitTx(ctx, tx, &domain.CarpoolUsageDebit{Snapshot: *snap, ActualCostUSD: cost, EventKey: uuid.NewString()})
	require.NoError(t, err)
	require.NoError(t, repo.MarkBillingSettledTx(ctx, tx, snap.BillingRequestID, cost))
	require.NoError(t, tx.Commit())
	before, err := svc.Details(ctx, userID)
	require.NoError(t, err)
	require.True(t, before.HasGemini)
	after, err := svc.Details(gem, userID)
	require.NoError(t, err)
	require.True(t, plan.WeeklyQuotaUSD.Sub(cost).Equal(after.Quota.AvailableUSD))
	require.True(t, before.Usage.TotalUsedUSD.IsZero())
	require.True(t, after.Usage.TotalUsedUSD.Equal(cost))
	// Scope and term must agree, including when replaying a grant or claim.
	grantKey := uuid.NewString()
	grantInput := service.CarpoolGrantBoostsInput{Count: 2, ExpectedTotal: &term.BoostTotal, Reason: "Gemini only"}
	_, err = svc.GrantBoosts(ctx, term.ID, admin.ID, grantInput, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolNotFound)
	_, err = svc.GrantBoosts(gem, gpt.ID, admin.ID, grantInput, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolNotFound)
	grant, err := svc.GrantBoosts(gem, term.ID, admin.ID, grantInput, grantKey)
	require.NoError(t, err)
	require.Equal(t, term.BoostTotal+2, grant.Remaining)
	_, err = svc.GrantBoosts(ctx, term.ID, admin.ID, grantInput, grantKey)
	require.ErrorIs(t, err, service.ErrCarpoolIdempotencyConflict)
	replay, err := svc.GrantBoosts(gem, term.ID, admin.ID, grantInput, grantKey)
	require.NoError(t, err)
	require.Equal(t, grant.Remaining, replay.Remaining)
	key := uuid.NewString()
	_, err = svc.ClaimBoost(gem, userID, key)
	require.NoError(t, err)
	_, err = svc.ClaimBoost(gem, userID, key)
	require.NoError(t, err)
	_, err = svc.ClaimBoost(ctx, userID, key)
	require.Error(t, err)
	gemStatus, err := svc.BoostStatus(gem, userID)
	require.NoError(t, err)
	require.Equal(t, grant.Remaining-1, gemStatus.Remaining)
	require.NotNil(t, gemStatus.LatestGrant)
	require.Equal(t, grantInput.Count, gemStatus.LatestGrant.Count)
	gptStatus, err := svc.BoostStatus(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, gpt.BoostRemaining, gptStatus.Remaining)
	require.Nil(t, gptStatus.LatestGrant)
	reset := NewCarpoolResetRepository(integrationDB)
	_, err = reset.ExecuteOfficialReset(gem, domain.CarpoolGeminiScopeID, carpoolTestOperation("reset_official", admin.ID))
	require.NoError(t, err)
	refreshed, err := svc.Details(gem, userID)
	require.NoError(t, err)
	require.EqualValues(t, 1, refreshed.Term.ResetCount)
	unchanged, err := svc.Details(ctx, userID)
	require.NoError(t, err)
	require.EqualValues(t, 0, unchanged.Term.ResetCount)
	require.True(t, before.Quota.AvailableUSD.Equal(unchanged.Quota.AvailableUSD))
	for _, scope := range []context.Context{ctx, gem} {
		rows, total, err := repo.ListAdminTerms(scope, domain.CarpoolTermFilters{UserID: &userID})
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, rows, 1)
		require.Equal(t, domain.CarpoolScope(scope), rows[0].ScopeID)
	}

	// Renewals inherit the new version of the same product only.
	change := service.CarpoolPlanVersionInput{Name: plan.Name, ListPriceCNY: plan.ListPriceCNY.Add(decimal.NewFromInt(10)), WeeklyQuotaUSD: plan.WeeklyQuotaUSD, BoostRatio: plan.BoostRatio, BoostCount: plan.BoostCount, Enabled: true}
	_, err = svc.CreatePlanVersion(ctx, plan.ID, admin.ID, change, uuid.NewString())
	require.Error(t, err)
	next, err := svc.CreatePlanVersion(gem, plan.ID, admin.ID, change, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, plan.Version+1, next.Version)
	_, err = svc.Renew(gem, term.ID, admin.ID, service.CarpoolRenewInput{PlanID: gptPlan}, uuid.NewString())
	require.Error(t, err)
	renewed, err := svc.Renew(gem, term.ID, admin.ID, service.CarpoolRenewInput{}, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, next.ID, renewed.PlanID)
	require.True(t, change.ListPriceCNY.Equal(renewed.PlanSnapshot.ListPriceCNY))
	original, err := repo.GetTerm(gem, term.ID)
	require.NoError(t, err)
	require.True(t, original.PlanSnapshot.ListPriceCNY.Equal(plan.ListPriceCNY))
	gptAfter, err := repo.GetPreviewPlan(ctx, userID, gptPlan)
	require.NoError(t, err)
	require.True(t, gpt.PlanSnapshot.ListPriceCNY.Equal(gptAfter.ListPriceCNY))
}

func TestCarpoolGeminiMigrationSeedsLiveTiersOnce(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	// Model the previous constraints without depending on a production dump.
	_, err = tx.ExecContext(ctx, `CREATE TEMP TABLE carpool_plans (LIKE public.carpool_plans INCLUDING DEFAULTS) ON COMMIT DROP;
	ALTER TABLE carpool_plans DROP COLUMN scope_id, ADD UNIQUE(code,version);
	CREATE TEMP TABLE carpool_billing_bindings (user_id bigint PRIMARY KEY,group_id bigint NOT NULL) ON COMMIT DROP;
	INSERT INTO carpool_billing_bindings VALUES(7,2);
	INSERT INTO carpool_plans(code,name,list_price_cny,weekly_quota_usd,enabled,version) VALUES
	('four_seat','old',310,450,false,6),('four_seat','four',350,500,true,7),
	('three_seat','three',455,650,true,7),('two_seat','two',695,1000,true,8);`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("257_gemini_carpool.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = tx.ExecContext(ctx, string(migration))
		require.NoError(t, err)
		var prices string
		require.NoError(t, tx.QueryRowContext(ctx, `SELECT string_agg(list_price_cny::int::text,',' ORDER BY weekly_quota_usd) FROM carpool_plans WHERE scope_id=2 AND enabled`).Scan(&prices))
		require.Equal(t, "350,455,695", prices)
		_, err = tx.ExecContext(ctx, `UPDATE carpool_plans SET list_price_cny=360 WHERE scope_id=1 AND code='four_seat' AND version=7`)
		require.NoError(t, err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO carpool_billing_bindings(user_id,group_id,scope_id) VALUES (7,10,2)`)
	require.NoError(t, err)
	var original int64
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT group_id FROM carpool_billing_bindings WHERE user_id=7 AND scope_id=1`).Scan(&original))
	require.EqualValues(t, 2, original)
}

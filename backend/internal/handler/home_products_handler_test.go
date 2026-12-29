//go:build unit

package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

type homeProductsCarpoolRepo struct {
	service.CarpoolRepositoryAPI
	plans        []domain.CarpoolPlan
	plansByScope map[int64][]domain.CarpoolPlan
	resetCounts  domain.CarpoolMonthlyResetCounts
	resetErr     error
	resetScopes  []int64
}

func (r *homeProductsCarpoolRepo) MonthlyResetCounts(ctx context.Context) (domain.CarpoolMonthlyResetCounts, error) {
	r.resetScopes = append(r.resetScopes, domain.CarpoolScope(ctx))
	return r.resetCounts, r.resetErr
}

func (r *homeProductsCarpoolRepo) ListPlans(ctx context.Context, _ bool) ([]domain.CarpoolPlan, error) {
	if r.plansByScope != nil {
		return r.plansByScope[domain.CarpoolScope(ctx)], nil
	}
	return r.plans, nil
}

type homeProductsSettingRepo struct {
	service.SettingRepository
	values         map[string]string
	inviteBoostErr error
	freeTrialErr   error
}

func (r *homeProductsSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if key == service.SettingKeyInviteBoost && r.inviteBoostErr != nil {
		return "", r.inviteBoostErr
	}
	if key == service.SettingKeyFreeTrialWeekCard && r.freeTrialErr != nil {
		return "", r.freeTrialErr
	}
	value, ok := r.values[key]
	if !ok {
		return "", service.ErrSettingNotFound
	}
	return value, nil
}

func TestGetHomeProductsGPTResetCounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, settings, query, want string
		skipQuery                   bool
		err                         error
	}{
		{name: "completed counts including zero", want: `{"previous_month":8,"current_month":0}`},
		{name: "hidden GPT", settings: `{"gpt_carpool":{"enabled":false}}`, skipQuery: true},
		{name: "rules page", query: "?include_rules=true", skipQuery: true},
		{name: "unavailable counts leave plans intact", err: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &homeProductsCarpoolRepo{
				resetCounts: domain.CarpoolMonthlyResetCounts{PreviousMonth: 8},
				resetErr:    tc.err,
			}
			settings := &homeProductsSettingRepo{values: map[string]string{service.SettingKeyHomeProductsSettings: tc.settings}}
			h := NewHomeProductsHandler(service.NewSettingService(settings, nil), service.NewCarpoolService(repo), nil)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/home/products"+tc.query, nil)
			h.GetHomeProducts(c)
			require.Equal(t, http.StatusOK, w.Code)
			var body struct {
				Data map[string]json.RawMessage `json:"data"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Contains(t, body.Data, "gpt_carpool")
			if tc.skipQuery {
				require.Empty(t, repo.resetScopes)
			} else {
				require.Equal(t, []int64{domain.CarpoolGlobalScopeID}, repo.resetScopes)
			}
			if tc.want == "" {
				require.NotContains(t, body.Data, "gpt_reset_counts")
			} else {
				require.JSONEq(t, tc.want, string(body.Data["gpt_reset_counts"]))
			}
		})
	}
}

func TestGetHomeProductsInviteBoost(t *testing.T) {
	gin.SetMode(gin.TestMode)
	plan := func(quota string, days int, enabled bool) domain.CarpoolPlan {
		return domain.CarpoolPlan{
			WeeklyQuotaUSD: decimal.RequireFromString(quota), DurationDays: days, Enabled: enabled,
			BoostRatio: decimal.RequireFromString("0.1"), BoostCount: 5,
		}
	}
	carpool := service.NewCarpoolService(&homeProductsCarpoolRepo{plansByScope: map[int64][]domain.CarpoolPlan{
		domain.CarpoolGlobalScopeID: {
			plan("700", 28, true), plan("2000", 28, false), plan("3000", 27, true), plan("4000", 32, true),
		},
		domain.CarpoolGeminiScopeID: {plan("850.1", 31, true)},
		domain.CarpoolDualScopeID:   {plan("1000", 30, true)},
	}})
	const campaign = `{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":30}`
	const rewardsOnly = `{"card_count":2,"trial_total_usd":"60","monthly_min_usd":"100","monthly_max_usd":"200"}`
	limit := 10.0
	groups := &groupMapRepo{groups: map[int64]*service.Group{
		12: {ID: 12, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeSubscription,
			Status: service.StatusActive, WeeklyLimitUSD: &limit},
	}}
	for _, tc := range []struct {
		name, campaign, products, want string
		freeTrial                      string
		err, freeTrialErr              error
	}{
		{
			name: "highest pilot tier across all three scopes", campaign: campaign,
			want: rewardsOnly,
		},
		{
			name: "free trial quota is separate from inviter rewards", campaign: campaign,
			freeTrial: `{"enabled":true,"group_id":12,"quota_usd":5,"validity_days":28}`,
			want:      `{"free_trial_quota_usd":"5","card_count":2,"trial_total_usd":"60","monthly_min_usd":"100","monthly_max_usd":"200"}`,
		},
		{
			name: "custom free trial quota", campaign: campaign,
			freeTrial: `{"enabled":true,"group_id":12,"quota_usd":7.25,"validity_days":14}`,
			want:      `{"free_trial_quota_usd":"7.25","card_count":2,"trial_total_usd":"60","monthly_min_usd":"100","monthly_max_usd":"200"}`,
		},
		{
			name: "disabled free trial", campaign: campaign, want: rewardsOnly,
			freeTrial: `{"enabled":false,"group_id":12,"quota_usd":5,"validity_days":28}`,
		},
		{
			name: "trial exceeds current group limit", campaign: campaign, want: rewardsOnly,
			freeTrial: `{"enabled":true,"group_id":12,"quota_usd":11,"validity_days":28}`,
		},
		{
			name: "deleted trial group", campaign: campaign, want: rewardsOnly,
			freeTrial: `{"enabled":true,"group_id":13,"quota_usd":5,"validity_days":28}`,
		},
		{name: "trial settings unavailable", campaign: campaign, want: rewardsOnly, freeTrialErr: context.DeadlineExceeded},
		{
			name:     "custom rewards and sold-out dual tier",
			campaign: `{"enabled":true,"card_count":3,"min_amount_usd":72.25,"trial_amount_usd":20.05}`,
			products: `{"dual_carpool":{"status":"sold_out"}}`,
			want:     `{"card_count":3,"trial_total_usd":"60.15","monthly_min_usd":"216.75","monthly_max_usd":"255.03"}`,
		},
		{
			name: "ignore hidden and upcoming cards, disabled plans and non-monthly terms", campaign: campaign,
			products: `{"gemini_carpool":{"enabled":false},"dual_carpool":{"status":"soon"}}`,
			want:     `{"card_count":2,"trial_total_usd":"60","monthly_min_usd":"100","monthly_max_usd":"140"}`,
		},
		{
			name:     "legacy trial amount and minimum above all tiers",
			campaign: `{"enabled":true,"card_count":2,"min_amount_usd":105}`,
			want:     `{"card_count":2,"trial_total_usd":"210","monthly_min_usd":"210","monthly_max_usd":"210"}`,
		},
		{name: "disabled", campaign: `{"enabled":false,"card_count":2,"min_amount_usd":50,"trial_amount_usd":30}`},
		{name: "missing"},
		{name: "malformed", campaign: `{"enabled":true}`},
		{name: "read error", err: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &homeProductsSettingRepo{
				values:         map[string]string{service.SettingKeyHomeProductsSettings: tc.products},
				inviteBoostErr: tc.err,
				freeTrialErr:   tc.freeTrialErr,
			}
			if tc.campaign != "" {
				repo.values[service.SettingKeyInviteBoost] = tc.campaign
			}
			if tc.freeTrial != "" {
				repo.values[service.SettingKeyFreeTrialWeekCard] = tc.freeTrial
			}
			settings := service.NewSettingService(repo, nil)
			settings.SetDefaultSubscriptionGroupReader(groups)
			h := NewHomeProductsHandler(settings, carpool, nil)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/home/products", nil)
			h.GetHomeProducts(c)
			require.Equal(t, http.StatusOK, w.Code)
			var body struct {
				Data map[string]json.RawMessage `json:"data"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Contains(t, body.Data, "gpt_carpool")
			if tc.want == "" {
				require.NotContains(t, body.Data, "invite_boost")
			} else {
				require.JSONEq(t, tc.want, string(body.Data["invite_boost"]))
			}
		})
	}
}

func TestGetHomeProductsReturnsConfiguredCopy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &homeProductsSettingRepo{values: map[string]string{
		service.SettingKeyHomeProductsSettings: `{
			"copy":{"subtitle":"  任意两订阅享 95 折  ","title":""},
			"hide_contact":true,
			"gpt_carpool":{"copy":{"highlight":"最高 ${quota}"},"hide_rules":true},
			"gemini_carpool":{"copy":{"status_label":"内测"}},
			"dual_carpool":{"copy":{"tagline":""}},
			"claude_weekly":{"copy":{"view_rules":"了解周票"},"hide_rules":true}
		}`,
	}}
	h := NewHomeProductsHandler(service.NewSettingService(repo, nil), service.NewCarpoolService(&homeProductsCarpoolRepo{}), nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/home/products", nil)
	h.GetHomeProducts(c)
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data service.HomeProductsSettings `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, service.HomeProductCopy{"subtitle": "任意两订阅享 95 折", "title": ""}, body.Data.Copy)
	require.True(t, body.Data.HideContact)
	require.Equal(t, "最高 ${quota}", body.Data.GPTCarpool.Copy["highlight"])
	require.True(t, body.Data.GPTCarpool.HideRules)
	require.Equal(t, "内测", body.Data.GeminiCarpool.Copy["status_label"])
	require.Equal(t, service.HomeProductCopy{"tagline": ""}, body.Data.DualCarpool.Copy)
	require.Equal(t, "了解周票", body.Data.ClaudeWeekly.Copy["view_rules"])
	require.True(t, body.Data.ClaudeWeekly.HideRules)
}

func TestGetHomeProductsPublishesOnlyRequestedVisibleDocuments(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &homeProductsSettingRepo{values: map[string]string{
		service.SettingKeyHomeProductsSettings: `{
			"gpt_carpool":{"rules_markdown":"# GPT"},
			"gemini_carpool":{"enabled":false,"rules_markdown":"Hidden A"},
			"dual_carpool":{"rules_markdown":"# Dual"},
			"claude_weekly":{"enabled":false,"rules_markdown":"Hidden B"}
		}`,
	}}
	h := NewHomeProductsHandler(service.NewSettingService(repo, nil), service.NewCarpoolService(&homeProductsCarpoolRepo{}), nil)
	for _, query := range []string{"", "?include_rules=true"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/home/products"+query, nil)
		h.GetHomeProducts(c)
		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, w.Body.String(), "Hidden")
		if query == "" {
			require.NotContains(t, w.Body.String(), "rules_markdown")
		} else {
			require.Contains(t, w.Body.String(), "# GPT")
			require.Contains(t, w.Body.String(), "# Dual")
		}
	}
}

func TestGetHomeProductsReadsRealPlans(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := sql.Open("sqlite", "file:home_products_handler?mode=memory&cache=shared")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	termGroup, err := client.Group.Create().SetName("Claude 周卡").SetPlatform(service.PlatformAnthropic).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetSubscriptionQuotaMode(domain.SubscriptionQuotaModeTerm).
		SetRateMultiplier(0.2).Save(ctx)
	require.NoError(t, err)
	windowsGroup, err := client.Group.Create().SetName("普通").SetPlatform(service.PlatformAnthropic).Save(ctx)
	require.NoError(t, err)
	quota := "150"
	termPlan, err := client.SubscriptionPlan.Create().SetGroupID(termGroup.ID).SetName("周卡").SetPrice(100).
		SetValidityDays(7).SetValidityUnit("days").SetTermQuotaUsd(quota).Save(ctx)
	require.NoError(t, err)
	windowsPlan, err := client.SubscriptionPlan.Create().SetGroupID(windowsGroup.ID).SetName("普通").SetPrice(9).
		SetValidityDays(30).SetValidityUnit("days").Save(ctx)
	require.NoError(t, err)

	carpool := service.NewCarpoolService(&homeProductsCarpoolRepo{plansByScope: map[int64][]domain.CarpoolPlan{
		domain.CarpoolGlobalScopeID: {
			{ID: 16, Code: "four_seat", Name: "Four-seat", ListPriceCNY: decimal.NewFromInt(330), WeeklyQuotaUSD: decimal.NewFromInt(500), DurationDays: 28, CycleDays: 7, BoostRatio: decimal.RequireFromString("0.1"), BoostCount: 2, DefaultConcurrency: 2, Enabled: true},
			{ID: 19, Code: "solo", Name: "Solo", ListPriceCNY: decimal.NewFromInt(999), WeeklyQuotaUSD: decimal.NewFromInt(2000), Enabled: false},
		},
		domain.CarpoolGeminiScopeID: {
			{ID: 26, Code: "three_seat", Name: "Three-seat", ListPriceCNY: decimal.NewFromInt(455), WeeklyQuotaUSD: decimal.NewFromInt(650), DurationDays: 28, CycleDays: 7, BoostRatio: decimal.RequireFromString("0.1"), BoostCount: 2, DefaultConcurrency: 3, Enabled: true},
		},
		domain.CarpoolDualScopeID: {
			{ID: 36, Code: "four_seat", Name: "Four-seat", ListPriceCNY: decimal.NewFromInt(490), WeeklyQuotaUSD: decimal.NewFromInt(350), DurationDays: 28, CycleDays: 7, BoostRatio: decimal.RequireFromString("0.1"), BoostCount: 2, DefaultConcurrency: 3, Enabled: true},
			{ID: 37, Code: "three_seat", Name: "Three-seat", ListPriceCNY: decimal.NewFromInt(637), WeeklyQuotaUSD: decimal.NewFromInt(455), DurationDays: 28, CycleDays: 7, BoostRatio: decimal.RequireFromString("0.1"), BoostCount: 2, Enabled: true},
		},
	}})
	payments := service.NewPaymentConfigService(client, nil, []byte("0123456789abcdef0123456789abcdef"))

	call := func(planID int64) map[string]any {
		repo := &homeProductsSettingRepo{values: map[string]string{
			service.SettingKeyHomeProductsSettings: `{"gpt_carpool":{"enabled":true,"status":"available","rules":["r1"]},"claude_weekly":{"enabled":true,"status":"pilot","plan_id":` + jsonInt(planID) + `,"rules":[]},"contact":"微信 x"}`,
		}}
		h := NewHomeProductsHandler(service.NewSettingService(repo, nil), carpool, payments)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/home/products", nil)
		h.GetHomeProducts(c)
		require.Equal(t, http.StatusOK, w.Code)
		var body struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body.Data
	}

	data := call(termPlan.ID)
	gpt := data["gpt_carpool"].(map[string]any)
	tiers := gpt["tiers"].([]any)
	require.Len(t, tiers, 1, "disabled carpool plans are hidden")
	tier := tiers[0].(map[string]any)
	require.Equal(t, float64(4), tier["seats"])
	require.Equal(t, "330", tier["price_cny"])
	require.Equal(t, "500", tier["weekly_quota_usd"])
	require.Equal(t, float64(2), tier["default_concurrency"])

	gemini := data["gemini_carpool"].(map[string]any)
	geminiTiers := gemini["tiers"].([]any)
	require.Len(t, geminiTiers, 1)
	require.Equal(t, float64(3), geminiTiers[0].(map[string]any)["default_concurrency"])

	dual := data["dual_carpool"].(map[string]any)
	require.Equal(t, true, dual["enabled"])
	require.Equal(t, service.HomeProductStatusPilot, dual["status"])
	dualTiers := dual["tiers"].([]any)
	require.Len(t, dualTiers, 2)
	require.Equal(t, "490", dualTiers[0].(map[string]any)["price_cny"])
	require.Equal(t, "350", dualTiers[0].(map[string]any)["weekly_quota_usd"])
	require.Equal(t, float64(3), dualTiers[0].(map[string]any)["default_concurrency"])
	require.Equal(t, float64(2), dualTiers[1].(map[string]any)["default_concurrency"])

	weekly := data["claude_weekly"].(map[string]any)
	require.Equal(t, float64(100), weekly["price_cny"])
	require.Equal(t, "150.00000000", weekly["quota_usd"])
	require.Equal(t, 0.2, weekly["rate_multiplier"])
	require.Equal(t, "微信 x", data["contact"])

	// Non-term plans and missing plans never leak a price onto the card.
	for _, planID := range []int64{windowsPlan.ID, 999999} {
		weekly = call(planID)["claude_weekly"].(map[string]any)
		require.Nil(t, weekly["price_cny"])
		require.Nil(t, weekly["quota_usd"])
	}
}

func jsonInt(v int64) string {
	data, _ := json.Marshal(v)
	return string(data)
}

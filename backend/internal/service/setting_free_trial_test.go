package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFreeTrialSettingsDefaultsAndStorage(t *testing.T) {
	ctx := context.Background()
	repo := &panelRateLimitSettingRepo{values: map[string]string{SettingKeyHomeProductsSettings: "existing"}}
	svc := NewSettingService(repo, nil)
	for _, raw := range []string{"", "{", `{"enabled":true,"group_id":12,"validity_days":7}`, `{"enabled":true,"group_id":12,"quota_usd":5,"validity_days":0}`} {
		if raw != "" {
			require.NoError(t, repo.Set(ctx, SettingKeyFreeTrialWeekCard, raw))
		}
		got, err := svc.GetFreeTrialSettings(ctx)
		require.NoError(t, err)
		require.Equal(t, &FreeTrialWeekCard{QuotaUSD: 5, ValidityDays: 28}, got)
	}
	g := &Group{ID: 12, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeSubscription, Status: StatusActive}
	svc.SetDefaultSubscriptionGroupReader(&subscriptionGroupRepoStub{group: g})
	card := FreeTrialWeekCard{Enabled: true, GroupID: 12, QuotaUSD: 4.56, ValidityDays: 7}
	for _, quota := range []float64{0.01, 0.29, 4.56, 1_000_000} {
		card.QuotaUSD = quota
		require.NoError(t, svc.SetFreeTrialSettings(ctx, &card))
		got, err := svc.GetFreeTrialSettings(ctx)
		require.NoError(t, err)
		require.Equal(t, card, *got)
	}
	for _, days := range []int{1, 7, 8, 28, 45, MaxValidityDays} {
		card.ValidityDays = days
		require.NoError(t, svc.SetFreeTrialSettings(ctx, &card))
		got, err := svc.GetFreeTrialSettings(ctx)
		require.NoError(t, err)
		require.Equal(t, card, *got)
	}
	require.Equal(t, "existing", repo.values[SettingKeyHomeProductsSettings])
	require.Nil(t, g.WeeklyLimitUSD)

	svc.SetDefaultSubscriptionGroupReader(nil)
	card.Enabled = false
	require.NoError(t, svc.SetFreeTrialSettings(ctx, &card))
	repo.getValueErr = errors.New("storage unavailable")
	_, err := svc.GetFreeTrialSettings(ctx)
	require.ErrorIs(t, err, repo.getValueErr)
}

func TestFreeTrialSettingsRejectInvalidValuesAndGroups(t *testing.T) {
	ctx := context.Background()
	repo := &panelRateLimitSettingRepo{}
	svc := NewSettingService(repo, nil)
	card := FreeTrialWeekCard{Enabled: true, GroupID: 3, QuotaUSD: 5, ValidityDays: 1}
	limit := 5.0
	g := Group{ID: 3, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeSubscription,
		SubscriptionQuotaMode: "windows", Status: StatusActive, WeeklyLimitUSD: &limit}
	reader := &subscriptionGroupRepoStub{group: &g}
	svc.SetDefaultSubscriptionGroupReader(reader)
	require.NoError(t, svc.SetFreeTrialSettings(ctx, &card))
	before := repo.values[SettingKeyFreeTrialWeekCard]
	require.Error(t, svc.SetFreeTrialSettings(ctx, nil))
	for _, quota := range []float64{0, -1, 0.001, 1.001, 1_000_000.01, math.NaN(), math.Inf(1)} {
		bad := card
		bad.QuotaUSD = quota
		require.Error(t, svc.SetFreeTrialSettings(ctx, &bad))
	}
	for _, days := range []int{-1, 0, MaxValidityDays + 1} {
		bad := card
		bad.ValidityDays = days
		require.Error(t, svc.SetFreeTrialSettings(ctx, &bad))
	}
	low := 4.99
	for name, change := range map[string]func(*Group){
		"wrong group":    func(g *Group) { g.ID++ },
		"disabled":       func(g *Group) { g.Status = StatusDisabled },
		"other platform": func(g *Group) { g.Platform = PlatformAnthropic },
		"ordinary":       func(g *Group) { g.SubscriptionType = SubscriptionTypeStandard },
		"carpool":        func(g *Group) { g.SubscriptionType = SubscriptionTypeCarpool },
		"term":           func(g *Group) { g.SubscriptionQuotaMode = "term" },
		"unknown":        func(g *Group) { g.SubscriptionQuotaMode = "unknown" },
		"daily":          func(g *Group) { g.DailyLimitUSD = &low },
		"weekly":         func(g *Group) { g.WeeklyLimitUSD = &low },
		"monthly":        func(g *Group) { g.MonthlyLimitUSD = &low },
	} {
		t.Run(name, func(t *testing.T) {
			bad := g
			change(&bad)
			reader.group = &bad
			require.Error(t, svc.SetFreeTrialSettings(ctx, &card))
		})
	}
	reader.group = nil
	require.Error(t, svc.SetFreeTrialSettings(ctx, &card))
	require.Equal(t, before, repo.values[SettingKeyFreeTrialWeekCard])
}

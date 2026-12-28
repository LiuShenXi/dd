//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestInviteBoostTrialAdmissionAndProgress(t *testing.T) {
	ctx := t.Context()
	cfg := &config.Config{}
	cfg.Billing.InflightReservation.Enabled = true
	user := &User{ID: 1}
	limit := 5.0
	group := &Group{
		ID: 2, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeSubscription,
		DailyLimitUSD: &limit, WeeklyLimitUSD: &limit, MonthlyLimitUSD: &limit,
	}
	start := time.Now().Add(-8 * 24 * time.Hour)
	sub := &UserSubscription{
		ID: 4, UserID: user.ID, GroupID: group.ID, TrialQuotaUSD: &limit, Group: group,
		Status: SubscriptionStatusActive, StartsAt: start, ExpiresAt: start.Add(28 * 24 * time.Hour),
		WeeklyWindowStart: &start, MonthlyWindowStart: &start,
		InviteBoostTotalUSD: 100, InviteBoostRemainingUSD: 100,
	}
	cache := &fixedChargeCacheStub{sub: &SubscriptionCacheData{Status: sub.Status, ExpiresAt: sub.ExpiresAt}}
	billing := NewBillingCacheService(cache, nil, &fixedChargeSubscriptionRepoStub{sub: sub}, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	svc := NewSubscriptionService(nil, nil, nil, nil, nil)
	t.Cleanup(svc.Stop)

	first, err := billing.ReserveInflight(ctx, user, group, sub, 105)
	require.NoError(t, err)
	require.NotNil(t, first)
	_, err = billing.ReserveFixedCharge(ctx, user, nil, group, sub, 0.01)
	require.ErrorIs(t, err, ErrDailyLimitExceeded)
	require.Empty(t, cache.reserved["user:1"])
	first.HandlerDone()
	sub.DailyUsageUSD, sub.WeeklyUsageUSD, sub.MonthlyUsageUSD = 5, 5, 5
	sub.InviteBoostRemainingUSD = 80
	_, err = svc.ValidateAndCheckLimits(sub, group)
	require.NoError(t, err)
	require.NoError(t, billing.checkSubscriptionEligibility(ctx, user.ID, group, sub))
	require.NoError(t, svc.CheckUsageLimits(ctx, sub, group, 80))
	require.ErrorIs(t, svc.CheckUsageLimits(ctx, sub, group, 80.01), ErrDailyLimitExceeded)
	progress := svc.calculateProgress(sub, group)
	require.Equal(t, 105.0, progress.Weekly.LimitUSD)
	require.Equal(t, 25.0, progress.Weekly.UsedUSD)
	require.Equal(t, 80.0, progress.Weekly.RemainingUSD)
	require.Equal(t, sub.ExpiresAt, progress.Weekly.ResetsAt)
	require.Equal(t, 5.0, *group.WeeklyLimitUSD)
	require.Equal(t, 5.0, sub.WeeklyUsageUSD)

	stale := *sub
	sub.InviteBoostRemainingUSD = 0
	require.ErrorIs(t, billing.checkSubscriptionEligibility(ctx, user.ID, group, &stale), ErrDailyLimitExceeded)
	_, err = billing.ReserveInflight(ctx, user, group, &stale, 0.01)
	require.ErrorIs(t, err, ErrDailyLimitExceeded)
}

func TestInviteBoostPaidSubscriptionUsesOnePoolAcrossWindows(t *testing.T) {
	start := time.Now().Add(-8 * 24 * time.Hour)
	weekly, monthly := 10.0, 25.0
	group := &Group{ID: 2, SubscriptionType: SubscriptionTypeSubscription, WeeklyLimitUSD: &weekly, MonthlyLimitUSD: &monthly}
	sub := &UserSubscription{
		ID: 4, UserID: 1, GroupID: group.ID, Group: group, Status: SubscriptionStatusActive,
		StartsAt: start, ExpiresAt: start.Add(28 * 24 * time.Hour),
		WeeklyWindowStart: &start, MonthlyWindowStart: &start, WeeklyUsageUSD: 10, MonthlyUsageUSD: 10,
		InviteBoostTotalUSD: 100, InviteBoostRemainingUSD: 95,
	}
	cfg := &config.Config{}
	cfg.Billing.InflightReservation.Enabled = true
	cache := &fixedChargeCacheStub{sub: &SubscriptionCacheData{Status: sub.Status, ExpiresAt: sub.ExpiresAt, WeeklyUsage: 10}}
	billing := NewBillingCacheService(cache, nil, &fixedChargeSubscriptionRepoStub{sub: sub}, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	ctx, user := t.Context(), &User{ID: sub.UserID}
	require.NoError(t, billing.checkSubscriptionEligibility(ctx, user.ID, group, sub))
	res, err := billing.ReserveInflight(ctx, user, group, sub, 95)
	require.NoError(t, err)
	require.NotNil(t, res)
	_, err = billing.ReserveInflight(ctx, user, group, sub, 0.01)
	require.ErrorIs(t, err, ErrWeeklyLimitExceeded)
	res.HandlerDone()

	normalizeSubscriptionWindowsAt(sub, time.Now())
	require.Equal(t, 95.0, sub.InviteBoostRemainingUSD)
	require.Zero(t, sub.WeeklyUsageUSD)
	require.Equal(t, 10.0, sub.MonthlyUsageUSD)
	require.Equal(t, 10.0, *sub.ForDisplay(group).Group.WeeklyLimitUSD)
	require.True(t, sub.CheckWeeklyLimit(group, 105))
	require.False(t, sub.CheckWeeklyLimit(group, 105.01))
	require.True(t, windowCoversCharge(10, 12, 95, 95), "an earlier overrun cannot decrease a new card")
}

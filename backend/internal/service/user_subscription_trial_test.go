//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestFreeTrialQuotaSharedByOverlappingRequests(t *testing.T) {
	ctx := t.Context()
	cfg := &config.Config{}
	cfg.Billing.InflightReservation.Enabled = true
	user := &User{ID: 1}
	capUSD := 5.0
	group := &Group{ID: 2, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeSubscription}
	sub := &UserSubscription{
		ID: 4, UserID: user.ID, GroupID: group.ID, TrialQuotaUSD: &capUSD,
		Status: SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour), WeeklyUsageUSD: 2,
	}
	cache := &fixedChargeCacheStub{sub: &SubscriptionCacheData{Status: sub.Status, ExpiresAt: sub.ExpiresAt}}
	billing := NewBillingCacheService(cache, nil, &fixedChargeSubscriptionRepoStub{sub: sub}, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	first, err := billing.ReserveInflight(ctx, user, group, sub, 2)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Empty(t, cache.reserved["user:1"], "trial must never reserve from the wallet")
	_, err = billing.ReserveInflight(ctx, user, group, sub, 1.01)
	require.ErrorIs(t, err, ErrWeeklyLimitExceeded)
	first.HandlerDone()
	next, err := billing.ReserveInflight(ctx, user, group, sub, 3)
	require.NoError(t, err)
	next.HandlerDone()
	sub.WeeklyUsageUSD = capUSD
	require.ErrorIs(t, billing.checkSubscriptionEligibility(ctx, user.ID, group, sub), ErrWeeklyLimitExceeded, "ignore stale cache")
	require.False(t, sub.CheckWeeklyLimit(group, 0))
	require.Nil(t, group.WeeklyLimitUSD)
}

func TestFreeTrialUsageDoesNotResetDuringLongerTerms(t *testing.T) {
	start := time.Now().UTC()
	quota := 5.0
	sub := &UserSubscription{
		StartsAt: start, ExpiresAt: start.Add(45 * 24 * time.Hour), TrialQuotaUSD: &quota,
		WeeklyWindowStart: &start, MonthlyWindowStart: &start,
		WeeklyUsageUSD: quota, MonthlyUsageUSD: quota,
	}
	for _, days := range []int{7, 27, 30, 44} {
		now := start.Add(time.Duration(days) * 24 * time.Hour)
		normalizeSubscriptionWindowsAt(sub, now)
		require.False(t, sub.NeedsWeeklyResetAt(now))
		require.False(t, sub.NeedsMonthlyResetAt(now))
		require.Equal(t, &sub.ExpiresAt, sub.WeeklyResetTime())
		require.Equal(t, &sub.ExpiresAt, sub.MonthlyResetTime())
		require.Equal(t, quota, sub.WeeklyUsageUSD)
		require.Equal(t, quota, sub.MonthlyUsageUSD)
		require.False(t, sub.CheckWeeklyLimit(&Group{}, 0))
	}
}

func TestFreeTrialGroupVisibilityIsPerMember(t *testing.T) {
	now := time.Now()
	trialUSD, groupUSD := 5.25, 100.0
	group := &Group{ID: 42, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeSubscription, WeeklyLimitUSD: &groupUSD}
	repo := &visibilityGroupRepo{groups: []Group{*group}}
	subs := &visibilitySubRepo{subscriptions: []UserSubscription{
		{UserID: 1, GroupID: group.ID, Status: SubscriptionStatusActive, ExpiresAt: now.Add(time.Hour), TrialQuotaUSD: &trialUSD},
		{UserID: 2, GroupID: group.ID, Status: SubscriptionStatusActive, ExpiresAt: now.Add(time.Hour)},
	}}
	svc := &APIKeyService{userRepo: &visibilityUserRepo{user: &User{}}, userSubRepo: subs, groupRepo: repo}
	for id, usd := range []float64{trialUSD, groupUSD} {
		groups, err := svc.GetAvailableGroups(t.Context(), int64(id+1))
		require.NoError(t, err)
		require.Len(t, groups, 1)
		require.Equal(t, usd, *groups[0].WeeklyLimitUSD)
	}
	sub := &subs.subscriptions[0]
	previous := now.Add(-8 * 24 * time.Hour)
	sub.WeeklyWindowStart = &previous
	_, reset := sub.automaticWindowStartAt(&previous, 7*24*time.Hour, now)
	require.False(t, reset)
	require.Equal(t, sub.ExpiresAt, *sub.WeeklyResetTime())
	lower := 3.0
	group.WeeklyLimitUSD = &lower
	require.Equal(t, lower, *sub.BillingGroup(group).WeeklyLimitUSD)
}

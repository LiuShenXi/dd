//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Use independent transactions, not the suite transaction: the user lock must
// serialize competing confirmations across database connections.
func TestFreeTrialConcurrentClaimsAndQuota(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client := testEntClient(t)
	u := client.User.Create().SetEmail("trial-race@example.test").SetPasswordHash("test").SaveX(ctx)
	g := client.Group.Create().SetName("trial-race").SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(100).SaveX(ctx)
	repo := NewSettingRepository(client)
	key := service.SettingKeyFreeTrialWeekCard
	old, err := repo.GetValue(ctx, key)
	missing := errors.Is(err, service.ErrSettingNotFound)
	if !missing {
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		if missing {
			require.NoError(t, repo.Delete(context.Background(), key))
		} else {
			require.NoError(t, repo.Set(context.Background(), key, old))
		}
		for _, q := range []string{"DELETE FROM redeem_codes WHERE used_by=$1", "DELETE FROM user_subscriptions WHERE user_id=$1", "DELETE FROM users WHERE id=$1"} {
			_, err := integrationDB.Exec(q, u.ID)
			require.NoError(t, err)
		}
		_, err := integrationDB.Exec("DELETE FROM groups WHERE id=$1", g.ID)
		require.NoError(t, err)
	})
	groups := NewGroupRepository(client, integrationDB)
	settings := service.NewSettingService(repo, nil)
	settings.SetDefaultSubscriptionGroupReader(groups)
	card := &service.FreeTrialWeekCard{Enabled: true, GroupID: g.ID, QuotaUSD: 5.25, ValidityDays: 7}
	require.NoError(t, settings.SetFreeTrialSettings(ctx, card))
	subs := NewUserSubscriptionRepository(client)
	billing := service.NewBillingCacheService(nil, nil, subs, nil, nil, nil, &config.Config{}, nil)
	defer billing.Stop()
	subscriptions := service.NewSubscriptionService(groups, subs, nil, client, nil)
	defer subscriptions.Stop()
	svc := service.ProvideRedeemService(NewRedeemCodeRepository(client), nil, subscriptions, nil, nil, client, nil, nil, settings)
	offer, err := svc.GetFreeTrialOffer(ctx, u.ID)
	require.NoError(t, err)
	require.True(t, offer.Eligible)

	const n = 16
	start := make(chan struct{})
	results := make(chan error, n)
	for range n {
		go func() {
			<-start
			_, err := svc.ClaimFreeTrial(ctx, u.ID, offer.FreeTrialExpectation)
			results <- err
		}()
	}
	close(start)
	successes := 0
	for range n {
		if err := <-results; err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, service.ErrFreeTrialClaimed)
		}
	}
	require.Equal(t, 1, successes)
	history, err := svc.GetUserHistory(ctx, u.ID, 20)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, card.QuotaUSD, history[0].Value)
	list, err := subscriptions.ListActiveUserSubscriptions(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	sub := &list[0]
	require.Equal(t, &card.QuotaUSD, sub.Group.WeeklyLimitUSD)
	require.Equal(t, 7*24*time.Hour, sub.ExpiresAt.Sub(sub.StartsAt))
	group, err := groups.GetByID(ctx, g.ID)
	require.NoError(t, err)
	require.Equal(t, 100.0, *group.WeeklyLimitUSD)
	member := &service.User{ID: u.ID}
	require.NoError(t, billing.CheckBillingEligibility(ctx, member, nil, group, sub, group.Platform))
	_, err = billing.ReserveFixedCharge(ctx, member, nil, group, sub, 5.26)
	require.ErrorIs(t, err, service.ErrWeeklyLimitExceeded)
	require.NoError(t, subscriptions.RecordUsage(ctx, sub.ID, card.QuotaUSD))
	require.ErrorIs(t, billing.CheckBillingEligibility(ctx, member, nil, group, sub, group.Platform), service.ErrWeeklyLimitExceeded)
	progress, err := subscriptions.GetSubscriptionProgress(ctx, sub.ID)
	require.NoError(t, err)
	require.Equal(t, card.QuotaUSD, progress.Weekly.LimitUSD)
	require.Zero(t, progress.Weekly.RemainingUSD)

	// A normal subscription on the same group must not inherit the trial cap.
	paid, _, err := subscriptions.AssignOrExtendSubscription(ctx, &service.AssignSubscriptionInput{UserID: u.ID, GroupID: g.ID, ValidityDays: 30})
	require.NoError(t, err)
	require.Nil(t, paid.TrialQuotaUSD)
	require.WithinDuration(t, paid.StartsAt.AddDate(0, 0, 30), paid.ExpiresAt, time.Second)
	require.Equal(t, 100.0, *paid.Group.WeeklyLimitUSD)
	require.Zero(t, paid.WeeklyUsageUSD)
	_, err = svc.ClaimFreeTrial(ctx, u.ID, offer.FreeTrialExpectation)
	require.ErrorIs(t, err, service.ErrFreeTrialIneligible)
}

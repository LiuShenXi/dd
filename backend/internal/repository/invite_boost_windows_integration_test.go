//go:build integration

package repository

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestInviteBoostWindowSettlement(t *testing.T) {
	for _, mode := range []string{"trial", "monthly"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			client := testEntTx(t).Client()
			user := client.User.Create().SetEmail("window-boost@example.test").SetPasswordHash("hash").SaveX(ctx)
			friend := client.User.Create().SetEmail("window-friend@example.test").SetPasswordHash("hash").SaveX(ctx)
			group := client.Group.Create().SetName("window-boost").SetPlatform(service.PlatformOpenAI).
				SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(10)
			if mode == "trial" {
				group.SetDailyLimitUsd(5).SetWeeklyLimitUsd(5).SetMonthlyLimitUsd(5)
			}
			g := group.SaveX(ctx)
			start := time.Now().UTC().Add(-8 * 24 * time.Hour).Truncate(time.Microsecond)
			create := client.UserSubscription.Create().SetUserID(user.ID).SetGroupID(g.ID).
				SetStartsAt(start).SetExpiresAt(start.Add(28 * 24 * time.Hour)).
				SetDailyWindowStart(start).SetWeeklyWindowStart(start).SetMonthlyWindowStart(start)
			if mode == "trial" {
				create.SetTrialQuotaUsd(5)
			}
			sub := create.SaveX(ctx)
			// Exactly two cards are live. The rest must not appear in the
			// balance or be consumed, even on an oversized final charge.
			_, err := client.ExecContext(ctx, `
				INSERT INTO invite_boost_cards
				    (inviter_id, invitee_id, slot, subscription_id, starts_at, expires_at, amount_usd, remaining_usd, claimed_at)
				SELECT user_id, $1, n, id,
				    CASE WHEN n=3 THEN starts_at - interval '1 second' ELSE starts_at END,
				    CASE WHEN n=4 THEN now() - interval '1 day' ELSE expires_at END, 50, 50,
				    CASE WHEN n=5 THEN NULL WHEN n=6 THEN now()+interval '1 day' ELSE starts_at END
				FROM user_subscriptions CROSS JOIN generate_series(1,6) AS n WHERE id=$2`, friend.ID, sub.ID)
			require.NoError(t, err)
			repo := NewUserSubscriptionRepository(client)
			load := func() *service.UserSubscription {
				t.Helper()
				out, err := repo.GetActiveByUserIDAndGroupID(ctx, user.ID, g.ID)
				require.NoError(t, err)
				require.Equal(t, 100.0, out.InviteBoostTotalUSD)
				return out
			}
			require.Equal(t, 100.0, load().InviteBoostRemainingUSD)
			if mode == "trial" {
				require.NoError(t, repo.IncrementUsage(ctx, sub.ID, 25))
				got := load()
				require.Equal(t, 5.0, got.WeeklyUsageUSD)
				require.Equal(t, 5.0, got.DailyUsageUSD)
				require.Equal(t, 5.0, got.MonthlyUsageUSD)
				require.Equal(t, 80.0, got.InviteBoostRemainingUSD)
				require.NoError(t, repo.IncrementUsage(ctx, sub.ID, 81))
				got = load()
				require.Zero(t, got.InviteBoostRemainingUSD)
				require.Equal(t, 6.0, got.WeeklyUsageUSD)
				require.False(t, got.CheckWeeklyLimit(got.Group, 0))
			} else {
				require.NoError(t, repo.IncrementUsage(ctx, sub.ID, 15))
				require.Equal(t, 95.0, load().InviteBoostRemainingUSD)
				require.NoError(t, repo.ResetWeeklyUsage(ctx, sub.ID, &start, start.Add(7*24*time.Hour)))
				require.NoError(t, repo.IncrementUsage(ctx, sub.ID, 12))
				got := load()
				require.Equal(t, 10.0, got.WeeklyUsageUSD)
				require.Equal(t, 20.0, got.MonthlyUsageUSD)
				require.Equal(t, 93.0, got.InviteBoostRemainingUSD)
			}
		})
	}
}

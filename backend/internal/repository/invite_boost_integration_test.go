//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func enableInviteBoost(t *testing.T) (*service.AffiliateService, *service.SettingService) {
	t.Helper()
	client := testEntClient(t)
	repo := NewSettingRepository(client)
	for _, key := range []string{service.SettingKeyInviteBoost, service.SettingKeyAffiliateEnabled} {
		old, err := repo.GetValue(t.Context(), key)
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
		})
	}
	require.NoError(t, repo.Set(t.Context(), service.SettingKeyAffiliateEnabled, "false"))
	settings := service.NewSettingService(repo, nil)
	require.NoError(t, settings.SetInviteBoostSettings(t.Context(), service.InviteBoostSettings{
		Enabled: true, CardCount: 2, MinAmountUSD: 50, TrialAmountUSD: 30,
	}))
	aff := service.NewAffiliateService(NewAffiliateRepository(client, integrationDB), settings, nil, nil)
	require.False(t, aff.IsEnabled(t.Context()))
	return aff, settings
}

func bindBoostFriend(t *testing.T, aff *service.AffiliateService, owner, friend int64) {
	t.Helper()
	ctx := t.Context()
	inviter, err := aff.EnsureUserAffiliate(ctx, owner)
	require.NoError(t, err)
	require.NoError(t, aff.BindInviterByCode(ctx, friend, inviter.AffCode))
	bound, err := aff.EnsureUserAffiliate(ctx, friend)
	require.NoError(t, err)
	require.Equal(t, &owner, bound.InviterID)
}

func inviteTestOrder(friend int64, kind string, days int, amount float64) error {
	_, err := integrationDB.Exec(`INSERT INTO payment_orders
		(user_id,out_trade_no,order_type,subscription_days,amount,pay_amount,paid_at,completed_at,status,expires_at)
		VALUES ($1,$2,$3,$4,$5,$5,now(),now(),'COMPLETED',now()+interval '1 hour')`,
		friend, uuid.NewString(), kind, days, amount)
	return err
}

func TestInviteBoostTrialAndShopFirstOpening(t *testing.T) {
	ctx := t.Context()
	aff, settings := enableInviteBoost(t)
	f := newVoucherFixture(t)
	client := testEntClient(t)
	owner := mustCreateUser(t, client, &service.User{})
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(5).SaveX(ctx)
	start := time.Now().UTC().Add(-8 * 24 * time.Hour).Truncate(time.Microsecond)
	sub := client.UserSubscription.Create().SetUserID(owner.ID).SetGroupID(group.ID).
		SetStartsAt(start).SetExpiresAt(start.Add(28 * 24 * time.Hour)).SetTrialQuotaUsd(5).SaveX(ctx)
	bindBoostFriend(t, aff, owner.ID, f.user)
	require.NoError(t, inviteTestOrder(f.user, "balance", 28, 10))
	require.NoError(t, inviteTestOrder(f.user, "subscription", 7, 100))
	require.NoError(t, inviteTestOrder(f.user, "subscription", 28, 0))
	detail, err := aff.GetInviteBoosts(ctx, owner.ID)
	require.NoError(t, err)
	require.Empty(t, detail.Cards)

	code := f.issue(t, f.plan, f.gpt, 0)
	for _, voucher := range []string{code, code, f.issue(t, f.plan, f.gpt, 0)} {
		_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, voucher)
		require.NoError(t, err)
	}
	require.NoError(t, inviteTestOrder(f.user, "subscription", 30, 20))
	detail, err = aff.GetInviteBoosts(ctx, owner.ID)
	require.NoError(t, err)
	require.Len(t, detail.Cards, 2)
	for _, card := range detail.Cards {
		require.Equal(t, 30.0, card.AmountUSD)
		require.Equal(t, 30.0, card.RemainingUSD)
		require.Equal(t, "available", card.Status)
		require.Equal(t, group.Name, card.GroupName)
		require.True(t, card.ExpiresAt.Equal(sub.ExpiresAt))
	}
	_, err = aff.ClaimInviteBoost(ctx, f.user, detail.Cards[0].ID)
	require.ErrorIs(t, err, service.ErrInviteBoostUnavailable)
	require.NoError(t, settings.SetInviteBoostSettings(ctx, service.InviteBoostSettings{
		Enabled: false, CardCount: 3, MinAmountUSD: 90, TrialAmountUSD: 12,
	}))
	results := make(chan error, 8)
	for range 8 {
		go func() {
			_, claimErr := aff.ClaimInviteBoost(ctx, owner.ID, detail.Cards[0].ID)
			results <- claimErr
		}()
	}
	for range 8 {
		require.NoError(t, <-results)
	}
	_, err = aff.ClaimInviteBoost(ctx, owner.ID, detail.Cards[1].ID)
	require.NoError(t, err)
	subs := NewUserSubscriptionRepository(client)
	got, err := subs.GetActiveByUserIDAndGroupID(ctx, owner.ID, group.ID)
	require.NoError(t, err)
	require.Equal(t, 60.0, got.InviteBoostRemainingUSD)
	require.Equal(t, 65.0, *got.ForDisplay(got.Group).Group.WeeklyLimitUSD)
	require.NoError(t, subs.IncrementUsage(ctx, sub.ID, 45))
	got, err = subs.GetActiveByUserIDAndGroupID(ctx, owner.ID, group.ID)
	require.NoError(t, err)
	require.Equal(t, 20.0, got.InviteBoostRemainingUSD)
	require.Zero(t, client.User.GetX(ctx, owner.ID).Balance)

	client.UserSubscription.UpdateOneID(sub.ID).SetStartsAt(time.Now()).ClearTrialQuotaUsd().ExecX(ctx)
	_, err = aff.ClaimInviteBoost(ctx, owner.ID, detail.Cards[0].ID)
	require.ErrorIs(t, err, service.ErrInviteBoostUnavailable)
	got, err = subs.GetActiveByUserIDAndGroupID(ctx, owner.ID, group.ID)
	require.NoError(t, err)
	require.Zero(t, got.InviteBoostRemainingUSD)
}

func TestInviteBoostTrialAmountLegacyAndSnapshot(t *testing.T) {
	ctx := t.Context()
	aff, settings := enableInviteBoost(t)
	client := testEntClient(t)
	repo := NewSettingRepository(client)
	owner := mustCreateUser(t, client, &service.User{})
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(5).SaveX(ctx)
	start := time.Now().UTC().Add(-time.Hour)
	sub := client.UserSubscription.Create().SetUserID(owner.ID).SetGroupID(group.ID).
		SetStartsAt(start).SetExpiresAt(start.Add(28 * 24 * time.Hour)).SetTrialQuotaUsd(5).SaveX(ctx)
	purchase := func() {
		t.Helper()
		friend := mustCreateUser(t, client, &service.User{})
		bindBoostFriend(t, aff, owner.ID, friend.ID)
		require.NoError(t, inviteTestOrder(friend.ID, "subscription", 28, 99))
	}

	// An old campaign may have a custom minimum. Reading or issuing from it
	// must not silently write a new default back to settings.
	const legacy = `{"enabled":true,"card_count":2,"min_amount_usd":67.25}`
	require.NoError(t, repo.Set(ctx, service.SettingKeyInviteBoost, legacy))
	purchase()
	detail, err := aff.GetInviteBoosts(ctx, owner.ID)
	require.NoError(t, err)
	require.Equal(t, 67.25, detail.TrialAmountUSD)
	require.Len(t, detail.Cards, 2)
	for _, card := range detail.Cards {
		require.Equal(t, 67.25, card.AmountUSD)
	}
	raw, err := repo.GetValue(ctx, service.SettingKeyInviteBoost)
	require.NoError(t, err)
	require.JSONEq(t, legacy, raw)

	// Retain both the partially spent card and its unclaimed sibling across
	// changes to the campaign. Each subsequent friend gets the current value.
	_, err = aff.ClaimInviteBoost(ctx, owner.ID, detail.Cards[0].ID)
	require.NoError(t, err)
	require.NoError(t, NewUserSubscriptionRepository(client).IncrementUsage(ctx, sub.ID, 7.25))
	detail, err = aff.GetInviteBoosts(ctx, owner.ID)
	require.NoError(t, err)
	require.Equal(t, 65.0, detail.Cards[0].RemainingUSD)
	require.Equal(t, 67.25, detail.Cards[1].RemainingUSD)
	for _, amount := range []float64{30.25, 0.01, 1_000_000} {
		previous := detail.Cards
		require.NoError(t, settings.SetInviteBoostSettings(ctx, service.InviteBoostSettings{
			Enabled: true, CardCount: 2, MinAmountUSD: 50, TrialAmountUSD: amount,
		}))
		purchase()
		detail, err = aff.GetInviteBoosts(ctx, owner.ID)
		require.NoError(t, err)
		require.Len(t, detail.Cards, len(previous)+2)
		require.Equal(t, previous, detail.Cards[2:])
		for _, card := range detail.Cards[:2] {
			require.Equal(t, amount, card.AmountUSD)
			require.Equal(t, amount, card.RemainingUSD)
		}
	}
}

func TestInviteBoostInvalidTrialAmountDoesNotBlockCheckout(t *testing.T) {
	ctx := t.Context()
	aff, settings := enableInviteBoost(t)
	client := testEntClient(t)
	repo := NewSettingRepository(client)
	owner := mustCreateUser(t, client, &service.User{})
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(5).SaveX(ctx)
	start := time.Now().UTC().Add(-time.Hour)
	client.UserSubscription.Create().SetUserID(owner.ID).SetGroupID(group.ID).
		SetStartsAt(start).SetExpiresAt(start.Add(28 * 24 * time.Hour)).SetTrialQuotaUsd(5).SaveX(ctx)
	for _, invalid := range []string{"0", "0.001", "30.123", "1000000.01", "null", `"30"`} {
		// Bind with a valid campaign, then simulate a malformed stored setting
		// bypassing the administrative validation.
		require.NoError(t, settings.SetInviteBoostSettings(ctx, service.InviteBoostSettings{
			Enabled: true, CardCount: 2, MinAmountUSD: 50, TrialAmountUSD: 30,
		}))
		friend := mustCreateUser(t, client, &service.User{})
		bindBoostFriend(t, aff, owner.ID, friend.ID)
		raw := `{"enabled":true,"card_count":2,"min_amount_usd":50,"trial_amount_usd":` + invalid + `}`
		require.NoError(t, repo.Set(ctx, service.SettingKeyInviteBoost, raw))
		require.NoError(t, inviteTestOrder(friend.ID, "subscription", 28, 99), invalid)
		requireInviteBoostCount(t, aff, owner.ID, 0)
	}
}

func TestInviteBoostPaidMonthOnceAcrossChannels(t *testing.T) {
	ctx := t.Context()
	aff, _ := enableInviteBoost(t)
	repo, owner, group, plan := newSyntheticCarpoolTermDependencies(t)
	friend := mustCreateUser(t, testEntClient(t), &service.User{})
	bindBoostFriend(t, aff, owner, friend.ID)
	term, _, err := repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{
		UserID: owner, GroupID: group, PlanID: plan, ActorID: owner, Mode: "new",
		Operation: carpoolTestOperation("open_term", owner),
	})
	require.NoError(t, err)
	// Both first checkouts may finish together. Only a single pair is granted.
	done := make(chan error, 2)
	for _, days := range []int{28, 30} {
		go func() { done <- inviteTestOrder(friend.ID, "subscription", days, 100) }()
	}
	for range 2 {
		require.NoError(t, <-done)
	}
	detail, err := aff.GetInviteBoosts(ctx, owner)
	require.NoError(t, err)
	require.Len(t, detail.Cards, 2)
	require.Equal(t, decimal.Max(decimal.NewFromInt(50), term.PlanSnapshot.BoostAmountUSD).InexactFloat64(), detail.Cards[0].AmountUSD)
	require.True(t, detail.Cards[0].ExpiresAt.Equal(term.ExpiresAt))
	claimed, err := aff.ClaimInviteBoost(ctx, owner, detail.Cards[0].ID)
	require.NoError(t, err)
	require.Equal(t, "active", claimed.Status)
}

func TestInviteBoostManualCarpoolWithoutReceipt(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	f := newVoucherFixture(t)
	bindBoostFriend(t, aff, owner, f.user)

	// A friend can already have a 28-day trial when an admin opens their first month.
	client := testEntClient(t)
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(5).SaveX(ctx)
	start := carpoolDatabaseNow(t, ctx)
	client.UserSubscription.Create().SetUserID(f.user).SetGroupID(group.ID).
		SetStartsAt(start).SetExpiresAt(start.AddDate(0, 0, 28)).SetTrialQuotaUsd(5).SaveX(ctx)
	requireInviteBoostCount(t, aff, owner, 0)

	params := domain.CreateCarpoolTermParams{
		UserID: f.user, GroupID: f.gpt, PlanID: f.plan, ActorID: f.actor,
		Operation: carpoolTestOperation("open_term", f.actor),
	}
	term, _, err := f.repo.CreateTerm(ctx, params)
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermActive, term.Status)
	requireInviteBoostCount(t, aff, owner, 2)
	var receipts int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT count(*) FROM carpool_payments WHERE term_id=$1`, term.ID).Scan(&receipts))
	require.Zero(t, receipts)

	replay, _, err := f.repo.CreateTerm(ctx, params)
	require.NoError(t, err)
	require.Equal(t, term.ID, replay.ID)
	_, err = f.repo.RecordPayment(ctx, term.ID, f.actor, *inviteBoostPrepayment(t), carpoolTestOperation("payment", f.actor))
	require.NoError(t, err)
	renewal, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, f.issue(t, f.plan, f.gpt, 0))
	require.NoError(t, err)
	require.True(t, renewal.Renewed)
	requireInviteBoostCount(t, aff, owner, 2)
}

func TestInviteBoostManualMonthStartsWithoutReceipt(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	f := newVoucherFixture(t)
	bindBoostFriend(t, aff, owner, f.user)
	start := carpoolDatabaseNow(t, ctx).Add(time.Hour)
	term, _, err := f.repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{
		UserID: f.user, GroupID: f.gpt, PlanID: f.plan, ActorID: f.actor, StartsAt: &start,
		Operation: carpoolTestOperation("open_term", f.actor),
	})
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermPending, term.Status)
	requireInviteBoostCount(t, aff, owner, 0)

	startInviteBoostPrepaidMonth(t, f.user)
	_, err = f.repo.EnsureCurrentCycle(ctx, term.ID, carpoolDatabaseNow(t, ctx))
	require.NoError(t, err)
	requireInviteBoostCount(t, aff, owner, 2)
}

func TestInviteBoostManualDualMonthGrantsOnePair(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	f := newVoucherFixture(t)
	bindBoostFriend(t, aff, owner, f.user)
	dual, err := f.repo.CreateDualTerm(ctx, domain.CreateCarpoolDualTermParams{
		UserID: f.user, GPTGroupID: f.gpt, GeminiGroupID: f.gemini, ActorID: f.actor,
		PlanID:    f.planID(t, domain.CarpoolDualScopeID, "four_seat"),
		Operation: carpoolTestOperation("open_dual_term", f.actor),
	})
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermActive, dual.Status)
	require.True(t, dual.PaymentNetCNY.IsZero())
	requireInviteBoostCount(t, aff, owner, 2)
}

func TestInviteBoostManualWindowMonth(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	client := testEntClient(t)
	admin := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(100).SaveX(ctx)
	friend := mustCreateUser(t, client, &service.User{})
	bindBoostFriend(t, aff, owner, friend.ID)
	start := carpoolDatabaseNow(t, ctx)
	sub := client.UserSubscription.Create().SetUserID(friend.ID).SetGroupID(group.ID).SetAssignedBy(admin.ID).
		SetStartsAt(start).SetExpiresAt(start.AddDate(0, 0, 30)).SaveX(ctx)
	requireInviteBoostCount(t, aff, owner, 2)
	client.UserSubscription.UpdateOneID(sub.ID).SetExpiresAt(start.AddDate(0, 0, 60)).ExecX(ctx)
	require.NoError(t, inviteTestOrder(friend.ID, "subscription", 30, 100))
	requireInviteBoostCount(t, aff, owner, 2)

	// A conversion reuses the trial row. Only the new formal term qualifies.
	other := mustCreateUser(t, client, &service.User{})
	bindBoostFriend(t, aff, owner, other.ID)
	start = carpoolDatabaseNow(t, ctx)
	trial := client.UserSubscription.Create().SetUserID(other.ID).SetGroupID(group.ID).
		SetStartsAt(start).SetExpiresAt(start.AddDate(0, 0, 28)).SetTrialQuotaUsd(5).SaveX(ctx)
	requireInviteBoostCount(t, aff, owner, 2)
	start = carpoolDatabaseNow(t, ctx)
	client.UserSubscription.UpdateOneID(trial.ID).ClearTrialQuotaUsd().SetAssignedBy(admin.ID).
		SetStartsAt(start).SetExpiresAt(start.AddDate(0, 0, 28)).ExecX(ctx)
	requireInviteBoostCount(t, aff, owner, 4)
}

func TestInviteBoostNoEligibleInviterAtFirstPurchase(t *testing.T) {
	ctx := t.Context()
	aff, _ := enableInviteBoost(t)
	client := testEntClient(t)
	owner := mustCreateUser(t, client, &service.User{})
	friend := mustCreateUser(t, client, &service.User{})
	bindBoostFriend(t, aff, owner.ID, friend.ID)
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformAnthropic).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SaveX(ctx)
	sub := client.UserSubscription.Create().SetUserID(owner.ID).SetGroupID(group.ID).
		SetStartsAt(time.Now().Add(-time.Hour)).SetExpiresAt(time.Now().Add(7 * 24 * time.Hour)).SaveX(ctx)
	require.NoError(t, inviteTestOrder(friend.ID, "subscription", 28, 50))
	client.UserSubscription.UpdateOneID(sub.ID).SetExpiresAt(time.Now().Add(28 * 24 * time.Hour)).ExecX(ctx)
	require.NoError(t, inviteTestOrder(friend.ID, "subscription", 28, 50))
	detail, err := aff.GetInviteBoosts(ctx, owner.ID)
	require.NoError(t, err)
	require.Empty(t, detail.Cards)
}

func TestInviteBoostCheckoutTransitionAndRollback(t *testing.T) {
	ctx := t.Context()
	aff, settings := enableInviteBoost(t)
	client := testEntClient(t)
	owner := mustCreateUser(t, client, &service.User{})
	friend := mustCreateUser(t, client, &service.User{})
	group := client.Group.Create().SetName(uuid.NewString()).SetPlatform(service.PlatformOpenAI).
		SetSubscriptionType(service.SubscriptionTypeSubscription).SetWeeklyLimitUsd(25).SaveX(ctx)
	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	sub := client.UserSubscription.Create().SetUserID(owner.ID).SetGroupID(group.ID).
		SetStartsAt(start).SetExpiresAt(start.Add(30 * 24 * time.Hour)).SaveX(ctx)
	bindBoostFriend(t, aff, owner.ID, friend.ID)
	require.NoError(t, settings.SetInviteBoostSettings(ctx, service.InviteBoostSettings{
		Enabled: true, CardCount: 3, MinAmountUSD: 60.25, TrialAmountUSD: 75,
	}))

	// Claude term snapshots never qualify, even if a legacy plan has inconsistent days.
	_, err := integrationDB.ExecContext(ctx, `INSERT INTO payment_orders
		(user_id,out_trade_no,order_type,subscription_days,amount,pay_amount,paid_at,completed_at,status,expires_at,subscription_quota_snapshot)
		VALUES ($1,$2,'subscription',30,99,99,now(),now(),'COMPLETED',now()+interval '1 hour','{"mode":"term","platform":"anthropic","duration_seconds":604800}')`,
		friend.ID, uuid.NewString())
	require.NoError(t, err)
	var id int64
	require.NoError(t, integrationDB.QueryRowContext(ctx, `INSERT INTO payment_orders
		(user_id,out_trade_no,order_type,subscription_days,amount,pay_amount,paid_at,status,expires_at)
		VALUES ($1,$2,'subscription',30,99,99,now(),'RECHARGING',now()+interval '1 hour') RETURNING id`,
		friend.ID, uuid.NewString()).Scan(&id))
	requireInviteBoostCount(t, aff, owner.ID, 0)

	const complete = `UPDATE payment_orders SET status='COMPLETED',completed_at=now() WHERE id=$1`
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, complete, id)
	require.NoError(t, err)
	var granted int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT count(*) FROM invite_boost_cards WHERE invitee_id=$1`, friend.ID).Scan(&granted))
	require.Equal(t, 3, granted)
	require.NoError(t, tx.Rollback())
	requireInviteBoostCount(t, aff, owner.ID, 0)
	_, err = integrationDB.ExecContext(ctx, complete, id)
	require.NoError(t, err)
	detail, err := aff.GetInviteBoosts(ctx, owner.ID)
	require.NoError(t, err)
	require.Len(t, detail.Cards, 3)
	for _, card := range detail.Cards {
		require.Equal(t, 60.25, card.AmountUSD)
		require.True(t, sub.ExpiresAt.Equal(card.ExpiresAt))
	}

	// An old order can return to COMPLETED after a refund fails. It is
	// still the same historical purchase and cannot earn a new grant.
	previous := mustCreateUser(t, client, &service.User{})
	require.NoError(t, inviteTestOrder(previous.ID, "subscription", 28, 99))
	bindBoostFriend(t, aff, owner.ID, previous.ID)
	for _, status := range []string{"REFUNDING", "COMPLETED"} {
		_, err = integrationDB.ExecContext(ctx, `UPDATE payment_orders SET status=$1 WHERE user_id=$2`, status, previous.ID)
		require.NoError(t, err)
	}
	require.NoError(t, inviteTestOrder(previous.ID, "subscription", 28, 99))
	requireInviteBoostCount(t, aff, owner.ID, 3)
}

package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/ent/schema/mixins"
	"github.com/Wei-Shaw/sub2api/ent/setting"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// Exercise the production Ent queries and transaction on an isolated SQLite
// database. SQLite lacks row locks, so record and strip just those clauses.
// Real lock contention must be tested on PostgreSQL.
type trialTestDriver struct {
	*entsql.Driver
	userLocked bool
}

type trialTestTx struct {
	dialect.Tx
	driver *trialTestDriver
}

func (d *trialTestDriver) Tx(ctx context.Context) (dialect.Tx, error) {
	tx, err := d.Driver.Tx(ctx)
	if err != nil {
		return nil, err
	}
	return &trialTestTx{Tx: tx, driver: d}, nil
}

func (tx *trialTestTx) Query(ctx context.Context, query string, args, v any) error {
	if strings.Contains(query, "FROM \"users\"") && strings.HasSuffix(query, " FOR UPDATE") {
		tx.driver.userLocked = true
	}
	query = strings.TrimSuffix(strings.TrimSuffix(query, " FOR UPDATE"), " FOR SHARE")
	return tx.Tx.Query(ctx, query, args, v)
}

type trialTestSettings struct {
	SettingRepository
	client *dbent.Client
}

func (s trialTestSettings) GetValue(ctx context.Context, key string) (string, error) {
	row, err := s.client.Setting.Query().Where(setting.KeyEQ(key)).Only(ctx)
	if dbent.IsNotFound(err) {
		return "", ErrSettingNotFound
	}
	if err != nil {
		return "", err
	}
	return row.Value, nil
}

type trialFixture struct {
	driver   *trialTestDriver
	client   *dbent.Client
	svc      *RedeemService
	userID   int64
	expected FreeTrialExpectation
}

func newTrialFixture(t *testing.T) trialFixture {
	t.Helper()
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	driver := &trialTestDriver{Driver: entsql.OpenDB(dialect.Postgres, db)}
	client := dbent.NewClient(dbent.Driver(driver))

	u := client.User.Create().SetEmail("trial@example.test").SetPasswordHash("hash").SaveX(ctx)
	g := client.Group.Create().SetName("GPT trial").SetPlatform(PlatformOpenAI).
		SetSubscriptionType(SubscriptionTypeSubscription).SaveX(ctx)
	card := FreeTrialWeekCard{Enabled: true, GroupID: g.ID, QuotaUSD: 7.25, ValidityDays: 7}
	raw, err := json.Marshal(card)
	require.NoError(t, err)
	client.Setting.Create().SetKey(SettingKeyFreeTrialWeekCard).SetValue(string(raw)).ExecX(ctx)
	subs := NewSubscriptionService(nil, nil, nil, client, nil)
	t.Cleanup(subs.Stop)
	svc := NewRedeemService(nil, nil, subs, nil, nil, client, nil, nil)
	svc.SetSettingService(NewSettingService(trialTestSettings{client: client}, nil))
	return trialFixture{
		driver: driver, client: client, svc: svc, userID: u.ID,
		expected: FreeTrialExpectation{AmountUSD: card.QuotaUSD, GroupID: g.ID, ValidityDays: card.ValidityDays},
	}
}

func TestFreeTrialClaimOnce(t *testing.T) {
	ctx := t.Context()
	f := newTrialFixture(t)
	offer, err := f.svc.GetFreeTrialOffer(ctx, f.userID)
	require.NoError(t, err)
	require.True(t, offer.Enabled)
	require.True(t, offer.Eligible)
	require.False(t, offer.Claimed)
	require.Equal(t, f.expected.AmountUSD, offer.AmountUSD)
	require.Equal(t, f.expected.GroupID, offer.GroupID)
	require.Equal(t, f.expected.ValidityDays, offer.ValidityDays)
	require.Zero(t, f.client.UserSubscription.Query().CountX(ctx))
	require.Zero(t, f.client.RedeemCode.Query().CountX(ctx))

	result, err := f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
	require.NoError(t, err)
	require.True(t, f.driver.userLocked)
	require.True(t, result.Claimed)
	require.False(t, result.Eligible)
	sub := f.client.UserSubscription.Query().OnlyX(ctx)
	require.Equal(t, result.SubscriptionID, sub.ID)
	require.Equal(t, f.userID, sub.UserID)
	require.Equal(t, f.expected.GroupID, sub.GroupID)
	require.Equal(t, SubscriptionStatusActive, sub.Status)
	require.Equal(t, 7*24*time.Hour, sub.ExpiresAt.Sub(sub.StartsAt))
	require.True(t, sub.ExpiresAt.Equal(result.ExpiresAt))
	require.Equal(t, &sub.StartsAt, sub.WeeklyWindowStart)
	require.Equal(t, &f.expected.AmountUSD, sub.TrialQuotaUsd)
	require.Nil(t, f.client.Group.GetX(ctx, sub.GroupID).WeeklyLimitUsd)
	require.Zero(t, f.client.User.GetX(ctx, f.userID).Balance)
	history := f.client.RedeemCode.Query().OnlyX(ctx)
	require.Equal(t, RedeemTypeSubscription, history.Type)
	require.Equal(t, StatusUsed, history.Status)
	require.Equal(t, &f.userID, history.UsedBy)
	require.NotNil(t, history.UsedAt)
	require.Equal(t, &sub.GroupID, history.GroupID)
	require.Equal(t, f.expected.ValidityDays, history.ValidityDays)
	require.Equal(t, f.expected.AmountUSD, history.Value)
	require.NotNil(t, history.Notes)
	require.Equal(t, "GPT 体验卡", *history.Notes)
	require.Equal(t, history.Notes, sub.Notes)

	for _, revoke := range []bool{false, true} {
		if revoke {
			f.client.UserSubscription.UpdateOneID(sub.ID).SetDeletedAt(time.Now()).SetNotes("updated").ExecX(ctx)
		}
		offer, err = f.svc.GetFreeTrialOffer(ctx, f.userID)
		require.NoError(t, err)
		require.False(t, offer.Eligible)
		require.True(t, offer.Claimed)
		_, err = f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
		require.ErrorIs(t, err, ErrFreeTrialClaimed)
		stored := f.client.UserSubscription.Query().OnlyX(mixins.SkipSoftDelete(ctx))
		require.Equal(t, sub.ExpiresAt, stored.ExpiresAt)
		require.Equal(t, 1, f.client.RedeemCode.Query().CountX(ctx))
	}
}

func TestFreeTrialSubscriptionHistory(t *testing.T) {
	for _, tc := range []string{"active", "expired", "suspended", "revoked", "carpool"} {
		t.Run(tc, func(t *testing.T) {
			ctx := t.Context()
			f := newTrialFixture(t)
			g := f.client.Group.Create().SetName("Historical group").SetSubscriptionType(SubscriptionTypeSubscription).SaveX(ctx)
			now := time.Now()
			if tc == "carpool" {
				f.client.CarpoolTerm.Create().SetUserID(f.userID).SetGroupID(g.ID).SetScopeID(1).
					SetPlanID(1).SetPlanSnapshot(map[string]any{}).SetCreatedBy(f.userID).
					SetStartsAt(now.Add(-30 * 24 * time.Hour)).SetExpiresAt(now.Add(-time.Hour)).
					SetStatus("expired").ExecX(ctx)
			} else {
				sub := f.client.UserSubscription.Create().SetGroupID(g.ID).SetUserID(f.userID).
					SetStartsAt(now.Add(-24 * time.Hour)).SetExpiresAt(now.Add(24 * time.Hour))
				switch tc {
				case "expired":
					sub.SetStatus(SubscriptionStatusExpired).SetExpiresAt(now.Add(-time.Hour))
				case "suspended":
					sub.SetStatus(SubscriptionStatusSuspended)
				case "revoked":
					sub.SetDeletedAt(now)
				}
				sub.ExecX(ctx)
			}
			offer, err := f.svc.GetFreeTrialOffer(ctx, f.userID)
			require.NoError(t, err)
			require.False(t, offer.Eligible)
			require.False(t, offer.Claimed)
			_, err = f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
			require.ErrorIs(t, err, ErrFreeTrialIneligible)
			require.Zero(t, f.client.RedeemCode.Query().CountX(ctx))
		})
	}
}

func TestFreeTrialSettingsChangeOnlyAffectsFutureClaims(t *testing.T) {
	ctx := t.Context()
	f := newTrialFixture(t)
	oldUser := f.client.User.Create().SetEmail("older@example.test").SetPasswordHash("hash").
		SetCreatedAt(time.Now().AddDate(-1, 0, 0)).SaveX(ctx)
	f.client.Group.UpdateOneID(f.expected.GroupID).SetWeeklyLimitUsd(50).ExecX(ctx)
	first, err := f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
	require.NoError(t, err)

	offer, err := f.svc.GetFreeTrialOffer(ctx, oldUser.ID)
	require.NoError(t, err)
	require.True(t, offer.Eligible)
	require.Equal(t, f.expected.AmountUSD, offer.AmountUSD)
	updated := FreeTrialWeekCard{Enabled: true, QuotaUSD: 5, GroupID: offer.GroupID, ValidityDays: 28}
	raw, err := json.Marshal(updated)
	require.NoError(t, err)
	f.client.Setting.Update().SetValue(string(raw)).ExecX(ctx)
	_, err = f.svc.ClaimFreeTrial(ctx, oldUser.ID, f.expected)
	require.ErrorIs(t, err, ErrFreeTrialChanged)

	newOffer, err := f.svc.GetFreeTrialOffer(ctx, oldUser.ID)
	require.NoError(t, err)
	require.Equal(t, updated.QuotaUSD, newOffer.AmountUSD)
	require.Equal(t, 28, newOffer.ValidityDays)
	stale := newOffer.FreeTrialExpectation
	stale.ValidityDays = offer.ValidityDays
	_, err = f.svc.ClaimFreeTrial(ctx, oldUser.ID, stale)
	require.ErrorIs(t, err, ErrFreeTrialChanged)
	second, err := f.svc.ClaimFreeTrial(ctx, oldUser.ID, FreeTrialExpectation{
		AmountUSD: newOffer.AmountUSD, GroupID: newOffer.GroupID, ValidityDays: newOffer.ValidityDays,
	})
	require.NoError(t, err)
	original := f.client.UserSubscription.GetX(ctx, first.SubscriptionID)
	current := f.client.UserSubscription.GetX(ctx, second.SubscriptionID)
	require.Equal(t, &f.expected.AmountUSD, original.TrialQuotaUsd)
	require.Equal(t, &updated.QuotaUSD, current.TrialQuotaUsd)
	require.Equal(t, 7*24*time.Hour, original.ExpiresAt.Sub(original.StartsAt))
	require.Equal(t, 28*24*time.Hour, current.ExpiresAt.Sub(current.StartsAt))
	require.True(t, current.ExpiresAt.Equal(second.ExpiresAt))
	require.Equal(t, 28, second.ValidityDays)
	require.Equal(t, 2, f.client.RedeemCode.Query().CountX(ctx))
}

func TestFreeTrialRevalidatesAtClaim(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(context.Context, trialFixture)
		want   error
	}{
		{"disabled", func(ctx context.Context, f trialFixture) { f.client.Setting.Delete().ExecX(ctx) }, ErrFreeTrialDisabled},
		{"group disabled", func(ctx context.Context, f trialFixture) {
			f.client.Group.UpdateOneID(f.expected.GroupID).SetStatus(StatusDisabled).ExecX(ctx)
		}, ErrFreeTrialInvalid},
		{"lower group cap", func(ctx context.Context, f trialFixture) {
			f.client.Group.UpdateOneID(f.expected.GroupID).SetWeeklyLimitUsd(5).ExecX(ctx)
		}, ErrFreeTrialInvalid},
		{"admin", func(ctx context.Context, f trialFixture) {
			f.client.User.UpdateOneID(f.userID).SetRole(RoleAdmin).ExecX(ctx)
		}, ErrFreeTrialIneligible},
		{"user disabled", func(ctx context.Context, f trialFixture) {
			f.client.User.UpdateOneID(f.userID).SetStatus(StatusDisabled).ExecX(ctx)
		}, ErrFreeTrialIneligible},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newTrialFixture(t)
			offer, err := f.svc.GetFreeTrialOffer(ctx, f.userID)
			require.NoError(t, err)
			require.True(t, offer.Eligible)
			tc.change(ctx, f)
			_, err = f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
			require.ErrorIs(t, err, tc.want)
			require.Zero(t, f.client.UserSubscription.Query().CountX(ctx))
			require.Zero(t, f.client.RedeemCode.Query().CountX(ctx))
		})
	}
}

func TestFreeTrialClaimRollback(t *testing.T) {
	ctx := t.Context()
	f := newTrialFixture(t)
	_, err := f.driver.DB().Exec(`CREATE TRIGGER reject_trial_receipt BEFORE INSERT ON redeem_codes
        BEGIN SELECT RAISE(ABORT, 'receipt failed'); END`)
	require.NoError(t, err)
	_, err = f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
	require.ErrorContains(t, err, "receipt failed")
	require.Zero(t, f.client.UserSubscription.Query().CountX(mixins.SkipSoftDelete(ctx)))
	require.Zero(t, f.client.RedeemCode.Query().CountX(ctx))
	_, err = f.driver.DB().Exec("DROP TRIGGER reject_trial_receipt")
	require.NoError(t, err)
	_, err = f.svc.ClaimFreeTrial(ctx, f.userID, f.expected)
	require.NoError(t, err)
}

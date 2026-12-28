//go:build integration

package repository

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestCarpoolInviteBoostCrossWeekAndSettlement(t *testing.T) {
	ctx := t.Context()
	repo, userID, groupID, planID := newSyntheticCarpoolTermDependencies(t)
	client := testEntClient(t)
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: userID, GroupID: &groupID})
	friend := mustCreateUser(t, client, &service.User{})
	term, cycles, err := repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{
		UserID: userID, GroupID: groupID, PlanID: planID, ActorID: userID, Mode: "new",
		Operation: carpoolTestOperation("open_term", userID),
	})
	require.NoError(t, err)
	require.Len(t, cycles, 1)
	start := carpoolDatabaseNow(t, ctx).Add(-8 * 24 * time.Hour)
	require.NoError(t, moveSingleRollingLifecycleTerm(ctx, term, cycles[0], start, domain.CarpoolTermActive))
	_, err = integrationDB.ExecContext(ctx, `
		INSERT INTO invite_boost_cards(inviter_id,invitee_id,slot,carpool_term_id,starts_at,expires_at,
			amount_usd,remaining_usd,created_at,claimed_at)
		SELECT user_id,$2,n,id,starts_at,expires_at,50,50,starts_at,
			CASE WHEN n=1 THEN starts_at + interval '1 hour' END
		FROM carpool_terms CROSS JOIN generate_series(1,2) n WHERE id=$1`, term.ID, friend.ID)
	require.NoError(t, err)
	details, err := repo.GetUserDetails(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, details.Quota)
	require.Equal(t, 2, *details.Term.CurrentCycleNo)
	require.True(t, details.Quota.AvailableUSD.Equal(term.PlanSnapshot.WeeklyQuotaUSD.Add(decimal.NewFromInt(50))))
	current, err := repo.ListTermCycles(ctx, term.ID)
	require.NoError(t, err)
	require.Len(t, current, 2)
	cycle := current[1]

	// A full request must drain all three weekly buckets before using a card.
	for bucket, amount := range map[string]int64{domain.CarpoolBucketBoost: 2, domain.CarpoolBucketManual: 3} {
		_, err = repo.AdjustCycle(ctx, cycle.ID, userID, bucket, decimal.NewFromInt(amount), "fixture", nil, carpoolTestOperation("adjustment", userID))
		require.NoError(t, err)
	}
	admit := func() *domain.CarpoolBillingSnapshot {
		t.Helper()
		snapshot, admitErr := repo.Admit(ctx, userID, key.ID, groupID, uuid.NewString(), time.Time{})
		require.NoError(t, admitErr)
		require.Equal(t, cycle.ID, snapshot.CycleID)
		return snapshot
	}
	settle := func(snapshot *domain.CarpoolBillingSnapshot, cost decimal.Decimal, rollback bool) []domain.CarpoolLedgerEntry {
		t.Helper()
		tx, beginErr := integrationDB.BeginTx(ctx, nil)
		require.NoError(t, beginErr)
		defer func() { _ = tx.Rollback() }()
		entries, debitErr := repo.ApplyUsageDebitTx(ctx, tx, &domain.CarpoolUsageDebit{Snapshot: *snapshot, ActualCostUSD: cost})
		require.NoError(t, debitErr)
		require.NoError(t, repo.MarkBillingSettledTx(ctx, tx, snapshot.BillingRequestID, cost))
		if !rollback {
			require.NoError(t, tx.Commit())
		}
		return entries
	}
	assertCard := func(slot int, want string) {
		t.Helper()
		var amount decimal.Decimal
		require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT remaining_usd::text FROM invite_boost_cards
			WHERE carpool_term_id=$1 AND slot=$2`, term.ID, slot).Scan(&amount))
		require.Equal(t, want, amount.String())
	}
	first := admit()
	cost := cycle.BaseBalanceUSD.Add(decimal.RequireFromString("17.50"))
	require.NoError(t, repo.PersistKnownUsage(ctx, *first, cost, nil))
	settle(first, cost, true)
	assertCard(1, "50")
	settle(first, cost, false)
	require.Empty(t, settle(first, cost, false))
	assertCard(1, "37.5")
	assertCard(2, "50")
	require.True(t, carpoolLedgerNet(t, ctx, cycle.ID).IsZero())
	details, err = repo.GetUserDetails(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, "37.5", details.Quota.AvailableUSD.String())
	require.True(t, details.Usage.TotalUsedUSD.Equal(cost))
	admin, _, err := repo.ListAdminCycles(ctx, domain.CarpoolCycleFilters{TermID: &term.ID, State: domain.CarpoolCycleActive})
	require.NoError(t, err)
	require.Len(t, admin, 1)
	require.Equal(t, "37.5", admin[0].AvailableUSD.String())
	require.True(t, admin[0].UsedUSD.Equal(cost))
	require.Equal(t, "12.5", admin[0].BoostGrantedUSD.String())

	// Admission is funded only by card 1. It expires before settlement,
	// while card 2 is claimed too late to pay for the same request.
	second := admit()
	_, err = integrationDB.ExecContext(ctx, `UPDATE invite_boost_cards
		SET expires_at=CASE WHEN slot=1 THEN clock_timestamp() ELSE expires_at END,
		    claimed_at=CASE WHEN slot=2 THEN clock_timestamp() ELSE claimed_at END
		WHERE carpool_term_id=$1`, term.ID)
	require.NoError(t, err)
	over := decimal.NewFromInt(40)
	require.NoError(t, repo.PersistKnownUsage(ctx, *second, over, nil))
	settle(second, over, false)
	assertCard(1, "0")
	assertCard(2, "50")
	base, boost, manual, _ := carpoolCycleBalances(t, ctx, cycle.ID)
	require.Equal(t, "-2.5", base.String())
	require.True(t, boost.IsZero() && manual.IsZero())
	require.True(t, base.Equal(carpoolLedgerNet(t, ctx, cycle.ID)))
	_, err = integrationDB.ExecContext(ctx, `UPDATE invite_boost_cards SET expires_at=clock_timestamp()
		WHERE carpool_term_id=$1`, term.ID)
	require.NoError(t, err)
	_, err = repo.Admit(ctx, userID, key.ID, groupID, uuid.NewString(), time.Time{})
	require.ErrorIs(t, err, service.ErrCarpoolQuotaExhausted)
}

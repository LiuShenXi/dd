//go:build integration

package repository

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func newInviteBoostCarpoolOwner(t *testing.T) (*service.AffiliateService, int64) {
	t.Helper()
	aff, _ := enableInviteBoost(t)
	repo, owner, group, plan := newSyntheticCarpoolTermDependencies(t)
	_, _, err := repo.CreateTerm(t.Context(), domain.CreateCarpoolTermParams{
		UserID: owner, GroupID: group, PlanID: plan, ActorID: owner,
		Operation: carpoolTestOperation("open_term", owner),
	})
	require.NoError(t, err)
	return aff, owner
}

func requireInviteBoostCount(t *testing.T, aff *service.AffiliateService, owner int64, count int) {
	t.Helper()
	detail, err := aff.GetInviteBoosts(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, detail.Cards, count)
	for _, card := range detail.Cards {
		require.Equal(t, "available", card.Status)
	}
}

func inviteBoostPrepayment(t *testing.T) *domain.CarpoolPaymentInput {
	t.Helper()
	return &domain.CarpoolPaymentInput{
		PaymentKind: "payment", Channel: "offline", AmountCNY: decimal.NewFromInt(100),
		PaidAt: carpoolDatabaseNow(t, t.Context()).Add(-2 * time.Hour),
	}
}

// The trigger uses the database clock. Move the fixture schedule forward to
// its first active hour, leaving the actual status transition to EnsureCurrentCycle.
func startInviteBoostPrepaidMonth(t *testing.T, friend int64) {
	t.Helper()
	_, err := integrationDB.ExecContext(t.Context(), `
		WITH moved AS (
			UPDATE carpool_terms SET starts_at=starts_at-interval '2 hours', expires_at=expires_at-interval '2 hours'
			WHERE user_id=$1 AND status='pending' RETURNING id
		), moved_dual AS (
			UPDATE carpool_dual_terms SET starts_at=starts_at-interval '2 hours', expires_at=expires_at-interval '2 hours'
			WHERE user_id=$1 AND status='pending'
		)
		UPDATE carpool_cycles SET starts_at=starts_at-interval '2 hours', ends_at=ends_at-interval '2 hours'
		WHERE term_id IN (SELECT id FROM moved)`, friend)
	require.NoError(t, err)
}

func TestInviteBoostPrepaidDualMonthActivatesOnce(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	f := newVoucherFixture(t)
	bindBoostFriend(t, aff, owner, f.user)
	start := carpoolDatabaseNow(t, ctx).Add(time.Hour)
	dual, err := f.repo.CreateDualTerm(ctx, domain.CreateCarpoolDualTermParams{
		UserID: f.user, GPTGroupID: f.gpt, GeminiGroupID: f.gemini, ActorID: f.actor,
		PlanID: f.planID(t, domain.CarpoolDualScopeID, "four_seat"), StartsAt: &start,
		Payment: inviteBoostPrepayment(t), Operation: carpoolTestOperation("open_dual_term", f.actor),
	})
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermPending, dual.Status)
	requireInviteBoostCount(t, aff, owner, 0)

	startInviteBoostPrepaidMonth(t, f.user)
	// Production activates each side independently. The parent row stays pending.
	for _, side := range []int64{dual.GPTTermID, dual.GeminiTermID} {
		_, err = f.repo.EnsureCurrentCycle(ctx, side, carpoolDatabaseNow(t, ctx))
		require.NoError(t, err)
		requireInviteBoostCount(t, aff, owner, 2)
	}
}

func TestInviteBoostPrepaidRenewalDoesNotHideFirstMonth(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	f := newVoucherFixture(t)
	bindBoostFriend(t, aff, owner, f.user)
	start := carpoolDatabaseNow(t, ctx).Add(time.Hour)
	first, _, err := f.repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{
		UserID: f.user, GroupID: f.gpt, PlanID: f.plan, ActorID: f.actor, StartsAt: &start,
		Payment: inviteBoostPrepayment(t), Operation: carpoolTestOperation("open_term", f.actor),
	})
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermPending, first.Status)
	next, _, err := f.repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{
		RenewFromTermID: first.ID, ActorID: f.actor, PlanID: f.plan,
		Payment: inviteBoostPrepayment(t), Operation: carpoolTestOperation("renew_term", f.actor),
	})
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermPending, next.Status)
	require.True(t, next.StartsAt.Equal(first.ExpiresAt))
	requireInviteBoostCount(t, aff, owner, 0)

	startInviteBoostPrepaidMonth(t, f.user)
	_, err = f.repo.EnsureCurrentCycle(ctx, first.ID, carpoolDatabaseNow(t, ctx))
	require.NoError(t, err)
	requireInviteBoostCount(t, aff, owner, 2)
}

func TestInviteBoostHistoricalPaymentSupplementDoesNotGrant(t *testing.T) {
	ctx := t.Context()
	aff, owner := newInviteBoostCarpoolOwner(t)
	f := newVoucherFixture(t)
	// Open before binding so the pre-existing payment has no campaign event,
	// just like a paid term that predates the migration.
	term, _, err := f.repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{
		UserID: f.user, GroupID: f.gpt, PlanID: f.plan, ActorID: f.actor,
		Payment: inviteBoostPrepayment(t), Operation: carpoolTestOperation("open_term", f.actor),
	})
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermActive, term.Status)
	bindBoostFriend(t, aff, owner, f.user)
	requireInviteBoostCount(t, aff, owner, 0)

	_, err = f.repo.RecordPayment(ctx, term.ID, f.actor, domain.CarpoolPaymentInput{
		PaymentKind: "payment", Channel: "offline", AmountCNY: decimal.NewFromInt(10),
		PaidAt: carpoolDatabaseNow(t, ctx),
	}, carpoolTestOperation("payment", f.actor))
	require.NoError(t, err)
	requireInviteBoostCount(t, aff, owner, 0)
}

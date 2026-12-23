//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type voucherFixture struct {
	repo                           *CarpoolRepository
	user, actor, gpt, gemini, plan int64
}

func newVoucherFixture(t *testing.T) voucherFixture {
	t.Helper()
	repo, user, gpt, plan := newSyntheticCarpoolTermDependencies(t)
	_, err := integrationDB.Exec(`UPDATE groups SET subscription_type='standard',platform='openai' WHERE id=$1`, gpt)
	require.NoError(t, err)
	client := testEntClient(t)
	gemini := mustCreateGroup(t, client, &service.Group{Name: "voucher-" + uuid.NewString(), Platform: service.PlatformGemini})
	actor := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	return voucherFixture{repo: repo, user: user, actor: actor.ID, gpt: gpt, gemini: gemini.ID, plan: plan}
}

func (f voucherFixture) planID(t *testing.T, scope int64, code string) int64 {
	t.Helper()
	plans, err := f.repo.ListPlans(domain.WithCarpoolScope(context.Background(), scope), true)
	require.NoError(t, err)
	for _, p := range plans {
		if p.Code == code {
			return p.ID
		}
	}
	t.Fatalf("missing scope %d plan %q", scope, code)
	return 0
}

func (f voucherFixture) issue(t *testing.T, plan, group, gemini int64) string {
	t.Helper()
	hash := operationKeyHash(uuid.NewString())
	_, err := integrationDB.Exec(`
		INSERT INTO carpool_vouchers(code_hash,plan_id,group_id,gemini_group_id,created_by)
		VALUES($1,$2,$3,$4,$5)`, hash, plan, group, gemini, f.actor)
	require.NoError(t, err)
	return hash
}

func requireVoucherUnused(t *testing.T, hash string) {
	t.Helper()
	var unused bool
	require.NoError(t, integrationDB.QueryRow(`SELECT used_at IS NULL AND used_by IS NULL AND result IS NULL FROM carpool_vouchers WHERE code_hash=$1`, hash).Scan(&unused))
	require.True(t, unused)
}

func TestCarpoolVoucherOpenRenewReplay(t *testing.T) {
	f := newVoucherFixture(t)
	// A caller-supplied scope must never redirect a voucher.
	ctx := domain.WithCarpoolScope(context.Background(), domain.CarpoolGeminiScopeID)
	first := f.issue(t, f.plan, f.gpt, 0)
	open, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, first)
	require.NoError(t, err)
	require.False(t, open.Renewed)
	require.Equal(t, domain.CarpoolGlobalScopeID, open.ScopeID)
	require.Equal(t, f.plan, open.PlanID)
	require.NotEmpty(t, open.PlanName)
	require.Equal(t, 28*24*time.Hour, open.ExpiresAt.Sub(open.StartsAt))
	var actor, group, voucherID int64
	var notes string
	require.NoError(t, integrationDB.QueryRow(`
		SELECT t.created_by,t.group_id,t.notes,v.id
		FROM carpool_terms t JOIN carpool_vouchers v ON v.used_by=t.user_id
		WHERE t.id=$1 AND v.code_hash=$2`, open.TermID, first).Scan(&actor, &group, &notes, &voucherID))
	require.Equal(t, f.gpt, group)
	require.Equal(t, f.actor, actor)
	require.Equal(t, fmt.Sprintf("carpool voucher #%d", voucherID), notes)

	previous := open
	for range 2 {
		next, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, f.issue(t, f.plan, f.gpt, 0))
		require.NoError(t, err)
		require.True(t, next.Renewed)
		require.True(t, previous.ExpiresAt.Equal(next.StartsAt))
		require.NotEqual(t, previous.TermID, next.TermID)
		previous = next
	}
	_, err = integrationDB.Exec(`UPDATE carpool_vouchers SET expires_at=clock_timestamp()-INTERVAL '1 hour' WHERE code_hash=$1`, first)
	require.NoError(t, err)
	replay, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, first)
	require.NoError(t, err)
	require.Equal(t, open.TermID, replay.TermID)
	require.True(t, open.ExpiresAt.Equal(replay.ExpiresAt))
	require.False(t, replay.Renewed)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, f.actor, first)
	require.ErrorIs(t, err, service.ErrCarpoolVoucherInvalid)

	var terms, payments, operations int
	require.NoError(t, integrationDB.QueryRow(`
		SELECT count(*), (SELECT count(*) FROM carpool_payments WHERE term_id IN (SELECT id FROM carpool_terms WHERE user_id=$1)),
		       (SELECT count(*) FROM carpool_operations WHERE kind='redeem_voucher' AND actor_id=$2)
		FROM carpool_terms WHERE user_id=$1`, f.user, f.actor).Scan(&terms, &payments, &operations))
	require.Equal(t, 3, terms)
	require.Equal(t, 3, operations)
	require.Zero(t, payments)
}

func TestCarpoolVoucherConcurrentRedemption(t *testing.T) {
	f := newVoucherFixture(t)
	other := mustCreateUser(t, testEntClient(t), &service.User{}).ID
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	type response struct {
		user   int64
		result *domain.CarpoolVoucherResult
		err    error
	}
	run := func(users [2]int64, hashes [2]string) (response, response) {
		start := make(chan struct{})
		out := make(chan response, 2)
		for i := range users {
			go func() {
				<-start
				result, err := f.repo.RedeemCarpoolVoucher(ctx, users[i], hashes[i])
				out <- response{users[i], result, err}
			}()
		}
		close(start)
		return <-out, <-out
	}
	hash := f.issue(t, f.plan, f.gpt, 0)
	winner, loser := run([2]int64{f.user, other}, [2]string{hash, hash})
	if winner.err != nil {
		winner, loser = loser, winner
	}
	require.NoError(t, winner.err)
	require.ErrorIs(t, loser.err, service.ErrCarpoolVoucherInvalid)
	require.Nil(t, loser.result)
	var owner int64
	require.NoError(t, integrationDB.QueryRow(`SELECT used_by FROM carpool_vouchers WHERE code_hash=$1`, hash).Scan(&owner))
	require.Equal(t, winner.user, owner)
	a, b := run([2]int64{owner, owner}, [2]string{hash, hash})
	for _, replay := range []response{a, b} {
		require.NoError(t, replay.err)
		require.Equal(t, winner.result.TermID, replay.result.TermID)
	}
	// Different vouchers serialize on membership selection, not the code row.
	a, b = run([2]int64{owner, owner}, [2]string{f.issue(t, f.plan, f.gpt, 0), f.issue(t, f.plan, f.gpt, 0)})
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	if b.result.StartsAt.Before(a.result.StartsAt) {
		a, b = b, a
	}
	require.True(t, winner.result.ExpiresAt.Equal(a.result.StartsAt))
	require.True(t, a.result.ExpiresAt.Equal(b.result.StartsAt))
	var n int
	require.NoError(t, integrationDB.QueryRow(`SELECT count(*) FROM carpool_terms WHERE user_id IN ($1,$2)`, f.user, other).Scan(&n))
	require.Equal(t, 3, n)
}

func TestCarpoolVoucherDualAndSingleIsolation(t *testing.T) {
	f := newVoucherFixture(t)
	ctx := context.Background()
	dual := f.planID(t, domain.CarpoolDualScopeID, "four_seat")
	gem := f.planID(t, domain.CarpoolGeminiScopeID, "four_seat")
	first := f.issue(t, dual, f.gpt, f.gemini)
	open, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, first)
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolDualScopeID, open.ScopeID)
	require.False(t, open.Renewed)
	stored, err := f.repo.GetDualTerm(ctx, open.TermID)
	require.NoError(t, err)
	require.Equal(t, f.user, stored.UserID)
	require.Equal(t, f.gpt, stored.GPTGroupID)
	require.Equal(t, f.gemini, stored.GeminiGroupID)
	next, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, f.issue(t, dual, f.gpt, f.gemini))
	require.NoError(t, err)
	require.True(t, next.Renewed)
	require.True(t, open.ExpiresAt.Equal(next.StartsAt))
	replay, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, first)
	require.NoError(t, err)
	require.Equal(t, open.TermID, replay.TermID)
	var sides, payments int
	require.NoError(t, integrationDB.QueryRow(`
		SELECT count(*),(SELECT count(*) FROM carpool_dual_payments WHERE dual_term_id IN ($2,$3))
		FROM carpool_terms WHERE user_id=$1`, f.user, open.TermID, next.TermID).Scan(&sides, &payments))
	require.Equal(t, 4, sides)
	require.Zero(t, payments)

	single := f.issue(t, gem, f.gemini, 0)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, single)
	require.ErrorIs(t, err, service.ErrCarpoolOverlap)
	requireVoucherUnused(t, single)
	other := mustCreateUser(t, testEntClient(t), &service.User{}).ID
	g, err := f.repo.RedeemCarpoolVoucher(ctx, other, single)
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolGeminiScopeID, g.ScopeID)
	both := f.issue(t, dual, f.gpt, f.gemini)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, other, both)
	require.ErrorIs(t, err, service.ErrCarpoolOverlap)
	requireVoucherUnused(t, both)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, other, f.issue(t, f.plan, f.gpt, 0))
	require.NoError(t, err, "independent GPT and Gemini singles can coexist")
}

func TestCarpoolVoucherInvalidAndIneligible(t *testing.T) {
	f := newVoucherFixture(t)
	ctx := context.Background()
	_, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, operationKeyHash(uuid.NewString()))
	require.ErrorIs(t, err, service.ErrCarpoolVoucherInvalid)
	expired, revoked := f.issue(t, f.plan, f.gpt, 0), f.issue(t, f.plan, f.gpt, 0)
	_, err = integrationDB.Exec(`UPDATE carpool_vouchers SET expires_at=clock_timestamp() WHERE code_hash=$1`, expired)
	require.NoError(t, err)
	_, err = integrationDB.Exec(`UPDATE carpool_vouchers SET revoked_at=clock_timestamp(),revoked_by=created_by WHERE code_hash=$1`, revoked)
	require.NoError(t, err)
	for _, hash := range []string{expired, revoked} {
		_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, hash)
		require.ErrorIs(t, err, service.ErrCarpoolVoucherInvalid)
		requireVoucherUnused(t, hash)
	}
	hash := f.issue(t, f.plan, f.gpt, 0)
	_, err = integrationDB.Exec(`UPDATE users SET balance=10 WHERE id=$1`, f.user)
	require.NoError(t, err)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, hash)
	require.ErrorIs(t, err, service.ErrCarpoolOpeningBalance)
	requireVoucherUnused(t, hash)
	_, err = integrationDB.Exec(`UPDATE users SET balance=0 WHERE id=$1`, f.user)
	require.NoError(t, err)
	_, err = integrationDB.Exec(`UPDATE groups SET status='disabled' WHERE id=$1`, f.gpt)
	require.NoError(t, err)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, hash)
	require.ErrorIs(t, err, service.ErrCarpoolInvalidRelationship)
	requireVoucherUnused(t, hash)
	_, err = integrationDB.Exec(`UPDATE groups SET status='active' WHERE id=$1`, f.gpt)
	require.NoError(t, err)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, hash)
	require.NoError(t, err)
	other := mustCreateGroup(t, testEntClient(t), &service.Group{Name: "voucher-" + uuid.NewString(), Platform: service.PlatformOpenAI})
	for _, bad := range []string{f.issue(t, f.plan, other.ID, 0), f.issue(t, f.planID(t, domain.CarpoolGlobalScopeID, "three_seat"), f.gpt, 0)} {
		_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, bad)
		require.ErrorIs(t, err, service.ErrCarpoolOverlap)
		requireVoucherUnused(t, bad)
	}
}

func TestCarpoolVoucherExpiryDuringWaitRollsBackGrant(t *testing.T) {
	f := newVoucherFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hash := f.issue(t, f.plan, f.gpt, 0)
	blocker, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	var pid int
	require.NoError(t, blocker.QueryRowContext(ctx, `SELECT pg_backend_pid() FROM users WHERE id=$1 FOR UPDATE`, f.user).Scan(&pid))
	_, err = integrationDB.ExecContext(ctx, `UPDATE carpool_vouchers SET expires_at=clock_timestamp()+interval '1.5 seconds' WHERE code_hash=$1`, hash)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		_, redeemErr := f.repo.RedeemCarpoolVoucher(ctx, f.user, hash)
		done <- redeemErr
	}()
	require.Eventually(t, func() bool {
		var blocked bool
		err := integrationDB.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked)
		return err == nil && blocked
	}, 3*time.Second, 10*time.Millisecond, "redemption must have locked the voucher and reached the user")
	require.Eventually(t, func() bool {
		var expired bool
		err := integrationDB.QueryRowContext(ctx, `SELECT expires_at < clock_timestamp() FROM carpool_vouchers WHERE code_hash=$1`, hash).Scan(&expired)
		return err == nil && expired
	}, 3*time.Second, 10*time.Millisecond)
	require.NoError(t, blocker.Commit())
	require.ErrorIs(t, <-done, service.ErrCarpoolVoucherInvalid)
	requireVoucherUnused(t, hash)
	var terms, bindings, operations int
	require.NoError(t, integrationDB.QueryRow(`
		SELECT (SELECT count(*) FROM carpool_terms WHERE user_id=$1),
		       (SELECT count(*) FROM carpool_billing_bindings WHERE user_id=$1),
		       (SELECT count(*) FROM carpool_operations WHERE actor_id=$2)`, f.user, f.actor).Scan(&terms, &bindings, &operations))
	require.Zero(t, terms)
	require.Zero(t, bindings)
	require.Zero(t, operations)
}

func TestCarpoolVoucherExpiredTermStartsNowAndSupersededCodeStaysUnused(t *testing.T) {
	f := newVoucherFixture(t)
	ctx := context.Background()
	original, err := f.repo.GetPlan(ctx, f.plan)
	require.NoError(t, err)
	initial, err := f.repo.CreatePlanVersion(ctx, 0, *original, carpoolTestOperation("plan_create", f.actor))
	require.NoError(t, err)
	first := f.issue(t, initial.ID, f.gpt, 0)
	open, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, first)
	require.NoError(t, err)
	old := f.issue(t, initial.ID, f.gpt, 0)
	next, err := f.repo.CreatePlanVersion(ctx, initial.ID, *original, carpoolTestOperation("plan_version", f.actor))
	require.NoError(t, err)
	replay, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, first)
	require.NoError(t, err)
	require.Equal(t, open.TermID, replay.TermID)
	_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, old)
	require.ErrorIs(t, err, service.ErrCarpoolUnavailable)
	requireVoucherUnused(t, old)
	renewed, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, f.issue(t, next.ID, f.gpt, 0))
	require.NoError(t, err)
	require.True(t, renewed.Renewed)
	require.True(t, open.ExpiresAt.Equal(renewed.StartsAt))
	require.Equal(t, next.ID, renewed.PlanID)

	// Simulate downtime: statuses still read active/pending past expiry.
	_, err = integrationDB.Exec(`UPDATE carpool_terms SET starts_at=starts_at-interval '70 days',expires_at=expires_at-interval '70 days' WHERE user_id=$1`, f.user)
	require.NoError(t, err)
	before, err := f.repo.DatabaseNow(ctx)
	require.NoError(t, err)
	reopened, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, f.issue(t, next.ID, f.gpt, 0))
	require.NoError(t, err)
	require.False(t, reopened.Renewed)
	require.False(t, reopened.StartsAt.Before(before))
	require.Equal(t, 28*24*time.Hour, reopened.ExpiresAt.Sub(reopened.StartsAt))
}

func TestCarpoolVoucherRequiresStandardDeliveryGroups(t *testing.T) {
	f := newVoucherFixture(t)
	ctx := context.Background()
	dual := f.planID(t, domain.CarpoolDualScopeID, "four_seat")
	one := f.issue(t, f.plan, f.gpt, 0)
	both := f.issue(t, dual, f.gpt, f.gemini)
	for _, groupID := range []int64{f.gpt, f.gemini} {
		_, err := integrationDB.Exec(`UPDATE groups SET subscription_type='carpool' WHERE id=$1`, groupID)
		require.NoError(t, err)
		if groupID == f.gpt {
			_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, one)
			require.ErrorIs(t, err, service.ErrCarpoolInvalidRelationship)
			requireVoucherUnused(t, one)
		}
		_, err = f.repo.RedeemCarpoolVoucher(ctx, f.user, both)
		require.ErrorIs(t, err, service.ErrCarpoolInvalidRelationship)
		requireVoucherUnused(t, both)
		_, err = integrationDB.Exec(`UPDATE groups SET subscription_type='standard' WHERE id=$1`, groupID)
		require.NoError(t, err)
	}
	// A Gemini key that predates both bindings is a valid target of this dual
	// voucher. Test the actual joint check with Gemini first in key ID order.
	for _, target := range []int64{f.gemini, f.gpt} {
		mustCreateApiKey(t, testEntClient(t), &service.APIKey{UserID: f.user, GroupID: &target, Key: "sk-voucher-" + uuid.NewString()})
	}
	_, err := f.repo.RedeemCarpoolVoucher(ctx, f.user, both)
	require.NoError(t, err)
	var count int
	require.NoError(t, integrationDB.QueryRow(`SELECT count(*) FROM carpool_billing_bindings WHERE user_id=$1 AND group_id IN ($2,$3)`, f.user, f.gpt, f.gemini).Scan(&count))
	require.Equal(t, 2, count)
}

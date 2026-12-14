//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func openCarpoolBoostGrantTerm(t *testing.T) (*CarpoolRepository, *domain.CarpoolTerm) {
	t.Helper()
	repo, userID, groupID, planID := newSyntheticCarpoolTermDependencies(t)
	admin := mustCreateUser(t, testEntClient(t), &service.User{Role: service.RoleAdmin})
	term, _, err := repo.CreateTerm(t.Context(), domain.CreateCarpoolTermParams{
		UserID: userID, ScopeID: domain.CarpoolGlobalScopeID, GroupID: groupID, PlanID: planID,
		ActorID: admin.ID, Mode: "new", Operation: carpoolTestOperation("open_term", admin.ID),
	})
	require.NoError(t, err)
	return repo, term
}

func TestCarpoolGrantBoosts_OnlyCreditsOnClaimAndDoesNotRenew(t *testing.T) {
	ctx := t.Context()
	repo, term := openCarpoolBoostGrantTerm(t)
	svc := service.NewCarpoolService(repo)
	total := term.PlanSnapshot.BoostCount
	for range total {
		_, err := svc.ClaimBoost(ctx, term.UserID, uuid.NewString())
		require.NoError(t, err)
	}

	// Only the grant counter and modification time may change before the member claims.
	unchangedState := func() string {
		t.Helper()
		var state string
		require.NoError(t, integrationDB.QueryRowContext(ctx, `
			SELECT jsonb_build_object(
				'term', to_jsonb(t) - 'boost_granted' - 'updated_at',
				'wallet', u.balance,
				'cycles', (SELECT jsonb_agg(c ORDER BY c.id) FROM carpool_cycles c WHERE c.term_id=t.id),
				'ledger', (SELECT jsonb_agg(l ORDER BY l.id) FROM carpool_ledger l WHERE l.term_id=t.id)
			)::text FROM carpool_terms t JOIN users u ON u.id=t.user_id WHERE t.id=$1
		`, term.ID).Scan(&state))
		return state
	}
	before := unchangedState()
	input := service.CarpoolGrantBoostsInput{Count: 3, Reason: "service credit", ExpectedTotal: &total}
	key := uuid.NewString()
	grant, err := svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, key)
	require.NoError(t, err)
	require.Equal(t, term.ID, grant.TermID)
	require.Equal(t, term.UserID, grant.UserID)
	require.Equal(t, input.Count, grant.Count)
	require.Equal(t, input.Reason, grant.Reason)
	require.Equal(t, total, grant.PreviousTotal)
	require.Equal(t, total+input.Count, grant.Total)
	require.Equal(t, input.Count, grant.Remaining)
	require.True(t, term.PlanSnapshot.BoostAmountUSD.Equal(grant.AmountUSD))
	require.Equal(t, before, unchangedState())

	var audit string
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
		SELECT response::text FROM carpool_operations WHERE kind='grant_boosts' AND actor_id=$1
		AND resource_type='term' AND resource_id=$2 AND key_hash=$3
	`, term.CreatedBy, term.ID, operationKeyHash(key)).Scan(&audit))
	expected, err := json.Marshal(grant)
	require.NoError(t, err)
	require.JSONEq(t, string(expected), audit)
	changed := input
	changed.Reason = "another reason"
	_, err = svc.GrantBoosts(ctx, term.ID, term.CreatedBy, changed, key)
	require.ErrorIs(t, err, service.ErrCarpoolIdempotencyConflict)

	terms, _, err := repo.ListAdminTerms(ctx, domain.CarpoolTermFilters{UserID: &term.UserID})
	require.NoError(t, err)
	require.Len(t, terms, 1)
	require.Equal(t, grant.Total, terms[0].BoostTotal)
	require.Equal(t, grant.Remaining, terms[0].BoostRemaining)
	require.Equal(t, total, terms[0].BoostUsed)
	requireLifecycleJSONEqual(t, term.PlanSnapshot, terms[0].PlanSnapshot)
	status, err := svc.BoostStatus(ctx, term.UserID)
	require.NoError(t, err)
	require.True(t, status.Eligible)
	require.Equal(t, grant.Total, status.Total)
	require.Equal(t, grant.Remaining, status.Remaining)
	for i := range input.Count {
		claim, err := svc.ClaimBoost(ctx, term.UserID, uuid.NewString())
		require.NoError(t, err)
		require.Equal(t, grant.Total, claim.Total)
		require.Equal(t, input.Count-i-1, claim.Remaining)
		require.True(t, grant.AmountUSD.Equal(claim.AmountUSD))
	}
	_, err = svc.ClaimBoost(ctx, term.UserID, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolBoostExhausted)
	assertLifecycleBoostUsage(t, ctx, term.ID, grant.Total, grant.Total)
	require.NotNil(t, terms[0].CurrentCycle)
	_, boost, _, _ := carpoolCycleBalances(t, ctx, terms[0].CurrentCycle.ID)
	require.True(t, boost.Equal(grant.AmountUSD.Mul(decimal.NewFromInt(int64(grant.Total)))))

	renewed, err := svc.Renew(ctx, term.ID, term.CreatedBy, service.CarpoolRenewInput{}, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolTermPending, renewed.Status)
	require.Equal(t, total, renewed.BoostTotal)
	require.Equal(t, total, renewed.BoostRemaining)
	_, err = svc.GrantBoosts(ctx, renewed.ID, term.CreatedBy, input, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolUnavailable)
}

func TestCarpoolGrantBoosts_LatestGrantForMember(t *testing.T) {
	ctx := t.Context()
	repo, term := openCarpoolBoostGrantTerm(t)
	svc := service.NewCarpoolService(repo)
	status, err := svc.BoostStatus(ctx, term.UserID)
	require.NoError(t, err)
	require.Nil(t, status.LatestGrant)
	body, err := json.Marshal(status)
	require.NoError(t, err)
	require.NotContains(t, string(body), "latest_grant")

	input := service.CarpoolGrantBoostsInput{Count: 1, Reason: "private admin note", ExpectedTotal: &status.Total}
	first, err := svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, uuid.NewString())
	require.NoError(t, err)
	claimKey := uuid.NewString()
	claimed, err := svc.ClaimBoost(ctx, term.UserID, claimKey)
	require.NoError(t, err)
	require.NotNil(t, claimed.LatestGrant)
	require.Equal(t, 1, claimed.LatestGrant.Count)

	input.Count, input.ExpectedTotal = 2, &first.Total
	key := uuid.NewString()
	second, err := svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, key)
	require.NoError(t, err)
	var grantedAt time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
		SELECT created_at FROM carpool_operations WHERE kind='grant_boosts' AND resource_type='term'
		AND resource_id=$1 AND key_hash=$2
	`, term.ID, operationKeyHash(key)).Scan(&grantedAt))

	var updatedAt time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT updated_at FROM carpool_terms WHERE id=$1`, term.ID).Scan(&updatedAt))
	require.True(t, grantedAt.Equal(updatedAt))

	replay, err := svc.ClaimBoost(ctx, term.UserID, claimKey)
	require.NoError(t, err)
	requireLifecycleJSONEqual(t, claimed, replay)
	status, err = svc.BoostStatus(ctx, term.UserID)
	require.NoError(t, err)
	require.Equal(t, second.Total, status.Total)
	require.NotNil(t, status.LatestGrant)
	require.Equal(t, 2, status.LatestGrant.Count)
	require.True(t, status.LatestGrant.GrantedAt.Equal(grantedAt))
	body, err = json.Marshal(status)
	require.NoError(t, err)
	require.NotContains(t, string(body), input.Reason)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(body, &payload))
	require.Equal(t, map[string]any{
		"count": float64(2), "granted_at": grantedAt.Format(time.RFC3339Nano),
	}, payload["latest_grant"])

	for range status.Remaining {
		claim, err := svc.ClaimBoost(ctx, term.UserID, uuid.NewString())
		require.NoError(t, err)
		require.Equal(t, status.LatestGrant, claim.LatestGrant)
	}
	exhausted, err := svc.BoostStatus(ctx, term.UserID)
	require.NoError(t, err)
	require.False(t, exhausted.Eligible)
	require.Equal(t, status.LatestGrant, exhausted.LatestGrant)

	_, other := openCarpoolBoostGrantTerm(t)
	otherStatus, err := svc.BoostStatus(ctx, other.UserID)
	require.NoError(t, err)
	require.Nil(t, otherStatus.LatestGrant)
}

func TestCarpoolGrantBoosts_ConcurrentRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sameKey bool
	}{
		{"same key replays", true},
		{"different keys with the same expected total conflict", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			repo, term := openCarpoolBoostGrantTerm(t)
			svc := service.NewCarpoolService(repo)
			input := service.CarpoolGrantBoostsInput{Count: 2, Reason: "compensation", ExpectedTotal: &term.PlanSnapshot.BoostCount}
			type result struct {
				grant *domain.CarpoolBoostGrant
				err   error
			}
			start := make(chan struct{})
			results := make(chan result, 2)
			send := func(actorID int64, key string) {
				<-start
				grant, err := svc.GrantBoosts(ctx, term.ID, actorID, input, key)
				results <- result{grant, err}
			}
			key := uuid.NewString()
			secondActor, secondKey := term.CreatedBy, key
			if !tc.sameKey {
				secondActor = mustCreateUser(t, testEntClient(t), &service.User{Role: service.RoleAdmin}).ID
				secondKey = uuid.NewString()
			}
			go send(term.CreatedBy, key)
			go send(secondActor, secondKey)
			close(start)
			first, second := <-results, <-results
			if first.err != nil {
				first, second = second, first
			}
			require.NoError(t, first.err)
			require.Equal(t, term.PlanSnapshot.BoostCount+input.Count, first.grant.Total)
			if tc.sameKey {
				require.NoError(t, second.err)
				requireLifecycleJSONEqual(t, first.grant, second.grant)
			} else {
				require.ErrorIs(t, second.err, service.ErrCarpoolBoostTotalChanged)
			}
			stored, err := repo.GetTerm(ctx, term.ID)
			require.NoError(t, err)
			require.Equal(t, input.Count, stored.BoostGranted)
			var audits int
			require.NoError(t, integrationDB.QueryRowContext(ctx, `
				SELECT count(*) FROM carpool_operations WHERE kind='grant_boosts' AND resource_type='term' AND resource_id=$1
			`, term.ID).Scan(&audits))
			require.Equal(t, 1, audits)
		})
	}
}

func TestCarpoolGrantBoosts_LegacySupplementAndLedgerLimit(t *testing.T) {
	ctx := t.Context()
	repo, term := openCarpoolBoostGrantTerm(t)
	svc := service.NewCarpoolService(repo)
	// Earlier grants were included in the snapshot itself. A customized term
	// uses the member's own weekly quota, even when the current plan differs.
	custom := term.PlanSnapshot.WithWeeklyQuotaOverride(decimal.New(43725, -2))
	custom.BoostCount = 7
	snapshot, err := json.Marshal(custom)
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, `
		UPDATE carpool_terms SET plan_snapshot=$2::jsonb
		WHERE id=$1
	`, term.ID, string(snapshot))
	require.NoError(t, err)
	total := 7
	input := service.CarpoolGrantBoostsInput{Count: 1, ExpectedTotal: &total, Reason: "one more boost"}
	grant, err := svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, 8, grant.Total)
	expectedAmount := decimal.New(43725, -3)
	require.True(t, expectedAmount.Equal(grant.AmountUSD))
	for range grant.Total {
		claim, err := svc.ClaimBoost(ctx, term.UserID, uuid.NewString())
		require.NoError(t, err)
		require.True(t, expectedAmount.Equal(claim.AmountUSD))
	}
	assertLifecycleBoostUsage(t, ctx, term.ID, 8, 8)
	var delta decimal.Decimal
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
		SELECT delta_usd FROM carpool_ledger WHERE term_id=$1 AND boost_slot=8
	`, term.ID).Scan(&delta))
	require.True(t, expectedAmount.Equal(delta))
	for _, tc := range []struct {
		slot int
		code pq.ErrorCode
	}{{0, "23514"}, {9, "23514"}, {8, "23505"}} {
		_, err = integrationDB.ExecContext(ctx, `
			INSERT INTO carpool_ledger(user_id,term_id,cycle_id,event_type,bucket,delta_usd,event_key,boost_slot,effective_at)
			SELECT user_id,term_id,cycle_id,'boost','boost',delta_usd,$2,$3,NOW()
			FROM carpool_ledger WHERE term_id=$1 AND boost_slot=1
		`, term.ID, uuid.NewString(), tc.slot)
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, tc.code, pgErr.Code, "slot %d", tc.slot)
	}
}

func TestCarpoolGrantBoosts_InactiveTermsAndReplay(t *testing.T) {
	ctx := t.Context()
	repo, term := openCarpoolBoostGrantTerm(t)
	svc := service.NewCarpoolService(repo)
	input := service.CarpoolGrantBoostsInput{Count: 1, Reason: "service credit", ExpectedTotal: &term.PlanSnapshot.BoostCount}
	key := uuid.NewString()
	grant, err := svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, key)
	require.NoError(t, err)
	cycles, err := repo.ListTermCycles(ctx, term.ID)
	require.NoError(t, err)
	require.Len(t, cycles, 1)
	// The maintenance worker has not changed the persisted active status yet.
	past := carpoolDatabaseNow(t, ctx).Add(-time.Duration(term.PlanSnapshot.DurationDays)*24*time.Hour - time.Minute)
	require.NoError(t, moveSingleRollingLifecycleTerm(ctx, term, cycles[0], past, domain.CarpoolTermActive))
	replayed, err := svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, key)
	require.NoError(t, err)
	requireLifecycleJSONEqual(t, grant, replayed)
	input.ExpectedTotal = &grant.Total
	_, err = svc.GrantBoosts(ctx, term.ID, term.CreatedBy, input, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolUnavailable)
	stored, err := repo.GetTerm(ctx, term.ID)
	require.NoError(t, err)
	require.Equal(t, input.Count, stored.BoostGranted)

	_, other := openCarpoolBoostGrantTerm(t)
	_, err = svc.Terminate(ctx, other.ID, other.CreatedBy, service.CarpoolTerminateInput{Reason: "cancelled"}, uuid.NewString())
	require.NoError(t, err)
	input.ExpectedTotal = &other.PlanSnapshot.BoostCount
	_, err = svc.GrantBoosts(ctx, other.ID, other.CreatedBy, input, uuid.NewString())
	require.ErrorIs(t, err, service.ErrCarpoolUnavailable)
}

//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Reproduce the production interleaving: settlement holds the cycle, a quota
// lookup locks the parent term and waits for that cycle, then the ledger insert
// needs a foreign-key KEY SHARE lock on the parent term.
func TestCarpoolQuotaLookup_DoesNotDeadlockWithUsageLedger(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fixture := newCarpoolBillingReconciliationFixture(t, nil, nil)
	_, err := integrationDB.ExecContext(ctx, `UPDATE carpool_billing_requests SET status='usage_known',actual_cost_usd=1 WHERE id=$1`, fixture.billingRequestID)
	require.NoError(t, err)

	settlement, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = settlement.Rollback() }()
	var cycleID int64
	require.NoError(t, settlement.QueryRowContext(ctx, `SELECT id FROM carpool_cycles WHERE id=$1 FOR UPDATE`, fixture.cycleID).Scan(&cycleID))

	type result struct {
		details *domain.CarpoolUserDetails
		err     error
	}
	completed := make(chan result, 1)
	go func() {
		details, readErr := fixture.repo.GetUserDetails(ctx, fixture.userID)
		completed <- result{details, readErr}
	}()
	requireCarpoolQueryBlocked(t, ctx, "FROM carpool_cycles WHERE term_id=$1 AND starts_at <= $2")

	_, err = fixture.repo.ApplyUsageDebitTx(ctx, settlement, &domain.CarpoolUsageDebit{
		Snapshot: domain.CarpoolBillingSnapshot{
			BillingRequestID: fixture.billingRequestID, RequestID: fixture.requestID,
			UserID: fixture.userID, APIKeyID: fixture.apiKeyID, GroupID: fixture.groupID,
			TermID: fixture.termID, CycleID: fixture.cycleID, AdmittedAt: fixture.admittedAt,
		},
		ActualCostUSD: decimal.NewFromInt(1),
	})
	require.NoError(t, err)
	require.NoError(t, fixture.repo.MarkBillingSettledTx(ctx, settlement, fixture.billingRequestID, decimal.NewFromInt(1)))
	require.NoError(t, settlement.Commit())

	select {
	case got := <-completed:
		require.NoError(t, got.err)
		require.NotNil(t, got.details.Quota)
		require.Equal(t, "115", got.details.Quota.AvailableUSD.String())
	case <-ctx.Done():
		t.Fatal("quota lookup did not complete after settlement")
	}
	var entries int
	var delta string
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*),SUM(delta_usd)::text FROM carpool_ledger WHERE request_id=$1 AND event_type='usage'`, fixture.requestID).Scan(&entries, &delta))
	require.Equal(t, 1, entries)
	require.Equal(t, "-1.00000000", delta)
}

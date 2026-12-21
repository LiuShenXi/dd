//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestCarpoolCatalogLifecycle(t *testing.T) {
	repo, actor, group, _ := newSyntheticCarpoolTermDependencies(t)
	svc := service.NewCarpoolService(repo)
	input := service.CarpoolPlanVersionInput{
		Name: " pro ", WeeklyQuotaUSD: decimal.NewFromInt(500), ListPriceCNY: decimal.NewFromInt(665),
		BoostRatio: decimal.New(1, -1), BoostCount: 2, DefaultConcurrency: 4, Enabled: true,
	}
	for _, scope := range []int64{1, 2, 3} {
		ctx := domain.WithCarpoolScope(context.Background(), scope)
		other := domain.WithCarpoolScope(ctx, scope%3+1)
		key := uuid.NewString()
		created, err := svc.CreatePlanVersion(ctx, 0, actor, input, key)
		require.NoError(t, err)
		require.Equal(t, "pro", created.Name)
		require.Len(t, created.Code, 32)
		replay, err := svc.CreatePlanVersion(ctx, 0, actor, input, key)
		require.NoError(t, err)
		require.Equal(t, created.ID, replay.ID)
		_, err = svc.CreatePlanVersion(other, 0, actor, input, key)
		require.ErrorIs(t, err, service.ErrCarpoolIdempotencyConflict)
		_, err = svc.ArchivePlan(other, created.ID, actor, uuid.NewString())
		require.ErrorIs(t, err, service.ErrCarpoolNotFound)
		var term *domain.CarpoolTerm
		if scope == 1 {
			term, _, err = repo.CreateTerm(ctx, domain.CreateCarpoolTermParams{UserID: actor, ScopeID: scope, GroupID: group, PlanID: created.ID, ActorID: actor, Mode: "new", Operation: carpoolTestOperation("open_term", actor)})
			require.NoError(t, err)
		}
		update := input
		update.Name = "max"
		update.Enabled = false
		modified, err := svc.CreatePlanVersion(ctx, created.ID, actor, update, uuid.NewString())
		require.NoError(t, err)
		require.Equal(t, created.Code, modified.Code)
		_, err = svc.ArchivePlan(ctx, created.ID, actor, uuid.NewString())
		require.ErrorIs(t, err, service.ErrCarpoolIdempotencyConflict)
		find := func() int64 {
			plans, err := svc.Plans(ctx)
			require.NoError(t, err)
			for _, p := range plans {
				if p.Code == created.Code {
					return p.ID
				}
			}
			return 0
		}
		require.Equal(t, modified.ID, find(), "suspended tiers are editable")
		current, err := svc.CreatePlanVersion(ctx, modified.ID, actor, input, uuid.NewString())
		require.NoError(t, err)
		deleteKey := uuid.NewString()
		for range 2 {
			archived, err := svc.ArchivePlan(ctx, current.ID, actor, deleteKey)
			require.NoError(t, err)
			require.False(t, archived.Enabled)
			require.Zero(t, find(), "archiving must not reveal an older version")
		}
		_, err = svc.CreatePlanVersion(ctx, current.ID, actor, input, uuid.NewString())
		require.ErrorIs(t, err, service.ErrCarpoolNotFound)
		_, err = repo.GetPreviewPlan(ctx, actor, current.ID)
		require.ErrorIs(t, err, service.ErrCarpoolUnavailable)
		replacement, err := svc.CreatePlanVersion(ctx, 0, actor, input, uuid.NewString())
		require.NoError(t, err)
		require.NotEqual(t, created.Code, replacement.Code)
		if term != nil {
			stored, err := repo.GetTerm(ctx, term.ID)
			require.NoError(t, err)
			requireLifecycleJSONEqual(t, term.PlanSnapshot, stored.PlanSnapshot)
			_, err = svc.PreviewRenewal(ctx, actor, term.ID, 0)
			require.Error(t, err, "a same-name replacement must not be chosen automatically")
		}
	}
}

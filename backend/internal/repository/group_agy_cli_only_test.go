package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupAGYCLIOnlyPersistenceAndAuthProjection(t *testing.T) {
	ctx := context.Background()
	keys, client := newAPIKeyRepoSQLite(t)
	groups := newGroupRepositoryWithSQL(client, nil)
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "agy-projection@example.test")
	group := &service.Group{
		Name: "agy-projection", Platform: service.PlatformGemini, Status: service.StatusActive,
		SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: 1, AGYCLIOnly: true,
	}
	require.NoError(t, groups.Create(ctx, group))
	key := &service.APIKey{UserID: user.ID, GroupID: &group.ID, Key: "synthetic-agy-projection", Name: "projection", Status: service.StatusActive}
	require.NoError(t, keys.Create(ctx, key))

	check := func(want bool) {
		t.Helper()
		stored, err := groups.GetByIDLite(ctx, group.ID)
		require.NoError(t, err)
		require.Equal(t, want, stored.AGYCLIOnly)
		got, err := keys.GetByKeyForAuth(ctx, key.Key)
		require.NoError(t, err)
		require.NotNil(t, got.Group)
		require.Equal(t, want, got.Group.AGYCLIOnly)
	}
	check(true)
	group.AGYCLIOnly = false
	require.NoError(t, groups.Update(ctx, group))
	check(false)
}

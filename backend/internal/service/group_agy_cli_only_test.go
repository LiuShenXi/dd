//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminGroupAGYCLIOnlyCreate(t *testing.T) {
	for _, tc := range []struct {
		platform string
		enabled  bool
		want     bool
	}{
		{PlatformGemini, false, false},
		{PlatformGemini, true, true},
		{PlatformComposite, true, false},
		{PlatformOpenAI, true, false},
		{PlatformAnthropic, true, false},
	} {
		repo := &groupRepoStubForAdmin{}
		svc := &adminServiceImpl{groupRepo: repo}
		group, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
			Name: "agy", Platform: tc.platform, RateMultiplier: 1, AGYCLIOnly: tc.enabled,
		})
		require.NoError(t, err)
		require.Equal(t, tc.want, repo.created.AGYCLIOnly, tc.platform)
		require.Equal(t, tc.want, group.AGYCLIOnly, tc.platform)
	}
}

func TestAdminGroupAGYCLIOnlyUpdate(t *testing.T) {
	enabled, disabled := true, false
	for _, tc := range []struct {
		name    string
		initial bool
		input   UpdateGroupInput
		want    bool
	}{
		{"enable", false, UpdateGroupInput{AGYCLIOnly: &enabled}, true},
		{"omit", true, UpdateGroupInput{Name: "edited"}, true},
		{"disable", true, UpdateGroupInput{AGYCLIOnly: &disabled}, false},
		{"switch away", true, UpdateGroupInput{Platform: PlatformOpenAI}, false},
		{"ignore for composite", true, UpdateGroupInput{Platform: PlatformComposite, AGYCLIOnly: &enabled}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			existing := &Group{ID: 1, Name: "agy", Platform: PlatformGemini, Status: StatusActive, AGYCLIOnly: tc.initial}
			repo := &groupRepoStubForAdmin{getByID: existing}
			invalidator := &authCacheInvalidatorStub{}
			svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
			_, err := svc.UpdateGroup(context.Background(), existing.ID, &tc.input)
			require.NoError(t, err)
			require.Equal(t, tc.want, repo.updated.AGYCLIOnly)
			require.Equal(t, []int64{existing.ID}, invalidator.groupIDs)
		})
	}
}

func TestDuplicateGroupPreservesAGYCLIOnly(t *testing.T) {
	source := &Group{ID: 42, Name: "agy", Platform: PlatformGemini, Status: StatusActive, AGYCLIOnly: true, RateMultiplier: 1}
	repo := newDuplicateGroupRepoStub(source)
	svc := &adminServiceImpl{groupRepo: repo, groupDuplicateRepo: repo}
	duplicate, err := svc.DuplicateGroup(context.Background(), source.ID, "admin:7", "duplicate-gemini")
	require.NoError(t, err)
	require.True(t, duplicate.AGYCLIOnly)
}

func TestAPIKeyAuthSnapshotAGYCLIOnly(t *testing.T) {
	groupID := int64(51)
	key := &APIKey{
		ID: 83, UserID: 40, GroupID: &groupID, Status: StatusActive,
		User:  &User{ID: 40, Status: StatusActive},
		Group: &Group{ID: groupID, Platform: PlatformGemini, Status: StatusActive, Hydrated: true, AGYCLIOnly: true},
	}
	svc := &APIKeyService{}
	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), key)})
	require.NoError(t, err)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))
	materialized, used, err := svc.applyAuthCacheEntry("test", &cached)
	require.NoError(t, err)
	require.True(t, used)
	require.NotNil(t, materialized.Group)
	require.True(t, materialized.Group.AGYCLIOnly)

	// Version 29 predates this restriction. A cache hit would let restricted keys bypass it.
	cached.Snapshot.Version = 29
	cached.Snapshot.Group.AGYCLIOnly = false
	materialized, used, err = svc.applyAuthCacheEntry("test", &cached)
	require.NoError(t, err)
	require.False(t, used)
	require.Nil(t, materialized)
}

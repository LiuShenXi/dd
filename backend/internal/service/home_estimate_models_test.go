package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type homeEstimateAccountRepo struct {
	AccountRepository
	t        *testing.T
	accounts []Account
	err      error
	calls    int
}

func (r *homeEstimateAccountRepo) ListModelAvailabilityCandidates(_ context.Context, group *int64, platforms []string, includeGrouped bool) ([]Account, error) {
	r.calls++
	require.Nil(r.t, group)
	require.ElementsMatch(r.t, domain.ConcretePlatformIDs(), platforms)
	require.True(r.t, includeGrouped)
	return r.accounts, r.err
}

func TestListHomeEstimateModelsPublicNames(t *testing.T) {
	group := &Group{ID: 7, Platform: PlatformOpenAI, Status: StatusActive,
		ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"public", "new-family-1", "legacy"}}}
	composite := &Group{ID: 8, Platform: PlatformComposite, Status: StatusActive}
	inactive := &Group{ID: 9, Platform: PlatformGemini, Status: "inactive"}
	repo := &homeEstimateAccountRepo{t: t, accounts: []Account{
		{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Groups: []*Group{group},
			Credentials: map[string]any{"model_mapping": map[string]any{
				"public": "gpt-6.3-astra", "new-family-*": "upstream", "legacy": "gpt-5.5", "blocked": "blocked",
			}}},
		{Platform: PlatformGemini, Groups: []*Group{inactive},
			Credentials: map[string]any{"model_mapping": map[string]any{"inactive": "private"}}},
		{Platform: PlatformGemini, Groups: []*Group{composite},
			Credentials: map[string]any{"model_mapping": map[string]any{
				"gemini-x": "target-name", "hidden-*": "private", " ": "private", "empty": "",
			}}},
		{Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey,
			Extra: map[string]any{"allowed_models": []string{"public", "custom-ollama"}}},
		{Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey},
		{Platform: PlatformKimi, Type: AccountTypeAPIKey},
	}}
	gateway := &GatewayService{
		accountRepo: repo,
		compositeResolver: NewCompositeRouteResolver(compositeRouteRepoStub{routes: []CompositeModelRoute{
			{GroupID: 8, MatchType: CompositeRouteMatchExact, PublicModel: "route-alias", Enabled: true},
			{GroupID: 8, MatchType: CompositeRouteMatchExact, PublicModel: "disabled-route"},
			{GroupID: 8, MatchType: CompositeRouteMatchPrefix, PublicModel: "prefix", Enabled: true},
		}}),
	}
	models, err := gateway.ListHomeEstimateModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, repo.calls)
	require.Equal(t, []string{"custom-ollama", "gemini-x", "new-family-1", "public", "route-alias"}, models)
}

func TestListHomeEstimateModelsDefaultsAndPassthrough(t *testing.T) {
	synced := Account{Platform: PlatformKimi, Type: AccountTypeAPIKey}
	synced.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{
		Models: map[string]UpstreamModelMetadata{"kimi-synced": {}},
	})
	gateway := &GatewayService{accountRepo: &homeEstimateAccountRepo{t: t, accounts: []Account{
		{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{"openai_passthrough": true},
			Credentials: map[string]any{"model_mapping": map[string]any{"stale": "old"}}},
		{Platform: PlatformTypeSafe, Type: AccountTypeAPIKey},
		{Platform: PlatformDeepseek, Type: AccountTypeAPIKey},
		synced,
	}}}
	models, err := gateway.ListHomeEstimateModels(context.Background())
	require.NoError(t, err)
	require.Contains(t, models, "gpt-6.3-astra")
	require.Contains(t, models, "jev-latest")
	require.Contains(t, models, "deepseek-v4-pro")
	require.Contains(t, models, "kimi-synced")
	require.NotContains(t, models, "gpt-5.5")
	require.NotContains(t, models, "stale")
}

func TestListHomeEstimateModelsChannel(t *testing.T) {
	group := &Group{ID: 7, Status: StatusActive, Platform: PlatformOpenAI}
	channels := &ChannelService{}
	channels.cache.Store(populateChannelCache([]Channel{{
		ID: 1, GroupIDs: []int64{7}, Status: StatusActive, RestrictModels: true,
		ModelMapping: map[string]map[string]string{PlatformOpenAI: {"alias": "public"}},
		ModelPricing: []ChannelModelPricing{
			{Platform: PlatformOpenAI, Models: []string{"public"}},
			{Platform: PlatformGemini, Models: []string{"other-platform"}},
		},
	}}, map[int64]string{7: PlatformOpenAI}))
	gateway := &GatewayService{channelService: channels, accountRepo: &homeEstimateAccountRepo{t: t, accounts: []Account{
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Groups: []*Group{group},
			Credentials: map[string]any{"model_mapping": map[string]any{"public": "private", "restricted": "other"}}},
	}}}
	models, err := gateway.ListHomeEstimateModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"alias", "public"}, models)
}

func TestListHomeEstimateModelsReadFailure(t *testing.T) {
	failure := errors.New("catalog read failed")
	gateway := &GatewayService{accountRepo: &homeEstimateAccountRepo{t: t, err: failure}}
	models, err := gateway.ListHomeEstimateModels(context.Background())
	require.ErrorIs(t, err, failure)
	require.Nil(t, models)
}

type homeEstimateChannelRepo struct {
	ChannelRepository
}

func (homeEstimateChannelRepo) ListHomeModelChannels(context.Context) ([]Channel, error) {
	return []Channel{{
		ID: 1, Status: StatusActive, GroupIDs: []int64{7}, RestrictModels: true,
		ModelMapping: map[string]map[string]string{PlatformOpenAI: {"alias": "listed"}},
		ModelPricing: []ChannelModelPricing{{Platform: PlatformOpenAI, Models: []string{"listed"}}},
	}}, nil
}

func TestListHomeEstimateModelsIndependentOfBillingCache(t *testing.T) {
	group := &Group{ID: 7, Status: StatusActive, Platform: PlatformOpenAI}
	channels := &ChannelService{repo: homeEstimateChannelRepo{}}
	channels.storeErrorCache()
	original := channels.cache.Load()
	gateway := &GatewayService{channelService: channels, accountRepo: &homeEstimateAccountRepo{t: t, accounts: []Account{
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Groups: []*Group{group},
			Credentials: map[string]any{"model_mapping": map[string]any{"listed": "private", "restricted": "other"}}},
	}}}
	models, err := gateway.ListHomeEstimateModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"alias", "listed"}, models)
	require.Same(t, original, channels.cache.Load())
}

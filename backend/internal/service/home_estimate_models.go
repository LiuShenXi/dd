package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

type homeModelChannelReader interface {
	ListHomeModelChannels(context.Context) ([]Channel, error)
}

// The picker needs channel model names and restrictions, not prices. Keep
// this partial snapshot local to the request and out of the billing cache.
func (s *GatewayService) homeModelChannels(ctx context.Context, groups map[int64]*Group) (*ChannelService, error) {
	if s.channelService == nil || len(groups) == 0 {
		return nil, nil
	}
	reader, ok := s.channelService.repo.(homeModelChannelReader)
	if !ok {
		return s.channelService, nil
	}
	channels, err := reader.ListHomeModelChannels(ctx)
	if err != nil {
		return nil, err
	}
	platforms := make(map[int64]string, len(groups))
	for id, group := range groups {
		platforms[id] = group.Platform
	}
	listing := &ChannelService{}
	listing.cache.Store(populateChannelCache(channels, platforms))
	return listing, nil
}

// ListHomeEstimateModels lists configured public request IDs for the admin
// picker. Temporary rate limits and a lack of recent usage don't hide a model.
// This reads local configuration only, never an upstream discovery endpoint.
func (s *GatewayService) ListHomeEstimateModels(ctx context.Context) ([]string, error) {
	if s == nil || s.accountRepo == nil {
		return nil, errors.New("home model catalog unavailable")
	}
	accounts, err := s.accountRepo.ListModelAvailabilityCandidates(ctx, nil, domain.ConcretePlatformIDs(), true)
	if err != nil {
		return nil, err
	}

	// The repository hydrates all group bindings in bulk. Apply visibility per
	// group before combining results so one group's allowlist can't hide another's IDs.
	groups := make(map[int64]*Group)
	byGroup := make(map[int64][]string)
	var models []string
	for i := range accounts {
		account := &accounts[i]
		// IsModelSupported will inspect the same mapping for every candidate.
		account.PrepareSharedSnapshot()
		ids := homeEstimateAccountModels(account)
		if len(account.Groups) == 0 && len(account.GroupIDs) == 0 {
			models = append(models, ids...)
		}
		for _, group := range account.Groups {
			if group == nil || !group.IsActive() {
				continue
			}
			if isPlatformPricingMatch(group.Platform, account.Platform) {
				byGroup[group.ID] = append(byGroup[group.ID], ids...)
			} else if mixedListingAccountAllowed(group.Platform, account) {
				for _, id := range ids {
					if mixedListingModelAllowed(group.Platform, id) {
						byGroup[group.ID] = append(byGroup[group.ID], id)
					}
				}
			} else {
				continue
			}
			groups[group.ID] = group
		}
	}
	channels, err := s.homeModelChannels(ctx, groups)
	if err != nil {
		return nil, err
	}
	for id, group := range groups {
		ids := byGroup[id]
		if group.Platform == PlatformComposite {
			aliases, err := s.GetCompositeRouteModels(ctx, &id, "", true)
			if err != nil {
				return nil, err
			}
			ids = append(ids, aliases...)
		}
		var filter ChannelModelFilter
		if channels != nil {
			channel, err := channels.GetChannelForGroupStrict(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, model := range channel.SupportedModels() {
				if isPlatformPricingMatch(group.Platform, model.Platform) {
					ids = append(ids, model.Name)
				}
			}
			filter = s.listingChannelFilter(ctx, channels.lookupListingChannel(ctx, id), id, "")
		}
		visible := group.ModelAllowlist.FilterForListing(ids)
		models = append(models, filter.FilterIDs(visible)...)
	}
	// Source patterns can match concrete allowlist entries but are never options.
	models = slices.DeleteFunc(models, func(id string) bool { return strings.Contains(id, "*") })
	return dedupeAndSortModelIDs(models), nil
}

func homeEstimateAccountModels(account *Account) []string {
	mapping := account.GetModelMapping()
	if account.IsOpenAIPassthroughEnabled() && !account.IsOpenAIPassthroughModelFilterEnabled() {
		mapping = nil
	}
	if len(mapping) == 0 && account.IsSystemOneCapable() {
		if allowed := account.GetConfiguredAllowedModels(); len(allowed) > 0 || account.IsOllamaCloud() {
			return allowed
		}
	}
	ids := make([]string, 0, len(mapping))
	expand := len(mapping) == 0
	for name, target := range mapping {
		if strings.TrimSpace(target) == "" {
			continue
		}
		expand = expand || strings.Contains(name, "*")
		if account.IsModelSupported(name) {
			ids = append(ids, name)
		}
	}
	if !expand {
		return ids
	}
	// Providers without a local catalog must not inherit the Claude fallback.
	var defaults []string
	switch {
	case account.Platform == PlatformDeepseek:
		defaults = deepseekServableModels
	case !IsMultiProtocolAPIKeyProvider(account.Platform) || account.Platform == PlatformOpenCodeGo:
		defaults = defaultModelsListCandidateIDs(account.Platform)
	}
	for _, name := range defaults {
		if account.IsModelSupported(name) {
			ids = append(ids, name)
		}
	}
	// Only unmapped accounts expose synced upstream IDs directly.
	if len(mapping) == 0 {
		if snapshot := account.GetUpstreamModelMetadataSnapshot(); snapshot != nil {
			for name := range snapshot.Models {
				if account.IsModelSupported(name) {
					ids = append(ids, name)
				}
			}
		}
	}
	return ids
}

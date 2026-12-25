package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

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
	for id, group := range groups {
		ids := byGroup[id]
		if group.Platform == PlatformComposite {
			aliases, err := s.GetCompositeRouteModels(ctx, &id, "", true)
			if err != nil {
				return nil, err
			}
			ids = append(ids, aliases...)
		}
		if s.channelService != nil {
			channel, err := s.channelService.GetChannelForGroupStrict(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, model := range channel.SupportedModels() {
				if isPlatformPricingMatch(group.Platform, model.Platform) {
					ids = append(ids, model.Name)
				}
			}
		}
		visible := group.ModelAllowlist.FilterForListing(ids)
		models = append(models, s.ChannelModelFilter(ctx, &id).FilterIDs(visible)...)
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

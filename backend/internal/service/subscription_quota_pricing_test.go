//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func termPricingKey() *APIKey {
	gid := int64(100)
	return &APIKey{ID: 21, UserID: 11, GroupID: &gid, Group: &Group{ID: gid, Platform: PlatformAnthropic, SubscriptionType: "subscription", SubscriptionQuotaMode: domain.SubscriptionQuotaModeTerm, RateMultiplier: 0.8, LongContextPricingEnabled: true}}
}

func TestSubscriptionQuotaPricingIntervalOnly(t *testing.T) {
	model := "private-interval-only-model"
	resolver := newResolverWithChannel(t, []ChannelModelPricing{{Platform: PlatformAnthropic, Models: []string{model}, BillingMode: BillingModeToken, Intervals: []PricingInterval{{MinTokens: 100, MaxTokens: testPtrInt(1000), InputPrice: testPtrFloat64(0.001), OutputPrice: testPtrFloat64(0.002), CacheWritePrice: testPtrFloat64(0.003), CacheWrite1hPrice: testPtrFloat64(0.006)}}}})
	svc := &GatewayService{billingService: resolver.billingService, resolver: resolver}
	factory, err := svc.PrepareSubscriptionQuotaPricing(context.Background(), SubscriptionQuotaPricingInput{APIKey: termPricingKey(), Account: newAnthropicAPIKeyAccountForTest(), RequestedModel: model, UpstreamModel: model})
	require.NoError(t, err)
	at := time.Date(2026, 10, 19, 13, 0, 0, 0, time.UTC)
	raw, err := factory(at)
	require.NoError(t, err)
	var frozen subscriptionQuotaPricingSnapshot
	require.NoError(t, json.Unmarshal(raw, &frozen))
	require.Nil(t, frozen.Baseline.Base)
	require.True(t, frozen.Baseline.SupportsCacheBreakdown)
	result := &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 200, OutputTokens: 10, CacheCreationInputTokens: 30, CacheCreation5mTokens: 10, CacheCreation1hTokens: 20}}
	got, err := svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
	require.NoError(t, err)
	require.InDelta(t, 0.2+0.02+0.03+0.12, got.Cost.TotalCost, 1e-12)
	require.InDelta(t, (0.2+0.02+0.03+0.12)*0.8, got.Cost.ActualCost, 1e-12)
	for _, tokens := range []int{0, 100, 1001} {
		result.Usage = ClaudeUsage{InputTokens: tokens, OutputTokens: 1}
		_, err = svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
		require.Error(t, err, "no interval covers %d; cannot invent a zero base", tokens)
	}
	result.Usage = ClaudeUsage{InputTokens: 1000, OutputTokens: 1}
	_, err = svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
	require.NoError(t, err, "existing interval convention includes max")
}

func TestSubscriptionQuotaPricingFrozenRulesAndClock(t *testing.T) {
	key := termPricingKey()
	key.Group.PeakRateEnabled = true
	key.Group.PeakStart = "14:00"
	key.Group.PeakEnd = "18:00"
	key.Group.PeakRateMultiplier = 3
	billing := NewBillingService(&config.Config{}, nil)
	svc := &GatewayService{billingService: billing}
	at := time.Date(2026, 10, 19, 14, 0, 0, 0, time.UTC)
	factory, err := svc.PrepareSubscriptionQuotaPricing(context.Background(), SubscriptionQuotaPricingInput{APIKey: key, Account: newAnthropicAPIKeyAccountForTest(), RequestedModel: "claude-sonnet-4", UpstreamModel: "claude-sonnet-4"})
	require.NoError(t, err)
	// Mutable inputs may change before final admission invokes the pure factory.
	key.Group.PeakRateMultiplier = 99
	key.Group.RateMultiplier = 99
	raw, err := factory(at)
	require.NoError(t, err)
	result := &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 250001, OutputTokens: 10, CacheReadInputTokens: 20, CacheCreationInputTokens: 30, CacheCreation5mTokens: 10, CacheCreation1hTokens: 20}}
	got, err := svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
	require.NoError(t, err)
	var snap subscriptionQuotaPricingSnapshot
	require.NoError(t, json.Unmarshal(raw, &snap))
	require.Equal(t, 3.0, snap.PeakMultiplier)
	require.Equal(t, 0.8, snap.UserMultiplier)
	require.True(t, snap.Baseline.LongContext)
	expected, err := billing.CalculateCostUnified(CostInput{Model: "claude-sonnet-4", Tokens: UsageTokens{InputTokens: 250001, OutputTokens: 10, CacheReadTokens: 20, CacheCreationTokens: 30, CacheCreation5mTokens: 10, CacheCreation1hTokens: 20}, RateMultiplier: 2.4, PricingAt: at, Resolver: &ModelPricingResolver{}, Resolved: snap.Baseline.resolved()})
	require.NoError(t, err)
	require.InDelta(t, expected.ActualCost, got.Cost.ActualCost, 1e-12)
	billing.fallbackPrices = map[string]*ModelPricing{"claude-sonnet-4": {InputPricePerToken: 99, OutputPricePerToken: 99}}
	later, err := svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
	require.NoError(t, err)
	require.Equal(t, got.Cost, later.Cost)
	_, err = svc.CalculateSubscriptionQuotaCost(raw, result, at.Add(time.Second), false)
	require.Error(t, err)
	result.UsageFinal = false
	_, err = svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
	require.Error(t, err)
}

func TestSubscriptionQuotaPricingPrivateChannelTimeRule(t *testing.T) {
	at := time.Date(2026, 8, 17, 1, 0, 0, 0, time.UTC)
	resolved := channelTimeResolvedForTest(&ModelPricing{InputPricePerToken: 0.001}, nil)
	price, err := freezeSubscriptionQuotaPrice(resolved)
	require.NoError(t, err)
	resolved.channelPricing.TimePricing.Periods[0].Multiplier = 99
	snapshot := subscriptionQuotaPricingSnapshot{Version: 1, PricingAt: at, BaselineModel: "private-model", Baseline: price, UserMultiplier: 0.8, PeakMultiplier: 1}
	raw, err := json.Marshal(snapshot)
	require.NoError(t, err)
	got, err := (&GatewayService{}).CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 1000}}, at, false)
	require.NoError(t, err)
	require.InDelta(t, 2.0, got.Cost.TotalCost, 1e-12)
	require.InDelta(t, 1.6, got.Cost.ActualCost, 1e-12)
}

func TestSubscriptionQuotaPricingResponseCandidateSafety(t *testing.T) {
	at := time.Date(2026, 10, 19, 13, 0, 0, 0, time.UTC)
	price := func(rate float64) subscriptionQuotaFrozenPrice {
		return subscriptionQuotaFrozenPrice{Mode: BillingModeToken, Base: &subscriptionQuotaFrozenBase{ModelPricing: ModelPricing{InputPricePerToken: rate}}, Source: PricingSourceLiteLLM}
	}
	snap := subscriptionQuotaPricingSnapshot{Version: 1, PricingAt: at, BaselineModel: "baseline", BillingModelSource: BillingModelSourceResponse, Baseline: price(0.002), ResponseCandidates: map[string]subscriptionQuotaFrozenPrice{"cheap": price(0.001), "expensive": price(0.003), "free": price(0)}, UserMultiplier: 1, PeakMultiplier: 1}
	raw, err := json.Marshal(snap)
	require.NoError(t, err)
	for _, tc := range []struct {
		model    string
		conflict bool
		want     string
	}{{"cheap", false, "cheap"}, {"expensive", false, "baseline"}, {"free", false, "baseline"}, {"unfrozen", false, "baseline"}, {"cheap", true, "baseline"}} {
		got, err := (&GatewayService{}).CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 100}, UpstreamResponseModel: tc.model, UpstreamResponseModelConflict: tc.conflict}, at, false)
		require.NoError(t, err)
		require.Equal(t, tc.want, got.Model)
	}
}

func TestSubscriptionQuotaPricingVerifiedScopeAndAccountFreeze(t *testing.T) {
	at := time.Date(2026, 10, 19, 13, 0, 0, 0, time.UTC)
	svc := &GatewayService{billingService: NewBillingService(&config.Config{}, nil)}
	account := newAnthropicAPIKeyAccountForTest()
	rate := 0.25
	account.RateMultiplier = &rate
	factory, err := svc.PrepareSubscriptionQuotaPricing(context.Background(), SubscriptionQuotaPricingInput{APIKey: termPricingKey(), Account: account, RequestedModel: "claude-sonnet-4", UpstreamModel: "claude-sonnet-4", ForceCacheBilling: true})
	require.NoError(t, err)
	rate = 99
	raw, err := factory(at)
	require.NoError(t, err)
	verified := SubscriptionQuotaVerifiedUsage{RequestedModel: "claude-sonnet-4", UpstreamModel: "claude-sonnet-4", InputTokens: 100, OutputTokens: 10, CacheCreation5mTokens: 3, CacheCreation1hTokens: 4, CacheReadTokens: 5}
	got, err := svc.CalculateSubscriptionQuotaVerifiedCost(raw, verified, at)
	require.NoError(t, err)
	require.Zero(t, got.NormalizedUsage.InputTokens)
	require.Equal(t, 105, got.NormalizedUsage.CacheReadInputTokens)
	require.Equal(t, 7, got.NormalizedUsage.CacheCreationInputTokens)
	require.Equal(t, 0.25, got.AccountRateMultiplier)
	require.Equal(t, QuantizeUsageBillingAmount(got.Cost.TotalCost*0.25), got.AccountQuotaCost)
	for _, mutate := range []func(*SubscriptionQuotaVerifiedUsage){func(in *SubscriptionQuotaVerifiedUsage) { in.RequestedModel = "other" }, func(in *SubscriptionQuotaVerifiedUsage) { in.UpstreamModel = "other" }, func(in *SubscriptionQuotaVerifiedUsage) { in.SearchCallCount = 1 }, func(in *SubscriptionQuotaVerifiedUsage) { in.OutputTokens = -1 }, func(in *SubscriptionQuotaVerifiedUsage) {
		in.CacheCreation5mTokens = 1<<63 - 1
		in.CacheCreation1hTokens = 1
	}} {
		invalid := verified
		mutate(&invalid)
		_, err = svc.CalculateSubscriptionQuotaVerifiedCost(raw, invalid, at)
		require.Error(t, err)
	}
}

func TestSubscriptionQuotaPricingAccountStatsFrozenPrecedence(t *testing.T) {
	for _, mode := range []string{"custom", "customer", "model_default", "no_channel"} {
		t.Run(mode, func(t *testing.T) {
			billing := newTestBillingServiceForResolver()
			cs := &ChannelService{}
			customRate := 0.004
			channel := Channel{ID: 9, Status: StatusActive, GroupIDs: []int64{100}, ApplyPricingToAccountStats: mode == "customer"}
			if mode == "custom" {
				channel.ApplyPricingToAccountStats = true
				channel.AccountStatsPricingRules = []AccountStatsPricingRule{{AccountIDs: []int64{201}, Pricing: []ChannelModelPricing{{Platform: PlatformAnthropic, Models: []string{"claude-sonnet-4"}, InputPrice: &customRate}}}}
			}
			channels := []Channel{channel}
			if mode == "no_channel" {
				channels = nil
			}
			cs.cache.Store(populateChannelCache(channels, map[int64]string{100: PlatformAnthropic}))
			svc := &GatewayService{billingService: billing, channelService: cs, resolver: NewModelPricingResolver(cs, billing)}
			at := time.Date(2026, 10, 19, 13, 0, 0, 0, time.UTC)
			factory, err := svc.PrepareSubscriptionQuotaPricing(context.Background(), SubscriptionQuotaPricingInput{APIKey: termPricingKey(), Account: newAnthropicAPIKeyAccountForTest(), RequestedModel: "claude-sonnet-4", UpstreamModel: "claude-sonnet-4"})
			require.NoError(t, err)
			raw, err := factory(at)
			require.NoError(t, err)
			usage := ClaudeUsage{InputTokens: 100, OutputTokens: 2}
			result := &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: usage}
			got, err := svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
			require.NoError(t, err)
			expected := resolveAccountStatsCost(context.Background(), cs, billing, 201, 100, "claude-sonnet-4", UsageTokens{InputTokens: 100, OutputTokens: 2}, 1, got.Cost.TotalCost, "", at, true, 1)
			if expected == nil {
				require.Nil(t, got.AccountStatsCost)
			} else {
				require.NotNil(t, got.AccountStatsCost)
				require.InDelta(t, *expected, *got.AccountStatsCost, 1e-12)
			}
			customRate = 99
			svc.channelService = nil
			svc.billingService = nil
			later, err := svc.CalculateSubscriptionQuotaCost(raw, result, at, false)
			require.NoError(t, err)
			require.Equal(t, got.AccountStatsCost, later.AccountStatsCost)
		})
	}
}

func TestSubscriptionQuotaPricingPrivateChannelResponseCandidate(t *testing.T) {
	resolver := newResolverWithChannel(t, []ChannelModelPricing{{Platform: PlatformAnthropic, Models: []string{"claude-sonnet-4"}, InputPrice: testPtrFloat64(0.002)}, {Platform: PlatformAnthropic, Models: []string{"private-response-id"}, InputPrice: testPtrFloat64(0.001)}})
	svc := &GatewayService{billingService: resolver.billingService, resolver: resolver}
	at := time.Date(2026, 10, 19, 13, 0, 0, 0, time.UTC)
	factory, err := svc.PrepareSubscriptionQuotaPricing(context.Background(), SubscriptionQuotaPricingInput{APIKey: termPricingKey(), Account: newAnthropicAPIKeyAccountForTest(), RequestedModel: "claude-sonnet-4", UpstreamModel: "claude-sonnet-4", ChannelFields: ChannelUsageFields{BillingModelSource: BillingModelSourceResponse}})
	require.NoError(t, err)
	raw, err := factory(at)
	require.NoError(t, err)
	got, err := svc.CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 100}, UpstreamResponseModel: "private-response-id"}, at, false)
	require.NoError(t, err)
	require.Equal(t, "private-response-id", got.Model)
	require.InDelta(t, 0.1, got.Cost.TotalCost, 1e-12)
}

func TestSubscriptionQuotaPricingReplaysV1Rates(t *testing.T) {
	at := time.Date(2026, 11, 13, 14, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		model, effort, tier, max string
		user, stats              float64
	}{
		{"claude-fable-5.1", "max", "", "null", 3, 3},
		{"claude-fable-5.1", "max", "", "4", 4, 3},
		{"claude-sonnet-4", "max", "", "4", 4, 1},
		{"claude-fable-5.1", "high", "", "4", 1, 1},
		{"claude-opus-5.5", "", "fast", "null", 2, 1},
	} {
		t.Run(tc.model+"/"+tc.effort+"/"+tc.max, func(t *testing.T) {
			// The former writer persisted the Go field name inside base and
			// the snake_case channel field inside account_stats.custom.
			raw := json.RawMessage(fmt.Sprintf(`{"version":1,"pricing_at":%q,"baseline_model":%q,"user_multiplier":1,"peak_multiplier":1,"reasoning_effort":%q,"service_tier":%q,"baseline":{"mode":"token","source":"channel","base":{"InputPricePerToken":0.001,"MaxReasoningEffortMultiplier":%s}},"account_stats":{"model":%q,"custom":{"input_price":0.001,"max_reasoning_effort_multiplier":9}}}`, at.Format(time.RFC3339), tc.model, tc.effort, tc.tier, tc.max, tc.model))
			got, err := (&GatewayService{}).CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 1000}}, at, false)
			require.NoError(t, err)
			require.Equal(t, tc.user, got.Cost.TotalCost)
			require.NotNil(t, got.AccountStatsCost)
			require.Equal(t, tc.stats, *got.AccountStatsCost)
		})
	}
}

func TestSubscriptionQuotaPricingFreezesV2PriceRules(t *testing.T) {
	at := time.Date(2026, 11, 13, 14, 0, 0, 0, time.UTC)
	model := "claude-fable-5.1"
	usd := 0.001
	userRates := map[string]float64{"high": 2.25, "max": 4}
	statsRates := map[string]float64{"high": 3.25}
	ch := ChannelModelPricing{Platform: PlatformAnthropic, Models: []string{model}, InputPrice: &usd, ReasoningEffortMultipliers: userRates}
	cs := &ChannelService{}
	cs.cache.Store(populateChannelCache([]Channel{{ID: 9, Status: StatusActive, GroupIDs: []int64{100}, ModelPricing: []ChannelModelPricing{ch}, AccountStatsPricingRules: []AccountStatsPricingRule{{AccountIDs: []int64{201}, Pricing: []ChannelModelPricing{{Platform: PlatformAnthropic, Models: []string{model}, InputPrice: &usd, ReasoningEffortMultipliers: statsRates}}}}}}, map[int64]string{100: PlatformAnthropic}))
	billing := newTestBillingServiceForResolver()
	svc := &GatewayService{billingService: billing, channelService: cs, resolver: NewModelPricingResolver(cs, billing)}
	factory, err := svc.PrepareSubscriptionQuotaPricing(context.Background(), SubscriptionQuotaPricingInput{APIKey: termPricingKey(), Account: newAnthropicAPIKeyAccountForTest(), RequestedModel: model, UpstreamModel: model, ReasoningEffort: "high"})
	require.NoError(t, err)
	userRates["high"] = 99
	statsRates["high"] = 99
	raw, err := factory(at)
	require.NoError(t, err)
	var frozen subscriptionQuotaPricingSnapshot
	require.NoError(t, json.Unmarshal(raw, &frozen))
	require.Equal(t, 2, frozen.Version)
	got, err := (&GatewayService{}).CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 1000}}, at, false)
	require.NoError(t, err)
	require.InDelta(t, 2.25, got.Cost.TotalCost, 1e-12)
	require.NotNil(t, got.AccountStatsCost)
	require.InDelta(t, 3.25, *got.AccountStatsCost, 1e-12)
}

func TestSubscriptionQuotaPricingVersionedCards(t *testing.T) {
	at := time.Date(2026, 11, 13, 14, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, model, tier, effort string
		v1, v2                    string
		usage                     ClaudeUsage
		wantV1, wantV2            float64
	}{
		{
			name: "priority rates before default Opus Fast multiplier", model: "claude-opus-5.5", tier: "fast",
			v1:    `{"mode":"token","base":{"InputPricePerToken":0.001,"InputPricePerTokenPriority":0.005}}`,
			usage: ClaudeUsage{InputTokens: 1000}, wantV1: 5, wantV2: 2,
		},
		{
			name: "unconfigured Fable max", model: "claude-fable-5.1", effort: "max",
			v1:    `{"mode":"token","base":{"InputPricePerToken":0.001}}`,
			usage: ClaudeUsage{InputTokens: 1000}, wantV1: 3, wantV2: 1,
		},
		{
			name: "per-request effort", model: "claude-fable-5.1", effort: "max",
			v1:    `{"mode":"per_request","default_per_request_price":1,"channel":{"max_reasoning_effort_multiplier":4}}`,
			v2:    `{"mode":"per_request","default_per_request_price":1,"channel":{"reasoning_effort_multipliers":{"max":4}}}`,
			usage: ClaudeUsage{InputTokens: 1}, wantV1: 1, wantV2: 4,
		},
		{
			name: "private interval-only card", model: "private-interval", effort: "high",
			v1:    `{"mode":"token","intervals":[{"min_tokens":0,"input_price":0.001,"output_price":0.002}],"channel":{"intervals":[{"min_tokens":0,"input_price":0.001,"output_price":0.002}]}}`,
			v2:    `{"mode":"token","intervals":[{"min_tokens":0,"input_price":0.001,"output_price":0.002}],"channel":{"intervals":[{"min_tokens":0,"input_price":0.001,"output_price":0.002}],"reasoning_effort_multipliers":{"high":3}}}`,
			usage: ClaudeUsage{InputTokens: 1000, OutputTokens: 1000, ImageOutputTokens: 1000}, wantV1: 1, wantV2: 9,
		},
		{
			name: "catalog DeepSeek Pro after legacy cutoff", model: "deepseek-v4-pro",
			v1:    `{"mode":"token","source":"litellm","base":{}}`,
			usage: ClaudeUsage{InputTokens: 1000000}, wantV1: 0.15, wantV2: deepseekProOffPeakInputPrice * 1e6,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.v2 == "" {
				tc.v2 = tc.v1
			}
			for _, card := range []struct {
				version int
				price   string
				want    float64
			}{{1, tc.v1, tc.wantV1}, {2, tc.v2, tc.wantV2}} {
				raw := json.RawMessage(fmt.Sprintf(`{"version":%d,"pricing_at":%q,"baseline_model":%q,"user_multiplier":1,"peak_multiplier":1,"service_tier":%q,"reasoning_effort":%q,"baseline":%s}`, card.version, at.Format(time.RFC3339), tc.model, tc.tier, tc.effort, card.price))
				got, err := (&GatewayService{}).CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: tc.usage}, at, false)
				require.NoError(t, err, "version %d", card.version)
				require.InDelta(t, card.want, got.Cost.TotalCost, 1e-12, "version %d", card.version)
			}
		})
	}
}

func TestSubscriptionQuotaPricingFreezesV2CatalogOverrides(t *testing.T) {
	// Friday 08:00 UTC. An ordinary DeepSeek model card would replace these
	// three fields and add a peak multiplier; explicit override fields must survive.
	at := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	price, err := freezeSubscriptionQuotaPrice(&ResolvedPricing{Mode: BillingModeToken, Source: PricingSourceLiteLLM, BasePricing: &ModelPricing{InputPricePerToken: 0.001, OutputPricePerToken: 0.002, CacheReadPricePerToken: 0.003, priceOverrides: tokenPriceOverrides{input: true, output: true, cacheRead: true}}})
	require.NoError(t, err)
	raw, err := json.Marshal(subscriptionQuotaPricingSnapshot{Version: 2, PricingAt: at, BaselineModel: "deepseek-v4-pro", Baseline: price, UserMultiplier: 1, PeakMultiplier: 1})
	require.NoError(t, err)
	got, err := (&GatewayService{}).CalculateSubscriptionQuotaCost(raw, &ForwardResult{UsageObserved: true, UsageFinal: true, Usage: ClaudeUsage{InputTokens: 1000, OutputTokens: 1000, CacheReadInputTokens: 1000}}, at, false)
	require.NoError(t, err)
	require.InDelta(t, 6, got.Cost.TotalCost, 1e-12)
}

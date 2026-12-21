package service

import (
	"context"
	"strconv"
	"sync"
)

func ProvideUserService(userRepo UserRepository, settingRepo SettingRepository, invalidator APIKeyAuthCacheInvalidator, billing BillingCache, concurrency *ConcurrencyService) *UserService {
	s := NewUserService(userRepo, settingRepo, invalidator, billing)
	s.claudeConcurrency = concurrency
	return s
}

func cloneConcurrencyOverride(value *int) *int {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}

func (s *ConcurrencyService) ProjectClaudeConcurrencyUsers(ctx context.Context, users []User) {
	ctx, cancel := context.WithTimeout(ctx, ClaudeConcurrencyOperationTimeout)
	defer cancel()
	var wg sync.WaitGroup
	work := make(chan int)
	for worker := 0; worker < min(8, len(users)); worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				users[i].ClaudeConcurrencyView = s.ClaudeConcurrencyView(ctx, &users[i])
			}
		}()
	}
	for i := range users {
		work <- i
	}
	close(work)
	wg.Wait()
}

// A missing Redis reading is unknown, never an observed zero.
type ClaudeConcurrencyView struct {
	LegacyCurrentConcurrency               *int   `json:"legacy_current_concurrency"`
	LegacyConcurrencyStatus                string `json:"legacy_concurrency_status"`
	DefaultClaudeSubscriptionConcurrency   int    `json:"default_claude_subscription_concurrency"`
	EffectiveClaudeSubscriptionConcurrency *int   `json:"effective_claude_subscription_concurrency"`
	ClaudeCurrentConcurrency               *int   `json:"claude_current_concurrency"`
	ClaudeWaitingCount                     *int   `json:"claude_waiting_count"`
	ClaudeConcurrencyStatus                string `json:"claude_concurrency_status"`
	DefaultGeminiCarpoolConcurrency        int    `json:"default_gemini_carpool_concurrency"`
	EffectiveGeminiCarpoolConcurrency      *int   `json:"effective_gemini_carpool_concurrency"`
	GeminiCurrentConcurrency               *int   `json:"gemini_current_concurrency"`
	GeminiWaitingCount                     *int   `json:"gemini_waiting_count"`
	GeminiConcurrencyStatus                string `json:"gemini_concurrency_status"`
	DefaultDualCarpoolConcurrency          int    `json:"default_dual_carpool_concurrency"`
	EffectiveDualCarpoolConcurrency        *int   `json:"effective_dual_carpool_concurrency"`
	DualCurrentConcurrency                 *int   `json:"dual_current_concurrency"`
	DualWaitingCount                       *int   `json:"dual_waiting_count"`
	DualConcurrencyStatus                  string `json:"dual_concurrency_status"`
	DualGPTCurrentConcurrency              *int   `json:"dual_gpt_current_concurrency"`
	DualGPTWaitingCount                    *int   `json:"dual_gpt_waiting_count"`
	DualGPTConcurrencyStatus               string `json:"dual_gpt_concurrency_status"`
	DualGeminiCurrentConcurrency           *int   `json:"dual_gemini_current_concurrency"`
	DualGeminiWaitingCount                 *int   `json:"dual_gemini_waiting_count"`
	DualGeminiConcurrencyStatus            string `json:"dual_gemini_concurrency_status"`
}

func claudeConcurrencyAuditValue(value *int) string {
	if value == nil {
		return "default"
	}
	return strconv.Itoa(*value)
}

func (s *ConcurrencyService) ClaudeConcurrencyView(ctx context.Context, user *User) ClaudeConcurrencyView {
	out := ClaudeConcurrencyView{
		LegacyConcurrencyStatus:     "unavailable",
		ClaudeConcurrencyStatus:     "unavailable",
		GeminiConcurrencyStatus:     "unavailable",
		DualConcurrencyStatus:       "unavailable",
		DualGPTConcurrencyStatus:    "unavailable",
		DualGeminiConcurrencyStatus: "unavailable",
	}
	if s == nil || user == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, ClaudeConcurrencyOperationTimeout)
	defer cancel()

	var reads sync.WaitGroup

	var legacyCurrent *int
	legacyStatus := "unavailable"
	if legacy, ok := s.cache.(BoundedLegacyUserConcurrencyReader); ok {
		reads.Add(1)
		go func() {
			defer reads.Done()
			count, err := legacy.GetLegacyUserConcurrencyBounded(ctx, user.ID)
			if err == nil {
				legacyCurrent = &count
				legacyStatus = "available"
			}
		}()
	}

	scopedCache, hasScopedCache := s.cache.(UserScopedConcurrencyCache)

	resolveScope := func(
		scope UserConcurrencyScope,
		defaultLimit int,
		override *int,
		effectiveOut **int,
		currentOut **int,
		waitingOut **int,
		statusOut *string,
	) {
		limit := defaultLimit
		if override != nil {
			limit = *override
		}
		if !ValidScopedConcurrency(limit) {
			*statusOut = "not_configured"
			return
		}
		eff := limit
		*effectiveOut = &eff
		if !hasScopedCache {
			return
		}
		reads.Add(1)
		go func() {
			defer reads.Done()
			stats, err := scopedCache.GetScopeStats(ctx, scope, user.ID)
			if err != nil {
				return
			}
			active := stats.Active
			waiting := stats.Waiting
			*currentOut = &active
			*waitingOut = &waiting
			*statusOut = "available"
		}()
	}

	out.DefaultClaudeSubscriptionConcurrency = s.claudeDefault
	out.DefaultGeminiCarpoolConcurrency = s.geminiDefault
	out.DefaultDualCarpoolConcurrency = s.dualDefault

	var claudeEffective, claudeCurrent, claudeWaiting *int
	claudeStatus := "unavailable"
	resolveScope(UserConcurrencyClaudeSubscription, s.claudeDefault, user.ClaudeSubscriptionConcurrency, &claudeEffective, &claudeCurrent, &claudeWaiting, &claudeStatus)

	var geminiEffective, geminiCurrent, geminiWaiting *int
	geminiStatus := "unavailable"
	resolveScope(UserConcurrencyGeminiCarpool, s.geminiDefault, user.GeminiCarpoolConcurrency, &geminiEffective, &geminiCurrent, &geminiWaiting, &geminiStatus)

	var dualEffective, dualCurrent, dualWaiting *int
	dualStatus := "unavailable"
	resolveScope(UserConcurrencyDualCarpool, s.dualDefault, user.DualCarpoolConcurrency, &dualEffective, &dualCurrent, &dualWaiting, &dualStatus)

	// The configured limit applies to each side. The compatibility total also
	// includes any legacy leases still draining during a rolling upgrade.
	resolveScope(UserConcurrencyDualGPT, s.dualDefault, user.DualCarpoolConcurrency, &dualEffective, &out.DualGPTCurrentConcurrency, &out.DualGPTWaitingCount, &out.DualGPTConcurrencyStatus)
	resolveScope(UserConcurrencyDualGemini, s.dualDefault, user.DualCarpoolConcurrency, &dualEffective, &out.DualGeminiCurrentConcurrency, &out.DualGeminiWaitingCount, &out.DualGeminiConcurrencyStatus)

	reads.Wait()
	if dualStatus == "available" {
		if out.DualGPTConcurrencyStatus == "available" && out.DualGeminiConcurrencyStatus == "available" {
			*dualCurrent += *out.DualGPTCurrentConcurrency + *out.DualGeminiCurrentConcurrency
			*dualWaiting += *out.DualGPTWaitingCount + *out.DualGeminiWaitingCount
		} else {
			dualStatus, dualCurrent, dualWaiting = "unavailable", nil, nil
		}
	}

	out.LegacyCurrentConcurrency = legacyCurrent
	out.LegacyConcurrencyStatus = legacyStatus

	out.EffectiveClaudeSubscriptionConcurrency = claudeEffective
	out.ClaudeCurrentConcurrency = claudeCurrent
	out.ClaudeWaitingCount = claudeWaiting
	out.ClaudeConcurrencyStatus = claudeStatus

	out.EffectiveGeminiCarpoolConcurrency = geminiEffective
	out.GeminiCurrentConcurrency = geminiCurrent
	out.GeminiWaitingCount = geminiWaiting
	out.GeminiConcurrencyStatus = geminiStatus

	out.EffectiveDualCarpoolConcurrency = dualEffective
	out.DualCurrentConcurrency = dualCurrent
	out.DualWaitingCount = dualWaiting
	out.DualConcurrencyStatus = dualStatus

	return out
}

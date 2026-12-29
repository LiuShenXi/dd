package service

import (
	"math"
	"strings"
	"time"
)

// EndedAt is a censoring time unless Failed is true. Deletion, expiry,
// manual suspension and quota limits alone do not establish a failure.
type ProcurementLifecycle struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind"`
	CreatedAt   time.Time  `json:"created_at"`
	FirstUsedAt *time.Time `json:"first_used_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	EndedAt     *time.Time `json:"ended_at"`
	Failed      bool       `json:"failed"`
}

// ProcurementAccount is an allowlisted, passive projection. A healthy account
// with an unrecognised plan still requires an operator's inventory assignment.
type ProcurementAccount struct {
	ID                int64      `json:"id"`
	GroupIDs          []int64    `json:"group_ids"`
	Shared            bool       `json:"shared"`
	Kind              string     `json:"kind"`
	Plan              string     `json:"plan"`
	Available         bool       `json:"available"`
	Reason            string     `json:"reason"`
	RecoverAt         *time.Time `json:"recover_at"`
	Concurrency       int        `json:"concurrency"`
	WeeklyQuota       *float64   `json:"weekly_quota"`
	RemainingWeekly   *float64   `json:"remaining_weekly"`
	Remaining5H       *float64   `json:"remaining_5h"`
	UsedWeeklyPercent *float64   `json:"used_weekly_percent"`
	Used5HPercent     *float64   `json:"used_5h_percent"`
	WeeklyResetAt     *time.Time `json:"weekly_reset_at"`
	Reset5HAt         *time.Time `json:"reset_5h_at"`
	EstimatedWeekly   bool       `json:"estimated_weekly"`
	Estimated5H       bool       `json:"estimated_5h"`
	WeeklyCost        float64    `json:"weekly_cost"`
	Cost5H            float64    `json:"cost_5h"`
	ObservedAt        *time.Time `json:"observed_at"`
	CreatedAt         time.Time  `json:"created_at"`
	FirstUsedAt       *time.Time `json:"first_used_at"`
	LastUsedAt        *time.Time `json:"last_used_at"`
	ExpiresAt         *time.Time `json:"expires_at"`
	// Account-rated usage inside and outside the selected carpool cohort.
	// These are historical flows. Remaining balances already reflect them.
	SelectedCost24H float64 `json:"selected_cost_24h"`
	SelectedCost7D  float64 `json:"selected_cost_7d"`
	OtherCost24H    float64 `json:"other_cost_24h"`
	OtherCost7D     float64 `json:"other_cost_7d"`
}

func procurementPlan(a *Account) (kind, plan string) {
	// Local 10x entitlement aliases do not identify the procurement channel.
	key := strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(a.GetCredential("plan_type")))
	if key == "cpa" || a.Type == "cpa" {
		return "cpa", "cpa"
	}
	if !a.IsOpenAIOAuthLike() {
		return "unknown", "unknown"
	}
	switch key {
	case "plus":
		return "plus", "plus"
	case "pro", "chatgptpro", "20x", "pro20x":
		return "20x", "pro"
	case "10x", "pro10x":
		return "10x", "pro_10x"
	case "prolite":
		return "unknown", "pro_lite"
	case "selfservebusinessprolite":
		return "10x", "business_premium"
	default:
		return "unknown", "unknown"
	}
}

// NewProcurementAccount only reads local metadata. Calling the usual active
// usage/scheduler paths can refresh tokens, probe upstream or consume resets.
func NewProcurementAccount(a *Account, firstUsedAt *time.Time, now time.Time) ProcurementAccount {
	p := ProcurementAccount{
		ID: a.ID, Concurrency: a.Concurrency, CreatedAt: a.CreatedAt,
		GroupIDs: a.GroupIDs, Shared: len(a.GroupIDs) > 1,
		FirstUsedAt: firstUsedAt, LastUsedAt: a.LastUsedAt, ExpiresAt: a.ExpiresAt,
	}
	p.Kind, p.Plan = procurementPlan(a)
	// A renewable OAuth token's expires_at says nothing about account lifetime.
	if sub := a.GetCredentialAsTime("subscription_expires_at"); sub != nil && sub.Unix() > 0 && sub.Year() <= 9999 {
		p.ExpiresAt = pickSooner(p.ExpiresAt, sub)
	}
	if a.IsOpenAIOAuthLike() && p.Kind != "cpa" {
		if raw, ok := a.Extra["codex_usage_updated_at"].(string); ok {
			if at, err := parseTime(raw); err == nil {
				p.ObservedAt = &at
			}
		}
		p.UsedWeeklyPercent, p.WeeklyResetAt, p.EstimatedWeekly = procurementWindow(a.Extra, "7d", 7*24*time.Hour, now)
		p.Used5HPercent, p.Reset5HAt, p.Estimated5H = procurementWindow(a.Extra, "5h", 5*time.Hour, now)
	}
	p.Reason, p.RecoverAt = p.availability(a, now)
	p.Available = p.Reason == ""
	return p
}

func procurementWindow(extra map[string]any, key string, duration time.Duration, now time.Time) (*float64, *time.Time, bool) {
	// Zero minutes is used for an absent secondary limit.
	if mins, ok := resolveAccountExtraNumber(extra, "codex_"+key+"_window_minutes"); ok && mins != duration.Minutes() {
		return nil, nil, false
	}
	var reset *time.Time
	if t, ok := openAICodexWindowResetAt(extra, key); ok {
		if t.After(now.Add(duration)) || t.Unix() <= 0 {
			return nil, nil, false
		}
		if !t.After(now) {
			// A later reset has not been observed. Advance the anchor, never
			// recycle the old percentage. UsageStarts selects only costs
			// posted in this new window for the caller's capacity estimate.
			next := now.Add(duration - now.Sub(t)%duration)
			return nil, &next, true
		}
		reset = &t
	} else if openAICodexSnapshotStaleForPause(extra, now) {
		return nil, nil, false
	}
	percent, ok := resolveAccountExtraNumber(extra, "codex_"+key+"_used_percent")
	if !ok || math.IsNaN(percent) || math.IsInf(percent, 0) || percent < 0 {
		return nil, reset, false
	}
	percent = math.Min(100, percent)
	return &percent, reset, false
}

func (p ProcurementAccount) availability(a *Account, now time.Time) (string, *time.Time) {
	switch {
	case !a.IsActive():
		return "inactive", nil
	case p.ExpiresAt != nil && !now.Before(*p.ExpiresAt):
		return "expired", nil
	case !a.Schedulable:
		return "paused", nil
	case a.SupportsAccountQuota() && a.IsQuotaExceeded():
		return "rate_limited", nil
	}
	// All overlapping holds have to clear. An unknown release time
	// prevents the forecast from treating this as a scheduled recovery.
	var reason string
	var latest *time.Time
	for _, hold := range []struct {
		name    string
		until   *time.Time
		applies bool
	}{
		{"overloaded", a.OverloadUntil, a.OverloadUntil != nil},
		{"rate_limited", a.RateLimitResetAt, a.RateLimitResetAt != nil},
		{"cooldown", a.TempUnschedulableUntil, a.TempUnschedulableUntil != nil},
		{"quota_7d", p.WeeklyResetAt, procurementWindowBlocked(a.Extra, "7d", p.UsedWeeklyPercent)},
		{"quota_5h", p.Reset5HAt, procurementWindowBlocked(a.Extra, "5h", p.Used5HPercent)},
	} {
		if !hold.applies {
			continue
		}
		if hold.until == nil {
			return hold.name, nil
		}
		if hold.until.After(now) && (latest == nil || hold.until.After(*latest)) {
			reason, latest = hold.name, hold.until
		}
	}
	return reason, latest
}

func procurementWindowBlocked(extra map[string]any, key string, used *float64) bool {
	if used == nil {
		return false
	}
	limit, _ := resolveAccountExtraNumber(extra, "auto_pause_"+key+"_threshold")
	return *used >= 100 || (limit > 0 && *used/100 >= limit && !resolveAccountExtraBool(extra, "auto_pause_"+key+"_disabled"))
}

func (p ProcurementAccount) UsageStarts(now time.Time) (weekly, fiveHour time.Time) {
	return codexWindowStatsStart(&UsageProgress{ResetsAt: p.WeeklyResetAt}, 7*24*time.Hour, now),
		codexWindowStatsStart(&UsageProgress{ResetsAt: p.Reset5HAt}, 5*time.Hour, now)
}

// EstimateQuotas mirrors AccountUsageCell.estimateWindowTotalCost. Missing
// observations, rollover and zero denominators must leave the estimate null.
func (p *ProcurementAccount) EstimateQuotas(weeklyCost, fiveHourCost float64) {
	p.WeeklyQuota, p.RemainingWeekly = procurementEstimate(weeklyCost, p.UsedWeeklyPercent)
	_, p.Remaining5H = procurementEstimate(fiveHourCost, p.Used5HPercent)
	p.WeeklyCost, p.Cost5H = weeklyCost, fiveHourCost
}

func procurementEstimate(cost float64, percent *float64) (*float64, *float64) {
	if percent == nil || *percent <= 0 || cost <= 0 {
		return nil, nil
	}
	total := cost * 100 / *percent
	if math.IsNaN(total) || math.IsInf(total, 0) {
		return nil, nil
	}
	remaining := math.Max(0, total-cost)
	return &total, &remaining
}

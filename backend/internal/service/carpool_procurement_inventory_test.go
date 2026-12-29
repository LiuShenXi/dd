//go:build unit

package service

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func procurementTestAccount() *Account {
	return &Account{
		ID: 17, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Status: StatusActive, Schedulable: true, Concurrency: 8,
		Credentials: map[string]any{"plan_type": "plus", "access_token": "private-value"},
		Extra:       map[string]any{},
	}
}

func TestProcurementInventoryClassification(t *testing.T) {
	for _, tc := range []struct{ plan, wantKind, wantPlan string }{
		{" Plus ", "plus", "plus"},
		{"pro", "20x", "pro"},
		{"chatgpt_pro", "20x", "pro"},
		{"pro_10x", "10x", "pro_10x"},
		{"10x", "10x", "pro_10x"},
		{"self_serve_business_prolite", "10x", "business_premium"},
		{"pro-lite", "unknown", "pro_lite"},
		{"CPA", "cpa", "cpa"},
		{"unknown-private-value", "unknown", "unknown"},
	} {
		t.Run(tc.plan, func(t *testing.T) {
			a := procurementTestAccount()
			a.Credentials["plan_type"] = tc.plan
			a.Name, a.ErrorMessage = "plus-private-value", "private-value"
			p := NewProcurementAccount(a, nil, time.Now())
			require.Equal(t, tc.wantKind, p.Kind)
			require.Equal(t, tc.wantPlan, p.Plan)
			require.True(t, p.Available)
			require.Nil(t, p.WeeklyQuota)
			require.Nil(t, p.RemainingWeekly)
			require.Nil(t, p.FirstUsedAt)
			b, err := json.Marshal(p)
			require.NoError(t, err)
			require.NotContains(t, string(b), "private-value")
		})
	}
	a := procurementTestAccount()
	a.Type = AccountTypeAPIKey
	require.Equal(t, "unknown", NewProcurementAccount(a, nil, time.Now()).Kind)
}

func TestProcurementInventoryHealth(t *testing.T) {
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	next := now.Add(time.Hour)
	for _, tc := range []struct {
		reason string
		set    func(a *Account)
	}{
		{"inactive", func(a *Account) { a.Status = StatusError }},
		{"expired", func(a *Account) { a.ExpiresAt = &now }},
		{"paused", func(a *Account) { a.Schedulable = false }},
		{"overloaded", func(a *Account) { a.OverloadUntil = &next }},
		{"rate_limited", func(a *Account) { a.RateLimitResetAt = &next }},
		{"cooldown", func(a *Account) { a.TempUnschedulableUntil = &next }},
		{"quota_7d", func(a *Account) { a.Extra["codex_7d_used_percent"] = "100" }},
		{"quota_5h", func(a *Account) { a.Extra["codex_5h_used_percent"] = 110 }},
		{"quota_7d", func(a *Account) {
			a.Extra["codex_7d_used_percent"], a.Extra["auto_pause_7d_threshold"] = 96, .95
		}},
		{"", func(a *Account) {
			a.Extra["codex_7d_used_percent"], a.Extra["auto_pause_7d_threshold"] = 96, .95
			a.Extra["auto_pause_7d_disabled"] = true
			a.RateLimitResetAt = &now
		}},
		{"", func(a *Account) {
			a.Extra["codex_5h_used_percent"], a.Extra["codex_5h_window_minutes"] = 100, 0
		}},
		{"", func(a *Account) {
			a.Extra["codex_7d_used_percent"], a.Extra["codex_7d_reset_at"] = 100, now.Format(time.RFC3339)
		}},
		{"", func(a *Account) {
			a.Extra["codex_7d_used_percent"] = 100
			a.Extra["codex_usage_updated_at"] = now.Add(-24 * time.Hour).Format(time.RFC3339)
		}},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			a := procurementTestAccount()
			tc.set(a)
			p := NewProcurementAccount(a, nil, now)
			require.Equal(t, tc.reason, p.Reason)
			require.Equal(t, tc.reason == "", p.Available)
		})
	}
}

func TestProcurementInventoryWindowsAndExpiry(t *testing.T) {
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	first, observed := now.Add(-72*time.Hour), now.Add(-time.Hour)
	expiry, subscription := now.Add(120*time.Hour), now.Add(96*time.Hour)
	a := procurementTestAccount()
	a.ExpiresAt = &expiry
	a.Credentials["expires_at"] = first.Format(time.RFC3339)
	a.Credentials["subscription_expires_at"] = subscription.Format(time.RFC3339)
	a.Extra["codex_usage_updated_at"] = observed.Format(time.RFC3339)
	a.Extra["codex_5h_used_percent"] = 50
	a.Extra["codex_5h_reset_after_seconds"] = 7200
	a.Extra["codex_7d_used_percent"] = 25
	a.Extra["codex_7d_reset_at"] = now.Add(24 * time.Hour).Format(time.RFC3339)
	p := NewProcurementAccount(a, &first, now)
	require.True(t, p.Available)
	require.Equal(t, &first, p.FirstUsedAt)
	require.Equal(t, &subscription, p.ExpiresAt)
	require.Equal(t, &observed, p.ObservedAt)
	weeklyStart, fiveHourStart := p.UsageStarts(now)
	require.Equal(t, now.Add(-6*24*time.Hour), weeklyStart)
	require.Equal(t, now.Add(-4*time.Hour), fiveHourStart)
	p.EstimateQuotas(40, 15)
	require.Equal(t, 160.0, *p.WeeklyQuota)
	require.Equal(t, 120.0, *p.RemainingWeekly)
	require.Equal(t, 15.0, *p.Remaining5H)
	p.EstimateQuotas(0, math.NaN())
	require.Nil(t, p.WeeklyQuota)
	require.Nil(t, p.Remaining5H)
	a.Extra["codex_7d_used_percent"] = 0
	a.Extra["codex_5h_used_percent"] = "NaN"
	p = NewProcurementAccount(a, nil, now)
	p.EstimateQuotas(40, 15)
	require.Nil(t, p.WeeklyQuota)
	require.Nil(t, p.Used5HPercent)
	require.Nil(t, p.Remaining5H)
}

func TestProcurementResetEstimates(t *testing.T) {
	now := time.Date(2026, 12, 29, 5, 0, 0, 0, time.UTC)
	a := procurementTestAccount()
	a.Extra["codex_7d_used_percent"] = 100
	a.Extra["codex_5h_used_percent"] = 100
	a.Extra["codex_7d_reset_at"] = now.Add(-8 * 24 * time.Hour).Format(time.RFC3339)
	a.Extra["codex_5h_reset_at"] = now.Add(-5 * time.Hour).Format(time.RFC3339)
	p := NewProcurementAccount(a, nil, now)
	require.True(t, p.Available)
	require.Nil(t, p.RecoverAt)
	require.True(t, p.EstimatedWeekly)
	require.True(t, p.Estimated5H)
	require.Nil(t, p.UsedWeeklyPercent)
	require.Nil(t, p.Used5HPercent)
	week, five := p.UsageStarts(now)
	require.Equal(t, now.Add(-24*time.Hour), week)
	require.Equal(t, now, five)
	p.EstimateQuotas(99, 1)
	require.Equal(t, 99.0, p.WeeklyCost)
	require.Equal(t, 1.0, p.Cost5H)
	require.Nil(t, p.WeeklyQuota, "old percentages must never be applied to new costs")
}

func TestProcurementRecoveryOverlap(t *testing.T) {
	now := time.Date(2026, 12, 29, 5, 0, 0, 0, time.UTC)
	a := procurementTestAccount()
	cooldown := now.Add(time.Hour)
	a.TempUnschedulableUntil = &cooldown
	a.Extra["codex_5h_used_percent"] = 100
	a.Extra["codex_5h_reset_at"] = now.Add(3 * time.Hour).Format(time.RFC3339)
	p := NewProcurementAccount(a, nil, now)
	require.False(t, p.Available)
	require.Equal(t, "quota_5h", p.Reason)
	require.Equal(t, now.Add(3*time.Hour), *p.RecoverAt)
	a.Extra["codex_7d_used_percent"] = 100
	p = NewProcurementAccount(a, nil, now)
	require.Nil(t, p.RecoverAt, "unknown weekly reset blocks timed return")
	a.Extra["codex_7d_reset_at"] = now.Add(48 * time.Hour).Format(time.RFC3339)
	p = NewProcurementAccount(a, nil, now)
	require.Equal(t, "quota_7d", p.Reason)
	require.Equal(t, now.Add(48*time.Hour), *p.RecoverAt)
	a.Schedulable = false
	p = NewProcurementAccount(a, nil, now)
	require.Equal(t, "paused", p.Reason)
	require.Nil(t, p.RecoverAt)
}

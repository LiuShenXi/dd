package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseInviteBoostSettingsTrialAmount(t *testing.T) {
	defaults := InviteBoostSettings{CardCount: 2, MinAmountUSD: 50, TrialAmountUSD: 30}
	for _, raw := range []string{
		"",
		`{"enabled":true}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":75,"trial_amount_usd":null}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":75,"trial_amount_usd":"30"}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":75,"trial_amount_usd":0}`,
		`{"enabled":true,"card_count":2,"min_amount_usd":75,"trial_amount_usd":20.001}`,
	} {
		require.Equal(t, defaults, parseInviteBoostSettings(raw), "raw %s", raw)
	}
	legacy := parseInviteBoostSettings(`{"enabled":true,"card_count":3,"min_amount_usd":65.25}`)
	require.Equal(t, InviteBoostSettings{Enabled: true, CardCount: 3, MinAmountUSD: 65.25, TrialAmountUSD: 65.25}, legacy)
	current := parseInviteBoostSettings(`{"enabled":true,"card_count":3,"min_amount_usd":65.25,"trial_amount_usd":12.35}`)
	require.Equal(t, InviteBoostSettings{Enabled: true, CardCount: 3, MinAmountUSD: 65.25, TrialAmountUSD: 12.35}, current)
}

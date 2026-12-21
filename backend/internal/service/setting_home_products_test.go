package service

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHomeProductsSettingsDefaultsWhenMissing(t *testing.T) {
	svc := NewSettingService(&panelRateLimitSettingRepo{}, nil)

	settings, err := svc.GetHomeProductsSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, DefaultHomeProductsSettings(), settings)
}

func TestHomeProductsSettingsRoundTrip(t *testing.T) {
	repo := &panelRateLimitSettingRepo{}
	svc := NewSettingService(repo, nil)

	in := &HomeProductsSettings{
		GPTCarpool:   HomeProductGPTCarpool{Enabled: true, Status: HomeProductStatusAvailable, Rules: []string{"  每 7 天补满  ", "", " "}},
		ClaudeWeekly: HomeProductClaudeWeekly{Enabled: false, Status: HomeProductStatusSoldOut, PlanID: 12, Rules: []string{"7×24 小时"}},
		Contact:      "  微信 abc  ",
	}
	require.NoError(t, svc.SetHomeProductsSettings(context.Background(), in))

	out, err := svc.GetHomeProductsSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"每 7 天补满"}, out.GPTCarpool.Rules)
	require.True(t, out.GeminiCarpool.Enabled)
	require.Equal(t, HomeProductStatusPilot, out.GeminiCarpool.Status)
	require.True(t, out.DualCarpool.Enabled)
	require.Equal(t, HomeProductStatusPilot, out.DualCarpool.Status)
	require.Empty(t, out.DualCarpool.Rules)
	require.Equal(t, int64(12), out.ClaudeWeekly.PlanID)
	require.False(t, out.ClaudeWeekly.Enabled)
	require.Equal(t, HomeProductStatusSoldOut, out.ClaudeWeekly.Status)
	require.Equal(t, "微信 abc", out.Contact)

	// Explicitly configuring dual_carpool (including disabled state with valid status) round-trips cleanly.
	in.DualCarpool = HomeProductGPTCarpool{Enabled: false, Status: HomeProductStatusSoon, Rules: []string{"  双边每周补满  ", ""}}
	require.NoError(t, svc.SetHomeProductsSettings(context.Background(), in))
	out2, err := svc.GetHomeProductsSettings(context.Background())
	require.NoError(t, err)
	require.False(t, out2.DualCarpool.Enabled)
	require.Equal(t, HomeProductStatusSoon, out2.DualCarpool.Status)
	require.Equal(t, []string{"双边每周补满"}, out2.DualCarpool.Rules)
}

func TestHomeProductsSettingsCopyRoundTrip(t *testing.T) {
	svc := NewSettingService(&panelRateLimitSettingRepo{}, nil)
	in := DefaultHomeProductsSettings()
	in.Copy = HomeProductCopy{"tier_concurrency": " 并发数 ", "subtitle": "  任意两订阅享 95 折  ", "title": "  ", "terminal_response": strings.Repeat("好", homeProductCopyMaxRunes)}
	in.HideContact = true
	in.GPTCarpool.Copy = HomeProductCopy{"highlight": "  最高 ${quota}  "}
	in.GeminiCarpool.Copy = HomeProductCopy{"tagline": ""}
	in.DualCarpool.Copy = HomeProductCopy{"view_rules": " 双拼说明 "}
	in.DualCarpool.HideRules = true
	in.DualCarpool.RulesMarkdown = strings.Repeat("好", homeProductDocumentMaxRunes)
	in.GeminiCarpool.RulesMarkdown = " \n  "
	in.ClaudeWeekly.Copy = HomeProductCopy{"name": " 周票 "}
	in.ClaudeWeekly.HideRules = true
	require.NoError(t, svc.SetHomeProductsSettings(context.Background(), in))

	out, err := svc.GetHomeProductsSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, "任意两订阅享 95 折", out.Copy["subtitle"])
	require.Equal(t, "并发数", out.Copy["tier_concurrency"])
	require.Contains(t, out.Copy, "title")
	require.Empty(t, out.Copy["title"])
	require.NotContains(t, out.Copy, "hero_title")
	require.Equal(t, strings.Repeat("好", homeProductCopyMaxRunes), out.Copy["terminal_response"])
	require.True(t, out.HideContact)
	require.Equal(t, HomeProductCopy{"highlight": "最高 ${quota}"}, out.GPTCarpool.Copy)
	require.Equal(t, HomeProductCopy{"tagline": ""}, out.GeminiCarpool.Copy)
	require.Equal(t, HomeProductCopy{"view_rules": "双拼说明"}, out.DualCarpool.Copy)
	require.True(t, out.DualCarpool.HideRules)
	require.Equal(t, in.DualCarpool.RulesMarkdown, out.DualCarpool.RulesMarkdown)
	require.Empty(t, out.GeminiCarpool.RulesMarkdown)
	require.Equal(t, HomeProductCopy{"name": "周票"}, out.ClaudeWeekly.Copy)
	require.True(t, out.ClaudeWeekly.HideRules)
}

func TestHomeProductsSettingsRejectsInvalid(t *testing.T) {
	svc := NewSettingService(&panelRateLimitSettingRepo{}, nil)
	valid := func() *HomeProductsSettings { return DefaultHomeProductsSettings() }

	cases := map[string]func(*HomeProductsSettings){
		"status":             func(s *HomeProductsSettings) { s.GPTCarpool.Status = "free" },
		"dual status":        func(s *HomeProductsSettings) { s.DualCarpool.Status = "invalid" },
		"plan id":            func(s *HomeProductsSettings) { s.ClaudeWeekly.PlanID = -1 },
		"contact":            func(s *HomeProductsSettings) { s.Contact = strings.Repeat("长", homeProductContactMax+1) },
		"unknown page field": func(s *HomeProductsSettings) { s.Copy = HomeProductCopy{"name": "x"} },
		"unknown card field": func(s *HomeProductsSettings) { s.GPTCarpool.Copy = HomeProductCopy{"price_cny": "0"} },
		"page copy length": func(s *HomeProductsSettings) {
			s.Copy = HomeProductCopy{"subtitle": strings.Repeat("长", homeProductCopyMaxRunes+1)}
		},
		"card copy length": func(s *HomeProductsSettings) {
			s.ClaudeWeekly.Copy = HomeProductCopy{"name": strings.Repeat("长", homeProductCopyMaxRunes+1)}
		},
		"rule len": func(s *HomeProductsSettings) {
			s.ClaudeWeekly.Rules = []string{strings.Repeat("长", homeProductRuleMaxRunes+1)}
		},
		"dual rule len": func(s *HomeProductsSettings) {
			s.DualCarpool.Rules = []string{strings.Repeat("长", homeProductRuleMaxRunes+1)}
		},
		"markdown length": func(s *HomeProductsSettings) {
			s.ClaudeWeekly.RulesMarkdown = strings.Repeat("长", homeProductDocumentMaxRunes+1)
		},
		"rule count": func(s *HomeProductsSettings) {
			s.GPTCarpool.Rules = make([]string, homeProductRulesMax+1)
			for i := range s.GPTCarpool.Rules {
				s.GPTCarpool.Rules[i] = "x"
			}
		},
		"dual rule count": func(s *HomeProductsSettings) {
			s.DualCarpool.Rules = make([]string, homeProductRulesMax+1)
			for i := range s.DualCarpool.Rules {
				s.DualCarpool.Rules[i] = "x"
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := valid()
			mutate(s)
			require.Error(t, svc.SetHomeProductsSettings(context.Background(), s))
		})
	}
}

func TestHomeProductsSettingsFallsBackOnCorruptValue(t *testing.T) {
	repo := &panelRateLimitSettingRepo{values: map[string]string{SettingKeyHomeProductsSettings: `{"gpt_carpool":{"status":"bogus"}}`}}
	svc := NewSettingService(repo, nil)

	settings, err := svc.GetHomeProductsSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, DefaultHomeProductsSettings(), settings)
}

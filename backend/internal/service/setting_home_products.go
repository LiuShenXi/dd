package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"
)

// HomeProductsSettings 首页车次卡片的展示配置（JSON 存于 settings 表）。
// 价格与额度不在这里：GPT、Gemini 与双拼拼车取 carpool_plans 最新版本，Claude 周卡取
// PlanID 指向的 subscription_plans（price / term_quota_usd）及其分组倍率，
// 与开通会员时读取的是同一份数据。
type HomeProductsSettings struct {
	Copy          HomeProductCopy         `json:"copy,omitempty"`
	GeminiCarpool HomeProductGPTCarpool   `json:"gemini_carpool"`
	GPTCarpool    HomeProductGPTCarpool   `json:"gpt_carpool"`
	DualCarpool   HomeProductGPTCarpool   `json:"dual_carpool"`
	ClaudeWeekly  HomeProductClaudeWeekly `json:"claude_weekly"`
	// 旧配置中 contact 为空表示默认文案，隐藏要单独标记。
	Contact     string `json:"contact"`
	HideContact bool   `json:"hide_contact"`
}

// HomeProductCopy 只保存手动覆盖的文案。缺键使用默认文案，空字符串隐藏该项。
type HomeProductCopy map[string]string

// UnmarshalJSON 在管理员提交 copy 时完整替换，允许通过删除键恢复默认文案。
// 旧客户端省略整个 copy 时不会调用此方法，已有配置保留。
func (c *HomeProductCopy) UnmarshalJSON(data []byte) error {
	var fields map[string]*string
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("copy must be an object")
	}
	out := make(HomeProductCopy, len(fields))
	for key, value := range fields {
		if value == nil {
			return fmt.Errorf("copy.%s must be a string", key)
		}
		out[key] = *value
	}
	*c = out
	return nil
}

// HomeProductGPTCarpool 拼车卡片展示配置。
type HomeProductGPTCarpool struct {
	Enabled bool            `json:"enabled"`
	Status  string          `json:"status"`
	Copy    HomeProductCopy `json:"copy,omitempty"`
	// 旧配置中 rules 为空表示默认规则，隐藏要单独标记。
	Rules         []string `json:"rules"`
	HideRules     bool     `json:"hide_rules"`
	RulesMarkdown string   `json:"rules_markdown,omitempty"`
}

// HomeProductClaudeWeekly Claude 周卡卡片展示配置。
type HomeProductClaudeWeekly struct {
	Enabled bool            `json:"enabled"`
	Status  string          `json:"status"`
	Copy    HomeProductCopy `json:"copy,omitempty"`
	// PlanID 关联的 Claude 周卡订阅套餐（term 模式），0 表示未关联
	PlanID        int64    `json:"plan_id"`
	Rules         []string `json:"rules"`
	HideRules     bool     `json:"hide_rules"`
	RulesMarkdown string   `json:"rules_markdown,omitempty"`
}

const (
	HomeProductStatusAvailable = "available"
	HomeProductStatusPilot     = "pilot"
	HomeProductStatusSoon      = "soon"
	HomeProductStatusSoldOut   = "sold_out"

	homeProductRulesMax         = 10
	homeProductRuleMaxRunes     = 120
	homeProductDocumentMaxRunes = 20000
	homeProductContactMax       = 200
	homeProductCopyMaxRunes     = 200
)

var homePageCopyKeys = []string{
	"hero_title", "hero_subtitle", "get_started", "go_to_dashboard",
	"terminal_title", "terminal_command", "terminal_comment", "terminal_status", "terminal_response",
	"title", "subtitle", "price_tbd", "tier_seats", "tier_price", "tier_quota", "tier_concurrency", "seats",
}

var homeCardCopyKeys = []string{
	"mark", "name", "tagline", "status_label", "price_unit", "highlight", "highlight_pending", "view_rules",
}

func (c HomeProductCopy) normalize(allowed []string) error {
	for key, value := range c {
		if !slices.Contains(allowed, key) {
			return fmt.Errorf("unknown copy field %q", key)
		}
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > homeProductCopyMaxRunes {
			return fmt.Errorf("copy.%s must be at most %d characters", key, homeProductCopyMaxRunes)
		}
		c[key] = value
	}
	return nil
}

var homeProductStatuses = map[string]struct{}{
	HomeProductStatusAvailable: {},
	HomeProductStatusPilot:     {},
	HomeProductStatusSoon:      {},
	HomeProductStatusSoldOut:   {},
}

// DefaultHomeProductsSettings 返回默认首页车次展示配置。
func DefaultHomeProductsSettings() *HomeProductsSettings {
	return &HomeProductsSettings{
		GeminiCarpool: HomeProductGPTCarpool{Enabled: true, Status: HomeProductStatusPilot, Rules: []string{}},
		GPTCarpool: HomeProductGPTCarpool{
			Enabled: true,
			Status:  HomeProductStatusAvailable,
			Rules:   []string{},
		},
		DualCarpool: HomeProductGPTCarpool{
			Enabled: true,
			Status:  HomeProductStatusPilot,
			Rules:   []string{},
		},
		ClaudeWeekly: HomeProductClaudeWeekly{
			Enabled: true,
			Status:  HomeProductStatusPilot,
			Rules:   []string{},
		},
	}
}

// normalizeHomeProductRules 去除首尾空白并丢弃空行。
func normalizeHomeProductRules(rules []string) []string {
	out := make([]string, 0, len(rules))
	for _, rule := range rules {
		if trimmed := strings.TrimSpace(rule); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// ValidateHomeProductsSettings 规范化并校验配置，非法时返回错误。
func ValidateHomeProductsSettings(s *HomeProductsSettings) error {
	if s == nil {
		return errors.New("settings cannot be nil")
	}
	// An old writer has no Gemini or Dual fields. Keep an explicitly disabled card
	// (which still supplies a status) distinct from a missing section.
	if s.GeminiCarpool.Status == "" && !s.GeminiCarpool.Enabled && s.GeminiCarpool.Rules == nil {
		s.GeminiCarpool = DefaultHomeProductsSettings().GeminiCarpool
	}
	if s.DualCarpool.Status == "" && !s.DualCarpool.Enabled && s.DualCarpool.Rules == nil {
		s.DualCarpool = DefaultHomeProductsSettings().DualCarpool
	}
	if err := s.Copy.normalize(homePageCopyKeys); err != nil {
		return err
	}
	for _, card := range []HomeProductCopy{s.GeminiCarpool.Copy, s.GPTCarpool.Copy, s.DualCarpool.Copy, s.ClaudeWeekly.Copy} {
		if err := card.normalize(homeCardCopyKeys); err != nil {
			return err
		}
	}
	s.Contact = strings.TrimSpace(s.Contact)
	if utf8.RuneCountInString(s.Contact) > homeProductContactMax {
		return fmt.Errorf("contact must be at most %d characters", homeProductContactMax)
	}

	s.GeminiCarpool.Rules = normalizeHomeProductRules(s.GeminiCarpool.Rules)
	s.GPTCarpool.Rules = normalizeHomeProductRules(s.GPTCarpool.Rules)
	s.DualCarpool.Rules = normalizeHomeProductRules(s.DualCarpool.Rules)
	s.ClaudeWeekly.Rules = normalizeHomeProductRules(s.ClaudeWeekly.Rules)
	for _, doc := range []*string{&s.GeminiCarpool.RulesMarkdown, &s.GPTCarpool.RulesMarkdown, &s.DualCarpool.RulesMarkdown, &s.ClaudeWeekly.RulesMarkdown} {
		if utf8.RuneCountInString(*doc) > homeProductDocumentMaxRunes {
			return fmt.Errorf("rules_markdown must be at most %d characters per product", homeProductDocumentMaxRunes)
		}
		// Keep Markdown indentation and hard line breaks intact.
		if strings.TrimSpace(*doc) == "" {
			*doc = ""
		}
	}
	for _, rules := range [][]string{s.GeminiCarpool.Rules, s.GPTCarpool.Rules, s.DualCarpool.Rules, s.ClaudeWeekly.Rules} {
		if len(rules) > homeProductRulesMax {
			return fmt.Errorf("at most %d rules per product", homeProductRulesMax)
		}
		for _, rule := range rules {
			if utf8.RuneCountInString(rule) > homeProductRuleMaxRunes {
				return fmt.Errorf("each rule must be at most %d characters", homeProductRuleMaxRunes)
			}
		}
	}

	for _, status := range []string{s.GeminiCarpool.Status, s.GPTCarpool.Status, s.DualCarpool.Status, s.ClaudeWeekly.Status} {
		if _, ok := homeProductStatuses[status]; !ok {
			return fmt.Errorf("invalid product status %q", status)
		}
	}
	if s.ClaudeWeekly.PlanID < 0 {
		return errors.New("claude weekly plan id cannot be negative")
	}
	return nil
}

// GetHomeProductsSettings 读取首页车次展示配置。缺失/空/解析失败 → 默认配置。
func (s *SettingService) GetHomeProductsSettings(ctx context.Context) (*HomeProductsSettings, error) {
	value, err := s.settingRepo.GetValue(ctx, SettingKeyHomeProductsSettings)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return DefaultHomeProductsSettings(), nil
		}
		return nil, fmt.Errorf("get home products settings: %w", err)
	}
	if strings.TrimSpace(value) == "" {
		return DefaultHomeProductsSettings(), nil
	}

	settings := DefaultHomeProductsSettings()
	if err := json.Unmarshal([]byte(value), settings); err != nil {
		slog.Warn("failed to unmarshal home products settings, falling back to defaults",
			"error", err, "key", SettingKeyHomeProductsSettings)
		return DefaultHomeProductsSettings(), nil
	}
	if err := ValidateHomeProductsSettings(settings); err != nil {
		slog.Warn("stored home products settings are invalid, falling back to defaults",
			"error", err, "key", SettingKeyHomeProductsSettings)
		return DefaultHomeProductsSettings(), nil
	}
	return settings, nil
}

// SetHomeProductsSettings 校验并保存首页车次展示配置。
func (s *SettingService) SetHomeProductsSettings(ctx context.Context, settings *HomeProductsSettings) error {
	if err := ValidateHomeProductsSettings(settings); err != nil {
		return err
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal home products settings: %w", err)
	}
	return s.settingRepo.Set(ctx, SettingKeyHomeProductsSettings, string(data))
}

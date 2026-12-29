package handler

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/web"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// HomeProductsHandler 首页车次卡片（公开、无需认证）。
// 价格与额度全部读取真实套餐，展示配置只决定是否显示、状态与规则文案。
type HomeProductsHandler struct {
	settingService       *service.SettingService
	carpoolService       *service.CarpoolService
	paymentConfigService *service.PaymentConfigService
}

func NewHomeProductsHandler(settingService *service.SettingService, carpoolService *service.CarpoolService, paymentConfigService *service.PaymentConfigService) *HomeProductsHandler {
	return &HomeProductsHandler{settingService: settingService, carpoolService: carpoolService, paymentConfigService: paymentConfigService}
}

// carpoolPlanSeats 套餐编码 → 座位数，未知编码返回 0（前端改用套餐名展示）。
var carpoolPlanSeats = map[string]int{
	"two_seat":   2,
	"three_seat": 3,
	"four_seat":  4,
}

type homeCarpoolTier struct {
	Code               string          `json:"code"`
	Name               string          `json:"name"`
	Seats              int             `json:"seats"`
	PriceCNY           decimal.Decimal `json:"price_cny"`
	WeeklyQuotaUSD     decimal.Decimal `json:"weekly_quota_usd"`
	DurationDays       int             `json:"duration_days"`
	CycleDays          int             `json:"cycle_days"`
	BoostRatio         decimal.Decimal `json:"boost_ratio"`
	BoostCount         int             `json:"boost_count"`
	DefaultConcurrency int             `json:"default_concurrency"`
}

type homeGPTCarpool struct {
	service.HomeProductGPTCarpool
	Tiers []homeCarpoolTier `json:"tiers"`
}

// homeClaudeWeekly 价格/额度为 nil 表示未关联有效套餐，前端显示「待定」。
type homeClaudeWeekly struct {
	service.HomeProductClaudeWeekly
	PlanName       string   `json:"plan_name"`
	PriceCNY       *float64 `json:"price_cny"`
	OriginalPrice  *float64 `json:"original_price"`
	QuotaUSD       *string  `json:"quota_usd"`
	RateMultiplier *float64 `json:"rate_multiplier"`
	DurationDays   int      `json:"duration_days"`
}

type homeInviteBoost struct {
	FreeTrialQuotaUSD *decimal.Decimal `json:"free_trial_quota_usd,omitempty"`
	CardCount         int              `json:"card_count"`
	TrialTotalUSD     decimal.Decimal  `json:"trial_total_usd"`
	MonthlyMinUSD     decimal.Decimal  `json:"monthly_min_usd"`
	MonthlyMaxUSD     decimal.Decimal  `json:"monthly_max_usd"`
}

type homeProductsResponse struct {
	GPTResetCounts *domain.CarpoolMonthlyResetCounts `json:"gpt_reset_counts,omitempty"`
	Copy           service.HomeProductCopy           `json:"copy,omitempty"`
	InviteBoost    *homeInviteBoost                  `json:"invite_boost,omitempty"`
	GeminiCarpool  homeGPTCarpool                    `json:"gemini_carpool"`
	GPTCarpool     homeGPTCarpool                    `json:"gpt_carpool"`
	DualCarpool    homeGPTCarpool                    `json:"dual_carpool"`
	ClaudeWeekly   homeClaudeWeekly                  `json:"claude_weekly"`
	Contact        string                            `json:"contact"`
	HideContact    bool                              `json:"hide_contact"`
}

// GetHomeProducts 返回首页车次卡片数据。
// GET /api/v1/home/products
func (h *HomeProductsHandler) GetHomeProducts(c *gin.Context) {
	ctx := c.Request.Context()
	includeRules := c.Query("include_rules") == "true"
	products, err := h.homeProducts(ctx, includeRules)
	if response.ErrorFrom(c, err) {
		return
	}
	if !includeRules && products.GPTCarpool.Enabled {
		counts, err := h.carpoolService.MonthlyResetCounts(domain.WithCarpoolScope(ctx, domain.CarpoolGlobalScopeID))
		if err != nil {
			slog.Warn("home products: GPT reset counts unavailable", "error", err)
		} else {
			products.GPTResetCounts = &counts
		}
	}
	response.Success(c, products)
}

func (h *HomeProductsHandler) homeProducts(ctx context.Context, includeRules bool) (homeProductsResponse, error) {
	settings, err := h.settingService.GetHomeProductsSettings(ctx)
	if err != nil {
		return homeProductsResponse{}, err
	}
	// Only the details page needs the long-form documents. Disabled cards
	// never publish their contents, even when explicitly requested.
	for _, card := range []*service.HomeProductGPTCarpool{&settings.GPTCarpool, &settings.GeminiCarpool, &settings.DualCarpool} {
		if !includeRules || !card.Enabled {
			card.RulesMarkdown = ""
		}
	}
	if !includeRules || !settings.ClaudeWeekly.Enabled {
		settings.ClaudeWeekly.RulesMarkdown = ""
	}
	plans, err := h.carpoolService.Plans(ctx)
	if err != nil {
		return homeProductsResponse{}, err
	}

	gemini, err := h.carpoolService.Plans(domain.WithCarpoolScope(ctx, domain.CarpoolGeminiScopeID))
	if err != nil {
		return homeProductsResponse{}, err
	}
	dual, err := h.carpoolService.Plans(domain.WithCarpoolScope(ctx, domain.CarpoolDualScopeID))
	if err != nil {
		return homeProductsResponse{}, err
	}
	return homeProductsResponse{
		Copy:          settings.Copy,
		InviteBoost:   h.inviteBoost(ctx, settings, plans, gemini, dual),
		GPTCarpool:    homeCarpoolCard(domain.CarpoolGlobalScopeID, settings.GPTCarpool, plans),
		GeminiCarpool: homeCarpoolCard(domain.CarpoolGeminiScopeID, settings.GeminiCarpool, gemini),
		DualCarpool:   homeCarpoolCard(domain.CarpoolDualScopeID, settings.DualCarpool, dual),
		ClaudeWeekly:  h.claudeWeekly(ctx, settings.ClaudeWeekly),
		Contact:       settings.Contact,
		HideContact:   settings.HideContact,
	}, nil
}

// SearchProducts shares the storefront's sale, quota and visibility rules.
// No contact, invitation, user or configuration data enters the page renderer.
func (h *HomeProductsHandler) SearchProducts(ctx context.Context) (web.PublicProducts, error) {
	data, err := h.homeProducts(ctx, true)
	if err != nil {
		return nil, err
	}
	products := make(web.PublicProducts)
	rules := func(hidden bool, doc string, lines []string) string {
		if hidden {
			return ""
		}
		if strings.TrimSpace(doc) != "" {
			return doc
		}
		return strings.Join(lines, "\n")
	}
	for slug, card := range map[string]homeGPTCarpool{"gpt-carpool": data.GPTCarpool, "gemini-carpool": data.GeminiCarpool, "dual-carpool": data.DualCarpool} {
		if !card.Enabled {
			continue
		}
		p := web.PublicProduct{Status: card.Status, Rules: rules(card.HideRules, card.RulesMarkdown, card.Rules)}
		for _, tier := range card.Tiers {
			quota := tier.WeeklyQuotaUSD.String()
			if slug == "dual-carpool" {
				quota += " × 2（两侧独立）"
			}
			p.Tiers = append(p.Tiers, web.PublicTier{Name: tier.Name, Price: tier.PriceCNY.String(), Quota: quota, Days: tier.DurationDays, Cycle: tier.CycleDays, Concurrency: tier.DefaultConcurrency})
		}
		products["/plans/"+slug] = p
	}
	card := data.ClaudeWeekly
	if card.Enabled {
		p := web.PublicProduct{Status: card.Status, Rules: rules(card.HideRules, card.RulesMarkdown, card.Rules)}
		if card.PriceCNY != nil && card.QuotaUSD != nil {
			if quota, err := decimal.NewFromString(*card.QuotaUSD); err == nil {
				p.Tiers = []web.PublicTier{{Name: card.PlanName, Price: strconv.FormatFloat(*card.PriceCNY, 'f', -1, 64), Quota: quota.String(), Days: card.DurationDays}}
			}
		}
		products["/plans/claude-weekly"] = p
	}
	return products, nil
}

// 首页按当前在售、试运营月卡估算单次邀请奖励。已开通的拼车月卡仍按会员快照结算。
func (h *HomeProductsHandler) inviteBoost(ctx context.Context, settings *service.HomeProductsSettings, gpt, gemini, dual []domain.CarpoolPlan) *homeInviteBoost {
	campaign, err := h.settingService.GetInviteBoostSettings(ctx)
	if err != nil {
		slog.Warn("home products: invite boost settings unavailable", "error", err)
		return nil
	}
	if !campaign.Enabled {
		return nil
	}

	minimum := decimal.NewFromFloat(campaign.MinAmountUSD)
	maximum := minimum
	include := func(card service.HomeProductGPTCarpool, plans []domain.CarpoolPlan) {
		if !card.Enabled || (card.Status != service.HomeProductStatusAvailable && card.Status != service.HomeProductStatusPilot) {
			return
		}
		for _, plan := range plans {
			if !plan.Enabled || plan.DurationDays < 28 || plan.DurationDays > 31 {
				continue
			}
			maximum = decimal.Max(maximum, plan.Snapshot().BoostAmountUSD)
		}
	}
	include(settings.GPTCarpool, gpt)
	include(settings.GeminiCarpool, gemini)
	include(settings.DualCarpool, dual)

	count := decimal.NewFromInt(int64(campaign.CardCount))
	reward := &homeInviteBoost{
		CardCount:     campaign.CardCount,
		TrialTotalUSD: decimal.NewFromFloat(campaign.TrialAmountUSD).Mul(count),
		MonthlyMinUSD: minimum.Mul(count),
		MonthlyMaxUSD: maximum.Mul(count),
	}
	if quota, err := h.settingService.GetPublicFreeTrialQuota(ctx); err != nil {
		slog.Warn("home products: free trial quota unavailable", "error", err)
	} else if quota > 0 {
		amount := decimal.NewFromFloat(quota)
		reward.FreeTrialQuotaUSD = &amount
	}
	return reward
}

func homeCarpoolCard(scopeID int64, cfg service.HomeProductGPTCarpool, plans []domain.CarpoolPlan) homeGPTCarpool {
	tiers := make([]homeCarpoolTier, 0, len(plans))
	for _, plan := range plans {
		if !plan.Enabled {
			continue
		}
		defaultConcurrency := plan.DefaultConcurrency
		if defaultConcurrency <= 0 {
			defaultConcurrency = domain.DefaultCarpoolConcurrency(scopeID, plan.Code)
		}
		tiers = append(tiers, homeCarpoolTier{
			Code:               plan.Code,
			Name:               plan.Name,
			Seats:              carpoolPlanSeats[plan.Code],
			PriceCNY:           plan.ListPriceCNY,
			WeeklyQuotaUSD:     plan.WeeklyQuotaUSD,
			DurationDays:       plan.DurationDays,
			CycleDays:          plan.CycleDays,
			BoostRatio:         plan.BoostRatio,
			BoostCount:         plan.BoostCount,
			DefaultConcurrency: defaultConcurrency,
		})
	}

	return homeGPTCarpool{HomeProductGPTCarpool: cfg, Tiers: tiers}
}

// claudeWeekly 读取关联的 Claude 周卡套餐；套餐缺失或不是 term 周卡时只返回展示配置。
func (h *HomeProductsHandler) claudeWeekly(ctx context.Context, cfg service.HomeProductClaudeWeekly) homeClaudeWeekly {
	out := homeClaudeWeekly{HomeProductClaudeWeekly: cfg}
	if cfg.PlanID <= 0 || h.paymentConfigService == nil {
		return out
	}
	plan, err := h.paymentConfigService.GetPlan(ctx, cfg.PlanID)
	if err != nil {
		slog.Warn("home products: claude weekly plan unavailable", "plan_id", cfg.PlanID, "error", err)
		return out
	}
	info := h.paymentConfigService.GetGroupInfoMap(ctx, []*dbent.SubscriptionPlan{plan})[plan.GroupID]
	if info.QuotaMode != domain.SubscriptionQuotaModeTerm {
		slog.Warn("home products: claude weekly plan is not a term plan", "plan_id", cfg.PlanID)
		return out
	}
	price := plan.Price
	rate := info.RateMultiplier
	out.PlanName = plan.Name
	out.PriceCNY = &price
	out.OriginalPrice = plan.OriginalPrice
	out.QuotaUSD = service.PlanDefaultQuotaUSD(plan)
	out.RateMultiplier = &rate
	out.DurationDays = plan.ValidityDays
	return out
}

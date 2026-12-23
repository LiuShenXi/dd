package domain

import "time"

// CarpoolShopItem exposes prices from the actual plan, never from the shop URL.
type CarpoolShopItem struct {
	BlockedReason  string `json:"blocked_reason,omitempty"`
	ScopeID        int64  `json:"scope_id"`
	PlanID         int64  `json:"plan_id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	PriceCNY       string `json:"price_cny"`
	WeeklyQuotaUSD string `json:"weekly_quota_usd"`
	DurationDays   int    `json:"duration_days"`
	BoostCount     int    `json:"boost_count"`
	BuyURL         string `json:"buy_url"`
}

type CarpoolShopListing struct {
	CarpoolShopItem
	CarpoolShopGroups
}

type CarpoolShopGroups struct {
	GroupID       int64 `json:"group_id"`
	GeminiGroupID int64 `json:"gemini_group_id"`
}

type CarpoolVoucherDigest struct {
	Hash string
	Hint string
}

type CarpoolVoucherRecord struct {
	ID        int64      `json:"id"`
	PlanID    int64      `json:"plan_id"`
	ScopeID   int64      `json:"scope_id"`
	PlanName  string     `json:"plan_name"`
	CodeHint  string     `json:"code_hint"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	UsedBy    *int64     `json:"used_by"`
	UsedAt    *time.Time `json:"used_at"`
}

type CarpoolVoucherResult struct {
	ScopeID   int64     `json:"scope_id"`
	PlanID    int64     `json:"plan_id"`
	TermID    int64     `json:"term_id"`
	PlanName  string    `json:"plan_name"`
	StartsAt  time.Time `json:"starts_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Renewed   bool      `json:"renewed"`
}

// CarpoolRedemption is the original receipt, even if the term was later changed.
type CarpoolRedemption struct {
	CarpoolVoucherResult
	CodeHint string    `json:"code_hint"`
	UsedAt   time.Time `json:"used_at"`
}

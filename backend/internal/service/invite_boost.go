package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const SettingKeyInviteBoost = "invite_boost"

var ErrInviteBoostUnavailable = infraerrors.Conflict("INVITE_BOOST_UNAVAILABLE", "This card is unavailable or has expired")

type InviteBoostSettings struct {
	Enabled      bool    `json:"enabled"`
	CardCount    int     `json:"card_count"`
	MinAmountUSD float64 `json:"min_amount_usd"`
}

func (c InviteBoostSettings) valid() bool {
	return c.CardCount >= 2 && c.CardCount <= 100 && c.MinAmountUSD >= 50 && c.MinAmountUSD <= 1_000_000 &&
		math.Round(c.MinAmountUSD*100)/100 == c.MinAmountUSD
}

func parseInviteBoostSettings(raw string) InviteBoostSettings {
	var c InviteBoostSettings
	if raw == "" || json.Unmarshal([]byte(raw), &c) != nil || !c.valid() {
		return InviteBoostSettings{CardCount: 2, MinAmountUSD: 50}
	}
	return c
}

func (s *SettingService) GetInviteBoostSettings(ctx context.Context) (InviteBoostSettings, error) {
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyInviteBoost)
	if err != nil && !errors.Is(err, ErrSettingNotFound) {
		return InviteBoostSettings{}, err
	}
	return parseInviteBoostSettings(raw), nil
}

func (s *SettingService) SetInviteBoostSettings(ctx context.Context, c InviteBoostSettings) error {
	if !c.valid() {
		return infraerrors.BadRequest("INVALID_INVITE_BOOST_SETTINGS", "Enter 2 to 100 cards and 50 to 1000000 USD per card with at most two decimal places")
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := s.settingRepo.Set(ctx, SettingKeyInviteBoost, string(data)); err != nil {
		return err
	}
	if s.onUpdate != nil {
		s.onUpdate()
	}
	return nil
}

type InviteBoostCard struct {
	ID           int64      `json:"id"`
	AmountUSD    float64    `json:"amount_usd"`
	RemainingUSD float64    `json:"remaining_usd"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	ClaimedAt    *time.Time `json:"claimed_at"`
	Status       string     `json:"status"`
	GroupName    string     `json:"group_name"`
	GroupID      int64      `json:"-"`
}

type InviteBoostDetail struct {
	InviteBoostSettings
	Cards []InviteBoostCard `json:"cards"`
}

type InviteBoostRepository interface {
	ListInviteBoosts(ctx context.Context, userID int64) ([]InviteBoostCard, error)
	ClaimInviteBoost(ctx context.Context, userID, cardID int64) (*InviteBoostCard, error)
}

func (s *AffiliateService) GetInviteBoosts(ctx context.Context, userID int64) (*InviteBoostDetail, error) {
	settings, err := s.settingService.GetInviteBoostSettings(ctx)
	if err != nil {
		return nil, err
	}
	cards, err := s.repo.ListInviteBoosts(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &InviteBoostDetail{InviteBoostSettings: settings, Cards: cards}, nil
}

// Disabling the campaign only stops new grants. Cards already issued keep
// their original amount and expiry, including on an idempotent claim retry.
func (s *AffiliateService) ClaimInviteBoost(ctx context.Context, userID, cardID int64) (*InviteBoostCard, error) {
	card, err := s.repo.ClaimInviteBoost(ctx, userID, cardID)
	if err != nil {
		return nil, err
	}
	if s.subscriptionService != nil && card.GroupID > 0 {
		if err := s.subscriptionService.invalidateSubscriptionCaches(userID, card.GroupID); err != nil {
			slog.Warn("invalidate invite boost subscription cache", "user_id", userID, "error", err)
		}
	}
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, userID)
	}
	return card, nil
}

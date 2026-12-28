package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// FreeTrialWeekCard applies to future claims only. A claim snapshots the quota
// on its subscription, leaving other members of the group unaffected.
type FreeTrialWeekCard struct {
	Enabled      bool    `json:"enabled"`
	GroupID      int64   `json:"group_id"`
	QuotaUSD     float64 `json:"quota_usd"`
	ValidityDays int     `json:"validity_days"`
}

func (c *FreeTrialWeekCard) validate() error {
	if c == nil || c.GroupID < 0 || (c.Enabled && c.GroupID == 0) {
		return infraerrors.BadRequest("FREE_TRIAL_INVALID_GROUP", "Select an OpenAI subscription group")
	}
	if c.QuotaUSD < 0.01 || c.QuotaUSD > 1_000_000 || math.Round(c.QuotaUSD*100)/100 != c.QuotaUSD {
		return infraerrors.BadRequest("FREE_TRIAL_INVALID_QUOTA", "Enter a quota from 0.01 to 1000000 USD with at most two decimal places")
	}
	if c.ValidityDays < 1 || c.ValidityDays > MaxValidityDays {
		return infraerrors.BadRequest("FREE_TRIAL_INVALID_DAYS", fmt.Sprintf("Validity must be between 1 and %d days", MaxValidityDays))
	}
	return nil
}

// ValidGroup is checked again at claim time because an administrator may have
// changed the group's limits or disabled the group after saving the offer.
func (c FreeTrialWeekCard) ValidGroup(g *Group) bool {
	return g != nil && c.GroupID > 0 && g.ID == c.GroupID &&
		g.IsActive() && g.Platform == PlatformOpenAI && g.IsSubscriptionType() &&
		g.EffectiveSubscriptionQuotaMode() == domain.SubscriptionQuotaModeWindows &&
		(!g.HasDailyLimit() || *g.DailyLimitUSD >= c.QuotaUSD) &&
		(!g.HasWeeklyLimit() || *g.WeeklyLimitUSD >= c.QuotaUSD) &&
		(!g.HasMonthlyLimit() || *g.MonthlyLimitUSD >= c.QuotaUSD)
}

func parseFreeTrialSettings(raw string) *FreeTrialWeekCard {
	var card FreeTrialWeekCard
	if raw == "" || json.Unmarshal([]byte(raw), &card) != nil || card.validate() != nil {
		return &FreeTrialWeekCard{QuotaUSD: 5, ValidityDays: 28}
	}
	return &card
}

func (s *SettingService) GetFreeTrialSettings(ctx context.Context) (*FreeTrialWeekCard, error) {
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyFreeTrialWeekCard)
	if errors.Is(err, ErrSettingNotFound) {
		return parseFreeTrialSettings(""), nil
	}
	if err != nil {
		return nil, err
	}
	return parseFreeTrialSettings(raw), nil
}

// GetPublicFreeTrialQuota returns zero when the offer is unavailable.
// Account eligibility is checked separately during redemption.
func (s *SettingService) GetPublicFreeTrialQuota(ctx context.Context) (float64, error) {
	if s.defaultSubGroupReader == nil || (s.cfg != nil && s.cfg.RunMode == config.RunModeSimple) {
		return 0, nil
	}
	card, err := s.GetFreeTrialSettings(ctx)
	if err != nil || !card.Enabled {
		return 0, err
	}

	// The public homepage doesn't need to count the group's accounts.
	getGroup := s.defaultSubGroupReader.GetByID
	if reader, ok := s.defaultSubGroupReader.(interface {
		GetByIDLite(context.Context, int64) (*Group, error)
	}); ok {
		getGroup = reader.GetByIDLite
	}
	group, err := getGroup(ctx, card.GroupID)
	if errors.Is(err, ErrGroupNotFound) {
		return 0, nil
	}
	if err != nil || !card.ValidGroup(group) {
		return 0, err
	}
	return card.QuotaUSD, nil
}

func (s *SettingService) SetFreeTrialSettings(ctx context.Context, card *FreeTrialWeekCard) error {
	if err := card.validate(); err != nil {
		return err
	}
	// Always allow the offer to be disabled if its group was removed.
	if card.Enabled {
		if s.defaultSubGroupReader == nil {
			return errors.New("free trial group reader is unavailable")
		}
		group, err := s.defaultSubGroupReader.GetByID(ctx, card.GroupID)
		if err != nil && !errors.Is(err, ErrGroupNotFound) {
			return err
		}
		if err != nil || !card.ValidGroup(group) {
			return infraerrors.BadRequest("FREE_TRIAL_INVALID_GROUP", "Select an active OpenAI window subscription group with limits at least as high as the trial quota")
		}
	}
	data, err := json.Marshal(card)
	if err != nil {
		return err
	}
	return s.settingRepo.Set(ctx, SettingKeyFreeTrialWeekCard, string(data))
}

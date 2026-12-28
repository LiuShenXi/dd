package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/carpoolterm"
	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/ent/schema/mixins"
	"github.com/Wei-Shaw/sub2api/ent/setting"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/ent/usersubscription"
	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

var (
	ErrFreeTrialDisabled   = infraerrors.NotFound("FREE_TRIAL_DISABLED", "free trial is unavailable")
	ErrFreeTrialIneligible = infraerrors.Forbidden("FREE_TRIAL_INELIGIBLE", "account is not eligible for the free trial")
	ErrFreeTrialClaimed    = infraerrors.Conflict("FREE_TRIAL_ALREADY_CLAIMED", "free trial has already been claimed")
	ErrFreeTrialInvalid    = infraerrors.Conflict("FREE_TRIAL_MISCONFIGURED", "free trial group is unavailable")
	ErrFreeTrialChanged    = infraerrors.Conflict("FREE_TRIAL_CHANGED", "the offer has changed, please review it again")
)

// The confirmation is an optimistic check. The grant always uses the locked settings.
type FreeTrialExpectation struct {
	AmountUSD    float64 `json:"amount_usd" binding:"required,gt=0"`
	ValidityDays int     `json:"validity_days" binding:"required,gt=0"`
	GroupID      int64   `json:"group_id" binding:"required,gt=0"`
}

type FreeTrialOffer struct {
	FreeTrialExpectation
	Enabled   bool   `json:"enabled"`
	Eligible  bool   `json:"eligible"`
	Claimed   bool   `json:"claimed"`
	GroupName string `json:"group_name,omitempty"`
}

type FreeTrialClaimResult struct {
	FreeTrialOffer
	SubscriptionID int64     `json:"subscription_id"`
	ExpiresAt      time.Time `json:"expires_at"`
}

func (s *RedeemService) supportsFreeTrial() bool {
	return s.settingService != nil && s.entClient != nil &&
		(s.settingService.cfg == nil || s.settingService.cfg.RunMode != config.RunModeSimple)
}

func (s *RedeemService) GetFreeTrialOffer(ctx context.Context, userID int64) (*FreeTrialOffer, error) {
	if !s.supportsFreeTrial() {
		return &FreeTrialOffer{}, nil
	}
	card, err := s.settingService.GetFreeTrialSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !card.Enabled {
		return &FreeTrialOffer{}, nil
	}
	offer, err := card.offer(ctx, s.entClient, userID, false)
	switch {
	case errors.Is(err, ErrFreeTrialInvalid), errors.Is(err, ErrFreeTrialIneligible):
		return &FreeTrialOffer{}, nil
	case errors.Is(err, ErrFreeTrialClaimed):
		return &FreeTrialOffer{Claimed: true}, nil
	}
	return offer, err
}

// Lock the user before querying history. Under READ COMMITTED, a second
// claimant sees the previous grant even if both requests arrived together.
func (card FreeTrialWeekCard) offer(ctx context.Context, client *dbent.Client, userID int64, lock bool) (*FreeTrialOffer, error) {
	account := client.User.Query().Where(user.IDEQ(userID), user.DeletedAtIsNil(), user.RoleEQ(RoleUser), user.StatusEQ(StatusActive))
	if lock {
		account.ForUpdate()
	}
	if _, err := account.OnlyID(ctx); dbent.IsNotFound(err) {
		return nil, ErrFreeTrialIneligible
	} else if err != nil {
		return nil, err
	}

	// History includes revoked subscriptions, all quota modes and all carpool scopes.
	history, err := client.UserSubscription.Query().Where(usersubscription.UserIDEQ(userID)).
		Select(usersubscription.FieldTrialQuotaUsd).All(mixins.SkipSoftDelete(ctx))
	if err != nil {
		return nil, err
	}
	for _, past := range history {
		if past.TrialQuotaUsd != nil {
			return nil, ErrFreeTrialClaimed
		}
	}
	if len(history) != 0 {
		return nil, ErrFreeTrialIneligible
	}
	carpool, err := client.CarpoolTerm.Query().Where(carpoolterm.UserIDEQ(userID)).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if carpool {
		return nil, ErrFreeTrialIneligible
	}

	groups := client.Group.Query().Where(group.IDEQ(card.GroupID), group.DeletedAtIsNil())
	if lock {
		groups.ForShare()
	}
	g, err := groups.Select(group.FieldID, group.FieldName, group.FieldStatus, group.FieldPlatform,
		group.FieldSubscriptionType, group.FieldSubscriptionQuotaMode, group.FieldDailyLimitUsd, group.FieldWeeklyLimitUsd, group.FieldMonthlyLimitUsd).Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, ErrFreeTrialInvalid
	}
	if err != nil {
		return nil, err
	}
	if !card.ValidGroup(&Group{ID: g.ID, Status: g.Status, Platform: g.Platform, SubscriptionType: g.SubscriptionType,
		SubscriptionQuotaMode: g.SubscriptionQuotaMode, DailyLimitUSD: g.DailyLimitUsd, WeeklyLimitUSD: g.WeeklyLimitUsd, MonthlyLimitUSD: g.MonthlyLimitUsd}) {
		return nil, ErrFreeTrialInvalid
	}
	return &FreeTrialOffer{
		FreeTrialExpectation: FreeTrialExpectation{AmountUSD: card.QuotaUSD, ValidityDays: card.ValidityDays, GroupID: g.ID},
		Enabled:              true, Eligible: true, GroupName: g.Name,
	}, nil
}

func (s *RedeemService) ClaimFreeTrial(ctx context.Context, userID int64, expected FreeTrialExpectation) (*FreeTrialClaimResult, error) {
	if !s.supportsFreeTrial() {
		return nil, ErrFreeTrialDisabled
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	row, err := tx.Setting.Query().Where(setting.KeyEQ(SettingKeyFreeTrialWeekCard)).ForShare().Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, ErrFreeTrialDisabled
	}
	if err != nil {
		return nil, err
	}
	card := parseFreeTrialSettings(row.Value)
	if !card.Enabled {
		return nil, ErrFreeTrialDisabled
	}
	offer, err := card.offer(ctx, tx.Client(), userID, true)
	if err != nil {
		return nil, err
	}
	if expected != offer.FreeTrialExpectation {
		return nil, ErrFreeTrialChanged
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	expires := now.Add(time.Duration(card.ValidityDays) * subscriptionDayDuration)
	const note = "GPT 体验卡"
	// Create only. Never extend a paid subscription or modify the group's limits.
	sub, err := tx.UserSubscription.Create().SetUserID(userID).SetGroupID(card.GroupID).
		SetStartsAt(now).SetExpiresAt(expires).SetAssignedAt(now).SetStatus(SubscriptionStatusActive).
		SetDailyWindowStart(timezone.StartOfDay(now)).SetWeeklyWindowStart(now).SetMonthlyWindowStart(now).
		SetTrialQuotaUsd(card.QuotaUSD).SetNotes(note).Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create trial subscription: %w", err)
	}
	code, err := GenerateRedeemCode()
	if err != nil {
		return nil, err
	}
	err = tx.RedeemCode.Create().SetCode(code).SetType(RedeemTypeSubscription).SetValue(card.QuotaUSD).
		SetGroupID(card.GroupID).SetValidityDays(card.ValidityDays).SetNotes(note).
		SetUsedBy(userID).SetUsedAt(now).SetStatus(StatusUsed).Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("record trial redemption: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if s.subscriptionService != nil {
		if err := s.subscriptionService.invalidateSubscriptionCaches(userID, card.GroupID); err != nil {
			slog.Warn("invalidate trial subscription caches", "user_id", userID, "error", err)
		}
	}
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, userID)
	}
	offer.Eligible, offer.Claimed = false, true
	return &FreeTrialClaimResult{FreeTrialOffer: *offer, SubscriptionID: sub.ID, ExpiresAt: expires}, nil
}

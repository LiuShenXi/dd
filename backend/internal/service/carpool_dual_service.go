package service

import (
	"context"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type CarpoolDualPreviewInput struct {
	PlanID              int64      `json:"plan_id"`
	RenewFromDualTermID int64      `json:"renew_from_dual_term_id"`
	StartsAt            *time.Time `json:"starts_at"`
}

type CarpoolDualOpenInput struct {
	PlanID        int64                       `json:"plan_id"`
	GPTGroupID    int64                       `json:"gpt_group_id"`
	GeminiGroupID int64                       `json:"gemini_group_id"`
	StartsAt      *time.Time                  `json:"starts_at"`
	Notes         *string                     `json:"notes"`
	Payment       *domain.CarpoolPaymentInput `json:"payment"`
}

type CarpoolDualRenewInput struct {
	PlanID  int64                       `json:"plan_id"`
	Notes   *string                     `json:"notes"`
	Payment *domain.CarpoolPaymentInput `json:"payment"`
}

func (s *CarpoolService) PreviewDual(ctx context.Context, userID int64, input CarpoolDualPreviewInput) (*domain.CarpoolDualTermPreview, error) {
	if userID <= 0 || input.PlanID < 0 || input.RenewFromDualTermID < 0 {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_PREVIEW_INVALID", "invalid dual preview request")
	}
	dualCtx := domain.WithCarpoolScope(ctx, domain.CarpoolDualScopeID)
	now, err := s.repo.DatabaseNow(dualCtx)
	if err != nil {
		return nil, err
	}
	planID := input.PlanID
	start := now
	if input.RenewFromDualTermID > 0 {
		prev, getErr := s.repo.GetDualTerm(dualCtx, input.RenewFromDualTermID)
		if getErr != nil {
			return nil, getErr
		}
		if prev.UserID != userID {
			return nil, ErrCarpoolInvalidRelationship
		}
		if prev.Status == domain.CarpoolTermTerminated {
			return nil, ErrCarpoolUnavailable
		}
		start = prev.ExpiresAt
		if planID == 0 {
			plans, listErr := s.repo.ListPlans(dualCtx, false)
			if listErr != nil {
				return nil, listErr
			}
			for _, plan := range plans {
				if plan.Code == prev.PlanSnapshot.Code {
					planID = plan.ID
					break
				}
			}
			if planID == 0 {
				return nil, ErrCarpoolUnavailable
			}
		}
	} else {
		if planID <= 0 {
			return nil, infraerrors.BadRequest("CARPOOL_DUAL_PLAN_REQUIRED", "plan_id is required for dual opening preview")
		}
		if input.StartsAt != nil {
			start = input.StartsAt.UTC()
		}
	}

	plan, err := s.repo.GetPreviewPlan(dualCtx, userID, planID)
	if err != nil {
		return nil, err
	}
	defaultConcurrency := plan.DefaultConcurrency
	if defaultConcurrency <= 0 {
		defaultConcurrency = domain.DefaultCarpoolConcurrency(domain.CarpoolDualScopeID, plan.Code)
	}
	snapshot := plan.Snapshot()
	snapshot.DefaultConcurrency = defaultConcurrency

	sidePreview, err := buildCarpoolPreview(now, start, snapshot, "new", nil)
	if err != nil {
		return nil, err
	}
	return &domain.CarpoolDualTermPreview{
		CalculatedAt:       now,
		Plan:               snapshot,
		StartsAt:           sidePreview.StartsAt,
		ExpiresAt:          sidePreview.ExpiresAt,
		DefaultConcurrency: defaultConcurrency,
		GPTPreview:         *sidePreview,
		GeminiPreview:      *sidePreview,
	}, nil
}

func (s *CarpoolService) OpenDual(ctx context.Context, userID, actorID int64, input CarpoolDualOpenInput, key string) (*domain.CarpoolDualAdminTerm, error) {
	if userID <= 0 || actorID <= 0 || strings.TrimSpace(key) == "" {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_OPEN_INVALID", "invalid dual opening request")
	}
	if input.PlanID <= 0 || input.GPTGroupID <= 0 || input.GeminiGroupID <= 0 {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_OPEN_INVALID", "plan_id, gpt_group_id and gemini_group_id are required")
	}
	fp, err := carpoolFingerprint("dual:open_dual_term", actorID, userID, input)
	if err != nil {
		return nil, err
	}
	term, err := s.repo.CreateDualTerm(ctx, domain.CreateCarpoolDualTermParams{
		UserID:        userID,
		PlanID:        input.PlanID,
		GPTGroupID:    input.GPTGroupID,
		GeminiGroupID: input.GeminiGroupID,
		ActorID:       actorID,
		StartsAt:      input.StartsAt,
		Notes:         input.Notes,
		Payment:       input.Payment,
		Operation: domain.CarpoolOperation{
			Kind:        "open_dual_term",
			ActorID:     actorID,
			Key:         key,
			Fingerprint: fp,
		},
	})
	if err != nil {
		return nil, err
	}
	if err = s.refreshMembershipAuth(ctx, term.UserID); err != nil {
		return nil, err
	}
	return term, nil
}

func (s *CarpoolService) RenewDual(ctx context.Context, dualTermID, actorID int64, input CarpoolDualRenewInput, key string) (*domain.CarpoolDualAdminTerm, error) {
	if dualTermID <= 0 || actorID <= 0 || strings.TrimSpace(key) == "" || input.PlanID < 0 {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_RENEW_INVALID", "invalid dual renewal request")
	}
	fp, err := carpoolFingerprint("dual:renew_dual_term", actorID, dualTermID, input)
	if err != nil {
		return nil, err
	}
	term, err := s.repo.CreateDualTerm(ctx, domain.CreateCarpoolDualTermParams{
		PlanID:          input.PlanID,
		ActorID:         actorID,
		RenewFromDualID: dualTermID,
		Notes:           input.Notes,
		Payment:         input.Payment,
		Operation: domain.CarpoolOperation{
			Kind:        "renew_dual_term",
			ActorID:     actorID,
			Key:         key,
			Fingerprint: fp,
		},
	})
	if err != nil {
		return nil, err
	}
	if err = s.refreshMembershipAuth(ctx, term.UserID); err != nil {
		return nil, err
	}
	return term, nil
}

func (s *CarpoolService) TerminateDual(ctx context.Context, dualTermID, actorID int64, input CarpoolTerminateInput, key string) (*domain.CarpoolDualAdminTerm, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if dualTermID <= 0 || actorID <= 0 || strings.TrimSpace(key) == "" || input.Reason == "" {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_TERMINATE_INVALID", "termination reason and idempotency key are required")
	}
	fp, err := carpoolFingerprint("dual:terminate_dual_term", actorID, dualTermID, input)
	if err != nil {
		return nil, err
	}
	term, err := s.repo.TerminateDualTerm(ctx, dualTermID, actorID, input.Reason, input.EffectiveAt, domain.CarpoolOperation{
		Kind:        "terminate_dual_term",
		ActorID:     actorID,
		Key:         key,
		Fingerprint: fp,
	})
	if err != nil {
		return nil, err
	}
	if err = s.refreshMembershipAuth(ctx, term.UserID); err != nil {
		return nil, err
	}
	return term, nil
}

func (s *CarpoolService) DualTerms(ctx context.Context, filters domain.CarpoolDualTermFilters) ([]domain.CarpoolDualAdminTerm, int64, error) {
	items, total, err := s.repo.ListDualTerms(ctx, filters)
	if err == nil && items == nil {
		items = make([]domain.CarpoolDualAdminTerm, 0)
	}
	return items, total, err
}

func (s *CarpoolService) DualPayments(ctx context.Context, dualTermID int64, page, pageSize int) ([]domain.CarpoolPayment, int64, error) {
	items, total, err := s.repo.ListDualPayments(ctx, dualTermID, page, pageSize)
	if err == nil && items == nil {
		items = make([]domain.CarpoolPayment, 0)
	}
	return items, total, err
}

func (s *CarpoolService) RecordDualPayment(ctx context.Context, dualTermID, actorID int64, input domain.CarpoolPaymentInput, key string) (*domain.CarpoolPayment, error) {
	if dualTermID <= 0 || actorID <= 0 || strings.TrimSpace(key) == "" {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_PAYMENT_INVALID", "invalid dual payment request")
	}
	fp, err := carpoolFingerprint("dual:payment", actorID, dualTermID, input)
	if err != nil {
		return nil, err
	}
	return s.repo.RecordDualPayment(ctx, dualTermID, actorID, input, domain.CarpoolOperation{
		Kind:        "dual_payment",
		ActorID:     actorID,
		Key:         key,
		Fingerprint: fp,
	})
}

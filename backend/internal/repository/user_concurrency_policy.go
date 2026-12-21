package repository

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type claudeConcurrencyPolicyRepository struct{ db *sql.DB }

func subscriptionQuotaCheckClaudeConcurrency(ctx context.Context, q subscriptionQuotaQuerier, userID int64, defaultLimit int) error {
	var override sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT claude_subscription_concurrency FROM users WHERE id=$1 AND deleted_at IS NULL`, userID).Scan(&override); err != nil {
		return service.ErrTermConcurrencyUnavailable.WithCause(err)
	}
	limit := defaultLimit
	if override.Valid {
		limit = int(override.Int64)
	}
	if !service.ValidClaudeSubscriptionConcurrency(limit) {
		return service.ErrTermConcurrencyNotConfigured
	}
	return nil
}

func NewClaudeConcurrencyPolicyRepository(db *sql.DB) service.ClaudeConcurrencyPolicyRepository {
	return &claudeConcurrencyPolicyRepository{db: db}
}

func (r *claudeConcurrencyPolicyRepository) WithClaudeConcurrencyLimit(ctx context.Context, userID int64, defaultLimit int, apply func(context.Context, int) error) error {
	if r == nil || r.db == nil || userID <= 0 || apply == nil {
		return service.ErrTermConcurrencyUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var override sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT claude_subscription_concurrency FROM users WHERE id=$1 AND deleted_at IS NULL AND status='active' FOR SHARE`, userID).Scan(&override)
	if err != nil {
		return service.ErrTermConcurrencyUnavailable
	}
	limit := defaultLimit
	if override.Valid {
		limit = int(override.Int64)
	}
	if !service.ValidClaudeSubscriptionConcurrency(limit) {
		return service.ErrTermConcurrencyNotConfigured
	}
	if err = apply(ctx, limit); err != nil {
		return err
	}
	return tx.Commit()
}

var _ service.CarpoolConcurrencyPolicyRepository = (*claudeConcurrencyPolicyRepository)(nil)

func (r *claudeConcurrencyPolicyRepository) WithCarpoolConcurrencyLimit(
	ctx context.Context,
	userID int64,
	platform string,
	defaultGemini int,
	defaultDual int,
	apply func(ctx context.Context, scope service.UserConcurrencyScope, limit int) error,
) error {
	if r == nil || r.db == nil || userID <= 0 || apply == nil {
		return service.ErrCarpoolConcurrencyUnavailable
	}
	if platform != service.PlatformOpenAI && platform != service.PlatformGemini {
		return apply(ctx, service.UserConcurrencyLegacy, 0)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var geminiOverride, dualOverride sql.NullInt64
	err = tx.QueryRowContext(
		ctx,
		`SELECT gemini_carpool_concurrency, dual_carpool_concurrency
		   FROM users
		  WHERE id = $1 AND deleted_at IS NULL AND status = 'active'
		    FOR SHARE`,
		userID,
	).Scan(&geminiOverride, &dualOverride)
	if err != nil {
		return service.ErrCarpoolConcurrencyUnavailable
	}

	// During the first blue-green rollout, both versions must admit into the
	// same pool until legacy leases and waiting tickets have drained. Read this
	// temporary setting under the user lock on each attempt, including promotion.
	var hasActiveDual, sharedDuringRollout bool
	err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			  FROM carpool_dual_terms dt
			  JOIN carpool_terms gt ON gt.id = dt.gpt_term_id
			  JOIN carpool_terms mt ON mt.id = dt.gemini_term_id
			 WHERE dt.user_id = $1
			   AND dt.status IN ('pending', 'active')
			   AND dt.terminated_at IS NULL
			   AND dt.starts_at <= clock_timestamp()
			   AND dt.expires_at > clock_timestamp()
			   AND gt.status <> 'terminated'
			   AND gt.terminated_at IS NULL
			   AND mt.status <> 'terminated'
			   AND mt.terminated_at IS NULL
		), EXISTS (
			SELECT 1 FROM settings WHERE key = 'carpool_dual_concurrency_mode' AND value = 'shared'
		)`,
		userID,
	).Scan(&hasActiveDual, &sharedDuringRollout)
	if err != nil {
		return service.ErrCarpoolConcurrencyUnavailable.WithCause(err)
	}

	if hasActiveDual {
		limit := defaultDual
		if dualOverride.Valid {
			limit = int(dualOverride.Int64)
		}
		if !service.ValidScopedConcurrency(limit) {
			return service.ErrCarpoolConcurrencyUnavailable
		}
		scope := service.UserConcurrencyDualGPT
		if sharedDuringRollout {
			scope = service.UserConcurrencyDualCarpool
		} else if platform == service.PlatformGemini {
			scope = service.UserConcurrencyDualGemini
		}
		if err = apply(ctx, scope, limit); err != nil {
			return err
		}
		return tx.Commit()
	}

	if platform == service.PlatformOpenAI {
		if err = apply(ctx, service.UserConcurrencyLegacy, 0); err != nil {
			return err
		}
		return tx.Commit()
	}

	limit := defaultGemini
	if geminiOverride.Valid {
		limit = int(geminiOverride.Int64)
	}
	if !service.ValidScopedConcurrency(limit) {
		return service.ErrCarpoolConcurrencyUnavailable
	}
	if err = apply(ctx, service.UserConcurrencyGeminiCarpool, limit); err != nil {
		return err
	}
	return tx.Commit()
}

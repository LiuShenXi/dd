package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const carpoolVoucherOperation = "redeem_voucher"

// Only the authenticated user and the hash come from the caller. In particular,
// neither the request scope nor a caller-selected group determines the grant.
type carpoolVoucherGrant struct {
	id, planID, groupID, geminiGroupID, actorID, scopeID int64
}

func (r *CarpoolRepository) RedeemCarpoolVoucher(ctx context.Context, userID int64, codeHash string) (*domain.CarpoolVoucherResult, error) {
	if userID <= 0 || codeHash == "" {
		return nil, service.ErrCarpoolVoucherInvalid
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var grant carpoolVoucherGrant
	var usedBy sql.NullInt64
	var invalid bool
	var receipt []byte
	err = tx.QueryRowContext(ctx, `
		SELECT v.id,v.plan_id,v.group_id,v.gemini_group_id,v.created_by,p.scope_id,
		       v.used_by,v.result,v.revoked_at IS NOT NULL OR
		          (v.expires_at IS NOT NULL AND v.expires_at <= clock_timestamp())
		FROM carpool_vouchers v JOIN carpool_plans p ON p.id=v.plan_id
		WHERE v.code_hash=$1 FOR UPDATE OF v`, codeHash).Scan(
		&grant.id, &grant.planID, &grant.groupID, &grant.geminiGroupID, &grant.actorID, &grant.scopeID,
		&usedBy, &receipt, &invalid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCarpoolVoucherInvalid
	}
	if err != nil {
		return nil, err
	}
	// Resolve a lost response before checking today's sale and expiry state.
	if usedBy.Valid {
		if usedBy.Int64 != userID {
			return nil, service.ErrCarpoolVoucherInvalid
		}
		var saved domain.CarpoolVoucherResult
		if err := json.Unmarshal(receipt, &saved); err != nil || saved.TermID <= 0 || saved.PlanID != grant.planID || saved.ScopeID != grant.scopeID {
			return nil, service.ErrCarpoolIdempotencyConflict
		}
		return &saved, nil
	}
	if invalid {
		return nil, service.ErrCarpoolVoucherInvalid
	}

	ctx = domain.WithCarpoolScope(ctx, grant.scopeID)
	result, err := grant.applyTx(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	receipt, err = json.Marshal(result)
	if err != nil {
		return nil, err
	}
	// A scope or user lock wait may have consumed the remaining validity.
	// Re-check using the actual redemption timestamp before committing anything.
	var id int64
	err = tx.QueryRowContext(ctx, `
		WITH stamp AS (SELECT clock_timestamp() AS used_at)
		UPDATE carpool_vouchers v SET used_by=$2,used_at=stamp.used_at,result=$3::jsonb
		FROM stamp WHERE v.id=$1 AND v.used_by IS NULL AND v.revoked_at IS NULL
		  AND (v.expires_at IS NULL OR v.expires_at > stamp.used_at)
		RETURNING v.id`, grant.id, userID, string(receipt)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCarpoolVoucherInvalid
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (v carpoolVoucherGrant) applyTx(ctx context.Context, tx *sql.Tx, userID int64) (*domain.CarpoolVoucherResult, error) {
	dual := v.scopeID == domain.CarpoolDualScopeID
	if !domain.ValidCarpoolPlanScope(v.scopeID) || v.groupID <= 0 || v.actorID <= 0 ||
		(dual && (v.geminiGroupID <= 0 || v.geminiGroupID == v.groupID)) || (!dual && v.geminiGroupID != 0) {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	note := fmt.Sprintf("carpool voucher #%d", v.id)
	op := domain.CarpoolOperation{
		Kind: carpoolVoucherOperation, ActorID: v.actorID, Key: note,
		Fingerprint: operationKeyHash(fmt.Sprintf("%d:%d:%d:%d:%d", v.id, userID, v.planID, v.groupID, v.geminiGroupID)),
	}
	if err := lockOperationTx(ctx, tx, op); err != nil {
		return nil, err
	}
	// Serialize opening and renewal selection with admin changes and with
	// concurrent *different* vouchers for the same user. Dual always locks 1, 2.
	var err error
	if dual {
		err = lockDualCarpoolMembershipTx(ctx, tx)
	} else {
		err = lockCarpoolScopeMembershipTx(ctx, tx, v.scopeID)
	}
	if err != nil {
		return nil, err
	}

	// A plan version update locks the plan before active terms. Follow this
	// order here too. The shared creation paths re-check the latest version.
	var planCode string
	err = tx.QueryRowContext(ctx, `
		SELECT code FROM carpool_plans WHERE id=$1 AND scope_id=$2
		  AND enabled AND archived_at IS NULL FOR SHARE`, v.planID, v.scopeID).Scan(&planCode)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCarpoolUnavailable
	}
	if err != nil {
		return nil, err
	}
	sourceID, err := v.renewalSourceTx(ctx, tx, userID, planCode)
	if err != nil {
		return nil, err
	}
	result := &domain.CarpoolVoucherResult{ScopeID: v.scopeID, PlanID: v.planID}
	if dual {
		term, err := createCarpoolDualTermTx(ctx, tx, domain.CreateCarpoolDualTermParams{
			UserID: userID, PlanID: v.planID, GPTGroupID: v.groupID, GeminiGroupID: v.geminiGroupID,
			ActorID: v.actorID, RenewFromDualID: sourceID, Notes: &note, Operation: op,
		})
		if err != nil {
			return nil, err
		}
		result.TermID, result.PlanName = term.ID, term.PlanSnapshot.Name
		result.StartsAt, result.ExpiresAt = term.StartsAt, term.ExpiresAt
		result.Renewed = term.Status == domain.CarpoolTermPending
	} else {
		term, _, err := createCarpoolTermTx(ctx, tx, domain.CreateCarpoolTermParams{
			UserID: userID, ScopeID: v.scopeID, PlanID: v.planID, GroupID: v.groupID,
			ActorID: v.actorID, RenewFromTermID: sourceID, Mode: "new", Notes: &note, Operation: op,
		})
		if err != nil {
			return nil, err
		}
		result.TermID, result.PlanName = term.ID, term.PlanSnapshot.Name
		result.StartsAt, result.ExpiresAt = term.StartsAt, term.ExpiresAt
		result.Renewed = term.Status == domain.CarpoolTermPending
	}
	// JSON receipts decode UTC timestamps in UTC, regardless of the DB session.
	result.StartsAt, result.ExpiresAt = result.StartsAt.UTC(), result.ExpiresAt.UTC()
	return result, nil
}

// Source selection and locking a user or API key can straddle the previous
// expiry. A voucher always buys a full term starting no earlier than now.
func voucherTermClockTx(ctx context.Context, tx *sql.Tx, startsAt time.Time) (time.Time, time.Time, error) {
	var now time.Time
	err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now)
	if startsAt.Before(now) {
		startsAt = now
	}
	return now, startsAt, err
}

// An expired term must not backdate a purchase. Active and queued terms extend
// only the last matching tier in the same product and billing groups.
func (v carpoolVoucherGrant) renewalSourceTx(ctx context.Context, tx *sql.Tx, userID int64, planCode string) (int64, error) {
	var id, scopeID, groupID, geminiGroupID int64
	var code string
	var err error
	if v.scopeID == domain.CarpoolDualScopeID {
		// Match the last scheduled term on both sides, including pending
		// renewals. Never renew a broken pair or append to a single product.
		var gptID, geminiID, latestGPT, latestGemini int64
		err = tx.QueryRowContext(ctx, `
			WITH latest AS (
				SELECT DISTINCT ON (scope_id) id,scope_id FROM carpool_terms
				WHERE user_id=$1 AND status IN ('active','pending')
				  AND terminated_at IS NULL AND expires_at>statement_timestamp()
				ORDER BY scope_id,expires_at DESC,id DESC
			)
			SELECT COALESCE(max(id) FILTER (WHERE scope_id=1),0),
			       COALESCE(max(id) FILTER (WHERE scope_id=2),0) FROM latest`, userID).
			Scan(&latestGPT, &latestGemini)
		if err != nil {
			return 0, err
		}
		err = tx.QueryRowContext(ctx, `
			SELECT t.id,t.gpt_group_id,t.gemini_group_id,p.code,p.scope_id,t.gpt_term_id,t.gemini_term_id
			FROM carpool_dual_terms t JOIN carpool_plans p ON p.id=t.plan_id
			WHERE t.user_id=$1 AND t.status IN ('active','pending')
			  AND t.terminated_at IS NULL AND t.expires_at>clock_timestamp()
			ORDER BY t.expires_at DESC,t.id DESC LIMIT 1 FOR NO KEY UPDATE OF t`, userID).
			Scan(&id, &groupID, &geminiGroupID, &code, &scopeID, &gptID, &geminiID)
		if (err == nil || errors.Is(err, sql.ErrNoRows)) && (latestGPT != gptID || latestGemini != geminiID) {
			return 0, service.ErrCarpoolOverlap
		}
	} else {
		// Dual side terms live in scopes 1 and 2 but their plan is in scope 3.
		err = tx.QueryRowContext(ctx, `
			SELECT t.id,t.group_id,p.code,p.scope_id
			FROM carpool_terms t JOIN carpool_plans p ON p.id=t.plan_id
			WHERE t.user_id=$1 AND t.scope_id=$2 AND t.status IN ('active','pending')
			  AND t.terminated_at IS NULL AND t.expires_at>clock_timestamp()
			ORDER BY t.expires_at DESC,t.id DESC LIMIT 1 FOR NO KEY UPDATE OF t`, userID, v.scopeID).
			Scan(&id, &groupID, &code, &scopeID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if scopeID != v.scopeID || code != planCode || groupID != v.groupID || geminiGroupID != v.geminiGroupID {
		return 0, service.ErrCarpoolOverlap
	}
	return id, nil
}

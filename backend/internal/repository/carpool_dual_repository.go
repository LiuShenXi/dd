package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

const dualTermSelect = `SELECT id,user_id,plan_id,plan_snapshot::text,gpt_term_id,gemini_term_id,gpt_group_id,gemini_group_id,starts_at,expires_at,status,created_by,notes,created_at FROM carpool_dual_terms`

const dualPaymentSelect = `SELECT id,dual_term_id,amount_cny::text,payment_kind,paid_at,channel,external_order_no,recorded_by,notes,recorded_at FROM carpool_dual_payments`

func scanCarpoolDualTerm(row carpoolRowScanner) (*domain.CarpoolDualTerm, error) {
	var term domain.CarpoolDualTerm
	var snapshot string
	if err := row.Scan(
		&term.ID, &term.UserID, &term.PlanID, &snapshot,
		&term.GPTTermID, &term.GeminiTermID, &term.GPTGroupID, &term.GeminiGroupID,
		&term.StartsAt, &term.ExpiresAt, &term.Status, &term.CreatedBy, &term.Notes, &term.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrCarpoolNotFound
		}
		return nil, err
	}
	if err := json.Unmarshal([]byte(snapshot), &term.PlanSnapshot); err != nil {
		return nil, err
	}
	term.PlanSnapshot.NormalizeResetMode()
	return &term, nil
}

func (r *CarpoolRepository) UpdateUserCarpoolConcurrency(ctx context.Context, userID, scopeID int64, concurrency int) (*domain.CarpoolUserConcurrencyResult, error) {
	if userID <= 0 {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	var query string
	switch scopeID {
	case domain.CarpoolGlobalScopeID:
		if concurrency < 0 || concurrency > service.MaxClaudeSubscriptionConcurrency {
			return nil, infraerrors.BadRequest("INVALID_USER_CONCURRENCY", "concurrency must be a non-negative integer")
		}
		query = `UPDATE users SET concurrency=$1,updated_at=clock_timestamp() WHERE id=$2 AND deleted_at IS NULL`
	case domain.CarpoolGeminiScopeID:
		if !service.ValidScopedConcurrency(concurrency) {
			return nil, service.ErrInvalidGeminiConcurrency
		}
		query = `UPDATE users SET gemini_carpool_concurrency=$1,updated_at=clock_timestamp() WHERE id=$2 AND deleted_at IS NULL`
	case domain.CarpoolDualScopeID:
		if !service.ValidScopedConcurrency(concurrency) {
			return nil, service.ErrInvalidDualConcurrency
		}
		query = `UPDATE users SET dual_carpool_concurrency=$1,updated_at=clock_timestamp() WHERE id=$2 AND deleted_at IS NULL`
	default:
		return nil, service.ErrCarpoolInvalidRelationship
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, query, concurrency, userID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, service.ErrCarpoolNotFound
	}
	if err = enqueueCarpoolAuthInvalidationTx(ctx, tx, userID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &domain.CarpoolUserConcurrencyResult{
		UserID:      userID,
		ScopeID:     scopeID,
		Concurrency: concurrency,
	}, nil
}

func (r *CarpoolRepository) GetDualTerm(ctx context.Context, dualTermID int64) (*domain.CarpoolDualTerm, error) {
	return scanCarpoolDualTerm(r.db.QueryRowContext(ctx, dualTermSelect+` WHERE id=$1`, dualTermID))
}

func (r *CarpoolRepository) CreateDualTerm(ctx context.Context, params domain.CreateCarpoolDualTermParams) (*domain.CarpoolDualAdminTerm, error) {
	if err := validateOperation(params.Operation, "open_dual_term", "renew_dual_term"); err != nil {
		return nil, err
	}
	if params.ActorID != params.Operation.ActorID {
		return nil, fmt.Errorf("carpool operation actor mismatch")
	}
	isRenew := params.Operation.Kind == "renew_dual_term"
	if isRenew && params.RenewFromDualID <= 0 {
		return nil, infraerrors.BadRequest("CARPOOL_DUAL_RENEW_SOURCE_REQUIRED", "renewal source dual term is required")
	}
	if !isRenew {
		if params.RenewFromDualID != 0 {
			return nil, infraerrors.BadRequest("CARPOOL_DUAL_OPEN_INVALID", "renewal source dual term is not valid for opening")
		}
		if params.UserID <= 0 || params.PlanID <= 0 || params.GPTGroupID <= 0 || params.GeminiGroupID <= 0 {
			return nil, infraerrors.BadRequest("CARPOOL_DUAL_OPEN_INVALID", "user_id, plan_id, gpt_group_id and gemini_group_id are required")
		}
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Deadlock-free lock ordering:
	// 1. idempotency operation lock
	// 2. scope 1 membership lock -> scope 2 membership lock
	// 3. source dual term lock (renew only)
	// 4. user advisory locks (scope 1 -> scope 2)
	// 5. groups (ascending id) -> users -> bindings (scope 1 -> scope 2) -> api_keys (ascending id)
	if err = lockOperationTx(ctx, tx, params.Operation); err != nil {
		return nil, err
	}
	if _, response, replayed, lookupErr := lookupOperationTx(ctx, tx, params.Operation); lookupErr != nil {
		return nil, lookupErr
	} else if replayed {
		var cached domain.CarpoolDualAdminTerm
		if loadErr := replayOperationResponse(response, &cached); loadErr != nil {
			return nil, loadErr
		}
		return &cached, nil
	}

	if err = lockDualCarpoolMembershipTx(ctx, tx); err != nil {
		return nil, err
	}
	result, err := createCarpoolDualTermTx(ctx, tx, params)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func lockDualCarpoolMembershipTx(ctx context.Context, tx *sql.Tx) error {
	if err := lockCarpoolScopeMembershipTx(ctx, tx, domain.CarpoolGlobalScopeID); err != nil {
		return err
	}
	return lockCarpoolScopeMembershipTx(ctx, tx, domain.CarpoolGeminiScopeID)
}

// As with createCarpoolTermTx, the caller holds the operation and membership
// locks and commits the complete business transaction.
func createCarpoolDualTermTx(ctx context.Context, tx *sql.Tx, params domain.CreateCarpoolDualTermParams) (*domain.CarpoolDualAdminTerm, error) {
	var err error
	isRenew := params.RenewFromDualID > 0
	var renewalSource *domain.CarpoolDualTerm
	if isRenew {
		renewalSource, err = scanCarpoolDualTerm(tx.QueryRowContext(ctx, dualTermSelect+` WHERE id=$1 FOR NO KEY UPDATE`, params.RenewFromDualID))
		if err != nil {
			return nil, err
		}
		if renewalSource.Status == domain.CarpoolTermTerminated {
			return nil, service.ErrCarpoolUnavailable
		}
		params.UserID = renewalSource.UserID
		params.GPTGroupID = renewalSource.GPTGroupID
		params.GeminiGroupID = renewalSource.GeminiGroupID
		params.StartsAt = &renewalSource.ExpiresAt
	}

	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("carpool:%d:%d", params.UserID, domain.CarpoolGlobalScopeID)); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("carpool:%d:%d", params.UserID, domain.CarpoolGeminiScopeID)); err != nil {
		return nil, err
	}

	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	startsAt := now
	if params.StartsAt != nil {
		startsAt = params.StartsAt.UTC()
	}

	var plan *domain.CarpoolPlan
	if renewalSource != nil && params.PlanID == 0 {
		plan, err = scanCarpoolPlan(tx.QueryRowContext(ctx, `SELECT id,code,name,list_price_cny::text,weekly_quota_usd::text,duration_days,cycle_days,boost_ratio::text,boost_count,default_concurrency,enabled,version FROM carpool_plans WHERE code=$1 AND scope_id=$2 ORDER BY version DESC,id DESC LIMIT 1 FOR SHARE`, renewalSource.PlanSnapshot.Code, domain.CarpoolDualScopeID))
	} else {
		plan, err = scanCarpoolPlan(tx.QueryRowContext(ctx, `SELECT id,code,name,list_price_cny::text,weekly_quota_usd::text,duration_days,cycle_days,boost_ratio::text,boost_count,default_concurrency,enabled,version FROM carpool_plans WHERE id=$1 AND scope_id=$2 FOR SHARE`, params.PlanID, domain.CarpoolDualScopeID))
	}
	if err != nil {
		return nil, err
	}
	if err = validateLatestEnabledPlanInScopeTx(ctx, tx, plan, domain.CarpoolDualScopeID); err != nil {
		return nil, service.ErrCarpoolUnavailable
	}
	params.PlanID = plan.ID

	userInfo, err := prepareDualCarpoolUserGroupsTx(ctx, tx, params.UserID, params.GPTGroupID, params.GeminiGroupID, isRenew, params.Operation.Kind == carpoolVoucherOperation)
	if err != nil {
		return nil, err
	}
	if params.Operation.Kind == carpoolVoucherOperation {
		now, startsAt, err = voucherTermClockTx(ctx, tx, startsAt)
		if err != nil {
			return nil, err
		}
	}

	targetConcurrency := plan.DefaultConcurrency
	if targetConcurrency <= 0 {
		targetConcurrency = domain.DefaultCarpoolConcurrency(domain.CarpoolDualScopeID, plan.Code)
	}
	snapshot := plan.Snapshot()
	snapshot.DefaultConcurrency = targetConcurrency
	expiresAt := startsAt.Add(time.Duration(snapshot.DurationDays) * 24 * time.Hour)

	for _, scopeID := range []int64{domain.CarpoolGlobalScopeID, domain.CarpoolGeminiScopeID} {
		var overlapID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM carpool_terms WHERE user_id=$1 AND scope_id=$2 AND status <> 'terminated' AND starts_at < $4 AND expires_at > $3 LIMIT 1 FOR NO KEY UPDATE`, params.UserID, scopeID, startsAt, expiresAt).Scan(&overlapID)
		if err == nil {
			return nil, service.ErrCarpoolOverlap
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}

	status := domain.CarpoolTermPending
	if !now.Before(startsAt) && now.Before(expiresAt) {
		status = domain.CarpoolTermActive
	}
	if !now.Before(expiresAt) {
		status = domain.CarpoolTermExpired
	}

	specs := domain.BuildCarpoolOpeningCycles(startsAt, now, snapshot, nil)
	if len(specs) == 0 {
		return nil, service.ErrCarpoolUnavailable
	}
	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}

	gptTerm, gptCycles, err := insertDualSideTermTx(ctx, tx, params.UserID, domain.CarpoolGlobalScopeID, params.GPTGroupID, params.PlanID, snapshot, string(snapshotJSON), startsAt, expiresAt, status, params.ActorID, params.Notes, specs, now)
	if err != nil {
		return nil, err
	}
	geminiTerm, geminiCycles, err := insertDualSideTermTx(ctx, tx, params.UserID, domain.CarpoolGeminiScopeID, params.GeminiGroupID, params.PlanID, snapshot, string(snapshotJSON), startsAt, expiresAt, status, params.ActorID, params.Notes, specs, now)
	if err != nil {
		return nil, err
	}

	var dualID int64
	var dualCreatedAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO carpool_dual_terms(
			user_id,plan_id,plan_snapshot,gpt_term_id,gemini_term_id,
			gpt_group_id,gemini_group_id,starts_at,expires_at,status,created_by,notes
		) VALUES($1,$2,$3::jsonb,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id,created_at
	`, params.UserID, params.PlanID, string(snapshotJSON), gptTerm.ID, geminiTerm.ID, params.GPTGroupID, params.GeminiGroupID, startsAt, expiresAt, status, params.ActorID, params.Notes).Scan(&dualID, &dualCreatedAt)
	if err != nil {
		return nil, err
	}

	var payments []domain.CarpoolPayment
	paymentNet := decimal.Zero
	if params.Payment != nil {
		payment, payErr := createDualPaymentTx(ctx, tx, dualID, params.ActorID, operationRequestID(params.Operation), *params.Payment)
		if payErr != nil {
			return nil, payErr
		}
		payments = append(payments, *payment)
		if payment.PaymentKind == "refund" {
			paymentNet = paymentNet.Sub(payment.AmountCNY)
		} else {
			paymentNet = paymentNet.Add(payment.AmountCNY)
		}
	}

	if _, err = tx.ExecContext(ctx, `UPDATE users SET dual_carpool_concurrency=$1,updated_at=clock_timestamp() WHERE id=$2`, targetConcurrency, params.UserID); err != nil {
		return nil, err
	}
	if err = enqueueCarpoolAuthInvalidationTx(ctx, tx, params.UserID); err != nil {
		return nil, err
	}

	gptConc := userInfo.gptConcurrency
	geminiConc := userInfo.geminiConcurrency
	dualRef := dualID
	result := &domain.CarpoolDualAdminTerm{
		ID:                dualID,
		UserID:            params.UserID,
		UserEmail:         userInfo.email,
		PlanID:            params.PlanID,
		PlanSnapshot:      snapshot,
		GPTTermID:         gptTerm.ID,
		GeminiTermID:      geminiTerm.ID,
		GPTGroupID:        params.GPTGroupID,
		GeminiGroupID:     params.GeminiGroupID,
		StartsAt:          startsAt,
		ExpiresAt:         expiresAt,
		Status:            status,
		PaymentNetCNY:     paymentNet,
		UserConcurrency:   targetConcurrency,
		Notes:             params.Notes,
		CreatedAt:         dualCreatedAt,
		GPTTerm:           buildDualSideAdminTerm(gptTerm, gptCycles, userInfo.email, &gptConc, &dualRef),
		GeminiTerm:        buildDualSideAdminTerm(geminiTerm, geminiCycles, userInfo.email, &geminiConc, &dualRef),
		OperationPayments: payments,
	}

	if err = recordOperationTx(ctx, tx, params.Operation, "dual_term", dualID, result); err != nil {
		return nil, err
	}
	return result, nil
}

func validateLatestEnabledPlanInScopeTx(ctx context.Context, tx *sql.Tx, plan *domain.CarpoolPlan, scopeID int64) error {
	if plan == nil || !plan.Enabled {
		return service.ErrCarpoolUnavailable
	}
	var latestID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM carpool_plans WHERE code=$1 AND scope_id=$2 ORDER BY version DESC,id DESC LIMIT 1`, plan.Code, scopeID).Scan(&latestID); err != nil {
		return err
	}
	if latestID != plan.ID {
		return service.ErrCarpoolUnavailable
	}
	return nil
}

type dualUserInfo struct {
	email             string
	gptConcurrency    int
	geminiConcurrency int
}

type dualGroupInfo struct {
	id               int64
	subscriptionType string
	platform         string
	status           string
}

func prepareDualCarpoolUserGroupsTx(ctx context.Context, tx *sql.Tx, userID, gptGroupID, geminiGroupID int64, isRenew, voucher bool) (*dualUserInfo, error) {
	if gptGroupID <= 0 || geminiGroupID <= 0 || gptGroupID == geminiGroupID {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,subscription_type,platform,status FROM groups WHERE id IN ($1,$2) AND deleted_at IS NULL ORDER BY id FOR SHARE`, gptGroupID, geminiGroupID)
	if err != nil {
		return nil, err
	}
	groups := make(map[int64]dualGroupInfo, 2)
	for rows.Next() {
		var g dualGroupInfo
		if err = rows.Scan(&g.id, &g.subscriptionType, &g.platform, &g.status); err != nil {
			_ = rows.Close()
			return nil, err
		}
		groups[g.id] = g
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	gptGroup, okGPT := groups[gptGroupID]
	geminiGroup, okGemini := groups[geminiGroupID]
	if !okGPT || !okGemini {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	if gptGroup.status != service.StatusActive || geminiGroup.status != service.StatusActive {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	if gptGroup.platform != service.PlatformOpenAI || geminiGroup.platform != service.PlatformGemini {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	validType := func(t string) bool {
		return t == service.SubscriptionTypeStandard || (!voucher && strings.EqualFold(t, service.SubscriptionTypeCarpool))
	}
	if !validType(gptGroup.subscriptionType) || !validType(geminiGroup.subscriptionType) {
		return nil, service.ErrCarpoolInvalidRelationship
	}

	var info dualUserInfo
	var userStatus, balance, frozen string
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(email,''),status,balance::text,COALESCE(frozen_balance,0)::text,COALESCE(concurrency,0),COALESCE(gemini_carpool_concurrency,2) FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, userID).Scan(
		&info.email, &userStatus, &balance, &frozen, &info.gptConcurrency, &info.geminiConcurrency,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	if err != nil {
		return nil, err
	}
	if userStatus != service.StatusActive {
		return nil, service.ErrCarpoolInvalidRelationship
	}

	var boundGPTGroupID int64
	err = tx.QueryRowContext(ctx, `SELECT group_id FROM carpool_billing_bindings WHERE user_id=$1 AND scope_id=1 FOR UPDATE`, userID).Scan(&boundGPTGroupID)
	hasGPTBinding := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if hasGPTBinding && boundGPTGroupID != gptGroupID {
		return nil, service.ErrCarpoolInvalidRelationship
	}

	var boundGeminiGroupID int64
	err = tx.QueryRowContext(ctx, `SELECT group_id FROM carpool_billing_bindings WHERE user_id=$1 AND scope_id=2 FOR UPDATE`, userID).Scan(&boundGeminiGroupID)
	hasGeminiBinding := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if hasGeminiBinding && boundGeminiGroupID != geminiGroupID {
		return nil, service.ErrCarpoolInvalidRelationship
	}

	firstGPTBinding := !hasGPTBinding && gptGroup.subscriptionType == service.SubscriptionTypeStandard
	firstGeminiBinding := !hasGeminiBinding && geminiGroup.subscriptionType == service.SubscriptionTypeStandard

	if isRenew && (firstGPTBinding || firstGeminiBinding) {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	if firstGPTBinding || firstGeminiBinding {
		ordinary, parseErr := decimal.NewFromString(balance)
		if parseErr != nil {
			return nil, parseErr
		}
		reserved, parseErr := decimal.NewFromString(frozen)
		if parseErr != nil {
			return nil, parseErr
		}
		if !ordinary.IsZero() || !reserved.IsZero() {
			return nil, service.ErrCarpoolOpeningBalance
		}
	}

	if gptGroup.subscriptionType == service.SubscriptionTypeStandard || geminiGroup.subscriptionType == service.SubscriptionTypeStandard {
		keyRows, keyErr := tx.QueryContext(ctx, `SELECT k.group_id,COALESCE(g.platform,''),COALESCE(g.subscription_type,''),COALESCE(g.subscription_quota_mode,''),EXISTS (
			SELECT 1 FROM carpool_billing_bindings b WHERE b.user_id=k.user_id AND b.group_id=k.group_id
			AND ((b.scope_id=1 AND g.platform='openai') OR (b.scope_id=2 AND g.platform='gemini')) AND g.subscription_type='standard'
		) FROM api_keys k LEFT JOIN groups g ON g.id=k.group_id AND g.deleted_at IS NULL WHERE k.user_id=$1 AND k.deleted_at IS NULL ORDER BY k.id FOR UPDATE OF k`, userID)
		if keyErr != nil {
			return nil, keyErr
		}
		for keyRows.Next() {
			var keyGroup sql.NullInt64
			var bound bool
			var keyPlatform, keyType, keyQuotaMode string
			if err = keyRows.Scan(&keyGroup, &keyPlatform, &keyType, &keyQuotaMode, &bound); err != nil {
				_ = keyRows.Close()
				return nil, err
			}
			claudeTerm := keyGroup.Valid && keyPlatform == service.PlatformAnthropic && keyType == service.SubscriptionTypeSubscription && keyQuotaMode == domain.SubscriptionQuotaModeTerm
			allowedTarget := keyGroup.Valid && (keyGroup.Int64 == gptGroupID || keyGroup.Int64 == geminiGroupID)
			if !keyGroup.Valid || (!allowedTarget && !claudeTerm && !bound) {
				_ = keyRows.Close()
				return nil, service.ErrCarpoolOpeningKeyGroup
			}
		}
		err = keyRows.Err()
		_ = keyRows.Close()
		if err != nil {
			return nil, err
		}

		if firstGPTBinding {
			if _, err = tx.ExecContext(ctx, `INSERT INTO carpool_billing_bindings(user_id,group_id,scope_id) VALUES($1,$2,1)`, userID, gptGroupID); err != nil {
				return nil, err
			}
		}
		if firstGeminiBinding {
			if _, err = tx.ExecContext(ctx, `INSERT INTO carpool_billing_bindings(user_id,group_id,scope_id) VALUES($1,$2,2)`, userID, geminiGroupID); err != nil {
				return nil, err
			}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE users SET restrict_public_groups=TRUE,updated_at=clock_timestamp() WHERE id=$1 AND NOT restrict_public_groups`, userID); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM user_allowed_groups WHERE user_id=$1 AND group_id NOT IN (SELECT group_id FROM carpool_billing_bindings WHERE user_id=$1) AND group_id NOT IN ($2,$3)`, userID, gptGroupID, geminiGroupID); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO user_allowed_groups(user_id,group_id) VALUES($1,$2),($1,$3) ON CONFLICT DO NOTHING`, userID, gptGroupID, geminiGroupID); err != nil {
			return nil, err
		}
	}

	return &info, nil
}

func insertDualSideTermTx(
	ctx context.Context,
	tx *sql.Tx,
	userID, scopeID, groupID, planID int64,
	snapshot domain.CarpoolPlanSnapshot,
	snapshotJSON string,
	startsAt, expiresAt time.Time,
	status string,
	actorID int64,
	notes *string,
	specs []domain.CarpoolCycleSpec,
	now time.Time,
) (*domain.CarpoolTerm, []domain.CarpoolCycle, error) {
	term := &domain.CarpoolTerm{
		UserID:          userID,
		ScopeID:         scopeID,
		GroupID:         groupID,
		PlanID:          planID,
		PlanSnapshot:    snapshot,
		StartsAt:        startsAt,
		ExpiresAt:       expiresAt,
		Status:          status,
		BoostUsed:       0,
		HistoryComplete: true,
		CreatedBy:       actorID,
		Notes:           notes,
	}
	err := tx.QueryRowContext(ctx, `
		INSERT INTO carpool_terms(
			user_id,scope_id,group_id,plan_id,plan_snapshot,starts_at,expires_at,
			status,boost_used,source_mode,history_complete,statistics_since,created_by,notes
		) VALUES($1,$2,$3,$4,$5::jsonb,$6,$7,$8,0,'new',TRUE,NULL,$9,$10)
		RETURNING id,created_at
	`, userID, scopeID, groupID, planID, snapshotJSON, startsAt, expiresAt, status, actorID, notes).Scan(&term.ID, &term.CreatedAt)
	if err != nil {
		return nil, nil, err
	}

	cycles := make([]domain.CarpoolCycle, 0, len(specs))
	for _, spec := range specs {
		state := domain.CarpoolCycleScheduled
		base := decimal.Zero
		var activatedAt *time.Time
		if !now.Before(spec.EndsAt) {
			state = domain.CarpoolCycleMissed
		} else if !now.Before(spec.StartsAt) {
			state = domain.CarpoolCycleActive
			base = spec.BaseQuotaUSD
			activated := now
			activatedAt = &activated
		}
		cycle := domain.CarpoolCycle{
			TermID:       term.ID,
			CycleNo:      spec.CycleNo,
			StartsAt:     spec.StartsAt,
			EndsAt:       spec.EndsAt,
			BaseQuotaUSD: spec.BaseQuotaUSD,
			BaseBalanceUSD: base,
			State:        state,
		}
		err = tx.QueryRowContext(ctx, `
			INSERT INTO carpool_cycles(
				term_id,cycle_no,starts_at,ends_at,base_quota_usd,
				base_balance_usd,boost_balance_usd,manual_balance_usd,state,activated_at
			) VALUES($1,$2,$3,$4,$5,$6,'0','0',$7,$8)
			RETURNING id
		`, term.ID, spec.CycleNo, spec.StartsAt, spec.EndsAt, spec.BaseQuotaUSD.StringFixed(8), base.StringFixed(8), state, activatedAt).Scan(&cycle.ID)
		if err != nil {
			return nil, nil, err
		}
		if state == domain.CarpoolCycleActive {
			if err = insertLedgerTx(ctx, tx, userID, term.ID, cycle.ID, "cycle_initial", domain.CarpoolBucketBase, spec.BaseQuotaUSD, fmt.Sprintf("cycle_initial:%d", cycle.ID), nil, nil, nil, nil, &actorID, nil, "initial cycle grant", now); err != nil {
				return nil, nil, err
			}
		}
		cycles = append(cycles, cycle)
	}
	return term, cycles, nil
}

func buildDualSideAdminTerm(term *domain.CarpoolTerm, cycles []domain.CarpoolCycle, email string, userConc *int, dualTermID *int64) *domain.CarpoolAdminTerm {
	if term == nil {
		return nil
	}
	term.PlanSnapshot.NormalizeResetMode()
	total := term.BoostTotal()
	out := &domain.CarpoolAdminTerm{
		ID:                 term.ID,
		UserID:             term.UserID,
		UserEmail:          email,
		ScopeID:            term.ScopeID,
		GroupID:            term.GroupID,
		PlanID:             term.PlanID,
		PlanSnapshot:       term.PlanSnapshot,
		StartsAt:           term.StartsAt,
		ExpiresAt:          term.ExpiresAt,
		Status:             term.Status,
		BoostUsed:          term.BoostUsed,
		BoostTotal:         total,
		BoostRemaining:     total - term.BoostUsed,
		HistoryComplete:    term.HistoryComplete,
		StatisticsSince:    term.StatisticsSince,
		PaymentNetCNY:      decimal.Zero,
		UserConcurrency:    userConc,
		DualTermID:         dualTermID,
		CreatedAt:          term.CreatedAt,
		NextNaturalResetAt: domain.CarpoolProjectedNextNaturalResetAt(term.Status, term.ExpiresAt, cycles),
	}
	for _, cycle := range cycles {
		adminCycle := domain.CarpoolAdminCycle{
			ID:               cycle.ID,
			TermID:           cycle.TermID,
			UserID:           term.UserID,
			UserEmail:        email,
			CycleNo:          cycle.CycleNo,
			StartsAt:         cycle.StartsAt,
			EndsAt:           cycle.EndsAt,
			BaseQuotaUSD:     cycle.BaseQuotaUSD,
			BaseBalanceUSD:   cycle.BaseBalanceUSD,
			BoostBalanceUSD:  cycle.BoostBalanceUSD,
			ManualBalanceUSD: cycle.ManualBalanceUSD,
			AvailableUSD:     cycle.AvailableUSD(),
			State:            cycle.State,
			Revision:         cycle.Revision,
		}
		if cycle.State == domain.CarpoolCycleActive {
			adminCycle.InitialGrantedUSD = cycle.BaseQuotaUSD
			cur := adminCycle
			out.CurrentCycle = &cur
		}
		out.Cycles = append(out.Cycles, adminCycle)
	}
	return out
}

func (r *CarpoolRepository) TerminateDualTerm(ctx context.Context, dualTermID, actorID int64, reason string, effectiveAt *time.Time, operation domain.CarpoolOperation) (*domain.CarpoolDualAdminTerm, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, infraerrors.BadRequest("CARPOOL_TERMINATION_REASON_REQUIRED", "termination reason is required")
	}
	if err := validateOperation(operation, "terminate_dual_term"); err != nil {
		return nil, err
	}
	if actorID != operation.ActorID {
		return nil, fmt.Errorf("carpool operation actor mismatch")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err = lockOperationTx(ctx, tx, operation); err != nil {
		return nil, err
	}
	if _, response, replayed, lookupErr := lookupOperationTx(ctx, tx, operation); lookupErr != nil {
		return nil, lookupErr
	} else if replayed {
		var cached domain.CarpoolDualAdminTerm
		if loadErr := replayOperationResponse(response, &cached); loadErr != nil {
			return nil, loadErr
		}
		return &cached, nil
	}

	dual, err := scanCarpoolDualTerm(tx.QueryRowContext(ctx, dualTermSelect+` WHERE id=$1 FOR UPDATE`, dualTermID))
	if err != nil {
		return nil, err
	}
	if dual.Status == domain.CarpoolTermTerminated {
		return nil, service.ErrCarpoolUnavailable
	}

	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	when := now
	if effectiveAt != nil {
		when = effectiveAt.UTC()
		if when.After(now) {
			return nil, infraerrors.BadRequest("CARPOOL_FUTURE_TERMINATION_UNSUPPORTED", "future termination is not supported")
		}
	}

	// Lock both linked carpool_terms in deterministic ascending ID order to avoid deadlocks.
	lockRows, err := tx.QueryContext(ctx, `SELECT id FROM carpool_terms WHERE id IN ($1,$2) ORDER BY id FOR NO KEY UPDATE`, dual.GPTTermID, dual.GeminiTermID)
	if err != nil {
		return nil, err
	}
	for lockRows.Next() {
		var lockedID int64
		if err = lockRows.Scan(&lockedID); err != nil {
			_ = lockRows.Close()
			return nil, err
		}
	}
	if err = lockRows.Err(); err != nil {
		_ = lockRows.Close()
		return nil, err
	}
	if err = lockRows.Close(); err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(ctx, `UPDATE carpool_dual_terms SET status='terminated',terminated_at=$1,terminated_by=$2,termination_reason=$3,updated_at=NOW() WHERE id=$4 AND status <> 'terminated'`, when, actorID, reason, dualTermID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, service.ErrCarpoolUnavailable
	}
	if _, err = tx.ExecContext(ctx, `UPDATE carpool_terms SET status='terminated',terminated_at=$1,terminated_by=$2,termination_reason=$3,updated_at=NOW() WHERE id IN ($4,$5) AND status <> 'terminated'`, when, actorID, reason, dual.GPTTermID, dual.GeminiTermID); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycles SET state=CASE WHEN state='active' THEN 'closing' WHEN state='scheduled' THEN 'missed' ELSE state END,updated_at=NOW(),revision=revision+1 WHERE term_id IN ($1,$2) AND state IN ('active','scheduled')`, dual.GPTTermID, dual.GeminiTermID); err != nil {
		return nil, err
	}
	if err = enqueueCarpoolAuthInvalidationTx(ctx, tx, dual.UserID); err != nil {
		return nil, err
	}

	var email string
	var gptConc, geminiConc, dualConc int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(email,''),COALESCE(concurrency,0),COALESCE(gemini_carpool_concurrency,2),COALESCE(dual_carpool_concurrency,2) FROM users WHERE id=$1`, dual.UserID).Scan(&email, &gptConc, &geminiConc, &dualConc); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var paymentNetRaw string
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN payment_kind='payment' THEN amount_cny ELSE -amount_cny END),0)::text FROM carpool_dual_payments WHERE dual_term_id=$1`, dualTermID).Scan(&paymentNetRaw); err != nil {
		return nil, err
	}
	paymentNet, err := decimal.NewFromString(paymentNetRaw)
	if err != nil {
		return nil, err
	}

	gptTerm, err := scanCarpoolTerm(tx.QueryRowContext(ctx, termSelect+` WHERE id=$1`, dual.GPTTermID))
	if err != nil {
		return nil, err
	}
	gptCycles, err := listTermCyclesTx(ctx, tx, dual.GPTTermID)
	if err != nil {
		return nil, err
	}
	geminiTerm, err := scanCarpoolTerm(tx.QueryRowContext(ctx, termSelect+` WHERE id=$1`, dual.GeminiTermID))
	if err != nil {
		return nil, err
	}
	geminiCycles, err := listTermCyclesTx(ctx, tx, dual.GeminiTermID)
	if err != nil {
		return nil, err
	}

	dualRef := dual.ID
	result := &domain.CarpoolDualAdminTerm{
		ID:              dual.ID,
		UserID:          dual.UserID,
		UserEmail:       email,
		PlanID:          dual.PlanID,
		PlanSnapshot:    dual.PlanSnapshot,
		GPTTermID:       dual.GPTTermID,
		GeminiTermID:    dual.GeminiTermID,
		GPTGroupID:      dual.GPTGroupID,
		GeminiGroupID:   dual.GeminiGroupID,
		StartsAt:        dual.StartsAt,
		ExpiresAt:       dual.ExpiresAt,
		Status:          domain.CarpoolTermTerminated,
		PaymentNetCNY:   paymentNet,
		UserConcurrency: dualConc,
		Notes:           dual.Notes,
		CreatedAt:       dual.CreatedAt,
		GPTTerm:         buildDualSideAdminTerm(gptTerm, gptCycles, email, &gptConc, &dualRef),
		GeminiTerm:      buildDualSideAdminTerm(geminiTerm, geminiCycles, email, &geminiConc, &dualRef),
	}

	if err = recordOperationTx(ctx, tx, operation, "dual_term", dualTermID, result); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *CarpoolRepository) ListDualTerms(ctx context.Context, filters domain.CarpoolDualTermFilters) ([]domain.CarpoolDualAdminTerm, int64, error) {
	normalizePage(&filters.Page, &filters.PageSize)
	var projectionAt time.Time
	if err := r.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&projectionAt); err != nil {
		return nil, 0, err
	}
	where := []string{"1=1"}
	args := []any{}
	if filters.UserID != nil {
		appendFilter(&where, &args, "dt.user_id=$%d", *filters.UserID)
	}
	if filters.Status != "" {
		args = append(args, projectionAt)
		clockArg := len(args)
		args = append(args, filters.Status)
		statusArg := len(args)
		where = append(where, fmt.Sprintf(`CASE WHEN dt.status='terminated' THEN 'terminated' WHEN dt.starts_at > $%d THEN 'pending' WHEN dt.expires_at <= $%d THEN 'expired' ELSE 'active' END=$%d`, clockArg, clockArg, statusArg))
	}
	predicate := strings.Join(where, " AND ")
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM carpool_dual_terms dt WHERE `+predicate, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, filters.PageSize, (filters.Page-1)*filters.PageSize)
	query := `SELECT dt.id,dt.user_id,dt.plan_id,dt.plan_snapshot::text,dt.gpt_term_id,dt.gemini_term_id,dt.gpt_group_id,dt.gemini_group_id,dt.starts_at,dt.expires_at,dt.status,dt.notes,dt.created_at,COALESCE(SUM(CASE WHEN p.payment_kind='payment' THEN p.amount_cny ELSE -p.amount_cny END),0)::text,COALESCE(u.email,''),COALESCE(u.dual_carpool_concurrency,2) FROM carpool_dual_terms dt LEFT JOIN carpool_dual_payments p ON p.dual_term_id=dt.id LEFT JOIN users u ON u.id=dt.user_id WHERE ` + predicate + fmt.Sprintf(` GROUP BY dt.id,u.email,u.dual_carpool_concurrency ORDER BY dt.starts_at DESC,dt.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	out := make([]domain.CarpoolDualAdminTerm, 0)
	for rows.Next() {
		var item domain.CarpoolDualAdminTerm
		var snapshot, payment string
		if err = rows.Scan(
			&item.ID, &item.UserID, &item.PlanID, &snapshot,
			&item.GPTTermID, &item.GeminiTermID, &item.GPTGroupID, &item.GeminiGroupID,
			&item.StartsAt, &item.ExpiresAt, &item.Status, &item.Notes, &item.CreatedAt,
			&payment, &item.UserEmail, &item.UserConcurrency,
		); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		if err = json.Unmarshal([]byte(snapshot), &item.PlanSnapshot); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		item.PlanSnapshot.NormalizeResetMode()
		item.PaymentNetCNY, err = decimal.NewFromString(payment)
		if err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		if item.Status != domain.CarpoolTermTerminated {
			switch {
			case projectionAt.Before(item.StartsAt):
				item.Status = domain.CarpoolTermPending
			case !projectionAt.Before(item.ExpiresAt):
				item.Status = domain.CarpoolTermExpired
			default:
				item.Status = domain.CarpoolTermActive
			}
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}

	for i := range out {
		gptCtx := domain.WithCarpoolScope(ctx, domain.CarpoolGlobalScopeID)
		gptAdmin, err := r.loadAdminTermByID(gptCtx, out[i].GPTTermID, projectionAt)
		if err != nil && !errors.Is(err, service.ErrCarpoolNotFound) {
			return nil, 0, err
		}
		out[i].GPTTerm = gptAdmin

		geminiCtx := domain.WithCarpoolScope(ctx, domain.CarpoolGeminiScopeID)
		geminiAdmin, err := r.loadAdminTermByID(geminiCtx, out[i].GeminiTermID, projectionAt)
		if err != nil && !errors.Is(err, service.ErrCarpoolNotFound) {
			return nil, 0, err
		}
		out[i].GeminiTerm = geminiAdmin
	}

	return out, total, nil
}

func (r *CarpoolRepository) loadAdminTermByID(ctx context.Context, termID int64, projectionAt time.Time) (*domain.CarpoolAdminTerm, error) {
	scopeID := domain.CarpoolScope(ctx)
	var item domain.CarpoolAdminTerm
	var snapshot, payment string
	var granted, userConcurrency int
	var dualTermID sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT t.id,t.user_id,t.scope_id,t.group_id,t.plan_id,t.plan_snapshot::text,t.starts_at,t.expires_at,t.status,t.boost_used,t.boost_granted,t.history_complete,t.statistics_since,
		       COALESCE(SUM(CASE WHEN p.payment_kind='payment' THEN p.amount_cny ELSE -p.amount_cny END),0)::text,
		       t.created_at,COALESCE(u.email,''),
		       CASE WHEN t.scope_id=2 THEN COALESCE(u.gemini_carpool_concurrency,2) ELSE COALESCE(u.concurrency,0) END,
		       dt.id
		FROM carpool_terms t
		LEFT JOIN carpool_payments p ON p.term_id=t.id
		LEFT JOIN users u ON u.id=t.user_id
		LEFT JOIN carpool_dual_terms dt ON (t.scope_id=1 AND dt.gpt_term_id=t.id) OR (t.scope_id=2 AND dt.gemini_term_id=t.id)
		WHERE t.id=$1 AND t.scope_id=$2
		GROUP BY t.id,u.email,u.concurrency,u.gemini_carpool_concurrency,dt.id
	`, termID, scopeID).Scan(
		&item.ID, &item.UserID, &item.ScopeID, &item.GroupID, &item.PlanID, &snapshot,
		&item.StartsAt, &item.ExpiresAt, &item.Status, &item.BoostUsed, &granted,
		&item.HistoryComplete, &item.StatisticsSince, &payment, &item.CreatedAt,
		&item.UserEmail, &userConcurrency, &dualTermID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCarpoolNotFound
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal([]byte(snapshot), &item.PlanSnapshot); err != nil {
		return nil, err
	}
	item.PlanSnapshot.NormalizeResetMode()
	item.BoostTotal = item.PlanSnapshot.BoostCount + granted
	item.BoostRemaining = item.BoostTotal - item.BoostUsed
	conc := userConcurrency
	item.UserConcurrency = &conc
	if dualTermID.Valid {
		id := dualTermID.Int64
		item.DualTermID = &id
	}
	item.PaymentNetCNY, err = decimal.NewFromString(payment)
	if err != nil {
		return nil, err
	}

	termProjectionAt := projectionAt
	effectiveStatus := item.Status
	var ensuredCycle *domain.CarpoolCycle
	if effectiveStatus != domain.CarpoolTermTerminated {
		switch {
		case termProjectionAt.Before(item.StartsAt):
			effectiveStatus = domain.CarpoolTermPending
		case !termProjectionAt.Before(item.ExpiresAt):
			effectiveStatus = domain.CarpoolTermExpired
		default:
			effectiveStatus = domain.CarpoolTermActive
		}
	}
	if effectiveStatus == domain.CarpoolTermActive {
		resolved := false
		for attempt := 0; attempt < 4; attempt++ {
			current, currentAt, ensureErr := r.ensureCurrentCycleForUserDetails(ctx, termID)
			termProjectionAt = currentAt
			if errors.Is(ensureErr, errCarpoolCycleBoundaryMoved) {
				continue
			}
			if errors.Is(ensureErr, service.ErrCarpoolUnavailable) {
				fresh, getErr := r.GetTerm(ctx, termID)
				if getErr != nil {
					return nil, getErr
				}
				effectiveStatus = fresh.Status
				if effectiveStatus != domain.CarpoolTermTerminated && !termProjectionAt.Before(fresh.ExpiresAt) {
					effectiveStatus = domain.CarpoolTermExpired
				}
				resolved = true
				break
			}
			if ensureErr != nil {
				return nil, ensureErr
			}
			ensuredCycle = current
			effectiveStatus = domain.CarpoolTermActive
			resolved = true
			break
		}
		if !resolved {
			return nil, fmt.Errorf("read dual admin carpool term: %w", errCarpoolCycleBoundaryMoved)
		}
	}
	item.Status = effectiveStatus
	cyclesForDeadline, listErr := r.ListTermCycles(ctx, termID)
	if listErr != nil {
		return nil, listErr
	}
	item.NextNaturalResetAt = domain.CarpoolNextNaturalResetAt(effectiveStatus, item.ExpiresAt, termProjectionAt, cyclesForDeadline)
	if effectiveStatus == domain.CarpoolTermActive && ensuredCycle != nil && !termProjectionAt.Before(ensuredCycle.StartsAt) && termProjectionAt.Before(ensuredCycle.EndsAt) {
		cycles, _, cycleErr := r.ListAdminCycles(ctx, domain.CarpoolCycleFilters{Page: 1, PageSize: 1, TermID: &termID, State: domain.CarpoolCycleActive})
		if cycleErr != nil {
			return nil, cycleErr
		}
		if len(cycles) == 1 && cycles[0].ID == ensuredCycle.ID {
			current := cycles[0]
			item.CurrentCycle = &current
		}
	}
	return &item, nil
}

func createDualPaymentTx(ctx context.Context, tx *sql.Tx, dualTermID, actorID int64, requestID string, input domain.CarpoolPaymentInput) (*domain.CarpoolPayment, error) {
	if !input.AmountCNY.IsPositive() || (input.PaymentKind != "payment" && input.PaymentKind != "refund") || strings.TrimSpace(input.Channel) == "" || input.PaidAt.IsZero() {
		return nil, infraerrors.BadRequest("CARPOOL_INVALID_PAYMENT", "invalid payment")
	}
	p := &domain.CarpoolPayment{
		TermID:          dualTermID,
		AmountCNY:       input.AmountCNY.Round(2),
		PaymentKind:     input.PaymentKind,
		PaidAt:          input.PaidAt,
		Channel:         input.Channel,
		ExternalOrderNo: input.ExternalOrderNo,
		RecordedBy:      actorID,
		Notes:           input.Notes,
	}
	err := tx.QueryRowContext(ctx, `
		INSERT INTO carpool_dual_payments(
			dual_term_id,amount_cny,payment_kind,paid_at,channel,
			external_order_no,notes,recorded_by,request_id
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id,recorded_at
	`, dualTermID, p.AmountCNY.StringFixed(2), p.PaymentKind, p.PaidAt, p.Channel, p.ExternalOrderNo, p.Notes, actorID, requestID).Scan(&p.ID, &p.RecordedAt)
	return p, err
}

func (r *CarpoolRepository) RecordDualPayment(ctx context.Context, dualTermID, actorID int64, input domain.CarpoolPaymentInput, operation domain.CarpoolOperation) (*domain.CarpoolPayment, error) {
	if err := validateOperation(operation, "dual_payment"); err != nil {
		return nil, err
	}
	if actorID != operation.ActorID {
		return nil, fmt.Errorf("carpool operation actor mismatch")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err = lockOperationTx(ctx, tx, operation); err != nil {
		return nil, err
	}
	if _, response, replayed, lookupErr := lookupOperationTx(ctx, tx, operation); lookupErr != nil {
		return nil, lookupErr
	} else if replayed {
		var cached domain.CarpoolPayment
		if err = replayOperationResponse(response, &cached); err != nil {
			return nil, err
		}
		return &cached, nil
	}
	var existingID int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM carpool_dual_terms WHERE id=$1 FOR SHARE`, dualTermID).Scan(&existingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrCarpoolNotFound
		}
		return nil, err
	}
	p, err := createDualPaymentTx(ctx, tx, dualTermID, actorID, operationRequestID(operation), input)
	if err != nil {
		return nil, err
	}
	if err = recordOperationTx(ctx, tx, operation, "dual_payment", p.ID, p); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return p, nil
}

func (r *CarpoolRepository) ListDualPayments(ctx context.Context, dualTermID int64, page, pageSize int) ([]domain.CarpoolPayment, int64, error) {
	normalizePage(&page, &pageSize)
	if _, err := r.GetDualTerm(ctx, dualTermID); err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM carpool_dual_payments WHERE dual_term_id=$1`, dualTermID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, dualPaymentSelect+` WHERE dual_term_id=$1 ORDER BY paid_at DESC,id DESC LIMIT $2 OFFSET $3`, dualTermID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]domain.CarpoolPayment, 0)
	for rows.Next() {
		p, scanErr := scanPayment(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		out = append(out, *p)
	}
	return out, total, rows.Err()
}

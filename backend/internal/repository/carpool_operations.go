package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type terminateTermOperationResponse struct {
	Term     domain.CarpoolTerm      `json:"term"`
	Cycles   []domain.CarpoolCycle   `json:"cycles"`
	Payments []domain.CarpoolPayment `json:"payments"`
}

func operationKeyHash(key string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(key)))
	return hex.EncodeToString(sum[:])
}

func operationRequestID(operation domain.CarpoolOperation) string {
	return operationKeyHash(fmt.Sprintf("%s\n%d\n%s", operation.Kind, operation.ActorID, strings.TrimSpace(operation.Key)))
}

func lockOperationTx(ctx context.Context, tx *sql.Tx, operation domain.CarpoolOperation) error {
	identity := fmt.Sprintf("carpool:operation:%s:%d:%s", operation.Kind, operation.ActorID, operationKeyHash(operation.Key))
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, identity)
	return err
}

func validateOperation(operation domain.CarpoolOperation, kinds ...string) error {
	if operation.ActorID <= 0 || strings.TrimSpace(operation.Key) == "" || strings.TrimSpace(operation.Fingerprint) == "" {
		return fmt.Errorf("carpool operation identity is required")
	}
	for _, kind := range kinds {
		if operation.Kind == kind {
			return nil
		}
	}
	return fmt.Errorf("invalid carpool operation kind")
}

func lookupOperationTx(ctx context.Context, tx *sql.Tx, operation domain.CarpoolOperation) (int64, json.RawMessage, bool, error) {
	var resourceID int64
	var fingerprint, response string
	err := tx.QueryRowContext(ctx, `SELECT resource_id,request_fingerprint,response::text FROM carpool_operations WHERE kind=$1 AND actor_id=$2 AND key_hash=$3`, operation.Kind, operation.ActorID, operationKeyHash(operation.Key)).Scan(&resourceID, &fingerprint, &response)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, false, nil
	}
	if err != nil {
		return 0, nil, false, err
	}
	if fingerprint != operation.Fingerprint {
		return 0, nil, false, service.ErrCarpoolIdempotencyConflict
	}
	return resourceID, json.RawMessage(response), true, nil
}

func replayOperationResponse(response json.RawMessage, target any) error {
	if len(response) == 0 {
		return fmt.Errorf("carpool operation response is empty")
	}
	return json.Unmarshal(response, target)
}

func recordOperationTx(ctx context.Context, tx *sql.Tx, operation domain.CarpoolOperation, resourceType string, resourceID int64, response any) error {
	return recordOperationAtTx(ctx, tx, operation, resourceType, resourceID, response, nil)
}

func recordOperationAtTx(ctx context.Context, tx *sql.Tx, operation domain.CarpoolOperation, resourceType string, resourceID int64, response any, at *time.Time) error {
	body, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO carpool_operations(kind,actor_id,key_hash,request_fingerprint,resource_type,resource_id,response,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,COALESCE($8,NOW()))
	`, operation.Kind, operation.ActorID, operationKeyHash(operation.Key), operation.Fingerprint, resourceType, resourceID, string(body), at)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return service.ErrCarpoolIdempotencyConflict
	}
	return err
}

func (r *CarpoolRepository) GetTerm(ctx context.Context, termID int64) (*domain.CarpoolTerm, error) {
	return scanCarpoolTerm(r.db.QueryRowContext(ctx, termSelect+` WHERE id=$1 AND scope_id=$2`, termID, domain.CarpoolScope(ctx)))
}

const termSelect = `SELECT id,user_id,scope_id,group_id,plan_id,plan_snapshot::text,starts_at,expires_at,status,boost_used,boost_granted,history_complete,statistics_since,created_by,notes,created_at FROM carpool_terms`

func getTermTx(ctx context.Context, tx *sql.Tx, termID int64) (*domain.CarpoolTerm, error) {
	return scanCarpoolTerm(tx.QueryRowContext(ctx, termSelect+` WHERE id=$1 AND scope_id=$2`, termID, domain.CarpoolScope(ctx)))
}

func scanCarpoolTerm(row carpoolRowScanner) (*domain.CarpoolTerm, error) {
	var term domain.CarpoolTerm
	var snapshot string
	if err := row.Scan(&term.ID, &term.UserID, &term.ScopeID, &term.GroupID, &term.PlanID, &snapshot, &term.StartsAt, &term.ExpiresAt, &term.Status, &term.BoostUsed, &term.BoostGranted, &term.HistoryComplete, &term.StatisticsSince, &term.CreatedBy, &term.Notes, &term.CreatedAt); err != nil {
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

func (r *CarpoolRepository) ListTermCycles(ctx context.Context, termID int64) ([]domain.CarpoolCycle, error) {
	return listTermCycles(r.db.QueryContext(ctx, cycleSelect+` WHERE term_id=$1 ORDER BY cycle_no`, termID))
}

const cycleSelect = `SELECT id,term_id,cycle_no,starts_at,ends_at,base_quota_usd::text,base_balance_usd::text,boost_balance_usd::text,manual_balance_usd::text,state,revision FROM carpool_cycles`

func listTermCyclesTx(ctx context.Context, tx *sql.Tx, termID int64) ([]domain.CarpoolCycle, error) {
	return listTermCycles(tx.QueryContext(ctx, cycleSelect+` WHERE term_id=$1 ORDER BY cycle_no`, termID))
}

func listTermCycles(rows *sql.Rows, err error) ([]domain.CarpoolCycle, error) {
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.CarpoolCycle
	for rows.Next() {
		cycle, scanErr := scanCarpoolCycle(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *cycle)
	}
	return out, rows.Err()
}

// Embedding the plan preserves the flat response saved by earlier releases.
type planVersionOperationResponse struct {
	domain.CarpoolPlan
	ChangedUsers []int64 `json:"changed_users,omitempty"`
}

// A term keeps its original plan ID across later versions. Match the product
// and tier through that historical plan, including only currently valid terms.
// Dual side terms point to a scope-3 plan and cannot match a single product.
func syncPlanConcurrencyTx(ctx context.Context, tx *sql.Tx, scopeID int64, old, next domain.CarpoolPlan) ([]int64, error) {
	if old.DefaultConcurrency == next.DefaultConcurrency {
		return nil, nil
	}
	var column string
	members := `SELECT t.user_id FROM carpool_terms t
		JOIN carpool_plans p ON p.id=t.plan_id AND p.scope_id=t.scope_id
		WHERE t.scope_id=$1 AND p.code=$2`
	switch scopeID {
	case domain.CarpoolGlobalScopeID:
		column = "concurrency"
	case domain.CarpoolGeminiScopeID:
		column = "gemini_carpool_concurrency"
	case domain.CarpoolDualScopeID:
		column = "dual_carpool_concurrency"
		members = `SELECT t.user_id FROM carpool_dual_terms t
			JOIN carpool_plans p ON p.id=t.plan_id
			JOIN carpool_terms g ON g.id=t.gpt_term_id
			JOIN carpool_terms m ON m.id=t.gemini_term_id
			WHERE p.scope_id=$1 AND p.code=$2
			AND g.status <> 'terminated' AND g.terminated_at IS NULL
			AND m.status <> 'terminated' AND m.terminated_at IS NULL`
	default:
		return nil, service.ErrCarpoolInvalidRelationship
	}
	// Only constant SQL fragments are interpolated. Compare the live value in
	// the UPDATE so a concurrent individual edit cannot be overwritten.
	query := fmt.Sprintf(`
		WITH members AS (
			%s
			AND t.status IN ('active','pending') AND t.terminated_at IS NULL
			AND t.starts_at <= statement_timestamp() AND t.expires_at > statement_timestamp()
			FOR SHARE OF t
		), changed AS (
			UPDATE users u SET %[2]s=$4, updated_at=clock_timestamp()
			WHERE u.deleted_at IS NULL AND u.%[2]s=$3
			AND u.id IN (SELECT user_id FROM members)
			RETURNING u.id
		), invalidations AS (
			INSERT INTO auth_cache_invalidation_outbox(cache_key)
			SELECT encode(sha256(convert_to(k.key,'UTF8')),'hex')
			FROM api_keys k JOIN changed c ON c.id=k.user_id
			WHERE k.deleted_at IS NULL AND k.key <> ''
		)
		SELECT id FROM changed ORDER BY id`, members, column)
	rows, err := tx.QueryContext(ctx, query, scopeID, old.Code, old.DefaultConcurrency, next.DefaultConcurrency)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *CarpoolRepository) CreatePlanVersion(ctx context.Context, oldID int64, next domain.CarpoolPlan, operation domain.CarpoolOperation) (result *domain.CarpoolPlan, err error) {
	if err = validateOperation(operation, "plan_create", "plan_version", "plan_archive"); err != nil {
		return nil, err
	}
	scopeID := domain.CarpoolScope(ctx)
	if !domain.ValidCarpoolPlanScope(scopeID) {
		return nil, service.ErrCarpoolInvalidRelationship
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
		var cached planVersionOperationResponse
		if err = replayOperationResponse(response, &cached); err != nil {
			return nil, err
		}
		cached.SyncedUserIDs = cached.ChangedUsers
		return &cached.CarpoolPlan, nil
	}
	if (operation.Kind == "plan_create") != (oldID == 0) {
		return nil, service.ErrCarpoolInvalidRelationship
	}
	if operation.Kind == "plan_create" {
		// Renewal identity must be stable through renames and never reused on recreation.
		next.Code = strings.ReplaceAll(uuid.NewString(), "-", "")
		next.Version = 1
		err = insertCarpoolPlanTx(ctx, tx, scopeID, &next)
	} else {
		next, err = changeCarpoolPlanTx(ctx, tx, scopeID, oldID, next, operation.Kind == "plan_archive")
	}
	if err != nil {
		return nil, err
	}
	saved := planVersionOperationResponse{CarpoolPlan: next, ChangedUsers: next.SyncedUserIDs}
	if err = recordOperationTx(ctx, tx, operation, "plan", next.ID, saved); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &next, nil
}

func changeCarpoolPlanTx(ctx context.Context, tx *sql.Tx, scopeID, oldID int64, next domain.CarpoolPlan, archive bool) (domain.CarpoolPlan, error) {
	old, err := scanCarpoolPlan(tx.QueryRowContext(ctx, `SELECT id,code,name,list_price_cny::text,weekly_quota_usd::text,duration_days,cycle_days,boost_ratio::text,boost_count,default_concurrency,enabled,version FROM carpool_plans WHERE id=$1 AND scope_id=$2 AND archived_at IS NULL FOR UPDATE`, oldID, scopeID))
	if err != nil {
		return next, err
	}
	var latestID int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM carpool_plans WHERE code=$1 AND scope_id=$2 ORDER BY version DESC,id DESC LIMIT 1 FOR UPDATE`, old.Code, scopeID).Scan(&latestID); err != nil {
		return next, err
	}
	if latestID != old.ID {
		return next, service.ErrCarpoolIdempotencyConflict
	}
	if archive {
		_, err = tx.ExecContext(ctx, `UPDATE carpool_plans SET enabled=FALSE,archived_at=NOW(),updated_at=NOW() WHERE id=$1`, oldID)
		old.Enabled = false
		return *old, err
	}
	if next.Name == "" {
		next.Name = old.Name
	}
	if next.DefaultConcurrency <= 0 {
		next.DefaultConcurrency = old.DefaultConcurrency
		if next.DefaultConcurrency <= 0 {
			next.DefaultConcurrency = domain.DefaultCarpoolConcurrency(scopeID, old.Code)
		}
	}
	next.Code = old.Code
	next.Version = old.Version + 1
	if _, err = tx.ExecContext(ctx, `UPDATE carpool_plans SET enabled=FALSE,updated_at=NOW() WHERE id=$1`, oldID); err != nil {
		return next, err
	}
	if err = insertCarpoolPlanTx(ctx, tx, scopeID, &next); err != nil {
		return next, err
	}
	next.SyncedUserIDs, err = syncPlanConcurrencyTx(ctx, tx, scopeID, *old, next)
	return next, err
}

func insertCarpoolPlanTx(ctx context.Context, tx *sql.Tx, scopeID int64, next *domain.CarpoolPlan) error {
	next.DurationDays = 28
	next.CycleDays = 7
	next.ListPriceCNY = next.ListPriceCNY.Round(2)
	next.WeeklyQuotaUSD = next.WeeklyQuotaUSD.Round(8)
	next.BoostRatio = next.BoostRatio.Round(8)
	if strings.TrimSpace(next.Name) == "" ||
		!next.ListPriceCNY.IsPositive() || next.ListPriceCNY.GreaterThanOrEqual(decimal.New(1, 18)) ||
		!next.WeeklyQuotaUSD.IsPositive() || next.WeeklyQuotaUSD.GreaterThanOrEqual(decimal.New(1, 12)) ||
		!next.BoostRatio.Equal(decimal.New(1, -1)) || (next.BoostCount != 2 && next.BoostCount != 3) ||
		!service.ValidScopedConcurrency(next.DefaultConcurrency) {
		return service.ErrCarpoolInvalidPlan
	}
	return tx.QueryRowContext(ctx, `INSERT INTO carpool_plans(code,name,list_price_cny,weekly_quota_usd,duration_days,cycle_days,boost_ratio,boost_count,default_concurrency,enabled,version,scope_id) VALUES($1,$2,$3,$4,28,7,$5,$6,$7,$8,$9,$10) RETURNING id`, next.Code, next.Name, next.ListPriceCNY.StringFixed(2), next.WeeklyQuotaUSD.StringFixed(8), next.BoostRatio.StringFixed(8), next.BoostCount, next.DefaultConcurrency, next.Enabled, next.Version, scopeID).Scan(&next.ID)
}

func (r *CarpoolRepository) TerminateTerm(ctx context.Context, termID, actorID int64, reason string, effectiveAt *time.Time, operation domain.CarpoolOperation) (term *domain.CarpoolTerm, err error) {
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("termination reason is required")
	}
	if err = validateOperation(operation, "terminate_term"); err != nil {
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
		var cached terminateTermOperationResponse
		if err = replayOperationResponse(response, &cached); err != nil {
			return nil, err
		}
		cached.Term.OperationCycles = cached.Cycles
		cached.Term.OperationPayments = cached.Payments
		return &cached.Term, nil
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	when := now
	if effectiveAt != nil {
		when = effectiveAt.UTC()
		if when.After(now) {
			return nil, fmt.Errorf("future termination is not supported")
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE carpool_terms SET status='terminated',terminated_at=$1,terminated_by=$2,termination_reason=$3,updated_at=NOW() WHERE id=$4 AND status <> 'terminated'`, when, actorID, reason, termID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, service.ErrCarpoolNotFound
	}
	if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycles SET state=CASE WHEN state='active' THEN 'closing' WHEN state='scheduled' THEN 'missed' ELSE state END,updated_at=NOW(),revision=revision+1 WHERE term_id=$1 AND state IN ('active','scheduled')`, termID); err != nil {
		return nil, err
	}
	term, err = getTermTx(ctx, tx, termID)
	if err != nil {
		return nil, err
	}
	cycles, err := listTermCyclesTx(ctx, tx, termID)
	if err != nil {
		return nil, err
	}
	payments, err := listTermPaymentsTx(ctx, tx, termID)
	if err != nil {
		return nil, err
	}
	term.OperationCycles = cycles
	term.OperationPayments = payments
	response := terminateTermOperationResponse{Term: *term, Cycles: cycles, Payments: payments}
	if err = recordOperationTx(ctx, tx, operation, "term", termID, response); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return term, nil
}

func createPaymentTx(ctx context.Context, tx *sql.Tx, termID, actorID int64, requestID, fingerprint string, input domain.CarpoolPaymentInput) (*domain.CarpoolPayment, error) {
	if !input.AmountCNY.IsPositive() || (input.PaymentKind != "payment" && input.PaymentKind != "refund") || strings.TrimSpace(input.Channel) == "" || input.PaidAt.IsZero() {
		return nil, fmt.Errorf("invalid payment")
	}
	p := &domain.CarpoolPayment{TermID: termID, AmountCNY: input.AmountCNY.Round(2), PaymentKind: input.PaymentKind, PaidAt: input.PaidAt, Channel: input.Channel, ExternalOrderNo: input.ExternalOrderNo, RecordedBy: actorID, Notes: input.Notes}
	err := tx.QueryRowContext(ctx, `INSERT INTO carpool_payments(term_id,amount_cny,payment_kind,paid_at,channel,external_order_no,request_id,request_fingerprint,recorded_by,notes) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id,recorded_at`, termID, p.AmountCNY.StringFixed(2), p.PaymentKind, p.PaidAt, p.Channel, p.ExternalOrderNo, requestID, fingerprint, actorID, p.Notes).Scan(&p.ID, &p.RecordedAt)
	return p, err
}

func (r *CarpoolRepository) RecordPayment(ctx context.Context, termID, actorID int64, input domain.CarpoolPaymentInput, operation domain.CarpoolOperation) (p *domain.CarpoolPayment, err error) {
	if err = validateOperation(operation, "payment"); err != nil {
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
	if _, err = getTermTx(ctx, tx, termID); err != nil {
		return nil, err
	}
	p, err = createPaymentTx(ctx, tx, termID, actorID, operationRequestID(operation), operation.Fingerprint, input)
	if err != nil {
		return nil, err
	}
	if err = recordOperationTx(ctx, tx, operation, "payment", p.ID, p); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return p, nil
}

const paymentSelect = `SELECT id,term_id,amount_cny::text,payment_kind,paid_at,channel,external_order_no,recorded_by,notes,recorded_at FROM carpool_payments`

func scanPayment(row carpoolRowScanner) (*domain.CarpoolPayment, error) {
	var p domain.CarpoolPayment
	var amount string
	if err := row.Scan(&p.ID, &p.TermID, &amount, &p.PaymentKind, &p.PaidAt, &p.Channel, &p.ExternalOrderNo, &p.RecordedBy, &p.Notes, &p.RecordedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrCarpoolNotFound
		}
		return nil, err
	}
	var err error
	p.AmountCNY, err = decimal.NewFromString(amount)
	return &p, err
}

func listTermPaymentsTx(ctx context.Context, tx *sql.Tx, termID int64) ([]domain.CarpoolPayment, error) {
	rows, err := tx.QueryContext(ctx, paymentSelect+` WHERE term_id=$1 ORDER BY paid_at DESC,id DESC`, termID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]domain.CarpoolPayment, 0)
	for rows.Next() {
		payment, scanErr := scanPayment(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *payment)
	}
	return out, rows.Err()
}

func (r *CarpoolRepository) ListPayments(ctx context.Context, termID int64, page, pageSize int) ([]domain.CarpoolPayment, int64, error) {
	normalizePage(&page, &pageSize)
	if _, err := r.GetTerm(ctx, termID); err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM carpool_payments WHERE term_id=$1`, termID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, paymentSelect+` WHERE term_id=$1 ORDER BY paid_at DESC,id DESC LIMIT $2 OFFSET $3`, termID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]domain.CarpoolPayment, 0)
	for rows.Next() {
		p, e := scanPayment(rows)
		if e != nil {
			return nil, 0, e
		}
		out = append(out, *p)
	}
	return out, total, rows.Err()
}

func (r *CarpoolRepository) GrantBoosts(ctx context.Context, termID int64, input service.CarpoolGrantBoostsInput, op domain.CarpoolOperation) (*domain.CarpoolBoostGrant, error) {
	if err := validateOperation(op, "grant_boosts"); err != nil {
		return nil, err
	}
	if !input.Valid() {
		return nil, service.ErrCarpoolInvalidBoostGrant
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockOperationTx(ctx, tx, op); err != nil {
		return nil, err
	}
	if _, response, replayed, err := lookupOperationTx(ctx, tx, op); err != nil {
		return nil, err
	} else if replayed {
		var receipt domain.CarpoolBoostGrant
		if err := replayOperationResponse(response, &receipt); err != nil {
			return nil, err
		}
		return &receipt, nil
	}

	// Serialize with claims, termination and other grants. Check database time
	// after the lock wait, even if the stored status still says pending.
	term, err := scanCarpoolTerm(tx.QueryRowContext(ctx, termSelect+` WHERE id=$1 AND scope_id=$2 FOR NO KEY UPDATE`, termID, domain.CarpoolScope(ctx)))
	if err != nil {
		return nil, err
	}
	total := term.BoostTotal()
	if (term.Status != domain.CarpoolTermActive && term.Status != domain.CarpoolTermPending) ||
		!term.PlanSnapshot.BoostAmountUSD.IsPositive() || term.BoostUsed > total {
		return nil, service.ErrCarpoolUnavailable
	}
	if total != *input.ExpectedTotal {
		return nil, service.ErrCarpoolBoostTotalChanged
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	if now.Before(term.StartsAt) || !now.Before(term.ExpiresAt) {
		return nil, service.ErrCarpoolUnavailable
	}
	if _, err := tx.ExecContext(ctx, `UPDATE carpool_terms SET boost_granted=boost_granted+$1,updated_at=$2 WHERE id=$3`, input.Count, now, termID); err != nil {
		return nil, err
	}
	receipt := &domain.CarpoolBoostGrant{
		TermID: term.ID, UserID: term.UserID, Count: input.Count, Reason: input.Reason,
		PreviousTotal: total, Total: total + input.Count, Remaining: total + input.Count - term.BoostUsed,
		AmountUSD: term.PlanSnapshot.BoostAmountUSD,
	}
	// Use the same post-lock time for the member's grant and its audit record.
	if err := recordOperationAtTx(ctx, tx, op, "term", termID, receipt, &now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return receipt, nil
}

func (r *CarpoolRepository) ClaimBoost(ctx context.Context, userID int64, key, fingerprint string) (result *domain.CarpoolBoostResult, err error) {
	for attempt := 0; attempt < 4; attempt++ {
		result, err = r.claimBoostOnce(ctx, userID, key, fingerprint)
		if !errors.Is(err, errCarpoolCycleBoundaryMoved) {
			return result, err
		}
	}
	return nil, service.ErrCarpoolUnavailable
}

func (r *CarpoolRepository) claimBoostOnce(ctx context.Context, userID int64, key, fingerprint string) (result *domain.CarpoolBoostResult, err error) {
	op := domain.CarpoolOperation{Kind: "boost", ActorID: userID, Key: key, Fingerprint: fingerprint}
	if err = validateOperation(op, "boost"); err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockOperationTx(ctx, tx, op); err != nil {
		return nil, err
	}
	if _, response, replayed, lookupErr := lookupOperationTx(ctx, tx, op); lookupErr != nil {
		return nil, lookupErr
	} else if replayed {
		var cached domain.CarpoolBoostResult
		if e := json.Unmarshal(response, &cached); e != nil {
			return nil, e
		}
		return &cached, nil
	}
	var term *domain.CarpoolTerm
	for attempt := 0; attempt < 2; attempt++ {
		var selectAt time.Time
		if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&selectAt); err != nil {
			return nil, err
		}
		term, err = scanCarpoolTerm(tx.QueryRowContext(ctx, termSelect+` WHERE user_id=$1 AND scope_id=$2 AND status IN ('pending','active') ORDER BY CASE WHEN starts_at <= $3 AND expires_at > $3 THEN 0 WHEN starts_at > $3 THEN 1 ELSE 2 END,CASE WHEN starts_at > $3 THEN starts_at END ASC,starts_at DESC LIMIT 1 FOR NO KEY UPDATE`, userID, domain.CarpoolScope(ctx), selectAt))
		if errors.Is(err, service.ErrCarpoolNotFound) {
			return nil, service.ErrCarpoolUnavailable
		}
		if err != nil {
			return nil, err
		}
		var lockedAt time.Time
		if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&lockedAt); err != nil {
			return nil, err
		}
		if !lockedAt.Before(term.StartsAt) && lockedAt.Before(term.ExpiresAt) {
			break
		}
		term = nil
	}
	if term == nil {
		return nil, service.ErrCarpoolUnavailable
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	if now.Before(term.StartsAt) || !now.Before(term.ExpiresAt) {
		return nil, service.ErrCarpoolUnavailable
	}
	termID := term.ID
	if term.BoostUsed >= term.BoostTotal() {
		return nil, service.ErrCarpoolBoostExhausted
	}
	cycle, err := ensureCurrentCycleTx(ctx, tx, termID, now)
	if err != nil {
		return nil, err
	}
	if cycle.State != domain.CarpoolCycleActive {
		return nil, service.ErrCarpoolUnavailable
	}
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	if now.Before(term.StartsAt) || !now.Before(term.ExpiresAt) {
		return nil, service.ErrCarpoolUnavailable
	}
	if now.Before(cycle.StartsAt) || !now.Before(cycle.EndsAt) {
		return nil, errCarpoolCycleBoundaryMoved
	}
	slot := term.BoostUsed + 1
	requestID := operationRequestID(op)
	eventKey := fmt.Sprintf("boost:%d:%d", termID, slot)
	if _, err = applyGrantTx(ctx, tx, userID, termID, cycle.ID, domain.CarpoolBucketBoost, term.PlanSnapshot.BoostAmountUSD, "boost", eventKey, &requestID, &slot, &userID, nil, "member boost", now); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE carpool_terms SET boost_used=$1,updated_at=NOW() WHERE id=$2`, slot, termID); err != nil {
		return nil, err
	}
	term.BoostUsed = slot
	result, err = carpoolBoostStatus(ctx, tx, term, "")
	if err != nil {
		return nil, err
	}
	if err = recordOperationTx(ctx, tx, op, "term", termID, result); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func carpoolBoostStatus(ctx context.Context, q sqlQueryer, term *domain.CarpoolTerm, reason string) (*domain.CarpoolBoostStatus, error) {
	total := term.BoostTotal()
	result := &domain.CarpoolBoostStatus{
		Remaining: max(0, total-term.BoostUsed), Total: total, AmountUSD: term.PlanSnapshot.BoostAmountUSD,
		HelpText: fmt.Sprintf("This %d-day term includes %d boosts. Boost quota expires with the current cycle.", term.PlanSnapshot.DurationDays, total),
	}
	if reason == "" && result.Remaining == 0 {
		reason = "boosts_exhausted"
	}
	result.Eligible = reason == ""
	if !result.Eligible {
		result.UnavailableReason = &reason
	}
	if term.BoostGranted > 0 {
		// Each grant increases the total under the term lock. Match the total
		// we read so a racing grant cannot appear beside an earlier balance.
		var grant domain.CarpoolBoostGrantSummary
		var count []byte
		err := scanSingleRow(ctx, q, `
			SELECT response->'count', created_at
			FROM carpool_operations
			WHERE resource_type='term' AND resource_id=$1 AND kind='grant_boosts'
				AND response->'total'=to_jsonb($2::integer)
			ORDER BY id DESC LIMIT 1
		`, []any{term.ID, total}, &count, &grant.GrantedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil && json.Unmarshal(count, &grant.Count) == nil && grant.Count > 0 && grant.Count <= term.BoostGranted {
			result.LatestGrant = &grant
		}
	}
	return result, nil
}

func (r *CarpoolRepository) GetBoostStatus(ctx context.Context, userID int64) (*domain.CarpoolBoostStatus, error) {
	var now time.Time
	if err := r.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	term, err := scanCarpoolTerm(r.db.QueryRowContext(ctx, termSelect+` WHERE user_id=$1 AND scope_id=$2 ORDER BY CASE WHEN starts_at <= $3 AND expires_at > $3 AND status <> 'terminated' THEN 0 WHEN starts_at > $3 AND status <> 'terminated' THEN 1 ELSE 2 END,CASE WHEN starts_at > $3 THEN starts_at END ASC,starts_at DESC LIMIT 1`, userID, domain.CarpoolScope(ctx), now))
	if errors.Is(err, service.ErrCarpoolNotFound) {
		return unavailableBoost("no_term"), nil
	}
	if err != nil {
		return nil, err
	}
	switch {
	case term.Status == domain.CarpoolTermTerminated:
		return carpoolBoostStatus(ctx, r.db, term, "term_terminated")
	case now.Before(term.StartsAt):
		return carpoolBoostStatus(ctx, r.db, term, "term_not_started")
	case !now.Before(term.ExpiresAt) || term.Status == domain.CarpoolTermExpired:
		return carpoolBoostStatus(ctx, r.db, term, "term_expired")
	case term.BoostUsed >= term.BoostTotal():
		return carpoolBoostStatus(ctx, r.db, term, "boosts_exhausted")
	}
	cycle, err := r.EnsureCurrentCycle(ctx, term.ID, now)
	if errors.Is(err, service.ErrCarpoolUnavailable) || errors.Is(err, service.ErrCarpoolNotFound) {
		return carpoolBoostStatus(ctx, r.db, term, "no_active_cycle")
	}
	if err != nil {
		return nil, err
	}
	if cycle == nil || cycle.State != domain.CarpoolCycleActive {
		return carpoolBoostStatus(ctx, r.db, term, "no_active_cycle")
	}
	return carpoolBoostStatus(ctx, r.db, term, "")
}

func unavailableBoost(reason string) *domain.CarpoolBoostStatus {
	return &domain.CarpoolBoostStatus{Eligible: false, Remaining: 0, Total: 0, AmountUSD: decimal.Zero, HelpText: "", UnavailableReason: &reason}
}

func (r *CarpoolRepository) AdjustCycle(ctx context.Context, cycleID, actorID int64, bucket string, delta decimal.Decimal, reason string, reversesID *int64, operation domain.CarpoolOperation) (entries []domain.CarpoolLedgerEntry, err error) {
	if err = validateOperation(operation, "adjustment"); err != nil {
		return nil, err
	}
	if actorID != operation.ActorID {
		return nil, fmt.Errorf("carpool operation actor mismatch")
	}
	delta = delta.Round(8)
	if delta.IsZero() || strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("non-zero adjustment and reason are required")
	}
	column := map[string]string{domain.CarpoolBucketBase: "base_balance_usd", domain.CarpoolBucketBoost: "boost_balance_usd", domain.CarpoolBucketManual: "manual_balance_usd"}[bucket]
	if column == "" {
		return nil, fmt.Errorf("invalid bucket")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockOperationTx(ctx, tx, operation); err != nil {
		return nil, err
	}
	requestID := operationRequestID(operation)
	if _, response, replayed, lookupErr := lookupOperationTx(ctx, tx, operation); lookupErr != nil {
		return nil, lookupErr
	} else if replayed {
		if err = replayOperationResponse(response, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	var termID int64
	if err = tx.QueryRowContext(ctx, `SELECT term_id FROM carpool_cycles WHERE id=$1`, cycleID).Scan(&termID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrCarpoolNotFound
		}
		return nil, err
	}
	var userID int64
	if err = tx.QueryRowContext(ctx, `SELECT user_id FROM carpool_terms WHERE id=$1 AND scope_id=$2 FOR NO KEY UPDATE`, termID, domain.CarpoolScope(ctx)).Scan(&userID); err != nil {
		return nil, err
	}
	cycle, err := scanCarpoolCycle(tx.QueryRowContext(ctx, cycleSelect+` WHERE id=$1 AND term_id=$2 FOR UPDATE`, cycleID, termID))
	if err != nil {
		return nil, err
	}
	if reversesID != nil {
		var originalCycle int64
		var originalBucket, originalDelta string
		var originalReversal *int64
		if err = tx.QueryRowContext(ctx, `SELECT cycle_id,bucket,delta_usd::text,reverses_ledger_id FROM carpool_ledger WHERE id=$1 FOR UPDATE`, *reversesID).Scan(&originalCycle, &originalBucket, &originalDelta, &originalReversal); err != nil {
			return nil, err
		}
		parsed, parseErr := decimal.NewFromString(originalDelta)
		if parseErr != nil {
			return nil, parseErr
		}
		if originalCycle != cycleID || originalBucket != bucket || !delta.Equal(parsed.Neg()) {
			return nil, fmt.Errorf("adjustment reversal must exactly reverse the referenced entry")
		}
		if originalReversal != nil {
			return nil, fmt.Errorf("reversing a reversal is not supported")
		}
		var existing int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM carpool_ledger WHERE reverses_ledger_id=$1 LIMIT 1`, *reversesID).Scan(&existing)
		if err == nil {
			return nil, service.ErrCarpoolIdempotencyConflict
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	eventKey := "adjustment:" + requestID + ":" + bucket
	if delta.IsPositive() {
		_, err = applyGrantTx(ctx, tx, userID, cycle.TermID, cycleID, bucket, delta.Round(8), "adjustment", eventKey, &requestID, nil, &actorID, reversesID, reason, now)
	} else {
		amount := delta.Abs().Round(8)
		if bucket == domain.CarpoolBucketBase {
			if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycles SET base_balance_usd=base_balance_usd-$1,updated_at=NOW(),revision=revision+1 WHERE id=$2`, amount.StringFixed(8), cycleID); err == nil {
				err = insertLedgerTx(ctx, tx, userID, cycle.TermID, cycleID, "adjustment", bucket, amount.Neg(), eventKey, &requestID, nil, nil, nil, &actorID, reversesID, reason, now)
			}
		} else {
			balance := cycle.BoostBalanceUSD
			if bucket == domain.CarpoolBucketManual {
				balance = cycle.ManualBalanceUSD
			}
			targetDebit := decimal.Min(decimal.Max(balance, decimal.Zero), amount)
			baseDebit := amount.Sub(targetDebit)
			if _, err = tx.ExecContext(ctx, fmt.Sprintf(`UPDATE carpool_cycles SET %s=%s-$1,base_balance_usd=base_balance_usd-$2,updated_at=NOW(),revision=revision+1 WHERE id=$3`, column, column), targetDebit.StringFixed(8), baseDebit.StringFixed(8), cycleID); err == nil {
				linked := reversesID
				if targetDebit.IsPositive() {
					err = insertLedgerTx(ctx, tx, userID, cycle.TermID, cycleID, "adjustment", bucket, targetDebit.Neg(), eventKey, &requestID, nil, nil, nil, &actorID, linked, reason, now)
					linked = nil
				}
				if err == nil && baseDebit.IsPositive() {
					err = insertLedgerTx(ctx, tx, userID, cycle.TermID, cycleID, "adjustment", domain.CarpoolBucketBase, baseDebit.Neg(), eventKey+":debt", &requestID, nil, nil, nil, &actorID, linked, reason, now)
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	entries, err = listLedgerByRequestTx(ctx, tx, requestID)
	if err != nil {
		return nil, err
	}
	if err = recordOperationTx(ctx, tx, operation, "cycle", cycleID, entries); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return entries, nil
}

func listLedgerByRequestTx(ctx context.Context, tx *sql.Tx, requestID string) ([]domain.CarpoolLedgerEntry, error) {
	rows, err := tx.QueryContext(ctx, ledgerSelect+` WHERE request_id=$1 ORDER BY id`, requestID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanLedgerRows(rows)
}

func normalizePage(page, pageSize *int) {
	if *page < 1 {
		*page = 1
	}
	if *pageSize < 1 {
		*pageSize = 20
	}
	if *pageSize > 200 {
		*pageSize = 200
	}
}

func (r *CarpoolRepository) MaintainCycles(ctx context.Context, now time.Time, limit int) error {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := r.db.QueryContext(ctx, `SELECT t.id FROM carpool_terms t WHERE (t.status='pending' AND t.starts_at <= $1) OR (t.status='active' AND (t.expires_at <= $1 OR EXISTS (SELECT 1 FROM carpool_cycles c WHERE c.term_id=t.id AND ((c.state='scheduled' AND c.starts_at <= $1) OR (c.state='active' AND c.ends_at <= $1))))) ORDER BY t.starts_at,t.id LIMIT $2`, now, limit)
	if err != nil {
		return err
	}
	var termIDs []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		termIDs = append(termIDs, id)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, termID := range termIDs {
		_, ensureErr := r.EnsureCurrentCycle(ctx, termID, now)
		if ensureErr != nil && !errors.Is(ensureErr, service.ErrCarpoolUnavailable) {
			return ensureErr
		}
	}
	closingRows, err := r.db.QueryContext(ctx, `SELECT c.id FROM carpool_cycles c WHERE c.state='closing' AND NOT EXISTS (SELECT 1 FROM carpool_billing_requests b WHERE b.cycle_id=c.id AND b.status IN ('admitted','usage_known','settling','reconcile_required')) ORDER BY c.term_id,c.id LIMIT $1`, limit)
	if err != nil {
		return err
	}
	var cycleIDs []int64
	for closingRows.Next() {
		var id int64
		if err = closingRows.Scan(&id); err != nil {
			_ = closingRows.Close()
			return err
		}
		cycleIDs = append(cycleIDs, id)
	}
	if err = closingRows.Close(); err != nil {
		return err
	}
	for _, cycleID := range cycleIDs {
		if err = closeCarpoolCycle(ctx, r.db, cycleID, now); err != nil {
			return err
		}
	}
	return nil
}

func closeCarpoolCycle(ctx context.Context, db *sql.DB, cycleID int64, now time.Time) (err error) {
	var termID int64
	if err = db.QueryRowContext(ctx, `SELECT term_id FROM carpool_cycles WHERE id=$1`, cycleID).Scan(&termID); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var userID int64
	var termStatus string
	var termExpiresAt time.Time
	if err = tx.QueryRowContext(ctx, `SELECT user_id,status,expires_at FROM carpool_terms WHERE id=$1 FOR NO KEY UPDATE`, termID).Scan(&userID, &termStatus, &termExpiresAt); err != nil {
		return err
	}
	cycle, err := scanCarpoolCycle(tx.QueryRowContext(ctx, cycleSelect+` WHERE id=$1 AND term_id=$2 FOR UPDATE`, cycleID, termID))
	if err != nil {
		return err
	}
	if cycle.State != domain.CarpoolCycleClosing {
		return tx.Commit()
	}
	var unresolved int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM carpool_billing_requests WHERE cycle_id=$1 AND status IN ('admitted','usage_known','settling','reconcile_required')`, cycleID).Scan(&unresolved); err != nil {
		return err
	}
	if unresolved > 0 {
		return tx.Commit()
	}
	base, boost, manual := cycle.BaseBalanceUSD, cycle.BoostBalanceUSD, cycle.ManualBalanceUSD
	for _, source := range []struct {
		name  string
		value *decimal.Decimal
	}{{domain.CarpoolBucketBoost, &boost}, {domain.CarpoolBucketManual, &manual}} {
		if base.IsNegative() && source.value.IsPositive() {
			offset := decimal.Min(base.Abs(), *source.value)
			base = base.Add(offset)
			*source.value = source.value.Sub(offset)
			prefix := fmt.Sprintf("cycle_close:%d:offset:%s", cycleID, source.name)
			if err = insertLedgerTx(ctx, tx, userID, termID, cycleID, "debt_offset", source.name, offset.Neg(), prefix+":source", nil, nil, nil, nil, nil, nil, "normalize buckets before cycle close", now); err != nil {
				return err
			}
			if err = insertLedgerTx(ctx, tx, userID, termID, cycleID, "debt_offset", domain.CarpoolBucketBase, offset, prefix+":base", nil, nil, nil, nil, nil, nil, "normalize buckets before cycle close", now); err != nil {
				return err
			}
		}
	}
	var carryTargetID, carryBatchID int64
	var carryExpiresAt time.Time
	var carryStatus string
	carryErr := tx.QueryRowContext(ctx, `SELECT initial_target_cycle_id,reset_batch_id,expires_at,status FROM carpool_cycle_carryovers WHERE source_cycle_id=$1 FOR UPDATE`, cycleID).Scan(&carryTargetID, &carryBatchID, &carryExpiresAt, &carryStatus)
	if carryErr != nil && !errors.Is(carryErr, sql.ErrNoRows) {
		return carryErr
	}
	if carryErr == nil && carryStatus == "pending" {
		// Follow consecutive special-reset successors. A natural successor has no
		// carryover edge and therefore ends the carried balance at its boundary.
		for {
			var targetState string
			var targetEndsAt time.Time
			if err = tx.QueryRowContext(ctx, `SELECT state,ends_at FROM carpool_cycles WHERE id=$1 AND term_id=$2 FOR UPDATE`, carryTargetID, termID).Scan(&targetState, &targetEndsAt); err != nil {
				return err
			}
			carryExpiresAt = targetEndsAt
			if targetState == domain.CarpoolCycleActive && now.Before(targetEndsAt) {
				break
			}
			var nextTargetID int64
			if nextErr := tx.QueryRowContext(ctx, `SELECT initial_target_cycle_id FROM carpool_cycle_carryovers WHERE source_cycle_id=$1`, carryTargetID).Scan(&nextTargetID); nextErr != nil {
				if !errors.Is(nextErr, sql.ErrNoRows) {
					return nextErr
				}
				carryTargetID = 0
				break
			}
			carryTargetID = nextTargetID
		}
		if carryTargetID != 0 && termStatus != domain.CarpoolTermTerminated && now.Before(termExpiresAt) && now.Before(carryExpiresAt) {
			if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycles SET boost_balance_usd=boost_balance_usd+$1,manual_balance_usd=manual_balance_usd+$2,updated_at=NOW(),revision=revision+1 WHERE id=$3 AND term_id=$4 AND state='active'`, boost.StringFixed(8), manual.StringFixed(8), carryTargetID, termID); err != nil {
				return err
			}
			batchIDValue := carryBatchID
			for _, part := range []struct {
				name  string
				value decimal.Decimal
			}{{domain.CarpoolBucketBoost, boost}, {domain.CarpoolBucketManual, manual}} {
				if part.value.IsZero() {
					continue
				}
				prefix := fmt.Sprintf("reset_carry:%d:%d:%s", carryBatchID, cycleID, part.name)
				if err = insertLedgerTx(ctx, tx, userID, termID, cycleID, "reset_carry", part.name, part.value.Neg(), prefix+":out", nil, nil, &batchIDValue, nil, nil, nil, "deferred special reset balance transfer out", now); err != nil {
					return err
				}
				if err = insertLedgerTx(ctx, tx, userID, termID, carryTargetID, "reset_carry", part.name, part.value, prefix+":in", nil, nil, &batchIDValue, nil, nil, nil, "deferred special reset balance transfer in", now); err != nil {
					return err
				}
			}
			boost, manual = decimal.Zero, decimal.Zero
			if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycle_carryovers SET status='completed',completed_at=$2 WHERE source_cycle_id=$1 AND status='pending'`, cycleID, now); err != nil {
				return err
			}
		} else if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycle_carryovers SET status='expired',completed_at=$2 WHERE source_cycle_id=$1 AND status='pending'`, cycleID, now); err != nil {
			return err
		}
	}
	for _, part := range []struct {
		name  string
		value *decimal.Decimal
	}{{domain.CarpoolBucketBase, &base}, {domain.CarpoolBucketBoost, &boost}, {domain.CarpoolBucketManual, &manual}} {
		if part.value.IsPositive() {
			amount := part.value.Neg()
			if err = insertLedgerTx(ctx, tx, userID, termID, cycleID, "expiry", part.name, amount, fmt.Sprintf("cycle_expiry:%d:%s", cycleID, part.name), nil, nil, nil, nil, nil, nil, "unused quota expired at cycle close", now); err != nil {
				return err
			}
			*part.value = decimal.Zero
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE carpool_cycles SET base_balance_usd=$1,boost_balance_usd=$2,manual_balance_usd=$3,state='closed',closed_at=$4,updated_at=NOW(),revision=revision+1 WHERE id=$5`, base.StringFixed(8), boost.StringFixed(8), manual.StringFixed(8), now, cycleID); err != nil {
		return err
	}
	return tx.Commit()
}

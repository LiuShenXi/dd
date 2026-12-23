package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Eligibility here is advisory. The voucher transaction locks and rechecks
// the real plan, bindings, keys and term before it consumes a code.
const shopEligibility = `
WITH bindings AS (
 SELECT scope_id,group_id FROM carpool_billing_bindings WHERE user_id=$1
), active_terms AS (
 SELECT DISTINCT ON (t.scope_id) t.scope_id,t.group_id,p.scope_id product,p.code
 FROM carpool_terms t JOIN carpool_plans p ON p.id=t.plan_id
 WHERE t.user_id=$1 AND t.terminated_at IS NULL AND t.status IN ('pending','active') AND t.expires_at>NOW()
 ORDER BY t.scope_id,t.expires_at DESC,t.id DESC
), other_keys AS (
 SELECT k.group_id FROM api_keys k LEFT JOIN groups g ON g.id=k.group_id AND g.deleted_at IS NULL
 WHERE k.user_id=$1 AND k.deleted_at IS NULL
 AND NOT COALESCE(g.platform='anthropic' AND g.subscription_type='subscription' AND g.subscription_quota_mode=$2,FALSE)
 AND NOT EXISTS(SELECT 1 FROM bindings b WHERE b.group_id=k.group_id AND g.subscription_type='standard'
  AND ((b.scope_id=1 AND g.platform='openai') OR (b.scope_id=2 AND g.platform='gemini')))
)
`

const shopBlockedReason = `CASE
 WHEN EXISTS (SELECT 1 FROM active_terms t WHERE (p.scope_id=3 OR t.scope_id=p.scope_id)
  AND (t.product<>p.scope_id OR t.code<>p.code OR t.group_id<>CASE WHEN p.scope_id=3 AND t.scope_id=2 THEN s.gemini_group_id ELSE s.group_id END))
 THEN 'plan'
 WHEN EXISTS (SELECT 1 FROM bindings b WHERE (p.scope_id=3 OR b.scope_id=p.scope_id)
  AND b.group_id<>CASE WHEN p.scope_id=3 AND b.scope_id=2 THEN s.gemini_group_id ELSE s.group_id END)
 THEN 'group'
 WHEN EXISTS (SELECT 1 FROM active_terms t WHERE (p.scope_id=3 OR t.scope_id=p.scope_id)
  AND NOT EXISTS (SELECT 1 FROM bindings b WHERE b.scope_id=t.scope_id AND b.group_id=t.group_id))
 THEN 'group'
 WHEN (NOT EXISTS(SELECT 1 FROM bindings WHERE group_id=g.id)
    OR (p.scope_id=3 AND NOT EXISTS(SELECT 1 FROM bindings WHERE group_id=gg.id)))
  AND EXISTS(SELECT 1 FROM users WHERE id=$1 AND (balance<>0 OR COALESCE(frozen_balance,0)<>0))
 THEN 'balance'
 WHEN EXISTS (SELECT 1 FROM other_keys WHERE group_id IS NULL OR group_id NOT IN (s.group_id,s.gemini_group_id))
 THEN 'group'
 ELSE '' END`

// userID zero is the admin projection, including unconfigured plans.
func (r *CarpoolRepository) ListCarpoolShop(ctx context.Context, userID int64) ([]domain.CarpoolShopListing, error) {
	var args []any
	prefix, reason, filter := "", "''", ""
	if userID > 0 {
		prefix, reason = shopEligibility, shopBlockedReason
		args = []any{userID, domain.SubscriptionQuotaModeTerm}
		filter = ` AND s.buy_url<>'' AND g.id IS NOT NULL AND (p.scope_id<>3 OR gg.id IS NOT NULL)`
	}
	rows, err := r.db.QueryContext(ctx, prefix+`
	 SELECT p.scope_id,p.id,p.code,p.name,p.list_price_cny::text,p.weekly_quota_usd::text,
	   p.duration_days,p.boost_count,COALESCE(s.buy_url,''),COALESCE(s.group_id,0),COALESCE(s.gemini_group_id,0),`+reason+`
	 FROM (SELECT DISTINCT ON (scope_id,code) * FROM carpool_plans ORDER BY scope_id,code,version DESC,id DESC) p
	 LEFT JOIN carpool_shop_listings s ON s.plan_id=p.id
	 LEFT JOIN groups g ON g.id=s.group_id AND g.deleted_at IS NULL AND g.status='active'
	   AND g.platform=CASE WHEN p.scope_id=2 THEN 'gemini' ELSE 'openai' END AND g.subscription_type='standard'
	 LEFT JOIN groups gg ON gg.id=s.gemini_group_id AND gg.deleted_at IS NULL AND gg.status='active'
	   AND gg.platform='gemini' AND gg.subscription_type='standard'
	 WHERE p.enabled AND p.archived_at IS NULL`+filter+` ORDER BY p.scope_id,p.list_price_cny,p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.CarpoolShopListing, 0)
	for rows.Next() {
		var item domain.CarpoolShopListing
		if err = rows.Scan(&item.ScopeID, &item.PlanID, &item.Code, &item.Name, &item.PriceCNY, &item.WeeklyQuotaUSD,
			&item.DurationDays, &item.BoostCount, &item.BuyURL, &item.GroupID, &item.GeminiGroupID, &item.BlockedReason); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Lock the exact plan version before an admin can publish or issue against it.
func validateShopGroupsTx(ctx context.Context, tx *sql.Tx, planID int64, groups domain.CarpoolShopGroups) error {
	var scope int64
	err := tx.QueryRowContext(ctx, `SELECT scope_id FROM carpool_plans p WHERE id=$1 AND enabled AND archived_at IS NULL
	 AND NOT EXISTS(SELECT 1 FROM carpool_plans n WHERE n.scope_id=p.scope_id AND n.code=p.code AND n.version>p.version)
	 FOR SHARE`, planID).Scan(&scope)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrCarpoolShopChanged
	}
	if err != nil {
		return err
	}
	if !domain.ValidCarpoolPlanScope(scope) || groups.GroupID <= 0 ||
		(scope == domain.CarpoolDualScopeID) != (groups.GeminiGroupID > 0) || groups.GeminiGroupID == groups.GroupID {
		return service.ErrCarpoolInvalidRelationship
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,platform FROM groups WHERE id IN ($1,$2)
	 AND status='active' AND deleted_at IS NULL AND subscription_type='standard' ORDER BY id FOR SHARE`, groups.GroupID, groups.GeminiGroupID)
	if err != nil {
		return err
	}
	defer rows.Close()
	platforms := make(map[int64]string, 2)
	for rows.Next() {
		var id int64
		var platform string
		if err = rows.Scan(&id, &platform); err != nil {
			return err
		}
		platforms[id] = platform
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if scope == domain.CarpoolDualScopeID {
		if platforms[groups.GeminiGroupID] != service.PlatformGemini {
			return service.ErrCarpoolInvalidRelationship
		}
		scope = domain.CarpoolGlobalScopeID
	}
	if platforms[groups.GroupID] != domain.CarpoolPlatform(scope) {
		return service.ErrCarpoolInvalidRelationship
	}
	return nil
}

func (r *CarpoolRepository) SaveCarpoolListing(ctx context.Context, actorID, planID int64, input service.CarpoolListingInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = validateShopGroupsTx(ctx, tx, planID, input.CarpoolShopGroups); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO carpool_shop_listings(plan_id,group_id,gemini_group_id,buy_url,updated_by)
	 VALUES ($1,$2,$3,$4,$5) ON CONFLICT (plan_id) DO UPDATE SET group_id=EXCLUDED.group_id,gemini_group_id=EXCLUDED.gemini_group_id,
	 buy_url=EXCLUDED.buy_url,updated_by=EXCLUDED.updated_by,updated_at=clock_timestamp()`, planID, input.GroupID, input.GeminiGroupID, input.BuyURL, actorID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *CarpoolRepository) IssueCarpoolVouchers(ctx context.Context, actorID int64, input service.CarpoolVoucherInput, codes []domain.CarpoolVoucherDigest) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = validateShopGroupsTx(ctx, tx, input.PlanID, input.CarpoolShopGroups); err != nil {
		return err
	}
	var saved domain.CarpoolShopGroups
	err = tx.QueryRowContext(ctx, `SELECT group_id,gemini_group_id FROM carpool_shop_listings WHERE plan_id=$1 FOR SHARE`, input.PlanID).Scan(&saved.GroupID, &saved.GeminiGroupID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && saved != input.CarpoolShopGroups) {
		return service.ErrCarpoolShopChanged
	}
	if err != nil {
		return err
	}
	hashes, hints := make([]string, len(codes)), make([]string, len(codes))
	for i, code := range codes {
		hashes[i], hints[i] = code.Hash, code.Hint
	}
	_, err = tx.ExecContext(ctx, `
	 INSERT INTO carpool_vouchers (code_hash,code_hint,plan_id,group_id,gemini_group_id,created_by,expires_at)
	 SELECT hash,hint,$1,$2,$3,$4,NOW()+NULLIF($5::int,0)*interval '24 hours'
	 FROM unnest($6::text[],$7::text[]) AS codes(hash,hint)`,
		input.PlanID, saved.GroupID, saved.GeminiGroupID, actorID, input.ExpiresInDays, pq.Array(hashes), pq.Array(hints))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *CarpoolRepository) ListCarpoolVouchers(ctx context.Context, planID, beforeID int64) ([]domain.CarpoolVoucherRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
	 SELECT v.id,v.plan_id,p.scope_id,p.name,v.code_hint,
	 CASE WHEN v.used_at IS NOT NULL THEN 'used' WHEN v.revoked_at IS NOT NULL THEN 'revoked'
	      WHEN v.expires_at<=NOW() THEN 'expired' ELSE 'unused' END,
	 v.created_at,v.expires_at,v.used_by,v.used_at
	 FROM carpool_vouchers v JOIN carpool_plans p ON p.id=v.plan_id
	 WHERE ($1::bigint=0 OR v.plan_id=$1) AND ($2::bigint=0 OR v.id<$2) ORDER BY v.id DESC LIMIT 100`, planID, beforeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.CarpoolVoucherRecord, 0)
	for rows.Next() {
		var item domain.CarpoolVoucherRecord
		if err = rows.Scan(&item.ID, &item.PlanID, &item.ScopeID, &item.PlanName, &item.CodeHint, &item.Status, &item.CreatedAt, &item.ExpiresAt, &item.UsedBy, &item.UsedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *CarpoolRepository) RevokeCarpoolVoucher(ctx context.Context, actorID, id int64) error {
	res, err := r.db.ExecContext(ctx, `UPDATE carpool_vouchers SET revoked_at=clock_timestamp(),revoked_by=$2
	 WHERE id=$1 AND used_at IS NULL AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>clock_timestamp())`, id, actorID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return service.ErrCarpoolVoucherInvalid
	}
	return err
}

func (r *CarpoolRepository) RecentCarpoolRedemptions(ctx context.Context, userID int64) ([]domain.CarpoolRedemption, error) {
	rows, err := r.db.QueryContext(ctx, `
 SELECT code_hint, used_at, result FROM carpool_vouchers
 WHERE used_by = $1 ORDER BY used_at DESC, id DESC LIMIT 10`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recent := make([]domain.CarpoolRedemption, 0, 10)
	for rows.Next() {
		var item domain.CarpoolRedemption
		var raw []byte
		if err := rows.Scan(&item.CodeHint, &item.UsedAt, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item.CarpoolVoucherResult); err != nil {
			return nil, err
		}
		recent = append(recent, item)
	}
	return recent, rows.Err()
}

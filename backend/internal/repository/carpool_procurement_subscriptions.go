package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// A dual listing and both its legs carry the same full sticker price. This
// projection includes only the GPT leg and assigns it half the shared price.
func procurementGPTPrice(price float64, dual bool) float64 {
	if dual {
		return price / 2
	}
	return price
}

func procurementConcurrency(limit int, plan service.ProcurementPlan) int {
	if limit > 0 {
		return limit
	}
	scope := domain.CarpoolGlobalScopeID
	if plan.Dual {
		scope = domain.CarpoolDualScopeID
	}
	return domain.DefaultCarpoolConcurrency(scope, plan.Code)
}

// Select the newest version before filtering disabled/archived plans. A pool
// may still serve older contracts after its original listing disappeared.
func procurementCatalog(ctx context.Context, tx *sql.Tx, p *service.ProcurementSnapshot) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id,COALESCE(g.id,0),p.code,p.name,p.scope_id=$2,p.list_price_cny,
		       p.weekly_quota_usd,p.duration_days,p.cycle_days,p.boost_count,p.boost_ratio,p.default_concurrency
		FROM (SELECT DISTINCT ON (scope_id,code) * FROM carpool_plans WHERE scope_id IN ($1,$2)
		      ORDER BY scope_id,code,version DESC,id DESC) p
		LEFT JOIN carpool_shop_listings s ON s.plan_id=p.id
		LEFT JOIN groups g ON g.id=s.group_id AND g.platform='openai' AND g.subscription_type='standard'
		  AND g.deleted_at IS NULL AND g.status='active'
		WHERE p.enabled AND p.archived_at IS NULL
		ORDER BY p.scope_id,p.list_price_cny,p.id`, domain.CarpoolGlobalScopeID, domain.CarpoolDualScopeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var listed []int64
	for rows.Next() {
		var plan service.ProcurementPlan
		if err := rows.Scan(&plan.PlanID, &plan.GroupID, &plan.Code, &plan.Name, &plan.Dual,
			&plan.PriceCNY, &plan.WeeklyQuota, &plan.DurationDays, &plan.CycleDays,
			&plan.BoostCount, &plan.BoostRatio, &plan.Concurrency); err != nil {
			return nil, err
		}
		if plan.GroupID != 0 {
			listed = append(listed, plan.GroupID)
		}
		if p.GroupID == 0 || p.GroupID == plan.GroupID {
			plan.PriceCNY = procurementGPTPrice(plan.PriceCNY, plan.Dual)
			plan.Concurrency = procurementConcurrency(plan.Concurrency, plan)
			p.Plans = append(p.Plans, plan)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	groups, err := tx.QueryContext(ctx, `
		SELECT g.id,g.name FROM groups g WHERE g.id=ANY($1::bigint[])
		   OR g.id IN (SELECT t.group_id FROM carpool_terms t WHERE t.scope_id=1
		       AND LEAST(t.expires_at,t.terminated_at)>GREATEST(t.starts_at,$2::timestamptz))
		ORDER BY g.id`, pq.Array(listed), p.SampleStart)
	if err != nil {
		return nil, err
	}
	defer groups.Close()
	var ids []int64
	for groups.Next() {
		var group service.ProcurementGroup
		if err := groups.Scan(&group.ID, &group.Name); err != nil {
			return nil, err
		}
		p.Groups = append(p.Groups, group)
		if p.GroupID == 0 || p.GroupID == group.ID {
			ids = append(ids, group.ID)
		}
	}
	if err := groups.Err(); err != nil {
		return nil, err
	}
	if p.GroupID != 0 && len(ids) == 0 {
		return nil, service.ErrCarpoolNotFound
	}
	return ids, nil
}

// Use the frozen contract rather than today's catalog. Looking up a balance
// must not activate a missing cycle or trigger a reset. Ended contracts stay
// in the last week's observations, even after an early termination.
func procurementSubscriptions(ctx context.Context, tx *sql.Tx, p *service.ProcurementSnapshot) (map[int64]int, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT t.id,t.user_id,t.plan_id,t.group_id,t.plan_snapshot,d.gpt_term_id IS NOT NULL,
		       t.starts_at,LEAST(t.expires_at,t.terminated_at),t.history_complete,t.statistics_since,
		       t.boost_granted-t.boost_used,
		       COALESCE(CASE WHEN t.starts_at<=stamp.at AND stamp.at<LEAST(t.expires_at,t.terminated_at)
		          THEN CASE WHEN d.gpt_term_id IS NULL THEN u.concurrency ELSE u.dual_carpool_concurrency END END,-1),
		       CASE WHEN c.ends_at<LEAST(t.expires_at,t.terminated_at) THEN c.ends_at END,
		       CASE WHEN c.state='active' AND t.starts_at<=stamp.at AND stamp.at<LEAST(t.expires_at,t.terminated_at)
		            THEN (`+carpoolAvailableSQL+`)::float8 END
		FROM carpool_terms t CROSS JOIN (SELECT now() AS at) stamp
		LEFT JOIN users u ON u.id=t.user_id
		LEFT JOIN carpool_dual_terms d ON d.gpt_term_id=t.id
		LEFT JOIN carpool_cycles c ON c.term_id=t.id AND c.state IN ('active','scheduled')
		  AND c.starts_at<=GREATEST(t.starts_at,stamp.at) AND c.ends_at>GREATEST(t.starts_at,stamp.at)
		WHERE t.scope_id=1 AND ($1::bigint=0 OR t.group_id=$1)
		  AND LEAST(t.expires_at,t.terminated_at)>GREATEST(t.starts_at,stamp.at-interval '168 hours')
		ORDER BY t.starts_at,t.id`, p.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := make(map[int64]int)
	index := make(map[int64]int)
	for rows.Next() {
		var sub service.ProcurementSubscription
		var termID, userID int64
		var raw []byte
		var since *time.Time
		if err := rows.Scan(&termID, &userID, &sub.PlanID, &sub.GroupID, &raw, &sub.Dual,
			&sub.StartsAt, &sub.ExpiresAt, &sub.HistoryComplete, &since,
			&sub.BoostRemaining, &sub.Concurrency, &sub.NextResetAt, &sub.Remaining); err != nil {
			return nil, err
		}
		var snapshot domain.CarpoolPlanSnapshot
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return nil, err
		}
		sub.Code, sub.Name = snapshot.Code, snapshot.Name
		// A current GPT user's explicit zero means unlimited concurrency.
		if sub.Concurrency < 0 {
			sub.Concurrency = procurementConcurrency(snapshot.DefaultConcurrency, sub.ProcurementPlan)
		}
		sub.PriceCNY = procurementGPTPrice(snapshot.ListPriceCNY.InexactFloat64(), sub.Dual)
		sub.WeeklyQuota = snapshot.WeeklyQuotaUSD.InexactFloat64()
		sub.DurationDays, sub.CycleDays = snapshot.DurationDays, snapshot.CycleDays
		sub.BoostCount, sub.BoostRatio = snapshot.BoostCount, snapshot.BoostRatio.InexactFloat64()
		if sub.ExpiresAt.After(p.AsOf) {
			sub.BoostRemaining = max(0, sub.BoostCount+sub.BoostRemaining)
		} else {
			sub.BoostRemaining = 0
			sub.NextResetAt = nil
		}
		start := p.AsOf.Add(-168 * time.Hour)
		if start.Before(sub.StartsAt) {
			start = sub.StartsAt
		}
		if since != nil {
			sub.HistoryComplete = !since.After(start)
			if since.After(start) {
				start = *since
			}
		}
		end := p.AsOf
		if sub.ExpiresAt.Before(end) {
			end = sub.ExpiresAt
		}
		sub.ObservedHours = max(0, end.Sub(start).Hours())
		if _, ok := members[userID]; !ok {
			members[userID] = len(members) + 1
		}
		sub.Member = members[userID]
		index[termID] = len(p.Subscriptions)
		p.Subscriptions = append(p.Subscriptions, sub)
	}
	return index, rows.Err()
}

// These means seed manual scenarios only. The live forecast receives all
// frozen rates and dates individually, including already scheduled renewals.
func procurementDefaults(p *service.ProcurementSnapshot) {
	var count int
	add := func(plan service.ProcurementPlan) {
		count++
		p.PriceCNY += plan.PriceCNY
		p.WeeklyQuota += plan.WeeklyQuota
		p.DurationDays += float64(plan.DurationDays)
		p.BoostCount += float64(plan.BoostCount)
		p.BoostRatio += plan.BoostRatio
	}
	active := make(map[int]bool)
	for _, sub := range p.Subscriptions {
		if !sub.StartsAt.After(p.AsOf) && sub.ExpiresAt.After(p.AsOf) {
			active[sub.Member] = true
			add(sub.ProcurementPlan)
		}
	}
	p.ActiveUsers = len(active)
	if count == 0 {
		for _, plan := range p.Plans {
			add(plan)
		}
	}
	if count > 0 {
		p.PriceCNY /= float64(count)
		p.WeeklyQuota /= float64(count)
		p.DurationDays /= float64(count)
		p.BoostCount /= float64(count)
		p.BoostRatio /= float64(count)
	}
}

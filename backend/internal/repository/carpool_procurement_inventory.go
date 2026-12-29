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

// Keep one row per GPT account. Aggregate bindings before filtering the pool
// so a single-group view still knows which other groups can draw on it.
// Linked Spark rows share a credential and must never become extra stock.
func procurementInventory(ctx context.Context, tx *sql.Tx, groupIDs []int64, now time.Time) ([]service.ProcurementAccount, []service.ProcurementLifecycle, error) {
	accounts := make([]service.ProcurementAccount, 0)
	lifecycle := make([]service.ProcurementLifecycle, 0)
	if len(groupIDs) == 0 {
		return accounts, lifecycle, nil
	}
	rows, err := tx.QueryContext(ctx, `
		WITH bindings AS (
			SELECT ag.account_id, array_agg(DISTINCT ag.group_id ORDER BY ag.group_id) AS group_ids
			  FROM account_groups ag
			  JOIN groups g ON g.id = ag.group_id AND g.status='active' AND g.deleted_at IS NULL
			 GROUP BY ag.account_id
			HAVING bool_or(ag.group_id = ANY($1::bigint[]))
		)
		SELECT a.id, b.group_ids, a.platform, a.type, a.status, a.schedulable, a.concurrency,
		       a.created_at, a.updated_at, a.deleted_at, a.expires_at, a.overload_until, a.rate_limit_reset_at, a.temp_unschedulable_until,
		       COALESCE(a.credentials->>'plan_type', ''), COALESCE(a.credentials->>'subscription_expires_at', ''),
		       (SELECT COALESCE(jsonb_object_agg(key, value), '{}'::jsonb)
		          FROM jsonb_each(CASE WHEN jsonb_typeof(a.extra) = 'object' THEN a.extra ELSE '{}'::jsonb END)
		         WHERE key IN (
		             'codex_usage_updated_at',
		             'codex_5h_used_percent','codex_5h_window_minutes','codex_5h_reset_after_seconds','codex_5h_reset_at',
		             'codex_7d_used_percent','codex_7d_window_minutes','codex_7d_reset_after_seconds','codex_7d_reset_at',
		             'auto_pause_5h_threshold','auto_pause_5h_disabled','auto_pause_7d_threshold','auto_pause_7d_disabled',
		             'quota_limit','quota_used','quota_reset_timezone',
		             'quota_daily_limit','quota_daily_used','quota_daily_start','quota_daily_reset_mode','quota_daily_reset_hour',
		             'quota_weekly_limit','quota_weekly_used','quota_weekly_start','quota_weekly_reset_mode',
		             'quota_weekly_reset_day','quota_weekly_reset_hour'
		         )),
		       (SELECT MIN(u.created_at) FROM usage_logs u WHERE u.account_id=a.id AND u.created_at <= $2),
		       GREATEST(a.last_used_at, (SELECT MAX(u.created_at) FROM usage_logs u WHERE u.account_id=a.id AND u.created_at <= $2))
		  FROM accounts a
		  LEFT JOIN bindings b ON a.id = b.account_id
		 WHERE a.platform='openai'
		   AND (a.deleted_at IS NULL OR a.deleted_at >= $2::timestamptz - interval '28 days')
		   -- Soft deletion can remove the binding. Recover historical attribution
		   -- only for deleted accounts with actual usage in this exact pool.
		   AND (b.account_id IS NOT NULL OR (a.deleted_at IS NOT NULL AND EXISTS (
		       SELECT 1 FROM usage_logs u WHERE u.account_id=a.id AND u.group_id=ANY($1::bigint[])
		           AND u.created_at BETWEEN $2::timestamptz - interval '28 days' AND $2)))
		   AND a.parent_account_id IS NULL AND a.quota_dimension='global'
		 ORDER BY a.id`, pq.Array(groupIDs), now)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	var weeks, hours []time.Time
	indices := make(map[int64]int)
	for rows.Next() {
		var a service.Account
		var first, deleted *time.Time
		var updated time.Time
		var plan, subExpiry string
		var extra []byte
		if err := rows.Scan(&a.ID, pq.Array(&a.GroupIDs), &a.Platform, &a.Type, &a.Status, &a.Schedulable, &a.Concurrency,
			&a.CreatedAt, &updated, &deleted, &a.ExpiresAt, &a.OverloadUntil, &a.RateLimitResetAt, &a.TempUnschedulableUntil,
			&plan, &subExpiry, &extra, &first, &a.LastUsedAt); err != nil {
			return nil, nil, err
		}
		a.Credentials = map[string]any{"plan_type": plan, "subscription_expires_at": subExpiry}
		if err := json.Unmarshal(extra, &a.Extra); err != nil {
			return nil, nil, err
		}
		p := service.NewProcurementAccount(&a, first, now)
		lifecycle = append(lifecycle, procurementLifetime(p, a.Status, updated, deleted, now))
		if deleted != nil {
			continue
		}
		accounts = append(accounts, p)
		weekly, fiveHour := p.UsageStarts(now)
		indices[p.ID] = len(accounts) - 1
		ids = append(ids, p.ID)
		weeks = append(weeks, weekly)
		hours = append(hours, fiveHour)
	}
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return accounts, lifecycle, err
	}

	// Match GetAccountWindowStats on creation time for quota estimation. For
	// demand, use admission time and the term's frozen group as in the roster.
	// An ordinary user in the same group is still competing demand. Accounts
	// with no observed quota can contribute cost but keep their balance null.
	costs, err := tx.QueryContext(ctx, `
		WITH ledger AS (
			SELECT w.id, w.weekly, w.five_hour, u.created_at,
			       COALESCE(u.carpool_admitted_at, u.created_at) AS stamp,
			       COALESCE(u.account_stats_cost, u.total_cost) * COALESCE(u.account_rate_multiplier, 1) AS cost,
			       t.id IS NOT NULL AS in_cohort
			  FROM unnest($1::bigint[], $2::timestamptz[], $3::timestamptz[]) AS w(id, weekly, five_hour)
			  JOIN usage_logs u ON u.account_id=w.id
			   AND u.created_at >= $4::timestamptz - interval '168 hours' AND u.created_at <= $4
			  LEFT JOIN carpool_terms t ON t.id=u.carpool_term_id AND t.user_id=u.user_id
			   AND t.scope_id=$5 AND t.group_id=ANY($6::bigint[])
			   AND COALESCE(u.carpool_admitted_at,u.created_at) >= t.starts_at
			   AND COALESCE(u.carpool_admitted_at,u.created_at) < LEAST(t.expires_at,t.terminated_at,$4)
		)
		SELECT id,
		       COALESCE(SUM(cost) FILTER (WHERE created_at >= weekly), 0),
		       COALESCE(SUM(cost) FILTER (WHERE created_at >= five_hour), 0),
		       COALESCE(SUM(cost) FILTER (WHERE in_cohort AND stamp >= $4 - interval '24 hours'), 0),
		       COALESCE(SUM(cost) FILTER (WHERE in_cohort AND stamp >= $4 - interval '168 hours'), 0),
		       COALESCE(SUM(cost) FILTER (WHERE NOT in_cohort AND stamp >= $4 - interval '24 hours' AND stamp < $4), 0),
		       COALESCE(SUM(cost) FILTER (WHERE NOT in_cohort AND stamp >= $4 - interval '168 hours' AND stamp < $4), 0)
		  FROM ledger GROUP BY id`, pq.Array(ids), pq.Array(weeks), pq.Array(hours), now,
		domain.CarpoolGlobalScopeID, pq.Array(groupIDs))
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = costs.Close() }()
	for costs.Next() {
		var id int64
		var weekly, fiveHour, selected24H, selected7D, other24H, other7D float64
		if err := costs.Scan(&id, &weekly, &fiveHour, &selected24H, &selected7D, &other24H, &other7D); err != nil {
			return nil, nil, err
		}
		p := &accounts[indices[id]]
		p.EstimateQuotas(weekly, fiveHour)
		p.SelectedCost24H, p.SelectedCost7D = selected24H, selected7D
		p.OtherCost24H, p.OtherCost7D = other24H, other7D
	}
	return accounts, lifecycle, costs.Err()
}

// Error transitions turn off scheduling and update the record. The update
// timestamp bounds the failure time, it is not a probe or confirmation that
// credentials were revoked. Count neither ordinary deletions nor expiry as
// failures. Do not extrapolate censored observations beyond their known end.
func procurementLifetime(p service.ProcurementAccount, status string, updated time.Time, deleted *time.Time, now time.Time) service.ProcurementLifecycle {
	s := service.ProcurementLifecycle{
		ID: p.ID, Kind: p.Kind, CreatedAt: p.CreatedAt,
		FirstUsedAt: p.FirstUsedAt, LastUsedAt: p.LastUsedAt, EndedAt: deleted,
	}
	if expires := p.ExpiresAt; expires != nil && !expires.After(now) && (s.EndedAt == nil || expires.Before(*s.EndedAt)) {
		s.EndedAt = expires
	}
	if status != service.StatusActive && !updated.After(now) && (s.EndedAt == nil || !updated.After(*s.EndedAt)) {
		s.EndedAt = &updated
		s.Failed = status == service.StatusError
	}
	return s
}

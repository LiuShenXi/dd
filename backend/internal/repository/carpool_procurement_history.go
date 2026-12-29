package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// A renewal starts at the exact previous expiry. Follow the same member in
// this group across price changes and tier switches. A lapse followed by
// reactivation is a new arrival. Preserve the boundary predecessor so the
// first day of the sample does not turn a renewal into an arrival.
const procurementHistorySQL = `
WITH periods AS (
	SELECT t.id,t.user_id,t.group_id,COALESCE(t.plan_snapshot->>'code','') AS code,
	       d.gpt_term_id IS NOT NULL AS dual,t.starts_at,t.expires_at,
	       LEAST(t.expires_at,t.terminated_at) AS ends_at,t.history_complete,t.statistics_since
	  FROM carpool_terms t
	  LEFT JOIN carpool_dual_terms d ON d.gpt_term_id=t.id
	 WHERE t.scope_id=1 AND ($1::bigint=0 OR t.group_id=$1)
	   AND t.starts_at<$3::timestamptz AND LEAST(t.expires_at,t.terminated_at)>t.starts_at
	   AND LEAST(t.expires_at,t.terminated_at)>=$2::timestamptz
)
SELECT id,user_id,group_id,code,dual,starts_at,ends_at,history_complete,statistics_since,
       ends_at=expires_at AND expires_at<$3 AS expired,
       COALESCE(LEAD(starts_at) OVER w=expires_at,false) AS renewed,
       starts_at>=$2 AND (LAG(ends_at) OVER w IS DISTINCT FROM starts_at) AS joined
FROM periods
WINDOW w AS (PARTITION BY user_id,group_id ORDER BY starts_at,id)
ORDER BY starts_at,id`

// An anonymous trace is aligned to the same 28 calendar days as Hours.
// Missing observations and zero usage are distinct: the latter has positive
// exposure. Never send user IDs or term IDs to the planner.
func procurementHistory(ctx context.Context, tx *sql.Tx, p *service.ProcurementSnapshot) (map[int64]*service.ProcurementTrace, [service.ProcurementDays]float64, error) {
	var days [service.ProcurementDays]float64
	rows, err := tx.QueryContext(ctx, procurementHistorySQL, p.GroupID, p.SampleStart, p.SampleEnd)
	if err != nil {
		return nil, days, err
	}
	defer rows.Close()
	type tier struct {
		group int64
		code  string
		dual  bool
	}
	byTier := make(map[tier]int)
	byMember := make(map[[2]int64]*service.ProcurementTrace)
	byTerm := make(map[int64]*service.ProcurementTrace)
	users := make(map[int64]bool)
	p.HistoryComplete = true
	for rows.Next() {
		var term, user int64
		var key tier
		var start, end time.Time
		var since *time.Time
		var complete, expired, renewed, joined bool
		if err := rows.Scan(&term, &user, &key.group, &key.code, &key.dual,
			&start, &end, &complete, &since, &expired, &renewed, &joined); err != nil {
			return nil, days, err
		}
		idx, found := byTier[key]
		if !found {
			idx = len(p.Growth)
			byTier[key] = idx
			p.Growth = append(p.Growth, service.ProcurementGrowth{
				GroupID: key.group, Code: key.code, Dual: key.dual, Days: service.ProcurementDays,
			})
		}
		stats := &p.Growth[idx]
		if expired {
			stats.Expired++
			if renewed {
				stats.Renewed++
			}
		}
		if joined {
			stats.Joined++
		}

		if !end.After(p.SampleStart) {
			continue
		}
		users[user] = true
		first := max(0, start.Sub(p.SampleStart).Hours())
		last := min(float64(len(p.Hours)), end.Sub(p.SampleStart).Hours())
		for day := int(first) / 24; float64(day*24) < last; day++ {
			days[day] += (min(last, float64(day*24+24)) - max(first, float64(day*24))) / 24
		}
		if since != nil {
			available := since.Sub(p.SampleStart).Hours()
			complete = available <= first
			first = max(first, available)
		}
		p.HistoryComplete = p.HistoryComplete && complete
		if (!complete && since == nil) || first >= last {
			continue
		}
		member := [2]int64{key.group, user}
		trace := byMember[member]
		if trace == nil {
			trace = &service.ProcurementTrace{GroupID: key.group}
			byMember[member] = trace
			p.Traces = append(p.Traces, trace)
		}
		byTerm[term] = trace
		for h := int(first); float64(h) < last; h++ {
			covered := min(last, float64(h+1)) - max(first, float64(h))
			trace.Coverage[h] = min(1, trace.Coverage[h]+covered)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, days, err
	}
	p.SampleUsers = len(users)
	for _, exposure := range days {
		if exposure > 0 {
			p.SampleDays++
			p.PersonDays += exposure
		}
	}
	p.HistoryComplete = p.HistoryComplete && p.SampleDays == service.ProcurementDays
	return byTerm, days, nil
}

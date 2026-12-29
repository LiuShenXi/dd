package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Use one snapshot and transaction timestamp for demand, sales and inventory.
// A group ID of zero selects the union of all GPT carpool groups.
func (r *CarpoolRepository) ProcurementSnapshot(ctx context.Context, groupID int64) (*service.ProcurementSnapshot, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	p := &service.ProcurementSnapshot{
		ProfileType: "gpt_carpool", GroupID: groupID,
		Groups: []service.ProcurementGroup{}, Plans: []service.ProcurementPlan{},
		Subscriptions: []service.ProcurementSubscription{}, Accounts: []service.ProcurementAccount{},
		Traces: []*service.ProcurementTrace{}, Growth: []service.ProcurementGrowth{},
		Lifecycle: []service.ProcurementLifecycle{},
	}
	if err := tx.QueryRowContext(ctx, "SELECT now()").Scan(&p.AsOf); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(domain.CarpoolTimezone)
	if err != nil {
		return nil, err
	}
	p.AsOf = p.AsOf.In(loc)
	p.SampleEnd = time.Date(p.AsOf.Year(), p.AsOf.Month(), p.AsOf.Day(), 0, 0, 0, 0, loc)
	p.SampleStart = p.SampleEnd.AddDate(0, 0, -service.ProcurementDays)
	groupIDs, err := procurementCatalog(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	index, err := procurementSubscriptions(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	procurementDefaults(p)
	if err := procurementDemand(ctx, tx, p, index); err != nil {
		return nil, err
	}
	if len(groupIDs) > 0 {
		p.Accounts, p.Lifecycle, err = procurementInventory(ctx, tx, groupIDs, p.AsOf)
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return p, nil
}

// Include every GPT term in the selected pool regardless of code, listing,
// price or frozen allowance. The Gemini leg of a dual term has scope 2.
const procurementTermsSQL = `
WITH terms AS (
	SELECT t.id, t.user_id, GREATEST(t.starts_at,$2::timestamptz) AS start_at,
	       LEAST(t.expires_at,t.terminated_at,now()) AS end_at
	FROM carpool_terms t
	WHERE t.scope_id=1 AND ($1::bigint=0 OR t.group_id=$1)
	  AND t.starts_at<now() AND LEAST(t.expires_at,t.terminated_at)>GREATEST($2,t.starts_at)
)`

// Read usage logs once. Historical debits use minute buckets for the sliding
// peaks. Live debits use hourly buckets per contract, ending exactly at now().
// Occupancy crosses admission boundaries and is clipped to each window.
const procurementUsageSQL = procurementTermsSQL + `
, periods(live,lo,hi) AS (
	VALUES (false,$2::timestamptz,$3::timestamptz),
	       (true,now()-interval '168 hours',now())
), requests AS (
	SELECT t.id,COALESCE(u.carpool_admitted_at,u.created_at) AS stamp,u.actual_cost,
	       GREATEST(0,u.duration_ms) * interval '1 millisecond' AS elapsed
	FROM terms t JOIN usage_logs u ON u.carpool_term_id=t.id AND u.user_id=t.user_id
	WHERE COALESCE(u.carpool_admitted_at,u.created_at)>=t.start_at
	  AND COALESCE(u.carpool_admitted_at,u.created_at)<t.end_at
)
SELECT live, id,
       CASE WHEN live THEN FLOOR(EXTRACT(EPOCH FROM stamp-lo)/3600)::int*60
            ELSE FLOOR(EXTRACT(EPOCH FROM stamp-lo)/60)::int END,
       COUNT(*), SUM(actual_cost), 0
FROM requests JOIN periods ON stamp>=lo AND stamp<hi GROUP BY 1,2,3
UNION ALL
SELECT live, CASE WHEN live THEN 0 ELSE id END, FLOOR(EXTRACT(EPOCH FROM tick-lo)/60)::int, 0, 0,
       SUM(EXTRACT(EPOCH FROM LEAST(tick+interval '15 minutes',stamp+elapsed) - GREATEST(tick,stamp))) / 900
FROM requests JOIN periods ON stamp<hi AND stamp+elapsed>lo
CROSS JOIN LATERAL generate_series(date_bin('15 minutes', GREATEST(stamp,lo), lo),
    LEAST(stamp+elapsed,hi)-interval '1 microsecond',interval '15 minutes') AS tick
WHERE elapsed>interval '0' GROUP BY 1,2,3`

func procurementDemand(ctx context.Context, tx *sql.Tx, p *service.ProcurementSnapshot, index map[int64]int) error {
	traces, days, err := procurementHistory(ctx, tx, p)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, procurementUsageSQL, p.GroupID, p.SampleStart, p.SampleEnd)
	if err != nil {
		return err
	}
	defer rows.Close()
	minutes := make([]float64, len(p.Hours)*60)
	// Maxima cannot be summed across users: first reconstruct each
	// simultaneous 15-minute interval, then take the highest per hour.
	occupancy := make([]float64, len(p.Hours)*4)
	for rows.Next() {
		var live bool
		var minute int
		var termID, count int64
		var debit, busy float64
		if err := rows.Scan(&live, &termID, &minute, &count, &debit, &busy); err != nil {
			return err
		}
		if live {
			if minute < 0 || minute >= len(p.RecentHours)*60 {
				return errors.New("procurement aggregate outside recent window")
			}
			hour := &p.RecentHours[minute/60]
			hour.Demand += debit
			hour.Concurrency = max(hour.Concurrency, busy)
			if count != 0 {
				i, ok := index[termID]
				if !ok {
					return errors.New("procurement request missing subscription")
				}
				p.Usage7D += debit
				p.Subscriptions[i].Usage7D += debit
				if minute/60 >= len(p.RecentHours)-24 {
					p.Usage24H += debit
					p.Subscriptions[i].Usage24H += debit
				}
			}
			continue
		}
		if minute < 0 || minute >= len(minutes) || minute/1440 >= len(days) {
			return errors.New("procurement aggregate outside sample window")
		}
		p.Requests += count
		if trace := traces[termID]; trace != nil && trace.Coverage[minute/60] > 0 {
			trace.Demand[minute/60] += debit
			trace.Quarters[minute/15] += busy
			trace.Concurrency[minute/60] = max(trace.Concurrency[minute/60], trace.Quarters[minute/15])
		}
		exposure := days[minute/1440]
		if exposure > 0 {
			minutes[minute] += debit / exposure
			hour := &p.Hours[minute/60]
			hour.Demand += debit / exposure
			occupancy[minute/15] += busy
			hour.Concurrency = max(hour.Concurrency, occupancy[minute/15]/exposure)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	p.Peak5H = procurementPeak(minutes, 5*60)
	p.Peak24H = procurementPeak(minutes, 24*60)
	return nil
}

func procurementPeak(minutes []float64, width int) float64 {
	var sum, peak float64
	for i, v := range minutes {
		sum += v
		if i >= width {
			sum -= minutes[i-width]
		}
		if i+1 >= width {
			peak = max(peak, sum)
		}
	}
	return peak
}

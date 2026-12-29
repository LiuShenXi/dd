//go:build unit

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestProcurementMinuteWindows(t *testing.T) {
	// A request exactly five hours later falls outside the first window.
	minutes := make([]float64, 2*1440)
	minutes[59], minutes[358], minutes[359], minutes[1499] = 20, 8, 10, 11
	require.Equal(t, 28.0, procurementPeak(minutes, 300))
	require.Equal(t, 38.0, procurementPeak(minutes, 1440))
}

func procurementTestDB(t *testing.T) (*sql.DB, *service.CarpoolService) {
	t.Helper()
	db := scopedAdminKeyTestDB(t)
	_, err := db.Exec(`
		ALTER TABLE users ADD COLUMN concurrency int, ADD COLUMN dual_carpool_concurrency int;
		INSERT INTO users VALUES (11,4,2),(14,1,6),(15,0,2);
		CREATE TABLE groups(id bigint, name text, deleted_at timestamptz, status text, platform text, subscription_type text);
		INSERT INTO groups VALUES(2,'A',NULL,'active','openai','standard'),(3,'B',NULL,'active','openai','standard');
		CREATE TABLE carpool_plans(id bigint, scope_id bigint, code text, version int, enabled boolean,
		  archived_at timestamptz, list_price_cny numeric, weekly_quota_usd numeric, boost_count int, boost_ratio numeric,
		  name text DEFAULT 'Plan',duration_days int DEFAULT 28,cycle_days int DEFAULT 7, default_concurrency int DEFAULT 2);
		INSERT INTO carpool_plans VALUES (1,1,'four_seat',1,true,NULL,330,550,2,0.1),
		  (2,1,'four_seat',2,true,NULL,350,500,2,0.1),(3,2,'four_seat',3,true,NULL,999,600,2,0.1);
		CREATE TABLE carpool_shop_listings(plan_id bigint, group_id bigint);
		INSERT INTO carpool_shop_listings VALUES(1,2);
		CREATE TABLE carpool_terms(id bigint, user_id bigint, scope_id bigint, plan_snapshot jsonb,
		  starts_at timestamptz, expires_at timestamptz, status text, terminated_at timestamptz,
		  history_complete bool DEFAULT true, statistics_since timestamptz,group_id bigint DEFAULT 2,
		  plan_id bigint DEFAULT 2,boost_granted int DEFAULT 0,boost_used int DEFAULT 0);
		CREATE TABLE carpool_dual_terms(gpt_term_id bigint);
		CREATE TABLE carpool_cycles(term_id bigint,state text,starts_at timestamptz,ends_at timestamptz,
		  base_balance_usd numeric,boost_balance_usd numeric,manual_balance_usd numeric);
		CREATE TABLE invite_boost_cards(carpool_term_id bigint, inviter_id bigint, remaining_usd numeric,
		  starts_at timestamptz,claimed_at timestamptz,expires_at timestamptz);
		CREATE TABLE usage_logs(carpool_term_id bigint,user_id bigint,carpool_admitted_at timestamptz,
		  created_at timestamptz,actual_cost numeric,duration_ms int,group_id bigint);`)
	require.NoError(t, err)
	seedProcurementInventory(t, db, 2)
	return db, service.NewCarpoolService(NewCarpoolRepository(db))
}

func TestCarpoolProcurementPostgres(t *testing.T) {
	db, svc := procurementTestDB(t)
	ctx := context.Background()
	p, err := svc.Procurement(ctx, 0)
	require.NoError(t, err)
	require.Zero(t, p.ActiveUsers)
	require.Zero(t, p.SampleDays)
	require.False(t, p.HistoryComplete)
	require.Empty(t, p.Groups, "a stale version's listing must not supply inventory")
	require.NotNil(t, p.Accounts)
	require.Empty(t, p.Accounts)
	require.Equal(t, 350.0, p.PriceCNY)
	require.Equal(t, 500.0, p.WeeklyQuota)
	require.Equal(t, "Asia/Shanghai", p.SampleEnd.Location().String())
	require.Equal(t, 0, p.SampleEnd.Hour())
	require.Equal(t, 28*24*time.Hour, p.SampleEnd.Sub(p.SampleStart))

	// Include a zero-use half-day and a renewal starting today. Exclude
	// Gemini, future subscriptions and requests at the termination instant.
	_, err = db.Exec(`
		INSERT INTO carpool_terms(id,user_id,scope_id,plan_snapshot,starts_at,expires_at,status,terminated_at)
		SELECT id, uid, scope, jsonb_build_object('code','four_seat','weekly_quota_usd','500'),
		       $1::timestamptz+start_hour*interval '1 hour', $1+end_hour*interval '1 hour', status,
		       $1+stop_hour*interval '1 hour'
		FROM (VALUES
		  (1,11,1,-10,696,'active',NULL), (2,12,1,0,500,'terminated',12),
		  (3,13,1,24,48,'expired',NULL), (4,13,1,672,696,'active',NULL),
		  (7,16,2,0,696,'active',NULL), (8,17,1,696,720,'pending',NULL)
		) AS entries(id,uid,scope,start_hour,end_hour,status,stop_hour)`, p.SampleStart)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO usage_logs VALUES
		  (1,11,$1::timestamptz+interval '23:59:30',$1+interval '24:29:30',30,1800000),
		  (3,13,NULL,$1+interval '28:58:30',16,0),
		  (1,11,$1+interval '28:59:30',$1,20,NULL),
		  (1,11,$1+interval '47:59:30',$1,22,0),
		  (2,12,NULL,$1+interval '12 hours',999,1),
		  (1,11,$1+interval '672 hours',$1,999,1),
		  (7,16,NULL,$1,999,1)`, p.SampleStart)
	require.NoError(t, err)

	p, err = svc.Procurement(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, 2, p.ActiveUsers)
	require.Equal(t, 3, p.SampleUsers)
	require.Equal(t, 28, p.SampleDays)
	require.True(t, p.HistoryComplete)
	require.Equal(t, 29.5, p.PersonDays)
	require.EqualValues(t, 4, p.Requests)
	require.Equal(t, 20.0, p.Hours[23].Demand)
	require.InDelta(t, 30.0/900/1.5, p.Hours[23].Concurrency, 1e-9)
	require.Equal(t, 0.5, p.Hours[24].Concurrency)
	require.Equal(t, 18.0, p.Hours[28].Demand)
	require.Equal(t, 28.0, p.Peak5H)
	require.Equal(t, 38.0, p.Peak24H)

	require.Len(t, p.Accounts, 1)
	a := p.Accounts[0]
	require.EqualValues(t, 71, a.ID)
	require.Equal(t, "plus", a.Kind)
	require.True(t, a.Available)
	require.Equal(t, 8, a.Concurrency)
	require.NotNil(t, a.WeeklyQuota)
	require.NotNil(t, a.RemainingWeekly)
	require.NotNil(t, a.Remaining5H)
	require.Equal(t, 160.0, *a.WeeklyQuota)
	require.Equal(t, 120.0, *a.RemainingWeekly)
	require.Equal(t, 15.0, *a.Remaining5H)
	require.Equal(t, 15.0, a.OtherCost24H)
	require.Equal(t, 940.0, a.OtherCost7D)
	wire, err := json.Marshal(p)
	require.NoError(t, err)
	require.NotContains(t, string(wire), "do-not-return")
	require.NotContains(t, string(wire), "user_id")
	require.NotContains(t, string(wire), "term_id")

	_, err = db.Exec(`UPDATE carpool_terms SET history_complete=false, statistics_since=starts_at+interval '1 hour' WHERE id=2`)
	require.NoError(t, err)
	p, err = svc.Procurement(ctx, 0)
	require.NoError(t, err)
	require.False(t, p.HistoryComplete)

	_, err = db.Exec(`UPDATE carpool_plans SET archived_at=now() WHERE id=2`)
	require.NoError(t, err)
	p, err = svc.Procurement(ctx, 0)
	require.NoError(t, err)
	require.Empty(t, p.Plans)
	require.Equal(t, 2, p.ActiveUsers, "archiving must not hide existing contracts")
	_, err = svc.Procurement(ctx, 987654)
	require.ErrorIs(t, err, service.ErrCarpoolNotFound)
}

func TestProcurementMixedContractsPostgres(t *testing.T) {
	db, svc := procurementTestDB(t)
	_, err := db.Exec(`
		INSERT INTO carpool_plans VALUES
		  (4,1,'two_seat',1,true,NULL,720,900,2,0.1,'Two',30,7,3),
		  (5,3,'three_seat',1,true,NULL,960,700,2,0.1,'Dual',28,7,2);
		INSERT INTO carpool_shop_listings VALUES(2,2),(4,2),(5,2);
		INSERT INTO carpool_terms(id,user_id,scope_id,group_id,plan_id,plan_snapshot,starts_at,expires_at,status,terminated_at)
		SELECT v.id,uid,scope,gid,p.id,
		       jsonb_build_object('code',p.code,'name',p.name,'list_price_cny',p.list_price_cny,
		         'weekly_quota_usd',p.weekly_quota_usd,'cycle_days',p.cycle_days,'duration_days',p.duration_days,
		         'boost_count',p.boost_count,'boost_ratio',p.boost_ratio,'default_concurrency',p.default_concurrency),
		       now()+start_hour*interval '1 hour', now()+end_hour*interval '1 hour', v.status,
		       now()+stop_hour*interval '1 hour'
		FROM (VALUES
		  (1,11,1,2,1,-200,-12,'expired',NULL),
		  (2,11,1,2,4,-12,18,'active',NULL),
		  (3,11,1,2,4,18,738,'pending',NULL),
		  (4,14,1,3,5,-240,240,'active',NULL),
		  (5,14,2,3,5,-240,240,'active',NULL),
		  (6,15,1,2,1,-36,36,'active',NULL),
		  (7,16,1,2,2,-10,100,'terminated',-4)
		) AS v(id,uid,scope,gid,pid,start_hour,end_hour,status,stop_hour)
		JOIN carpool_plans p ON p.id=v.pid;
		INSERT INTO carpool_dual_terms VALUES(4);
		UPDATE carpool_terms SET boost_granted=2,boost_used=1 WHERE id=2;
		INSERT INTO carpool_cycles VALUES
		  (2,'active',now()-interval '12 hours',now()+interval '6 hours',10,5,-2),
		  (3,'scheduled',now()+interval '18 hours',now()+interval '186 hours',0,0,0),
		  (4,'active',now()-interval '1 hour',now()+interval '240 hours',0,0,0);
		INSERT INTO invite_boost_cards VALUES
		  (2,11,3,now()-interval '1 hour',now()-interval '1 hour',now()+interval '1 hour');
		INSERT INTO usage_logs VALUES
		  (1,11,NULL,now()-interval '167 hours',1,0),
		  (1,11,NULL,now()-interval '20 hours',2,0),
		  (2,11,NULL,now()-interval '7:25:00',3,0),
		  (2,11,now()-interval '2:25:00',now()-interval '1 hour',4,1800000),
		  (4,14,NULL,now()-interval '26 hours',5,0),
		  (4,14,NULL,now()-interval '27 minutes',6,0),
		  (5,14,NULL,now()-interval '27 minutes',999,0),
		  (7,16,NULL,now()-interval '5 hours',7,0),
		  (7,16,NULL,now()-interval '2 hours',999,0),
		  (2,11,NULL,now()+interval '1 hour',999,0)`)
	require.NoError(t, err)
	ctx := context.Background()
	p, err := svc.Procurement(ctx, 0)
	require.NoError(t, err)
	require.Len(t, p.Groups, 2, "the historical group has no current listing")
	require.Len(t, p.Plans, 3)
	require.EqualValues(t, 480, p.Plans[2].PriceCNY)
	require.EqualValues(t, 3, p.Plans[1].Concurrency)
	require.Equal(t, 3, p.ActiveUsers)
	require.Len(t, p.Subscriptions, 6, "one GPT leg, historical terms and scheduled renewals")
	require.Equal(t, 22.0, p.Usage24H)
	require.Equal(t, 28.0, p.Usage7D)
	require.Equal(t, 6.0, p.RecentHours[167].Demand)
	require.Equal(t, 4.0, p.RecentHours[165].Demand)
	require.Equal(t, 1.0, p.RecentHours[165].Concurrency)
	require.False(t, p.HistoryComplete)
	require.Positive(t, p.Peak24H)
	dual, ended, old := p.Subscriptions[0], p.Subscriptions[1], p.Subscriptions[2]
	current, stopped, renewal := p.Subscriptions[3], p.Subscriptions[4], p.Subscriptions[5]
	require.True(t, dual.Dual)
	require.Equal(t, 480.0, dual.PriceCNY)
	require.Equal(t, 6, dual.Concurrency)
	require.NotNil(t, dual.Remaining)
	require.Zero(t, *dual.Remaining)
	require.Nil(t, dual.NextResetAt)
	require.Equal(t, 330.0, old.PriceCNY)
	require.Equal(t, 550.0, old.WeeklyQuota)
	require.Zero(t, old.Concurrency)
	require.Equal(t, 3.0, ended.Usage7D)
	require.InDelta(t, 156, ended.ObservedHours, 0.01)
	require.Equal(t, 7.0, stopped.Usage7D)
	require.InDelta(t, 6, stopped.ObservedHours, 0.01)
	require.Zero(t, stopped.BoostRemaining)
	require.Equal(t, current.Member, ended.Member)
	require.Equal(t, current.Member, renewal.Member)
	require.Equal(t, 7.0, current.Usage24H)
	require.Equal(t, 4, current.Concurrency)
	require.Equal(t, 3, current.BoostRemaining)
	require.Equal(t, 30, current.DurationDays)
	require.NotNil(t, current.Remaining)
	require.Equal(t, 16.0, *current.Remaining)
	require.NotNil(t, current.NextResetAt)
	require.WithinDuration(t, p.AsOf.Add(6*time.Hour), *current.NextResetAt, time.Minute)
	require.Nil(t, renewal.Remaining)
	require.Zero(t, renewal.ObservedHours)
	require.Equal(t, 3, renewal.Concurrency)
	require.NotNil(t, renewal.NextResetAt)

	one, err := svc.Procurement(ctx, 2)
	require.NoError(t, err)
	require.Len(t, one.Groups, 2)
	require.Equal(t, 2, one.ActiveUsers)
	require.Equal(t, 16.0, one.Usage24H)
	require.Equal(t, 17.0, one.Usage7D)
	require.Equal(t, 525.0, one.PriceCNY)
	require.Equal(t, 29.0, one.DurationDays)
	require.Len(t, one.Subscriptions, 5)
}

func TestProcurementTraceContinuityPostgres(t *testing.T) {
	db, svc := procurementTestDB(t)
	ctx := context.Background()
	initial, err := svc.Procurement(ctx, 0)
	require.NoError(t, err)
	require.NotNil(t, initial.Traces)
	require.Empty(t, initial.Growth)
	require.Empty(t, initial.Lifecycle)
	_, err = db.Exec(`
		INSERT INTO carpool_terms(id,user_id,scope_id,group_id,plan_snapshot,starts_at,expires_at,status)
		SELECT id, member, scope, gid, jsonb_build_object('code',code,'weekly_quota_usd','500'),
		       $1::timestamptz+first_min*interval '1 minute', $1+last_min*interval '1 minute','expired'
		FROM (VALUES
		  (1,11,1,2,'two_seat',-60,0),
		  (2,11,1,2,'two_seat',0,30),
		  (3,11,1,2,'two_seat',30,1440),
		  (4,12,1,2,'two_seat',0,1440),
		  (5,12,1,2,'two_seat',1500,2880),
		  (6,13,1,3,'four_seat',15,45),
		  (7,13,2,3,'four_seat',15,45)
		) AS terms(id,member,scope,gid,code,first_min,last_min);
		`, initial.SampleStart)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO usage_logs(carpool_term_id,user_id,created_at,actual_cost,duration_ms) VALUES
		  (2,11,$1::timestamptz,5,900000),
		  (3,11,$1+interval '30 minutes',9,900000),
		  (4,12,$1+interval '15 minutes',3,900000),
		  (4,12,$1+interval '30 minutes',2,450000)`, initial.SampleStart)
	require.NoError(t, err)
	p, err := svc.Procurement(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, []service.ProcurementGrowth{
		{GroupID: 2, Code: "two_seat", Expired: 5, Renewed: 2, Joined: 2, Days: 28},
	}, p.Growth)
	require.Len(t, p.Traces, 2)
	first, second := p.Traces[0], p.Traces[1]
	require.EqualValues(t, 2, first.GroupID)
	require.Equal(t, 1.0, first.Coverage[0])
	require.Equal(t, 14.0, first.Demand[0])
	require.Equal(t, 5.0, second.Demand[0])
	require.Equal(t, []float64{1, 0, 1, 0}, first.Quarters[:4])
	require.Equal(t, []float64{0, 1, 0.5, 0}, second.Quarters[:4])
	require.Equal(t, 1.0, second.Concurrency[0])
	require.Equal(t, .75, p.Hours[0].Concurrency, "1.5 simultaneous divided by 2 subscribers")
	require.Zero(t, second.Coverage[24], "lapse is missing exposure, not a zero-use hour")
	require.Equal(t, 1.0, second.Coverage[25])
	p, err = svc.Procurement(ctx, 3)
	require.NoError(t, err)
	require.Len(t, p.Traces, 1, "exclude Gemini")
	require.Equal(t, .5, p.Traces[0].Coverage[0])
	require.Zero(t, p.Traces[0].Demand[0], "preserve zero-use subscriber")
	require.Equal(t, []service.ProcurementGrowth{
		{GroupID: 3, Code: "four_seat", Expired: 1, Joined: 1, Days: 28},
	}, p.Growth)
}

func TestProcurementLifetimeAndRolloverPostgres(t *testing.T) {
	db, svc := procurementTestDB(t)
	_, err := db.Exec(`
		INSERT INTO carpool_shop_listings VALUES (2,2);
		UPDATE accounts SET extra = extra || jsonb_build_object(
		    'codex_7d_reset_at',now()-interval '12 hours','codex_7d_used_percent',100,
		    'codex_5h_reset_at',now()-interval '6 hours 30 minutes','codex_5h_used_percent',100)
		WHERE id=71;
		INSERT INTO accounts(id,status,updated_at,deleted_at,credentials) VALUES
		    (76,'error',now()-interval '4 hours',now()-interval '2 hours','{"plan_type":"self_serve_business_prolite"}'),
		    (77,'disabled',now()-interval '6 hours',NULL,'{"plan_type":"plus"}'),
		    (78,'error',now()-interval '4 hours',now()-interval '2 hours','{"plan_type":"plus"}');
		INSERT INTO account_groups VALUES(77,2);
		INSERT INTO usage_logs(account_id,group_id,created_at,total_cost) VALUES
		    (76,2,now()-interval '5 hours',5),(78,3,now()-interval '5 hours',5)`)
	require.NoError(t, err)
	p, err := svc.Procurement(context.Background(), 2)
	require.NoError(t, err)
	require.Len(t, p.Accounts, 2, "deleted upstreams are not inventory")
	plus := p.Accounts[0]
	require.True(t, plus.EstimatedWeekly)
	require.True(t, plus.Estimated5H)
	require.Equal(t, 15.0, plus.WeeklyCost)
	require.Equal(t, 15.0, plus.Cost5H)
	require.Nil(t, plus.RemainingWeekly)
	require.Len(t, p.Lifecycle, 4, "only group-attributable history")
	require.Nil(t, p.Lifecycle[0].EndedAt)
	require.NotNil(t, p.Lifecycle[1].EndedAt)
	require.False(t, p.Lifecycle[1].Failed, "deletion by itself is censored")
	failed := p.Lifecycle[2]
	require.EqualValues(t, 76, failed.ID)
	require.Equal(t, "10x", failed.Kind)
	require.True(t, failed.Failed)
	require.WithinDuration(t, p.AsOf.Add(-4*time.Hour), *failed.EndedAt, time.Minute)
	require.False(t, p.Lifecycle[3].Failed, "manual disable is censored")
}

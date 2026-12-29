//go:build unit

package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Used by the snapshot test in an isolated PostgreSQL schema. Only #71 is a
// distinct GPT upstream in the listing. Its observed windows start 4d/3h ago.
func seedProcurementInventory(t *testing.T, db *sql.DB, groupID int64) {
	t.Helper()
	_, err := db.Exec(`
		CREATE TABLE accounts (
		  id bigint PRIMARY KEY, platform text DEFAULT 'openai', type text DEFAULT 'oauth',
		  status text DEFAULT 'active', schedulable boolean DEFAULT true, concurrency integer DEFAULT 8,
		  created_at timestamptz DEFAULT now()-interval '10 days', updated_at timestamptz DEFAULT now(), expires_at timestamptz, last_used_at timestamptz,
		  overload_until timestamptz, rate_limit_reset_at timestamptz, temp_unschedulable_until timestamptz,
		  credentials jsonb, extra jsonb, deleted_at timestamptz, parent_account_id bigint, quota_dimension text DEFAULT 'global'
		);
		CREATE TABLE account_groups (account_id bigint, group_id bigint);
		ALTER TABLE usage_logs ADD COLUMN account_id bigint, ADD COLUMN account_stats_cost numeric,
		    ADD COLUMN total_cost numeric, ADD COLUMN account_rate_multiplier numeric;
		INSERT INTO accounts(id,credentials,extra) VALUES (71, '{"plan_type":"plus","access_token":"do-not-return"}',
		  jsonb_build_object('codex_7d_used_percent',25,'codex_7d_reset_at',now()+interval '3 days',
		                     'codex_5h_used_percent',50,'codex_5h_reset_at',now()+interval '2 hours',
		                     'codex_usage_updated_at',now(), 'private', 'do-not-return'));
		INSERT INTO accounts(id) VALUES(72);
		INSERT INTO accounts(id,deleted_at) VALUES(73,now());
		INSERT INTO accounts(id,parent_account_id,quota_dimension) VALUES(74,71,'spark');
		INSERT INTO accounts(id,platform) VALUES(75,'gemini');
		INSERT INTO usage_logs(account_id,created_at,account_stats_cost,total_cost,account_rate_multiplier,actual_cost) VALUES
		  (71,now()-interval '6 days', NULL,900,NULL,900),
		  (71,now()-interval '25 hours', NULL,25,NULL,100),
		  (71,now()-interval '1 hour', 10,999,1.5,900)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO account_groups VALUES(71,$1),(72,$1::bigint+9999),(73,$1),(74,$1),(75,$1)`, groupID)
	require.NoError(t, err)
}

func TestProcurementInventorySharedPoolPostgres(t *testing.T) {
	db := scopedAdminKeyTestDB(t)
	_, err := db.Exec(`
		CREATE TABLE groups(id bigint PRIMARY KEY, status text, deleted_at timestamptz);
		INSERT INTO groups VALUES (2,'active',NULL),(3,'active',NULL),(4,'inactive',NULL),(5,'active',now());
		CREATE TABLE carpool_terms(id bigint PRIMARY KEY, user_id bigint, group_id bigint, scope_id bigint,
		    starts_at timestamptz DEFAULT now()-interval '7 days', expires_at timestamptz DEFAULT now()+interval '3 days',
		    terminated_at timestamptz);
		INSERT INTO carpool_terms(id,user_id,group_id,scope_id,terminated_at) VALUES
		    (1,11,2,1,NULL),(2,12,3,1,NULL),(3,13,2,1,now()-interval '3 hours'),(4,14,2,2,NULL);
		CREATE TABLE usage_logs(carpool_term_id bigint, user_id bigint, carpool_admitted_at timestamptz,
		    created_at timestamptz, actual_cost numeric, group_id bigint)`)
	require.NoError(t, err)
	seedProcurementInventory(t, db, 2)
	_, err = db.Exec(`
		INSERT INTO account_groups VALUES (71,3),(71,4),(71,5),(72,3);
		INSERT INTO usage_logs(account_id,carpool_term_id,user_id,created_at,carpool_admitted_at,total_cost) VALUES
		    (71,1,11,now()-interval '2 hours',NULL,60),
		    (71,2,12,now()-interval '2 hours',NULL,30),
		    (71,2,12,now()-interval '1 hour',now()-interval '26 hours',7),
		    (71,1,12,now()-interval '2 hours',NULL,5),
		    (71,3,13,now()-interval '2 hours',NULL,3),
		    (71,4,14,now()-interval '2 hours',NULL,2),
		    (71,1,11,now()+interval '1 hour',NULL,9999),
		    (72,NULL,15,now()-interval '5 hours',NULL,99)`)
	require.NoError(t, err)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	require.NoError(t, err)
	defer tx.Rollback()
	var now time.Time
	require.NoError(t, tx.QueryRow(`SELECT now()`).Scan(&now))
	read := func(ids ...int64) []service.ProcurementAccount {
		t.Helper()
		accounts, _, err := procurementInventory(ctx, tx, ids, now)
		require.NoError(t, err)
		return accounts
	}
	require.Empty(t, read())
	all := read(3, 2, 2)
	require.Len(t, all, 2)
	require.EqualValues(t, 71, all[0].ID)
	require.True(t, all[0].Shared)
	require.Equal(t, []int64{2, 3}, all[0].GroupIDs)
	require.Equal(t, 90.0, all[0].SelectedCost24H)
	require.Equal(t, 97.0, all[0].SelectedCost7D)
	require.Equal(t, 25.0, all[0].OtherCost24H)
	require.Equal(t, 950.0, all[0].OtherCost7D)
	require.EqualValues(t, 72, all[1].ID)
	require.False(t, all[1].Shared)
	require.Equal(t, 99.0, all[1].OtherCost24H)
	require.Nil(t, all[1].WeeklyQuota)
	require.Nil(t, all[1].RemainingWeekly)

	// A narrowed view must preserve the same physical balance and group
	// bindings while reclassifying the excluded group's requests as competition.
	one := read(2)
	require.Len(t, one, 1)
	require.Equal(t, all[0].GroupIDs, one[0].GroupIDs)
	require.True(t, one[0].Shared)
	require.Equal(t, all[0].RemainingWeekly, one[0].RemainingWeekly)
	require.Equal(t, 60.0, one[0].SelectedCost24H)
	require.Equal(t, 60.0, one[0].SelectedCost7D)
	require.Equal(t, 55.0, one[0].OtherCost24H)
	require.Equal(t, 987.0, one[0].OtherCost7D)
}

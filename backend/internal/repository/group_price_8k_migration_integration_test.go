//go:build integration

package repository

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func applyAllButMigration(t *testing.T, db *sql.DB, omitted string) {
	t.Helper()
	names, err := fs.Glob(migrations.FS, "*.sql")
	require.NoError(t, err)
	require.Contains(t, names, omitted)
	baseline := make(fstest.MapFS)
	for _, name := range names {
		if name == omitted {
			continue
		}
		body, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		baseline[name] = &fstest.MapFile{Data: body}
	}
	require.NoError(t, applyMigrationsFS(context.Background(), db, baseline))
}

func TestGroupPrice8KUpgradeAfterCarpoolShop(t *testing.T) {
	const file = "253_group_image_price_8k.sql"
	db := newUpgrade026Database(t)
	applyAllButMigration(t, db, file)
	id, _, _ := seedUpgrade026FinancialFixture(t, db)
	before := readUpgrade026MigrationRecords(t, db)
	require.Contains(t, before, "253_subscription_quota_rollout.sql")
	require.Contains(t, before, "261_carpool_shop.sql")
	columns := subscriptionQuotaLegacyColumns(t, db)
	require.NotContains(t, columns["groups"], "image_price_8k")
	facts := subscriptionQuotaLegacyFingerprints(t, db, columns)

	// A previous slot can be reading groups during startup. Abort the DDL
	// promptly and leave no migration record until the lock becomes available.
	reader, err := db.Begin()
	require.NoError(t, err)
	defer reader.Rollback()
	var current int64
	require.NoError(t, reader.QueryRow("SELECT id FROM groups WHERE id=$1", id).Scan(&current))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = ApplyMigrations(ctx, db)
	var pgErr *pq.Error
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, pq.ErrorCode("55P03"), pgErr.Code)
	require.NoError(t, reader.Rollback())
	require.Equal(t, before, readUpgrade026MigrationRecords(t, db))

	require.NoError(t, ApplyMigrations(context.Background(), db))
	after := readUpgrade026MigrationRecords(t, db)
	require.Contains(t, after, file)
	delete(after, file)
	require.Equal(t, before, after)
	require.Equal(t, facts, subscriptionQuotaLegacyFingerprints(t, db, columns))
	var price sql.NullString
	require.NoError(t, db.QueryRow("SELECT image_price_8k::text FROM groups WHERE id=$1", id).Scan(&price))
	require.False(t, price.Valid)
	_, err = db.Exec("UPDATE groups SET image_price_8k=0.12345678 WHERE id=$1", id)
	require.NoError(t, err)
	require.NoError(t, ApplyMigrations(context.Background(), db))
	require.NoError(t, db.QueryRow("SELECT image_price_8k::text FROM groups WHERE id=$1", id).Scan(&price))
	require.Equal(t, sql.NullString{String: "0.12345678", Valid: true}, price)
}

//go:build unit

package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGetHomeModelDailyUsage(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	start := time.Date(2026, 3, 8, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 2)

	// 请求数、Token 和实付费用必须来自同一批有实际 Token 消耗的付费记录。
	const tokens = "input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens"
	mock.ExpectQuery(regexp.QuoteMeta("(created_at AT TIME ZONE $3)::date")+".*"+
		regexp.QuoteMeta("COALESCE(NULLIF(TRIM(requested_model), ''), model)")+".*"+
		regexp.QuoteMeta("COUNT(*) AS requests, SUM("+tokens+") AS tokens, SUM(actual_cost) AS actual_cost")+".*"+
		regexp.QuoteMeta("WHERE created_at >= $1 AND created_at < $2 AND actual_cost > 0 AND ("+tokens+") > 0 GROUP BY 1, 2")).
		WithArgs(start, end, "America/New_York").
		WillReturnRows(sqlmock.NewRows([]string{"bucket_date", "model_name", "requests", "tokens", "actual_cost"}).
			AddRow(start, "gpt-6.2-sol", 100, int64(3_000_000_000), "123.475").
			AddRow(start, "   ", 10, 500, "1").
			AddRow(start.AddDate(0, 0, 1), "gpt-6.2-sol", 200, 900, "0.0625")).
		RowsWillBeClosed()

	result, err := repo.GetHomeModelDailyUsage(context.Background(), start, end)
	require.NoError(t, err)
	require.Equal(t, []service.HomeModelDailyUsage{
		{Date: "2026-03-08", Model: "gpt-6.2-sol", Requests: 100, Tokens: 3_000_000_000, ActualCost: 123.475},
		{Date: "2026-03-09", Model: "gpt-6.2-sol", Requests: 200, Tokens: 900, ActualCost: 0.0625},
	}, result)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetHomeModelDailyUsageDiscardsPartialResults(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	readErr := errors.New("incomplete rows")
	mock.ExpectQuery("FROM usage_logs").
		WithArgs(start, end, "UTC").
		WillReturnRows(sqlmock.NewRows([]string{"bucket_date", "model_name", "requests", "tokens", "actual_cost"}).
			AddRow(start, "a", 2, 10, 1).
			AddRow(start, "b", 1, 10, 1).RowError(1, readErr)).
		RowsWillBeClosed()
	result, err := repo.GetHomeModelDailyUsage(context.Background(), start, end)
	require.ErrorIs(t, err, readErr)
	require.Nil(t, result)
	require.NoError(t, mock.ExpectationsWereMet())
}

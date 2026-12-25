package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestHomeModelEstimatesRollingRatios(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	// The oldest observation is across a daylight saving change.
	today := time.Date(2026, 3, 15, 0, 0, 0, 0, loc)
	const model = "gpt-6.2-sol"
	result := buildHomeModelEstimateHistory(today, []HomeModelDailyUsage{
		{Date: "2026-03-03", Model: model, Requests: 1, Tokens: 2_600_000, ActualCost: 2},
		{Date: "2026-03-09", Model: model, Requests: 1, Tokens: 2_800_000, ActualCost: 1},
		{Date: "2026-03-15", Model: model, Requests: 25, Tokens: 2_000_000, ActualCost: 1},
		{Date: "2026-03-02", Model: model, Requests: 999, Tokens: 50, ActualCost: 999},
	}).publicEstimates()
	// The highest of the seven $500 estimates is 1.4B, with a 10% display buffer.
	require.Equal(t, 500, result.BudgetUSD)
	require.Len(t, result.Models, 1)
	require.Equal(t, int64(1_540_000_000), *result.Models[0].EstimatedTokens)
}

func TestHomeModelEstimatesRankBySevenDayRequests(t *testing.T) {
	today := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var rows []HomeModelDailyUsage
	for i, model := range []string{"b", "z", "d", "c", "a", "x"} {
		rows = append(rows, HomeModelDailyUsage{
			Date: "2026-01-01", Model: model, Requests: []int64{12, 7, 40, 7, 12, 9}[i],
			Tokens: 100_000, ActualCost: 1,
		})
	}
	for i, model := range []string{"a", "b", "c", "x", "z", "prior-only"} {
		rows = append(rows, HomeModelDailyUsage{
			Date: "2025-12-26", Model: model, Requests: []int64{1, 1, 5, 3, 2, 51}[i],
			Tokens: 1_000_000, ActualCost: 1,
		})
	}
	rows = append(rows,
		HomeModelDailyUsage{Date: "2025-12-26", Model: "d", Requests: 1, Tokens: 100_000, ActualCost: 1},
		HomeModelDailyUsage{Date: "2025-12-25", Model: "outside", Requests: 999, Tokens: 100_000, ActualCost: 1},
	)
	history := buildHomeModelEstimateHistory(today, rows)
	result := history.publicEstimates()
	require.Len(t, result.Models, 5)
	// Calls in the last seven days: 51, 41, 13, 13, 12. Ties use the model name.
	for i, model := range []string{"prior-only", "d", "a", "b", "c"} {
		require.Equal(t, model, result.Models[i].Model)
	}
	require.Equal(t, int64(550_000_000), *result.Models[0].EstimatedTokens)
	require.Equal(t, int64(55_000_000), *result.Models[1].EstimatedTokens)
	// The admin picker includes both unranked models and older windows.
	require.Len(t, history.Estimates["z"], 7)
	require.Equal(t, int64(302_500_000), *history.Estimates["z"][0])
	require.Nil(t, history.Estimates["outside"][0])
	require.Equal(t, int64(55_000_000), *history.Estimates["outside"][1])
}

func TestHomeModelEstimatesBeforeFirstRequestOfDay(t *testing.T) {
	today := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	result := buildHomeModelEstimateHistory(today, []HomeModelDailyUsage{
		{Date: "2026-12-16", Model: "sol", Requests: 2, Tokens: 2_400_000, ActualCost: 1},
		{Date: "2026-12-15", Model: "outside", Requests: 50, Tokens: 1_000_000, ActualCost: 1},
	}).publicEstimates()
	require.Len(t, result.Models, 1)
	require.Equal(t, "sol", result.Models[0].Model)
	require.Equal(t, int64(1_320_000_000), *result.Models[0].EstimatedTokens)
}

func TestHomeModelEstimatesMissingSamples(t *testing.T) {
	today := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	require.Equal(t, []HomeModelEstimate{}, buildHomeModelEstimateHistory(today, nil).Automatic)
	history := buildHomeModelEstimateHistory(today, []HomeModelDailyUsage{
		{Date: "2026-02-01", Model: "new", Requests: 15, Tokens: 1_000_000, ActualCost: 2},
		{Date: "2026-01-27", Model: "new", Requests: 20, Tokens: 1_000_000, ActualCost: 2},
	})
	// The earliest window has no samples. Do not substitute zero.
	require.Equal(t, []HomeModelEstimate{{Model: "new"}}, history.Automatic)
	require.Equal(t, int64(275_000_000), *history.Estimates["new"][0])
	require.Equal(t, int64(275_000_000), *history.Estimates["new"][5])
	require.Nil(t, history.Estimates["new"][6])
}

func TestHomeModelEstimateHistoryWindows(t *testing.T) {
	today := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var rows []HomeModelDailyUsage
	for i := range 13 {
		rows = append(rows, HomeModelDailyUsage{
			Date: today.AddDate(0, 0, -i).Format(time.DateOnly), Model: "sol",
			Requests: 1, Tokens: int64(i+1) * 100, ActualCost: 1,
		})
	}
	// One missing window must not hide valid older windows or shift their dates.
	rows = append(rows, HomeModelDailyUsage{
		Date: "2025-12-20", Model: "older", Requests: 1, Tokens: 100, ActualCost: 1,
	})
	history := buildHomeModelEstimateHistory(today, rows)
	require.Equal(t, []string{
		"2026-01-01", "2025-12-31", "2025-12-30", "2025-12-29", "2025-12-28", "2025-12-27", "2025-12-26",
	}, history.Dates)
	require.Len(t, history.Estimates["sol"], 7)
	for i, want := range []int64{220_000, 275_000, 330_000, 385_000, 440_000, 495_000, 550_000} {
		require.Equal(t, want, *history.Estimates["sol"][i])
	}
	require.Len(t, history.Automatic, 1)
	require.Equal(t, int64(550_000), *history.Automatic[0].EstimatedTokens)
	require.Nil(t, history.Estimates["older"][5])
	require.Equal(t, int64(55_000), *history.Estimates["older"][6])
}

type homeUsageReaderStub struct {
	UsageLogRepository
	calls      atomic.Int32
	start, end time.Time
	err        error
}

func (r *homeUsageReaderStub) GetHomeModelDailyUsage(_ context.Context, start, end time.Time) ([]HomeModelDailyUsage, error) {
	r.calls.Add(1)
	r.start, r.end = start, end
	return nil, r.err
}

func TestHomeModelEstimatesCache(t *testing.T) {
	repo := &homeUsageReaderStub{}
	svc := NewUsageService(repo, nil, nil, nil)
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() {
			if _, err := svc.GetHomeModelEstimates(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	history, err := svc.GetHomeModelEstimateHistory(t.Context())
	require.NoError(t, err)
	require.Len(t, history.Dates, 7)
	require.Equal(t, map[string][]*int64{}, history.Estimates)
	require.Equal(t, []HomeModelEstimate{}, history.Automatic)
	require.Equal(t, int32(1), repo.calls.Load())
	today := timezone.StartOfDay(repo.end)
	require.Equal(t, today.AddDate(0, 0, -12), repo.start)
	require.False(t, svc.homeEstimates.expires.After(today.AddDate(0, 0, 1)))

	svc.homeEstimates.expires = time.Time{}
	repo.err = errors.New("db offline")
	for range 2 {
		result, err := svc.GetHomeModelEstimates(t.Context())
		require.ErrorIs(t, err, repo.err)
		require.Nil(t, result)
	}
	history, err = svc.GetHomeModelEstimateHistory(t.Context())
	require.ErrorIs(t, err, repo.err)
	require.Nil(t, history)
	require.Equal(t, int32(2), repo.calls.Load())
}

package service

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const (
	homeBudgetUSD  = 500
	homeModelLimit = 5
	homeWindowDays = 7
	// Add a small buffer to the highest rolling estimate for display.
	homeEstimateMultiplier = 1.1
	// Seven consecutive estimates, each covering a trailing seven-day window.
	homeHistoryDays = 2*homeWindowDays - 1
)

// HomeModelDailyUsage is internal accounting data, never part of the public response.
type HomeModelDailyUsage struct {
	Date       string
	Model      string
	Requests   int64
	Tokens     int64
	ActualCost float64
}

type homeModelUsageReader interface {
	GetHomeModelDailyUsage(ctx context.Context, start, end time.Time) ([]HomeModelDailyUsage, error)
}

type HomeModelEstimate struct {
	Model           string `json:"model"`
	EstimatedTokens *int64 `json:"estimated_tokens"`
}

type HomeModelEstimates struct {
	BudgetUSD int                 `json:"budget_usd"`
	Models    []HomeModelEstimate `json:"models"`
}

type homeEstimatesCache struct {
	mu      sync.Mutex
	expires time.Time
	result  *HomeModelEstimates
	err     error
}

// GetHomeModelEstimates shares a single site-wide result. Anonymous callers cannot
// change the date, time zone, budget or filters to query other usage data.
func (s *UsageService) GetHomeModelEstimates(ctx context.Context) (*HomeModelEstimates, error) {
	repo, ok := s.usageRepo.(homeModelUsageReader)
	if !ok {
		return nil, errors.New("home model usage unavailable")
	}

	cache := &s.homeEstimates
	cache.mu.Lock()
	defer cache.mu.Unlock()
	now := timezone.Now()
	if now.Before(cache.expires) {
		return cache.result, cache.err
	}
	today := timezone.StartOfDay(now)
	// Bound a shared refresh independently of the first visitor's connection.
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	rows, err := repo.GetHomeModelDailyUsage(queryCtx, today.AddDate(0, 0, 1-homeHistoryDays), now)
	if err != nil {
		cache.result, cache.err, cache.expires = nil, err, timezone.Now().Add(15*time.Second)
		return nil, err
	}
	result := buildHomeModelEstimates(today, rows)
	expires := now.Add(10 * time.Minute)
	if len(result.Models) == 0 {
		expires = now.Add(time.Minute)
	}
	if midnight := today.AddDate(0, 0, 1); expires.After(midnight) {
		expires = midnight
	}
	cache.result, cache.err, cache.expires = result, nil, expires
	return result, nil
}

func buildHomeModelEstimates(today time.Time, rows []HomeModelDailyUsage) *HomeModelEstimates {
	dayIndex := make(map[string]int, homeHistoryDays)
	for i := range homeHistoryDays {
		dayIndex[today.AddDate(0, 0, -i).Format(time.DateOnly)] = i
	}

	// Rank by the same seven calendar days as the dashboard. Earlier days
	// contribute only to the historical estimates.
	requests := make(map[string]int64)
	for _, row := range rows {
		if i, ok := dayIndex[row.Date]; ok && i < homeWindowDays && row.Requests > 0 {
			requests[row.Model] += row.Requests
		}
	}
	ranked := make([]string, 0, len(requests))
	for model := range requests {
		ranked = append(ranked, model)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if requests[ranked[i]] == requests[ranked[j]] {
			return ranked[i] < ranked[j]
		}
		return requests[ranked[i]] > requests[ranked[j]]
	})
	ranked = ranked[:min(len(ranked), homeModelLimit)]

	// Keep each selected model's history even on days it did not make the top five.
	history := make(map[string]*[homeHistoryDays]HomeModelDailyUsage, len(ranked))
	for _, model := range ranked {
		history[model] = new([homeHistoryDays]HomeModelDailyUsage)
	}
	for _, row := range rows {
		if i, ok := dayIndex[row.Date]; ok && history[row.Model] != nil {
			history[row.Model][i] = row
		}
	}

	result := &HomeModelEstimates{BudgetUSD: homeBudgetUSD, Models: make([]HomeModelEstimate, 0, len(ranked))}
	for _, model := range ranked {
		result.Models = append(result.Models, HomeModelEstimate{
			Model:           model,
			EstimatedTokens: estimateHomeTokens(history[model]),
		})
	}
	return result
}

// Use the highest of seven unrounded rolling ratios and add a small display
// buffer. Missing windows do not produce a made-up estimate.
func estimateHomeTokens(days *[homeHistoryDays]HomeModelDailyUsage) *int64 {
	var highest float64
	for offset := range homeWindowDays {
		var tokens, cost float64
		for _, day := range days[offset : offset+homeWindowDays] {
			tokens += float64(day.Tokens)
			cost += day.ActualCost
		}
		if tokens <= 0 || cost <= 0 {
			return nil
		}
		estimate := homeBudgetUSD * tokens / cost
		if estimate > highest {
			highest = estimate
		}
	}
	if highest < 1 || highest >= math.MaxInt64/homeEstimateMultiplier || math.IsNaN(highest) {
		return nil
	}
	value := int64(math.Round(highest * homeEstimateMultiplier))
	if value < 1 {
		return nil
	}
	return &value
}

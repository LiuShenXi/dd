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
	Manual    bool                `json:"manual,omitempty"`
}

// HomeModelEstimateHistory is for administrators only. Each estimate is indexed
// by its seven-day window's end date, newest first. Missing windows are nil.
type HomeModelEstimateHistory struct {
	Dates     []string            `json:"dates"`
	Estimates map[string][]*int64 `json:"estimates"`
	Automatic []HomeModelEstimate `json:"automatic"`
}

func (h *HomeModelEstimateHistory) publicEstimates() *HomeModelEstimates {
	return &HomeModelEstimates{BudgetUSD: homeBudgetUSD, Models: h.Automatic}
}

type homeEstimatesCache struct {
	mu      sync.Mutex
	expires time.Time
	result  *HomeModelEstimateHistory
	err     error
}

// GetHomeModelEstimates shares a single site-wide result. Anonymous callers cannot
// change the date, time zone, budget or filters to query other usage data.
func (s *UsageService) GetHomeModelEstimates(ctx context.Context) (*HomeModelEstimates, error) {
	history, err := s.GetHomeModelEstimateHistory(ctx)
	if err != nil {
		return nil, err
	}
	return history.publicEstimates(), nil
}

// GetHomeModelEstimateHistory shares a read-only snapshot with the public card.
func (s *UsageService) GetHomeModelEstimateHistory(ctx context.Context) (*HomeModelEstimateHistory, error) {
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
	result := buildHomeModelEstimateHistory(today, rows)
	expires := now.Add(10 * time.Minute)
	if len(result.Automatic) == 0 {
		expires = now.Add(time.Minute)
	}
	if midnight := today.AddDate(0, 0, 1); expires.After(midnight) {
		expires = midnight
	}
	cache.result, cache.err, cache.expires = result, nil, expires
	return result, nil
}

func buildHomeModelEstimateHistory(today time.Time, rows []HomeModelDailyUsage) *HomeModelEstimateHistory {
	result := &HomeModelEstimateHistory{Dates: make([]string, homeWindowDays)}
	dayIndex := make(map[string]int, homeHistoryDays)
	for i := range homeHistoryDays {
		date := today.AddDate(0, 0, -i).Format(time.DateOnly)
		dayIndex[date] = i
		if i < homeWindowDays {
			result.Dates[i] = date
		}
	}

	// Rank by the same seven calendar days as the dashboard. Earlier days
	// contribute only to the historical estimates.
	type modelUsage struct {
		requests int64
		days     [homeHistoryDays]HomeModelDailyUsage
		highest  *int64
	}
	usage := make(map[string]*modelUsage)
	for _, row := range rows {
		i, ok := dayIndex[row.Date]
		if !ok {
			continue
		}
		if usage[row.Model] == nil {
			usage[row.Model] = &modelUsage{}
		}
		usage[row.Model].days[i] = row
		if i < homeWindowDays && row.Requests > 0 {
			usage[row.Model].requests += row.Requests
		}
	}

	result.Estimates = make(map[string][]*int64, len(usage))
	ranked := make([]string, 0, len(usage))
	for model, u := range usage {
		result.Estimates[model], u.highest = estimateHomeTokens(&u.days)
		if u.requests > 0 {
			ranked = append(ranked, model)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if usage[ranked[i]].requests == usage[ranked[j]].requests {
			return ranked[i] < ranked[j]
		}
		return usage[ranked[i]].requests > usage[ranked[j]].requests
	})
	ranked = ranked[:min(len(ranked), homeModelLimit)]

	result.Automatic = make([]HomeModelEstimate, 0, len(ranked))
	for _, model := range ranked {
		result.Automatic = append(result.Automatic, HomeModelEstimate{
			Model:           model,
			EstimatedTokens: usage[model].highest,
		})
	}
	return result
}

// Show every available window to admins. Automatic mode still requires all
// seven windows and selects the highest ratio before rounding.
func estimateHomeTokens(days *[homeHistoryDays]HomeModelDailyUsage) ([]*int64, *int64) {
	windows := make([]*int64, homeWindowDays)
	complete := true
	var highest float64
	for offset := range homeWindowDays {
		var tokens, cost float64
		for _, day := range days[offset : offset+homeWindowDays] {
			tokens += float64(day.Tokens)
			cost += day.ActualCost
		}
		if tokens <= 0 || cost <= 0 {
			complete = false
			continue
		}
		estimate := homeBudgetUSD * tokens / cost
		windows[offset] = bufferedHomeTokens(estimate)
		if estimate > highest {
			highest = estimate
		}
	}
	if !complete {
		return windows, nil
	}
	return windows, bufferedHomeTokens(highest)
}

func bufferedHomeTokens(estimate float64) *int64 {
	if estimate < 1 || estimate >= math.MaxInt64/homeEstimateMultiplier || math.IsNaN(estimate) {
		return nil
	}
	value := int64(math.Round(estimate * homeEstimateMultiplier))
	if value < 1 {
		return nil
	}
	return &value
}

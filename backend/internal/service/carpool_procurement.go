package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const ProcurementDays = 28

// Hours are per subscriber in the history and whole-pool in the recent
// window. Concurrency is the highest mean occupancy of four 15-minute bins.
type ProcurementHour struct {
	Demand      float64 `json:"demand"`
	Concurrency float64 `json:"concurrency"`
}

// One anonymous subscriber in one group, aligned to sample_start. Coverage
// is observable subscription time in hours (0..1), not a usage indicator.
// Raw debits and occupancy must not be divided by this fraction again.
type ProcurementTrace struct {
	GroupID     int64                         `json:"group_id"`
	Coverage    [ProcurementDays * 24]float64 `json:"coverage"`
	Demand      [ProcurementDays * 24]float64 `json:"demand"`
	Concurrency [ProcurementDays * 24]float64 `json:"concurrency"`
	Quarters    [ProcurementDays * 96]float64 `json:"quarters"`
}

type ProcurementGrowth struct {
	GroupID int64  `json:"group_id"`
	Code    string `json:"code"`
	Dual    bool   `json:"dual"`
	Expired int    `json:"expired"`
	Renewed int    `json:"renewed"`
	Joined  int    `json:"joined"`
	Days    int    `json:"days"`
}

type ProcurementGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ProcurementPlan struct {
	PlanID       int64   `json:"plan_id"`
	GroupID      int64   `json:"group_id"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	Dual         bool    `json:"dual"`
	PriceCNY     float64 `json:"price_cny"` // GPT share of the list price
	WeeklyQuota  float64 `json:"weekly_quota"`
	DurationDays int     `json:"duration_days"`
	CycleDays    int     `json:"cycle_days"`
	Concurrency  int     `json:"concurrency"`
	BoostCount   int     `json:"boost_count"`
	BoostRatio   float64 `json:"boost_ratio"`
}

// Member links a renewal to the preceding term within this response only.
// Neither a user ID nor a term ID is exposed.
type ProcurementSubscription struct {
	ProcurementPlan
	Member          int        `json:"member"`
	StartsAt        time.Time  `json:"starts_at"`
	ExpiresAt       time.Time  `json:"expires_at"`
	NextResetAt     *time.Time `json:"next_reset_at"`
	Remaining       *float64   `json:"remaining"`
	BoostRemaining  int        `json:"boost_remaining"`
	Usage24H        float64    `json:"usage_24h"`
	Usage7D         float64    `json:"usage_7d"`
	ObservedHours   float64    `json:"observed_hours"`
	HistoryComplete bool       `json:"history_complete"`
}

type ProcurementSnapshot struct {
	AsOf            time.Time                             `json:"as_of"`
	ProfileType     string                                `json:"profile_type"`
	GroupID         int64                                 `json:"group_id"`
	Groups          []ProcurementGroup                    `json:"groups"`
	Plans           []ProcurementPlan                     `json:"plans"`
	Subscriptions   []ProcurementSubscription             `json:"subscriptions"`
	ActiveUsers     int                                   `json:"active_users"`
	PriceCNY        float64                               `json:"price_cny"`
	WeeklyQuota     float64                               `json:"weekly_quota"`
	DurationDays    float64                               `json:"duration_days"`
	BoostCount      float64                               `json:"boost_count"`
	BoostRatio      float64                               `json:"boost_ratio"`
	SampleStart     time.Time                             `json:"sample_start"`
	SampleEnd       time.Time                             `json:"sample_end"`
	SampleUsers     int                                   `json:"sample_users"`
	SampleDays      int                                   `json:"sample_days"`
	HistoryComplete bool                                  `json:"history_complete"`
	PersonDays      float64                               `json:"person_days"`
	Requests        int64                                 `json:"requests"`
	Hours           [ProcurementDays * 24]ProcurementHour `json:"hours"`
	RecentHours     [7 * 24]ProcurementHour               `json:"recent_hours"`
	Usage24H        float64                               `json:"usage_24h"`
	Usage7D         float64                               `json:"usage_7d"`
	Peak5H          float64                               `json:"peak_5h"`
	Peak24H         float64                               `json:"peak_24h"`
	Accounts        []ProcurementAccount                  `json:"accounts"`
	Traces          []*ProcurementTrace                   `json:"traces"`
	Growth          []ProcurementGrowth                   `json:"growth"`
	Lifecycle       []ProcurementLifecycle                `json:"lifecycle"`
}

func (s *CarpoolService) Procurement(ctx context.Context, groupID int64) (*ProcurementSnapshot, error) {
	if domain.CarpoolScope(ctx) != domain.CarpoolGlobalScopeID {
		return nil, infraerrors.BadRequest("CARPOOL_PROCUREMENT_SCOPE", "Procurement is only available for GPT")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.repo.ProcurementSnapshot(ctx, groupID)
}

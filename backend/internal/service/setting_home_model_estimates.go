package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// HomeModelEstimateSettings stores display values only, independent of plan
// quotas and billing. Automatic mode retains the last saved manual snapshot.
type HomeModelEstimateSettings struct {
	Automatic bool                `json:"automatic"`
	Models    []HomeModelEstimate `json:"models"`
}

func (v *HomeModelEstimateSettings) validate() error {
	if v.Automatic && len(v.Models) == 0 {
		return nil
	}
	if len(v.Models) != homeModelLimit {
		return infraerrors.BadRequest("INVALID_HOME_ESTIMATES", "Expected five model estimates")
	}
	for i := range v.Models {
		row := &v.Models[i]
		row.Model = strings.TrimSpace(row.Model)
		if row.Model == "" || utf8.RuneCountInString(row.Model) > 128 || strings.IndexFunc(row.Model, unicode.IsControl) >= 0 {
			return infraerrors.BadRequest("INVALID_HOME_ESTIMATES", "Expected a model name of 1 to 128 characters")
		}
		// The editor must be able to round-trip token counts as JSON numbers.
		if row.EstimatedTokens == nil || *row.EstimatedTokens < 1 || *row.EstimatedTokens > 1<<53-1 {
			return infraerrors.BadRequest("INVALID_HOME_ESTIMATES", "Expected a positive safe integer token count")
		}
	}
	return nil
}

func (s *SettingService) GetHomeModelEstimateSettings(ctx context.Context) (*HomeModelEstimateSettings, error) {
	defaults := &HomeModelEstimateSettings{Automatic: true, Models: []HomeModelEstimate{}}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyHomeModelEstimates)
	if errors.Is(err, ErrSettingNotFound) {
		return defaults, nil
	}
	if err != nil {
		return nil, err
	}
	var settings HomeModelEstimateSettings
	if json.Unmarshal([]byte(raw), &settings) != nil || settings.validate() != nil {
		return defaults, nil
	}
	return &settings, nil
}

func (s *SettingService) SetHomeModelEstimateSettings(ctx context.Context, v *HomeModelEstimateSettings) error {
	cache := &s.homeEstimateCache
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if v.Automatic {
		saved, err := s.GetHomeModelEstimateSettings(ctx)
		if err != nil {
			return err
		}
		v.Models = saved.Models
	}
	if err := v.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := s.settingRepo.Set(ctx, SettingKeyHomeModelEstimates, string(data)); err != nil {
		return err
	}
	cache.expires = time.Time{}
	return nil
}

// Keep the public endpoint cache independent of the ten-minute usage rollup.
// A successful admin write invalidates it before the next visitor arrives.
type homeEstimateSettingsCache struct {
	mu       sync.Mutex
	expires  time.Time
	override *HomeModelEstimates
	err      error
}

func (s *SettingService) HomeModelEstimateOverride(ctx context.Context) (*HomeModelEstimates, error) {
	if s == nil {
		return nil, nil
	}
	cache := &s.homeEstimateCache
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if time.Now().Before(cache.expires) {
		return cache.override, cache.err
	}
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	settings, err := s.GetHomeModelEstimateSettings(queryCtx)
	if err != nil {
		cache.override, cache.err, cache.expires = nil, err, time.Now().Add(5*time.Second)
		return nil, err
	}
	cache.override, cache.err, cache.expires = nil, nil, time.Now().Add(30*time.Second)
	if !settings.Automatic {
		cache.override = &HomeModelEstimates{BudgetUSD: homeBudgetUSD, Models: settings.Models, Manual: true}
	}
	return cache.override, nil
}

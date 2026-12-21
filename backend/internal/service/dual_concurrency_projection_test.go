//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDualConcurrencyPerSideProjection(t *testing.T) {
	cache := newMultiScopeUnitCache()
	cache.activeMap(UserConcurrencyDualGPT)["a"] = true
	cache.activeMap(UserConcurrencyDualGPT)["b"] = true
	cache.waitingMap(UserConcurrencyDualGPT)["c"] = true
	cache.activeMap(UserConcurrencyDualGemini)["d"] = true
	svc := NewConcurrencyService(cache)
	svc.ConfigureCarpoolConcurrency(nil, 2, 3)
	limit := 2
	u := &User{ID: 42, DualCarpoolConcurrency: &limit}
	view := svc.ClaudeConcurrencyView(context.Background(), u)
	require.Equal(t, 2, *view.EffectiveDualCarpoolConcurrency)
	require.Equal(t, 2, *view.DualGPTCurrentConcurrency)
	require.Equal(t, 1, *view.DualGPTWaitingCount)
	require.Equal(t, 1, *view.DualGeminiCurrentConcurrency)
	require.Zero(t, *view.DualGeminiWaitingCount)
	require.Equal(t, 3, *view.DualCurrentConcurrency)
	require.Equal(t, 1, *view.DualWaitingCount)
	cache.failScopes[UserConcurrencyDualGemini] = true
	view = svc.ClaudeConcurrencyView(context.Background(), u)
	require.Equal(t, "unavailable", view.DualGeminiConcurrencyStatus)
	require.Nil(t, view.DualGeminiCurrentConcurrency)
	require.Nil(t, view.DualCurrentConcurrency)
	require.Equal(t, 2, *view.DualGPTCurrentConcurrency)
}

//go:build unit

package repository

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClaudeSubscriptionConcurrencyNilPolicyDatabaseFailsClosed(t *testing.T) {
	var nilRepo *claudeConcurrencyPolicyRepository
	for _, repo := range []*claudeConcurrencyPolicyRepository{nilRepo, {}} {
		called := false
		err := repo.WithClaudeConcurrencyLimit(context.Background(), 1, 3, func(context.Context, int) error { called = true; return nil })
		require.ErrorIs(t, err, service.ErrTermConcurrencyUnavailable)
		require.False(t, called)
	}
}

func TestClaudeSubscriptionConcurrencyUserCreatePreservesNilNoOp(t *testing.T) {
	r := &userRepository{}
	require.NotPanics(t, func() { require.NoError(t, r.Create(context.Background(), nil)) })
	require.NotPanics(t, func() { require.NoError(t, r.CreateWithEmailAliasGuard(context.Background(), nil)) })
}

func TestCarpoolConcurrencyNilPolicyDatabaseFailsClosed(t *testing.T) {
	var nilRepo *claudeConcurrencyPolicyRepository
	for _, repo := range []*claudeConcurrencyPolicyRepository{nilRepo, {}} {
		called := false
		err := repo.WithCarpoolConcurrencyLimit(context.Background(), 1, service.PlatformGemini, 2, 3, func(context.Context, service.UserConcurrencyScope, int) error {
			called = true
			return nil
		})
		require.ErrorIs(t, err, service.ErrCarpoolConcurrencyUnavailable)
		require.False(t, called)
	}
}

func TestUserScopeKeysForAllSupportedScopes(t *testing.T) {
	keys, err := userScopeKeys(service.UserConcurrencyClaudeSubscription, 42)
	require.NoError(t, err)
	require.Equal(t, []string{
		"concurrency:scope:{claude_subscription:user:42}:active",
		"concurrency:scope:{claude_subscription:user:42}:waiting",
		"concurrency:scope:{claude_subscription:user:42}:released",
	}, keys)

	keys, err = userScopeKeys(service.UserConcurrencyGeminiCarpool, 42)
	require.NoError(t, err)
	require.Equal(t, []string{
		"concurrency:scope:{gemini_carpool:user:42}:active",
		"concurrency:scope:{gemini_carpool:user:42}:waiting",
		"concurrency:scope:{gemini_carpool:user:42}:released",
	}, keys)

	keys, err = userScopeKeys(service.UserConcurrencyDualCarpool, 42)
	require.NoError(t, err)
	require.Equal(t, []string{
		"concurrency:scope:{dual_carpool:user:42}:active",
		"concurrency:scope:{dual_carpool:user:42}:waiting",
		"concurrency:scope:{dual_carpool:user:42}:released",
	}, keys)

	for scope, label := range map[service.UserConcurrencyScope]string{
		service.UserConcurrencyDualGPT:    "dual_gpt",
		service.UserConcurrencyDualGemini: "dual_gemini",
	} {
		keys, err = userScopeKeys(scope, 42)
		require.NoError(t, err)
		base := "concurrency:scope:{" + label + ":user:42}:"
		require.Equal(t, []string{base + "active", base + "waiting", base + "released"}, keys)
	}

	_, err = userScopeKeys(service.UserConcurrencyLegacy, 42)
	require.ErrorIs(t, err, service.ErrTermConcurrencyUnavailable)

	_, err = userScopeKeys(service.UserConcurrencyGeminiCarpool, 0)
	require.ErrorIs(t, err, service.ErrTermConcurrencyUnavailable)
}

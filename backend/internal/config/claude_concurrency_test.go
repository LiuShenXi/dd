package config

import (
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClaudeSubscriptionConcurrencyIndependentDefault(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	setDefaults()
	require.Equal(t, 3, viper.GetInt("default.claude_subscription_concurrency"))
	viper.Set("default.user_concurrency", 17)
	require.Equal(t, 3, viper.GetInt("default.claude_subscription_concurrency"))
	viper.Set("default.claude_subscription_concurrency", 0)
	require.Zero(t, viper.GetInt("default.claude_subscription_concurrency"), "explicit invalid config is preserved for term fail-closed checks, never inherited from GPT")
}

func TestCarpoolConcurrencyIndependentDefaults(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	setDefaults()
	require.Equal(t, 2, viper.GetInt("default.gemini_carpool_concurrency"))
	require.Equal(t, 3, viper.GetInt("default.dual_carpool_concurrency"))

	viper.Set("default.user_concurrency", 17)
	viper.Set("default.claude_subscription_concurrency", 9)
	require.Equal(t, 2, viper.GetInt("default.gemini_carpool_concurrency"))
	require.Equal(t, 3, viper.GetInt("default.dual_carpool_concurrency"))

	var cfg Config
	require.NoError(t, viper.Unmarshal(&cfg))
	require.Equal(t, 2, cfg.Default.GeminiCarpoolConcurrency)
	require.Equal(t, 3, cfg.Default.DualCarpoolConcurrency)
}

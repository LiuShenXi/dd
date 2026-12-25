//go:build unit

package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestListHomeModelChannels(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	// Assert that no price, interval, or account-statistics columns are read.
	mock.ExpectQuery(`
		SELECT c.id, c.status, c.model_mapping, c.billing_model_source, c.restrict_models,
			ARRAY(SELECT g.group_id FROM channel_groups g WHERE g.channel_id = c.id ORDER BY g.group_id),
			COALESCE((
				SELECT jsonb_agg(jsonb_build_object('platform', p.platform, 'models', p.models) ORDER BY p.id)
				FROM channel_model_pricing p WHERE p.channel_id = c.id
			), '[]'::jsonb)
		FROM channels c WHERE c.status = $1 ORDER BY c.id`).
		WithArgs(service.StatusActive).
		WillReturnRows(sqlmock.NewRows([]string{"id", "status", "model_mapping", "billing_model_source", "restrict_models", "groups", "models"}).
			AddRow(1, "active", `{"openai":{"alias":"target"}}`, "channel_mapped", true, "{7,9}",
				`[{"platform":"openai","models":["target","other"]},{"platform":"gemini","models":["gemini-x"]}]`).
			AddRow(2, "active", nil, "requested", false, "{}", "[]")).
		RowsWillBeClosed()

	repo := &channelRepository{db: db}
	channels, err := repo.ListHomeModelChannels(context.Background())
	require.NoError(t, err)
	require.Len(t, channels, 2)
	require.Equal(t, service.Channel{
		ID: 1, Status: service.StatusActive, RestrictModels: true,
		BillingModelSource: service.BillingModelSourceChannelMapped,
		GroupIDs:           []int64{7, 9},
		ModelMapping:       map[string]map[string]string{"openai": {"alias": "target"}},
		ModelPricing: []service.ChannelModelPricing{
			{Platform: "openai", Models: []string{"target", "other"}},
			{Platform: "gemini", Models: []string{"gemini-x"}},
		},
	}, channels[0])
	require.Empty(t, channels[1].GroupIDs)
	require.Empty(t, channels[1].ModelPricing)
	require.Empty(t, channels[1].ModelMapping)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListHomeModelChannelsQueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	failure := errors.New("catalog unavailable")
	mock.ExpectQuery("SELECT c.id, c.status").WithArgs(service.StatusActive).WillReturnError(failure)
	repo := &channelRepository{db: db}
	channels, err := repo.ListHomeModelChannels(context.Background())
	require.ErrorIs(t, err, failure)
	require.Nil(t, channels)
	require.NoError(t, mock.ExpectationsWereMet())
}

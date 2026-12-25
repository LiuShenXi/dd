package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// ListHomeModelChannels reads just the model catalog for the home editor.
// Keep this projection separate from the gateway's pricing and interval cache.
func (r *channelRepository) ListHomeModelChannels(ctx context.Context) ([]service.Channel, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.status, c.model_mapping, c.billing_model_source, c.restrict_models,
			ARRAY(SELECT g.group_id FROM channel_groups g WHERE g.channel_id = c.id ORDER BY g.group_id),
			COALESCE((
				SELECT jsonb_agg(jsonb_build_object('platform', p.platform, 'models', p.models) ORDER BY p.id)
				FROM channel_model_pricing p WHERE p.channel_id = c.id
			), '[]'::jsonb)
		FROM channels c WHERE c.status = $1 ORDER BY c.id`, service.StatusActive)
	if err != nil {
		return nil, fmt.Errorf("list home model channels: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var channels []service.Channel
	for rows.Next() {
		var ch service.Channel
		var mapping, models []byte
		if err := rows.Scan(&ch.ID, &ch.Status, &mapping, &ch.BillingModelSource, &ch.RestrictModels,
			pq.Array(&ch.GroupIDs), &models); err != nil {
			return nil, fmt.Errorf("scan home model channel: %w", err)
		}
		ch.ModelMapping = unmarshalModelMapping(mapping)
		if err := json.Unmarshal(models, &ch.ModelPricing); err != nil {
			return nil, fmt.Errorf("decode home channel models: %w", err)
		}
		channels = append(channels, ch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate home model channels: %w", err)
	}
	return channels, nil
}

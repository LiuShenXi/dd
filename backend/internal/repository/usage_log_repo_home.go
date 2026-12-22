package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// GetHomeModelDailyUsage 按请求模型汇总每日用量，保留未上榜的历史数据参与滚动估算。
// 排名和换算只使用实际付费且产生 Token 的请求，排除失败占位、免费和纯按次收费记录。
func (r *usageLogRepository) GetHomeModelDailyUsage(ctx context.Context, start, end time.Time) ([]service.HomeModelDailyUsage, error) {
	tz := start.Location().String()
	if tz == "Local" {
		tz = resolveUsageStatsTimezone()
	}
	query := fmt.Sprintf(`
		SELECT (created_at AT TIME ZONE $3)::date AS bucket_date,
			%s AS model_name,
			COUNT(*) AS requests,
			SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) AS tokens,
			SUM(actual_cost) AS actual_cost
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
			AND actual_cost > 0
			AND (input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) > 0
		GROUP BY 1, 2
	`, resolveModelDimensionExpression(usagestats.ModelSourceRequested))
	rows, err := r.sql.QueryContext(ctx, query, start, end, tz)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]service.HomeModelDailyUsage, 0)
	for rows.Next() {
		var day time.Time
		var stat service.HomeModelDailyUsage
		if err := rows.Scan(&day, &stat.Model, &stat.Requests, &stat.Tokens, &stat.ActualCost); err != nil {
			return nil, err
		}
		if strings.TrimSpace(stat.Model) == "" {
			continue
		}
		stat.Date = day.Format(time.DateOnly)
		result = append(result, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestUsageLogAccountCostExprUsesPurchaseCostWithLegacyFallback(t *testing.T) {
	require.Contains(t, usageLogAccountCostExpr, "purchase_cost")
	require.Contains(t, usageLogAccountCostExpr, "purchase_fx_rate")
	require.Contains(t, usageLogAccountCostExpr, "pricing_currency")
	require.Contains(t, usageLogAccountCostExpr, "account_stats_cost")
	require.Contains(t, usageLogAccountCostExpr, "account_rate_multiplier")

	require.Contains(t, usageLogAccountCostExprUL, "ul.purchase_cost")
	require.Contains(t, usageLogAccountCostExprUL, "ul.purchase_fx_rate")
	require.Contains(t, usageLogAccountCostExprUL, "ul.account_stats_cost")
}

func TestUsageLogRepositoryGetStatsWithFiltersUsesPurchaseCostExpression(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}

	mock.ExpectQuery("purchase_cost.*account_stats_cost").
		WillReturnRows(sqlmock.NewRows([]string{
			"total_requests", "total_input_tokens", "total_output_tokens",
			"total_cache_tokens", "total_cache_creation_tokens", "total_cache_read_tokens",
			"total_cost", "total_actual_cost",
			"total_account_cost", "avg_duration_ms",
		}).AddRow(int64(1), int64(2), int64(3), int64(4), int64(1), int64(3), 1.2, 1.0, 0.8, 20.0))
	mock.ExpectQuery("SELECT COALESCE\\(NULLIF\\(TRIM\\(inbound_endpoint\\)").
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost"}))
	mock.ExpectQuery("SELECT COALESCE\\(NULLIF\\(TRIM\\(upstream_endpoint\\)").
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost"}))
	mock.ExpectQuery("SELECT CONCAT\\(").
		WillReturnRows(sqlmock.NewRows([]string{"endpoint", "requests", "total_tokens", "cost", "actual_cost"}))

	stats, err := repo.GetStatsWithFilters(context.Background(), usagestats.UsageLogFilters{})
	require.NoError(t, err)
	require.NotNil(t, stats.TotalAccountCost)
	require.Equal(t, 0.8, *stats.TotalAccountCost)
	require.NoError(t, mock.ExpectationsWereMet())
}

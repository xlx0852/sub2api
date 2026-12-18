//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestPurchaseCostNullQuotes(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &channelRepository{db: db}
	columns := []string{"id", "vendor", "model_pattern", "currency", "input_per_mtok", "cached_per_mtok", "output_per_mtok", "cache_write_per_mtok", "discount_pct", "observed_at"}
	now := time.Now()
	mock.ExpectQuery("FROM price_costs WHERE id").WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(columns).AddRow(1, "v", "m", "USD", 1, nil, 0, nil, 0, now))
	mock.ExpectQuery("FROM price_costs ORDER BY").WillReturnRows(sqlmock.NewRows(append(columns, "source_url", "notes")).AddRow(1, "v", "m", "USD", 1, nil, 0, nil, 0, now, "", ""))
	cost, err := repo.GetPriceCost(context.Background(), 1)
	require.NoError(t, err)
	rows, err := repo.ListPriceCosts(context.Background())
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, *cost, rows[0])
	require.True(t, cost.MissingCachedPrice)
	require.True(t, cost.MissingWritePrice)
	require.False(t, cost.MissingOutputPrice)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestChannelRepositoryListPriceModifiersDecodesWeekdays(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	rows := sqlmock.NewRows([]string{
		"id", "scope", "target", "kind", "when_mode", "window_start", "window_end", "tz",
		"weekdays", "tier_value", "multiplier", "enabled", "priority",
	}).AddRow(
		int64(1), "vendor_time", "deepseek-v4*", "window", "inside", "01:00", "04:00", "UTC",
		[]byte("{1,2,3,4,5}"), "", 1.0, true, 10,
	).AddRow(
		int64(3), "vendor_time", "deepseek-v4*", "window", "inside", "", "", "UTC",
		nil, "", 0.5, true, 100,
	).AddRow(
		int64(4), "request_tier", "*", "tier", "inside", "", "", "UTC",
		[]byte("{}"), "flex", 0.5, true, 10,
	)
	mock.ExpectQuery("FROM price_modifiers").
		WillReturnRows(rows)

	repo := &channelRepository{db: db}
	modifiers, err := repo.ListPriceModifiers(ctx)
	require.NoError(t, err)
	require.Len(t, modifiers, 3)
	require.Equal(t, []int{1, 2, 3, 4, 5}, modifiers[0].Weekdays)
	require.Nil(t, modifiers[1].Weekdays)
	require.Empty(t, modifiers[2].Weekdays)
	require.NoError(t, mock.ExpectationsWereMet())
}

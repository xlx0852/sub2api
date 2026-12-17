//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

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

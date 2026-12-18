//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func repoFloatPtr(v float64) *float64 { return &v }

func TestUpsertModelRegistryRecomputesOfficialPriceRows(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &channelRepository{db: db}

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO models .* official_price`).
		WithArgs(
			"m-1", "openai", "M1", "", "", nil, nil, nil, []byte("null"), []byte(`["text"]`),
			false, false, false,
			false, []byte("[]"), "",
			true, false, false, false, "", "", []byte(`{"billing_mode":"token","currency":"USD","input_price":0.000002,"output_price":0.000008}`),
			int64(0), true,
		).
		WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow(int64(2)))
	mock.ExpectExec(`UPDATE model_prices p`).
		WithArgs("m-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	official := &domain.ModelOfficialPrice{
		BillingMode: "token", Currency: "USD",
		InputPrice: repoFloatPtr(2e-6), OutputPrice: repoFloatPtr(8e-6),
	}
	version, err := repo.UpsertModelRegistry(context.Background(), &domain.ModelRegistryEntry{
		ID: "m-1", Platform: "openai", DisplayName: "M1", Enabled: true,
		OfficialPrice: official,
	}, 0)
	require.NoError(t, err)
	require.Equal(t, int64(2), version)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertModelRegistryPreservesOfficialPriceWhenOmitted(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &channelRepository{db: db}

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO models .* official_price`).
		WithArgs(
			"m-1", "openai", "M1", "", "", nil, nil, nil, []byte("null"), []byte(`["text"]`),
			false, false, false,
			false, []byte("[]"), "",
			true, false, false, false, "", "", []byte("{}"),
			int64(0), false,
		).
		WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow(int64(2)))
	mock.ExpectCommit()

	version, err := repo.UpsertModelRegistry(context.Background(), &domain.ModelRegistryEntry{
		ID: "m-1", Platform: "openai", DisplayName: "M1", Enabled: true,
	}, 0)
	require.NoError(t, err)
	require.Equal(t, int64(2), version)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertModelRegistryClearingOfficialDowngradesRows(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &channelRepository{db: db}

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO models .* official_price`).
		WithArgs(
			"m-1", "openai", "M1", "", "", nil, nil, nil, []byte("null"), []byte(`["text"]`),
			false, false, false,
			false, []byte("[]"), "",
			true, false, false, false, "", "", []byte("{}"),
			int64(0), true,
		).
		WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow(int64(3)))
	mock.ExpectExec(`UPDATE model_prices\s+SET price_mode = 'manual'`).
		WithArgs("m-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	version, err := repo.UpsertModelRegistry(context.Background(), &domain.ModelRegistryEntry{
		ID: "m-1", Platform: "openai", DisplayName: "M1", Enabled: true,
		OfficialPrice: &domain.ModelOfficialPrice{},
	}, 0)
	require.NoError(t, err)
	require.Equal(t, int64(3), version)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertModelPricePersistsModeAndMultiplier(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &channelRepository{db: db}

	mock.ExpectExec(`INSERT INTO model_prices`).
		WithArgs(
			"m-1", (*int64)(nil), "token", "USD", "manual", (*int64)(nil),
			(*float64)(nil), float64(0), float64(5e-6), float64(2e-5), (*float64)(nil),
			(*float64)(nil), (*float64)(nil), (*float64)(nil), (*float64)(nil), (*float64)(nil),
			nil, nil, true, "official", float64(1.25),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err := repo.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", BillingMode: "token", Currency: "USD", FxMode: "manual",
		InputPrice: repoFloatPtr(5e-6), OutputPrice: repoFloatPtr(2e-5),
		Enabled: true, PriceMode: "official", PriceMultiplier: 1.25,
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

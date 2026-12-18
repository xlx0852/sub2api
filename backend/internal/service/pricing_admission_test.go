//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidatePricingAdmissionRejectsUnknownModel(t *testing.T) {
	resolver := NewModelPricingResolver(nil, newTestBillingServiceForResolver())
	require.ErrorIs(t, validatePricingAdmission(context.Background(), resolver, nil, "missing-model"), ErrPricingUnavailable)
	require.NoError(t, validatePricingAdmission(context.Background(), resolver, nil, "claude-sonnet-4"))
}

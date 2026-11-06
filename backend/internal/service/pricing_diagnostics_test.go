package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
)

func TestRuntimeDataMatchAndRetiredStaticLayer(t *testing.T) {
	s := NewPricingService(&config.Config{}, nil)
	s.pricingData["gpt-5.4"] = &LiteLLMModelPricing{InputCostPerToken: 1e-6}

	if key, ok := s.RuntimeDataMatch("gpt-5.4"); !ok || key != "gpt-5.4" {
		t.Fatalf("expected file-layer hit for gpt-5.4, got key=%q ok=%v", key, ok)
	}
	if _, ok := s.RuntimeDataMatch("gpt-9.9-unknown"); ok {
		t.Fatal("expected file-layer miss for unknown model")
	}
	// 静态常量层已随 Phase 4 退役：任何模型都不再命中。
	if kind, ok := s.StaticLayerMatch("gpt-5.4-unknown-suffix"); ok {
		t.Fatalf("static layer must be retired, got kind=%q", kind)
	}
}
func TestDescribeResolutionWithoutWiredServicesDoesNotPanic(t *testing.T) {
	r := &ModelPricingResolver{}
	report := r.DescribeResolution(context.Background(), "gpt-5.4", nil)
	if report == nil {
		t.Fatal("expected a report")
	}
	if report.WinningSource != "" || report.FailClosed {
		t.Fatalf("unexpected resolution result without wired services: %+v", report)
	}
	if len(report.Layers) != 5 {
		t.Fatalf("expected 5 layer reports, got %d", len(report.Layers))
	}
	for _, layer := range report.Layers[:2] {
		if !layer.Skipped {
			t.Fatalf("registry/policy should be skipped without group context: %+v", layer)
		}
	}
}

func TestDescribeResolutionWithGroupSkipsRegistryWhenUnwired(t *testing.T) {
	r := &ModelPricingResolver{}
	groupID := int64(7)
	report := r.DescribeResolution(context.Background(), "gpt-5.4", &groupID)
	if report == nil {
		t.Fatal("expected a report")
	}
	for _, layer := range report.Layers {
		if layer.Layer == PricingLayerRegistry && layer.Skipped {
			t.Fatal("registry layer should be probed when a group is given")
		}
	}
}

func TestDescribeCoverageAuditClassifiesGapModels(t *testing.T) {
	in := func(v float64) *float64 { return &v }

	registryRow := func(modelID string, inPrice, outPrice float64) *domain.ModelPriceRow {
		return &domain.ModelPriceRow{ModelID: modelID, InputPrice: in(inPrice), OutputPrice: in(outPrice)}
	}

	models := []domain.ModelRegistryEntry{
		{ID: "m-ok", Platform: "openai", Enabled: true, PriceRowCount: 1},
		{ID: "m-differs", Platform: "openai", Enabled: true, PriceRowCount: 2},
		{ID: "m-gap", Platform: "openai", Enabled: true, PriceRowCount: 0},
		{ID: "m-unpriced", Platform: "openai", Enabled: true, PriceRowCount: 0},
		{ID: "m-registry-only", Platform: "openai", Enabled: true, PriceRowCount: 1},
		{ID: "m-broken-row", Platform: "openai", Enabled: true, PriceRowCount: 1},
		{ID: "m-group-only", Platform: "openai", Enabled: true, PriceRowCount: 3},
		{ID: "m-policy-img", Platform: "openai", Enabled: true, PriceRowCount: 0},
		{ID: "m-retired", Platform: "openai", Enabled: false, Retired: true, PriceRowCount: 1},
	}

	deps := coverageAuditDeps{
		listModels: func(ctx context.Context) ([]domain.ModelRegistryEntry, error) {
			return models, nil
		},
		defaultRow: func(ctx context.Context, model string) (*domain.ModelPriceRow, error) {
			switch model {
			case "m-ok":
				return registryRow(model, 2e-6, 3e-5), nil
			case "m-differs":
				return registryRow(model, 5e-6, 3e-5), nil
			case "m-registry-only":
				return registryRow(model, 2e-6, 3e-5), nil
			case "m-broken-row":
				return registryRow(model, 2e-6, 3e-5), nil
			default:
				return nil, nil
			}
		},
		rowToPricing: func(ctx context.Context, row *domain.ModelPriceRow) (*ModelPricing, error) {
			if row.ModelID == "m-broken-row" {
				return nil, ErrPriceCostMissing
			}
			return &ModelPricing{
				Currency:            domain.PricingCurrencyUSD,
				InputPricePerToken:  *row.InputPrice,
				OutputPricePerToken: *row.OutputPrice,
			}, nil
		},
		legacyPricing: func(model string) (*ModelPricing, error) {
			switch model {
			case "m-ok", "m-broken-row", "m-gap", "m-differs":
				return &ModelPricing{InputPricePerToken: 2e-6, OutputPricePerToken: 3e-5}, nil
			default:
				return nil, nil
			}
		},
		legacySource: func(model string) string { return "static" },
		policyPricing: func(model string) (string, bool) {
			if model == "m-policy-img" {
				return "image", true
			}
			return "", false
		},
	}

	audit, err := describeCoverageAudit(context.Background(), deps)
	if err != nil {
		t.Fatalf("audit failed: %v", err)
	}

	if audit.TotalModels != 8 {
		t.Fatalf("expected 8 live models (retired skipped), got %d", audit.TotalModels)
	}
	if audit.Summary["skipped_retired_or_disabled"] != 1 {
		t.Fatalf("expected 1 skipped, got %v", audit.Summary)
	}
	if audit.Summary[CoverageStatusGroupRowOnly] != 1 {
		t.Fatalf("expected group_row_only=1, got %v", audit.Summary)
	}
	if audit.Summary[CoverageStatusPolicyPriced] != 1 {
		t.Fatalf("expected policy_priced=1, got %v", audit.Summary)
	}

	statuses := map[string]string{}
	for _, entry := range audit.Entries {
		statuses[entry.Model] = entry.Status
	}
	want := map[string]string{
		"m-differs":    CoverageStatusPriceDiffers,
		"m-gap":        CoverageStatusWouldFailClosed,
		"m-unpriced":   CoverageStatusUnpriced,
		"m-broken-row": CoverageStatusWouldFailClosed,
	}
	for model, wantStatus := range want {
		if got := statuses[model]; got != wantStatus {
			t.Fatalf("model %s: expected status %q, got %q", model, wantStatus, got)
		}
	}
	if _, ok := statuses["m-ok"]; ok {
		t.Fatal("ok model must not appear in problem entries")
	}
	if _, ok := statuses["m-registry-only"]; ok {
		t.Fatal("registry-only model must not appear in problem entries")
	}
	if _, ok := statuses["m-group-only"]; ok {
		t.Fatal("group-row-only model must not appear in problem entries")
	}
	if _, ok := statuses["m-policy-img"]; ok {
		t.Fatal("policy-priced model must not appear in problem entries")
	}
	if audit.Summary[CoverageStatusOK] != 1 || audit.Summary[CoverageStatusRegistryOnly] != 1 {
		t.Fatalf("expected ok=1 registry_only=1, got %v", audit.Summary)
	}
	for _, entry := range audit.Entries {
		if entry.Model == "m-broken-row" && entry.Note == "" {
			t.Fatal("broken row entry should carry a note")
		}
		if entry.LegacySource != "static" {
			t.Fatalf("legacy source not propagated for %s: %q", entry.Model, entry.LegacySource)
		}
	}
}

func TestDescribeCoverageAuditPropagatesListError(t *testing.T) {
	deps := coverageAuditDeps{
		listModels: func(ctx context.Context) ([]domain.ModelRegistryEntry, error) {
			return nil, errors.New("db down")
		},
	}
	if _, err := describeCoverageAudit(context.Background(), deps); err == nil {
		t.Fatal("expected list error to propagate")
	}
}

// 按次/按图/按视频计费的模型不该被 coverage 审计报成「无价」。
//
// Grok 的 imagine 系列在注册表里是 per-request/image 行，没有 token 单价；
// rowToPricing 对这类行返回 nil，导致审计把它们列进 unpriced。
func TestNonTokenRegistryPricingRecognisesMeteredModes(t *testing.T) {
	price := 0.03
	cases := []struct {
		name     string
		row      *domain.ModelPriceRow
		wantMode string
		wantOK   bool
	}{
		{"nil row", nil, "", false},
		{"token mode is not metered", &domain.ModelPriceRow{BillingMode: "token"}, "", false},
		{"per_request with price", &domain.ModelPriceRow{BillingMode: "per_request", PerRequestPrice: &price}, "per_request", true},
		{"per_request without price", &domain.ModelPriceRow{BillingMode: "per_request"}, "per_request", false},
		{"image with output price", &domain.ModelPriceRow{BillingMode: "image", ImageOutputPrice: &price}, "image", true},
		{"image with tiers", &domain.ModelPriceRow{BillingMode: "image", ImageTiers: []byte(`[{"tier":"1K"}]`)}, "image", true},
		{"image without price or tiers", &domain.ModelPriceRow{BillingMode: "image"}, "image", false},
		{"video mode", &domain.ModelPriceRow{BillingMode: "video"}, "video", true},
	}
	for _, tc := range cases {
		mode, ok := nonTokenRegistryPricing(tc.row)
		if ok != tc.wantOK || mode != tc.wantMode {
			t.Errorf("%s: got (%q,%v) want (%q,%v)", tc.name, mode, ok, tc.wantMode, tc.wantOK)
		}
	}
}

// 端到端：注册表行是 per-request 且带价的模型，审计应归为 metered_non_token 而不是 unpriced。
func TestCoverageAuditTreatsMeteredModelsAsCovered(t *testing.T) {
	price := 0.03
	deps := coverageAuditDeps{
		listModels: func(ctx context.Context) ([]domain.ModelRegistryEntry, error) {
			return []domain.ModelRegistryEntry{
				{ID: "grok-imagine", Platform: "grok", Enabled: true, PriceRowCount: 0},
			}, nil
		},
		defaultRow: func(ctx context.Context, model string) (*domain.ModelPriceRow, error) {
			return &domain.ModelPriceRow{
				ModelID: model, BillingMode: "per_request", PerRequestPrice: &price,
			}, nil
		},
		rowToPricing: func(ctx context.Context, row *domain.ModelPriceRow) (*ModelPricing, error) {
			// 按次计费行没有 token 价，converter 返回 nil。
			return nil, nil
		},
		legacyPricing: func(model string) (*ModelPricing, error) { return nil, nil },
		legacySource:  func(model string) string { return "none" },
		policyPricing: func(model string) (string, bool) { return "", false },
	}

	audit, err := describeCoverageAudit(context.Background(), deps)
	if err != nil {
		t.Fatalf("audit failed: %v", err)
	}
	if audit.Summary[CoverageStatusMeteredNonToken] != 1 {
		t.Fatalf("expected metered_non_token=1, got %v", audit.Summary)
	}
	if audit.Summary[CoverageStatusUnpriced] != 0 {
		t.Fatalf("metered model must not be unpriced, got %v", audit.Summary)
	}
	if len(audit.Entries) != 0 {
		t.Fatalf("metered model must not appear in problem entries: %+v", audit.Entries)
	}
}

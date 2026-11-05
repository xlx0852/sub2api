## ADDED Requirements

### Requirement: Registry is the single live price source

The system SHALL resolve every charged unit price from the `model_prices` registry
(group row first, then the platform default row) through the unified pricing pipeline,
and no other pricing layer SHALL override a resolved registry price once the retirement
is complete.

#### Scenario: Registry hit wins

- **WHEN** a model has a `model_prices` row for the group or a platform default row
- **THEN** the charge uses that row and the recorded provenance is `registry`

#### Scenario: Adding a model touches one place

- **WHEN** a new model family is introduced with official prices
- **THEN** only the registry seed or row is touched; no Go constant, embedded catalog
  pricing entry, or runtime pricing file edit is required

### Requirement: Fail closed when the registry has no price

The system SHALL return `ErrModelPricingUnavailable` when no registry row exists for a
model, and no code constant, catalog fallback, or pricing file SHALL supply a substitute
price. Existing settlement policies for missing pricing (such as the OpenAI zero-cost
settlement) SHALL keep their behavior.

#### Scenario: Unpriced model is rejected

- **WHEN** a charge resolves a model with no registry row
- **THEN** billing fails closed with `ErrModelPricingUnavailable` and the settlement
  policy for missing pricing behaves exactly as before

### Requirement: Resolution provenance is observable

The system SHALL provide an admin diagnostic that reports, for any model and group,
which pricing layers hold data and which layer wins, and SHALL record the winning
source on each charge.

#### Scenario: Diagnose a price report

- **WHEN** an admin queries the resolution diagnostic for a model and group
- **THEN** the response lists each layer's data presence and the winning source without
  charging a request

#### Scenario: Coverage audit gates layer retirement

- **WHEN** the coverage audit runs before a retirement step
- **THEN** it lists every live model that would change price or fail closed if the
  legacy layers were removed, and the step is blocked while the list is non-empty

### Requirement: One switch surface for pricing source

During migration windows the system SHALL expose consolidated pricing switches, and
after the soak window the legacy switches (`pricing_pipeline`, `model_pricing_source`)
and the `pricing.pipeline` config fallback SHALL be removed, with old values rejected.

#### Scenario: Legacy switches removed

- **WHEN** the soak release completes with clean dual-run logs
- **THEN** the settings endpoint accepts only the consolidated switch and returns an
  error for `pricing_pipeline` or `model_pricing_source` values

### Requirement: No second embedded pricing dataset

The binary SHALL NOT carry a runtime pricing dataset outside the registry: the OpenAI
static pricing constants, the embedded catalog `fallback_pricing` block, and the
runtime pricing file layer (hot reload, remote download, `pricing.fallback_file`) SHALL
be removed once the registry default rows cover every live model.

#### Scenario: Code carries no price table

- **WHEN** the cleanup release builds
- **THEN** `PricingService` contains no model-name variant, family, or prefix price
  matching, and the resolver test suite passes without fixture pricing files

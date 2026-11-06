## ADDED Requirements

### Requirement: A key reports the models it can call

The system SHALL expose `GET /api/v1/keys/:id/models` for the authenticated owner of the key,
returning the models that key can actually call, together with the key's group and platform.

#### Scenario: Owner reads their key's models

- **WHEN** the owner requests the model list for their key
- **THEN** the response contains the model IDs the gateway would serve for that key's group,
  plus the group id and platform

#### Scenario: Another user's key is not readable

- **WHEN** a user requests the model list for a key they do not own
- **THEN** the endpoint responds as not found, without disclosing the key's group or models

#### Scenario: Key without a group

- **WHEN** the key has no group bound
- **THEN** the response returns an empty model list with a null group id instead of an error

### Requirement: The panel and the client agree on the model list

The system SHALL resolve a key's available models with the same implementation used by the
gateway `GET /v1/models` for that key's group, covering account `model_mapping` aggregation,
the group's custom model list override, and the OpenAI catalog merge.

#### Scenario: Same key, both views

- **WHEN** the same key queries `/v1/models` and the key model list endpoint
- **THEN** both return the same model IDs (order included)

#### Scenario: Custom model list override applies to both

- **WHEN** a group enables a custom model list
- **THEN** both the panel and `/v1/models` reflect that filtered list rather than the raw
  account mappings

### Requirement: Model visibility survives narrow screens

The models administration page SHALL remain usable at phone widths: list rows and diagnostic
results SHALL reflow into stacked cards instead of requiring horizontal scrolling, and form
fields SHALL start at one column.

#### Scenario: Admin inspects a model on a phone

- **WHEN** the models page is opened below the table breakpoint
- **THEN** each model renders as a card with its status and actions, and running diagnostics
  renders the layer and coverage results as stacked rows

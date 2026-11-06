## ADDED Requirements

### Requirement: A group accepts only its platform's request protocol

A group's platform determines which inbound protocol it serves. Requests in another protocol
SHALL be rejected with a 403 that names the mismatch, rather than being silently adapted.

#### Scenario: OpenAI-platform group receives an Anthropic request

- **WHEN** a client sends `POST /v1/messages` to a group whose platform is `openai`
- **THEN** the gateway responds 403 with a message stating the group does not support
  `/v1/messages` and to use an Anthropic group

#### Scenario: OpenAI-platform group receives an OpenAI request

- **WHEN** a client sends `POST /v1/chat/completions` to that group
- **THEN** the request is scheduled and forwarded normally

### Requirement: Upstream protocol support is verified before changing a group's platform

Before switching accounts and their group between platforms, the operator SHALL verify the
upstream serves the target protocol with that account's credentials.

#### Scenario: Probing before the switch

- **WHEN** an operator considers moving a group to the OpenAI platform
- **THEN** `/v1/models` and a real `/v1/chat/completions` call are tested against each
  distinct upstream base URL and model first, and the observed results are recorded

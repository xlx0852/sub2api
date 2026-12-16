package service

import (
	"net/url"
	"strings"
)

const (
	openCodeInferenceBaseURL   = "https://opencode.ai/inference"
	openCodeGoInferenceBaseURL = openCodeInferenceBaseURL + "/go"
)

// normalizeOpenCodeBaseURL maps both the retired /zen base URLs and current
// /inference base URLs to the canonical OpenCode inference roots. Paths that
// identify an endpoint family (for example /openai/v1) are reduced too, so
// callers never append a second /v1 or /openai segment.
func normalizeOpenCodeBaseURL(raw string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil {
		return "", false
	}
	if parsed.Scheme != "https" || parsed.Host != "opencode.ai" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.RawPath != "" {
		return "", false
	}

	path := strings.TrimRight(parsed.Path, "/")
	switch path {
	case "/zen", "/zen/v1", "/inference", "/inference/v1", "/inference/openai", "/inference/openai/v1":
		parsed.Path = "/inference"
		return parsed.String(), true
	case "/zen/go", "/zen/go/v1", "/inference/go", "/inference/go/v1", "/inference/go/openai", "/inference/go/openai/v1":
		parsed.Path = "/inference/go"
		return parsed.String(), true
	default:
		return "", false
	}
}

func isOpenCodeGoBaseURL(raw string) bool {
	normalized, ok := normalizeOpenCodeBaseURL(raw)
	return ok && strings.EqualFold(normalized, openCodeGoInferenceBaseURL)
}

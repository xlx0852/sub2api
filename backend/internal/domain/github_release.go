// Package domain —— 自 internal/service 机械搬移。
package domain

// GitHubRelease represents GitHub API response (subset used by version sync).
type GitHubRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

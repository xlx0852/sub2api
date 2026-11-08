package service

// Antigravity 平台已下线（openspec: remove-antigravity-platform），但后台设置项
// `antigravity_user_agent_version` 仍保留（避免既有配置文件解析失败、并让历史数据可读）。
// 这里内联原先位于 internal/pkg/antigravity 的两个纯函数，供设置读写路径使用。

import (
	"regexp"
	"strings"
)

// antigravityDefaultUserAgentVersion 是设置缺失时的回退版本号。
const antigravityDefaultUserAgentVersion = "2.9.1"

var antigravityUserAgentVersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// normalizeAntigravityUserAgentVersion 校验并归一化版本号；非法值返回空串。
func normalizeAntigravityUserAgentVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" || !antigravityUserAgentVersionPattern.MatchString(version) {
		return ""
	}
	return version
}

// antigravityDefaultUserAgentVersionValue 返回内置默认版本号。
func antigravityDefaultUserAgentVersionValue() string {
	return antigravityDefaultUserAgentVersion
}

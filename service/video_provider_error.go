package service

import (
	"regexp"
	"strings"
)

var videoProviderSensitiveText = regexp.MustCompile(`(?i)https?://[^\s<>"']+|(?:bearer\s+|sk-)[a-z0-9._-]+|(?:api[_-]?key|token|secret)\s*[:=]\s*[^\s,;]+`)

// MediaVideoErrorMessage 将供应商失败原因转为面向用户的提示，不暴露原始地址及凭证。
func MediaVideoErrorMessage(message string) string {
	readable := firstReadableVideoError(message) != ""
	message = strings.TrimSpace(videoProviderSensitiveText.ReplaceAllString(message, "[已隐藏]"))
	if message == "" {
		return ""
	}
	if readable {
		return firstReadableVideoError(message)
	}
	return videoTaskErrorHint("", strings.ReplaceAll(message, "[已隐藏]", "[redacted]"))
}

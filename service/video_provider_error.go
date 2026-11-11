package service

import (
	"regexp"
	"strings"
)

var videoProviderSensitiveText = regexp.MustCompile(`(?i)https?://[^\s<>"']+|(?:bearer\s+|sk-)[a-z0-9._-]+|(?:api[_-]?key|token|secret)\s*[:=]\s*[^\s,;]+`)

// videoDurationLimitText 匹配供应商报告的时长上限与实际时长，例如 "should be at most 15s, got 25.731s"。
var videoDurationLimitText = regexp.MustCompile(`(?i)at most\s+(\d+(?:\.\d+)?)\s*s,?\s+got\s+(\d+(?:\.\d+)?)\s*s`)

// videoDurationLimitHint 保留供应商给出的上限和实际值，让用户知道需要裁剪到多长；匹配不到时回退通用提示。
func videoDurationLimitHint(combined string) string {
	if m := videoDurationLimitText.FindStringSubmatch(combined); m != nil {
		return "参考素材时长超出上限（最长 " + m[1] + " 秒，当前 " + m[2] + " 秒），请裁剪后重新上传"
	}
	return "视频或参考素材时长不受支持，请调整时长后重试"
}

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

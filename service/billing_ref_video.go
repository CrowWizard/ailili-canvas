package service

import "strings"

// 空值视为 any，让没有声明参考视频维度的规则继续作为通配。
func billingRefVideoRule(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "any"
	}
	return value
}

func billingRefVideoValid(value string) bool {
	switch billingRefVideoRule(value) {
	case "any", "on", "off":
		return true
	}
	return false
}

func billingReferencePresent(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return false
}

// 递归查找请求里的参考视频，覆盖 input_video、content[].video_url 与 metadata.input.media。
func billingHasReferenceVideo(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for _, field := range []string{"type", "role"} {
			if kind, _ := v[field].(string); kind == "reference_video" || kind == "video_url" {
				return true
			}
		}
		for key, item := range v {
			if videoReferenceRole(key) == "reference_video" && billingReferencePresent(item) || billingHasReferenceVideo(item) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if billingHasReferenceVideo(item) {
				return true
			}
		}
	}
	return false
}

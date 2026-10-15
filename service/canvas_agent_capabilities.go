package service

import (
	"math"
	"strings"
)

func validateAgentVideoSeconds(modelName string, seconds float64) string {
	if math.Trunc(seconds) != seconds {
		return "视频时长必须是整数秒"
	}
	key := strings.ToLower(modelName)
	switch {
	case strings.Contains(key, "cogvideox-3") && seconds != 5 && seconds != 10:
		return "当前 CogVideoX-3 模型仅支持 5 或 10 秒"
	case (strings.Contains(key, "seedance-2-5") || strings.Contains(key, "seedance2-5") || strings.Contains(key, "seedance-25")) && (seconds < 4 || seconds > 30):
		return "当前 Seedance 2.5 模型仅支持 4-30 秒"
	case strings.Contains(key, "seedance") && (seconds < 4 || seconds > 15):
		return "当前 Seedance 模型仅支持 4-15 秒"
	case (strings.Contains(key, "kling-v3") || strings.Contains(key, "kling-3-0")) && (seconds < 3 || seconds > 15):
		return "当前 Kling 3 模型仅支持 3-15 秒"
	case (strings.Contains(key, "kling-v2-6") || strings.Contains(key, "kling-2-6")) && seconds != 5 && seconds != 10:
		return "当前 Kling 2.6 模型仅支持 5 或 10 秒"
	case strings.Contains(key, "grok") && (seconds < 1 || seconds > 15):
		return "Grok 视频模型仅支持 1-15 秒"
	case !strings.Contains(key, "seedance") && !strings.Contains(key, "kling") && !strings.Contains(key, "grok") && (seconds < 1 || seconds > 30):
		return "当前视频模型仅支持 1-30 秒"
	}
	return ""
}

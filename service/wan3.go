package service

import "strings"

func IsWan3VideoModelName(modelName string) bool {
	model := strings.ToLower(strings.TrimSpace(modelName))
	model = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(model, ".", "-"), "_", "-"), "/", "-")
	return model == "wan3" || strings.HasPrefix(model, "wan3-") || strings.HasPrefix(model, "wan-3-")
}

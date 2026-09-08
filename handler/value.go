package handler

import (
	"fmt"
	"strconv"
	"strings"
)

func toStringSafe(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func isEmptyValue(value any) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case []string:
		return len(typed) == 0
	}
	return false
}

func boolLike(value any) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(toStringSafe(value)))
	return err == nil && parsed
}

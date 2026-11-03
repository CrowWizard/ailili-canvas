package service

import "strings"

// 仅裁剪公开响应，保留存储快照供成功购买后的独立克隆使用。
func hideShowcasePrompts(value any) {
    switch current := value.(type) {
    case map[string]any:
        switch current["type"] {
        case "text", "config", "group", "director":
            if metadata, ok := current["metadata"].(map[string]any); ok {
                delete(metadata, "content")
            }
        }
        for key, child := range current {
            if strings.Contains(strings.ToLower(key), "prompt") || key == "composerContent" || key == "audioInstructions" {
                delete(current, key)
                continue
            }
            hideShowcasePrompts(child)
        }
    case []any:
        for _, child := range current { hideShowcasePrompts(child) }
    }
}

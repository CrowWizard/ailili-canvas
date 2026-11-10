package service

import (
	"encoding/json"
	"errors"
	"mime"
	"strings"
)

// 提示词与时长放在顶层，供应商参数及参考素材统一放入 metadata。
func SeedanceVideoBody(body []byte, contentType string) ([]byte, string, error) {
	kind, _, err := mime.ParseMediaType(contentType)
	if contentType != "" && (err != nil || kind != "application/json") {
		return nil, "", errors.New("Seedance metadata 协议仅支持 JSON 请求")
	}
	var fields map[string]any
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return nil, "", errors.New("Seedance 请求必须是 JSON 对象")
	}
	modelName, _ := fields["model"].(string)
	if strings.TrimSpace(modelName) == "" {
		return nil, "", errors.New("Seedance 模型不能为空")
	}
	nested := map[string]any{}
	if raw, exists := fields["metadata"]; exists {
		var ok bool
		if nested, ok = raw.(map[string]any); !ok {
			return nil, "", errors.New("Seedance metadata 必须是对象")
		}
	}
	metadata := map[string]any{}
	for _, key := range []string{"resolution", "ratio", "generate_audio", "watermark", "omni_reference_task_type"} {
		if value, exists := fields[key]; exists {
			metadata[key] = value
		} else if value, exists := nested[key]; exists {
			metadata[key] = value
		}
	}
	if metadata["resolution"] == nil {
		metadata["resolution"] = billingFirst(fields, "resolution_name", "size")
		if metadata["resolution"] == nil {
			delete(metadata, "resolution")
		}
	}
	if metadata["ratio"] == nil && fields["aspect_ratio"] != nil {
		metadata["ratio"] = fields["aspect_ratio"]
	}
	var texts []string
	var references []any
	for _, source := range []map[string]any{fields, nested} {
		if raw, exists := source["content"]; exists {
			if err := seedanceMetadataContent(raw, &texts, &references); err != nil {
				return nil, "", err
			}
		}
	}
	prompt, _ := fields["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		prompt = strings.Join(texts, "\n")
	}
	if strings.TrimSpace(prompt) == "" {
		return nil, "", errors.New("Seedance 提示词不能为空")
	}
	if len(references) > 0 {
		metadata["content"] = references
	}
	out := map[string]any{"model": modelName, "prompt": prompt, "metadata": metadata}
	if seconds := billingFirst(fields, "seconds", "duration"); seconds != nil {
		out["seconds"] = seconds
	}
	encoded, err := json.Marshal(out)
	return encoded, "application/json", err
}

func seedanceMetadataContent(raw any, texts *[]string, references *[]any) error {
	items, ok := raw.([]any)
	if !ok {
		return errors.New("Seedance content 必须是数组")
	}
	for _, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			return errors.New("Seedance 素材必须是对象")
		}
		kind, _ := item["type"].(string)
		if kind == "text" {
			value, ok := item["text"].(string)
			if !ok || strings.TrimSpace(value) == "" {
				return errors.New("Seedance 文本项不能为空")
			}
			*texts = append(*texts, value)
			continue
		}
		role, _ := item["role"].(string)
		valid := kind == "image_url" && (role == "reference_image" || role == "first_frame" || role == "last_frame") ||
			kind == "video_url" && role == "reference_video" || kind == "audio_url" && role == "reference_audio"
		media, _ := item[kind].(map[string]any)
		address, _ := media["url"].(string)
		if !valid || strings.TrimSpace(address) == "" {
			return errors.New("Seedance 素材类型、角色或地址无效")
		}
		*references = append(*references, map[string]any{"type": kind, "role": role,
			kind: map[string]any{"url": address}})
	}
	return nil
}

package service

import (
	"encoding/json"
	"errors"
)

// 出站请求严格使用已确认的字段，不透传 Ark 参数和站内配置。
func SeedanceTunVideoBody(body []byte, contentType string) ([]byte, string, error) {
	var fields map[string]any
	if json.Unmarshal(body, &fields) != nil {
		return body, contentType, nil
	}
	content, _ := fields["content"].([]any)
	flat := map[string]any{}
	for _, key := range []string{"model", "prompt", "aspect_ratio", "images", "videos", "seconds", "resolution"} {
		if value, exists := fields[key]; exists {
			flat[key] = value
		}
	}
	if flat["seconds"] == nil && fields["duration"] != nil {
		flat["seconds"] = fields["duration"]
	}
	if flat["aspect_ratio"] == nil && fields["ratio"] != nil {
		flat["aspect_ratio"] = fields["ratio"]
	}
	if flat["resolution"] == nil {
		if value := billingFirst(fields, "resolution_name", "size"); value != nil {
			flat["resolution"] = value
		}
	}
	for _, raw := range content {
		item, _ := raw.(map[string]any)
		kind, _ := item["type"].(string)
		if kind == "text" {
			flat["prompt"] = item["text"]
			continue
		}
		role, _ := item["role"].(string)
		nested, _ := item[kind].(map[string]any)
		url, _ := nested["url"].(string)
		field := ""
		if kind == "image_url" && role == "reference_image" {
			field = "images"
		}
		if kind == "video_url" && role == "reference_video" {
			field = "videos"
		}
		if field == "" || url == "" {
			return body, contentType, errors.New("Seedance 平铺格式不支持该素材角色或缺少地址")
		}
		items, _ := flat[field].([]any)
		flat[field] = append(items, url)
	}
	encoded, err := json.Marshal(flat)
	return encoded, "application/json", err
}

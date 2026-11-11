package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/CrowWizard/canvas/model"
)

// WangpaiVideoBody 按当前 Key 的目录转换，不推断短 ID，也不覆盖多条素材。
func WangpaiVideoBody(ctx context.Context, channel model.ModelChannel, body []byte, contentType string) ([]byte, string, error) {
	fields, err := videoRequestFields(body, contentType)
	if err != nil {
		return nil, "", err
	}
	name, _ := fields["model"].(string)
	schema, err := wangpaiModelForChannel(ctx, channel, name)
	if err != nil {
		return nil, "", err
	}
	inputs, err := wangpaiRequestInputs(ctx, fields, schema)
	if err != nil {
		return nil, "", err
	}
	encoded, err := json.Marshal(map[string]any{"modelId": schema.ID, "inputs": inputs})
	return encoded, "application/json", err
}

func wangpaiRequestValues(fields map[string]any) (map[string]any, map[string][]string, error) {
	values := map[string]any{}
	prompt, _ := fields["prompt"].(string)
	if prompt == "" {
		items, _ := fields["content"].([]any)
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			if item["type"] == "text" {
				if text, ok := item["text"].(string); ok {
					prompt += text + "\n"
				}
			}
		}
	}
	values["prompt"] = strings.TrimSpace(prompt)
	values["seconds"] = billingFirst(fields, "seconds", "duration")
	values["resolution"] = billingFirst(fields, "resolution", "resolution_name")
	values["ratio"] = billingFirst(fields, "ratio", "aspect_ratio")
	values["audio"] = fields["generate_audio"]
	metadata, _ := fields["metadata"].(map[string]any)
	parameters, _ := metadata["parameters"].(map[string]any)
	for kind, key := range map[string]string{"resolution": "resolution", "ratio": "ratio", "audio": "generate_audio"} {
		if values[kind] == nil {
			values[kind] = parameters[key]
		}
	}
	references := []videoReference{}
	if err := collectVideoReferences(fields, "", &references); err != nil {
		return nil, nil, err
	}
	groups := map[string][]string{}
	for _, ref := range references {
		if ref.Role != "reference_image" && ref.Role != "reference_video" && ref.Role != "reference_audio" {
			return nil, nil, errors.New("王牌当前仅支持目录中的普通参考素材槽位，不支持首尾帧角色")
		}
		if ref.Value == "" {
			return nil, nil, errors.New("王牌参考素材需要 URL")
		}
		groups[ref.Role] = append(groups[ref.Role], ref.Value)
	}
	return values, groups, nil
}

func wangpaiRequestInputs(ctx context.Context, fields map[string]any, schema wangpaiModel) (map[string]any, error) {
	if schema.PerSecondBilling {
		return nil, errors.New("王牌按源视频秒计费模型需独立接入")
	}
	values, groups, err := wangpaiRequestValues(fields)
	if err != nil {
		return nil, err
	}
	slots := map[string]int{}
	hasAudio := false
	for _, input := range schema.Inputs {
		kind := wangpaiInputKind(input)
		slots[kind]++
		hasAudio = hasAudio || kind == "audio"
	}
	for role, refs := range groups {
		if len(refs) > slots[role] {
			return nil, fmt.Errorf("王牌模型 %s 槽位不足，请减少素材", role)
		}
	}
	if !hasAudio && fmt.Sprint(values["audio"]) == "true" {
		return nil, errors.New("王牌模型目录未声明生成声音开关")
	}
	inputs := map[string]any{}
	offsets := map[string]int{}
	for _, input := range schema.Inputs {
		kind := wangpaiInputKind(input)
		value := values[kind]
		if refs, ok := groups[kind]; ok {
			value = nil
			if offsets[kind] < len(refs) {
				value = refs[offsets[kind]]
				offsets[kind]++
			}
		}
		if value == "" {
			value = nil
		}
		if value == nil && strings.HasSuffix(input.Type, "Url") {
			if input.Required {
				return nil, fmt.Errorf("王牌模型缺少必填参考素材 %s", input.ID)
			}
			continue
		}
		if value == nil && (kind == "seconds" || input.Required && (kind == "resolution" || kind == "ratio")) {
			return nil, fmt.Errorf("王牌视频请求必须明确指定参数 %s", input.ID)
		}
		if value == nil {
			value = input.Default
		}
		if value == nil {
			if input.Required {
				return nil, fmt.Errorf("王牌模型缺少必填参数 %s，请检查目录配置", input.ID)
			}
			continue
		}
		normalized, err := wangpaiInputValue(input, value)
		if err != nil {
			return nil, err
		}
		inputs[input.ID] = normalized
	}
	return storeWangpaiInlineReferences(ctx, inputs, schema)
}

// 全部字段与槽位通过后才转存内联素材，拒绝请求不产生部分上传。
func storeWangpaiInlineReferences(ctx context.Context, inputs map[string]any, schema wangpaiModel) (map[string]any, error) {
	for _, input := range schema.Inputs {
		value, ok := inputs[input.ID].(string)
		if ok && strings.HasSuffix(input.Type, "Url") && strings.HasPrefix(value, "data:") {
			value, err := wangpaiStoreDataURL(ctx, value)
			if err != nil {
				return nil, err
			}
			inputs[input.ID] = value
		}
	}
	return inputs, nil
}

func wangpaiInputValue(input wangpaiModelInput, value any) (any, error) {
	invalid := fmt.Errorf("王牌参数 %s 不符合当前目录的类型或可选值", input.ID)
	text := fmt.Sprint(value)
	switch input.Type {
	case "enum":
		for _, option := range input.Options {
			if strings.EqualFold(option, text) {
				return option, nil
			}
		}
	case "boolean":
		if flag, ok := value.(bool); ok {
			return flag, nil
		}
		if text == "true" || text == "false" {
			return text == "true", nil
		}
	case "number":
		number, err := strconv.ParseFloat(text, 64)
		if err == nil && !math.IsInf(number, 0) && !math.IsNaN(number) &&
			(input.Min == nil || number >= *input.Min) && (input.Max == nil || number <= *input.Max) {
			return number, nil
		}
	case "text":
		if _, ok := value.(string); ok && (input.Max == nil || float64(len(utf16.Encode([]rune(text)))) <= *input.Max) {
			return text, nil
		}
	case "imageUrl", "videoUrl", "audioUrl":
		if _, ok := value.(string); !ok {
			return nil, invalid
		}
		if strings.HasPrefix(text, "data:") {
			if _, err := videoDataURL(text, 50<<20); err == nil {
				return text, nil
			}
			return nil, invalid
		}
		parsed, err := url.Parse(text)
		if err == nil && parsed.Host != "" && parsed.User == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") {
			return text, nil
		}
	}
	return nil, invalid
}

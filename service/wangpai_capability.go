package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

// 参数语义只用于连接站内控件，出站键名和枚举值始终取目录声明。
func wangpaiInputKind(input wangpaiModelInput) string {
	switch input.Type {
	case "imageUrl":
		return "reference_image"
	case "videoUrl":
		return "reference_video"
	case "audioUrl":
		return "reference_audio"
	}
	key := strings.ToLower(input.ID)
	label := strings.ToLower(input.Label)
	switch {
	case key == "prompt" || label == "提示词":
		return "prompt"
	case key == "duration" || key == "seconds" || strings.Contains(label, "时长"):
		return "seconds"
	case key == "quality" || key == "resolution" || strings.Contains(label, "画质") || strings.Contains(label, "清晰度"):
		return "resolution"
	case key == "aspect_ratio" || key == "ratio" || strings.Contains(label, "比例") || strings.Contains(label, "画幅"):
		return "ratio"
	case input.Type == "boolean" && (key == "generate_audio" || key == "with_audio" || key == "audio" ||
		strings.Contains(label, "声音") || strings.Contains(label, "生成音频")):
		return "audio"
	}
	return ""
}

func resolveWangpaiVideoCapability(channel model.ModelChannel, name string, rule *model.VideoCapability) (*model.VideoCapability, error) {
	if !IsWangpaiChannel(channel) {
		return rule, nil
	}
	if rule != nil && rule.Template != "wangpai-wan3" {
		return nil, errors.New("王牌渠道必须使用 wangpai-wan3 模板")
	}
	if rule == nil {
		base, err := videoCapabilityTemplate("wangpai-wan3")
		if err != nil {
			return nil, err
		}
		rule = &base
	}
	schema, err := wangpaiModelForChannel(context.Background(), channel, name)
	if err != nil {
		return nil, err
	}
	return wangpaiSchemaCapability(rule, schema)
}

func wangpaiSchemaCapability(rule *model.VideoCapability, schema wangpaiModel) (*model.VideoCapability, error) {
	if schema.PerSecondBilling {
		return nil, errors.New("王牌按源视频秒计费模型需独立接入，不能作为普通视频生成模型")
	}
	data, _ := json.Marshal(rule)
	var selected model.VideoCapability
	if err := json.Unmarshal(data, &selected); err != nil {
		return nil, err
	}
	counts := map[string]int{}
	selected.Output.GenerateAudio = false
	selected.Output.SmartDuration = false
	selected.Output.RequireSeconds = true
	selected.Output.RequireResolution = false
	selected.Output.RequireRatio = false
	selected.Output.OmitResolution = true
	selected.Output.OmitRatio = true
	hasDuration := false
	for _, input := range schema.Inputs {
		kind := wangpaiInputKind(input)
		switch kind {
		case "reference_image", "reference_video", "reference_audio":
			counts[kind]++
		case "seconds":
			hasDuration = true
			if err := wangpaiDurationCapability(&selected.Output, input, rule.Output.SmartDuration); err != nil {
				return nil, err
			}
		case "resolution", "ratio":
			if kind == "resolution" {
				selected.Output.RequireResolution = rule.Output.RequireResolution || input.Required
				selected.Output.OmitResolution = false
			}
			if kind == "ratio" {
				selected.Output.RequireRatio = rule.Output.RequireRatio || input.Required
				selected.Output.OmitRatio = false
			}
			allowed := &selected.Output.Resolutions
			if kind == "ratio" {
				allowed = &selected.Output.Ratios
			}
			if input.Type != "enum" {
				return nil, fmt.Errorf("王牌参数 %s 缺少枚举声明", input.ID)
			}
			*allowed = wangpaiOptionIntersection(*allowed, input.Options)
			if len(*allowed) == 0 {
				return nil, fmt.Errorf("王牌参数 %s 与平台规则没有交集", input.ID)
			}
		case "audio":
			selected.Output.GenerateAudio = rule.Output.GenerateAudio
		}
	}
	if !hasDuration {
		return nil, errors.New("王牌生成模型缺少时长参数，无法应用 Wan 3 时长规则")
	}
	for role, limit := range selected.Inputs {
		limit.MaxCount = min(limit.MaxCount, counts[role])
		selected.Inputs[role] = limit
	}
	return &selected, nil
}

func wangpaiDurationCapability(output *model.VideoOutputLimits, input wangpaiModelInput, smart bool) error {
	if input.Type == "enum" {
		values := []float64{}
		for _, option := range input.Options {
			number, err := strconv.ParseFloat(option, 64)
			if err != nil {
				continue
			}
			if number == -1 && smart {
				output.SmartDuration = true
				continue
			}
			if number >= output.MinSeconds && number <= output.MaxSeconds && number == float64(int(number)) {
				values = append(values, number)
			}
		}
		if len(values) == 0 {
			return errors.New("王牌时长档位与平台范围没有交集")
		}
		slices.Sort(values)
		output.SecondsOptions = slices.Compact(values)
		output.MinSeconds = output.SecondsOptions[0]
		output.MaxSeconds = output.SecondsOptions[len(output.SecondsOptions)-1]
		return nil
	}
	if input.Type != "number" {
		return errors.New("王牌时长参数类型不受支持")
	}
	if input.Min != nil {
		output.MinSeconds = max(output.MinSeconds, *input.Min)
	}
	if input.Max != nil {
		output.MaxSeconds = min(output.MaxSeconds, *input.Max)
	}
	if output.MinSeconds > output.MaxSeconds {
		return errors.New("王牌时长范围与平台范围没有交集")
	}
	return nil
}

func wangpaiOptionIntersection(allowed, options []string) []string {
	result := []string{}
	for _, value := range allowed {
		if slicesVideoContains(options, value) {
			result = append(result, value)
		}
	}
	return result
}

// 对多个可路由王牌渠道取共同能力，避免界面承诺某个随机渠道不支持的档位。
func decorateWangpaiVideoModels(models []model.AIModel) ([]model.AIModel, error) {
	if len(models) == 0 {
		return models, nil
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return nil, err
	}
	return wangpaiVideoModelsForChannels(models, settings.Private.Channels)
}

func wangpaiVideoModelsForChannels(models []model.AIModel, channels []model.ModelChannel) ([]model.AIModel, error) {
	result := make([]model.AIModel, 0, len(models))
	for _, ai := range models {
		var selected *model.VideoCapability
		applicable := false
		unavailable := false
		for _, channel := range channels {
			if !channel.Enabled || !IsWangpaiChannel(channel) || !slices.Contains(channel.PlatformModels(), ai.ModelID) {
				continue
			}
			applicable = true
			rule, err := parseVideoCapability(ai.Capabilities)
			if err == nil {
				rule, err = resolveWangpaiVideoCapability(channel, ai.ModelID, rule)
			}
			if err != nil {
				unavailable = true
				break
			}
			if selected != nil {
				rule, err = intersectWangpaiCapabilities(selected, rule)
			}
			if err != nil {
				unavailable = true
				break
			}
			selected = rule
		}
		// 目录不可用时不展示该模型，不阻断其它协议的模型列表。
		if unavailable {
			continue
		}
		if applicable {
			if validateVideoCapabilityChannels(*selected, ai.ModelID, channels) != nil {
				continue
			}
			root := map[string]any{}
			if json.Unmarshal([]byte(ai.Capabilities), &root) != nil || root == nil {
				root = map[string]any{}
			}
			root["video"] = selected
			data, err := json.Marshal(root)
			if err != nil {
				return nil, err
			}
			ai.Capabilities = string(data)
		}
		result = append(result, ai)
	}
	return result, nil
}

func intersectWangpaiCapabilities(left, right *model.VideoCapability) (*model.VideoCapability, error) {
	right.Output.Resolutions = wangpaiOptionIntersection(left.Output.Resolutions, right.Output.Resolutions)
	right.Output.Ratios = wangpaiOptionIntersection(left.Output.Ratios, right.Output.Ratios)
	right.Output.MinSeconds = max(left.Output.MinSeconds, right.Output.MinSeconds)
	right.Output.MaxSeconds = min(left.Output.MaxSeconds, right.Output.MaxSeconds)
	if len(right.Output.Resolutions) == 0 || len(right.Output.Ratios) == 0 || right.Output.MinSeconds > right.Output.MaxSeconds {
		return nil, errors.New("王牌启用渠道无共同输出能力")
	}
	values := []float64{}
	for value := right.Output.MinSeconds; value <= right.Output.MaxSeconds; value++ {
		if (len(left.Output.SecondsOptions) == 0 || slices.Contains(left.Output.SecondsOptions, value)) &&
			(len(right.Output.SecondsOptions) == 0 || slices.Contains(right.Output.SecondsOptions, value)) {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return nil, errors.New("王牌启用渠道无共同生成时长")
	}
	right.Output.SecondsOptions = values
	right.Output.SmartDuration = left.Output.SmartDuration && right.Output.SmartDuration
	right.Output.GenerateAudio = left.Output.GenerateAudio && right.Output.GenerateAudio
	right.Output.OmitResolution = left.Output.OmitResolution || right.Output.OmitResolution
	right.Output.OmitRatio = left.Output.OmitRatio || right.Output.OmitRatio
	for role, limit := range right.Inputs {
		limit.MaxCount = min(limit.MaxCount, left.Inputs[role].MaxCount)
		right.Inputs[role] = limit
	}
	return right, nil
}

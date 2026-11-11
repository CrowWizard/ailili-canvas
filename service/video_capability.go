package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func videoCapabilityTemplate(name string) (model.VideoCapability, error) {
	if name == "wangpai-wan3" {
		rule, err := videoCapabilityTemplate("wan3.0-openai")
		rule.Template = name
		for role, limit := range rule.Inputs {
			limit.MaxBytes = min(limit.MaxBytes, 50<<20)
			rule.Inputs[role] = limit
		}
		return rule, err
	}
	metadata := strings.HasPrefix(name, "seedance-") && strings.HasSuffix(name, "-metadata")
	baseName := name
	if metadata {
		baseName = strings.TrimSuffix(name, "-metadata") + "-openai"
	}
	image := model.VideoInputLimit{MaxCount: 9, MaxBytes: 20_000_000,
		Formats: []string{"jpeg", "png", "webp", "bmp"}, MinEdge: 300, MaxEdge: 6000,
		MinRatio: 0.4, MaxRatio: 2.5}
	video := model.VideoInputLimit{MaxCount: 3, MaxBytes: 100_000_000,
		Formats: []string{"mp4", "mov"}, MinSeconds: 2, MaxSeconds: 15,
		MaxTotalSeconds: 15, MinEdge: 300, MaxEdge: 6000, MinPixels: 407696, MaxPixels: 8295044,
		MinRatio: 0.4, MaxRatio: 2.5, MinFPS: 24, MaxFPS: 60}
	audio := model.VideoInputLimit{Formats: []string{}}
	output := model.VideoOutputLimits{Resolutions: []string{"480p", "720p", "1080p"},
		Ratios:     []string{"adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"},
		MinSeconds: 4, MaxSeconds: 15, GenerateAudio: true}
	combinations := model.VideoCombinationLimits{MaxReferenceCount: 12,
		FramesExclusiveWithReferences: true, LastFrameRequiresFirst: true}

	switch baseName {
	case "wan3.0-openai":
		image.MaxCount, image.MinEdge, image.MaxEdge = 10, 240, 8000
		image.MinRatio, image.MaxRatio = 0.125, 8
		video = model.VideoInputLimit{MaxCount: 5, MaxBytes: 100_000_000,
			Formats: []string{"mp4", "mov"}, MinSeconds: 1, MaxSeconds: 15,
			MaxTotalSeconds: 15, MinEdge: 240, MaxEdge: 4096,
			MinRatio: 0.125, MaxRatio: 8, MinFPS: 16}
		audio = model.VideoInputLimit{MaxCount: 5, MaxBytes: 15_000_000,
			Formats: []string{"wav", "mp3"}, MinSeconds: 1, MaxSeconds: 15,
			MaxTotalSeconds: 15}
		output.MinSeconds, output.MaxSeconds, output.SmartDuration = 2, 30, true
		output.Ratios = []string{"adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}
		combinations = model.VideoCombinationLimits{FramesExclusiveWithReferences: true,
			MaxReferenceCount: 20, MaxInputVideoAndOutputSeconds: 30,
			AllowAudioOnlyReference: true, LastFrameRequiresFirst: true}
	case "seedance-2.0-openai":
	case "seedance-2.0-fast-openai":
		output.Resolutions = []string{"720p"}
	case "seedance-2.0-mini-openai":
		output.Resolutions = []string{"480p", "720p"}
	case "seedance-2.5-openai":
		image.MaxCount, video.MaxCount = 30, 10
		video.MinSeconds, video.MaxSeconds, video.MaxTotalSeconds = 4, 30, 30
		output.MaxSeconds, combinations.MaxReferenceCount = 30, 40
	default:
		return model.VideoCapability{}, errors.New("未知视频限制模板")
	}
	if metadata {
		// metadata 协议允许参考音频；仅沿用适配器硬帽，不推定供应商音频时长限制。
		audio = model.VideoInputLimit{MaxCount: 40, MaxBytes: 100_000_000, Formats: []string{"mp3", "wav"}}
	}

	frame := image
	frame.MaxCount = 1
	return model.VideoCapability{Version: 1, Template: name, Output: output,
		Inputs: map[string]model.VideoInputLimit{
			"first_frame": frame, "last_frame": frame,
			"reference_image": image, "reference_video": video, "reference_audio": audio,
		}, Combinations: combinations}, nil
}

func parseVideoCapability(raw string) (*model.VideoCapability, error) {
	if strings.TrimSpace(raw) == "" {
		raw = "{}"
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &root); err != nil || root == nil {
		return nil, errors.New("Capabilities 必须是 JSON 对象")
	}
	value, exists := root["video"]
	if !exists {
		return nil, nil
	}
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(value, &patch); err != nil || patch == nil {
		return nil, errors.New("video 必须是对象")
	}
	nameBytes, ok := patch["template"]
	if !ok {
		return nil, errors.New("video.template 不能为空")
	}
	var name string
	if json.Unmarshal(nameBytes, &name) != nil || strings.TrimSpace(name) != name || name == "" {
		return nil, errors.New("video.template 无效")
	}
	base, err := videoCapabilityTemplate(name)
	if err != nil {
		return nil, err
	}
	baseBytes, _ := json.Marshal(base)
	defaults := base.Output
	var merged map[string]json.RawMessage
	_ = json.Unmarshal(baseBytes, &merged)
	if err := mergeVideoJSON(merged, patch); err != nil {
		return nil, err
	}
	mergedBytes, _ := json.Marshal(merged)
	if err := json.Unmarshal(mergedBytes, &base); err != nil {
		return nil, errors.New("视频限制字段类型无效")
	}
	base.Output.RequireSeconds = base.Output.RequireSeconds || base.Output.MinSeconds != defaults.MinSeconds ||
		base.Output.MaxSeconds != defaults.MaxSeconds || base.Output.SmartDuration != defaults.SmartDuration
	base.Output.RequireResolution = base.Output.RequireResolution || len(base.Output.Resolutions) < len(defaults.Resolutions)
	base.Output.RequireRatio = base.Output.RequireRatio || len(base.Output.Ratios) < len(defaults.Ratios)
	if err := validateVideoCapability(base); err != nil {
		return nil, err
	}
	return &base, nil
}

func mergeVideoJSON(base, patch map[string]json.RawMessage) error {
	for key, value := range patch {
		original, exists := base[key]
		if !exists || string(value) == "null" {
			return fmt.Errorf("视频限制含未知或空字段 %s", key)
		}
		var baseObject, patchObject map[string]json.RawMessage
		if json.Unmarshal(original, &baseObject) == nil && baseObject != nil {
			if json.Unmarshal(value, &patchObject) != nil || patchObject == nil {
				return fmt.Errorf("视频限制 %s 必须是对象", key)
			}
			if err := mergeVideoJSON(baseObject, patchObject); err != nil {
				return err
			}
			encoded, _ := json.Marshal(baseObject)
			base[key] = encoded
			continue
		}
		if !videoLimitNarrower(key, original, value) {
			return fmt.Errorf("视频限制 %s 类型无效或扩大了模板能力", key)
		}
		base[key] = value
	}
	return nil
}

func validateVideoCapability(rule model.VideoCapability) error {
	if rule.Version != 1 || rule.Template == "" || rule.Output.MinSeconds <= 0 ||
		rule.Output.MinSeconds > rule.Output.MaxSeconds || len(rule.Output.Resolutions) == 0 {
		return errors.New("视频输出限制无效")
	}
	if len(rule.Inputs) != 5 || len(rule.Output.Ratios) == 0 {
		return errors.New("视频规则缺少素材角色或输出比例")
	}
	for _, role := range []string{"first_frame", "last_frame", "reference_image", "reference_video", "reference_audio"} {
		input, exists := rule.Inputs[role]
		if !exists || input.MaxCount < 0 {
			return errors.New("视频素材角色无效")
		}
		if input.MaxCount == 0 {
			continue
		}
		if input.MaxBytes <= 0 || input.MaxBytes > 100_000_000 || len(input.Formats) == 0 || input.MinSeconds > input.MaxSeconds ||
			input.MaxSeconds > input.MaxTotalSeconds || input.MaxEdge > 0 && input.MinEdge > input.MaxEdge ||
			input.MaxPixels > 0 && input.MinPixels > input.MaxPixels || input.MaxRatio > 0 && input.MinRatio > input.MaxRatio ||
			input.MaxFPS > 0 && input.MinFPS > input.MaxFPS {
			return errors.New("视频素材限制范围无效")
		}
	}
	if rule.Combinations.MaxReferenceCount < 0 || rule.Combinations.MaxInputVideoAndOutputSeconds < 0 {
		return errors.New("视频素材组合限制无效")
	}
	return nil
}

func normalizeModelCapabilities(input *model.AIModel) error {
	if strings.TrimSpace(input.Capabilities) == "" {
		input.Capabilities = "{}"
	}
	rule, err := parseVideoCapability(input.Capabilities)
	if err != nil || rule == nil {
		return err
	}
	if input.ModelType != model.AIModelTypeVideo {
		return errors.New("只有视频模型可以配置 video 限制")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(input.Capabilities), &root); err != nil {
		return errors.New("Capabilities 必须是 JSON 对象")
	}
	encoded, _ := json.Marshal(rule)
	root["video"] = encoded
	encoded, err = json.Marshal(root)
	if err != nil {
		return errors.New("视频限制无法保存")
	}
	input.Capabilities = string(encoded)
	return nil
}

var seedanceCapabilityModel = regexp.MustCompile(`(?:^|[-/])seedance-2-(0|5)(?:-|$)`)

func videoTemplateForUpstream(name string) string {
	name = strings.ToLower(strings.NewReplacer(".", "-", "_", "-").Replace(name))
	if IsWan3VideoModelName(name) {
		return "wan3.0-openai"
	}
	version := seedanceCapabilityModel.FindStringSubmatch(name)
	if len(version) != 2 {
		return ""
	}
	if version[1] == "5" {
		return "seedance-2.5-openai"
	}
	if strings.Contains(name, "fast") {
		return "seedance-2.0-fast-openai"
	}
	if strings.Contains(name, "mini") {
		return "seedance-2.0-mini-openai"
	}
	return "seedance-2.0-openai"
}

func checkVideoCapabilityChannel(rule *model.VideoCapability, channel model.ModelChannel, name string) error {
	if rule == nil {
		return nil
	}
	if IsWangpaiChannel(channel) || rule.Template == "wangpai-wan3" {
		if !IsWangpaiChannel(channel) || rule.Template != "wangpai-wan3" {
			return errors.New("王牌视频限制须使用 wangpai 渠道与 wangpai-wan3 模板")
		}
		return nil
	}
	if channel.Protocol != "" && channel.Protocol != "openai" && channel.Protocol != "newapi" && channel.Protocol != "doubao" &&
		channel.Protocol != ModelChannelProtocolOpenAIWan &&
		channel.Protocol != ModelChannelProtocolOpenAISeedance &&
		channel.Protocol != ModelChannelProtocolOpenAISeedanceTun {
		return errors.New("视频限制模板只支持 OpenAI 兼容视频渠道")
	}
	expected := videoTemplateForChannel(channel, name)
	if expected != rule.Template && !(IsSeedanceChannel(channel) &&
		rule.Template == videoTemplateForUpstream(channel.UpstreamModel(name))) {
		return errors.New("视频模板与选定渠道上游模型不匹配")
	}
	return nil
}

func videoTemplateForChannel(channel model.ModelChannel, name string) string {
	if IsWangpaiChannel(channel) {
		return "wangpai-wan3"
	}
	template := videoTemplateForUpstream(channel.UpstreamModel(name))
	if IsSeedanceChannel(channel) && strings.HasPrefix(template, "seedance-") {
		return strings.TrimSuffix(template, "-openai") + "-metadata"
	}
	return template
}

// 快照只按结构版本读取，不重新套用可能已变更的模板默认值。
func decodeVideoCapabilitySnapshot(raw string) (*model.VideoCapability, error) {
	if raw == "null" {
		return nil, nil
	}
	var rule model.VideoCapability
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&rule) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("视频规则快照无效")
	}
	return &rule, validateVideoCapability(rule)
}

func videoLimitNarrower(key string, original, updated json.RawMessage) bool {
	var old, next any
	if json.Unmarshal(original, &old) != nil || json.Unmarshal(updated, &next) != nil {
		return false
	}
	switch value := old.(type) {
	case float64:
		number, ok := next.(float64)
		if !ok || number < 0 {
			return false
		}
		if key == "version" {
			return number == value
		}
		if strings.HasPrefix(key, "min") {
			return number >= value
		}
		if value == 0 && key != "maxCount" {
			return true
		}
		return number <= value && (number > 0 || key == "maxCount")
	case bool:
		flag, ok := next.(bool)
		if strings.HasPrefix(key, "allow") || key == "smartDuration" || key == "generateAudio" {
			return ok && (!flag || value)
		}
		return ok && (flag || !value)
	case string:
		text, ok := next.(string)
		return ok && text == value
	case []any:
		items, ok := next.([]any)
		if !ok || len(items) == 0 && len(value) > 0 {
			return false
		}
		seen := map[string]bool{}
		for _, item := range items {
			text, ok := item.(string)
			if !ok || seen[text] || !slices.Contains(value, any(text)) {
				return false
			}
			seen[text] = true
		}
		return true
	}
	return false
}

// 未配置 video 的平台模型保留原行为，空规则也持久化为显式 null 快照。
func prepareVideoCapability(input CanvasMediaRequest, ai model.AIModel) (string, error) {
	rule, err := parseVideoCapability(ai.Capabilities)
	if err != nil {
		return "", err
	}
	if err = checkVideoCapabilityChannel(rule, input.Channel, input.Model); err != nil {
		return "", err
	}
	rule, err = resolveWangpaiVideoCapability(input.Channel, input.Model, rule)
	if err != nil {
		return "", err
	}
	if rule != nil && !input.BYOK {
		settings, err := repository.GetSettings()
		if err != nil {
			return "", err
		}
		if err := validateVideoCapabilityChannels(*rule, input.Model, settings.Private.Channels); err != nil {
			return "", err
		}
	}
	if err = validateVideoRequest(rule, input.Body, input.ContentType); err != nil {
		return "", err
	}
	data, err := json.Marshal(rule)
	return string(data), err
}

func validateVideoCapabilityChannels(rule model.VideoCapability, name string, channels []model.ModelChannel) error {
	for _, channel := range channels {
		if channel.Enabled && slices.Contains(channel.PlatformModels(), name) {
			if err := checkVideoCapabilityChannel(&rule, channel, name); err != nil {
				return errors.New("同一平台模型的启用渠道必须匹配同一视频模板")
			}
		}
	}
	return nil
}

func validateSavedVideoModelChannels(ai model.AIModel) error {
	rule, err := parseVideoCapability(ai.Capabilities)
	if err != nil || rule == nil {
		return err
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return err
	}
	return validateVideoCapabilityChannels(*rule, ai.ModelID, settings.Private.Channels)
}

func validateConfiguredVideoChannels(channels []model.ModelChannel) error {
	models, err := repository.ListAIModels()
	if err != nil {
		return err
	}
	for _, ai := range models {
		rule, err := parseVideoCapability(ai.Capabilities)
		if err != nil {
			return err
		}
		if rule != nil {
			if err := validateVideoCapabilityChannels(*rule, ai.ModelID, channels); err != nil {
				return fmt.Errorf("模型 %s：%w", ai.ModelID, err)
			}
		}
	}
	return nil
}

func resolveVideoRequestCapability(input CanvasMediaRequest) (*model.VideoCapability, error) {
	if input.VideoCapabilityJSON != "" {
		rule, err := decodeVideoCapabilitySnapshot(input.VideoCapabilityJSON)
		if err != nil {
			return nil, err
		}
		if err := checkVideoCapabilityChannel(rule, input.Channel, input.Model); err != nil {
			return nil, err
		}
		if rule == nil {
			return resolveWangpaiVideoCapability(input.Channel, input.Model, nil)
		}
		return rule, nil
	}
	if input.BYOK {
		template := videoTemplateForChannel(input.Channel, input.Model)
		if template == "" || input.Channel.Protocol != "" && input.Channel.Protocol != "openai" &&
			input.Channel.Protocol != "newapi" && input.Channel.Protocol != "doubao" &&
			input.Channel.Protocol != ModelChannelProtocolOpenAIWan &&
			input.Channel.Protocol != ModelChannelProtocolOpenAISeedance &&
			input.Channel.Protocol != ModelChannelProtocolOpenAISeedanceTun &&
			input.Channel.Protocol != ModelChannelProtocolWangpai {
			return nil, nil
		}
		rule, err := videoCapabilityTemplate(template)
		if err != nil {
			return nil, err
		}
		return resolveWangpaiVideoCapability(input.Channel, input.Model, &rule)
	}
	ai, err := ValidatePlatformModel(input.User, input.Model)
	if err != nil {
		return nil, err
	}
	snapshot, err := prepareVideoCapability(input, ai)
	if err != nil {
		return nil, err
	}
	rule, err := decodeVideoCapabilitySnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	return rule, nil
}

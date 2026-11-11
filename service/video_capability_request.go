package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

type videoReference struct {
	Role  string
	Value string
	Data  []byte
}

type videoRequestSpec struct {
	Seconds    float64
	References []videoReference
}

type videoOutputState struct {
	seconds                  float64
	resolution, ratio, audio string
}

func (state *videoOutputState) dimension(limits model.VideoOutputLimits, key, value string) error {
	parts := strings.Split(strings.ToLower(value), "x")
	pixel := key == "size" && len(parts) == 2
	resolution := billingVideoSize(value)
	var width, height int64
	if pixel {
		width, _ = strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 32)
		height, _ = strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 32)
		resolution = videoSizeTier(limits, min(width, height))
	}
	if !slicesVideoContains(limits.Resolutions, resolution) {
		return errors.New("视频输出分辨率不受模型支持")
	}
	if state.resolution != "" && state.resolution != resolution {
		return errors.New("视频分辨率参数冲突")
	}
	state.resolution = resolution
	if !pixel {
		return nil
	}
	for _, ratio := range limits.Ratios {
		pair := strings.Split(ratio, ":")
		if len(pair) != 2 {
			continue
		}
		left, _ := strconv.ParseInt(pair[0], 10, 32)
		right, _ := strconv.ParseInt(pair[1], 10, 32)
		// 像素尺寸按编码对齐取整，与名义比例有小误差（如 864x496 对 16:9），允许 3% 以内。
		if width > 0 && height > 0 && left > 0 && right > 0 &&
			math.Abs(float64(width*right-height*left)) <= 0.03*float64(height*left) {
			if state.ratio != "" && state.ratio != ratio {
				return errors.New("视频尺寸与比例参数冲突")
			}
			state.ratio = ratio
			return nil
		}
	}
	return errors.New("视频尺寸比例不受模型支持")
}

// 像素尺寸按编码对齐取整，短边与档位有小误差（如 496 对 480p），5% 以内归入对应的受支持档位。
func videoSizeTier(limits model.VideoOutputLimits, shortEdge int64) string {
	for _, tier := range limits.Resolutions {
		number, err := strconv.ParseInt(strings.TrimSuffix(strings.ToLower(tier), "p"), 10, 32)
		if err == nil && number > 0 && math.Abs(float64(shortEdge-number)) <= 0.05*float64(number) {
			return tier
		}
	}
	return ""
}

// 上游默认值未纳入契约，收紧后缺少相应显式参数时拒绝，避免默认值越界。
func validateVideoOutputDefaults(rule *model.VideoCapability, state videoOutputState) error {
	limits := rule.Output
	if limits.RequireSeconds && (state.seconds == 0 || state.seconds == -1) {
		return errors.New("已收紧时长限制，请显式指定允许范围内的输出秒数")
	}
	if state.resolution == "" && limits.RequireResolution {
		return errors.New("已收紧分辨率，请显式指定输出分辨率")
	}
	if state.ratio == "" && limits.RequireRatio {
		return errors.New("已收紧比例，请显式指定输出比例")
	}
	if !limits.GenerateAudio && state.audio != "false" {
		return errors.New("已关闭生成音轨，请显式设置 generate_audio=false")
	}
	return nil
}

var videoPromptParameter = regexp.MustCompile(`(?i)--(?:dur(?:ation)?|rs|resolution|rt|ratio|frames|fps|generate_audio|audio)(?:\s|=|$)`)

// 不猜测网关的弱参数优先级，统一要求使用可校验的结构化字段。
func validateVideoPromptParameters(value any) error {
	switch current := value.(type) {
	case map[string]any:
		for key, item := range current {
			if (key == "prompt" || key == "text") && videoPromptParameter.MatchString(fmt.Sprint(item)) {
				return errors.New("视频提示词不支持输出弱参数，请使用结构化字段")
			}
			if err := validateVideoPromptParameters(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range current {
			if err := validateVideoPromptParameters(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func videoRequestFields(body []byte, contentType string) (map[string]any, error) {
	kind, params, err := mime.ParseMediaType(contentType)
	if contentType == "" {
		kind, err = "application/json", nil
	}
	if err != nil || len(body) == 0 || len(body) > 80<<20 {
		return nil, errors.New("视频请求类型或大小无效")
	}
	fields := map[string]any{}
	if kind == "application/json" {
		if json.Unmarshal(body, &fields) != nil || fields == nil {
			return nil, errors.New("视频请求必须是 JSON 对象")
		}
		return fields, nil
	}
	if kind != "multipart/form-data" || params["boundary"] == "" {
		return nil, errors.New("视频请求仅支持 JSON 或 multipart")
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return fields, nil
		}
		if err != nil {
			return nil, errors.New("视频表单无效")
		}
		data, err := io.ReadAll(io.LimitReader(part, 80<<20+1))
		part.Close()
		if err != nil || len(data) > 80<<20 {
			return nil, errors.New("视频表单素材过大")
		}
		key := strings.TrimSuffix(part.FormName(), "[]")
		var value any = string(data)
		if part.FileName() != "" {
			value = videoReference{Data: data}
		} else if key == "metadata" || key == "content" || key == "input" || key == "parameters" ||
			videoReferenceRole(key) != "" && (bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) ||
				bytes.HasPrefix(bytes.TrimSpace(data), []byte("{"))) {
			if json.Unmarshal(data, &value) != nil {
				return nil, errors.New("视频表单 JSON 字段无效")
			}
		}
		if previous, exists := fields[key]; exists {
			values, ok := previous.([]any)
			if !ok {
				values = []any{previous}
			}
			fields[key] = append(values, value)
		} else {
			fields[key] = value
		}
	}
}

func validateVideoRequest(rule *model.VideoCapability, body []byte, contentType string) error {
	if rule == nil {
		return nil
	}
	_, err := inspectVideoRequest(rule, body, contentType)
	return err
}

func inspectVideoRequest(rule *model.VideoCapability, body []byte, contentType string) (videoRequestSpec, error) {
	fields, err := videoRequestFields(body, contentType)
	if err != nil {
		return videoRequestSpec{}, err
	}
	spec := videoRequestSpec{}
	state := videoOutputState{}
	if err := videoOutputFields(rule.Output, fields, &state); err != nil {
		return spec, err
	}
	if err := validateVideoOutputDefaults(rule, state); err != nil {
		return spec, err
	}
	if err := validateVideoPromptParameters(fields); err != nil {
		return spec, err
	}
	spec.Seconds = state.seconds
	if err := collectVideoReferences(fields, "", &spec.References); err != nil {
		return spec, err
	}
	counts := map[string]int{}
	for _, ref := range spec.References {
		counts[ref.Role]++
	}
	return spec, validateVideoReferenceCounts(rule, counts)
}

// 同时校验所有别名，禁止用重复、冲突参数绕过上游实际采用的字段。
func videoOutputFields(limits model.VideoOutputLimits, fields map[string]any, state *videoOutputState) error {
	for key, value := range fields {
		switch key {
		case "seconds", "duration":
			number, err := strconv.ParseFloat(fmt.Sprint(value), 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) ||
				!(number == -1 && limits.SmartDuration) &&
					(number < limits.MinSeconds || number > limits.MaxSeconds || math.Trunc(number) != number) {
				return errors.New("视频输出时长超出模型限制")
			}
			if state.seconds != 0 && state.seconds != number {
				return errors.New("视频时长参数冲突")
			}
			state.seconds = number
			if number != -1 && len(limits.SecondsOptions) > 0 && !slices.Contains(limits.SecondsOptions, number) {
				return errors.New("视频输出时长不在模型目录的可选档位中")
			}
		case "size", "resolution", "resolution_name":
			text, ok := value.(string)
			if !ok {
				return errors.New("视频输出分辨率不受模型支持")
			}
			if err := state.dimension(limits, key, text); err != nil {
				return err
			}
		case "ratio", "aspect_ratio", "aspectRatio":
			text, ok := value.(string)
			if !ok || !slicesVideoContains(limits.Ratios, strings.ToLower(text)) {
				return errors.New("视频输出比例不受模型支持")
			}
			if state.ratio != "" && state.ratio != strings.ToLower(text) {
				return errors.New("视频比例参数冲突")
			}
			state.ratio = strings.ToLower(text)
		case "audio", "generate_audio", "video_generate_audio", "with_audio":
			if key == "audio" && fmt.Sprint(value) != "true" && fmt.Sprint(value) != "false" {
				continue
			}
			text := fmt.Sprint(value)
			if text != "true" && text != "false" {
				return errors.New("生成音轨开关无效")
			}
			if text == "true" && !limits.GenerateAudio {
				return errors.New("模型未启用生成音轨")
			}
			if state.audio != "" && state.audio != text {
				return errors.New("视频音轨参数冲突")
			}
			state.audio = text
		case "frames", "num_frames", "durationSeconds":
			return errors.New("当前视频契约请使用 seconds 或 duration 指定时长")
		case "metadata", "parameters", "input":
			nested, ok := value.(map[string]any)
			if !ok {
				return errors.New("视频参数必须是对象")
			}
			if err := videoOutputFields(limits, nested, state); err != nil {
				return err
			}
		}
	}
	return nil
}

func videoReferenceRole(key string) string {
	switch strings.TrimSuffix(strings.ToLower(key), "[]") {
	case "first_frame", "first_frame_url":
		return "first_frame"
	case "last_frame", "last_frame_url":
		return "last_frame"
	case "image", "images", "image_url", "image_urls", "input_image", "reference_image", "reference_images":
		return "reference_image"
	case "video", "videos", "video_url", "video_urls", "input_video", "reference_video", "reference_videos":
		return "reference_video"
	case "audio", "audios", "audio_url", "audio_urls", "input_audio", "reference_audio", "reference_audios":
		return "reference_audio"
	case "input_reference", "reference", "references":
		return "input_reference"
	case "file", "link", "file_uri", "fileuri", "draft_task":
		return "unsupported"
	}
	return ""
}

func collectVideoReferences(value any, role string, refs *[]videoReference) error {
	switch current := value.(type) {
	case string:
		if role == "" || strings.TrimSpace(current) == "" {
			return nil
		}
		if role == "unsupported" {
			return errors.New("当前视频适配器不支持 file/link/asset/draft 引用")
		}
		if len(*refs) >= 40 {
			return errors.New("视频素材数量超过适配器上限")
		}
		*refs = append(*refs, videoReference{Role: role, Value: current})
	case videoReference:
		if role == "" || role == "unsupported" {
			return errors.New("不支持的视频文件字段")
		}
		if len(*refs) >= 40 {
			return errors.New("视频素材数量超过适配器上限")
		}
		current.Role = role
		*refs = append(*refs, current)
	case []any:
		for _, item := range current {
			if err := collectVideoReferences(item, role, refs); err != nil {
				return err
			}
		}
	case map[string]any:
		before := len(*refs)
		if text, _ := current["type"].(string); text != "" && text != "text" {
			typed := videoReferenceRole(text)
			if typed == "" || typed == "unsupported" {
				return errors.New("未知或不支持的视频素材类型")
			}
			role = typed
		}
		if text, _ := current["role"].(string); text != "" {
			typed := videoReferenceRole(text)
			if typed == "" {
				return errors.New("未知视频素材角色")
			}
			role = typed
		}
		for key, item := range current {
			key = strings.ToLower(key)
			switch key {
			case "type", "role", "prompt", "text", "instructions", "model", "filename", "storagekey", "api_key":
				continue
			}
			if key == "audio" && (fmt.Sprint(item) == "true" || fmt.Sprint(item) == "false") {
				continue
			}
			next := videoReferenceRole(key)
			if role != "" && (next != "" || key == "url" || key == "uri" || key == "dataurl") {
				next = role
			}
			if next == "" && (key == "url" || key == "uri" || key == "dataurl") {
				return errors.New("视频素材缺少明确类型")
			}
			if err := collectVideoReferences(item, next, refs); err != nil {
				return err
			}
		}
		if role != "" && len(*refs) == before {
			return errors.New("视频素材对象缺少有效地址")
		}
	default:
		if role != "" {
			return errors.New("视频素材必须为地址、文件或素材对象")
		}
	}
	return nil
}

func validateVideoReferenceCounts(rule *model.VideoCapability, counts map[string]int) error {
	total := 0
	for role, count := range counts {
		// input_reference 可为图片或视频，读取真实字节后确定类型并复查数量。
		if role == "input_reference" {
			if count > rule.Inputs["reference_image"].MaxCount+rule.Inputs["reference_video"].MaxCount {
				return errors.New("视频 input_reference 数量超限")
			}
		} else if limit, ok := rule.Inputs[role]; !ok || count > limit.MaxCount {
			return fmt.Errorf("视频素材 %s 数量超过模型限制", role)
		}
		total += count
	}
	if rule.Combinations.MaxReferenceCount > 0 && total > rule.Combinations.MaxReferenceCount {
		return errors.New("视频参考素材总数超过模型限制")
	}
	frames := counts["first_frame"] + counts["last_frame"]
	references := counts["reference_image"] + counts["reference_video"] + counts["reference_audio"]
	if rule.Combinations.FramesExclusiveWithReferences && frames > 0 && references > 0 {
		return errors.New("首尾帧不能与普通参考素材同时使用")
	}
	if rule.Combinations.LastFrameRequiresFirst && counts["last_frame"] > 0 &&
		counts["first_frame"] == 0 && counts["input_reference"] == 0 {
		return errors.New("请先提供首帧图片")
	}
	if counts["reference_audio"] > 0 && !rule.Combinations.AllowAudioOnlyReference &&
		total == counts["reference_audio"] {
		return errors.New("模型不支持仅使用参考音频")
	}
	return nil
}

func slicesVideoContains(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}

func videoDataURL(value string, limit int64) ([]byte, error) {
	header, encoded, ok := strings.Cut(value, ",")
	if !ok || !strings.HasSuffix(header, ";base64") ||
		int64(base64.StdEncoding.DecodedLen(len(encoded))) > limit+2 {
		return nil, errors.New("视频参考 data URL 无效或超过大小限制")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("视频参考 Base64 无效或过大")
	}
	return data, nil
}

package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/CrowWizard/canvas/model"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
)

type mediaApimartInputConfig struct {
	aspectField         string
	durationField       string
	hasResolution       bool
	resolutionCase      string
	maxResolution       string
	minResolution       string
	hasCount            bool
	hasQuality          bool
	maxImageRefs        int
	hasOutput           bool
	modeFromRes         bool
	dropAspectWithImage bool
	imageRefField       string
	imageRefKind        string
	videoRefField       string
	videoRefKind        string
	audioRefField       string
	audioRefKind        string
}

type MediaParsedVideoTaskPayload struct {
	UpstreamTaskID  string
	UpstreamVideoID string
	Status          string
	Progress        int
	Seconds         string
	Size            string
	VideoURL        string
	Error           string
	ErrorDetail     string
}

type mediaServerSentJSONEvent struct {
	name string
	data any
}

type mediaMimoTTSProxyRequest struct {
	Model               string `json:"model"`
	Input               string `json:"input"`
	Voice               string `json:"voice"`
	ResponseFormat      string `json:"response_format"`
	Instructions        string `json:"instructions"`
	VoiceDesignPrompt   string `json:"mimo_voice_design_prompt"`
	VoiceCloneAudioData string `json:"mimo_voice_clone_audio"`
}

func MediaFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func MediaReadUpstreamAIErrorMessage(body []byte, statusCode int) string {
	return mediaReadUpstreamAIErrorMessage(body, statusCode, false)
}

func mediaReadUpstreamAIErrorMessage(body []byte, statusCode int, volcengineSpeech bool) string {
	var payload struct {
		Code  json.RawMessage `json:"code"`
		Error *struct {
			Code    json.RawMessage `json:"code"`
			Message string          `json:"message"`
		} `json:"error"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	if len(body) > 0 && json.Unmarshal(body, &payload) == nil {
		code := string(payload.Code)
		message := payload.Message
		if payload.Error != nil {
			if len(payload.Error.Code) > 0 {
				code = string(payload.Error.Code)
			}
			message = MediaFirstNonEmpty(payload.Error.Message, message)
		}
		if volcengineSpeech {
			if mapped := mediaVolcengineSpeechError(code, message); mapped != "" {
				return mapped
			}
		}
		if payload.Error != nil && strings.TrimSpace(payload.Error.Message) != "" {
			return payload.Error.Message
		}
		if strings.TrimSpace(payload.Msg) != "" {
			return payload.Msg
		}
		if strings.TrimSpace(payload.Message) != "" {
			return payload.Message
		}
	}
	if statusCode > 0 {
		return fmt.Sprintf("AI 接口请求失败：%d", statusCode)
	}
	return "AI 接口请求失败"
}

func mediaVolcengineSpeechError(code, message string) string {
	code = strings.Trim(strings.TrimSpace(code), `"`)
	switch code {
	case "45001001":
		return "参考音频或图片大小超出限制，请缩小文件后重试"
	case "45001115":
		return "参考音色不存在，请检查所选音色后重试"
	case "45001116":
		return "提示词长度超出限制，请缩短文本后重试"
	case "45001117":
		return "参考音频时长超出限制，请缩短音频后重试"
	case "45001125":
		return "输入文本未通过内容安全审核，请调整文本后重试"
	case "45001104":
		return "参考音频未通过声纹安全检查，请更换音频或使用授权音色"
	case "45001127":
		return "参考音频未通过内容安全审核，请更换音频后重试"
	case "45001130":
		return "参考图片未通过内容安全审核，请更换图片后重试"
	case "45001131":
		return "供应商读取参考音频失败，请检查音频地址后重试"
	case "45001132":
		return "供应商读取参考图片失败，请检查图片地址后重试"
	case "40402002":
		return "文本中可合成内容比例不足，请检查并调整文本后重试"
	case "55001309":
		return "音频生成服务暂时失败，请稍后重试"
	case "55001310":
		return "生成的音频未通过内容安全审核，请修改输入后重试"
	case "55001311":
		return "生成的音频未通过声纹安全检查，请修改输入后重试"
	case "40000020":
		switch {
		case strings.Contains(message, "DurationOutOfRange"):
			return "预测合成音频时长超出限制，请缩短文本或调整参数后重试"
		case strings.Contains(message, "TextAgent:LLMSafetyFilterTriggered"):
			return "输入文本未通过内容安全审核，请调整文本后重试"
		case strings.Contains(message, "ImageSizeOutOfRange"):
			return "参考图片大小超出限制，请调整图片后重试"
		}
		return "上游语音服务返回未识别错误，请稍后重试"
	}
	if strings.HasPrefix(code, "450") || strings.HasPrefix(code, "550") {
		return "上游语音服务返回未识别错误，请稍后重试"
	}
	return ""
}

func MediaLooksLikeBase64(value string) bool {
	for _, char := range value[:min(len(value), 200)] {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '+' || char == '/' || char == '=') {
			return false
		}
	}
	return true
}

func MediaResolveAIProxyURL(channel model.ModelChannel, modelName string, path string) string {
	if videoID, ok := mediaAgnesVideoQueryID(modelName, path); ok {
		baseURL := strings.TrimRight(strings.TrimSpace(channel.BaseURL), "/")
		if strings.HasSuffix(strings.ToLower(baseURL), "/v1") {
			baseURL = strings.TrimRight(baseURL[:len(baseURL)-len("/v1")], "/")
		}
		values := url.Values{}
		values.Set("video_id", videoID)
		values.Set("model_name", modelName)
		return baseURL + "/agnesapi?" + values.Encode()
	}
	return BuildModelChannelURL(channel, path)
}

func mediaAgnesVideoQueryID(modelName string, path string) (string, bool) {
	if !MediaIsAgnesVideoModel(modelName) || !strings.HasPrefix(path, "/videos/") || strings.HasSuffix(path, "/content") {
		return "", false
	}
	id := strings.TrimPrefix(path, "/videos/")
	if strings.HasPrefix(id, "video_") {
		return id, true
	}
	return "", false
}

func MediaResolveAIProxyPath(channel model.ModelChannel, modelName string, path string) string {
	if IsGeminiChannel(channel) {
		switch path {
		case "/chat/completions":
			return GeminiModelActionPath(modelName, "streamGenerateContent") + "?alt=sse"
		case "/images/generations", "/images/edits", "/audio/speech":
			return GeminiModelActionPath(modelName, "generateContent")
		case "/videos":
			return GeminiModelActionPath(modelName, "predictLongRunning")
		}
		if strings.HasPrefix(path, "/videos/") && !strings.HasSuffix(path, "/content") {
			return GeminiOperationPath(strings.TrimPrefix(path, "/videos/"))
		}
	}
	if IsMiMoTTSModelName(modelName) && path == "/audio/speech" {
		return "/chat/completions"
	}
	if IsWangpaiChannel(channel) {
		if path == "/videos" {
			return "/api/v1/generations"
		}
		if strings.HasPrefix(path, "/videos/") && !strings.HasSuffix(path, "/content") {
			return "/api/v1/generations/" + url.PathEscape(strings.TrimPrefix(path, "/videos/"))
		}
		return path
	}
	if mediaIsMiniMaxH3Channel(channel, modelName) {
		if path == "/videos" {
			return "/v1/videos?async=true"
		}
		if strings.HasPrefix(path, "/videos/") && !strings.HasSuffix(path, "/content") {
			taskID := strings.TrimSpace(strings.TrimPrefix(path, "/videos/"))
			if taskID != "" && !strings.Contains(taskID, "/") {
				return "/v1/videos/" + url.PathEscape(taskID)
			}
		}
		return path
	}
	if mediaIsCogVideoX3Model(modelName) {
		if path == "/videos" {
			return "/videos/generations"
		}
		if strings.HasPrefix(path, "/videos/") && !strings.HasSuffix(path, "/content") {
			taskID := strings.TrimSpace(strings.TrimPrefix(path, "/videos/"))
			if taskID != "" && !strings.Contains(taskID, "/") {
				return "/async-result/" + url.PathEscape(taskID)
			}
		}
		return path
	}
	if MediaIsSeedanceVideoModelName(modelName) {
		// 两种显式 Seedance 协议均使用视频任务路径，仅请求体格式不同。
		if !IsSeedanceChannel(channel) && !IsSeedanceTunChannel(channel) && !strings.EqualFold(channel.Protocol, "newapi") {
			return path
		}
		if path == "/videos" {
			return "/v1/videos"
		}
		if strings.HasPrefix(path, "/videos/") {
			suffix := strings.TrimPrefix(path, "/videos/")
			if strings.HasSuffix(suffix, "/content") {
				id := strings.TrimSuffix(suffix, "/content")
				if id != "" && !strings.Contains(id, "/") {
					return "/v1/videos/" + url.PathEscape(id) + "/content"
				}
			} else if suffix != "" && !strings.Contains(suffix, "/") {
				return "/v1/videos/" + url.PathEscape(suffix)
			}
		}
		return path
	}

	if MediaIsAPIMartChannel(channel, modelName) {
		if path == "/videos" {
			return "/videos/generations"
		}
		if path == "/images/edits" {
			model := mediaNormalizeAPIMartModelName(modelName)
			if strings.Contains(model, "grok-imagine") && strings.Contains(model, "edit") {
				return path
			}
			return "/images/generations"
		}
		if strings.HasPrefix(path, "/videos/") && !strings.HasSuffix(path, "/content") {
			taskID := strings.TrimSpace(strings.TrimPrefix(path, "/videos/"))
			if taskID != "" && !strings.Contains(taskID, "/") {
				return "/tasks/" + url.PathEscape(taskID) + "?language=zh"
			}
		}
		return path
	}
	return path
}

func MediaIsSeedanceVideoModelName(modelName string) bool {
	model := strings.ToLower(strings.TrimSpace(modelName))
	model = strings.NewReplacer(".", "-", "_", "-", "/", "-").Replace(model)
	return strings.Contains(model, "seedance")
}

func mediaIsCogVideoX3Model(modelName string) bool {
	return strings.EqualFold(strings.TrimSpace(modelName), "cogvideox-3")
}

func MediaIsAgnesVideoModel(modelName string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelName)), "agnes-video")
}

func MediaNormalizeAPIMartImageBody(body []byte, contentType string, modelName string, channel model.ModelChannel) ([]byte, string, error) {
	payload, err := mediaReadAPIMartPayload(body, contentType, channel)
	if err != nil {
		return body, contentType, err
	}
	finalModel := strings.TrimSpace(modelName)
	if finalModel == "" {
		finalModel = strings.TrimSpace(mediaToStringSafe(payload["model"]))
	}
	if finalModel != "" {
		payload["model"] = finalModel
	}
	mediaNormalizeAPIMartImageParams(payload, finalModel, channel)
	if errMessage := strings.TrimSpace(mediaToStringSafe(payload["_apimart_reference_error"])); errMessage != "" {
		return body, contentType, errors.New(errMessage)
	}
	delete(payload, "_apimart_reference_error")

	encoded, err := json.Marshal(payload)
	if err != nil {
		return body, contentType, err
	}
	return encoded, "application/json", nil
}

func mediaNormalizeAPIMartImageParams(payload map[string]any, modelName string, channel model.ModelChannel) {
	config := mediaApimartImageConfig(modelName)
	if config.aspectField == "" {
		config.aspectField = "size"
	}

	mediaNormalizeAPIMartResolution(payload, config)
	mediaNormalizeAPIMartAspect(payload, config)
	mediaNormalizeAPIMartImageCount(payload, config)
	mediaNormalizeAPIMartImageQuality(payload, config)
	if mediaApimartImageReferenceExcluded(modelName) {
		mediaClearAPIMartImageReferenceFields(payload)
	} else {
		mediaNormalizeAPIMartReferenceInputs(payload, modelName, config, channel)
	}
	if err := mediaValidateAPIMartImageRequiredInputs(payload, modelName); err != nil {
		payload["_apimart_reference_error"] = err.Error()
	}
}

func mediaApimartImageConfig(modelName string) mediaApimartInputConfig {
	model := mediaNormalizeAPIMartModelName(modelName)
	config := mediaApimartInputConfig{
		aspectField:    "size",
		hasResolution:  true,
		resolutionCase: "upper",
		hasCount:       true,
		imageRefField:  "image_urls",
		imageRefKind:   "array",
	}

	switch {
	case strings.Contains(model, "gpt-image-2") && strings.Contains(model, "official"):
		config.resolutionCase = "lower"
		config.hasQuality = true
		config.hasOutput = true
	case strings.Contains(model, "gpt-image-2"):
		config.resolutionCase = "lower"
		config.hasQuality = true
		config.hasOutput = false
	case strings.Contains(model, "gpt-4o-image"):
		config.hasResolution = false
	case strings.Contains(model, "gpt-image-1"):
		config.hasResolution = false
		config.hasQuality = true
		config.hasOutput = true
	case strings.Contains(model, "gemini-3-1-flash-lite"):
		config.resolutionCase = "upper"
		config.maxResolution = "1K"
	case strings.Contains(model, "gemini-3-1"), strings.Contains(model, "gemini-31"), strings.Contains(model, "nano-banana2"):
		config.resolutionCase = "upper"
		config.hasCount = false
	case strings.Contains(model, "gemini-3-pro"), strings.Contains(model, "nano-banana-pro"):
		config.resolutionCase = "upper"
		config.hasCount = false
	case strings.Contains(model, "gemini-2-5"), strings.Contains(model, "nano-banana"):
		config.resolutionCase = "upper"
		config.maxResolution = "1K"
		config.hasCount = false
	case strings.Contains(model, "imagen"):
		config.hasResolution = false
		config.hasQuality = false
		config.hasCount = false
		config.imageRefField = ""
	case strings.Contains(model, "seedream-5-0-pro"):
		config.resolutionCase = "upper"
		config.maxResolution = "2K"
		config.hasCount = false
		config.maxImageRefs = 10
	case strings.Contains(model, "seedream-5"):
		config.resolutionCase = "upper"
		config.minResolution = "2K"
		config.hasOutput = true
	case strings.Contains(model, "seedream-4-5"), strings.Contains(model, "seedance-4-5"):
		config.resolutionCase = "upper"
		config.minResolution = "2K"
	case strings.Contains(model, "seedream"), strings.Contains(model, "seedance-4"):
		config.resolutionCase = "upper"
	case strings.Contains(model, "qwen"):
		config.resolutionCase = "upper"
		config.maxResolution = "2K"
	case strings.Contains(model, "z-image"):
		config.resolutionCase = "upper"
		config.maxResolution = "2K"
		config.hasCount = false
		config.imageRefField = ""
	case strings.Contains(model, "grok-imagine"):
		config.hasResolution = false
	case strings.Contains(model, "wan2-7"), strings.Contains(model, "wan2.7"):
		config.resolutionCase = "upper"
	case strings.Contains(model, "flux-2"):
		config.resolutionCase = "upper"
		config.hasCount = false
	}
	return config
}

func mediaNormalizeAPIMartImageQuality(payload map[string]any, config mediaApimartInputConfig) {
	if config.hasQuality {
		if value := strings.TrimSpace(mediaToStringSafe(payload["quality"])); value != "" {
			payload["quality"] = strings.ToLower(value)
		}
	} else {
		delete(payload, "quality")
	}

	if config.hasOutput {
		value := MediaFirstNonEmpty(mediaToStringSafe(payload["output_format"]), mediaToStringSafe(payload["format"]))
		if strings.TrimSpace(value) != "" {
			payload["output_format"] = mediaNormalizeAPIMartOutputFormat(value)
		}
	} else {
		delete(payload, "output_format")
	}
	delete(payload, "format")
}

func mediaApimartImageReferenceExcluded(modelName string) bool {
	switch mediaNormalizeAPIMartModelName(modelName) {
	case "grok-imagine-1-5-apimart", "imagen-4-0-apimart":
		return true
	default:
		return false
	}
}

func mediaClearAPIMartImageReferenceFields(payload map[string]any) {
	for _, key := range []string{
		"image",
		"images",
		"image_url",
		"image_urls",
		"input_url",
		"input_urls",
		"input_reference",
		"input_reference[]",
		"image_input",
		"reference_image",
		"reference_images",
		"reference_image_url",
		"reference_image_urls",
		"first_frame_url",
		"first_frame_image",
		"last_frame_url",
		"last_frame_image",
	} {
		delete(payload, key)
	}
}

func mediaValidateAPIMartImageRequiredInputs(payload map[string]any, modelName string) error {
	model := mediaNormalizeAPIMartModelName(modelName)
	if strings.Contains(model, "grok-imagine") && strings.Contains(model, "edit") {
		return mediaRequireAPIMartAnyInput(payload, "image_urls")
	}
	return nil
}

func mediaNormalizeAPIMartOutputFormat(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "jpg":
		return "jpeg"
	case "jpeg", "png", "webp":
		return value
	default:
		return value
	}
}

func MediaReadAPIMartImageTaskResult(payload []byte) ([]string, bool, string) {
	var result struct {
		Code int `json:"code"`
		Data struct {
			Status string         `json:"status"`
			Result map[string]any `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"data"`
		Msg string `json:"msg"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return nil, false, err.Error()
	}
	if result.Code != 200 {
		return nil, false, MediaFirstNonEmpty(result.Msg, "APIMart image task query failed")
	}

	imageURLs := mediaExtractAPIMartImageURLs(result.Data.Result)
	if len(imageURLs) > 0 {
		return imageURLs, true, ""
	}
	switch mediaNormalizeAPIMartTaskStatus(result.Data.Status) {
	case "completed":
		return imageURLs, true, ""
	case "failed":
		if result.Data.Error != nil && strings.TrimSpace(result.Data.Error.Message) != "" {
			return nil, false, result.Data.Error.Message
		}
		return nil, false, MediaFirstNonEmpty(result.Msg, "APIMart image task failed")
	default:
		return nil, false, ""
	}
}

func mediaExtractAPIMartImageURLs(result map[string]any) []string {
	if result == nil {
		return nil
	}
	values := mediaCollectAPIMartURLs(result, 0)
	seen := map[string]bool{}
	urls := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] || !(strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")) {
			continue
		}
		seen[value] = true
		urls = append(urls, value)
	}
	return urls
}

func mediaCollectAPIMartURLs(value any, depth int) []string {
	if depth > 6 || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
			return []string{text}
		}
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			return mediaCollectAPIMartURLs(parsed, depth+1)
		}
	case []any:
		var result []string
		for _, item := range typed {
			result = append(result, mediaCollectAPIMartURLs(item, depth+1)...)
		}
		return result
	case map[string]any:
		var result []string
		for _, key := range []string{"images", "image", "url", "urls", "image_url", "imageUrl", "download_url", "downloadUrl", "data", "result"} {
			result = append(result, mediaCollectAPIMartURLs(typed[key], depth+1)...)
		}
		return result
	}
	return nil
}

func MediaReadAPIMartDirectImageURLs(payload []byte) ([]string, bool) {
	var result struct {
		Data []struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if json.Unmarshal(payload, &result) != nil || len(result.Data) == 0 {
		return nil, false
	}
	urls := make([]string, 0, len(result.Data))
	for _, item := range result.Data {
		if strings.TrimSpace(item.URL) != "" {
			urls = append(urls, strings.TrimSpace(item.URL))
		}
	}
	return urls, len(urls) > 0
}

func MediaIsAPIMartChannel(channel model.ModelChannel, _ string) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), "apimart")
}

func MediaNormalizeAPIMartVideoBody(body []byte, contentType string, modelName string, channel model.ModelChannel) ([]byte, string, error) {
	payload, err := mediaReadAPIMartPayload(body, contentType, channel)
	if err != nil {
		return body, contentType, err
	}
	finalModel := strings.TrimSpace(modelName)
	if finalModel == "" {
		finalModel = strings.TrimSpace(mediaToStringSafe(payload["model"]))
	}
	if finalModel != "" {
		payload["model"] = finalModel
	}
	mediaNormalizeAPIMartVideoParams(payload, finalModel, channel)
	if errMessage := strings.TrimSpace(mediaToStringSafe(payload["_apimart_reference_error"])); errMessage != "" {
		return body, contentType, errors.New(errMessage)
	}
	delete(payload, "_apimart_reference_error")

	encoded, err := json.Marshal(payload)
	if err != nil {
		return body, contentType, err
	}
	return encoded, "application/json", nil
}

func mediaReadAPIMartPayload(body []byte, contentType string, channel model.ModelChannel) (map[string]any, error) {
	payload := map[string]any{}
	if !strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") {
		_ = json.Unmarshal(body, &payload)
		return payload, nil
	}

	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(32 << 20)
	if err != nil {
		return nil, err
	}
	defer form.RemoveAll()

	for key, values := range form.Value {
		if len(values) == 0 {
			continue
		}
		if len(values) == 1 {
			payload[key] = mediaParseAPIMartFormValue(values[0])
			continue
		}
		items := make([]any, 0, len(values))
		for _, value := range values {
			items = append(items, mediaParseAPIMartFormValue(value))
		}
		payload[key] = items
	}
	if err := mediaMergeAPIMartFormFiles(payload, form.File, channel); err != nil {
		return nil, err
	}
	return payload, nil
}

func mediaParseAPIMartFormValue(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(value), &parsed); err == nil {
		return parsed
	}
	return value
}

func mediaMergeAPIMartFormFiles(payload map[string]any, files map[string][]*multipart.FileHeader, channel model.ModelChannel) error {
	for key, headers := range files {
		if len(headers) == 0 {
			continue
		}
		values := make([]any, 0, len(headers))
		for _, header := range headers {
			data, contentType := mediaReadAPIMartFormFileBytes(header)
			if len(data) == 0 {
				return fmt.Errorf("APIMart file upload failed: empty file %s", header.Filename)
			}
			if strings.HasPrefix(strings.ToLower(contentType), "video/") || strings.HasPrefix(strings.ToLower(contentType), "audio/") {
				return errors.New("APIMart local video/audio reference upload is not supported; use a public media URL")
			}
			uploaded, err := mediaUploadAPIMartImageBytes(channel, data, mediaNormalizeAPIMartReferenceFilename(header.Filename, contentType), contentType)
			if err != nil {
				return err
			}
			values = append(values, uploaded)
		}
		if len(values) == 1 {
			payload[key] = values[0]
		} else {
			payload[key] = values
		}
	}
	return nil
}

func mediaNormalizeAPIMartVideoParams(payload map[string]any, modelName string, channel model.ModelChannel) {
	config := mediaApimartVideoConfig(modelName)
	config.durationField = MediaFirstNonEmpty(config.durationField, "duration")
	if mediaIsAPIMartKlingV26MotionControlModel(modelName) {
		config.durationField = ""
	}

	mediaNormalizeAPIMartAspect(payload, config)
	mediaNormalizeAPIMartDuration(payload, config)
	mediaNormalizeAPIMartVideoMode(payload, config)
	mediaNormalizeAPIMartKlingV3Advanced(payload, modelName, channel)
	mediaNormalizeAPIMartResolution(payload, config)
	mediaNormalizeAPIMartVideoQuality(payload, config)
	mediaNormalizeAPIMartReferenceInputs(payload, modelName, config, channel)
	mediaApplyAPIMartVideoGenerateAudioInput(payload, modelName)
	mediaApplyAPIMartVideoDefaults(payload, modelName)
	mediaClearAPIMartConflictingReferences(payload, modelName)
	if err := mediaValidateAPIMartVideoRequiredInputs(payload, modelName); err != nil {
		payload["_apimart_reference_error"] = err.Error()
		return
	}
	mediaClearAPIMartAspectForImageMode(payload, config)
	delete(payload, "preset")
}

func mediaApimartVideoConfig(modelName string) mediaApimartInputConfig {
	model := mediaNormalizeAPIMartModelName(modelName)
	config := mediaApimartInputConfig{
		aspectField:    "aspect_ratio",
		durationField:  "duration",
		hasResolution:  true,
		resolutionCase: "video",
		imageRefField:  "image_urls",
		imageRefKind:   "array",
	}

	switch {
	case mediaIsAPIMartSeedance2Model(model):
		config.aspectField = "size"
		config.imageRefKind = "seedance2"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
		config.audioRefField = "audio_urls"
		config.audioRefKind = "array"
	case strings.Contains(model, "doubao-seedance-1-0"):
		config.aspectField = "aspect_ratio"
		config.imageRefField = "image_with_roles"
		config.imageRefKind = "roles"
	case strings.Contains(model, "doubao-seedance-1-5"), strings.Contains(model, "seedance-1"):
		config.aspectField = "aspect_ratio"
		config.imageRefField = "image_with_roles"
		config.imageRefKind = "roles"
	case strings.Contains(model, "sora-2-pro"):
		config.aspectField = "aspect_ratio"
		config.dropAspectWithImage = true
		config.maxImageRefs = 1
	case strings.Contains(model, "sora-2"):
		config.aspectField = "aspect_ratio"
		config.maxResolution = "720p"
		config.dropAspectWithImage = true
		config.maxImageRefs = 1
	case strings.Contains(model, "veo") && strings.Contains(model, "official"):
		config.aspectField = "aspect_ratio"
		config.imageRefField = "first_frame_image"
		config.imageRefKind = "first_last"
	case strings.Contains(model, "veo"):
		config.aspectField = "aspect_ratio"
	case model == "minimax-h3":
		config.aspectField = "aspect_ratio"
		config.imageRefField = "image_urls"
		config.imageRefKind = "minimax_h3"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
		config.audioRefField = "audio_urls"
		config.audioRefKind = "array"
	case strings.Contains(model, "minimax-hailuo-2-3"):
		config.aspectField = ""
		config.imageRefField = "first_frame_image"
		config.imageRefKind = "first_only"
	case strings.Contains(model, "minimax"), strings.Contains(model, "hailuo"):
		config.aspectField = ""
		config.imageRefField = "first_frame_image"
		config.imageRefKind = "first_last"
	case strings.Contains(model, "skyreels"):
		config.aspectField = "aspect_ratio"
		config.imageRefField = "first_frame_image"
		config.imageRefKind = "skyreels"
		config.videoRefField = "ref_videos"
		config.videoRefKind = "skyreels"
		config.audioRefKind = "skyreels_ref_images"
	case model == "kling-3-0-turbo":
		config.aspectField = "aspect_ratio"
		config.imageRefField = "first_frame_image"
		config.imageRefKind = "first_only"
		config.dropAspectWithImage = true
	case model == "happyhorse-1-1":
		config.aspectField = "size"
		config.resolutionCase = "upper_video"
		config.imageRefKind = "happyhorse11"
	case strings.Contains(model, "happyhorse"):
		config.aspectField = "size"
		config.resolutionCase = "upper_video"
		config.imageRefKind = "happyhorse"
		config.videoRefField = "video_url"
		config.videoRefKind = "single"
	case strings.Contains(model, "gemini-omni-flash-preview"):
		config.maxResolution = "720p"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
	case strings.Contains(model, "wan2-7-r2v"), strings.Contains(model, "wan2.7-r2v"):
		config.aspectField = "size"
		config.resolutionCase = "upper_video"
		config.imageRefField = "image_with_roles"
		config.imageRefKind = "roles"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
		config.audioRefKind = "wan_r2v_voice"
	case strings.Contains(model, "wan2-7-videoedit"), strings.Contains(model, "wan2.7-videoedit"):
		config.aspectField = "size"
		config.resolutionCase = "upper_video"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
	case strings.Contains(model, "wan2-7"), strings.Contains(model, "wan2.7"):
		config.aspectField = "size"
		config.resolutionCase = "upper_video"
		config.imageRefField = "image_with_roles"
		config.imageRefKind = "roles"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
		config.audioRefField = "audio_url"
		config.audioRefKind = "single"
	case strings.Contains(model, "wan2-6-i2v-flash"), strings.Contains(model, "wan2.6-i2v-flash"):
		config.aspectField = ""
		config.audioRefField = "audio_url"
		config.audioRefKind = "single"
	case strings.Contains(model, "wan2-5"), strings.Contains(model, "wan2.5"):
		config.aspectField = "size"
		config.dropAspectWithImage = true
		config.audioRefField = "audio_url"
		config.audioRefKind = "single"
	case strings.Contains(model, "wan2-6"), strings.Contains(model, "wan2.6"):
		config.aspectField = "aspect_ratio"
		config.dropAspectWithImage = true
		config.audioRefField = "audio_url"
		config.audioRefKind = "single"
	case strings.Contains(model, "kling-v2-6-motion"), strings.Contains(model, "motion-control"):
		config.aspectField = ""
		config.hasResolution = false
		config.imageRefField = "image_url"
		config.imageRefKind = "single"
		config.videoRefField = "video_url"
		config.videoRefKind = "single"
	case strings.Contains(model, "kling-v2-6"), strings.Contains(model, "kling-2-6"):
		config.aspectField = "aspect_ratio"
		config.hasResolution = false
		config.imageRefKind = "array_frames"
	case model == "kling-v3":
		config.aspectField = "aspect_ratio"
		config.hasResolution = false
		config.imageRefKind = "array_frames"
	case strings.Contains(model, "kling-v3-omni"), strings.Contains(model, "kling-video-o1"):
		config.aspectField = "aspect_ratio"
		config.hasResolution = false
		config.modeFromRes = true
		config.videoRefField = "video_list"
		config.videoRefKind = "kling_video_list"
	case strings.Contains(model, "kling"):
		config.aspectField = "aspect_ratio"
		config.hasResolution = false
		config.modeFromRes = true
	case strings.Contains(model, "vidu"):
		config.aspectField = "aspect_ratio"
		config.dropAspectWithImage = model != "viduq3" && model != "viduq3-mix"
		config.imageRefKind = "array_frames"
	case strings.Contains(model, "grok-imagine"):
		config.aspectField = "size"
		config.hasResolution = false
		config.hasQuality = true
	case strings.Contains(model, "pixverse"):
		config.aspectField = "size"
		config.imageRefKind = "pixverse"
	case strings.Contains(model, "omni-flash"):
		config.aspectField = "aspect_ratio"
		config.videoRefField = "video_urls"
		config.videoRefKind = "array"
	case strings.Contains(model, "flux-3-video"):
		config.aspectField = "aspect_ratio"
		config.hasResolution = true
		config.resolutionCase = "video"
		config.maxImageRefs = 10
		config.imageRefField = "image_urls"
		config.imageRefKind = "array"
		config.videoRefField = "video_url"
		config.videoRefKind = "single"
	}
	return config
}

func mediaNormalizeAPIMartAspect(payload map[string]any, config mediaApimartInputConfig) {
	if config.aspectField == "" {
		delete(payload, "size")
		delete(payload, "ratio")
		delete(payload, "aspect_ratio")
		return
	}

	value := MediaFirstNonEmpty(
		mediaToStringSafe(payload[config.aspectField]),
		mediaToStringSafe(payload["size"]),
		mediaToStringSafe(payload["aspect_ratio"]),
		mediaToStringSafe(payload["ratio"]),
		mediaToStringSafe(payload["image_size"]),
	)
	if strings.TrimSpace(value) != "" {
		payload[config.aspectField] = mediaNormalizeAPIMartRatio(value)
	}
	if config.aspectField != "size" {
		delete(payload, "size")
	}
	if config.aspectField != "aspect_ratio" {
		delete(payload, "aspect_ratio")
	}
	delete(payload, "ratio")
	delete(payload, "image_size")
}

func mediaNormalizeAPIMartDuration(payload map[string]any, config mediaApimartInputConfig) {
	if config.durationField == "" {
		delete(payload, "duration")
		delete(payload, "seconds")
		return
	}
	value, ok := payload[config.durationField]
	if !ok || mediaIsEmptyValue(value) {
		value = payload["duration"]
	}
	if mediaIsEmptyValue(value) {
		value = payload["seconds"]
	}
	if !mediaIsEmptyValue(value) {
		payload[config.durationField] = mediaNormalizeAPIMartInt(value)
	}
	if config.durationField != "duration" {
		delete(payload, "duration")
	}
	delete(payload, "seconds")
}

func mediaNormalizeAPIMartResolution(payload map[string]any, config mediaApimartInputConfig) {
	if !config.hasResolution {
		if !config.hasQuality {
			delete(payload, "resolution")
			delete(payload, "resolution_name")
		}
		delete(payload, "image_resolution")
		return
	}
	value := MediaFirstNonEmpty(mediaToStringSafe(payload["resolution"]), mediaToStringSafe(payload["resolution_name"]), mediaToStringSafe(payload["image_resolution"]))
	if config.resolutionCase != "video" && config.resolutionCase != "upper_video" {
		value = MediaFirstNonEmpty(value, mediaApimartSizeResolution(mediaToStringSafe(payload["size"])), mediaApimartQualityResolution(mediaToStringSafe(payload["quality"])))
	}
	if strings.TrimSpace(value) != "" {
		if config.resolutionCase == "video" {
			payload["resolution"] = mediaNormalizeAPIMartVideoResolution(value, config)
		} else if config.resolutionCase == "upper_video" {
			payload["resolution"] = strings.ToUpper(mediaNormalizeAPIMartVideoResolution(value, config))
		} else {
			payload["resolution"] = mediaNormalizeAPIMartImageResolution(mediaClampAPIMartImageResolution(value, config), config.resolutionCase)
		}
	}
	delete(payload, "image_resolution")
	delete(payload, "resolution_name")
}

func mediaNormalizeAPIMartVideoMode(payload map[string]any, config mediaApimartInputConfig) {
	if !config.modeFromRes {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(mediaToStringSafe(payload["mode"])))
	if mode == "" || mode == "normal" {
		resolution := strings.ToLower(MediaFirstNonEmpty(mediaToStringSafe(payload["resolution"]), mediaToStringSafe(payload["resolution_name"])))
		switch mediaNormalizeAPIMartVideoResolution(resolution, mediaApimartInputConfig{}) {
		case "1080p", "4k":
			mode = "pro"
		default:
			mode = "std"
		}
	}
	payload["mode"] = mode
}

func mediaNormalizeAPIMartKlingV3Advanced(payload map[string]any, modelName string, channel model.ModelChannel) {
	if mediaNormalizeAPIMartModelName(modelName) != "kling-v3" {
		return
	}
	mediaNormalizeAPIMartKlingV3ElementList(payload, channel)
	if !mediaBoolLike(payload["multi_shot"]) {
		delete(payload, "multi_shot")
		delete(payload, "shot_type")
		delete(payload, "multi_prompt")
		return
	}
	payload["multi_shot"] = true
	shotType := strings.ToLower(strings.TrimSpace(mediaToStringSafe(payload["shot_type"])))
	if shotType != "customize" {
		payload["shot_type"] = "intelligence"
		delete(payload, "multi_prompt")
		return
	}
	payload["shot_type"] = "customize"
	payload["multi_prompt"] = mediaNormalizeAPIMartKlingV3MultiPrompt(payload["multi_prompt"])
}

func mediaNormalizeAPIMartKlingV3ElementList(payload map[string]any, channel model.ModelChannel) {
	items, ok := payload["element_list"].([]any)
	if !ok || len(items) == 0 {
		delete(payload, "element_list")
		return
	}
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		record, _ := item.(map[string]any)
		values, err := mediaNormalizeAPIMartReferenceValues(record["element_input_urls"], channel)
		if err != nil {
			payload["_apimart_reference_error"] = err.Error()
			return
		}
		if len(values) == 0 {
			continue
		}
		if len(values) > 4 {
			values = values[:4]
		}
		result = append(result, map[string]any{
			"name":               strings.TrimSpace(mediaToStringSafe(record["name"])),
			"description":        strings.TrimSpace(mediaToStringSafe(record["description"])),
			"element_input_urls": values,
		})
		if len(result) >= 3 {
			break
		}
	}
	if len(result) == 0 {
		delete(payload, "element_list")
		return
	}
	payload["element_list"] = result
}

func mediaNormalizeAPIMartKlingV3MultiPrompt(value any) []map[string]any {
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		items = []any{map[string]any{"prompt": "", "duration": 1}}
	}
	result := make([]map[string]any, 0, len(items))
	for index, item := range items {
		record, _ := item.(map[string]any)
		duration := mediaNormalizeAPIMartInt(record["duration"])
		if duration < 1 {
			duration = 1
		}
		if duration > 15 {
			duration = 15
		}
		result = append(result, map[string]any{
			"index":    index + 1,
			"prompt":   mediaToStringSafe(record["prompt"]),
			"duration": duration,
		})
	}
	return result
}

func mediaNormalizeAPIMartVideoQuality(payload map[string]any, config mediaApimartInputConfig) {
	if !config.hasQuality {
		return
	}
	value := MediaFirstNonEmpty(mediaToStringSafe(payload["quality"]), mediaToStringSafe(payload["resolution"]), mediaToStringSafe(payload["resolution_name"]))
	if strings.TrimSpace(value) != "" {
		payload["quality"] = mediaNormalizeAPIMartVideoResolution(value, config)
	}
	delete(payload, "resolution")
	delete(payload, "resolution_name")
}

func mediaNormalizeAPIMartImageCount(payload map[string]any, config mediaApimartInputConfig) {
	if !config.hasCount {
		delete(payload, "n")
		delete(payload, "num_images")
		delete(payload, "max_images")
		delete(payload, "actual_image_count")
		return
	}
	value := payload["n"]
	if mediaIsEmptyValue(value) {
		value = payload["num_images"]
	}
	if mediaIsEmptyValue(value) {
		value = payload["max_images"]
	}
	if mediaIsEmptyValue(value) {
		value = payload["actual_image_count"]
	}
	if !mediaIsEmptyValue(value) {
		payload["n"] = mediaNormalizeAPIMartInt(value)
	}
	delete(payload, "num_images")
	delete(payload, "max_images")
	delete(payload, "actual_image_count")
}

func mediaApplyAPIMartVideoDefaults(payload map[string]any, modelName string) {
	model := mediaNormalizeAPIMartModelName(modelName)
	if mediaIsAPIMartSeedance25Model(model) {
		switch strings.ToLower(strings.TrimSpace(mediaToStringSafe(payload["resolution"]))) {
		case "1080p", "1080", "2k", "4k":
			payload["resolution"] = "720p"
		}
		if !mediaIsEmptyValue(payload["duration"]) {
			duration := mediaNormalizeAPIMartInt(payload["duration"])
			if duration == -1 {
			} else if duration < 4 {
				duration = 4
			} else if duration > 30 {
				duration = 30
			}
			payload["duration"] = duration
		}
	}
	if model == "flux-3-video" {
		switch strings.ToLower(strings.TrimSpace(mediaToStringSafe(payload["resolution"]))) {
		case "360p", "360", "480p", "480":
			payload["resolution"] = "720p"
		}
		if !mediaIsEmptyValue(payload["duration"]) {
			duration := mediaNormalizeAPIMartInt(payload["duration"])
			if duration < 5 {
				duration = 5
			}
			if duration > 20 {
				duration = 20
			}
			payload["duration"] = duration
		}
	}
	if model == "minimax-h3" {
		switch mediaToStringSafe(payload["resolution"]) {
		case "480p", "720p", "768p":
			payload["resolution"] = "768P"
		default:
			payload["resolution"] = "2K"
		}
		if !mediaIsEmptyValue(payload["duration"]) {
			duration := mediaNormalizeAPIMartInt(payload["duration"])
			if duration < 4 {
				duration = 4
			}
			if duration > 15 {
				duration = 15
			}
			payload["duration"] = duration
		}
	}
	if strings.Contains(model, "wan2-5") && mediaIsEmptyValue(payload["audio"]) {
		payload["audio"] = true
	}
	if mediaIsAPIMartKlingV26MotionControlModel(modelName) {
		delete(payload, "keep_original_sound")
		delete(payload, "watermark_info")
		if mediaIsEmptyValue(payload["character_orientation"]) {
			payload["character_orientation"] = "video"
		}
		if mediaIsEmptyValue(payload["mode"]) {
			payload["mode"] = "std"
		}
		return
	}
	if strings.Contains(model, "motion-control") {
		if mediaIsEmptyValue(payload["character_orientation"]) {
			payload["character_orientation"] = "image"
		}
		if mediaIsEmptyValue(payload["mode"]) {
			payload["mode"] = "std"
		}
		if mediaIsEmptyValue(payload["keep_original_sound"]) {
			payload["keep_original_sound"] = "yes"
		}
	}
}

func mediaApplyAPIMartVideoGenerateAudioInput(payload map[string]any, modelName string) {
	value, ok := payload["video_generate_audio"]
	if !ok {
		return
	}
	delete(payload, "video_generate_audio")
	enabled := mediaBoolLike(value)
	model := mediaNormalizeAPIMartModelName(modelName)
	switch {
	case mediaIsAPIMartSeedance2Model(model), strings.Contains(model, "veo") && strings.Contains(model, "official"):
		payload["generate_audio"] = enabled
	case strings.Contains(model, "doubao-seedance-1-5"), strings.Contains(model, "seedance-1-5"):
		payload["audio"] = enabled
	case model == "wan2-6", model == "wan2-6-i2v-flash":
		payload["audio"] = enabled
	case strings.Contains(model, "kling-v3-omni"):
		if mediaIsEmptyValue(payload["video_list"]) {
			payload["audio"] = enabled
		}
	case strings.Contains(model, "kling-v3") && !strings.Contains(model, "omni"):
		payload["audio"] = enabled
	case strings.Contains(model, "pixverse-v6"), strings.Contains(model, "viduq3-pro"), strings.Contains(model, "vidu-q3-pro"), strings.Contains(model, "viduq3-turbo"):
		payload["audio"] = enabled
	case (strings.Contains(model, "kling-v2-6") || strings.Contains(model, "kling-2-6")) && !strings.Contains(model, "motion"):
		if enabled {
			if !mediaHasAPIMartLastFrameInput(payload) {
				payload["audio"] = true
				if mediaIsEmptyValue(payload["mode"]) {
					payload["mode"] = "pro"
				}
			}
		} else {
			payload["audio"] = false
		}
	}
}

func mediaClearAPIMartConflictingReferences(payload map[string]any, modelName string) {
	model := mediaNormalizeAPIMartModelName(modelName)
	if model == "happyhorse-1-1" && !mediaIsEmptyValue(payload["first_frame_image"]) {
		delete(payload, "image_urls")
	}
	if mediaIsAPIMartSeedance2Model(model) && !mediaIsEmptyValue(payload["image_with_roles"]) {
		delete(payload, "image_urls")
		if mediaHasAPIMartFirstLastImageRole(payload) {
			delete(payload, "video_urls")
			delete(payload, "audio_urls")
		}
	}
	if (strings.Contains(model, "wan2-7") || strings.Contains(model, "wan2.7")) && !strings.Contains(model, "r2v") && !strings.Contains(model, "videoedit") && !mediaIsEmptyValue(payload["video_urls"]) {
		delete(payload, "audio_url")
	}
	if strings.Contains(model, "omni-flash-ext") && !mediaIsEmptyValue(payload["video_urls"]) {
		delete(payload, "duration")
	}
}

func mediaValidateAPIMartVideoRequiredInputs(payload map[string]any, modelName string) error {
	model := mediaNormalizeAPIMartModelName(modelName)
	switch {
	case model == "kling-3-0-turbo":
		return mediaRequireAPIMartAnyInput(payload, "prompt", "first_frame_image")
	case model == "happyhorse-1-1":
		if len(mediaNormalizeAPIMartReferenceStringList(payload["image_urls"])) > 9 {
			return errors.New("图片数量最多9张")
		}
		return mediaRequireAPIMartAnyInput(payload, "prompt", "first_frame_image", "image_urls")
	case strings.Contains(model, "motion-control"):
		if mediaIsEmptyValue(payload["image_url"]) || mediaIsEmptyValue(payload["video_url"]) {
			return errors.New("motion-control 模型缺少参考图和参考视频")
		}
		return nil
	case strings.Contains(model, "minimax-hailuo-2-3-fast"):
		return mediaRequireAPIMartAnyInput(payload, "first_frame_image")
	case strings.Contains(model, "wan2-7-videoedit"), strings.Contains(model, "wan2.7-videoedit"):
		return mediaRequireAPIMartAnyInput(payload, "video_urls")
	case strings.Contains(model, "wan2-7-r2v"), strings.Contains(model, "wan2.7-r2v"):
		return mediaRequireAPIMartAnyInput(payload, "image_with_roles", "video_urls")
	case strings.Contains(model, "wan2-6-i2v-flash"), strings.Contains(model, "wan2.6-i2v-flash"):
		return mediaRequireAPIMartAnyInput(payload, "image_urls")
	case model == "viduq3" || model == "viduq3-mix":
		return mediaRequireAPIMartAnyInput(payload, "image_urls")
	default:
		return nil
	}
}

func mediaRequireAPIMartAnyInput(payload map[string]any, fields ...string) error {
	for _, field := range fields {
		if !mediaIsEmptyValue(payload[field]) {
			return nil
		}
	}
	return errors.New("APIMart required input missing: " + strings.Join(fields, " or "))
}

func mediaNormalizeAPIMartReferenceStringList(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(mediaToStringSafe(item)); text != "" {
				items = append(items, text)
			}
		}
		return items
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return []string{strings.TrimSpace(typed)}
	default:
		return nil
	}
}

func mediaHasAPIMartFirstLastImageRole(payload map[string]any) bool {
	if items, ok := payload["image_with_roles"].([]map[string]string); ok {
		for _, item := range items {
			role := strings.TrimSpace(item["role"])
			if role == "first_frame" || role == "last_frame" {
				return true
			}
		}
	}
	rawItems, ok := payload["image_with_roles"].([]any)
	if !ok {
		return false
	}
	for _, raw := range rawItems {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		role := strings.TrimSpace(mediaToStringSafe(record["role"]))
		if role == "first_frame" || role == "last_frame" {
			return true
		}
	}
	return false
}

func mediaHasAPIMartLastFrameInput(payload map[string]any) bool {
	if !mediaIsEmptyValue(payload["last_frame_image"]) || !mediaIsEmptyValue(payload["end_frame_image"]) {
		return true
	}
	if items, ok := payload["image_with_roles"].([]map[string]string); ok {
		for _, item := range items {
			if strings.TrimSpace(item["role"]) == "last_frame" {
				return true
			}
		}
	}
	rawItems, ok := payload["image_with_roles"].([]any)
	if !ok {
		return false
	}
	for _, raw := range rawItems {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(mediaToStringSafe(record["role"])) == "last_frame" {
			return true
		}
	}
	return false
}

func mediaNormalizeAPIMartReferenceInputs(payload map[string]any, modelName string, config mediaApimartInputConfig, channel model.ModelChannel) {
	for _, key := range mediaApimartReferenceAliasKeys() {
		value, ok := payload[key]
		if !ok || mediaIsEmptyValue(value) {
			continue
		}
		values, err := mediaNormalizeAPIMartReferenceValues(value, channel)
		if err != nil {
			payload["_apimart_reference_error"] = err.Error()
			return
		}
		if len(values) == 0 {
			continue
		}
		if mediaIsAPIMartAudioReferenceSource(key, values) && (config.audioRefField != "" || mediaIsAPIMartDirectAudioReferenceField(key)) {
			mediaSetAPIMartAudioReference(payload, config, key, values)
		} else if mediaIsAPIMartVideoReferenceSource(key, values) && (config.videoRefField != "" || mediaIsAPIMartDirectVideoReferenceField(key)) {
			mediaSetAPIMartVideoReference(payload, config, key, values)
		} else if mediaIsAPIMartImageReferenceSource(key, values) && (config.imageRefField != "" || mediaIsAPIMartDirectImageReferenceField(key)) {
			mediaSetAPIMartImageReference(payload, config, key, values)
		}
	}
	mediaClearAPIMartUnusedReferences(payload, config)
}

func mediaClearAPIMartAspectForImageMode(payload map[string]any, config mediaApimartInputConfig) {
	if !config.dropAspectWithImage || !mediaHasAPIMartImageReference(payload) {
		return
	}
	delete(payload, "aspect_ratio")
	delete(payload, "size")
	delete(payload, "ratio")
	delete(payload, "image_size")
}

func mediaHasAPIMartImageReference(payload map[string]any) bool {
	for _, key := range []string{
		"image_urls",
		"image_with_roles",
		"first_frame_image",
		"last_frame_image",
		"end_frame_image",
		"img_references",
		"ref_images",
	} {
		if !mediaIsEmptyValue(payload[key]) {
			return true
		}
	}
	return false
}

func mediaSetAPIMartImageReference(payload map[string]any, config mediaApimartInputConfig, sourceKey string, values []string) {
	field := mediaInferAPIMartImageReferenceField(sourceKey)
	if mediaShouldPreferAPIMartConfiguredImageField(config, sourceKey, field) {
		field = config.imageRefField
	}
	if field == "" {
		field = config.imageRefField
	}
	if field == "" || len(values) == 0 {
		return
	}
	if config.maxImageRefs > 0 && len(values) > config.maxImageRefs {
		values = values[:config.maxImageRefs]
	}
	if (config.imageRefKind == "seedance2" || config.imageRefKind == "roles") && mediaIsAPIMartFirstLastSource(sourceKey) {
		mediaAppendAPIMartImageRole(payload, sourceKey, values[0])
		return
	}
	if config.imageRefKind == "array_frames" && mediaIsAPIMartFirstLastSource(sourceKey) {
		mediaSetAPIMartArrayFrameReference(payload, sourceKey, values[0])
		return
	}
	if config.imageRefKind == "happyhorse11" {
		mediaSetAPIMartHappyHorse11ImageReference(payload, sourceKey, values)
		return
	}
	if config.imageRefKind == "first_only" && mediaIsAPIMartFirstFrameSource(sourceKey) {
		payload["first_frame_image"] = values[0]
		return
	}
	if mediaIsAPIMartFirstLastSource(sourceKey) && !mediaSupportsAPIMartNamedFrameFields(config) {
		return
	}
	if mediaSupportsAPIMartNamedFrameFields(config) {
		if mediaIsAPIMartFirstFrameSource(sourceKey) {
			payload["first_frame_image"] = values[0]
			return
		}
		if mediaIsAPIMartLastFrameSource(sourceKey) {
			if config.imageRefKind == "skyreels" {
				payload["end_frame_image"] = values[0]
			} else if config.imageRefKind != "happyhorse" {
				payload["last_frame_image"] = values[0]
			}
			return
		}
	}
	if config.imageRefKind == "pixverse" {
		mediaSetAPIMartPixverseImageReference(payload, sourceKey, values)
		return
	}
	if config.imageRefKind == "skyreels" {
		mediaSetAPIMartSkyReelsImageReference(payload, values)
		return
	}
	if config.imageRefKind == "happyhorse11" {
		mediaSetAPIMartHappyHorse11ImageReference(payload, sourceKey, values)
		return
	}
	if config.imageRefKind == "happyhorse" {
		mediaSetAPIMartHappyHorseImageReference(payload, values)
		return
	}
	if config.imageRefKind == "roles" {
		payload["image_with_roles"] = mediaBuildAPIMartImageRoles(values)
		return
	}
	if config.imageRefKind == "array_frames" {
		payload[field] = mediaMergeAPIMartStringValues(payload[field], values)
		return
	}
	if config.imageRefKind == "first_only" {
		payload["first_frame_image"] = values[0]
		return
	}
	if field == "first_frame_image" || config.imageRefKind == "first_last" {
		payload["first_frame_image"] = values[0]
		if len(values) > 1 {
			payload["last_frame_image"] = values[1]
		}
		return
	}
	if config.imageRefKind == "single" || field == "image_url" {
		payload[field] = values[0]
		return
	}
	payload[field] = mediaMergeAPIMartStringValues(payload[field], values)
}

func mediaSetAPIMartArrayFrameReference(payload map[string]any, sourceKey string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	items := mediaCollectAPIMartReferenceStrings(payload["image_urls"], 0)
	if mediaIsAPIMartFirstFrameSource(sourceKey) {
		if len(items) == 0 {
			items = append(items, value)
		} else {
			items[0] = value
		}
		payload["image_urls"] = items
		return
	}
	if len(items) == 0 {
		items = append(items, value)
	} else if len(items) == 1 {
		items = append(items, value)
	} else {
		items[1] = value
	}
	payload["image_urls"] = items
}

func mediaSetAPIMartPixverseImageReference(payload map[string]any, sourceKey string, values []string) {
	if mediaIsAPIMartFirstLastSource(sourceKey) {
		payload["first_frame_image"] = values[0]
		if len(values) > 1 {
			payload["last_frame_image"] = values[1]
		}
		return
	}
	if len(values) > 1 {
		payload["img_references"] = values
		return
	}
	payload["image_urls"] = values
}

func mediaSetAPIMartSkyReelsImageReference(payload map[string]any, values []string) {
	if len(values) == 0 {
		return
	}
	payload["ref_images"] = mediaBuildAPIMartSkyReelsImageReferences(values)
}

func mediaSetAPIMartHappyHorse11ImageReference(payload map[string]any, sourceKey string, values []string) {
	if len(values) == 0 {
		return
	}
	if mediaIsAPIMartFirstFrameSource(sourceKey) || sourceKey == "first_frame_image" {
		payload["first_frame_image"] = values[0]
		return
	}
	payload["image_urls"] = mediaMergeAPIMartStringValues(payload["image_urls"], values)
}

func mediaSetAPIMartHappyHorseImageReference(payload map[string]any, values []string) {
	if len(values) == 0 {
		return
	}
	if len(values) == 1 {
		payload["first_frame_image"] = values[0]
		return
	}
	payload["image_urls"] = values
}

func mediaIsAPIMartFirstLastSource(sourceKey string) bool {
	return mediaIsAPIMartFirstFrameSource(sourceKey) || mediaIsAPIMartLastFrameSource(sourceKey)
}

func mediaIsAPIMartFirstFrameSource(sourceKey string) bool {
	return sourceKey == "first_frame_url" || sourceKey == "first_frame_image"
}

func mediaIsAPIMartLastFrameSource(sourceKey string) bool {
	return sourceKey == "last_frame_url" || sourceKey == "last_frame_image"
}

func mediaSupportsAPIMartNamedFrameFields(config mediaApimartInputConfig) bool {
	switch config.imageRefKind {
	case "first_last", "skyreels", "pixverse", "happyhorse", "minimax_h3":
		return true
	default:
		return false
	}
}

func mediaBuildAPIMartImageRoles(values []string) []map[string]string {
	roles := make([]map[string]string, 0, len(values))
	for index, value := range values {
		role := "reference_image"
		if index == 0 {
			role = "first_frame"
		} else if index == 1 {
			role = "last_frame"
		}
		roles = append(roles, map[string]string{"url": value, "role": role})
	}
	return roles
}

func mediaAppendAPIMartImageRole(payload map[string]any, sourceKey string, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	role := "reference_image"
	if strings.Contains(sourceKey, "first_frame") {
		role = "first_frame"
	} else if strings.Contains(sourceKey, "last_frame") {
		role = "last_frame"
	}
	roles := []map[string]string{}
	if existing, ok := payload["image_with_roles"].([]map[string]string); ok {
		roles = append(roles, existing...)
	} else if existing, ok := payload["image_with_roles"].([]any); ok {
		for _, item := range existing {
			if record, ok := item.(map[string]any); ok {
				url := strings.TrimSpace(mediaToStringSafe(record["url"]))
				existingRole := strings.TrimSpace(mediaToStringSafe(record["role"]))
				if url != "" && existingRole != "" {
					roles = append(roles, map[string]string{"url": url, "role": existingRole})
				}
			}
		}
	}
	for index, item := range roles {
		if item["role"] == role {
			roles[index] = map[string]string{"url": value, "role": role}
			payload["image_with_roles"] = roles
			return
		}
	}
	payload["image_with_roles"] = append(roles, map[string]string{"url": value, "role": role})
}

func mediaSetAPIMartVideoReference(payload map[string]any, config mediaApimartInputConfig, sourceKey string, values []string) {
	field := ""
	if !mediaIsAPIMartGenericVideoReferenceField(sourceKey) {
		field = mediaInferAPIMartVideoReferenceField(sourceKey)
	}
	if field == "" {
		field = config.videoRefField
	}
	if field == "" || len(values) == 0 {
		return
	}
	if config.videoRefKind == "skyreels" {
		payload["ref_videos"] = mediaBuildAPIMartSkyReelsVideoReferences(values)
		return
	}
	if config.videoRefKind == "kling_video_list" {
		payload["video_list"] = mediaBuildAPIMartKlingVideoList(values)
		return
	}
	if config.videoRefKind == "single" || field == "video_url" {
		payload[field] = values[0]
		return
	}
	payload[field] = values
}

func mediaSetAPIMartAudioReference(payload map[string]any, config mediaApimartInputConfig, sourceKey string, values []string) {
	if config.audioRefKind == "skyreels_ref_images" {
		mediaAttachAPIMartSkyReelsAudioReference(payload, values)
		return
	}
	if config.audioRefKind == "wan_r2v_voice" {
		mediaAttachAPIMartImageRoleVoice(payload, values)
		return
	}
	field := ""
	if !mediaIsAPIMartGenericAudioReferenceField(sourceKey) {
		field = mediaInferAPIMartAudioReferenceField(sourceKey)
	}
	if field == "" {
		field = config.audioRefField
	}
	if field == "" || len(values) == 0 {
		return
	}
	if config.audioRefKind == "array" || field == "audio_urls" || field == "reference_audio_urls" {
		payload[field] = values
		return
	}
	payload[field] = values[0]
}

func mediaBuildAPIMartSkyReelsImageReferences(values []string) []map[string]any {
	items := make([]map[string]any, 0, 1)
	items = append(items, map[string]any{
		"tag":        "@image1",
		"type":       "image",
		"image_urls": values,
	})
	return items
}

func mediaMergeAPIMartStringValues(existing any, values []string) []string {
	result := mediaCollectAPIMartReferenceStrings(existing, 0)
	seen := map[string]bool{}
	merged := make([]string, 0, len(result)+len(values))
	for _, value := range append(result, values...) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		merged = append(merged, value)
	}
	return merged
}

func mediaBuildAPIMartSkyReelsVideoReferences(values []string) []map[string]string {
	items := make([]map[string]string, 0, len(values))
	for index, value := range values {
		items = append(items, map[string]string{
			"tag":       fmt.Sprintf("@video%d", index+1),
			"type":      "reference",
			"video_url": value,
		})
	}
	return items
}

func mediaAttachAPIMartSkyReelsAudioReference(payload map[string]any, values []string) {
	if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
		return
	}
	items := mediaReadAPIMartSkyReelsImageReferences(payload)
	if len(items) == 0 {
		return
	}
	items[0]["audio_url"] = values[0]
	payload["ref_images"] = items
}

func mediaReadAPIMartSkyReelsImageReferences(payload map[string]any) []map[string]any {
	if items, ok := payload["ref_images"].([]map[string]any); ok {
		return items
	}
	rawItems, ok := payload["ref_images"].([]any)
	if !ok {
		return nil
	}
	items := make([]map[string]any, 0, len(rawItems))
	for _, raw := range rawItems {
		if item, ok := raw.(map[string]any); ok {
			items = append(items, item)
		}
	}
	return items
}

func mediaAttachAPIMartImageRoleVoice(payload map[string]any, values []string) {
	if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
		return
	}
	roles := mediaReadAPIMartImageRoles(payload)
	if len(roles) == 0 {
		return
	}
	roles[0]["reference_voice"] = values[0]
	payload["image_with_roles"] = roles
}

func mediaReadAPIMartImageRoles(payload map[string]any) []map[string]any {
	if roles, ok := payload["image_with_roles"].([]map[string]any); ok {
		return roles
	}
	if roles, ok := payload["image_with_roles"].([]map[string]string); ok {
		result := make([]map[string]any, 0, len(roles))
		for _, role := range roles {
			result = append(result, map[string]any{"url": role["url"], "role": role["role"]})
		}
		return result
	}
	rawItems, ok := payload["image_with_roles"].([]any)
	if !ok {
		return nil
	}
	result := make([]map[string]any, 0, len(rawItems))
	for _, raw := range rawItems {
		if role, ok := raw.(map[string]any); ok {
			result = append(result, role)
		}
	}
	return result
}

func mediaBuildAPIMartKlingVideoList(values []string) []map[string]string {
	items := make([]map[string]string, 0, len(values))
	for _, value := range values {
		items = append(items, map[string]string{
			"video_url":           value,
			"refer_type":          "base",
			"keep_original_sound": "no",
		})
	}
	return items
}

func mediaShouldPreferAPIMartConfiguredImageField(config mediaApimartInputConfig, sourceKey string, directField string) bool {
	if config.imageRefField == "" || config.imageRefField == directField {
		return false
	}
	if config.imageRefField != "image_urls" || config.imageRefKind != "array" {
		return false
	}
	switch sourceKey {
	case "image", "image_url", "input_url", "input_reference", "input_reference[]", "reference_image", "reference_image_url":
		return true
	default:
		return false
	}
}

func mediaClearAPIMartUnusedReferences(payload map[string]any, config mediaApimartInputConfig) {
	keep := map[string]bool{}
	for _, field := range []string{config.imageRefField, config.videoRefField, config.audioRefField, "first_frame_image", "last_frame_image"} {
		if field != "" {
			keep[field] = true
		}
	}
	if config.imageRefKind == "pixverse" {
		keep["image_urls"] = true
		keep["first_frame_image"] = true
		keep["last_frame_image"] = true
		keep["img_references"] = true
	}
	if config.imageRefKind == "skyreels" {
		keep["first_frame_image"] = true
		keep["end_frame_image"] = true
		keep["ref_images"] = true
	}
	if config.videoRefKind == "skyreels" {
		keep["ref_videos"] = true
	}
	if config.videoRefKind == "kling_video_list" {
		keep["video_list"] = true
	}
	if config.imageRefKind == "happyhorse" {
		keep["first_frame_image"] = true
		keep["image_urls"] = true
	}
	if config.imageRefKind == "seedance2" {
		keep["image_urls"] = true
		keep["image_with_roles"] = true
	}
	if config.imageRefKind == "roles" {
		keep["image_with_roles"] = true
	}
	for _, key := range mediaApimartReferenceAliasKeys() {
		if !keep[key] {
			delete(payload, key)
		}
	}
}

func mediaApimartReferenceAliasKeys() []string {
	return []string{
		"image", "images", "image_url", "image_urls", "input_url", "input_urls", "input_reference", "input_reference[]", "image_input",
		"reference_image", "reference_images", "reference_image_url", "reference_image_urls", "first_frame_url", "first_frame_image", "last_frame_url", "last_frame_image",
		"video", "videos", "video_url", "video_urls", "input_video_url", "input_video_urls", "video_reference", "video_reference[]", "reference_video_url", "reference_video_urls",
		"audio", "audios", "audio_url", "audio_urls", "input_audio_url", "input_audio_urls", "audio_reference", "audio_reference[]", "reference_audio_url", "reference_audio_urls",
	}
}

func mediaInferAPIMartImageReferenceField(sourceKey string) string {
	switch sourceKey {
	case "first_frame_url", "first_frame_image":
		return "first_frame_image"
	case "last_frame_url", "last_frame_image":
		return "last_frame_image"
	case "image_url", "input_url", "reference_image_url":
		return "image_url"
	case "image_urls", "images", "input_urls", "image_input", "reference_images", "reference_image_urls":
		return "image_urls"
	case "input_reference", "input_reference[]", "reference_image":
		return ""
	default:
		return ""
	}
}

func mediaInferAPIMartVideoReferenceField(sourceKey string) string {
	switch sourceKey {
	case "video", "video_url", "input_video_url", "reference_video_url":
		return "video_url"
	case "videos", "video_urls", "input_video_urls", "video_reference", "video_reference[]", "reference_video_urls":
		return "video_urls"
	default:
		return ""
	}
}

func mediaInferAPIMartAudioReferenceField(sourceKey string) string {
	switch sourceKey {
	case "audio", "audio_url", "input_audio_url", "reference_audio_url":
		return "audio_url"
	case "audios", "audio_urls", "input_audio_urls", "audio_reference", "audio_reference[]", "reference_audio_urls":
		return "audio_urls"
	default:
		return ""
	}
}

func mediaIsAPIMartGenericVideoReferenceField(sourceKey string) bool {
	return sourceKey == "video_reference" || sourceKey == "video_reference[]"
}

func mediaIsAPIMartGenericAudioReferenceField(sourceKey string) bool {
	return sourceKey == "audio_reference" || sourceKey == "audio_reference[]"
}

func mediaIsAPIMartDirectImageReferenceField(sourceKey string) bool {
	switch sourceKey {
	case "image_url", "image_urls", "input_url", "input_urls", "image_input", "reference_image_url", "reference_image_urls", "first_frame_url", "first_frame_image", "last_frame_url", "last_frame_image":
		return true
	default:
		return false
	}
}

func mediaIsAPIMartDirectVideoReferenceField(sourceKey string) bool {
	switch sourceKey {
	case "video_url", "video_urls", "input_video_url", "input_video_urls", "reference_video_url", "reference_video_urls":
		return true
	default:
		return false
	}
}

func mediaIsAPIMartDirectAudioReferenceField(sourceKey string) bool {
	switch sourceKey {
	case "audio_url", "audio_urls", "input_audio_url", "input_audio_urls", "reference_audio_url", "reference_audio_urls":
		return true
	default:
		return false
	}
}

func mediaIsAPIMartVideoReferenceSource(sourceKey string, values []string) bool {
	switch sourceKey {
	case "video", "videos", "video_url", "video_urls", "input_video_url", "input_video_urls", "video_reference", "video_reference[]", "reference_video_url", "reference_video_urls":
		return true
	}
	for _, value := range values {
		lowered := strings.ToLower(strings.TrimSpace(value))
		if strings.HasPrefix(lowered, "data:video/") || strings.HasSuffix(lowered, ".mp4") || strings.HasSuffix(lowered, ".mov") || strings.HasSuffix(lowered, ".webm") {
			return true
		}
	}
	return false
}

func mediaIsAPIMartAudioReferenceSource(sourceKey string, values []string) bool {
	switch sourceKey {
	case "audio", "audios", "audio_url", "audio_urls", "input_audio_url", "input_audio_urls", "audio_reference", "audio_reference[]", "reference_audio_url", "reference_audio_urls":
		return true
	}
	for _, value := range values {
		lowered := strings.ToLower(strings.TrimSpace(value))
		if strings.HasPrefix(lowered, "data:audio/") || strings.HasSuffix(lowered, ".mp3") || strings.HasSuffix(lowered, ".wav") || strings.HasSuffix(lowered, ".m4a") {
			return true
		}
	}
	return false
}

func mediaIsAPIMartImageReferenceSource(sourceKey string, values []string) bool {
	switch sourceKey {
	case "image", "images", "image_url", "image_urls", "input_url", "input_urls", "input_reference", "input_reference[]", "image_input", "reference_image", "reference_images", "reference_image_url", "reference_image_urls", "first_frame_url", "first_frame_image", "last_frame_url", "last_frame_image":
		return true
	}
	for _, value := range values {
		lowered := strings.ToLower(strings.TrimSpace(value))
		if strings.HasPrefix(lowered, "data:image/") || strings.HasSuffix(lowered, ".png") || strings.HasSuffix(lowered, ".jpg") || strings.HasSuffix(lowered, ".jpeg") || strings.HasSuffix(lowered, ".webp") {
			return true
		}
	}
	return false
}

func mediaNormalizeAPIMartReferenceValues(value any, channel model.ModelChannel) ([]string, error) {
	raw := mediaCollectAPIMartReferenceStrings(value, 0)
	result := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(item), "data:image/") {
			uploaded, err := mediaUploadAPIMartDataImage(channel, item)
			if err != nil {
				return nil, err
			}
			result = append(result, uploaded)
			continue
		}
		if strings.HasPrefix(strings.ToLower(item), "data:video/") {
			return nil, errors.New("APIMart data URI video references are not supported; use a public video URL")
		}
		if strings.HasPrefix(strings.ToLower(item), "data:audio/") {
			return nil, errors.New("APIMart data URI audio references are not supported; use a public audio URL")
		}
		result = append(result, item)
	}
	return result, nil
}

func mediaCollectAPIMartReferenceStrings(value any, depth int) []string {
	if depth > 6 || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return []string{typed}
	case []string:
		return typed
	case []any:
		var result []string
		for _, item := range typed {
			result = append(result, mediaCollectAPIMartReferenceStrings(item, depth+1)...)
		}
		return result
	case map[string]any:
		for _, key := range []string{"url", "image_url", "imageUrl", "video_url", "videoUrl", "download_url", "downloadUrl"} {
			if text := strings.TrimSpace(mediaToStringSafe(typed[key])); text != "" {
				return []string{text}
			}
		}
		var result []string
		for _, item := range typed {
			result = append(result, mediaCollectAPIMartReferenceStrings(item, depth+1)...)
		}
		return result
	default:
		if text := strings.TrimSpace(mediaToStringSafe(value)); text != "" {
			return []string{text}
		}
	}
	return nil
}

func mediaUploadAPIMartDataImage(channel model.ModelChannel, dataURI string) (string, error) {
	mediaType, encoded, ok := strings.Cut(strings.TrimSpace(dataURI), ",")
	if !ok || !strings.Contains(strings.ToLower(mediaType), ";base64") {
		return "", errors.New("APIMart image upload failed: invalid data URI")
	}
	contentType := strings.TrimPrefix(strings.Split(strings.TrimPrefix(mediaType, "data:"), ";")[0], "data:")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("APIMart image upload failed: %v", err)
	}
	return mediaUploadAPIMartImageBytes(channel, data, mediaNormalizeAPIMartReferenceFilename("reference", contentType), contentType)
}

func mediaUploadAPIMartImageBytes(channel model.ModelChannel, data []byte, filename string, contentType string) (string, error) {
	if len(data) == 0 || strings.TrimSpace(channel.APIKey) == "" {
		return "", errors.New("APIMart image upload failed: empty file or missing API key")
	}
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = http.DetectContentType(data)
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		return "", fmt.Errorf("APIMart image upload failed: unsupported content type %s", contentType)
	}

	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)
	filename = mediaNormalizeAPIMartReferenceFilename(filename, contentType)
	partHeader := textproto.MIMEHeader{}
	partHeader.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, strings.ReplaceAll(strings.ReplaceAll(filename, "\\", "\\\\"), `"`, `\"`)))
	partHeader.Set("Content-Type", contentType)
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	_ = writer.Close()

	request, err := http.NewRequest(http.MethodPost, BuildModelChannelURL(channel, MediaAPIMartImageUploadPath), &requestBody)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+channel.APIKey)
	request.Header.Set("Content-Type", writer.FormDataContentType())

	response, err := MediaHTTPClientForChannel(channel).Do(request)
	if err != nil {
		log.Printf("APIMart image upload failed: filename=%s", filename)
		return "", errors.New("APIMart image upload failed")
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, 512*1024))
	if response.StatusCode >= http.StatusBadRequest {
		log.Printf("APIMart image upload error: filename=%s status=%d", filename, response.StatusCode)
		return "", fmt.Errorf("APIMart image upload failed: %s", redactMediaError(MediaReadUpstreamAIErrorMessage(body, response.StatusCode), channel.APIKey))
	}

	var result struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(body, &result) != nil || strings.TrimSpace(result.URL) == "" {
		return "", errors.New("APIMart image upload failed: no URL returned")
	}
	return strings.TrimSpace(result.URL), nil
}

func mediaReadAPIMartFormFileBytes(header *multipart.FileHeader) ([]byte, string) {
	file, err := header.Open()
	if err != nil {
		return nil, ""
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 32<<20))
	if err != nil || len(data) == 0 {
		return nil, ""
	}
	contentType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = http.DetectContentType(data)
	}
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = mediaDetectAPIMartReferenceContentType(header.Filename)
	}
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = "image/png"
	}
	return data, contentType
}

func mediaNormalizeAPIMartReferenceFilename(filename string, contentType string) string {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		filename = "reference"
	}
	if strings.Contains(strings.ToLower(filename), ".") {
		return filename
	}
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "image/png":
		return filename + ".png"
	case "image/jpeg":
		return filename + ".jpg"
	case "image/webp":
		return filename + ".webp"
	case "image/gif":
		return filename + ".gif"
	default:
		return filename
	}
}

func mediaDetectAPIMartReferenceContentType(filename string) string {
	filename = strings.ToLower(strings.TrimSpace(filename))
	switch {
	case strings.HasSuffix(filename, ".png"):
		return "image/png"
	case strings.HasSuffix(filename, ".jpg"), strings.HasSuffix(filename, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(filename, ".webp"):
		return "image/webp"
	case strings.HasSuffix(filename, ".gif"):
		return "image/gif"
	case strings.HasSuffix(filename, ".mp4"):
		return "video/mp4"
	case strings.HasSuffix(filename, ".mov"):
		return "video/quicktime"
	case strings.HasSuffix(filename, ".webm"):
		return "video/webm"
	default:
		return ""
	}
}

func mediaIsAPIMartKlingV26MotionControlModel(modelName string) bool {
	model := mediaNormalizeAPIMartModelName(modelName)
	return model == "kling-v2-6-motion-control" || model == "kling-v3-motion-control"
}

func mediaNormalizeAPIMartModelName(modelName string) string {
	model := strings.ToLower(strings.TrimSpace(modelName))
	model = strings.ReplaceAll(model, "_", "-")
	model = strings.ReplaceAll(model, ".", "-")
	model = strings.ReplaceAll(model, "/", "-")
	return model
}

func mediaIsAPIMartSeedance2Model(modelName string) bool {
	model := mediaNormalizeAPIMartModelName(modelName)
	return strings.Contains(model, "seedance-2-")
}

func mediaIsAPIMartSeedance25Model(modelName string) bool {
	model := mediaNormalizeAPIMartModelName(modelName)
	return strings.HasSuffix(model, "seedance-2-5")
}

func mediaNormalizeAPIMartRatio(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" || value == "auto" {
		return "auto"
	}
	if width, height, ok := mediaParseAPIMartSize(value); ok {
		if ratio := mediaNormalizeAPIMartSizeRatio(width, height); ratio != "" {
			return ratio
		}
	}
	return value
}

func mediaParseAPIMartSize(value string) (int, int, bool) {
	value = strings.TrimSpace(strings.ToLower(value))
	separator := "x"
	if strings.Contains(value, "*") {
		separator = "*"
	}
	parts := strings.Split(value, separator)
	if len(parts) != 2 {
		return 0, 0, false
	}
	width, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || width <= 0 {
		return 0, 0, false
	}
	height, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || height <= 0 {
		return 0, 0, false
	}
	return width, height, true
}

func mediaNormalizeAPIMartSizeRatio(width int, height int) string {
	for _, item := range []struct {
		width  int
		height int
		ratio  string
	}{
		{1, 1, "1:1"},
		{2, 1, "2:1"},
		{1, 2, "1:2"},
		{3, 1, "3:1"},
		{1, 3, "1:3"},
		{5, 4, "5:4"},
		{4, 5, "4:5"},
		{16, 9, "16:9"},
		{9, 16, "9:16"},
		{4, 3, "4:3"},
		{3, 4, "3:4"},
		{3, 2, "3:2"},
		{2, 3, "2:3"},
		{21, 9, "21:9"},
		{9, 21, "9:21"},
	} {
		diff := width*item.height - height*item.width
		if diff < 0 {
			diff = -diff
		}
		if diff*100 <= width*item.height*4 {
			return item.ratio
		}
	}
	return ""
}

func mediaApimartSizeResolution(value string) string {
	width, height, ok := mediaParseAPIMartSize(value)
	if !ok {
		return ""
	}
	longSide := width
	if height > longSide {
		longSide = height
	}
	switch {
	case longSide >= 3500:
		return "4K"
	case longSide >= 1700:
		return "2K"
	case longSide >= 900:
		return "1K"
	default:
		return ""
	}
}

func mediaApimartQualityResolution(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "low", "standard":
		return "1K"
	case "medium", "hd":
		return "2K"
	case "high", "uhd":
		return "4K"
	default:
		return ""
	}
}

func mediaClampAPIMartImageResolution(value string, config mediaApimartInputConfig) string {
	level := mediaApimartResolutionLevel(value)
	if level == 0 {
		return value
	}
	if maxLevel := mediaApimartResolutionLevel(config.maxResolution); maxLevel > 0 && level > maxLevel {
		level = maxLevel
	}
	if minLevel := mediaApimartResolutionLevel(config.minResolution); minLevel > 0 && level < minLevel {
		level = minLevel
	}
	switch level {
	case 1:
		return "1K"
	case 2:
		return "2K"
	case 3:
		return "3K"
	case 4:
		return "4K"
	default:
		return value
	}
}

func mediaApimartResolutionLevel(value string) int {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "0.5", "0.5k", "512", "512p":
		return 1
	case "1", "1k", "1024", "1024p", "low", "standard":
		return 1
	case "2", "2k", "2048", "2048p", "medium", "hd":
		return 2
	case "3", "3k", "3072":
		return 3
	case "4", "4k", "4096", "4096p", "high", "uhd":
		return 4
	default:
		return 0
	}
}

func mediaNormalizeAPIMartVideoResolution(value string, config mediaApimartInputConfig) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimSuffix(value, " ")
	normalized := value
	switch value {
	case "480", "480p", "sd", "low":
		normalized = "480p"
	case "512", "512p":
		normalized = "512p"
	case "540", "540p":
		normalized = "540p"
	case "720", "720p", "hd", "medium", "standard":
		normalized = "720p"
	case "768", "768p":
		normalized = "768p"
	case "1080", "1080p", "fhd", "high", "pro":
		normalized = "1080p"
	case "2160", "2160p", "4k", "uhd":
		normalized = "4k"
	case "360", "360p":
		normalized = "360p"
	}
	if config.maxResolution == "720p" && (normalized == "1080p" || normalized == "4k") {
		return "720p"
	}
	return normalized
}

func mediaNormalizeAPIMartImageResolution(value string, mode string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimSuffix(value, "px")
	normalized := value
	switch value {
	case "0.5", "0.5k", "512", "512p":
		normalized = "0.5k"
	case "1", "1k", "1024", "1024p", "low", "standard":
		normalized = "1k"
	case "2", "2k", "2048", "2048p", "medium", "hd":
		normalized = "2k"
	case "3", "3k", "3072":
		normalized = "3k"
	case "4", "4k", "4096", "4096p", "high", "uhd":
		normalized = "4k"
	}
	if mode == "lower" {
		return normalized
	}
	return strings.ToUpper(normalized)
}

func mediaNormalizeAPIMartInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case float32:
		return int(typed)
	case json.Number:
		i, _ := typed.Int64()
		return int(i)
	default:
		text := strings.TrimSpace(fmt.Sprint(value))
		text = strings.TrimSuffix(strings.ToLower(text), "s")
		i, _ := strconv.Atoi(text)
		return i
	}
}

func MediaTransformAPIMartCreateVideoResponse(payload []byte, modelName string) ([]byte, bool) {
	taskID, status, ok := MediaReadAPIMartCreateTask(payload)
	if !ok {
		return nil, false
	}
	converted := map[string]any{
		"id":     taskID,
		"object": "video",
		"status": mediaNormalizeAPIMartTaskStatus(status),
		"model":  modelName,
	}
	encoded, err := json.Marshal(converted)
	if err != nil {
		return nil, false
	}
	return encoded, true
}

func MediaTransformAPIMartTaskResponse(payload []byte, modelName string) ([]byte, bool) {
	var result struct {
		Code int `json:"code"`
		Data struct {
			ID       string         `json:"id"`
			Status   string         `json:"status"`
			Progress int            `json:"progress"`
			Result   map[string]any `json:"result"`
			Error    *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"data"`
		Msg string `json:"msg"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return nil, false
	}
	if result.Code != 200 || strings.TrimSpace(result.Data.ID) == "" {
		return nil, false
	}
	converted := map[string]any{
		"id":       result.Data.ID,
		"object":   "video",
		"status":   mediaNormalizeAPIMartTaskStatus(result.Data.Status),
		"progress": result.Data.Progress,
		"model":    modelName,
	}
	videoURL := MediaFirstNonEmpty(mediaExtractAPIMartResultURL(result.Data.Result, "videos"), mediaExtractAPIMartResultURL(result.Data.Result, "video"))
	if videoURL != "" {
		converted["video"] = map[string]any{"url": videoURL}
		converted["url"] = videoURL
		converted["data"] = []map[string]any{{"url": videoURL}}
	}
	if result.Data.Error != nil && strings.TrimSpace(result.Data.Error.Message) != "" {
		converted["error"] = result.Data.Error.Message
	}
	encoded, err := json.Marshal(converted)
	if err != nil {
		return nil, false
	}
	return encoded, true
}

func MediaReadAPIMartCreateTask(payload []byte) (string, string, bool) {
	var result struct {
		Code int `json:"code"`
		Data []struct {
			Status string `json:"status"`
			TaskID string `json:"task_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return "", "", false
	}
	if result.Code != 200 || len(result.Data) == 0 || strings.TrimSpace(result.Data[0].TaskID) == "" {
		return "", "", false
	}
	return strings.TrimSpace(result.Data[0].TaskID), result.Data[0].Status, true
}

func mediaNormalizeAPIMartTaskStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "submitted", "pending", "processing", "running", "queued":
		return "processing"
	case "completed", "success", "succeeded":
		return "completed"
	case "failed", "cancelled", "canceled":
		return "failed"
	default:
		if strings.TrimSpace(status) == "" {
			return "processing"
		}
		return status
	}
}

func mediaExtractAPIMartResultURL(result map[string]any, preferredKeys ...string) string {
	if result == nil {
		return ""
	}
	keys := append([]string{}, preferredKeys...)
	keys = append(keys, "url", "urls", "video_url", "videoUrl", "download_url", "downloadUrl", "output_url", "outputUrl", "images", "videos", "data", "result")
	for _, key := range keys {
		if url := mediaCollectAPIMartURL(result[key], 0); url != "" {
			return url
		}
	}
	return ""
}

func mediaCollectAPIMartURL(value any, depth int) string {
	if depth > 6 || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
			return text
		}
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			return mediaCollectAPIMartURL(parsed, depth+1)
		}
	case []any:
		for _, item := range typed {
			if url := mediaCollectAPIMartURL(item, depth+1); url != "" {
				return url
			}
		}
	case map[string]any:
		for _, key := range []string{"url", "urls", "image_url", "imageUrl", "video_url", "videoUrl", "download_url", "downloadUrl", "images", "videos", "data", "result"} {
			if url := mediaCollectAPIMartURL(typed[key], depth+1); url != "" {
				return url
			}
		}
	}
	return ""
}

func MediaBuildAPIMartTaskURL(channel model.ModelChannel, taskID string) string {
	return BuildModelChannelURL(channel, "/tasks/"+url.PathEscape(taskID)+"?language=zh")
}

func MediaReadWrappedTaskError(payload []byte) string {
	var root struct {
		Code  *int   `json:"code"`
		Msg   string `json:"msg"`
		Error any    `json:"error"`
		Data  any    `json:"data"`
	}
	if len(payload) == 0 || json.Unmarshal(payload, &root) != nil {
		return ""
	}
	if root.Code != nil && *root.Code != 0 {
		return MediaFirstNonEmpty(root.Msg, "AI 接口请求失败")
	}
	if root.Error != nil {
		if errMap, ok := root.Error.(map[string]any); ok {
			return MediaFirstNonEmpty(mediaToStringSafe(errMap["message"]), mediaToStringSafe(errMap["msg"]), mediaToStringSafe(root.Error))
		}
		return mediaToStringSafe(root.Error)
	}
	return ""
}

func MediaImageURLsFromAIResponse(payload []byte, contentType string, collectAll bool, includeChatImages bool) ([]string, string, int64, error) {
	candidates, err := MediaImageCandidatesFromAIResponse(payload, contentType, includeChatImages)
	if err != nil {
		return nil, "", 0, err
	}
	urls := make([]string, 0, len(candidates))
	seen := map[string]bool{}
	firstMimeType := ""
	var firstBytes int64
	for _, candidate := range candidates {
		url := candidate
		mimeType := ""
		var bytes int64
		if !strings.HasPrefix(candidate, "http://") && !strings.HasPrefix(candidate, "https://") {
			data, detectedMimeType, err := MediaImageCandidateBytes(candidate)
			if err != nil || len(data) == 0 {
				continue
			}
			mimeType = detectedMimeType
			bytes = int64(len(data))
			if !strings.HasPrefix(candidate, "data:image/") {
				url = "data:" + mimeType + ";base64," + candidate
			}
		}
		if seen[url] {
			continue
		}
		seen[url] = true
		urls = append(urls, url)
		if len(urls) == 1 {
			firstMimeType = mimeType
			firstBytes = bytes
		}
		if !collectAll {
			return urls, firstMimeType, firstBytes, nil
		}
	}
	if len(urls) == 0 {
		return nil, "", 0, errors.New("图片接口没有返回图片")
	}
	return urls, firstMimeType, firstBytes, nil
}

func MediaImageCandidatesFromAIResponse(payload []byte, contentType string, includeChatImages bool) ([]string, error) {
	if !mediaIsServerSentEventResponse(payload, contentType) {
		var root any
		if err := json.Unmarshal(payload, &root); err != nil {
			return nil, err
		}
		return mediaCollectImageCandidates(root, 0, includeChatImages), nil
	}

	events, err := mediaParseServerSentJSONEvents(payload)
	if err != nil {
		return nil, err
	}
	var candidates []string
	for index := len(events) - 1; index >= 0; index-- {
		event := events[index]
		encoded, _ := json.Marshal(event.data)
		if message := MediaReadWrappedTaskError(encoded); message != "" {
			return nil, errors.New(message)
		}
		if strings.EqualFold(event.name, "error") {
			return nil, errors.New("图片流式接口返回错误")
		}
		candidates = append(candidates, mediaCollectImageCandidates(event.data, 0, includeChatImages)...)
	}
	return candidates, nil
}

func mediaIsServerSentEventResponse(payload []byte, contentType string) bool {
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		return true
	}
	trimmed := bytes.TrimSpace(payload)
	return bytes.HasPrefix(trimmed, []byte("event:")) || bytes.HasPrefix(trimmed, []byte("data:"))
}

func mediaParseServerSentJSONEvents(payload []byte) ([]mediaServerSentJSONEvent, error) {
	normalized := strings.ReplaceAll(string(payload), "\r\n", "\n")
	events := make([]mediaServerSentJSONEvent, 0)
	for _, block := range strings.Split(normalized, "\n\n") {
		name := ""
		dataLines := make([]string, 0)
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event:"):
				name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				dataLines = append(dataLines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		data := strings.TrimSpace(strings.Join(dataLines, "\n"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var decoded any
		if err := json.Unmarshal([]byte(data), &decoded); err != nil {
			return nil, err
		}
		events = append(events, mediaServerSentJSONEvent{name: name, data: decoded})
	}
	if len(events) == 0 {
		return nil, errors.New("图片流式接口没有返回可解析事件")
	}
	return events, nil
}

func mediaCollectImageCandidates(value any, depth int, includeChatImages bool) []string {
	if depth > 7 || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") || strings.HasPrefix(text, "data:image/") || MediaLooksLikeBase64(text) {
			return []string{text}
		}
	case []any:
		var result []string
		for _, item := range typed {
			result = append(result, mediaCollectImageCandidates(item, depth+1, includeChatImages)...)
		}
		return result
	case map[string]any:
		keys := []string{"url", "b64_json", "partial_image_b64", "image_url", "image", "image_data", "base64", "inlineData", "parts", "content", "candidates", "result", "response", "data", "output"}
		if includeChatImages {
			keys = append(keys, "choices", "message", "images")
		}
		var result []string
		for _, key := range keys {
			result = append(result, mediaCollectImageCandidates(typed[key], depth+1, includeChatImages)...)
		}
		return result
	}
	return nil
}

func MediaImageCandidateBytes(value string) ([]byte, string, error) {
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		request, err := http.NewRequest(http.MethodGet, value, nil)
		if err != nil {
			return nil, "", err
		}
		response, err := SafeProxyHTTPClient().Do(request)
		if err != nil {
			return nil, "", err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, "", errors.New(response.Status)
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, 32*1024*1024))
		if err != nil {
			return nil, "", err
		}
		mimeType := response.Header.Get("Content-Type")
		if mimeType == "" {
			mimeType = http.DetectContentType(data)
		}
		return data, strings.Split(mimeType, ";")[0], nil
	}
	if strings.HasPrefix(value, "data:image/") {
		parts := strings.SplitN(value, ",", 2)
		if len(parts) != 2 {
			return nil, "", errors.New("无效图片 data url")
		}
		mimeType := strings.TrimPrefix(strings.Split(strings.TrimPrefix(parts[0], "data:"), ";")[0], " ")
		data, err := base64.StdEncoding.DecodeString(parts[1])
		return data, mimeType, err
	}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, "", err
	}
	return data, http.DetectContentType(data), nil
}

func MediaImageSize(data []byte) (int, int) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return config.Width, config.Height
}

func MediaNormalizeMiMoTTSBody(body []byte, contentType string, modelName string) ([]byte, string, error) {
	if !strings.Contains(strings.ToLower(contentType), "application/json") {
		return nil, "", errors.New("MiMo TTS 仅支持 JSON 请求")
	}
	var input mediaMimoTTSProxyRequest
	if err := json.Unmarshal(body, &input); err != nil {
		return nil, "", err
	}
	input.Model = strings.TrimSpace(MediaFirstNonEmpty(input.Model, modelName))
	input.Input = strings.TrimSpace(input.Input)
	if input.Input == "" {
		return nil, "", errors.New("MiMo TTS 缺少播报文本")
	}

	messages := make([]map[string]string, 0, 2)
	format := strings.ToLower(strings.TrimSpace(input.ResponseFormat))
	if format == "" {
		format = "wav"
	}
	if format != "wav" && format != "mp3" {
		return nil, "", errors.New("MiMo TTS 当前仅支持 WAV 或 MP3 输出")
	}
	audio := map[string]any{"format": format}
	switch strings.ToLower(input.Model) {
	case "mimo-v2.5-tts":
		if instructions := strings.TrimSpace(input.Instructions); instructions != "" {
			messages = append(messages, map[string]string{"role": "user", "content": instructions})
		}
		voice := strings.TrimSpace(input.Voice)
		if voice == "" {
			voice = "冰糖"
		}
		audio["voice"] = voice
	case "mimo-v2.5-tts-voicedesign":
		description := strings.TrimSpace(input.VoiceDesignPrompt)
		if description == "" {
			return nil, "", errors.New("MiMo VoiceDesign 缺少音色描述")
		}
		messages = append(messages, map[string]string{"role": "user", "content": description})
	case "mimo-v2.5-tts-voiceclone":
		if instructions := strings.TrimSpace(input.Instructions); instructions != "" {
			messages = append(messages, map[string]string{"role": "user", "content": instructions})
		}
		reference := strings.TrimSpace(input.VoiceCloneAudioData)
		if reference == "" {
			return nil, "", errors.New("MiMo VoiceClone 缺少参考音频")
		}
		audio["voice"] = reference
	default:
		return nil, "", errors.New("不支持的 MiMo TTS 模型")
	}
	messages = append(messages, map[string]string{"role": "assistant", "content": input.Input})

	payload := map[string]any{
		"model":    input.Model,
		"messages": messages,
		"audio":    audio,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	return encoded, "application/json", nil
}

func mediaIsMiniMaxH3Channel(channel model.ModelChannel, modelName string) bool {
	return IsMiniMaxChannel(channel) && IsMiniMaxH3ModelName(modelName)
}

func mediaToStringSafe(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func mediaIsEmptyValue(value any) bool {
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

func mediaBoolLike(value any) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(mediaToStringSafe(value)))
	return err == nil && parsed
}

func MediaTransformVideoCreatePayload(payload []byte, request *http.Request, channel model.ModelChannel, modelName string) []byte {
	if IsGeminiChannel(channel) {
		if transformed, ok := mediaTransformGeminiVideoTaskResponse(payload); ok {
			return transformed
		}
	}
	if IsWangpaiChannel(channel) {
		if transformed, ok := WangpaiTransformGeneration(payload); ok {
			return transformed
		}
	}
	if MediaIsAPIMartChannel(channel, modelName) && strings.Contains(request.URL.Path, "/videos/generations") {
		if transformed, ok := MediaTransformAPIMartCreateVideoResponse(payload, modelName); ok {
			return transformed
		}
	}
	return payload
}

func MediaTransformVideoStatusPayload(payload []byte, request *http.Request, channel model.ModelChannel, modelName string) []byte {
	if IsGeminiChannel(channel) {
		if transformed, ok := mediaTransformGeminiVideoTaskResponse(payload); ok {
			return transformed
		}
	}
	if IsWangpaiChannel(channel) {
		if transformed, ok := WangpaiTransformGeneration(payload); ok {
			return transformed
		}
	}
	if MediaIsAPIMartChannel(channel, modelName) && strings.Contains(request.URL.Path, "/tasks/") {
		if transformed, ok := MediaTransformAPIMartTaskResponse(payload, modelName); ok {
			return transformed
		}
	}
	return payload
}

func mediaTransformGeminiVideoTaskResponse(payload []byte) ([]byte, bool) {
	var root map[string]any
	if len(payload) == 0 || json.Unmarshal(payload, &root) != nil {
		return nil, false
	}
	name := mediaReadStringPath(root, "name")
	done, _ := root["done"].(bool)
	videoURL := MediaFindFirstHTTPURL(root)
	errorMessage := MediaFirstNonEmpty(mediaReadStringPath(root, "error.message"))
	status := "processing"
	progress := 0
	if errorMessage != "" {
		status = "failed"
	} else if done && videoURL != "" {
		status = "completed"
		progress = 100
	} else if done {
		status = "failed"
		errorMessage = "Gemini Veo 任务完成但没有返回视频地址"
	}
	transformed, err := json.Marshal(map[string]any{
		"id":        name,
		"task_id":   name,
		"status":    status,
		"progress":  progress,
		"video_url": videoURL,
		"error":     map[string]any{"message": errorMessage},
	})
	return transformed, err == nil
}

func MediaReadVideoCreateErrorMessage(raw []byte, transformed []byte, _ model.ModelChannel, _ string) string {
	return MediaVideoErrorMessage(MediaFirstNonEmpty(mediaReadProviderPayloadError(raw), mediaReadNormalizedVideoError(transformed)))
}

func MediaReadVideoStatusErrorMessage(raw []byte, transformed []byte, _ model.ModelChannel, _ string) string {
	return MediaVideoErrorMessage(MediaFirstNonEmpty(mediaReadProviderPayloadError(raw), mediaReadNormalizedVideoError(transformed)))
}

func MediaParseVideoTaskPayload(payload []byte, modelName string) MediaParsedVideoTaskPayload {
	var root any
	if len(payload) == 0 || json.Unmarshal(payload, &root) != nil {
		return MediaParsedVideoTaskPayload{Status: "processing"}
	}
	data := mediaNormalizeVideoPayloadMap(root)
	result := MediaParsedVideoTaskPayload{
		UpstreamTaskID:  MediaFirstNonEmpty(mediaReadStringPath(data, "task_id"), mediaReadStringPath(data, "taskId"), mediaReadStringPath(data, "id"), mediaReadStringPath(data, "request_id")),
		UpstreamVideoID: MediaFirstNonEmpty(mediaReadStringPath(data, "video_id"), mediaReadStringPath(data, "videoId")),
		Status:          NormalizeVideoTaskStatus(MediaFirstNonEmpty(mediaReadStringPath(data, "status"), mediaReadStringPath(data, "state"), mediaReadStringPath(data, "task_status"))),
		Progress:        mediaReadIntPath(data, "progress"),
		Seconds:         MediaFirstNonEmpty(mediaReadStringPath(data, "seconds"), mediaReadStringPath(data, "duration")),
		Size:            MediaFirstNonEmpty(mediaReadStringPath(data, "size"), mediaReadStringPath(data, "resolution"), mediaReadSizeFromDimensions(data)),
		VideoURL:        MediaFirstNonEmpty(mediaReadStringPath(data, "video_url"), mediaReadStringPath(data, "content.video_url"), mediaReadStringPath(data, "url"), mediaReadStringPath(data, "remixed_from_video_id"), mediaReadStringPath(data, "output_url"), mediaReadStringPath(data, "download_url"), MediaFindFirstHTTPURL(data)),
		Error:           MediaFirstNonEmpty(mediaReadStringPath(data, "error.message"), mediaReadStringPath(data, "error")),
		ErrorDetail:     "",
	}
	if result.UpstreamTaskID == result.UpstreamVideoID && strings.HasPrefix(result.UpstreamVideoID, "video_") {
		result.UpstreamTaskID = ""
	}
	if result.Status == "" {
		result.Status = "processing"
	}
	if result.VideoURL != "" {
		result.Status = "completed"
		result.Progress = 100
	}
	if result.Status == "failed" && result.Error == "" {
		result.Error = MediaFirstNonEmpty(mediaReadStringPath(data, "message"), mediaReadStringPath(data, "msg"), "视频任务生成失败")
	}
	if result.UpstreamVideoID == "" && MediaIsAgnesVideoModel(modelName) && strings.HasPrefix(result.VideoURL, "video_") {
		result.UpstreamVideoID = result.VideoURL
	}
	if result.Error != "" {
		result.ErrorDetail = string(payload)
		result.Error = MediaVideoErrorMessage(result.Error)
	}
	return result
}

func mediaNormalizeVideoPayloadMap(value any) map[string]any {
	switch typed := value.(type) {
	case map[string]any:
		if data, ok := typed["data"].(map[string]any); ok {
			for key, item := range typed {
				if _, exists := data[key]; !exists {
					data[key] = item
				}
			}
			return data
		}
		if data, ok := typed["data"].([]any); ok && len(data) > 0 {
			if item, ok := data[0].(map[string]any); ok {
				for key, value := range typed {
					if _, exists := item[key]; !exists {
						item[key] = value
					}
				}
				return item
			}
		}
		if task, ok := typed["task"].(map[string]any); ok {
			for key, item := range typed {
				if _, exists := task[key]; !exists {
					task[key] = item
				}
			}
			return task
		}
		return typed
	default:
		return map[string]any{}
	}
}

func mediaReadNormalizedVideoError(payload []byte) string {
	parsed := MediaParseVideoTaskPayload(payload, "")
	if parsed.Status == "failed" || parsed.Error != "" {
		return MediaFirstNonEmpty(parsed.Error, "视频任务生成失败")
	}
	return ""
}

func mediaReadProviderPayloadError(payload []byte) string {
	var value map[string]any
	if len(payload) == 0 || json.Unmarshal(payload, &value) != nil {
		return ""
	}
	code, hasCode := value["code"]
	if !hasCode {
		return ""
	}
	successCode := false
	switch typed := code.(type) {
	case float64:
		successCode = typed == 0 || typed == 200
	case string:
		text := strings.TrimSpace(strings.ToLower(typed))
		successCode = text == "" || text == "0" || text == "200" || text == "success" || text == "ok"
	default:
		successCode = false
	}
	if successCode {
		return ""
	}
	return MediaFirstNonEmpty(mediaReadStringPath(value, "error.message"), mediaReadStringPath(value, "error"), mediaReadStringPath(value, "message"), mediaReadStringPath(value, "msg"), fmt.Sprint(code))
}

func mediaReadStringPath(data map[string]any, path string) string {
	var current any = data
	for _, part := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = m[part]
	}
	return strings.TrimSpace(mediaToStringSafe(current))
}

func mediaReadIntPath(data map[string]any, key string) int {
	value := data[key]
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case json.Number:
		number, _ := typed.Int64()
		return int(number)
	case string:
		var number int
		_, _ = fmt.Sscanf(strings.TrimSpace(typed), "%d", &number)
		return number
	default:
		return 0
	}
}

func mediaReadSizeFromDimensions(data map[string]any) string {
	width := mediaReadIntPath(data, "width")
	height := mediaReadIntPath(data, "height")
	if width > 0 && height > 0 {
		return fmt.Sprintf("%dx%d", width, height)
	}
	return ""
}

func MediaFindFirstHTTPURL(value any) string {
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
			return text
		}
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			return MediaFindFirstHTTPURL(parsed)
		}
	case []any:
		for _, item := range typed {
			if url := MediaFindFirstHTTPURL(item); url != "" {
				return url
			}
		}
	case map[string]any:
		for _, key := range []string{"uri", "url", "video_url", "videoUrl", "download_url", "downloadUrl", "output_url", "outputUrl", "resultUrls", "result_urls", "videoUrls", "video_urls", "urls", "videos", "video_result", "video", "generatedSamples", "generateVideoResponse", "response", "data", "result", "metadata"} {
			if url := MediaFindFirstHTTPURL(typed[key]); url != "" {
				return url
			}
		}
	}
	return ""
}

const MediaAPIMartImageUploadPath = "/uploads/images"

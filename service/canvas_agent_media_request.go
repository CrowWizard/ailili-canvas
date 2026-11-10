package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

func agentMediaEffectiveConfig(global, metadata map[string]any, kind string) map[string]any {
	config := make(map[string]any, len(global)+len(metadata))
	for key, value := range global {
		config[key] = value
	}
	config["model"] = MediaFirstNonEmpty(agentMediaString(metadata["model"]), agentMediaString(global[kind+"Model"]), agentMediaString(global["model"]))
	config["channelId"] = MediaFirstNonEmpty(agentMediaString(metadata["channelId"]), agentMediaString(global[kind+"ChannelId"]), agentMediaString(global["activeChannelId"]))
	config["size"] = MediaFirstNonEmpty(agentMediaString(metadata["size"]), agentMediaString(global[map[string]string{"image": "imageSize", "video": "videoSize", "audio": "size"}[kind]]), agentMediaString(global["size"]))
	for _, key := range []string{"quality", "vquality", "audioVoice", "audioFormat", "audioSpeed", "audioInstructions", "grokTtsVoice", "grokTtsLanguage", "grokTtsFormat", "grokTtsSpeed", "glmTtsVoice", "glmTtsFormat", "glmTtsSpeed", "mimoTtsVoice", "mimoTtsFormat", "mimoVoiceDesignPrompt", "geminiTtsVoice"} {
		if value, ok := metadata[key]; ok {
			config[key] = value
		}
	}
	for source, target := range map[string]string{"seconds": "videoSeconds", "generateAudio": "videoGenerateAudio", "mode": "videoMode", "negativePrompt": "videoNegativePrompt", "characterOrientation": "videoCharacterOrientation", "multiShot": "videoMultiShot", "shotType": "videoShotType"} {
		if value, ok := metadata[source]; ok {
			config[target] = value
		}
	}
	if kind == "image" {
		if value, ok := global["imageQuality"]; ok && metadata["quality"] == nil {
			config["quality"] = value
		}
	}
	if kind == "video" {
		if value, ok := global["videoQuality"]; ok && metadata["vquality"] == nil {
			config["vquality"] = value
		}
	}
	if kind == "audio" && IsSeedAudioModel(agentMediaString(config["model"])) {
		config["seedAudio"] = agentSeedAudioConfig(global, metadata)
	}
	return config
}

func agentSeedAudioConfig(layers ...map[string]any) map[string]any {
	config := map[string]any{"referenceMode": "free", "speaker": "", "format": "mp3", "sampleRate": 0, "speechRate": 0, "loudnessRate": 0, "pitchRate": 0, "enableSubtitle": false, "aigcWatermark": false, "metadataWatermark": false}
	for _, layer := range layers {
		values, _ := layer["seedAudio"].(map[string]any)
		for key := range config {
			if value, ok := values[key]; ok {
				config[key] = value
			}
		}
	}
	return config
}

func agentSeedAudioSources(config, metadata map[string]any, sources []map[string]any) ([]map[string]any, error) {
	seed := agentSeedAudioConfig(config)
	mode := agentMediaString(seed["referenceMode"])
	if mode == "free" {
		return nil, nil
	}
	if mode == "voice" {
		if agentMediaString(seed["speaker"]) == "" {
			return nil, errors.New("Seed-Audio 音色参考需要真实 speaker ID")
		}
		return nil, nil
	}
	if mode != "audio" && mode != "image" {
		return nil, errors.New("Seed-Audio 参考方式必须为 free、voice、audio 或 image")
	}
	ids := stringArgs(metadata, "seedAudioReferenceNodeIds")
	if len(ids) == 0 || mode == "audio" && len(ids) > 3 || mode == "image" && len(ids) != 1 {
		return nil, errors.New("Seed-Audio 需要显式选择 1–3 条参考音频或 1 张参考图片，图片不能与音频或音色混用")
	}
	selected := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		var found map[string]any
		for _, source := range sources {
			if agentMediaString(source["id"]) == id {
				found = source
				break
			}
		}
		if found == nil {
			return nil, fmt.Errorf("Seed-Audio 参考节点 %s 必须包含在 sourceNodeIds 中", id)
		}
		kind := agentMediaString(found["type"])
		if kind == "panorama" {
			kind = "image"
		}
		meta := nodeMetadata(found)
		status := agentMediaString(meta["status"])
		if kind != mode || status != "success" && status != "completed" || agentMediaString(meta["content"]) == "" && agentMediaString(meta["storageKey"]) == "" {
			return nil, fmt.Errorf("Seed-Audio 参考节点 %s 类型不匹配或尚未完成，请重新选择", id)
		}
		selected = append(selected, found)
	}
	return selected, nil
}

func agentMediaChannel(user model.AuthUser, config map[string]any, kind string) (model.ModelChannel, bool, error) {
	selected := agentMediaString(config["channelId"])
	var channelConfig map[string]any
	for _, item := range agentMediaArray(config["channels"]) {
		entry, _ := item.(map[string]any)
		if agentMediaString(entry["id"]) == selected {
			channelConfig = entry
			break
		}
	}
	if channelConfig == nil {
		channelConfig = config
	}
	key := agentMediaString(channelConfig["apiKey"])
	if key == "" {
		if user.ID == "" || user.Role == model.UserRoleGuest {
			return model.ModelChannel{}, false, errors.New("本地媒体生成需要提供自己的模型渠道 API Key")
		}
		channel, err := PlatformModelChannel(user, agentMediaString(config["model"]))
		return channel, false, err
	}
	baseURL := MediaFirstNonEmpty(agentMediaString(channelConfig["baseUrl"]), agentMediaString(channelConfig["baseURL"]))
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return model.ModelChannel{}, true, errors.New("模型渠道地址无效")
	}
	protocol := MediaFirstNonEmpty(agentMediaString(channelConfig["protocol"]), "openai")
	switch protocol {
	case "openai", "gemini", "h32api", "apimart", "wangpai", "mimo", "volcengine-speech", "kuaizi", "doubao",
		"openai-wan", "openai-seedance", "openai-seedance-tun":
	default:
		return model.ModelChannel{}, true, errors.New("模型渠道协议不支持")
	}
	return model.ModelChannel{ID: "agent-byok:" + MediaFirstNonEmpty(selected, kind), Protocol: protocol, Name: MediaFirstNonEmpty(agentMediaString(channelConfig["name"]), "BYOK"), BaseURL: baseURL, APIKey: key, Timeout: 600, Enabled: true}, true, nil
}

type agentMediaReference struct{ id, kind, value, mimeType string }

func (job agentMediaJob) buildRequest(ctx context.Context, node map[string]any) (CanvasMediaRequest, error) {
	metadata := agentMediaMetadata(node)
	prompt, _ := metadata["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		return CanvasMediaRequest{}, errors.New("媒体生成提示词为空")
	}
	sources := job.sources
	if job.kind == "audio" && IsSeedAudioModel(agentMediaString(job.config["model"])) {
		var err error
		sources, err = agentSeedAudioSources(job.config, metadata, sources)
		if err != nil {
			return CanvasMediaRequest{}, err
		}
	}
	references := make([]agentMediaReference, 0, len(sources))
	for _, source := range sources {
		kind := agentMediaString(source["type"])
		if kind == "panorama" {
			kind = "image"
		}
		if kind == "videoCompose" {
			kind = "video"
		}
		if kind != "image" && kind != "video" && kind != "audio" {
			continue
		}
		meta := agentMediaMetadata(source)
		value, err := job.referenceValue(ctx, meta)
		if err != nil {
			return CanvasMediaRequest{}, err
		}
		if value == "" {
			continue
		}
		references = append(references, agentMediaReference{id: agentMediaString(source["id"]), kind: kind, value: value, mimeType: agentMediaString(meta["mimeType"])})
	}
	config := job.config
	systemPrompts, _ := config["systemPrompts"].(map[string]any)
	systemPrompt := MediaFirstNonEmpty(agentMediaString(systemPrompts[job.kind]), agentMediaString(config["systemPrompt"]))
	fullPrompt := prompt
	if systemPrompt != "" {
		fullPrompt = systemPrompt + "\n\n" + prompt
	}
	input := CanvasMediaRequest{User: job.exec.User, Channel: job.channel, BYOK: job.byok, Model: agentMediaString(config["model"]), ContentType: "application/json"}
	var payload map[string]any
	var err error
	switch job.kind {
	case "image":
		input.Endpoint, payload, input.Body, input.ContentType, err = job.imageRequest(ctx, fullPrompt, prompt, systemPrompt, references)
	case "video":
		input.Endpoint = "/videos"
		payload, input.Body, input.ContentType, err = job.videoRequest(ctx, fullPrompt, metadata, references)
	case "audio":
		input.Endpoint = "/audio/speech"
		payload, err = job.audioRequest(ctx, prompt, metadata, references)
	}
	if err != nil {
		return input, err
	}
	if payload != nil {
		input.Body, err = json.Marshal(payload)
	}
	return input, err
}

func (job agentMediaJob) referenceValue(ctx context.Context, metadata map[string]any) (string, error) {
	key := agentMediaString(metadata["storageKey"])
	content := agentMediaString(metadata["content"])
	if strings.HasPrefix(key, "server:") {
		id := strings.TrimPrefix(key, "server:")
		object, err := ReadableStorageObject(WithUser(ctx, job.exec.User), id)
		if err != nil {
			return "", err
		}
		videoTemplate := videoTemplateForUpstream(job.channel.UpstreamModel(agentMediaString(job.config["model"])))
		if job.kind == "video" && videoTemplate != "" ||
			!job.exec.Local && agentNumber(job.exec.Project["graphVersion"]) == 1 {
			return "/api/files/" + id + "/content", nil
		}
		if job.kind == "video" && MediaIsAPIMartChannel(job.channel, agentMediaString(job.config["model"])) && !strings.HasPrefix(object.MimeType, "image/") {
			access, err := IssueStorageObjectAccess(WithUser(ctx, job.exec.User), id, "upstream")
			return access.URL, err
		}
		stored, err := DownloadStorageObject(id, "")
		if err != nil {
			return "", err
		}
		defer stored.Stream.Close()
		data, err := io.ReadAll(io.LimitReader(stored.Stream, 80<<20))
		if err != nil {
			return "", err
		}
		return "data:" + stored.Object.MimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	}
	if strings.HasPrefix(content, "blob:") || strings.HasPrefix(key, "local:") && content == "" {
		return "", errors.New("本地参考素材必须在执行快照中提供 data URL")
	}
	if content == "" {
		return "", nil
	}
	if strings.HasPrefix(content, "data:") {
		return content, nil
	}
	var accessErr error
	content, accessErr = ResolveUpstreamMediaURL(WithUser(ctx, job.exec.User), content)
	if accessErr != nil {
		return "", accessErr
	}
	parsed, err := url.Parse(content)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
		return "", errors.New("参考素材地址不可由服务端读取")
	}
	return content, nil
}

var agentMediaReferenceObjectReader = func(ctx context.Context, id string) ([]byte, string, error) {
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return nil, "", err
	}
	stored, err := DownloadStorageObject(id, "")
	if err != nil {
		return nil, "", errors.New("参考素材读取失败")
	}
	defer stored.Stream.Close()
	data, err := io.ReadAll(io.LimitReader(stored.Stream, 80<<20))
	if err != nil {
		return nil, "", errors.New("参考素材读取失败")
	}
	return data, MediaFirstNonEmpty(stored.Object.MimeType, object.MimeType), nil
}

func agentMediaReferenceData(ctx context.Context, value string) ([]byte, string, error) {
	if strings.HasPrefix(value, "data:") {
		header, encoded, ok := strings.Cut(value, ",")
		if !ok || !strings.Contains(header, ";base64") {
			return nil, "", errors.New("参考素材 data URL 无效")
		}
		mimeType := strings.TrimPrefix(strings.Split(header, ";")[0], "data:")
		data, err := base64.StdEncoding.DecodeString(encoded)
		return data, mimeType, err
	}
	if id := agentMediaReferenceStorageID(value); id != "" {
		return agentMediaReferenceObjectReader(ctx, id)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, value, nil)
	if err != nil {
		return nil, "", errors.New("参考素材地址无效")
	}
	response, err := SafeProxyHTTPClient().Do(request)
	if err != nil {
		return nil, "", errors.New("参考素材读取失败")
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, "", fmt.Errorf("参考素材读取失败：%d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 80<<20))
	mimeType := strings.Split(response.Header.Get("Content-Type"), ";")[0]
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return data, mimeType, err
}

func agentMediaReferenceStorageID(value string) string {
	id, own, err := storageMediaObjectID(value)
	if err != nil || !own {
		return ""
	}
	return id
}

func agentMediaDataURL(ctx context.Context, value string) (string, error) {
	if strings.HasPrefix(value, "data:") {
		return value, nil
	}
	data, mimeType, err := agentMediaReferenceData(ctx, value)
	if err != nil {
		return "", err
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
func agentMediaInlineData(ctx context.Context, value string) (map[string]any, error) {
	data, mimeType, err := agentMediaReferenceData(ctx, value)
	if err != nil {
		return nil, err
	}
	return map[string]any{"mimeType": mimeType, "data": base64.StdEncoding.EncodeToString(data)}, nil
}

func (job agentMediaJob) imageRequest(ctx context.Context, prompt, rawPrompt, systemPrompt string, references []agentMediaReference) (string, map[string]any, []byte, string, error) {
	config := job.config
	modelName := agentMediaString(config["model"])
	name := strings.ToLower(modelName)
	images := []string{}
	for _, reference := range references {
		if reference.kind == "image" {
			images = append(images, reference.value)
		}
	}
	zhipu := name == "glm-image" || strings.HasPrefix(name, "cogview-")
	if zhipu && len(images) > 0 {
		return "", nil, nil, "", errors.New("智谱 GLM-Image 和 CogView 仅支持文生图")
	}
	quality := agentMediaString(config["quality"])
	if quality == "" {
		quality = "auto"
	}
	quality = mapOrValue(map[string]string{"1k": "low", "2k": "medium", "4k": "high"}, quality)
	size := agentMediaImageSize(quality, agentMediaString(config["size"]))
	endpoint := "/images/generations"
	if len(images) > 0 {
		endpoint = "/images/edits"
	}
	if IsGeminiChannel(job.channel) {
		parts := []any{map[string]any{"text": rawPrompt}}
		for _, value := range images {
			inline, err := agentMediaInlineData(ctx, value)
			if err != nil {
				return "", nil, nil, "", err
			}
			parts = append(parts, map[string]any{"inlineData": inline})
		}
		image := map[string]any{}
		ratio := agentMediaRatio(agentMediaString(config["size"]))
		if ratio != "adaptive" {
			image["aspectRatio"] = ratio
		}
		imageSize := map[string]string{"low": "1K", "medium": "2K", "high": "4K"}[quality]
		if imageSize != "" && !strings.Contains(name, "2.5") {
			image["imageSize"] = imageSize
		}
		payload := map[string]any{"model": modelName, "contents": []any{map[string]any{"role": "user", "parts": parts}}, "generationConfig": map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}, "responseFormat": map[string]any{"image": image}}}
		if systemPrompt != "" {
			payload["systemInstruction"] = map[string]any{"parts": []any{map[string]any{"text": systemPrompt}}}
		}
		return endpoint, payload, nil, "application/json", nil
	}
	if strings.Contains(name, "agnes-image") {
		payload := map[string]any{"model": modelName, "prompt": prompt}
		if len(images) > 0 {
			payload["extra_body"] = map[string]any{"image": images}
		}
		if strings.Contains(name, "2.1-flash") {
			payload["size"] = MediaFirstNonEmpty(map[string]string{"auto": "1K", "low": "2K", "medium": "3K", "high": "4K"}[quality], "1K")
			payload["ratio"] = agentMediaRatio(agentMediaString(config["size"]))
		} else if size != "" {
			payload["size"] = size
		}
		return "/images/generations", payload, nil, "application/json", nil
	}
	mode := MediaFirstNonEmpty(agentMediaString(config["imageApiMode"]), agentMediaString(config["apiMode"]))
	if !zhipu && (mode == "chat" || mode == "responses") {
		dataURLs := []string{}
		for _, value := range images {
			dataURL, err := agentMediaDataURL(ctx, value)
			if err != nil {
				return "", nil, nil, "", err
			}
			dataURLs = append(dataURLs, dataURL)
		}
		if mode == "chat" {
			content := []any{map[string]any{"type": "text", "text": prompt}}
			for _, value := range dataURLs {
				content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": value}})
			}
			payload := map[string]any{"model": modelName, "messages": []any{map[string]any{"role": "user", "content": content}}, "modalities": []string{"image", "text"}, "stream": false}
			imageConfig := map[string]any{}
			if ratio := agentMediaRatio(agentMediaString(config["size"])); ratio != "adaptive" {
				imageConfig["aspect_ratio"] = ratio
			}
			if resolution := map[string]string{"low": "1K", "medium": "2K", "high": "4K"}[quality]; resolution != "" {
				imageConfig["image_size"] = resolution
			}
			if len(imageConfig) > 0 {
				payload["image_config"] = imageConfig
			}
			return "/chat/completions", payload, nil, "application/json", nil
		}
		content := []any{map[string]any{"type": "input_text", "text": prompt}}
		for _, value := range dataURLs {
			content = append(content, map[string]any{"type": "input_image", "image_url": value})
		}
		tool := map[string]any{"type": "image_generation", "action": map[bool]string{true: "edit", false: "generate"}[len(images) > 0], "size": MediaFirstNonEmpty(size, "auto"), "quality": quality}
		return "/responses", map[string]any{"model": modelName, "input": []any{map[string]any{"role": "user", "content": content}}, "tools": []any{tool}, "tool_choice": "required"}, nil, "application/json", nil
	}
	payload := map[string]any{"model": modelName, "prompt": prompt}
	if strings.HasPrefix(name, "grok-imagine-image") {
		if len(images) > 0 {
			items := []any{}
			for _, value := range images {
				dataURL, err := agentMediaDataURL(ctx, value)
				if err != nil {
					return "", nil, nil, "", err
				}
				items = append(items, map[string]any{"url": dataURL})
			}
			payload["images"] = items
		}
		if ratio := agentMediaRatio(agentMediaString(config["size"])); ratio != "adaptive" {
			payload["aspect_ratio"] = ratio
		}
		if quality != "auto" {
			resolution := "1k"
			if quality == "medium" || quality == "high" || quality == "hd" {
				resolution = "2k"
			}
			if len(images) > 0 && strings.Contains(name, "edit") {
				resolution = "1k"
			}
			payload["resolution"] = resolution
		}
	} else {
		if size != "" {
			payload["size"] = size
		}
		if zhipu {
			if name == "glm-image" {
				quality = "hd"
			} else if quality != "auto" {
				if quality == "high" || quality == "hd" {
					quality = "hd"
				} else {
					quality = "standard"
				}
			}
		}
		payload["quality"] = quality
	}
	if !zhipu {
		payload["response_format"] = "url"
	}
	if len(images) > 0 && !strings.HasPrefix(name, "grok-imagine-image") {
		files := []agentMediaFormFile{}
		for _, value := range images {
			data, mimeType, err := agentMediaReferenceData(ctx, value)
			if err != nil {
				return "", nil, nil, "", err
			}
			files = append(files, agentMediaFormFile{field: "image", data: data, mimeType: mimeType})
		}
		body, contentType, err := agentMediaMultipart(payload, files)
		return endpoint, nil, body, contentType, err
	}
	return endpoint, payload, nil, "application/json", nil
}

func (job agentMediaJob) audioRequest(ctx context.Context, prompt string, metadata map[string]any, references []agentMediaReference) (map[string]any, error) {
	config := job.config
	modelName := agentMediaString(config["model"])
	name := strings.ToLower(modelName)
	if IsSeedAudioModel(modelName) {
		seed := agentSeedAudioConfig(config)
		audioConfig := map[string]any{"format": seed["format"], "speech_rate": seed["speechRate"], "loudness_rate": seed["loudnessRate"], "pitch_rate": seed["pitchRate"], "enable_subtitle": seed["enableSubtitle"]}
		if agentMediaNumber(seed["sampleRate"], 0) != 0 {
			audioConfig["sample_rate"] = seed["sampleRate"]
		}
		payload := map[string]any{"model": modelName, "text_prompt": BuildSeedAudioPrompt(prompt, agentMediaString(config["audioInstructions"])), "audio_config": audioConfig, "watermark": map[string]any{"aigc_watermark": seed["aigcWatermark"], "aigc_metadata": map[string]any{"enable": seed["metadataWatermark"]}}}
		if len([]rune(payload["text_prompt"].(string))) > 3000 {
			return nil, errors.New("Seed-Audio 提示词与声音说明合计不能超过 3000 个字符")
		}
		mode := agentMediaString(seed["referenceMode"])
		if mode == "voice" {
			payload["references"] = []any{map[string]any{"speaker": seed["speaker"]}}
		} else if mode == "audio" || mode == "image" {
			items := make([]any, 0, len(references))
			for _, reference := range references {
				field := mode + "_url"
				value := reference.value
				if strings.HasPrefix(value, "data:") {
					_, encoded, ok := strings.Cut(value, ",")
					if !ok || !strings.Contains(strings.SplitN(value, ",", 2)[0], ";base64") {
						return nil, errors.New("Seed-Audio 参考素材 data URL 无效")
					}
					field, value = mode+"_data", encoded
				}
				items = append(items, map[string]any{field: value})
			}
			payload["references"] = items
		}
		return payload, nil
	}
	if IsGeminiChannel(job.channel) {
		for _, reference := range references {
			if reference.kind == "audio" {
				return nil, errors.New("Gemini TTS 不支持参考音频")
			}
		}
		return map[string]any{"model": modelName, "contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": prompt}}}}, "generationConfig": map[string]any{"responseModalities": []string{"AUDIO"}, "speechConfig": map[string]any{"voiceConfig": map[string]any{"prebuiltVoiceConfig": map[string]any{"voiceName": MediaFirstNonEmpty(agentMediaString(config["geminiTtsVoice"]), "Kore")}}}}}, nil
	}
	payload := map[string]any{"model": modelName, "input": prompt, "voice": MediaFirstNonEmpty(agentMediaString(config["audioVoice"]), "alloy"), "response_format": MediaFirstNonEmpty(agentMediaString(config["audioFormat"]), "mp3"), "speed": agentMediaNumber(config["audioSpeed"], 1)}
	if instructions := agentMediaString(config["audioInstructions"]); instructions != "" {
		payload["instructions"] = instructions
	}
	if name == "glm-tts" {
		if len([]rune(prompt)) > 1024 {
			return nil, errors.New("GLM-TTS 文本不能超过 1024 个字符")
		}
		payload["voice"] = MediaFirstNonEmpty(agentMediaString(config["glmTtsVoice"]), "tongtong")
		payload["response_format"] = MediaFirstNonEmpty(agentMediaString(config["glmTtsFormat"]), "wav")
		payload["speed"] = agentMediaNumber(config["glmTtsSpeed"], 1)
	}
	if strings.HasPrefix(name, "grok-voice-") {
		delete(payload, "voice")
		delete(payload, "response_format")
		payload["voice_id"] = MediaFirstNonEmpty(agentMediaString(config["grokTtsVoice"]), "eve")
		payload["language"] = MediaFirstNonEmpty(agentMediaString(config["grokTtsLanguage"]), "auto")
		payload["output_format"] = map[string]any{"codec": MediaFirstNonEmpty(agentMediaString(config["grokTtsFormat"]), "mp3")}
		payload["speed"] = agentMediaNumber(config["grokTtsSpeed"], 1)
	}
	if IsMiMoTTSModelName(modelName) {
		payload["response_format"] = MediaFirstNonEmpty(agentMediaString(config["mimoTtsFormat"]), "wav")
		if strings.Contains(name, "voicedesign") {
			delete(payload, "voice")
			payload["mimo_voice_design_prompt"] = agentMediaString(config["mimoVoiceDesignPrompt"])
		} else if strings.Contains(name, "voiceclone") {
			delete(payload, "voice")
			preferred := agentMediaString(metadata["mimoVoiceCloneAudioNodeId"])
			var referenceValue string
			for _, reference := range references {
				if reference.kind == "audio" && (preferred == "" || reference.id == preferred) {
					referenceValue = reference.value
					break
				}
			}
			if referenceValue == "" {
				return nil, errors.New("MiMo VoiceClone 需要参考音频")
			}
			dataURL, err := agentMediaDataURL(ctx, referenceValue)
			if err != nil {
				return nil, err
			}
			if len(dataURL) > 10<<20 {
				return nil, errors.New("参考音频 Base64 编码后不能超过 10MB")
			}
			if !strings.HasPrefix(dataURL, "data:audio/") {
				return nil, errors.New("参考音频仅支持 MP3 或 WAV")
			}
			payload["mimo_voice_clone_audio"] = dataURL
		} else {
			payload["voice"] = MediaFirstNonEmpty(agentMediaString(config["mimoTtsVoice"]), "冰糖")
		}
	}
	return payload, nil
}

type agentMediaFormFile struct {
	field    string
	data     []byte
	mimeType string
}

func agentMediaMultipart(fields map[string]any, files []agentMediaFormFile) ([]byte, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if value == nil {
			continue
		}
		text := agentMediaString(value)
		switch value.(type) {
		case []any, []string, []map[string]any, map[string]any:
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, "", err
			}
			text = string(encoded)
		}
		if err := writer.WriteField(key, text); err != nil {
			return nil, "", err
		}
	}
	for index, file := range files {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, file.field, fmt.Sprintf("reference-%d%s", index, extensionForContentType(file.mimeType))))
		header.Set("Content-Type", file.mimeType)
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err = part.Write(file.data); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), writer.FormDataContentType(), nil
}

func agentMediaBool(value any) bool { return strings.EqualFold(agentMediaString(value), "true") }
func mapOrValue(values map[string]string, value string) string {
	if mapped, ok := values[value]; ok {
		return mapped
	}
	return value
}
func agentMediaImageSize(quality, value string) string {
	if value == "auto" || value == "" {
		return ""
	}
	if w, h := agentMediaDimensions(value); w > 0 && h > 0 {
		return value
	}
	var w, h float64
	if _, err := fmt.Sscanf(value, "%f:%f", &w, &h); err != nil || w <= 0 || h <= 0 {
		return ""
	}
	pixels := map[string]float64{"low": 1024, "standard": 1024, "medium": 2048, "hd": 2048, "high": 2880}[quality]
	if pixels == 0 {
		pixels = 1024
	}
	divisor := agentMediaGCD(int(w), int(h))
	if divisor == 0 {
		return ""
	}
	w /= float64(divisor)
	h /= float64(divisor)
	unit := math.Round(math.Sqrt(pixels*pixels/(w*h))/16) * 16
	return fmt.Sprintf("%dx%d", int(w*unit), int(h*unit))
}
func agentMediaGCD(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
func agentMediaRatio(value string) string {
	if value == "" || value == "auto" || value == "adaptive" {
		return "adaptive"
	}
	if strings.Contains(value, ":") {
		return value
	}
	w, h := agentMediaDimensions(value)
	if w <= 0 || h <= 0 {
		return "adaptive"
	}
	ratio := float64(w) / float64(h)
	best := "16:9"
	difference := math.MaxFloat64
	for _, entry := range []struct {
		name  string
		ratio float64
	}{{"16:9", 16.0 / 9}, {"4:3", 4.0 / 3}, {"1:1", 1}, {"3:4", 3.0 / 4}, {"9:16", 9.0 / 16}, {"21:9", 21.0 / 9}} {
		if delta := math.Abs(entry.ratio - ratio); delta < difference {
			difference = delta
			best = entry.name
		}
	}
	return best
}
func agentMediaResolution(value string) string {
	return mediaNormalizeAPIMartVideoResolution(value, mediaApimartInputConfig{})
}

func (job agentMediaJob) videoRequest(ctx context.Context, prompt string, metadata map[string]any, references []agentMediaReference) (map[string]any, []byte, string, error) {
	config := job.config
	modelName := agentMediaString(config["model"])
	upstreamModel := job.channel.UpstreamModel(modelName)
	name := strings.ToLower(upstreamModel)
	images, videos, audios := []string{}, []string{}, []string{}
	firstFrame, lastFrame := "", ""
	for _, reference := range references {
		if reference.kind == "image" && reference.id == agentMediaString(metadata["firstFrameNodeId"]) {
			firstFrame = reference.value
			continue
		}
		if reference.kind == "image" && reference.id == agentMediaString(metadata["lastFrameNodeId"]) {
			lastFrame = reference.value
			continue
		}
		switch reference.kind {
		case "image":
			images = append(images, reference.value)
		case "video":
			videos = append(videos, reference.value)
		case "audio":
			audios = append(audios, reference.value)
		}
	}
	seconds := agentMediaInt(config["videoSeconds"])
	if seconds == 0 {
		seconds = 6
	}
	size := agentMediaString(config["size"])
	ratio := agentMediaRatio(size)
	resolution := agentMediaResolution(agentMediaString(config["vquality"]))
	if resolution == "" {
		resolution = "720p"
	}
	if IsGeminiChannel(job.channel) {
		if len(videos) > 0 || len(audios) > 0 {
			return nil, nil, "", errors.New("Gemini Veo 不支持参考视频或音频")
		}
		if lastFrame != "" && firstFrame == "" {
			return nil, nil, "", errors.New("请先添加首帧图片")
		}
		if (firstFrame != "" || lastFrame != "") && len(images) > 0 {
			return nil, nil, "", errors.New("首尾帧模式不能与普通参考图同时使用")
		}
		if len(images) > 3 {
			return nil, nil, "", errors.New("Veo 3.1 参考图最多 3 张")
		}
		if (lastFrame != "" || len(images) > 0) && !strings.Contains(name, "3.1") && !strings.Contains(name, "3-1") {
			return nil, nil, "", errors.New("当前 Veo 模型不支持尾帧或普通参考图")
		}
		instance := map[string]any{"prompt": prompt}
		if firstFrame != "" {
			inline, err := agentMediaInlineData(ctx, firstFrame)
			if err != nil {
				return nil, nil, "", err
			}
			instance["image"] = inline
		}
		if lastFrame != "" {
			inline, err := agentMediaInlineData(ctx, lastFrame)
			if err != nil {
				return nil, nil, "", err
			}
			instance["lastFrame"] = inline
		}
		if len(images) > 0 {
			items := []any{}
			for _, image := range images {
				inline, err := agentMediaInlineData(ctx, image)
				if err != nil {
					return nil, nil, "", err
				}
				items = append(items, map[string]any{"image": inline, "referenceType": "asset"})
			}
			instance["referenceImages"] = items
		}
		if resolution != "720p" || firstFrame != "" || len(images) > 0 {
			seconds = 8
		}
		parameters := map[string]any{"durationSeconds": seconds, "resolution": resolution}
		if ratio != "adaptive" {
			parameters["aspectRatio"] = ratio
		}
		return map[string]any{"model": modelName, "instances": []any{instance}, "parameters": parameters}, nil, "application/json", nil
	}
	if MediaIsAPIMartChannel(job.channel, modelName) {
		payload := map[string]any{"model": modelName, "prompt": prompt, "seconds": seconds, "size": size, "resolution_name": resolution, "video_generate_audio": agentMediaBool(config["videoGenerateAudio"])}
		if len(images) > 0 {
			payload["input_reference[]"] = images
		}
		if firstFrame != "" {
			payload["first_frame_url"] = firstFrame
		}
		if lastFrame != "" {
			payload["last_frame_url"] = lastFrame
		}
		if len(videos) > 0 {
			payload["video_reference[]"] = videos
		}
		if len(audios) > 0 {
			payload["audio_reference[]"] = audios
		}
		if strings.Contains(name, "kling") {
			payload["mode"] = MediaFirstNonEmpty(agentMediaString(config["videoMode"]), "std")
			payload["duration"] = seconds
			payload["aspect_ratio"] = ratio
			if negative := agentMediaString(config["videoNegativePrompt"]); negative != "" {
				payload["negative_prompt"] = negative
			}
			if strings.Contains(name, "motion-control") {
				payload["character_orientation"] = MediaFirstNonEmpty(agentMediaString(config["videoCharacterOrientation"]), "video")
			}
			if agentMediaBool(config["videoMultiShot"]) {
				payload["multi_shot"] = true
				payload["shot_type"] = MediaFirstNonEmpty(agentMediaString(config["videoShotType"]), "intelligence")
				payload["multi_prompt"] = config["videoMultiPrompt"]
			}
			if elements := agentMediaArray(config["videoElementList"]); len(elements) > 0 {
				items := []any{}
				for _, item := range elements {
					element, _ := item.(map[string]any)
					urls := []string{}
					for _, referenceValue := range agentMediaArray(element["references"]) {
						reference, _ := referenceValue.(map[string]any)
						value, err := job.referenceValue(ctx, map[string]any{"content": MediaFirstNonEmpty(agentMediaString(reference["dataUrl"]), agentMediaString(reference["url"])), "storageKey": reference["storageKey"]})
						if err != nil {
							return nil, nil, "", err
						}
						if value != "" {
							urls = append(urls, value)
						}
					}
					if len(urls) > 0 {
						items = append(items, map[string]any{"name": element["name"], "description": element["description"], "element_input_urls": urls})
					}
				}
				payload["element_list"] = items
			}
		}
		return payload, nil, "application/json", nil
	}
	if IsMiniMaxH3ModelName(modelName) {
		hasFrames := firstFrame != "" || lastFrame != ""
		hasReferences := len(images)+len(videos)+len(audios) > 0
		if hasFrames && hasReferences {
			return nil, nil, "", errors.New("MiniMax-H3 首尾帧不能与参考图片、视频或音频同时使用")
		}
		if len(audios) > 0 && len(images)+len(videos) == 0 {
			return nil, nil, "", errors.New("MiniMax-H3 参考音频需要同时提供参考图片或视频")
		}
		content := []any{map[string]any{"type": "text", "text": prompt}}
		if firstFrame != "" {
			content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": firstFrame}, "role": "first_frame"})
		}
		if lastFrame != "" {
			content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": lastFrame}, "role": "last_frame"})
		}
		for _, image := range images {
			content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": image}, "role": "reference_image"})
		}
		for _, video := range videos {
			content = append(content, map[string]any{"type": "video_url", "video_url": map[string]any{"url": video}, "role": "reference_video"})
		}
		for _, audio := range audios {
			content = append(content, map[string]any{"type": "audio_url", "audio_url": map[string]any{"url": audio}, "role": "reference_audio"})
		}
		miniResolution := "768P"
		if resolution == "1080p" || resolution == "2k" || resolution == "4k" {
			miniResolution = "2K"
		}
		if hasFrames {
			ratio = "adaptive"
		} else if !hasReferences && ratio == "adaptive" {
			ratio = "16:9"
		}
		return map[string]any{"model": modelName, "prompt": prompt, "content": content, "resolution": miniResolution, "duration": max(4, min(15, seconds)), "ratio": ratio}, nil, "application/json", nil
	}
	if strings.Contains(name, "grok-imagine-video") {
		if len(prompt) > 4096 {
			return nil, nil, "", errors.New("Grok 视频提示词超过 4096 UTF-8 字节，请将创作拆成多个镜头后提交")
		}
		if firstFrame != "" && len(images) > 0 {
			return nil, nil, "", errors.New("Grok 视频首帧不能和普通参考图同时使用")
		}
		if ratio == "adaptive" {
			ratio = "16:9"
		}
		payload := map[string]any{"model": modelName, "prompt": prompt, "seconds": fmt.Sprint(min(15, seconds)), "resolution": resolution, "aspect_ratio": ratio}
		if len(images) > 0 {
			payload["reference_images"] = images[:min(7, len(images))]
		}
		if firstFrame != "" {
			payload["input_reference"] = firstFrame
		}
		return payload, nil, "application/json", nil
	}
	if IsWan3VideoModelName(upstreamModel) {
		media := []any{}
		if firstFrame != "" {
			media = append(media, map[string]any{"type": "first_frame", "url": firstFrame})
		}
		if lastFrame != "" {
			media = append(media, map[string]any{"type": "last_frame", "url": lastFrame})
		}
		for _, image := range images {
			media = append(media, map[string]any{"type": "reference_image", "url": image})
		}
		for _, video := range videos {
			media = append(media, map[string]any{"type": "reference_video", "url": video})
		}
		for _, audio := range audios {
			media = append(media, map[string]any{"type": "reference_audio", "url": audio})
		}
		if ratio == "adaptive" {
			ratio = "16:9"
		}
		metadata := map[string]any{"parameters": map[string]any{"resolution": strings.ToUpper(resolution),
			"ratio": ratio, "audio": agentMediaBool(config["videoGenerateAudio"])}}
		if len(media) > 0 {
			metadata["input"] = map[string]any{"media": media}
		}
		return map[string]any{"model": modelName, "prompt": prompt, "seconds": seconds, "metadata": metadata}, nil, "application/json", nil
	}
	if MediaIsSeedanceVideoModelName(upstreamModel) {
		if len(audios) > 0 {
			return nil, nil, "", errors.New("Seedance API 当前契约不支持参考音频")
		}
		payload := map[string]any{"model": modelName, "prompt": prompt, "seconds": seconds, "size": resolution,
			"ratio": ratio, "generate_audio": agentMediaBool(config["videoGenerateAudio"])}
		if firstFrame != "" {
			payload["input_reference"] = firstFrame
		} else if len(images) == 1 && len(videos) == 0 {
			payload["input_reference"] = images[0]
		}
		if len(images) > 1 || len(images) > 0 && (firstFrame != "" || len(videos) > 0) {
			payload["images"] = images
		}
		if len(videos) > 0 {
			payload["input_video"] = videos[0]
		}
		content := []any{}
		if lastFrame != "" {
			content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": lastFrame}, "role": "last_frame"})
		}
		if len(videos) > 1 {
			for _, video := range videos[1:] {
				content = append(content, map[string]any{"type": "video_url", "video_url": map[string]any{"url": video}})
			}
		}
		if len(content) > 0 {
			payload["content"] = content
		}
		return payload, nil, "application/json", nil
	}
	if strings.EqualFold(modelName, "cogvideox-3") {
		if len(videos)+len(audios) > 0 {
			return nil, nil, "", errors.New("CogVideoX-3 不支持参考视频或参考音频")
		}
		frames := []string{}
		if firstFrame != "" {
			frames = append(frames, firstFrame)
		}
		if lastFrame != "" {
			frames = append(frames, lastFrame)
		}
		if len(frames) > 0 {
			images = frames
		}
		quality := "quality"
		if resolution == "480p" {
			quality = "speed"
		}
		if w, h := agentMediaDimensions(size); w <= 0 || h <= 0 {
			size = "1280x720"
			if resolution == "1080p" {
				size = "1920x1080"
			}
			if ratio == "9:16" || ratio == "3:4" {
				size = "720x1280"
				if resolution == "1080p" {
					size = "1080x1920"
				}
			}
			if ratio == "1:1" {
				size = "1024x1024"
			}
			if resolution == "4k" {
				size = "3840x2160"
			}
			if resolution == "2k" {
				size = "2048x1080"
			}
		}
		payload := map[string]any{"model": modelName, "prompt": prompt, "quality": quality, "size": size, "duration": seconds, "with_audio": agentMediaBool(config["videoGenerateAudio"])}
		if len(images) == 1 {
			payload["image_url"] = images[0]
		} else if len(images) > 1 {
			payload["image_url"] = images[:min(2, len(images))]
		}
		return payload, nil, "application/json", nil
	}
	if MediaIsAgnesVideoModel(modelName) {
		if strings.Contains(name, "2.5") || strings.Contains(name, "2-5") {
			hasFrames := firstFrame != "" || lastFrame != ""
			hasReferences := len(images)+len(videos)+len(audios) > 0
			if hasFrames && hasReferences {
				return nil, nil, "", errors.New("Agnes Video 2.5 首尾帧不能与普通参考素材同时使用")
			}
			mode := "text"
			if hasFrames {
				mode = "keyframe"
			} else if hasReferences {
				mode = "reference"
			}
			if ratio == "adaptive" {
				ratio = "16:9"
			}
			payload := map[string]any{"model": modelName, "prompt": prompt, "mode": mode, "seconds": fmt.Sprint(max(4, min(12, seconds))), "size": "720P", "aspect_ratio": ratio}
			if firstFrame != "" {
				payload["first_frame"] = firstFrame
			}
			if lastFrame != "" {
				payload["last_frame"] = lastFrame
			}
			if len(images) > 0 {
				payload["images"] = images
			}
			if len(audios) > 0 {
				payload["audios"] = audios
			}
			if len(videos) > 0 {
				items := []any{}
				for _, video := range videos {
					items = append(items, map[string]any{"url": video})
				}
				payload["videos"] = items
			}
			return payload, nil, "application/json", nil
		}
		frameRate := 24
		if seconds >= 10 {
			frameRate = 16
		}
		payload := map[string]any{"model": modelName, "prompt": prompt, "frame_rate": frameRate, "num_frames": seconds*frameRate + 1}
		if w, h := agentMediaDimensions(size); w > 0 && h > 0 {
			payload["width"] = w
			payload["height"] = h
		}
		if len(images) == 1 {
			payload["image"] = images[0]
		} else if len(images) > 1 {
			payload["extra_body"] = map[string]any{"image": images[:min(7, len(images))], "mode": "keyframes"}
		}
		return payload, nil, "application/json", nil
	}
	if size != "auto" {
		if width, height := agentMediaDimensions(size); width <= 0 || height <= 0 {
			size = "1280x720"
			if ratio == "9:16" || ratio == "2:3" || ratio == "3:4" {
				size = "720x1280"
			}
		}
	}
	fields := map[string]any{"model": modelName, "prompt": prompt, "seconds": seconds, "resolution_name": resolution, "preset": "normal"}
	if size != "auto" && size != "" {
		fields["size"] = size
	}
	if agentMediaBool(config["videoGenerateAudio"]) {
		fields["video_generate_audio"] = true
	}
	files := []agentMediaFormFile{}
	for _, reference := range references {
		field := "input_reference[]"
		if reference.id == agentMediaString(metadata["firstFrameNodeId"]) {
			field = "first_frame_url"
		} else if reference.id == agentMediaString(metadata["lastFrameNodeId"]) {
			field = "last_frame_url"
		} else if reference.kind == "video" {
			field = "video_reference[]"
		} else if reference.kind == "audio" {
			field = "audio_reference[]"
		}
		data, mimeType, err := agentMediaReferenceData(ctx, reference.value)
		if err != nil {
			return nil, nil, "", err
		}
		files = append(files, agentMediaFormFile{field: field, data: data, mimeType: mimeType})
	}
	body, contentType, err := agentMediaMultipart(fields, files)
	return nil, body, contentType, err
}

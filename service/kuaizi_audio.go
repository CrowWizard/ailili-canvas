package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
)

const (
	ModelChannelProtocolKuaizi = "kuaizi"
	kuaiziAudioCreatePath      = "/ai-open-platform-api/v1/seed_audio/task/create"
	kuaiziAudioStatusPath      = "/ai-open-platform-api/v1/seed_audio/task/status"
	kuaiziAudioTextMaxRunes    = 4096
	kuaiziAudioMaxReferences   = 10
	kuaiziStatusMaxFailures    = 10
)

var kuaiziAudioMarker = regexp.MustCompile(`@音频(\d+)`)

type kuaiziAudioTask struct {
	Status   string  `json:"status"`
	AudioURL string  `json:"audio_url"`
	Duration float64 `json:"duration"`
	Error    string  `json:"error"`
}

// IsKuaiziChannel 判断渠道是否使用筷子科技的 Seed-Audio 异步任务协议。
func IsKuaiziChannel(channel model.ModelChannel) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolKuaizi)
}

// prepareKuaiziAudioRequest 把站内 Seed-Audio 原生请求转成筷子渠道的 text / references / options。
func prepareKuaiziAudioRequest(ctx context.Context, body []byte) ([]byte, seedAudioConfig, error) {
	var request seedAudioRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, request.AudioConfig, errors.New("Seed-Audio 请求格式无效")
	}
	config := request.AudioConfig
	if config.Format == "" {
		config.Format = "mp3"
	}
	if !IsSeedAudioModel(request.Model) {
		return nil, config, errors.New("筷子渠道当前仅支持 seed-audio-1.0")
	}
	// 声音与演绎说明会被筷子当成朗读正文，只保留脚本部分。
	script, _, _ := strings.Cut(request.TextPrompt, "\n\n声音与演绎说明：\n")
	// 必须写 ${1}：$1 后面紧跟中文时，Go 会把中文当成分组名的一部分。
	script = kuaiziAudioMarker.ReplaceAllString(script, "参考录音${1}")
	if strings.TrimSpace(script) == "" || !utf8.ValidString(script) || utf8.RuneCountInString(script) > kuaiziAudioTextMaxRunes {
		return nil, config, errors.New("筷子渠道脚本须为 1–4096 个字符")
	}
	options, err := kuaiziAudioOptions(config)
	if err != nil {
		return nil, config, err
	}
	references, err := kuaiziAudioReferences(ctx, request.References)
	if err != nil {
		return nil, config, err
	}
	encoded, err := json.Marshal(map[string]any{"text": script, "references": references, "options": options})
	return encoded, config, err
}

func kuaiziAudioOptions(config seedAudioConfig) (map[string]any, error) {
	switch config.Format {
	case "wav", "mp3", "pcm", "ogg_opus":
	default:
		return nil, errors.New("筷子渠道格式仅支持 MP3、WAV、PCM、OGG Opus")
	}
	if config.SpeechRate < -50 || config.SpeechRate > 100 || config.LoudnessRate < -50 || config.LoudnessRate > 100 ||
		config.PitchRate < -12 || config.PitchRate > 12 ||
		config.SampleRate != 0 && (config.SampleRate < 8000 || config.SampleRate > 48000) {
		return nil, errors.New("筷子渠道采样率、语速、音量或音调超出范围")
	}
	// 站内百分比与倍率线性对应：-50 → 0.5 倍，0 → 1 倍，100 → 2 倍。
	options := map[string]any{"format": config.Format, "speed": 1 + float64(config.SpeechRate)/100,
		"volume": 1 + float64(config.LoudnessRate)/100, "pitch": config.PitchRate}
	if config.Format == "pcm" {
		// 与火山渠道一致：先生成可解码的 WAV，再由 finishSeedAudioData 派生 PCM 下载文件。
		options["format"] = "wav"
	}
	if config.SampleRate != 0 {
		options["sample_rate"] = config.SampleRate
	}
	return options, nil
}

func kuaiziAudioReferences(ctx context.Context, items []seedAudioReference) ([]map[string]string, error) {
	if len(items) == 0 || len(items) > kuaiziAudioMaxReferences {
		return nil, errors.New("筷子渠道须提供 1–10 条参考音频")
	}
	references := make([]map[string]string, 0, len(items))
	for index, item := range items {
		value := MediaFirstNonEmpty(item.AudioURL, item.AudioData)
		if value == "" || item.Speaker != "" || item.ImageURL != "" || item.ImageData != "" {
			return nil, fmt.Errorf("筷子渠道第 %d 项参考必须是音频", index+1)
		}
		address, err := kuaiziAudioReferenceURL(ctx, value)
		if err != nil {
			return nil, fmt.Errorf("第 %d 条参考音频：%w", index+1, err)
		}
		references = append(references, map[string]string{"audio_url": address})
	}
	return references, nil
}

// kuaiziAudioReferenceURL 返回供应商可下载的地址：站内素材签发上游 ticket，data URL 先转存再签发。
func kuaiziAudioReferenceURL(ctx context.Context, value string) (string, error) {
	id := strings.TrimPrefix(value, "server:")
	if id == value {
		var own bool
		var err error
		if id, own, err = storageMediaObjectID(value); err != nil {
			return "", err
		}
		if !own {
			id = ""
		}
	}
	if id == "" {
		if strings.HasPrefix(value, "https://") {
			return value, nil
		}
		if strings.HasPrefix(value, "http://") {
			return "", errors.New("参考音频地址须为站内素材或 https 地址")
		}
		var err error
		if id, err = kuaiziUploadReference(ctx, value); err != nil {
			return "", err
		}
	}
	access, err := IssueStorageObjectAccess(ctx, id, MediaPurposeUpstream)
	return access.URL, err
}

func kuaiziUploadReference(ctx context.Context, value string) (string, error) {
	data, _, err := seedAudioReferenceBytes(ctx, value)
	if err != nil {
		return "", err
	}
	mimeType := http.DetectContentType(data)
	switch mimeType {
	case "audio/wave":
		mimeType = "audio/wav"
	case "application/ogg":
		mimeType = "audio/ogg"
	}
	if !strings.HasPrefix(mimeType, "audio/") {
		return "", errors.New("文件内容未识别为 MP3、WAV 或 OGG 音频")
	}
	uploaded, err := UploadStorageObject(ctx, "reference"+extensionForContentType(mimeType), mimeType, data)
	return uploaded.ID, err
}

// runKuaiziAudio 创建筷子任务、轮询到终态，并复用 Seed-Audio 的结果校验与转存。
func runKuaiziAudio(ctx context.Context, channel model.ModelChannel, body []byte, config seedAudioConfig,
	result *CanvasAudioResult, summary *string) ([]byte, string, error) {
	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := kuaiziAudioPost(ctx, channel, kuaiziAudioCreatePath, body, &created, summary); err != nil {
		return nil, "", err
	}
	if created.TaskID == "" {
		return nil, "", errors.New("筷子渠道没有返回任务 ID；提交结果可能未知，请勿重复提交")
	}
	task, err := pollKuaiziAudioTask(ctx, channel, created.TaskID, summary)
	if err != nil {
		return nil, "", err
	}
	data, err := downloadKuaiziAudio(ctx, task.AudioURL)
	if err != nil {
		return nil, "", err
	}
	return finishSeedAudioData(ctx, data, task.Duration, task.Duration, nil, config, result)
}

func pollKuaiziAudioTask(ctx context.Context, channel model.ModelChannel, taskID string, summary *string) (kuaiziAudioTask, error) {
	query, _ := json.Marshal(map[string]string{"task_id": taskID})
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	failures := 0
	for {
		select {
		case <-ctx.Done():
			return kuaiziAudioTask{}, errors.New("音频任务查询超时，提交结果可能未知，请勿重复提交")
		case <-ticker.C:
		}
		var task kuaiziAudioTask
		if err := kuaiziAudioPost(ctx, channel, kuaiziAudioStatusPath, query, &task, summary); err != nil {
			// 查询接口报错不代表任务失败，只在连续失败时放弃，并且不按失败退款。
			if failures++; failures >= kuaiziStatusMaxFailures {
				return kuaiziAudioTask{}, errors.New("音频任务状态查询连续失败；提交结果可能未知，请勿重复提交")
			}
			continue
		}
		failures = 0
		switch task.Status {
		case "succeeded":
			if task.AudioURL == "" {
				return kuaiziAudioTask{}, errors.New("筷子渠道没有返回音频地址，勿重复生成")
			}
			return task, nil
		case "failed":
			return kuaiziAudioTask{}, &seedAudioRejection{message: MediaFirstNonEmpty(redactMediaError(task.Error, channel.APIKey), "音频生成失败")}
		}
	}
}

func downloadKuaiziAudio(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("供应商音频地址无效，勿重复生成")
	}
	response, err := SafeProxyHTTPClient().Do(request)
	if err != nil {
		return nil, errors.New("供应商音频读取失败，勿重复生成")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, errors.New("供应商音频读取失败，勿重复生成")
	}
	return seedAudioReadLimit(response.Body, 80<<20)
}

// kuaiziAudioPost 调用筷子网关并解包 {code, message, data}。
// 明确的业务拒绝返回 seedAudioRejection（可退款），结果未知的情况返回普通错误（保留扣费）。
func kuaiziAudioPost(ctx context.Context, channel model.ModelChannel, path string, body []byte, data any, summary *string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, normalizeModelChannelBaseURL(channel.BaseURL)+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("媒体请求地址无效")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("ApiKey", channel.APIKey)
	response, err := MediaHTTPClientForChannel(channel).Do(request)
	if err != nil {
		return errors.New("筷子渠道请求失败；提交结果可能未知，请查询任务，勿重复提交")
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return errors.New("筷子渠道响应读取失败；提交结果可能未知")
	}
	*summary = mediaErrorLogSummary(string(payload), response.Header.Get("Content-Type"), channel.APIKey)
	var envelope struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	parsed := json.Unmarshal(payload, &envelope) == nil
	unknown := response.StatusCode >= http.StatusInternalServerError || response.StatusCode == http.StatusRequestTimeout
	if unknown || !parsed && response.StatusCode < http.StatusBadRequest {
		return fmt.Errorf("筷子渠道返回异常（HTTP %d）；提交结果可能未知，请勿重复提交", response.StatusCode)
	}
	if response.StatusCode >= http.StatusBadRequest || envelope.Code != 0 {
		return &seedAudioRejection{message: kuaiziAudioErrorMessage(envelope.Code, envelope.Message, channel.APIKey)}
	}
	if err := json.Unmarshal(envelope.Data, data); err != nil {
		return errors.New("筷子渠道响应缺少 data")
	}
	return nil
}

func kuaiziAudioErrorMessage(code int, message, apiKey string) string {
	if code == 40001 {
		return "筷子渠道账户余额不足，请联系管理员充值"
	}
	return redactMediaError(MediaFirstNonEmpty(message, "筷子渠道拒绝了请求"), apiKey)
}

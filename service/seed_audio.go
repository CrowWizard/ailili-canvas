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
	"mime"
	"net/http"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
)

const ModelChannelProtocolVolcengineSpeech = "volcengine-speech"
const seedAudioReferenceMaxBytes = 10 * 1024 * 1024

type CanvasAudioResult struct {
	URL, StorageKey, MimeType                         string
	Bytes, DurationMs, OriginalDurationMs             int64
	SubtitleStorageKey, SubtitleURL                   string
	DownloadStorageKey, DownloadURL, DownloadMimeType string
}

type seedAudioReference struct {
	Speaker   string `json:"speaker,omitempty"`
	AudioURL  string `json:"audio_url,omitempty"`
	AudioData string `json:"audio_data,omitempty"`
	ImageURL  string `json:"image_url,omitempty"`
	ImageData string `json:"image_data,omitempty"`
}

type seedAudioConfig struct {
	Format         string `json:"format"`
	SampleRate     int    `json:"sample_rate,omitempty"`
	SpeechRate     int    `json:"speech_rate"`
	LoudnessRate   int    `json:"loudness_rate"`
	PitchRate      int    `json:"pitch_rate"`
	EnableSubtitle bool   `json:"enable_subtitle"`
}

type seedAudioRequest struct {
	Model       string               `json:"model"`
	TextPrompt  string               `json:"text_prompt"`
	References  []seedAudioReference `json:"references,omitempty"`
	AudioConfig seedAudioConfig      `json:"audio_config"`
	Watermark   struct {
		AIGCWatermark bool `json:"aigc_watermark"`
		Metadata      struct {
			Enable bool `json:"enable"`
		} `json:"aigc_metadata"`
	} `json:"watermark"`
}

func IsSeedAudioModel(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "seed-audio-1.0")
}
func IsVolcengineSpeechChannel(channel model.ModelChannel) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolVolcengineSpeech)
}
func BuildSeedAudioPrompt(prompt, instructions string) string {
	if instructions = strings.TrimSpace(instructions); instructions != "" {
		return prompt + "\n\n声音与演绎说明：\n" + instructions
	}
	return prompt
}

// The same native contract is used by canvas tasks, synchronous speech and Agent.
func prepareSeedAudioRequest(ctx context.Context, body []byte) ([]byte, seedAudioConfig, error) {
	var request seedAudioRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, request.AudioConfig, errors.New("Seed-Audio 请求格式无效")
	}
	config := request.AudioConfig
	if !IsSeedAudioModel(request.Model) {
		return nil, config, errors.New("火山语音渠道当前仅支持 seed-audio-1.0")
	}
	if strings.TrimSpace(request.TextPrompt) == "" || !utf8.ValidString(request.TextPrompt) || utf8.RuneCountInString(request.TextPrompt) > 3000 {
		return nil, config, errors.New("Seed-Audio 提示词须为 1–3000 个字符")
	}
	if config.Format == "" {
		config.Format = "mp3"
	}
	rates := []int{8000, 16000, 24000, 32000, 40000, 44100, 48000}
	switch config.Format {
	case "wav", "pcm":
	case "mp3":
		rates = []int{8000, 16000, 24000, 32000, 44100, 48000}
	case "ogg_opus":
		rates = []int{48000}
	default:
		return nil, config, errors.New("Seed-Audio 格式仅支持 MP3、WAV、PCM、OGG Opus")
	}
	validRate := config.SampleRate == 0
	for _, rate := range rates {
		validRate = validRate || config.SampleRate == rate
	}
	if !validRate || config.SpeechRate < -50 || config.SpeechRate > 100 || config.LoudnessRate < -50 || config.LoudnessRate > 100 || config.PitchRate < -12 || config.PitchRate > 12 {
		return nil, config, errors.New("Seed-Audio 采样率、语速、音量或音调超出范围")
	}
	if len(request.References) > 3 {
		return nil, config, errors.New("Seed-Audio 最多支持 3 条参考音频")
	}
	images, audios, speakers := 0, 0, 0
	for index := range request.References {
		ref := &request.References[index]
		count := 0
		for _, value := range []string{ref.Speaker, ref.AudioURL, ref.AudioData, ref.ImageURL, ref.ImageData} {
			if value != "" {
				count++
			}
		}
		if count != 1 {
			return nil, config, errors.New("每项 Seed-Audio 参考必须且只能指定一种资源")
		}
		if ref.Speaker != "" {
			speakers++
			continue
		}
		image := ref.ImageURL != "" || ref.ImageData != ""
		value := MediaFirstNonEmpty(ref.AudioURL, ref.AudioData, ref.ImageURL, ref.ImageData)
		data, mimeType, err := seedAudioReferenceBytes(ctx, value)
		if err != nil {
			return nil, config, err
		}
		if image {
			images++
			detected := http.DetectContentType(data)
			if detected != "image/jpeg" && detected != "image/png" && detected != "image/webp" {
				return nil, config, errors.New("Seed-Audio 图片仅支持 JPEG、PNG、WebP")
			}
			width, height := MediaImageSize(data)
			if width <= 0 || height <= 0 {
				return nil, config, errors.New("参考图片无法解码")
			}
			ref.ImageData, ref.ImageURL = base64.StdEncoding.EncodeToString(data), ""
		} else {
			audios++
			if err = validateSeedAudioReference(ctx, data, mimeType, index+1); err != nil {
				return nil, config, err
			}
			ref.AudioData, ref.AudioURL = base64.StdEncoding.EncodeToString(data), ""
		}
	}
	if images > 1 || images > 0 && audios+speakers > 0 {
		return nil, config, errors.New("Seed-Audio 图片参考限 1 张，不能与音色或音频混用")
	}
	if speakers > 1 || speakers > 0 && audios > 0 {
		return nil, config, errors.New("当前仅支持一个固定音色或 1–3 条参考音频，不支持混合音色引用")
	}
	// A seekable WAV carries the actual PCM format. Generate once, then derive
	// a raw PCM download and a playable WAV instead of guessing provider PCM.
	request.AudioConfig = config
	if config.Format == "pcm" {
		request.AudioConfig.Format = "wav"
	}
	encoded, err := json.Marshal(request)
	return encoded, config, err
}

type seedAudioReferenceError struct {
	Index, Bytes               int
	DeclaredMime, DetectedMime string
	Cause                      error
}

func (err *seedAudioReferenceError) Error() string {
	return fmt.Sprintf("第 %d 条参考音频：%s", err.Index, err.Cause.Error())
}

func (err *seedAudioReferenceError) Unwrap() error { return err.Cause }

func validateSeedAudioReference(ctx context.Context, data []byte, mimeType string, index int) error {
	declared, _, _ := mime.ParseMediaType(mimeType)
	detected := http.DetectContentType(data)
	diagnostic := &seedAudioReferenceError{
		Index: index, Bytes: len(data), DeclaredMime: declared, DetectedMime: detected,
	}
	if strings.Contains(declared, "pcm") {
		diagnostic.Cause = errors.New("裸 PCM 参考缺少格式信息，请转换为 WAV 后使用")
		return diagnostic
	}
	if detected != "audio/mpeg" && detected != "audio/wave" && detected != "audio/wav" &&
		detected != "application/ogg" && detected != "audio/ogg" {
		diagnostic.Cause = errors.New("文件内容未识别为 MP3、WAV 或 OGG Opus，请检查实际文件格式；裸 PCM 请先转为 WAV")
		return diagnostic
	}
	_, _, duration, err := probeAgentMedia(ctx, data, false)
	if err != nil {
		diagnostic.Cause = err
		return diagnostic
	}
	if duration <= 0 || duration > 30 {
		diagnostic.Cause = errors.New("Seed-Audio 单条参考音频须在 30 秒以内")
		return diagnostic
	}
	if err = seedAudioDecode(ctx, data); err != nil {
		diagnostic.Cause = err
		return diagnostic
	}
	return nil
}

func seedAudioReferenceBytes(ctx context.Context, value string) ([]byte, string, error) {
	if strings.HasPrefix(value, "data:") {
		header, encoded, ok := strings.Cut(value, ",")
		if !ok || !strings.HasSuffix(header, ";base64") {
			return nil, "", errors.New("参考素材 data URL 无效")
		}
		data, err := seedAudioBase64(encoded, seedAudioReferenceMaxBytes)
		return data, strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64"), err
	}
	if !strings.HasPrefix(value, "server:") && !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") {
		data, err := seedAudioBase64(value, seedAudioReferenceMaxBytes)
		return data, "", err
	}
	id, own, err := storageMediaObjectID(value)
	if strings.HasPrefix(value, "server:") {
		id, own, err = strings.TrimPrefix(value, "server:"), true, nil
	}
	if err != nil {
		return nil, "", err
	}
	if own {
		object, err := ReadableStorageObject(ctx, id)
		if err != nil {
			return nil, "", err
		}
		if object.Bytes > seedAudioReferenceMaxBytes {
			return nil, "", errors.New("Seed-Audio 单条参考不能超过 10 MB")
		}
		stream, err := DownloadStorageObject(object.ID, "")
		if err != nil {
			return nil, "", err
		}
		defer stream.Stream.Close()
		data, err := seedAudioReadLimit(stream.Stream, seedAudioReferenceMaxBytes)
		return data, object.MimeType, err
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
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", errors.New("参考素材读取失败")
	}
	data, err := seedAudioReadLimit(response.Body, seedAudioReferenceMaxBytes)
	return data, response.Header.Get("Content-Type"), err
}

func seedAudioReadLimit(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("音频或参考文件超过大小限制")
	}
	return data, err
}
func seedAudioBase64(value string, limit int64) ([]byte, error) {
	if int64(base64.StdEncoding.DecodedLen(len(value))) > limit+2 {
		return nil, errors.New("音频或参考文件超过大小限制")
	}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, errors.New("音频 Base64 编码无效")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("音频或参考文件超过大小限制")
	}
	return data, nil
}
func seedAudioDecode(ctx context.Context, data []byte) error {
	decodeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	command := exec.CommandContext(decodeCtx, "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", "pipe:0", "-map", "0:a:0", "-f", "null", "-")
	command.Stdin = bytes.NewReader(data)
	if command.Run() != nil {
		return errors.New("音频无法完整解码，请检查文件及 FFmpeg 安装")
	}
	return nil
}

type seedAudioResponse struct {
	Code             *int            `json:"code"`
	Message          string          `json:"message"`
	Audio            string          `json:"audio"`
	URL              string          `json:"url"`
	Duration         float64         `json:"duration"`
	OriginalDuration float64         `json:"original_duration"`
	Subtitle         json.RawMessage `json:"subtitle"`
}

func finishSeedAudioResponse(ctx context.Context, payload []byte, config seedAudioConfig, result *CanvasAudioResult) ([]byte, string, error) {
	var response seedAudioResponse
	if json.Unmarshal(payload, &response) != nil {
		return nil, "", errors.New("Seed-Audio 响应不是有效 JSON")
	}
	if response.Code != nil && *response.Code != 0 {
		return nil, "", &seedAudioRejection{message: MediaFirstNonEmpty(response.Message, "Seed-Audio 生成失败")}
	}
	var data []byte
	var err error
	if response.Audio != "" {
		data, err = seedAudioBase64(response.Audio, 80<<20)
	} else if response.URL != "" {
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, response.URL, nil)
		if requestErr != nil {
			return nil, "", errors.New("供应商音频地址无效")
		}
		remote, remoteErr := SafeProxyHTTPClient().Do(request)
		if remoteErr != nil {
			return nil, "", errors.New("供应商音频读取失败，勿重复生成")
		}
		defer remote.Body.Close()
		if remote.StatusCode < 200 || remote.StatusCode >= 300 {
			return nil, "", errors.New("供应商音频读取失败，勿重复生成")
		}
		data, err = seedAudioReadLimit(remote.Body, 80<<20)
	}
	if err != nil {
		return nil, "", err
	}
	return finishSeedAudioData(ctx, data, response.Duration, response.OriginalDuration, response.Subtitle, config, result)
}

func finishSeedAudioData(ctx context.Context, data []byte, reportedDuration, originalDuration float64, subtitleData json.RawMessage, config seedAudioConfig, result *CanvasAudioResult) ([]byte, string, error) {
	var err error
	if len(data) == 0 {
		return nil, "", errors.New("Seed-Audio 没有返回可核实音频")
	}
	if err = seedAudioDecode(ctx, data); err != nil {
		return nil, "", err
	}
	_, _, duration, err := probeAgentMedia(ctx, data, false)
	if err != nil {
		return nil, "", err
	}
	if duration <= 0 || reportedDuration <= 0 || originalDuration <= 0 || !seedAudioFinite(reportedDuration) || !seedAudioFinite(originalDuration) {
		return nil, "", errors.New("Seed-Audio 返回的时长无效")
	}
	mimeType := http.DetectContentType(data)
	if mimeType == "audio/wave" {
		mimeType = "audio/wav"
	}
	if mimeType == "application/ogg" {
		mimeType = "audio/ogg"
	}
	if !strings.HasPrefix(mimeType, "audio/") {
		return nil, "", errors.New("Seed-Audio 返回无法识别的音频文件")
	}
	result.DurationMs = int64(math.Round(duration * 1000))
	result.OriginalDurationMs = int64(math.Round(originalDuration * 1000))
	if config.Format == "pcm" {
		encodeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		command := exec.CommandContext(encodeCtx, "ffmpeg", "-nostdin", "-v", "error", "-i", "pipe:0", "-map", "0:a:0", "-c:a", "pcm_s16le", "-f", "s16le", "pipe:1")
		command.Stdin = bytes.NewReader(data)
		raw, err := command.Output()
		if err != nil {
			return nil, "", errors.New("PCM 下载文件转换失败")
		}
		download, err := UploadStorageObject(ctx, "seed-audio.pcm", "application/octet-stream", raw)
		if err != nil {
			return nil, "", err
		}
		result.DownloadStorageKey, result.DownloadURL, result.DownloadMimeType = download.StorageKey, download.URL, "application/octet-stream"
	}
	ext := config.Format
	if ext == "pcm" {
		ext = "wav"
	}
	if ext == "ogg_opus" {
		ext = "ogg"
	}
	uploaded, err := UploadStorageObject(withGeneratedMediaDuration(ctx, result.DurationMs), "seed-audio."+ext, mimeType, data)
	if err != nil {
		return nil, "", err
	}
	result.URL, result.StorageKey, result.MimeType, result.Bytes = uploaded.URL, uploaded.StorageKey, uploaded.MimeType, uploaded.Bytes
	if config.EnableSubtitle && len(subtitleData) > 0 && string(subtitleData) != "null" {
		if !json.Valid(subtitleData) {
			return nil, "", errors.New("Seed-Audio 字幕数据无效")
		}
		subtitle, err := UploadStorageObject(ctx, "seed-audio-subtitle.json", "application/json", subtitleData)
		if err != nil {
			return nil, "", err
		}
		result.SubtitleStorageKey, result.SubtitleURL = subtitle.StorageKey, subtitle.URL
	}
	return data, mimeType, nil
}
func seedAudioFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= 240
}

type seedAudioRejection struct{ message string }

func (err *seedAudioRejection) Error() string {
	return fmt.Sprintf("Seed-Audio 拒绝生成：%s", err.message)
}

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/gabriel-vasile/mimetype"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

type videoMediaFacts struct {
	Transparent   bool
	Format        string
	Width, Height int
	Seconds, FPS  float64
}

type videoProbeOutput struct{ bytes.Buffer }

var videoMediaValidationSlots = make(chan struct{}, 2)

func (output *videoProbeOutput) Write(data []byte) (int, error) {
	if output.Len()+len(data) > 1<<20 {
		return 0, errors.New("视频探测输出过大")
	}
	return output.Buffer.Write(data)
}

func readVideoReference(ctx context.Context, ref videoReference, limit int64) ([]byte, error) {
	if limit <= 0 || limit > 100_000_000 {
		return nil, errors.New("视频素材大小限制无效")
	}
	if ref.Data != nil {
		return readVideoReferenceLimit(bytes.NewReader(ref.Data), limit)
	}
	if strings.HasPrefix(ref.Value, "data:") {
		return videoDataURL(ref.Value, limit)
	}
	id, own, err := storageMediaObjectID(ref.Value)
	if strings.HasPrefix(ref.Value, "server:") {
		id, own, err = strings.TrimPrefix(ref.Value, "server:"), true, nil
	}
	if err != nil {
		return nil, errors.New("视频素材地址无效")
	}
	if !own {
		return readRemoteVideoReference(ctx, ref.Value, limit)
	}
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return nil, errors.New("视频素材不可读取")
	}
	if object.Bytes > limit {
		return nil, errors.New("视频参考文件过大")
	}
	stream, err := downloadStorageObjectContext(ctx, object.ID, "")
	if err != nil {
		return nil, errors.New("视频素材读取失败")
	}
	defer stream.Stream.Close()
	return readVideoReferenceLimit(stream.Stream, limit)
}

func readRemoteVideoReference(ctx context.Context, value string, limit int64) ([]byte, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, errors.New("视频素材仅支持可鉴权存储、HTTP(S) 或 Base64 data URL")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, value, nil)
	if err != nil {
		return nil, errors.New("视频素材地址无效")
	}
	response, err := SafeProxyHTTPClient().Do(request)
	if err != nil {
		return nil, errors.New("视频素材读取失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 || response.ContentLength > limit {
		return nil, errors.New("视频素材读取失败或文件过大")
	}
	return readVideoReferenceLimit(response.Body, limit)
}

func readVideoReferenceLimit(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, errors.New("视频素材为空、读取失败或超过大小限制")
	}
	return data, nil
}

func videoReferenceFacts(ctx context.Context, data []byte) (videoMediaFacts, error) {
	if config, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		return videoMediaFacts{Format: format, Width: config.Width, Height: config.Height}, nil
	}
	kind := mimetype.Detect(data).String()
	file, err := os.CreateTemp("", "canvas-video-reference-*")
	if err != nil {
		return videoMediaFacts{}, errors.New("视频素材临时文件创建失败")
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return videoMediaFacts{}, errors.New("视频素材临时文件写入失败")
	}
	if file.Close() != nil {
		return videoMediaFacts{}, errors.New("视频素材临时文件保存失败")
	}
	probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// 仅接受自包含封装，禁止播放列表触发其他文件或网络读取。
	command := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe",
		"-format_whitelist", "mov,wav,mp3,ogg,flac,aac,matroska,webm,avi,aiff,asf,mpeg,mpegts", "-show_entries",
		"stream=codec_type,width,height,duration,avg_frame_rate:format=duration", "-of", "json", file.Name())
	var output videoProbeOutput
	command.Stdout, command.Stderr = &output, io.Discard
	if err := command.Run(); err != nil {
		return videoMediaFacts{}, errors.New("视频素材无法探测，请检查文件及 FFprobe 安装")
	}
	return parseVideoReferenceProbe(output.Bytes(), kind)
}

func parseVideoReferenceProbe(output []byte, mimeType string) (videoMediaFacts, error) {
	var result struct {
		Streams []struct {
			Kind     string `json:"codec_type"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Duration string `json:"duration"`
			FPS      string `json:"avg_frame_rate"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(output, &result) != nil {
		return videoMediaFacts{}, errors.New("视频素材探测结果无效")
	}
	format := map[string]string{"video/mp4": "mp4", "video/quicktime": "mov",
		"audio/wav": "wav", "audio/x-wav": "wav", "audio/mpeg": "mp3"}[mimeType]
	wantKind := "audio"
	if !strings.HasPrefix(mimeType, "audio/") {
		for _, stream := range result.Streams {
			if stream.Kind == "video" {
				wantKind = "video"
				break
			}
		}
	}
	for _, stream := range result.Streams {
		if stream.Kind != wantKind {
			continue
		}
		seconds, _ := strconv.ParseFloat(result.Format.Duration, 64)
		if parsed, err := strconv.ParseFloat(stream.Duration, 64); err == nil && parsed > 0 {
			seconds = max(seconds, parsed)
		}
		fps := 0.0
		if left, right, ok := strings.Cut(stream.FPS, "/"); ok {
			numerator, _ := strconv.ParseFloat(left, 64)
			denominator, _ := strconv.ParseFloat(right, 64)
			if denominator > 0 {
				fps = numerator / denominator
			}
		}
		if durationMilliseconds(seconds) == 0 {
			break
		}
		return videoMediaFacts{Format: format, Width: stream.Width, Height: stream.Height,
			Seconds: seconds, FPS: fps}, nil
	}
	return videoMediaFacts{}, errors.New("视频素材没有所需类型或有效时长")
}

func validateVideoMediaFacts(limit model.VideoInputLimit, facts videoMediaFacts, size int64) error {
	if math.IsNaN(facts.Seconds) || math.IsInf(facts.Seconds, 0) {
		return errors.New("视频素材时长无效")
	}
	if limit.MaxCount == 0 || size <= 0 || size > limit.MaxBytes {
		return errors.New("素材大小超出视频模型限制")
	}
	if facts.Seconds < limit.MinSeconds || limit.MaxSeconds > 0 && facts.Seconds > limit.MaxSeconds {
		return errors.New("素材时长超出视频模型限制")
	}
	return nil
}

func validateVideoRequestMedia(ctx context.Context, rule *model.VideoCapability, input CanvasMediaRequest) error {
	if rule == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if ctx.Err() != nil {
		return errors.New("视频素材校验繁忙或已取消")
	}
	spec, err := inspectVideoRequest(rule, input.Body, input.ContentType)
	if err != nil {
		return err
	}
	counts, totals := map[string]int{}, map[string]float64{}
	for index, ref := range spec.References {
		role, facts, err := inspectVideoReference(ctx, rule, ref)
		if err != nil {
			return fmt.Errorf("视频参考素材 %d：%w", index+1, err)
		}
		counts[role]++
		totals[role] += facts.Seconds
		if cap := rule.Inputs[role].MaxTotalSeconds; cap > 0 && totals[role] > cap {
			return errors.New("视频参考素材累计时长超出模型限制")
		}
	}
	if err := validateVideoReferenceCounts(rule, counts); err != nil {
		return err
	}
	if cap := rule.Combinations.MaxInputVideoAndOutputSeconds; cap > 0 && totals["reference_video"] > 0 {
		if spec.Seconds == 0 || spec.Seconds == -1 {
			return errors.New("含参考视频时请指定输出时长，以核对输入与输出总时长")
		}
		if totals["reference_video"]+spec.Seconds > cap {
			return errors.New("参考视频与输出视频总时长超出模型限制")
		}
	}
	return nil
}

func inspectVideoReference(ctx context.Context, rule *model.VideoCapability,
	ref videoReference) (string, videoMediaFacts, error) {
	role := ref.Role
	limit := rule.Inputs[role]
	if role == "input_reference" {
		limit.MaxBytes = max(rule.Inputs["first_frame"].MaxBytes, rule.Inputs["reference_video"].MaxBytes)
	}
	id, own, err := storageMediaObjectID(ref.Value)
	if strings.HasPrefix(ref.Value, "server:") {
		id, own, err = strings.TrimPrefix(ref.Value, "server:"), true, nil
	}
	if err != nil {
		return role, videoMediaFacts{}, errors.New("视频素材地址无效")
	}
	if own && ref.Data == nil {
		object, err := ReadableStorageObject(ctx, id)
		if err != nil {
			return role, videoMediaFacts{}, errors.New("视频素材不可读取")
		}
		if !object.Direct {
			if role == "input_reference" {
				role = resolvedVideoReferenceRole(object.MimeType)
			}
			facts := videoMediaFacts{}
			if role == "reference_video" || role == "reference_audio" {
				facts.Seconds, err = storedMediaDuration(ctx, object)
				if err != nil {
					return role, facts, err
				}
			}
			return role, facts, validateVideoMediaFacts(rule.Inputs[role], facts, object.Bytes)
		}
	}
	select {
	case videoMediaValidationSlots <- struct{}{}:
		defer func() { <-videoMediaValidationSlots }()
	case <-ctx.Done():
		return role, videoMediaFacts{}, errors.New("视频素材校验繁忙或已取消")
	}
	data, err := readVideoReference(ctx, ref, limit.MaxBytes)
	if err != nil {
		return "", videoMediaFacts{}, err
	}
	if role == "input_reference" {
		role = resolvedVideoReferenceRole(mimetype.Detect(data).String())
	}
	facts := videoMediaFacts{}
	if role == "reference_video" || role == "reference_audio" {
		facts, err = videoReferenceFacts(ctx, data)
		if err != nil {
			return role, facts, err
		}
	}
	return role, facts, validateVideoMediaFacts(rule.Inputs[role], facts, int64(len(data)))
}

func resolvedVideoReferenceRole(mimeType string) string {
	if strings.HasPrefix(mimeType, "video/") {
		return "reference_video"
	}
	return "first_frame"
}

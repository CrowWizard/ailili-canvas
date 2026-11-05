package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Probe the actual provider file, rather than presenting requested dimensions as
// the dimensions of the generated result. A temporary seekable file supports
// MP4s whose metadata is at the end; it is removed after the bounded probe.
func probeAgentMedia(ctx context.Context, data []byte, video bool) (int, int, float64, error) {
	file, err := os.CreateTemp("", "canvas-agent-media-*")
	if err != nil {
		return 0, 0, 0, errors.New("媒体元数据临时文件创建失败")
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return 0, 0, 0, errors.New("媒体元数据临时文件写入失败")
	}
	if err = file.Close(); err != nil {
		return 0, 0, 0, errors.New("媒体元数据临时文件保存失败")
	}
	probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := []string{"-v", "error"}
	if video {
		// 供应商文件只允许自包含封装，禁止播放列表读取其他文件或网络地址。
		args = append(args, "-protocol_whitelist", "file,pipe", "-format_whitelist", audioExtractionFormats)
	}
	args = append(args, "-show_entries", "stream=codec_type,width,height,duration:format=duration", "-of", "json", file.Name())
	command := exec.CommandContext(probeCtx, "ffprobe", args...)
	output, err := command.Output()
	if err != nil {
		return 0, 0, 0, errors.New("无法读取媒体元数据，请确保服务器已安装 FFmpeg/ffprobe")
	}
	var result struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			Duration  string `json:"duration"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(output, &result) != nil {
		return 0, 0, 0, errors.New("媒体元数据无效")
	}
	duration := agentMediaNumber(result.Format.Duration, 0)
	for _, stream := range result.Streams {
		if video && stream.CodecType == "video" && stream.Width > 0 && stream.Height > 0 {
			return stream.Width, stream.Height, agentMediaNumber(stream.Duration, duration), nil
		}
		if !video && stream.CodecType == "audio" {
			return 0, 0, agentMediaNumber(stream.Duration, duration), nil
		}
	}
	return 0, 0, 0, errors.New("上游没有返回所需类型的媒体文件")
}

func wrapCanvasMediaPCM(ctx context.Context, data []byte, mimeType string) ([]byte, string, error) {
	mediaType, parameters, err := mime.ParseMediaType(mimeType)
	if err != nil || (!strings.EqualFold(mediaType, "audio/L16") && !strings.EqualFold(mediaType, "audio/pcm")) {
		return nil, "", errors.New("不支持的原始音频 MIME")
	}
	rate, err := strconv.Atoi(parameters["rate"])
	if err != nil || rate < 8000 || rate > 192000 {
		return nil, "", errors.New("原始 PCM 音频未提供有效的采样率")
	}
	channels := 1
	if value := parameters["channels"]; value != "" {
		channels, err = strconv.Atoi(value)
		if err != nil || channels < 1 || channels > 8 {
			return nil, "", errors.New("原始 PCM 音频声道数无效")
		}
	}
	codec := strings.ToLower(parameters["codec"])
	if codec != "" && codec != "pcm" && codec != "pcm_s16le" {
		return nil, "", errors.New("原始音频编码不支持")
	}
	encodeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	command := exec.CommandContext(encodeCtx, "ffmpeg", "-v", "error", "-f", "s16le", "-ar", strconv.Itoa(rate), "-ac", strconv.Itoa(channels), "-i", "pipe:0", "-c:a", "pcm_s16le", "-f", "wav", "pipe:1")
	command.Stdin = bytes.NewReader(data)
	output, err := command.Output()
	if err != nil {
		return nil, "", errors.New("PCM 音频封装失败，请确保服务器已安装 FFmpeg")
	}
	return output, "audio/wav", nil
}

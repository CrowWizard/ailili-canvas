package service

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Only self-contained media containers are accepted; uploaded playlists must not
// make ffprobe/ffmpeg fetch URLs or open additional files on the server.
const audioExtractionFormats = "mov,matroska,webm,avi,mpegts,mpeg,ogg"

func ExtractAudioWAV(ctx context.Context, source io.Reader) ([]byte, int64, error) {
	dir, err := os.MkdirTemp("", "canvas-extract-audio-*")
	if err != nil {
		return nil, 0, errors.New("音频分离临时目录创建失败")
	}
	defer os.RemoveAll(dir)
	inputPath := filepath.Join(dir, "source")
	input, err := os.Create(inputPath)
	if err != nil {
		return nil, 0, errors.New("视频临时文件创建失败")
	}
	written, copyErr := io.Copy(input, io.LimitReader(source, storageVideoMaxBytes+1))
	closeErr := input.Close()
	if copyErr != nil || closeErr != nil {
		return nil, 0, errors.New("视频读取失败")
	}
	if written == 0 || written > storageVideoMaxBytes {
		return nil, 0, errors.New("视频文件不能为空且不能超过 50 MB")
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	probe := exec.CommandContext(runCtx, "ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", audioExtractionFormats, "-select_streams", "a:0", "-show_entries", "stream=index", "-of", "csv=p=0", inputPath)
	output, err := probe.Output()
	if err != nil {
		return nil, 0, errors.New("无法读取视频音轨，请确认视频有效且服务器已安装 FFmpeg/ffprobe")
	}
	if strings.TrimSpace(string(output)) == "" {
		return nil, 0, errors.New("视频没有可用音轨")
	}
	outputPath := filepath.Join(dir, "audio.wav")
	if err := runFFmpeg(runCtx, "-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", audioExtractionFormats, "-i", inputPath, "-map", "0:a:0", "-vn", "-c:a", "pcm_s16le", "-fs", strconv.FormatInt(storageAudioMaxBytes, 10), outputPath); err != nil {
		return nil, 0, errors.New("音频分离失败，请确认视频音轨完整且服务器已安装 FFmpeg")
	}
	data, err := os.ReadFile(outputPath)
	if err != nil || len(data) == 0 {
		return nil, 0, errors.New("视频没有可用音轨")
	}
	if int64(len(data)) >= storageAudioMaxBytes {
		return nil, 0, errors.New("分离后的音频超过 15 MB，请使用较短的视频")
	}
	durationOutput, err := exec.CommandContext(runCtx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", outputPath).Output()
	if err != nil {
		return nil, 0, errors.New("分离后的音频信息读取失败")
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(durationOutput)), 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return nil, 0, errors.New("视频没有可用音轨")
	}
	return data, int64(math.Round(duration * 1000)), nil
}

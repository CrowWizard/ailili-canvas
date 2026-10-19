package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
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
	return extractAudioWAV(ctx, source, storageVideoMaxBytes)
}

// ExtractStoredVideoAudioWAV reads the original private object only after the
// current user and the object's current catalog/ownership ACL have been checked.
func ExtractStoredVideoAudioWAV(ctx context.Context, storageKey string) ([]byte, int64, error) {
	key := strings.TrimSpace(storageKey)
	if !strings.HasPrefix(key, "server:") {
		return nil, 0, errors.New("请选择已保存的视频")
	}
	id := strings.TrimPrefix(key, "server:")
	if id == "" || strings.ContainsAny(id, "/\\:?#% \t\r\n") {
		return nil, 0, errors.New("请选择已保存的视频")
	}
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		if errors.Is(err, ErrMediaAuthentication) || errors.Is(err, ErrMediaForbidden) {
			return nil, 0, err
		}
		return nil, 0, errors.New("视频读取失败")
	}
	provider := serverStorageProvider()
	if object.Direct || object.DeletedAt != "" || object.ProviderID != provider.ID || object.Bucket != provider.Bucket || object.ObjectKey == "" {
		return nil, 0, ErrMediaForbidden
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(object.MimeType)), "video/") {
		return nil, 0, errors.New("音频分离来源必须是视频")
	}
	const maxStoredVideoBytes = storageVideoMaxBytes * maxConcatVideos
	if object.Bytes > maxStoredVideoBytes {
		return nil, 0, errors.New("视频文件不能超过 1000 MB")
	}
	if !storageProviderConfigured(provider) {
		return nil, 0, errors.New("视频读取失败")
	}
	request, err := newS3Request(http.MethodGet, provider, object.ObjectKey, nil, 0)
	if err != nil {
		return nil, 0, errors.New("视频读取失败")
	}
	response, err := serverStorageHTTPClient.Do(request.WithContext(ctx))
	if err != nil {
		return nil, 0, errors.New("视频读取失败")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, 0, errors.New("视频读取失败")
	}
	if response.ContentLength > maxStoredVideoBytes {
		return nil, 0, errors.New("视频文件不能超过 1000 MB")
	}
	return extractAudioWAV(ctx, response.Body, maxStoredVideoBytes)
}

func extractAudioWAV(ctx context.Context, source io.Reader, maxBytes int64) ([]byte, int64, error) {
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
	written, copyErr := io.Copy(input, io.LimitReader(source, maxBytes+1))
	closeErr := input.Close()
	if copyErr != nil || closeErr != nil {
		return nil, 0, errors.New("视频读取失败")
	}
	if written == 0 || written > maxBytes {
		return nil, 0, fmt.Errorf("视频文件不能为空且不能超过 %d MB", maxBytes>>20)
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

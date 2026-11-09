package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

func canvasGraphVideoProviderURL(channel model.ModelChannel, modelName, id string, content bool) (string, error) {
	modelName = channel.UpstreamModel(modelName)
	if id == "" || strings.ContainsAny(id, "?&#%\\: \t\r\n") {
		return "", errors.New("视频供应商任务 ID 无效")
	}
	for _, part := range strings.Split(id, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("视频供应商任务 ID 无效")
		}
	}
	if !IsGeminiChannel(channel) && strings.Contains(id, "/") {
		return "", errors.New("视频供应商任务 ID 无效")
	}
	path := "/videos/" + id
	if content {
		path += "/content"
	}
	path = MediaResolveAIProxyPath(channel, modelName, path)
	return MediaResolveAIProxyURL(channel, modelName, path), nil
}

func pollCanvasGraphVideo(ctx context.Context, channel model.ModelChannel, modelName, id string) ([]byte, error) {
	rawURL, err := canvasGraphVideoProviderURL(channel, modelName, id, false)
	modelName = channel.UpstreamModel(modelName)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	SetModelChannelAuthHeader(request, channel)
	client := *MediaHTTPClientForChannel(channel)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("视频任务查询失败")
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, (8<<20)+1))
	if err != nil || len(payload) > 8<<20 || response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, errors.New("视频任务查询响应无效")
	}
	transformed := MediaTransformVideoStatusPayload(payload, request, channel, modelName)
	if message := MediaReadVideoStatusErrorMessage(payload, transformed, channel, modelName); message != "" {
		var fields map[string]any
		if json.Unmarshal(transformed, &fields) == nil && fields != nil {
			fields["status"], fields["error"] = "failed", redactMediaError(message, channel.APIKey)
			delete(fields, "video_url")
			transformed, _ = json.Marshal(fields)
		}
	}
	return MediaPreserveBillingUsage(payload, transformed), nil
}

func downloadCanvasGraphVideo(ctx context.Context, channel model.ModelChannel, rawURL string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil || request.URL.User != nil || (request.URL.Scheme != "https" && request.URL.Scheme != "http") {
		return nil, errors.New("视频文件地址无效")
	}
	client := *SafeProxyHTTPClient()
	base, _ := url.Parse(channel.BaseURL)
	if base != nil && request.URL.Host == base.Host && request.URL.Scheme == base.Scheme {
		SetModelChannelAuthHeader(request, channel)
		client = *MediaHTTPClientForChannel(channel)
	}
	// 含渠道凭据的请求不跟随跳转，公共文件跳转也由调用方核对后处理。
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("视频文件读取失败")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > storageVideoMaxBytes {
		return nil, errors.New("视频文件不可用或超过 50 MB")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, storageVideoMaxBytes+1))
	if err != nil || len(data) == 0 || len(data) > storageVideoMaxBytes {
		return nil, errors.New("视频文件读取失败或超过 50 MB")
	}
	return data, nil
}

func persistCanvasGraphVideo(ctx context.Context, payload []byte,
	upload func(context.Context, string, string, []byte) (UploadedStorageObject, error)) (
	[]model.CanvasGenerationOutput, error) {
	if len(payload) == 0 || len(payload) > storageVideoMaxBytes || upload == nil {
		return nil, errors.New("视频文件不能为空且不能超过 50 MB")
	}
	mimeType := http.DetectContentType(payload)
	extension := "mp4"
	if mimeType == "video/webm" {
		extension = "webm"
	} else if mimeType != "video/mp4" {
		return nil, errors.New("视频文件封装格式无效")
	}
	width, height, seconds, err := probeAgentMedia(ctx, payload, true)
	if err != nil {
		return nil, err
	}
	if width <= 0 || height <= 0 || seconds <= 0 || seconds > 86400 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return nil, errors.New("视频文件尺寸或时长无效")
	}
	object, err := upload(withGeneratedMediaDuration(ctx, durationMilliseconds(seconds)), "canvas-video."+extension, mimeType, payload)
	if err != nil {
		return nil, err
	}
	objectID := serverStorageObjectID(object.StorageKey)
	if objectID == "" {
		return nil, errors.New("视频输出缺少服务端存储对象")
	}
	return []model.CanvasGenerationOutput{{Role: "primary", StorageObjectID: objectID,
		MimeType: mimeType, Bytes: int64(len(payload)), Width: width, Height: height,
		DurationMs: int64(math.Round(seconds * 1000)), MetadataJSON: "{}"}}, nil
}

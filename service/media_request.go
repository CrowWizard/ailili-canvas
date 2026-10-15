package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/ailili-canvas/model"
)

// CanvasMediaRequest is an already-authorized request. BYOK credentials are kept
// only in Channel, never in the persisted task or request log.
type CanvasMediaRequest struct {
	User        model.AuthUser
	Channel     model.ModelChannel
	BYOK        bool
	Model       string
	Endpoint    string
	Body        []byte
	ContentType string
}

func MediaHTTPClientForChannel(channel model.ModelChannel) *http.Client {
	if strings.HasPrefix(channel.ID, "agent-byok:") {
		client := *SafeProxyHTTPClient()
		client.Timeout = 600 * time.Second
		if channel.Timeout > 0 {
			client.Timeout = time.Duration(channel.Timeout) * time.Second
		}
		return &client
	}
	return HTTPClientForChannel(channel)
}

// ExecuteCanvasMediaRequest shares provider adaptation and account charging
// between the HTTP task handlers and server-side canvas Agent workers.
func ExecuteCanvasMediaRequest(ctx context.Context, input CanvasMediaRequest) (payload []byte, status int, responseType string, credits int, err error) {
	started := time.Now()
	path := MediaResolveAIProxyPath(input.Channel, input.Model, input.Endpoint)
	body, contentType := input.Body, input.ContentType
	if IsGeminiChannel(input.Channel) {
		if input.Endpoint == "/chat/completions" {
			path = GeminiModelActionPath(input.Model, "generateContent")
		}
		body, err = StripGeminiModelField(body, contentType)
	} else if IsMiMoTTSModelName(input.Model) && input.Endpoint == "/audio/speech" {
		body, contentType, err = MediaNormalizeMiMoTTSBody(body, contentType, input.Model)
	} else if MediaIsAPIMartChannel(input.Channel, input.Model) {
		if input.Endpoint == "/videos" {
			body, contentType, err = MediaNormalizeAPIMartVideoBody(body, contentType, input.Model, input.Channel)
		}
		if input.Endpoint == "/images/generations" || input.Endpoint == "/images/edits" {
			body, contentType, err = MediaNormalizeAPIMartImageBody(body, contentType, input.Model, input.Channel)
		}
	}
	if err != nil {
		return
	}
	request, requestErr := http.NewRequestWithContext(ctx, http.MethodPost, BuildModelChannelURL(input.Channel, path), bytes.NewReader(body))
	if requestErr != nil {
		err = errors.New("媒体请求地址无效")
		return
	}
	SetModelChannelAuthHeader(request, input.Channel)
	request.Header.Set("Content-Type", contentType)
	if !input.BYOK {
		modelType := model.AIModelTypeImage
		if input.Endpoint == "/videos" {
			modelType = model.AIModelTypeVideo
		} else if strings.HasPrefix(input.Endpoint, "/audio/") {
			modelType = model.AIModelTypeAudio
		}
		var release func()
		release, err = AcquireSharedAIRequest(input.User.ID, modelType)
		if err != nil {
			status = http.StatusServiceUnavailable
			if err.Error() == "请求过于频繁，请稍后再试" {
				status = http.StatusTooManyRequests
			}
			return
		}
		defer release()
		credits, err = ModelCost(input.Model)
		if err != nil {
			return
		}
		credits *= canvasMediaRequestCount(input.Body, input.ContentType)
		if credits > 0 {
			err = ConsumeUserCredits(input.User.ID, input.Model, credits, path)
			if err != nil {
				return
			}
		}
	}
	defer func() {
		if err != nil && credits > 0 {
			if refundErr := RefundUserCredits(input.User.ID, input.Model, credits, path); refundErr != nil {
				err = errors.Join(err, errors.New("模型调用失败，费用退款未完成"))
			}
		}
		message := ""
		if err != nil {
			message = redactMediaError(err.Error(), input.Channel.APIKey)
		}
		SaveAICallLog(AICallLogInput{UserID: input.User.ID, UserDisplayName: MediaFirstNonEmpty(input.User.DisplayName, input.User.Username), Endpoint: input.Endpoint, Method: http.MethodPost, Model: input.Model, ChannelID: input.Channel.ID, ChannelName: input.Channel.Name, Status: status, DurationMs: time.Since(started).Milliseconds(), Credits: credits, RequestBody: fmt.Sprintf(`{"model":%q,"endpoint":%q,"source":"canvas"}`, input.Model, input.Endpoint), ResponseBody: "[media provider response]", Error: message})
	}()
	response, requestErr := MediaHTTPClientForChannel(input.Channel).Do(request)
	if requestErr != nil {
		err = errors.New("媒体接口请求失败；提交结果可能未知，请查询任务，勿重复提交")
		return
	}
	defer response.Body.Close()
	status, responseType = response.StatusCode, response.Header.Get("Content-Type")
	payload, err = io.ReadAll(io.LimitReader(response.Body, 80<<20))
	if err != nil {
		err = errors.New("媒体接口响应读取失败；提交结果可能未知")
		return
	}
	if status >= http.StatusBadRequest {
		err = errors.New(redactMediaError(MediaReadUpstreamAIErrorMessage(payload, status), input.Channel.APIKey))
		return
	}
	if MediaIsAPIMartChannel(input.Channel, input.Model) && (input.Endpoint == "/images/generations" || input.Endpoint == "/images/edits") {
		urls, direct := MediaReadAPIMartDirectImageURLs(payload)
		if !direct {
			id, _, ok := MediaReadAPIMartCreateTask(payload)
			if !ok {
				err = errors.New("APIMart 图片接口没有返回任务 ID")
				return
			}
			urls, err = pollCanvasMediaImages(ctx, input.Channel, id)
			if err != nil {
				return
			}
		}
		items := make([]map[string]string, 0, len(urls))
		for _, url := range urls {
			items = append(items, map[string]string{"url": url})
		}
		payload, err = json.Marshal(map[string]any{"data": items})
		responseType = "application/json"
	}
	if input.Endpoint == "/videos" {
		payload = MediaTransformVideoCreatePayload(payload, request, input.Channel, input.Model)
		if message := MediaReadVideoCreateErrorMessage(nil, payload, input.Channel, input.Model); message != "" {
			err = errors.New(redactMediaError(message, input.Channel.APIKey))
		}
		if err == nil {
			parsed := MediaParseVideoTaskPayload(payload, input.Model)
			if parsed.UpstreamTaskID == "" && parsed.UpstreamVideoID == "" && parsed.VideoURL == "" {
				err = errors.New("视频接口没有返回任务 ID")
			}
		}
		return
	}
	if input.Endpoint == "/audio/speech" {
		trimmed := bytes.TrimSpace(payload)
		if len(trimmed) == 0 {
			err = errors.New("音频接口返回空文件")
			return
		}
		if !IsMiMoTTSModelName(input.Model) && !IsGeminiChannel(input.Channel) && (trimmed[0] == '{' || trimmed[0] == '[') {
			message := MediaReadWrappedTaskError(payload)
			if message == "" {
				message = "音频接口返回 JSON，未返回音频文件"
			}
			err = errors.New(redactMediaError(message, input.Channel.APIKey))
			return
		}
		if IsMiMoTTSModelName(input.Model) || IsGeminiChannel(input.Channel) {
			payload, responseType, err = decodeCanvasMediaAudio(ctx, payload, IsGeminiChannel(input.Channel))
		}
		if err == nil && strings.EqualFold(canvasMediaAudioFormat(input.Body), "pcm") {
			responseType = "audio/pcm;rate=24000;channels=1;codec=pcm"
		}
		if err == nil && !strings.HasPrefix(responseType, "audio/") {
			responseType = http.DetectContentType(payload)
			if !strings.HasPrefix(responseType, "audio/") {
				err = errors.New("音频接口没有返回可识别的音频文件")
			}
		}
		return
	}
	_, _, _, err = MediaImageURLsFromAIResponse(payload, responseType, true, input.Endpoint == "/chat/completions")
	return
}

func pollCanvasMediaImages(ctx context.Context, channel model.ModelChannel, id string) ([]string, error) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, errors.New("图片任务查询超时，请查询已有任务，勿重复提交")
		case <-ticker.C:
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, MediaBuildAPIMartTaskURL(channel, id), nil)
		if err != nil {
			return nil, err
		}
		SetModelChannelAuthHeader(request, channel)
		response, err := MediaHTTPClientForChannel(channel).Do(request)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 8<<20))
		response.Body.Close()
		if readErr != nil || response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
			continue
		}
		urls, done, message := MediaReadAPIMartImageTaskResult(body)
		if message != "" {
			return nil, errors.New(redactMediaError(message, channel.APIKey))
		}
		if done {
			if len(urls) == 0 {
				return nil, errors.New("图片任务完成但没有图片")
			}
			return urls, nil
		}
	}
}

func decodeCanvasMediaAudio(ctx context.Context, payload []byte, gemini bool) ([]byte, string, error) {
	var root map[string]any
	if json.Unmarshal(payload, &root) != nil {
		return nil, "", errors.New("音频接口返回无效 JSON")
	}
	encoded, mimeType := "", ""
	if gemini {
		candidates, _ := root["candidates"].([]any)
		for _, candidate := range candidates {
			record, _ := candidate.(map[string]any)
			content, _ := record["content"].(map[string]any)
			parts, _ := content["parts"].([]any)
			for _, part := range parts {
				item, _ := part.(map[string]any)
				inline, _ := item["inlineData"].(map[string]any)
				if value, ok := inline["data"].(string); ok && value != "" {
					encoded = value
					mimeType, _ = inline["mimeType"].(string)
					break
				}
			}
			if encoded != "" {
				break
			}
		}
	} else {
		choices, _ := root["choices"].([]any)
		if len(choices) > 0 {
			choice, _ := choices[0].(map[string]any)
			message, _ := choice["message"].(map[string]any)
			audio, _ := message["audio"].(map[string]any)
			encoded, _ = audio["data"].(string)
		}
	}
	if encoded == "" {
		return nil, "", errors.New("音频接口没有返回音频数据")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, "", errors.New("音频数据解码失败")
	}
	if gemini {
		mediaType, _, parseErr := mime.ParseMediaType(mimeType)
		if parseErr != nil || mimeType == "" {
			return nil, "", errors.New("Gemini TTS 没有提供有效的音频 MIME/采样率")
		}
		if strings.EqualFold(mediaType, "audio/L16") || strings.EqualFold(mediaType, "audio/pcm") {
			return wrapCanvasMediaPCM(ctx, data, mimeType)
		}
		if !strings.HasPrefix(mediaType, "audio/") {
			return nil, "", errors.New("Gemini TTS 返回不支持的音频格式")
		}
		return data, mediaType, nil
	}
	return data, http.DetectContentType(data), nil
}

func redactMediaError(message, key string) string {
	if key != "" {
		message = strings.ReplaceAll(message, key, "[redacted]")
	}
	return message
}

func canvasMediaRequestCount(body []byte, contentType string) int {
	count := 1
	if strings.HasPrefix(contentType, "multipart/form-data") {
		_, parameters, err := mime.ParseMediaType(contentType)
		if err != nil {
			return count
		}
		reader := multipart.NewReader(bytes.NewReader(body), parameters["boundary"])
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			if part.FormName() == "n" {
				value, readErr := io.ReadAll(io.LimitReader(part, 32))
				part.Close()
				if readErr == nil {
					_, _ = fmt.Sscan(string(value), &count)
				}
				break
			}
			part.Close()
		}
	} else {
		var input struct {
			N int `json:"n"`
		}
		if json.Unmarshal(body, &input) == nil {
			count = input.N
		}
	}
	return max(1, count)
}

func canvasMediaAudioFormat(body []byte) string {
	var input struct {
		Format string `json:"response_format"`
	}
	_ = json.Unmarshal(body, &input)
	return input.Format
}

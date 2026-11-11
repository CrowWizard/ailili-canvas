package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
)

// CanvasMediaRequest is an already-authorized request. BYOK credentials are kept
// only in Channel, never in the persisted task or request log.
type CanvasMediaRequest struct {
	User                model.AuthUser
	Channel             model.ModelChannel
	BYOK                bool
	Model               string
	Endpoint            string
	Body                []byte
	ContentType         string
	ValidateImageOutput func([]string) error
	GenerationID        string
	AudioResult         *CanvasAudioResult
	BillingReady        func(string) error
	DeferVideoBilling   bool
	VideoCapabilityJSON string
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
func ExecuteCanvasMediaRequest(ctx context.Context, input CanvasMediaRequest) (payload []byte, status int, responseType string, billing *ModelBilling, err error) {
	started := time.Now()
	requestID := MediaFirstNonEmpty(input.GenerationID, uuid.NewString())
	ctx = WithUser(ctx, input.User)
	ctx = withRequestedMediaDuration(ctx, input.Body, input.ContentType)
	body, contentType := input.Body, input.ContentType
	upstreamModel := input.Channel.UpstreamModel(input.Model)
	seed := IsSeedAudioModel(upstreamModel)
	kuaizi := seed && IsKuaiziChannel(input.Channel)
	var seedConfig seedAudioConfig
	var billingErr error
	var responseHeaders http.Header
	upstreamStatus := 0
	upstreamRequestSent := false
	upstreamResponseSummary := ""
	transportError := ""
	defer func() {
		message := ""
		if err != nil {
			message = redactMediaError(err.Error(), input.Channel.APIKey)
		}
		phase := "local_prepare"
		if upstreamStatus != 0 {
			phase = "provider_response"
		} else if upstreamRequestSent {
			phase = "provider_request"
		}
		diagnostic := map[string]any{"kind": "media_provider_call", "upstreamModel": upstreamModel,
			"requestId": requestID, "phase": phase, "upstreamRequestSent": upstreamRequestSent,
			"configuredTimeoutSeconds": MediaHTTPClientForChannel(input.Channel).Timeout / time.Second,
			"responseType":             responseType, "responseHeaders": responseHeaders}
		if transportError != "" {
			diagnostic["transportError"] = mediaErrorLogSummary(transportError, "text/plain", input.Channel.APIKey)
		}
		var referenceErr *seedAudioReferenceError
		if errors.As(err, &referenceErr) {
			diagnostic["referenceIndex"] = referenceErr.Index
			diagnostic["referenceBytes"] = referenceErr.Bytes
			diagnostic["referenceDeclaredMime"] = referenceErr.DeclaredMime
			diagnostic["referenceDetectedMime"] = referenceErr.DetectedMime
		}
		metadata, _ := json.Marshal(diagnostic)
		logBody, logType, requestStage := input.Body, input.ContentType, "received"
		if upstreamRequestSent {
			logBody, logType, requestStage = body, contentType, "upstream"
		}
		requestBody, _ := json.Marshal(map[string]any{"model": input.Model, "endpoint": input.Endpoint,
			"source": "canvas", "requestId": requestID, "requestStage": requestStage,
			"body": SummarizeAIMediaRequest(logBody, logType)})
		responseBody := string(payload)
		if seed {
			responseBody = "[Seed-Audio response omitted]"
			if err != nil {
				responseBody = upstreamResponseSummary
			}
		}
		if err != nil && strings.HasPrefix(input.Endpoint, "/audio/") {
			log.Printf("audio media request failed: request_id=%q generation_id=%q user=%q model=%q channel=%q endpoint=%q phase=%q status=%d duration_ms=%d err=%q transport_error=%q response=%q", requestID, input.GenerationID, input.User.ID, input.Model, input.Channel.ID, input.Endpoint, phase, upstreamStatus, time.Since(started).Milliseconds(), mediaErrorLogSummary(message, "text/plain", input.Channel.APIKey), mediaErrorLogSummary(transportError, "text/plain", input.Channel.APIKey), upstreamResponseSummary)
		}
		if strings.HasPrefix(responseType, "audio/") || strings.HasPrefix(responseType, "image/") || strings.HasPrefix(responseType, "video/") {
			responseBody = fmt.Sprintf("[binary media contentType=%s bytes=%d]", responseType, len(payload))
		}
		if err != nil && !upstreamRequestSent {
			localResponse, _ := json.Marshal(map[string]any{"phase": phase, "upstreamRequestSent": false,
				"error": map[string]string{"message": message}})
			responseBody = string(localResponse)
		}
		if err != nil && upstreamRequestSent && strings.TrimSpace(responseBody) == "" && transportError != "" {
			transportResponse, _ := json.Marshal(map[string]any{"phase": phase, "upstreamRequestSent": true, "error": map[string]string{"message": message, "transportError": mediaErrorLogSummary(transportError, "text/plain", input.Channel.APIKey)}})
			responseBody = string(transportResponse)
		}
		SaveAICallLog(AICallLogInput{UserID: input.User.ID, UserDisplayName: MediaFirstNonEmpty(input.User.DisplayName, input.User.Username), BillingID: billing.ID(), Endpoint: input.Endpoint, Method: http.MethodPost, Model: input.Model, ChannelID: input.Channel.ID, ChannelName: input.Channel.Name, GenerationID: input.GenerationID, Status: upstreamStatus, DurationMs: time.Since(started).Milliseconds(), Credits: billing.Credits(), RequestBody: string(requestBody), ResponseBody: responseBody, Error: message, Metadata: string(metadata)})
	}()
	if input.Endpoint == "/videos" {
		rule, ruleErr := resolveVideoRequestCapability(input)
		if ruleErr != nil {
			err = ruleErr
			return nil, http.StatusBadRequest, "", nil, err
		}
		if err = validateVideoRequestMedia(ctx, rule, input); err != nil {
			return nil, http.StatusBadRequest, "", nil, err
		}
	}
	if (IsVolcengineSpeechChannel(input.Channel) || IsKuaiziChannel(input.Channel)) != seed || seed && input.Endpoint != "/audio/speech" {
		return nil, http.StatusBadRequest, "", nil, errors.New("Seed-Audio 须使用火山语音或筷子渠道和音频生成接口")
	}
	if upstreamModel != input.Model {
		body, contentType, err = ReplaceUpstreamModel(body, contentType, upstreamModel)
		if err != nil {
			return nil, http.StatusBadRequest, "", nil, err
		}
	}
	if seed {
		if kuaizi {
			body, seedConfig, err = prepareKuaiziAudioRequest(ctx, body)
		} else {
			body, seedConfig, err = prepareSeedAudioRequest(ctx, body)
		}
		contentType = "application/json"
	} else {
		body, contentType, err = PrepareUpstreamMediaRequest(ctx, body, contentType)
	}
	if err != nil {
		return nil, http.StatusBadRequest, "", nil, err
	}
	if input.Endpoint == "/videos" && IsWangpaiChannel(input.Channel) {
		body, contentType, err = WangpaiVideoBody(ctx, input.Channel, body, contentType)
		if err != nil {
			return nil, http.StatusBadRequest, "", nil, err
		}
	}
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
		billing, err = BeginModelBilling(input.User.ID, input.Model, input.Endpoint, input.Body, input.ContentType)
		if err != nil {
			return
		}
		if billing.Charge.Type != modelType {
			err = safeMessageError{message: "模型计价类型与媒体请求类型不一致"}
			if refundErr := billing.Refund("请求提交前发现模型类型不一致"); refundErr != nil {
				err = errors.Join(err, refundErr)
			}
			return
		}
	}
	definiteFailure := true
	defer func() {
		if err != nil {
			if definiteFailure {
				billingErr = billing.Refund(err.Error())
			} else {
				billingErr = billing.Hold(err.Error())
			}
		}
		err = errors.Join(err, billingErr)
	}()
	path := MediaResolveAIProxyPath(input.Channel, upstreamModel, input.Endpoint)
	if seed {
		path = "/api/v3/tts/create"
	}
	if IsGeminiChannel(input.Channel) {
		if input.Endpoint == "/chat/completions" {
			path = GeminiModelActionPath(upstreamModel, "generateContent")
		}
		body, err = StripGeminiModelField(body, contentType)
	} else if IsMiMoTTSModelName(upstreamModel) && input.Endpoint == "/audio/speech" {
		body, contentType, err = MediaNormalizeMiMoTTSBody(body, contentType, upstreamModel)
	} else if IsWangpaiChannel(input.Channel) {
		// 王牌参数与目录已在计费前校验并转换。
	} else if IsSeedanceChannel(input.Channel) && MediaIsSeedanceVideoModelName(upstreamModel) {
		if input.Endpoint == "/videos" {
			body, contentType, err = SeedanceVideoBody(body, contentType)
		}
	} else if IsSeedanceTunChannel(input.Channel) && MediaIsSeedanceVideoModelName(upstreamModel) {
		if input.Endpoint == "/videos" {
			body, contentType, err = SeedanceTunVideoBody(body, contentType)
		}
	} else if MediaIsAPIMartChannel(input.Channel, upstreamModel) {
		if input.Endpoint == "/videos" {
			body, contentType, err = MediaNormalizeAPIMartVideoBody(body, contentType, upstreamModel, input.Channel)
		}
		if input.Endpoint == "/images/generations" || input.Endpoint == "/images/edits" {
			body, contentType, err = MediaNormalizeAPIMartImageBody(body, contentType, upstreamModel, input.Channel)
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
	request.Header.Set("X-Request-ID", requestID)
	if IsWangpaiChannel(input.Channel) {
		request.Header.Set("Idempotency-Key", requestID)
	}
	if seed {
		request.Header.Set("X-Api-Request-Id", requestID)
	}
	if input.BillingReady != nil {
		if err = input.BillingReady(billing.ID()); err != nil {
			return
		}
	}
	definiteFailure = false
	upstreamRequestSent = true
	if kuaizi {
		result := input.AudioResult
		if result == nil {
			result = &CanvasAudioResult{}
		}
		payload, responseType, err = runKuaiziAudio(ctx, input.Channel, body, seedConfig, result, &upstreamResponseSummary)
		var rejected *seedAudioRejection
		definiteFailure = errors.As(err, &rejected)
		if err == nil {
			status, upstreamStatus = http.StatusOK, http.StatusOK
			billingErr = billing.SettleResponse(payload, responseType)
		}
		return
	}
	response, requestErr := MediaHTTPClientForChannel(input.Channel).Do(request)
	if requestErr != nil {
		transportError = requestErr.Error()
		err = errors.New("媒体接口请求失败；提交结果可能未知，请查询任务，勿重复提交")
		return
	}
	defer response.Body.Close()
	responseHeaders = response.Header.Clone()
	status, responseType = response.StatusCode, response.Header.Get("Content-Type")
	upstreamStatus = response.StatusCode
	payload, err = io.ReadAll(io.LimitReader(response.Body, 80<<20))
	if strings.HasPrefix(input.Endpoint, "/audio/") {
		upstreamResponseSummary = mediaErrorLogSummary(string(payload), responseType, input.Channel.APIKey)
	}
	if err != nil {
		transportError = err.Error()
		err = errors.New("媒体接口响应读取失败；提交结果可能未知")
		return
	}
	if status >= http.StatusBadRequest {
		definiteFailure = status < 500 && status != http.StatusRequestTimeout
		message := MediaReadUpstreamAIErrorMessage(payload, status)
		if input.Endpoint == "/videos" {
			message = MediaVideoErrorMessage(redactMediaError(message, input.Channel.APIKey))
		}
		if IsVolcengineSpeechChannel(input.Channel) && seed {
			message = mediaReadUpstreamAIErrorMessage(payload, status, true)
		}
		err = errors.New(redactMediaError(message, input.Channel.APIKey))
		return
	}
	if seed {
		result := input.AudioResult
		if result == nil {
			result = &CanvasAudioResult{}
		}
		payload, responseType, err = finishSeedAudioResponse(ctx, payload, seedConfig, result)
		var rejected *seedAudioRejection
		definiteFailure = errors.As(err, &rejected)
		if err == nil {
			billingErr = billing.SettleResponse(payload, responseType)
		}
		return
	}
	var imageUsage model.BillingUsage
	if input.Endpoint != "/videos" && !strings.HasPrefix(input.Endpoint, "/audio/") {
		if message := MediaReadWrappedTaskError(payload); message != "" {
			definiteFailure = true
			err = errors.New(redactMediaError(message, input.Channel.APIKey))
			return
		}
		imageUsage, _ = ParseBillingUsage(model.AIModelTypeImage, payload, responseType)
	}
	if MediaIsAPIMartChannel(input.Channel, upstreamModel) && (input.Endpoint == "/images/generations" || input.Endpoint == "/images/edits") {
		urls, direct := MediaReadAPIMartDirectImageURLs(payload)
		if !direct {
			id, _, ok := MediaReadAPIMartCreateTask(payload)
			if !ok {
				err = errors.New("APIMart 图片接口没有返回任务 ID")
				return
			}
			urls, imageUsage, err = pollCanvasMediaImages(ctx, input.Channel, id)
			var rejected *mediaProviderRejection
			definiteFailure = errors.As(err, &rejected)
			if err != nil {
				return
			}
		}
		imageUsage.Reported = true
		imageUsage.Images = len(urls)
		items := make([]map[string]string, 0, len(urls))
		for _, url := range urls {
			items = append(items, map[string]string{"url": url})
		}
		payload, err = json.Marshal(map[string]any{"data": items})
		responseType = "application/json"
	}
	if input.Endpoint == "/videos" {
		raw := payload
		payload = MediaTransformVideoCreatePayload(payload, request, input.Channel, upstreamModel)
		payload = MediaPreserveBillingUsage(raw, payload)
		if message := MediaReadVideoCreateErrorMessage(raw, payload, input.Channel, upstreamModel); message != "" {
			if input.DeferVideoBilling {
				payload, _ = json.Marshal(map[string]any{"status": "failed", "error": redactMediaError(message, input.Channel.APIKey),
					"task_id":  MediaParseVideoTaskPayload(payload, upstreamModel).UpstreamTaskID,
					"video_id": MediaParseVideoTaskPayload(payload, upstreamModel).UpstreamVideoID})
				payload = MediaPreserveBillingUsage(raw, payload)
				return
			}
			definiteFailure = true
			err = errors.New(redactMediaError(message, input.Channel.APIKey))
		}
		if err == nil {
			parsed := MediaParseVideoTaskPayload(payload, upstreamModel)
			if parsed.UpstreamTaskID == "" && parsed.UpstreamVideoID == "" && parsed.VideoURL == "" {
				err = errors.New("视频接口没有返回任务 ID")
			}
			if err == nil && !input.DeferVideoBilling && IsCompletedVideoTaskStatus(parsed.Status) {
				billingErr = billing.SettleResponse(payload, responseType)
			}
		}
		return
	}
	if input.Endpoint == "/audio/speech" {
		if message := MediaReadWrappedTaskError(payload); message != "" {
			definiteFailure = true
			err = errors.New(redactMediaError(message, input.Channel.APIKey))
			return
		}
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
		if err == nil && strings.EqualFold(canvasMediaAudioFormat(input.Body), "pcm") &&
			!(len(payload) >= 12 && string(payload[:4]) == "RIFF" && string(payload[8:12]) == "WAVE") {
			responseType = "audio/pcm;rate=24000;channels=1;codec=pcm"
		}
		if err == nil && !strings.HasPrefix(responseType, "audio/") {
			responseType = http.DetectContentType(payload)
			if !strings.HasPrefix(responseType, "audio/") {
				err = errors.New("音频接口没有返回可识别的音频文件")
			}
		}
		if err == nil {
			billingErr = billing.SettleResponse(payload, responseType)
		}
		return
	}
	urls, _, _, imageErr := MediaImageURLsFromAIResponse(payload, responseType, true, input.Endpoint == "/chat/completions")
	err = imageErr
	if err == nil && input.ValidateImageOutput != nil {
		err = input.ValidateImageOutput(urls)
	}
	if err == nil {
		if imageUsage.Reported {
			imageUsage.Images = min(imageUsage.Images, len(urls))
		}
		billingErr = billing.settleConfirmed(imageUsage)
	}
	return
}

func pollCanvasMediaImages(ctx context.Context, channel model.ModelChannel, id string) ([]string, model.BillingUsage, error) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, model.BillingUsage{}, errors.New("图片任务查询超时，请查询已有任务，勿重复提交")
		case <-ticker.C:
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, MediaBuildAPIMartTaskURL(channel, id), nil)
		if err != nil {
			return nil, model.BillingUsage{}, err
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
		if response.StatusCode >= http.StatusBadRequest {
			continue
		}
		urls, done, message := MediaReadAPIMartImageTaskResult(body)
		if message != "" {
			return nil, model.BillingUsage{}, &mediaProviderRejection{message: redactMediaError(message, channel.APIKey)}
		}
		if done {
			if len(urls) == 0 {
				return nil, model.BillingUsage{}, &mediaProviderRejection{message: "图片任务完成但没有图片"}
			}
			usage, _ := ParseBillingUsage(model.AIModelTypeImage, body, "application/json")
			usage.Reported = true
			usage.Images = len(urls)
			return urls, usage, nil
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

type mediaProviderRejection struct {
	message string
}

func (err *mediaProviderRejection) Error() string { return err.message }

// MediaPreserveBillingUsage retains pricing-only counters and dimensions when a
// provider adapter replaces its response, without retaining prompts or media.
func MediaPreserveBillingUsage(raw, transformed []byte) []byte {
	usage, _ := ParseBillingUsage(model.AIModelTypeVideo, raw, "application/json")
	var result map[string]any
	if json.Unmarshal(transformed, &result) != nil || result == nil {
		return transformed
	}
	result["billingUsage"] = usage
	payload, err := json.Marshal(result)
	if err != nil {
		return transformed
	}
	return payload
}

func canvasMediaAudioFormat(body []byte) string {
	var input struct {
		Format string `json:"response_format"`
	}
	_ = json.Unmarshal(body, &input)
	return input.Format
}

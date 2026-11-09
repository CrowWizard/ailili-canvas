package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func acquireSharedAIRequest(w http.ResponseWriter, userID string, modelType model.AIModelType) (func(), bool) {
	release, err := service.AcquireSharedAIRequest(userID, modelType)
	if err == nil {
		return release, true
	}
	if err.Error() == "请求过于频繁，请稍后再试" {
		FailWithStatus(w, http.StatusTooManyRequests, err.Error())
	} else {
		FailWithStatus(w, http.StatusServiceUnavailable, err.Error())
	}
	return nil, false
}

func aiModelTypeForPath(path string) model.AIModelType {
	if strings.HasPrefix(path, "/images/") {
		return model.AIModelTypeImage
	}
	if strings.HasPrefix(path, "/audio/") {
		return model.AIModelTypeAudio
	}
	return model.AIModelTypeText
}

func failAIChannelSelect(w http.ResponseWriter, err error, fallback string) {
	message := strings.TrimSpace(err.Error())
	switch message {
	case "当前账号未开放云端渠道", "请先登录", "缺少模型名称", "缺少模型渠道", "本地渠道不存在", "本地渠道配置不完整", "本地渠道不支持该模型", "指定模型渠道不可用", "该模型仅限 VIP 用户使用":
		Fail(w, message)
	default:
		Fail(w, fallback)
	}
}

func AIImagesGenerations(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/images/generations")
}

func AIImagesEdits(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/images/edits")
}

func AIChatCompletions(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/chat/completions")
}

func AIResponses(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/responses")
}

func AIVideos(w http.ResponseWriter, r *http.Request) {
	proxyAIVideoTaskRequest(w, r)
}

func AIVideo(w http.ResponseWriter, r *http.Request, id string) {
	if serveAIVideoTask(w, r, id) {
		return
	}
	FailWithStatus(w, http.StatusNotFound, "视频任务不存在或无权访问；若创建请求结果未知，请核对原请求，勿重复生成")
}

func AIVideoContent(w http.ResponseWriter, r *http.Request, id string) {
	if rejectFailedUserVideoContent(w, r, id) {
		return
	}
	if serveGeminiVideoTaskContent(w, r, id) {
		return
	}
	if serveStoredVideoTaskContent(w, r, id) {
		return
	}
	FailWithStatus(w, http.StatusNotFound, "视频任务不存在或无权访问")
}

func rejectFailedUserVideoContent(w http.ResponseWriter, r *http.Request, id string) bool {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		return false
	}
	task, found, err := service.GetUserVideoTask(user.ID, strings.TrimSpace(id))
	if err != nil {
		FailWithStatus(w, http.StatusInternalServerError, "读取视频任务失败")
		return true
	}
	if !found {
		return false
	}
	if service.IsFailedVideoTaskStatus(task.Status) || service.IsFailedVideoTaskStatus(task.ProviderStatus) || strings.TrimSpace(task.Error) != "" {
		FailWithStatus(w, http.StatusConflict, "视频任务已失败，无法读取内容")
		return true
	}
	if !service.IsCompletedVideoTaskStatus(task.Status) {
		FailWithStatus(w, http.StatusConflict, "视频任务尚未完成，无法读取内容")
		return true
	}
	return false
}

func AIAudioSpeech(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/audio/speech")
}

func AITTSVoices(w http.ResponseWriter, r *http.Request) {
	modelName := strings.TrimSpace(r.URL.Query().Get("model"))
	if modelName == "" {
		Fail(w, "缺少模型名称")
		return
	}
	proxyAIGetRequest(w, r, "/tts/voices?model="+url.QueryEscape(modelName))
}

func proxyAIGetRequest(w http.ResponseWriter, r *http.Request, path string) {
	startedAt := time.Now()
	user, ok := service.UserFromContext(r.Context())
	logContext := aiLogContext{StartedAt: startedAt, Endpoint: path, Method: http.MethodGet, Model: r.URL.Query().Get("model"), UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username), RequestBody: summarizeQueryParams(r.URL.Query())}
	handedOff := false
	localError := "AI 请求未提交：必须指定模型"
	defer func() {
		if ok && !handedOff {
			saveAIProxyLog(logContext, 0, "", localError)
		}
	}()
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	modelName := r.URL.Query().Get("model")
	if strings.TrimSpace(modelName) == "" {
		Fail(w, "必须指定模型")
		return
	}
	channel, err := service.PlatformModelChannel(user, modelName)
	if err != nil {
		localError = "模型渠道选择失败：" + err.Error()
		log.Printf("AI proxy select channel failed: model=%s err=%v", modelName, err)
		failAIChannelSelect(w, err, "AI 接口请求失败")
		return
	}
	upstreamPath := resolveAIProxyPath(channel, modelName, path)
	logContext.Channel = channel
	request, err := http.NewRequest(http.MethodGet, resolveAIProxyURL(channel, modelName, upstreamPath), nil)
	if err != nil {
		localError = "AI 请求地址无效"
		Fail(w, "AI 接口请求失败")
		return
	}
	service.SetModelChannelAuthHeader(request, channel)
	handedOff = true
	copyAIResponse(w, request, channel, logContext, nil)
}

func proxyAIRequest(w http.ResponseWriter, r *http.Request, path string) {
	startedAt := time.Now()
	user, authorized := service.UserFromContext(r.Context())
	logContext := aiLogContext{StartedAt: startedAt, Endpoint: path, Method: http.MethodPost, UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username)}
	handedOff := false
	localError := "AI 请求未提交"
	defer func() {
		if authorized && !handedOff {
			saveAIProxyLog(logContext, 0, "", localError)
		}
	}()
	body, contentType, modelName, err := readAIRequest(r)
	if err != nil {
		localError = err.Error()
		log.Printf("AI proxy request read failed: %v", err)
		FailError(w, err)
		return
	}
	billingBody, billingContentType := body, contentType
	logContext.Model, logContext.RequestBody = modelName, summarizeAIRequest(body, contentType)
	if !authorized {
		Fail(w, "未登录或权限不足")
		return
	}
	aiModel, err := service.ValidatePlatformModel(user, modelName)
	var channel model.ModelChannel
	if err == nil {
		channel, err = service.SelectModelChannel(aiModel.ModelID)
	}
	if err != nil {
		localError = "模型渠道选择失败：" + err.Error()
		log.Printf("AI proxy select channel failed: model=%s err=%v", modelName, err)
		failAIChannelSelect(w, err, "AI 接口请求失败")
		return
	}
	logContext.Channel = channel
	upstreamModel := channel.UpstreamModel(modelName)
	if expected := aiModelTypeForPath(path); expected != model.AIModelTypeText && aiModel.ModelType != expected {
		localError = "所选模型类型不支持此接口"
		Fail(w, "所选模型类型不支持此接口")
		return
	}
	if service.IsSeedAudioModel(upstreamModel) && path == "/audio/speech" {
		handedOff = true
		payload, status, responseType, _, err := service.ExecuteCanvasMediaRequest(r.Context(), service.CanvasMediaRequest{User: user, Channel: channel, Model: modelName, Endpoint: path, Body: body, ContentType: contentType})
		if err != nil {
			if status < 400 {
				status = http.StatusBadGateway
			}
			FailWithStatus(w, status, err.Error())
			return
		}
		w.Header().Set("Content-Type", responseType)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
		return
	}
	textStream := isStreamingTextAIRequest(aiModel.ModelType, path, body, contentType)
	clientStream := aiStreamRequested(body)
	release, err := service.AcquireSharedAIRequest(user.ID, aiModelTypeForPath(path))
	if err != nil {
		localError = err.Error()
		status := http.StatusServiceUnavailable
		if localError == "请求过于频繁，请稍后再试" {
			status = http.StatusTooManyRequests
		}
		FailWithStatus(w, status, localError)
		return
	}
	defer release()
	body, contentType, err = service.PrepareUpstreamMediaRequest(r.Context(), body, contentType)
	if err != nil {
		localError = err.Error()
		FailError(w, err)
		return
	}
	if upstreamModel != modelName {
		body, contentType, err = service.ReplaceUpstreamModel(body, contentType, upstreamModel)
		if err != nil {
			FailError(w, err)
			return
		}
	}
	upstreamPath := resolveAIProxyPath(channel, modelName, path)
	if service.MediaIsSeedanceVideoModelName(upstreamModel) && path == "/videos" {
		body, contentType, err = normalizeSeedanceVideoBody(body, contentType, upstreamModel)
		if err != nil {
			localError = err.Error()
			FailError(w, err)
			return
		}
	}
	if service.IsGeminiChannel(channel) {
		if path == "/chat/completions" && !clientStream {
			upstreamPath = service.GeminiModelActionPath(upstreamModel, "generateContent")
		}
		body, err = service.StripGeminiModelField(body, contentType)
		if err != nil {
			localError = "Gemini 请求转换失败：" + err.Error()
			log.Printf("AI proxy normalize Gemini request failed: model=%s err=%v", upstreamModel, err)
			Fail(w, "AI 接口请求失败")
			return
		}
	}
	if service.IsMiMoTTSModelName(upstreamModel) && path == "/audio/speech" {
		body, contentType, err = normalizeMiMoTTSBody(body, contentType, upstreamModel)
		if err != nil {
			localError = err.Error()
			log.Printf("AI proxy normalize MiMo TTS request failed: model=%s err=%v", upstreamModel, err)
			Fail(w, err.Error())
			return
		}
	} else if isAPIMartChannel(channel, upstreamModel) && upstreamPath == "/videos/generations" {
		body, contentType, err = normalizeAPIMartVideoBody(body, contentType, upstreamModel, channel)
		if err != nil {
			localError = "APIMart 视频请求转换失败：" + err.Error()
			log.Printf("AI proxy normalize APIMart video request failed: model=%s err=%v", upstreamModel, err)
			Fail(w, "AI 接口请求失败")
			return
		}
	} else if isAPIMartChannel(channel, upstreamModel) && (upstreamPath == "/images/generations" || upstreamPath == "/images/edits") {
		body, contentType, err = normalizeAPIMartImageBody(body, contentType, upstreamModel, channel)
		if err != nil {
			localError = "APIMart 图片请求转换失败：" + err.Error()
			log.Printf("AI proxy normalize APIMart image request failed: model=%s err=%v", upstreamModel, err)
			Fail(w, "AI 接口请求失败")
			return
		}
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, service.BuildModelChannelURL(channel, upstreamPath), bytes.NewReader(body))
	if err != nil {
		localError = "AI 请求地址无效"
		log.Printf("AI proxy build request failed: url=%s err=%v", service.BuildModelChannelURL(channel, upstreamPath), err)
		Fail(w, "AI 接口请求失败")
		return
	}
	service.SetModelChannelAuthHeader(request, channel)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if textStream {
		if err := service.PrepareStreamingTextRequest(request, channel, upstreamPath); err != nil {
			localError = "文本流请求准备失败：" + err.Error()
			log.Printf("AI proxy prepare text stream failed: model=%s err=%v", modelName, err)
			Fail(w, "AI 接口请求失败")
			return
		}
	}
	log.Printf("AI proxy request started: endpoint=%s model=%s channel=%s url=%s", path, modelName, channel.Name, request.URL.String())
	billing, err := service.BeginModelBilling(user.ID, modelName, path, billingBody, billingContentType)
	if err != nil {
		localError = err.Error()
		FailError(w, err)
		return
	}
	handedOff = true
	copyAIResponse(w, request, channel, aiLogContext{
		StartedAt:       startedAt,
		Endpoint:        path,
		Method:          http.MethodPost,
		Model:           modelName,
		Channel:         channel,
		UserID:          user.ID,
		UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
		Billing:         billing,
		RequestBody:     summarizeAIRequest(body, contentType),
		TextStream:      textStream,
		ClientStream:    clientStream,
	}, nil)
}

func aiStreamRequested(body []byte) bool {
	var payload struct {
		Stream *bool `json:"stream"`
	}
	return json.Unmarshal(body, &payload) == nil && payload.Stream != nil && *payload.Stream
}

func normalizeSeedanceVideoBody(body []byte, contentType, modelName string) ([]byte, string, error) {
	if !strings.Contains(contentType, "application/json") {
		return body, contentType, nil
	}
	var request map[string]any
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, "", errors.New("Seedance 视频请求 JSON 无效")
	}
	request["model"] = modelName
	if prompt, ok := request["prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
		encoded, err := json.Marshal(request)
		return encoded, "application/json", err
	}
	if content, ok := request["content"].([]any); ok {
		var parts []string
		for _, raw := range content {
			part, _ := raw.(map[string]any)
			if text, ok := part["text"].(string); ok && strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) == 0 {
			return nil, "", errors.New("Seedance 文生视频请求缺少 prompt 文本")
		}
		request["prompt"] = strings.Join(parts, "\n")
		delete(request, "content")
		encoded, err := json.Marshal(request)
		return encoded, "application/json", err
	}
	return nil, "", errors.New("Seedance 请求必须提供 prompt")
}

type aiLogContext struct {
	StartedAt       time.Time
	Endpoint        string
	Method          string
	Model           string
	Channel         model.ModelChannel
	UserID          string
	UserDisplayName string
	Credits         int
	Billing         *service.ModelBilling
	RequestBody     string
	TextStream      bool
	ClientStream    bool
}

func copyAIResponse(w http.ResponseWriter, request *http.Request, channel model.ModelChannel, logContext aiLogContext, onFailure func()) {
	var response *http.Response
	var err error
	if logContext.TextStream {
		response, err = doTextProviderRequest(service.HTTPClientForChannel(channel), request)
	} else {
		response, err = service.HTTPClientForChannel(channel).Do(request)
	}
	if err != nil {
		log.Printf("AI proxy request failed: url=%s err=%v", request.URL.String(), err)
		failAIProxyBilling(logContext, "模型请求结果未知", false)
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, 0, "", err.Error())
		Fail(w, "AI 接口请求失败")
		return
	}
	defer response.Body.Close()

	if response.StatusCode >= http.StatusBadRequest {
		payload, _ := io.ReadAll(io.LimitReader(response.Body, 256*1024))
		log.Printf("AI upstream error: url=%s status=%d body=%s", request.URL.String(), response.StatusCode, strings.TrimSpace(string(payload)))
		failAIProxyBilling(logContext, "上游明确拒绝模型请求", true)
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, response.StatusCode, string(payload), strings.TrimSpace(string(payload)))
		message := readUpstreamAIErrorMessage(payload, response.StatusCode)
		if strings.HasPrefix(logContext.Endpoint, "/videos") {
			if channel.APIKey != "" {
				message = strings.ReplaceAll(message, channel.APIKey, "[redacted]")
			}
			message = service.MediaVideoErrorMessage(message)
		}
		FailWithStatus(w, response.StatusCode, message)
		return
	}
	if logContext.TextStream {
		copyAITextResponse(w, response, channel, logContext, onFailure)
		return
	}

	if copyMiMoTTSResponse(w, response, logContext, onFailure) {
		return
	}
	if isAPIMartChannel(channel, logContext.Model) {
		if copyAPIMartImageResponse(w, response, request, channel, logContext, onFailure) {
			return
		}
		if copyAPIMartVideoResponse(w, response, request, channel, logContext) {
			return
		}
	}

	var payload []byte
	var capture *service.BillingUsageCapture
	var billingErr error
	var completion *service.BillingStreamGate
	responseWriter := w
	var reader io.Reader = response.Body
	if logContext.Billing != nil {
		if strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "text/event-stream") {
			capture = service.NewBillingUsageCapture(logContext.Billing.Charge.Type)
			reader = io.TeeReader(response.Body, capture)
			if logContext.Billing.Charge.Type == model.AIModelTypeText {
				completion = service.NewBillingStreamGate(w)
				responseWriter = completion
			}
		} else {
			payload, err = io.ReadAll(io.LimitReader(response.Body, (80<<20)+1))
			if err != nil || len(payload) > 80<<20 {
				failAIProxyBilling(logContext, "模型响应读取未完成，需核对实际费用", false)
				if onFailure != nil {
					onFailure()
				}
				saveAIProxyLog(logContext, response.StatusCode, string(payload[:min(len(payload), 64*1024)]), "模型响应读取失败，预冻结算力点已保留")
				Fail(w, "模型响应读取失败，预冻结算力点已保留")
				return
			}
			if aiResponseDeclaredFailure(payload) {
				logDeclaredAIProxyFailure(logContext, response.StatusCode, payload)
				if onFailure != nil {
					onFailure()
				}
				Fail(w, readUpstreamAIErrorMessage(payload, response.StatusCode))
				return
			}
			billingErr = settleAIProxyBilling(logContext, payload, response.Header.Get("Content-Type"))
			if billingErr != nil {
				saveAIProxyLog(logContext, response.StatusCode, string(payload[:min(len(payload), 64*1024)]), billingErr.Error())
				FailError(w, billingErr)
				return
			}
		}
		setAIProxyBillingHeaders(w, logContext)
	}
	for key, values := range response.Header {
		if strings.EqualFold(key, "Content-Length") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	if payload != nil {
		_, _ = w.Write(payload)
		saveAIProxyLog(logContext, response.StatusCode, string(payload[:min(len(payload), 64*1024)]), billingErrorText(billingErr))
		return
	}
	responseBody, copyErr := copyAIResponseBody(responseWriter, reader)
	if logContext.Billing != nil {
		if copyErr != nil {
			failAIProxyBilling(logContext, "模型响应传输中断，需核对实际费用", false)
			billingErr = copyErr
		} else if capture != nil {
			billingErr = logContext.Billing.SettleCapture(capture)
			logAIBillingError(logContext, billingErr)
		}
	}
	if completion != nil {
		if copyErr != nil || billingErr != nil {
			completion.Discard()
			if copyErr == nil {
				noteAIProxyStreamBillingFailure(w)
			}
		} else {
			copyErr = completion.Commit()
		}
	}
	if copyErr != nil && onFailure != nil {
		onFailure()
	}
	if copyErr != nil && billingErr == nil {
		billingErr = copyErr
	}
	saveAIProxyLog(logContext, response.StatusCode, responseBody, billingErrorText(billingErr))
}

func logDeclaredAIProxyFailure(logContext aiLogContext, status int, payload []byte) {
	const reason = "供应商明确报告模型调用失败"
	failAIProxyBilling(logContext, reason, true)
	saveAIProxyLog(logContext, status, string(payload), reason)
}

func copyAIResponseBody(w http.ResponseWriter, body io.Reader) (string, error) {
	flusher, canFlush := w.(http.Flusher)
	buffer := make([]byte, 32*1024)
	var logBuffer strings.Builder
	for {
		n, err := body.Read(buffer)
		if n > 0 {
			if _, writeErr := w.Write(buffer[:n]); writeErr != nil {
				return logBuffer.String(), writeErr
			}
			if logBuffer.Len() < 64*1024 {
				_, _ = logBuffer.Write(buffer[:min(n, 64*1024-logBuffer.Len())])
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if err == io.EOF {
			return logBuffer.String(), nil
		}
		if err != nil {
			return logBuffer.String(), err
		}
	}
}

func saveAIProxyLog(context aiLogContext, status int, responseBody string, errorMessage string) {
	if context.Method == http.MethodGet && strings.HasPrefix(context.Endpoint, "/videos/") && !strings.HasSuffix(context.Endpoint, "/content") && errorMessage == "" && status >= 200 && status < 400 {
		parsed := service.MediaParseVideoTaskPayload([]byte(responseBody), context.Model)
		if !service.ShouldLogVideoPoll(parsed.Status, status) {
			return
		}
	}
	if context.Billing != nil {
		context.Credits = context.Billing.Credits()
	}
	if context.StartedAt.IsZero() {
		context.StartedAt = time.Now()
	}
	if service.IsGeminiChannel(context.Channel) {
		if context.Endpoint == "/images/generations" || context.Endpoint == "/images/edits" || context.Endpoint == "/audio/speech" {
			responseBody = "[redacted Gemini media response]"
		} else if strings.TrimSpace(responseBody) != "" {
			responseBody = summarizeAIRequest([]byte(responseBody), "application/json")
		}
	}
	service.SaveAICallLog(service.AICallLogInput{
		UserID:          context.UserID,
		BillingID:       context.Billing.ID(),
		UserDisplayName: context.UserDisplayName,
		Endpoint:        context.Endpoint,
		Method:          context.Method,
		Model:           context.Model,
		ChannelID:       context.Channel.ID,
		ChannelName:     context.Channel.Name,
		Status:          status,
		DurationMs:      time.Since(context.StartedAt).Milliseconds(),
		Credits:         context.Credits,
		RequestBody:     context.RequestBody,
		ResponseBody:    responseBody,
		Error:           errorMessage,
	})
}

func firstNonEmpty(values ...string) string {
	return service.MediaFirstNonEmpty(values...)
}

func summarizeAIRequest(body []byte, contentType string) string {
	return service.SummarizeAIMediaRequest(body, contentType)
}

func summarizeQueryParams(values map[string][]string) string {
	if len(values) == 0 {
		return ""
	}
	encoded, _ := json.MarshalIndent(values, "", "  ")
	return string(encoded)
}

func readUpstreamAIErrorMessage(body []byte, statusCode int) string {
	return service.MediaReadUpstreamAIErrorMessage(body, statusCode)
}

func looksLikeBase64(value string) bool {
	return service.MediaLooksLikeBase64(value)
}

func readAIRequest(r *http.Request) ([]byte, string, string, error) {
	contentType := r.Header.Get("Content-Type")
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, "", "", err
	}
	modelName := ""
	if strings.HasPrefix(contentType, "multipart/form-data") {
		modelName = readMultipartModel(body, contentType)
	} else {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(body, &payload)
		modelName = payload.Model
	}
	if strings.TrimSpace(modelName) == "" {
		return nil, "", "", errMissingModel
	}
	body, contentType, err = service.NormalizeMediaReferenceRequest(r.Context(), body, contentType)
	if err != nil {
		return nil, "", "", err
	}
	return body, contentType, modelName, nil
}

func readMultipartModel(body []byte, contentType string) string {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	form, err := reader.ReadForm(32 << 20)
	if err != nil {
		return ""
	}
	defer form.RemoveAll()
	if values := form.Value["model"]; len(values) > 0 {
		return values[0]
	}
	return ""
}

func resolveAIProxyURL(channel model.ModelChannel, modelName string, path string) string {
	return service.MediaResolveAIProxyURL(channel, channel.UpstreamModel(modelName), path)
}

func resolveAIProxyPath(channel model.ModelChannel, modelName string, path string) string {
	modelName = channel.UpstreamModel(modelName)
	if service.MediaIsSeedanceVideoModelName(modelName) {
		if strings.EqualFold(channel.Protocol, "apimart") {
			return service.MediaResolveAIProxyPath(channel, modelName, path)
		}
		if path == "/videos" {
			return "/v1/videos"
		}
		if strings.HasPrefix(path, "/videos/") {
			suffix := strings.TrimPrefix(path, "/videos/")
			if strings.HasSuffix(suffix, "/content") {
				taskID := strings.TrimSuffix(suffix, "/content")
				if taskID != "" && !strings.Contains(taskID, "/") {
					return "/v1/videos/" + url.PathEscape(taskID) + "/content"
				}
			} else if suffix != "" && !strings.Contains(suffix, "/") {
				return "/v1/videos/" + url.PathEscape(suffix)
			}
		}
	}
	return service.MediaResolveAIProxyPath(channel, modelName, path)
}
func isSeedanceVideoModelName(modelName string) bool {
	return service.MediaIsSeedanceVideoModelName(modelName)
}

func isAgnesVideoModel(modelName string) bool {
	return service.MediaIsAgnesVideoModel(modelName)
}

var errMissingModel = &aiError{"缺少模型名称"}

type aiError struct {
	message string
}

func (err *aiError) Error() string {
	return err.message
}

package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/cenkalti/backoff/v5"
)

func resolveAgentTextChannel(exec *AgentExecution) (model.ModelChannel, error) {
	name := agentString(exec.Config["textModel"])
	if name == "" {
		name = agentString(exec.Config["model"])
	}
	if name == "" {
		return model.ModelChannel{}, errors.New("缺少文本模型")
	}
	exec.Config["textModel"] = name
	// Server account routing is authoritative; the browser cannot inject public channel credentials.
	byok := agentString(exec.Config["channelMode"]) == "local" || agentString(exec.Config["apiKey"]) != ""
	if !byok {
		if exec.User.ID == "" {
			return model.ModelChannel{}, errors.New("本地访客执行需要本轮 BYOK 凭据")
		}
		return PlatformModelChannel(exec.User, name)
	}
	ch := model.ModelChannel{ID: "byok", Name: "BYOK", Protocol: "openai", BaseURL: agentString(exec.Config["baseUrl"]), APIKey: agentString(exec.Config["apiKey"]), Enabled: true, Timeout: 600}
	id := agentString(exec.Config["textChannelId"])
	if id == "" {
		id = agentString(exec.Config["activeChannelId"])
	}
	for _, key := range []string{"channels", "localChannels"} {
		raw, _ := json.Marshal(exec.Config[key])
		var channels []model.ModelChannel
		if json.Unmarshal(raw, &channels) == nil {
			for _, candidate := range channels {
				if candidate.ID == id && candidate.Enabled {
					ch = candidate
					break
				}
			}
		}
	}
	u, e := url.Parse(strings.TrimSpace(ch.BaseURL))
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ch, errors.New("BYOK 渠道地址无效")
	}
	if strings.TrimSpace(ch.APIKey) == "" {
		return ch, errors.New("BYOK 渠道缺少 API Key")
	}
	if ch.Protocol != "openai" && ch.Protocol != "responses" && ch.Protocol != "gemini" {
		return ch, errors.New("当前文本渠道协议不支持")
	}
	if len(ch.Models) > 0 {
		found := false
		for _, m := range ch.Models {
			if m == name {
				found = true
			}
		}
		if !found {
			return ch, errors.New("BYOK 渠道不支持当前文本模型")
		}
	}
	ch.ID = "byok"
	ch.BaseURL = strings.TrimRight(ch.BaseURL, "/")
	return ch, nil
}

// Unregistered BYOK models have an independent budget; registered models always use administrator settings.
const canvasAgentUnregisteredBYOKContextWindowTokens = 32768

func resolveAgentTextContextWindow(modelID string, byok bool) (int, error) {
	aiModel, exists, err := repository.GetAIModelByModelID(modelID)
	if err != nil {
		return 0, err
	}
	return agentTextContextWindow(aiModel, exists, byok)
}

func agentTextContextWindow(aiModel model.AIModel, exists, byok bool) (int, error) {
	if !exists {
		if byok {
			return canvasAgentUnregisteredBYOKContextWindowTokens, nil
		}
		return 0, errors.New("当前文本模型未在后台登记")
	}
	if aiModel.ModelType != model.AIModelTypeText {
		return 0, errors.New("当前模型不是文本模型")
	}
	if aiModel.ContextWindowTokens < 4096 {
		return 0, errors.New("当前文本模型的上下文窗口配置无效，请联系管理员")
	}
	return aiModel.ContextWindowTokens, nil
}

type canvasAgentProviderProxy struct {
	URL      string
	Key      string
	server   *http.Server
	listener net.Listener
}

func (p *canvasAgentProviderProxy) Close() { _ = p.server.Close(); _ = p.listener.Close() }

// Every Harbor inference call passes through this in-process accounting adapter.
// The ephemeral localhost listener uses an unguessable run-local key; it never exposes provider credentials.
func openCanvasAgentProviderProxy(runCtx context.Context, exec *AgentExecution, ch model.ModelChannel) (*canvasAgentProviderProxy, error) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	keyBytes := make([]byte, 32)
	if _, e = rand.Read(keyBytes); e != nil {
		_ = ln.Close()
		return nil, e
	}
	key := hex.EncodeToString(keyBytes)
	var promptFallback atomic.Bool
	client := SafeProxyHTTPClient()
	shared := ch.ID != "byok"
	if shared {
		client = HTTPClientForChannel(ch)
	}
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &agentInferenceResponseWriter{ResponseWriter: w}
		w = writer
		supplied := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if supplied == "" {
			supplied = r.Header.Get("x-goog-api-key")
		}
		if subtle.ConstantTimeCompare([]byte(supplied), []byte(key)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || runCtx.Err() != nil {
			http.Error(w, "execution stopped", http.StatusConflict)
			return
		}
		path := r.URL.Path
		allowed := path == "/v1/chat/completions" || path == "/chat/completions" || path == "/v1/responses" || path == "/responses" || strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent")
		if !allowed {
			http.Error(w, "unsupported inference endpoint", http.StatusNotFound)
			return
		}
		modelName := agentString(exec.Config["textModel"])
		started := time.Now()
		inferenceLog := newCanvasAgentInferenceLog(exec, ch)
		reject := func(status int, message string) {
			metadata, _ := json.Marshal(map[string]any{"phase": "local_prepare", "localHttpStatus": status, "upstreamRequestSent": false})
			SaveAICallLog(AICallLogInput{UserID: exec.User.ID, UserDisplayName: firstNonEmpty(exec.User.DisplayName, exec.User.Username), Endpoint: "canvas-agent" + strings.TrimPrefix(path, "/v1"), Method: http.MethodPost, Model: modelName, ChannelID: ch.ID, ChannelName: ch.Name, Status: 0, DurationMs: time.Since(started).Milliseconds(), Error: message, Metadata: string(metadata)})
			http.Error(w, message, status)
		}
		body, e := io.ReadAll(io.LimitReader(r.Body, 24*1024*1024+1))
		if e != nil || len(body) > 24*1024*1024 {
			reject(http.StatusBadRequest, "invalid inference input")
			return
		}
		var input map[string]any
		if json.Unmarshal(body, &input) != nil {
			reject(http.StatusBadRequest, "invalid inference input")
			return
		}
		if named := agentString(input["model"]); named != "" && named != modelName {
			reject(http.StatusForbidden, "model not authorized")
			return
		}
		if shared {
			release, err := AcquireSharedAIRequest(exec.User.ID, model.AIModelTypeText)
			if err != nil {
				status := http.StatusServiceUnavailable
				if err.Error() == "请求过于频繁，请稍后再试" {
					status = http.StatusTooManyRequests
				}
				reject(status, err.Error())
				return
			}
			defer release()
		}
		upstreamModel := ch.UpstreamModel(modelName)
		input["model"] = upstreamModel
		restrictCanvasAgentToolDeclarations(input)
		if IsGeminiChannel(ch) {
			body, e = json.Marshal(input)
			if e != nil {
				reject(http.StatusBadRequest, "invalid inference input")
				return
			}
		}
		endpoint := strings.TrimPrefix(path, "/v1")
		upstreamURL := ""
		conversion := agentProtocolConversion{}
		if IsGeminiChannel(ch) {
			conversion.stream = strings.HasSuffix(path, ":streamGenerateContent")
		}
		if !IsGeminiChannel(ch) {
			effective := exec.Config
			if promptFallback.Load() {
				effective = make(map[string]any, len(exec.Config)+1)
				for k, v := range exec.Config {
					effective[k] = v
				}
				effective["toolCalling"] = false
			}
			body, endpoint, conversion, e = prepareAgentProtocolRequest(input, ch, effective)
			if e != nil {
				reject(http.StatusBadRequest, "invalid inference protocol")
				return
			}
		}
		if IsGeminiChannel(ch) {
			action := "generateContent"
			if conversion.stream {
				action = "streamGenerateContent"
			}
			upstreamURL = BuildModelChannelURL(ch, GeminiModelActionPath(upstreamModel, action))
			if r.URL.RawQuery != "" {
				upstreamURL += "?" + r.URL.RawQuery
			}
		} else {
			upstreamURL = BuildModelChannelURL(ch, endpoint)
		}
		requestCtx, cancel := context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(runCtx, cancel)
		defer stop()
		body, _, e = PrepareUpstreamMediaRequest(WithUser(requestCtx, exec.User), body, "application/json")
		if e != nil {
			reject(http.StatusForbidden, "无权读取模型参考素材")
			return
		}
		upstream, e := http.NewRequestWithContext(requestCtx, http.MethodPost, upstreamURL, bytes.NewReader(body))
		if e != nil {
			reject(http.StatusBadGateway, "invalid configured provider endpoint")
			return
		}
		SetModelChannelAuthHeader(upstream, ch)
		upstream.Header.Set("Content-Type", "application/json")
		if e = PrepareStreamingTextRequest(upstream, ch, endpoint); e != nil {
			reject(http.StatusBadGateway, "invalid streaming inference request")
			return
		}
		var billing *ModelBilling
		logResult := func(status int, errorText string) {
			upstreamStatus := 0
			if inferenceLog.response != nil {
				upstreamStatus = inferenceLog.response.status
			}
			metadata, _ := json.Marshal(map[string]any{"upstreamModel": upstreamModel, "localHttpStatus": status, "statusMeaning": "status is upstream HTTP only; localHttpStatus is adapter outcome"})
			SaveAICallLog(AICallLogInput{UserID: exec.User.ID, UserDisplayName: firstNonEmpty(exec.User.DisplayName, exec.User.Username), BillingID: billing.ID(), Endpoint: "canvas-agent" + endpoint, Method: http.MethodPost, Model: modelName, ChannelID: ch.ID, ChannelName: ch.Name, RequestBody: inferenceLog.RequestBody(), ResponseBody: inferenceLog.ResponseBody(), Status: upstreamStatus, DurationMs: time.Since(started).Milliseconds(), Credits: billing.Credits(), Error: errorText, Metadata: string(metadata)})
		}
		fail := func(status int, message string, err error) {
			if err != nil {
				message += ": " + safeAgentRuntimeError(err, exec.Config, ch)
			}
			logResult(status, message)
			writer.fail(status, message)
		}
		begin := func() error {
			started = time.Now()
			inferenceLog.Start(upstream)
			billing = nil
			if shared {
				var err error
				billingInput := map[string]any{}
				_ = json.Unmarshal(body, &billingInput)
				billingInput["model"] = modelName
				billingBody, _ := json.Marshal(billingInput)
				billing, err = BeginModelBilling(exec.User.ID, modelName, endpoint, billingBody, "application/json")
				return err
			}
			return nil
		}
		prepareNext := func() error {
			var err error
			upstream, err = http.NewRequestWithContext(requestCtx, http.MethodPost, upstreamURL, bytes.NewReader(body))
			if err != nil {
				return err
			}
			SetModelChannelAuthHeader(upstream, ch)
			upstream.Header.Set("Content-Type", "application/json")
			if err = PrepareStreamingTextRequest(upstream, ch, endpoint); err != nil {
				return err
			}
			return begin()
		}
		if e = begin(); e != nil {
			fail(http.StatusPaymentRequired, "model accounting unavailable", e)
			return
		}
		resp, e := doAgentInferenceRequest(client, upstream)
		inferenceLog.Capture(resp)
		if e != nil {
			fail(http.StatusBadGateway, "inference transport failed", errors.Join(e, billing.Hold("inference transport failed")))
			return
		}
		defer resp.Body.Close()
		rejectionBodyRead := false
		if (resp.StatusCode == 400 || resp.StatusCode == 422) && !conversion.promptTools && !IsGeminiChannel(ch) {
			rejectedBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			rejectionBodyRead = true
			_ = resp.Body.Close()
			if readErr == nil && agentNativeToolsUnsupported(rejectedBody) {
				if e = billing.Refund("native tools unsupported"); e != nil {
					fail(http.StatusInternalServerError, "inference refund failed", e)
					return
				}
				logResult(resp.StatusCode, "native tools unsupported; prompted protocol selected")
				promptFallback.Store(true)
				var original map[string]any
				originalBytes, _ := json.Marshal(input)
				_ = json.Unmarshal(originalBytes, &original)
				effective := make(map[string]any, len(exec.Config)+1)
				for k, v := range exec.Config {
					effective[k] = v
				}
				effective["toolCalling"] = false
				body, endpoint, conversion, e = prepareAgentProtocolRequest(original, ch, effective)
				if e != nil {
					writer.fail(http.StatusBadGateway, "invalid prompt fallback request")
					return
				}
				upstreamURL = BuildModelChannelURL(ch, endpoint)
				if e = prepareNext(); e != nil {
					fail(http.StatusBadGateway, "prompt fallback accounting unavailable", e)
					return
				}
				rejectionBodyRead = false
				resp, e = doAgentInferenceRequest(client, upstream)
				inferenceLog.Capture(resp)
				if e != nil {
					fail(http.StatusBadGateway, "prompt fallback transport failed", errors.Join(e, billing.Hold("prompt fallback transport failed")))
					return
				}
				defer resp.Body.Close()
			}
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if !rejectionBodyRead {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
			}
			if e = billing.Refund("provider rejected inference"); e != nil {
				fail(http.StatusInternalServerError, "inference refund failed", e)
				return
			}
			fail(resp.StatusCode, "provider rejected inference", nil)
			return
		}
		if conversion.promptTools {
			for attempt := range 2 {
				var raw []byte
				if conversion.stream {
					w.Header().Set("Content-Type", "text/event-stream")
					raw, e = collectAgentPromptStream(w, resp.Body, conversion.responses)
				} else {
					raw, e = ReadStreamingTextResponse(resp, ch, endpoint)
				}
				_ = resp.Body.Close()
				if e != nil {
					fail(http.StatusBadGateway, "provider inference response incomplete", finalizeAgentInferenceFailure(billing, e))
					return
				}
				// Action validation is local: a successful inference still consumed its own tokens.
				if e = billing.SettleResponse(raw, "application/json"); e != nil {
					fail(http.StatusPaymentRequired, "inference settlement failed", e)
					return
				}
				e = writeAgentConvertedResponse(w, bytes.NewReader(raw), conversion)
				if e == nil {
					logResult(resp.StatusCode, "")
					return
				}
				var invalid *agentPromptJSONError
				if attempt > 0 || !errors.As(e, &invalid) {
					fail(http.StatusBadGateway, "provider protocol conversion failed", e)
					return
				}
				logResult(http.StatusBadGateway, "invalid action JSON; one correction requested")
				body, e = agentCorrectionRequest(body, conversion.responses, invalid.Content)
				if e != nil {
					writer.fail(http.StatusBadGateway, "invalid correction request")
					return
				}
				if e = prepareNext(); e != nil {
					fail(http.StatusBadGateway, "correction accounting unavailable", e)
					return
				}
				resp, e = doAgentInferenceRequest(client, upstream)
				inferenceLog.Capture(resp)
				if e != nil {
					fail(http.StatusBadGateway, "correction transport failed", errors.Join(e, billing.Hold("correction transport failed")))
					return
				}
				if resp.StatusCode < 200 || resp.StatusCode >= 300 {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
					_ = resp.Body.Close()
					if e = billing.Refund("provider rejected correction"); e != nil {
						fail(http.StatusInternalServerError, "correction refund failed", e)
						return
					}
					fail(resp.StatusCode, "provider rejected correction", nil)
					return
				}
			}
			return
		}
		if !conversion.stream {
			raw, readErr := ReadStreamingTextResponse(resp, ch, endpoint)
			if readErr != nil {
				fail(http.StatusBadGateway, "provider inference response incomplete", finalizeAgentInferenceFailure(billing, readErr))
				return
			}
			if e = billing.SettleResponse(raw, "application/json"); e != nil {
				fail(http.StatusPaymentRequired, "inference settlement failed", e)
				return
			}
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			resp.Header.Set("Content-Type", "application/json")
		}
		if conversion.responses {
			var capture *BillingUsageCapture
			responseBody := io.Reader(resp.Body)
			var gate *BillingStreamGate
			responseWriter := w
			if shared && conversion.stream {
				capture = NewBillingUsageCapture(model.AIModelTypeText)
				responseBody = io.TeeReader(resp.Body, capture)
				gate = NewBillingStreamGate(w)
				responseWriter = gate
			}
			if e = writeAgentConvertedResponse(responseWriter, responseBody, conversion); e != nil {
				if gate != nil {
					gate.Discard()
				}
				fail(http.StatusBadGateway, "provider protocol conversion failed", finalizeAgentInferenceFailure(billing, e))
				return
			}
			if capture != nil {
				e = billing.SettleCapture(capture)
				if e != nil {
					gate.Discard()
					fail(http.StatusPaymentRequired, "inference settlement failed", e)
					return
				}
				if e = gate.Commit(); e != nil {
					gate.Discard()
					fail(http.StatusBadGateway, "provider response delivery failed", e)
					return
				}
			}
			logResult(resp.StatusCode, "")
			return
		}
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(resp.StatusCode)
		if conversion.stream {
			streamResponse := *resp
			var gate *BillingStreamGate
			streamWriter := w
			if shared {
				gate = NewBillingStreamGate(w)
				streamWriter = gate
			}
			streamResponse.Body = io.NopCloser(io.TeeReader(resp.Body, agentFlushingWriter{streamWriter}))
			raw, readErr := ReadStreamingTextResponse(&streamResponse, ch, endpoint)
			if readErr != nil {
				if gate != nil {
					gate.Discard()
				}
				fail(http.StatusBadGateway, "provider inference response incomplete", finalizeAgentInferenceFailure(billing, readErr))
				return
			}
			if e = billing.SettleResponse(raw, "application/json"); e != nil {
				if gate != nil {
					gate.Discard()
				}
				fail(http.StatusPaymentRequired, "inference settlement failed", e)
				return
			}
			if gate != nil {
				if e = gate.Commit(); e != nil {
					gate.Discard()
					fail(http.StatusBadGateway, "provider response delivery failed", e)
					return
				}
			}
		} else if e = copyAgentProviderBody(w, resp.Body); e != nil {
			fail(http.StatusBadGateway, "provider response delivery failed", e)
			return
		}
		logResult(resp.StatusCode, "")
	})}
	go func() { _ = server.Serve(ln) }()
	return &canvasAgentProviderProxy{URL: "http://" + ln.Addr().String(), Key: key, server: server, listener: ln}, nil
}

// Retry only rejected inference requests, before any response is delivered to Harbor.
// Tool execution, media submission, transport errors and started streams are never replayed.
func doAgentInferenceRequest(client *http.Client, request *http.Request) (*http.Response, error) {
	const maxAttempts = 3
	ctx := request.Context()
	delay := &backoff.ExponentialBackOff{InitialInterval: time.Second, Multiplier: 2, MaxInterval: 2 * time.Second}
	attempts := 0
	return backoff.Retry(ctx, func() (*http.Response, error) {
		if err := ctx.Err(); err != nil {
			return nil, backoff.Permanent(err)
		}
		if attempts > 0 {
			body, err := request.GetBody()
			if err != nil {
				return nil, backoff.Permanent(err)
			}
			request.Body = body
		}
		attempts++
		response, err := client.Do(request)
		if err != nil {
			return nil, backoff.Permanent(err)
		}
		if attempts < maxAttempts && (response.StatusCode == http.StatusBadGateway || response.StatusCode == http.StatusServiceUnavailable || response.StatusCode == http.StatusGatewayTimeout) && request.GetBody != nil {
			response.Body.Close()
			return nil, fmt.Errorf("inference temporarily unavailable: HTTP %d", response.StatusCode)
		}
		return response, nil
	}, backoff.WithBackOff(delay), backoff.WithMaxTries(maxAttempts), backoff.WithMaxElapsedTime(0))
}
func agentNativeToolsUnsupported(raw []byte) bool {
	text := strings.ToLower(string(raw))
	if !strings.Contains(text, "tool") {
		return false
	}
	for _, hint := range []string{"not supported", "unsupported", "unknown parameter", "unrecognized request argument", "not allowed", "does not support"} {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}
func copyAgentProviderBody(w http.ResponseWriter, body io.Reader) error {
	if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
		return readAgentSSE(io.TeeReader(body, agentFlushingWriter{w}), func(data []byte) error {
			if string(data) == "[DONE]" {
				return nil
			}
			var event struct {
				Error json.RawMessage `json:"error"`
			}
			if json.Unmarshal(data, &event) != nil || len(event.Error) == 0 || string(event.Error) == "null" {
				return nil
			}
			message := extractAICallFailureReason(string(event.Error))
			if message == "" {
				message = "上游模型流返回错误"
			}
			return errors.New(message)
		})
	}
	b := make([]byte, 32*1024)
	for {
		n, e := body.Read(b)
		if n > 0 {
			if _, writeErr := w.Write(b[:n]); writeErr != nil {
				return writeErr
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
	}
}

type agentFlushingWriter struct{ http.ResponseWriter }

func (w agentFlushingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

// A known provider failure can release the reservation; disconnected or malformed
// responses cannot prove that the provider did not consume billable tokens.
func finalizeAgentInferenceFailure(billing *ModelBilling, err error) error {
	if IsDefiniteTextFailure(err) {
		return errors.Join(err, billing.Refund("provider reported inference failure"))
	}
	return errors.Join(err, billing.Hold("inference outcome or usage unavailable"))
}

type agentInferenceResponseWriter struct {
	http.ResponseWriter
	started bool
}

func (w *agentInferenceResponseWriter) WriteHeader(status int) {
	if !w.started {
		w.started = true
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *agentInferenceResponseWriter) Write(p []byte) (int, error) {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *agentInferenceResponseWriter) Flush() {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *agentInferenceResponseWriter) fail(status int, message string) {
	if !w.started {
		http.Error(w, message, status)
		return
	}
	if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
		payload, _ := json.Marshal(map[string]any{"error": map[string]string{"message": message}})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		w.Flush()
	}
}

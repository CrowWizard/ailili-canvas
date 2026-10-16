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
		body, e := io.ReadAll(io.LimitReader(r.Body, 24*1024*1024+1))
		if e != nil || len(body) > 24*1024*1024 {
			http.Error(w, "invalid inference input", http.StatusBadRequest)
			return
		}
		modelName := agentString(exec.Config["textModel"])
		var input map[string]any
		if json.Unmarshal(body, &input) != nil {
			http.Error(w, "invalid inference input", http.StatusBadRequest)
			return
		}
		if named := agentString(input["model"]); named != "" && named != modelName {
			http.Error(w, "model not authorized", http.StatusForbidden)
			return
		}
		if shared {
			release, err := AcquireSharedAIRequest(exec.User.ID, model.AIModelTypeText)
			if err != nil {
				status := http.StatusServiceUnavailable
				if err.Error() == "请求过于频繁，请稍后再试" {
					status = http.StatusTooManyRequests
				}
				http.Error(w, err.Error(), status)
				return
			}
			defer release()
		}
		restrictCanvasAgentToolDeclarations(input)
		if IsGeminiChannel(ch) {
			body, e = json.Marshal(input)
			if e != nil {
				http.Error(w, "invalid inference input", http.StatusBadRequest)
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
				http.Error(w, "invalid inference protocol", http.StatusBadRequest)
				return
			}
		}
		if IsGeminiChannel(ch) {
			upstreamURL = strings.TrimRight(ch.BaseURL, "/") + path
			if !strings.Contains(upstreamURL, "/v1beta/") {
				upstreamURL = strings.TrimRight(ch.BaseURL, "/") + "/v1beta/models/" + url.PathEscape(modelName) + ":generateContent"
			}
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
		upstream, e := http.NewRequestWithContext(requestCtx, http.MethodPost, upstreamURL, bytes.NewReader(body))
		if e != nil {
			http.Error(w, "invalid configured provider endpoint", http.StatusBadGateway)
			return
		}
		SetModelChannelAuthHeader(upstream, ch)
		upstream.Header.Set("Content-Type", "application/json")
		if e = PrepareStreamingTextRequest(upstream, ch, endpoint); e != nil {
			http.Error(w, "invalid streaming inference request", http.StatusBadGateway)
			return
		}
		inferenceLog := newCanvasAgentInferenceLog(exec, ch)
		inferenceLog.Start(upstream)
		started := time.Now()
		credits := 0
		charged := false
		refunded := false
		logResult := func(status int, errorText string) {
			SaveAICallLog(AICallLogInput{UserID: exec.User.ID, UserDisplayName: exec.User.DisplayName, Endpoint: "canvas-agent" + endpoint, Method: http.MethodPost, Model: modelName, ChannelID: ch.ID, ChannelName: ch.Name, RequestBody: inferenceLog.RequestBody(), ResponseBody: inferenceLog.ResponseBody(), Status: status, DurationMs: time.Since(started).Milliseconds(), Credits: credits, Error: errorText})
		}
		refund := func() {
			if charged && !refunded {
				refunded = true
				if e := RefundUserCredits(exec.User.ID, modelName, credits, endpoint); e != nil {
					logResult(http.StatusInternalServerError, "inference refund failed")
				}
			}
		}
		if shared {
			credits, e = ModelCost(modelName)
			if e != nil {
				http.Error(w, "model accounting unavailable", http.StatusServiceUnavailable)
				return
			}
			if credits > 0 {
				if e = ConsumeUserCredits(exec.User.ID, modelName, credits, endpoint); e != nil {
					http.Error(w, "insufficient credits", http.StatusPaymentRequired)
					return
				}
				charged = true
			}
		}
		resp, e := doAgentInferenceRequest(client, upstream)
		inferenceLog.Capture(resp)
		if e != nil {
			refund()
			logResult(http.StatusBadGateway, "inference transport failed")
			http.Error(w, "inference transport failed", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		rejectionBodyRead := false
		if (resp.StatusCode == 400 || resp.StatusCode == 422) && !conversion.promptTools && !IsGeminiChannel(ch) {
			rejectedBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			rejectionBodyRead = true
			_ = resp.Body.Close()
			if readErr == nil && agentNativeToolsUnsupported(rejectedBody) {
				refund()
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
					return
				}
				upstreamURL = BuildModelChannelURL(ch, endpoint)
				charged = false
				refunded = false
				started = time.Now()
				if shared && credits > 0 {
					if e = ConsumeUserCredits(exec.User.ID, modelName, credits, endpoint); e != nil {
						return
					}
					charged = true
				}
				upstream, e = http.NewRequestWithContext(requestCtx, http.MethodPost, upstreamURL, bytes.NewReader(body))
				if e != nil {
					refund()
					return
				}
				SetModelChannelAuthHeader(upstream, ch)
				upstream.Header.Set("Content-Type", "application/json")
				if e = PrepareStreamingTextRequest(upstream, ch, endpoint); e != nil {
					refund()
					return
				}
				inferenceLog.Start(upstream)
				rejectionBodyRead = false
				resp, e = doAgentInferenceRequest(client, upstream)
				inferenceLog.Capture(resp)
				if e != nil {
					refund()
					logResult(http.StatusBadGateway, "prompt fallback transport failed")
					return
				}
				defer resp.Body.Close()
			}
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if !rejectionBodyRead {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
			}
			refund()
			logResult(resp.StatusCode, "provider rejected inference")
			http.Error(w, "provider rejected inference", resp.StatusCode)
			return
		}
		if conversion.promptTools {
			for attempt := range 2 {
				if !conversion.stream {
					var raw []byte
					raw, e = ReadStreamingTextResponse(resp, ch, endpoint)
					if e == nil {
						e = writeAgentPromptResponse(w, bytes.NewReader(raw), conversion)
					}
				} else {
					e = writeAgentPromptResponse(w, resp.Body, conversion)
				}
				_ = resp.Body.Close()
				if e == nil {
					logResult(resp.StatusCode, "")
					return
				}
				var invalid *agentPromptJSONError
				if attempt > 0 || !errors.As(e, &invalid) {
					refund()
					logResult(http.StatusBadGateway, "provider protocol conversion failed")
					if !conversion.stream {
						http.Error(w, "provider protocol conversion failed", http.StatusBadGateway)
					}
					return
				}
				refund()
				logResult(http.StatusBadGateway, "invalid action JSON; one correction requested")
				body, e = agentCorrectionRequest(body, conversion.responses, invalid.Content)
				if e != nil {
					return
				}
				charged = false
				refunded = false
				started = time.Now()
				if shared && credits > 0 {
					if e = ConsumeUserCredits(exec.User.ID, modelName, credits, endpoint); e != nil {
						return
					}
					charged = true
				}
				upstream, e = http.NewRequestWithContext(requestCtx, http.MethodPost, upstreamURL, bytes.NewReader(body))
				if e != nil {
					refund()
					return
				}
				SetModelChannelAuthHeader(upstream, ch)
				upstream.Header.Set("Content-Type", "application/json")
				if e = PrepareStreamingTextRequest(upstream, ch, endpoint); e != nil {
					refund()
					return
				}
				inferenceLog.Start(upstream)
				resp, e = doAgentInferenceRequest(client, upstream)
				inferenceLog.Capture(resp)
				if e != nil {
					refund()
					logResult(http.StatusBadGateway, "correction transport failed")
					return
				}
				if resp.StatusCode < 200 || resp.StatusCode >= 300 {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
					_ = resp.Body.Close()
					refund()
					logResult(resp.StatusCode, "provider rejected correction")
					return
				}
			}
			return
		}
		if !conversion.stream {
			raw, readErr := ReadStreamingTextResponse(resp, ch, endpoint)
			if readErr != nil {
				refund()
				logResult(http.StatusBadGateway, safeAgentRuntimeError(readErr, exec.Config, ch))
				message := "provider inference response incomplete"
				var termination *textResponseTerminationError
				if errors.As(readErr, &termination) {
					message += ": " + termination.Error()
				}
				http.Error(w, message, http.StatusBadGateway)
				return
			}
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			resp.Header.Set("Content-Type", "application/json")
		}
		if conversion.responses {
			if e := writeAgentConvertedResponse(w, resp.Body, conversion); e != nil {
				refund()
				logResult(http.StatusBadGateway, "provider protocol conversion failed")
				return
			}
			logResult(resp.StatusCode, "")
			return
		}
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(resp.StatusCode)
		var copyErr error
		if conversion.stream {
			streamResponse := *resp
			streamResponse.Body = io.NopCloser(io.TeeReader(resp.Body, agentFlushingWriter{w}))
			_, copyErr = ReadStreamingTextResponse(&streamResponse, ch, endpoint)
		} else {
			copyErr = copyAgentProviderBody(w, resp.Body)
		}
		if copyErr != nil {
			refund()
			logResult(http.StatusBadGateway, safeAgentRuntimeError(copyErr, exec.Config, ch))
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

package service

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
)

const canvasAgentLogProxySecret = "provider-log-secret-do-not-record"

var canvasAgentProxyLogSink []model.AICallLog

func newCanvasAgentLogProxyFixture(t *testing.T, protocol string, extraConfig map[string]any, handler func(http.ResponseWriter, *http.Request, []byte)) (*canvasAgentProviderProxy, <-chan string) {
	t.Helper()
	aiCallLogTestMu.Lock()
	requests := make(chan string, 8)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading actual provider request: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		requests <- string(body)
		handler(w, r, body)
	}))
	previousClient, previousLogDir, previousWriter, previousLogs := safeProxyHTTPClient, config.Cfg.AILogDir, aiCallLogWriter, canvasAgentProxyLogSink
	safeProxyHTTPClient = upstream.Client()
	config.Cfg.AILogDir = t.TempDir()
	canvasAgentProxyLogSink = []model.AICallLog{}
	aiCallLogWriter = func(item model.AICallLog) error { canvasAgentProxyLogSink = append(canvasAgentProxyLogSink, item); return nil }
	t.Cleanup(func() {
		safeProxyHTTPClient = previousClient
		config.Cfg.AILogDir = previousLogDir
		aiCallLogWriter = previousWriter
		canvasAgentProxyLogSink = previousLogs
		aiCallLogTestMu.Unlock()
	})
	t.Cleanup(upstream.Close)
	cfg := map[string]any{"textModel": "log-model", "apiKey": canvasAgentLogProxySecret}
	for key, value := range extraConfig {
		cfg[key] = value
	}
	exec := &AgentExecution{RunID: "run-log-proxy", SessionID: "session-log-proxy", Config: cfg}
	channel := model.ModelChannel{ID: "byok", Name: "log-provider", Protocol: protocol, BaseURL: upstream.URL, APIKey: canvasAgentLogProxySecret}
	proxy, err := openCanvasAgentProviderProxy(context.Background(), exec, channel)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(proxy.Close)
	return proxy, requests
}

func postCanvasAgentLogProxy(t *testing.T, proxy *canvasAgentProviderProxy, body string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, proxy.URL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+proxy.Key)
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(raw)
}

func canvasAgentProxyLogs(t *testing.T, count int) []model.AICallLog {
	t.Helper()
	logs := canvasAgentDiagnosticTestLogSink
	if len(canvasAgentProxyLogSink) > len(logs) {
		logs = canvasAgentProxyLogSink
	}
	if len(logs) != count {
		t.Fatalf("expected %d persisted inference logs, got %d: %+v", count, len(logs), logs)
	}
	return logs
}

func assertCanvasAgentLogContains(t *testing.T, value string, fragments ...string) {
	t.Helper()
	compact := strings.Join(strings.Fields(value), "")
	for _, fragment := range fragments {
		if !strings.Contains(compact, strings.Join(strings.Fields(fragment), "")) {
			t.Errorf("persisted log missing %q: %s", fragment, value)
		}
	}
}

func nextCanvasAgentLoggedRequest(t *testing.T, requests <-chan string) string {
	t.Helper()
	select {
	case request := <-requests:
		return request
	default:
		t.Fatal("provider did not receive the expected inference request")
		return ""
	}
}

func TestCanvasAgentInferenceLogProxySummary(t *testing.T) {
	const summary = `{"goals":["continue"],"facts":["completed read"],"pending":[],"last_output_digest":"done","note":"logged-summary"}`
	for _, test := range []struct {
		name       string
		protocol   string
		incomplete bool
	}{
		{name: "chat summary", protocol: "openai"},
		{name: "responses summary", protocol: "responses"},
		{name: "HTTP 200 incomplete", protocol: "responses", incomplete: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			stream := ""
			if test.protocol == "responses" {
				if test.incomplete {
					stream = textSSE(`{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[],"usage":{"output_tokens":2048,"output_tokens_details":{"reasoning_tokens":2048}}}}`)
				} else {
					event, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": summary}}}}, "usage": map[string]any{"input_tokens": 17, "output_tokens": 23, "total_tokens": 40}}})
					stream = textSSE(string(event))
				}
			} else {
				event, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": summary}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 17, "completion_tokens": 23, "total_tokens": 40}})
				stream = textSSE(string(event), "[DONE]")
			}
			proxy, requests := newCanvasAgentLogProxyFixture(t, test.protocol, map[string]any{"toolCalling": false}, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, stream)
			})
			input := `{"model":"log-model","stream":false,"messages":[{"role":"user","content":"Summarize actual historical execution"}],"max_completion_tokens":2048,"reasoning_effort":"high","response_format":{"type":"json_schema","json_schema":{"name":"trajectory_summary","strict":true,"schema":{"type":"object"}}}}`
			status, body := postCanvasAgentLogProxy(t, proxy, input)
			wireRequest := nextCanvasAgentLoggedRequest(t, requests)
			log := canvasAgentProxyLogs(t, 1)[0]
			assertCanvasAgentLogContains(t, log.RequestBody, "run-log-proxy", "session-log-proxy", "log-model", `"stream":true`, "Summarize actual historical execution", "trajectory_summary")
			assertCanvasAgentLogContains(t, wireRequest, `"stream":true`, "trajectory_summary")
			if test.protocol == "responses" {
				assertCanvasAgentLogContains(t, log.RequestBody, `"max_output_tokens":2048`, `"reasoning":{"effort":"high"}`)
				assertCanvasAgentLogContains(t, wireRequest, `"max_output_tokens":2048`, `"reasoning":{"effort":"high"}`)
			} else {
				assertCanvasAgentLogContains(t, log.RequestBody, `"max_completion_tokens":2048`, `"reasoning_effort":"high"`)
				assertCanvasAgentLogContains(t, wireRequest, `"max_completion_tokens":2048`, `"reasoning_effort":"high"`)
			}
			assertCanvasAgentLogContains(t, log.ResponseBody, `"contentType":"text/event-stream"`, `"upstreamStatus":200`, fmt.Sprintf(`"bytesRead":%d`, len(stream)), `"usage"`)
			if test.incomplete {
				if status != http.StatusBadGateway || log.Status != http.StatusOK || !strings.Contains(log.Metadata, `"localHttpStatus":502`) {
					t.Fatalf("incomplete upstream 200 should fail locally: downstream=%d log=%+v body=%s", status, log, body)
				}
				assertCanvasAgentLogContains(t, log.ResponseBody, "response.incomplete", "max_output_tokens", `"reasoning_tokens":2048`)
				assertCanvasAgentLogContains(t, body, "max_output_tokens")
			} else {
				if status != http.StatusOK || log.Status != http.StatusOK {
					t.Fatalf("summary failed: downstream=%d log=%+v body=%s", status, log, body)
				}
				assertCanvasAgentLogContains(t, body, "logged-summary")
				assertCanvasAgentLogContains(t, log.ResponseBody, "logged-summary", `"total_tokens":40`)
			}
			if strings.Contains(log.RequestBody+log.ResponseBody+log.Error, canvasAgentLogProxySecret) || strings.Contains(log.RequestBody+log.ResponseBody, proxy.Key) {
				t.Fatal("credentials leaked into persisted inference log")
			}
		})
	}
}

func TestCanvasAgentInferenceLogProxyProviderErrors(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusTooManyRequests} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			providerBody := fmt.Sprintf(`{"error":{"message":"provider-diagnostic-%d","api_key":%q},"request_id":"error-request-%d"}`, status, canvasAgentLogProxySecret, status)
			proxy, _ := newCanvasAgentLogProxyFixture(t, "openai", nil, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, providerBody)
			})
			downstreamStatus, body := postCanvasAgentLogProxy(t, proxy, `{"model":"log-model","messages":[{"role":"user","content":"error-log-input"}],"max_tokens":512}`)
			if downstreamStatus != status || body != "provider rejected inference\n" {
				t.Fatalf("provider details escaped safe downstream error: status=%d body=%q", downstreamStatus, body)
			}
			log := canvasAgentProxyLogs(t, 1)[0]
			if log.Status != status {
				t.Fatalf("wrong persisted status: %+v", log)
			}
			assertCanvasAgentLogContains(t, log.RequestBody, "error-log-input", `"max_tokens":512`, `"stream":true`)
			assertCanvasAgentLogContains(t, log.ResponseBody, `"contentType":"application/json"`, fmt.Sprintf("provider-diagnostic-%d", status), fmt.Sprintf("error-request-%d", status), fmt.Sprintf(`"upstreamStatus":%d`, status), fmt.Sprintf(`"bytesRead":%d`, len(providerBody)))
			if strings.Contains(log.RequestBody+log.ResponseBody+log.Error, canvasAgentLogProxySecret) {
				t.Fatal("provider error credential was persisted")
			}
		})
	}
}

func TestCanvasAgentInferenceLogProxyBoundsErrorReads(t *testing.T) {
	providerBody := "provider-error-prefix\n" + strings.Repeat("bounded diagnostic text ", 8192) + "never-read-provider-tail"
	proxy, _ := newCanvasAgentLogProxyFixture(t, "openai", nil, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, providerBody)
	})
	status, body := postCanvasAgentLogProxy(t, proxy, `{"model":"log-model","messages":[{"role":"user","content":"bounded error"}]}`)
	if status != http.StatusUnauthorized || body != "provider rejected inference\n" {
		t.Fatalf("safe error changed: status=%d body=%q", status, body)
	}
	log := canvasAgentProxyLogs(t, 1)[0]
	assertCanvasAgentLogContains(t, log.ResponseBody, `"upstreamStatus":401`, `"bytesRead":65536`, `"eof":false`, "provider-error-prefix")
	if strings.Contains(log.ResponseBody, "never-read-provider-tail") {
		t.Fatal("error logging read beyond the 64 KiB provider-error limit")
	}
}

func TestCanvasAgentInferenceLogProxyFallbackAndCorrection(t *testing.T) {
	const nativeRejectionBody = `{"error":{"message":"native tool calling not supported","request_id":"native-rejection-only"}}`
	for _, test := range []struct {
		name        string
		correction  bool
		rejectFinal bool
	}{
		{name: "native fallback"},
		{name: "native fallback rejected", rejectFinal: true},
		{name: "JSON correction", correction: true},
		{name: "JSON correction rejected", correction: true, rejectFinal: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var attempts atomic.Int32
			cfg := map[string]any{"toolCalling": !test.correction}
			proxy, requests := newCanvasAgentLogProxyFixture(t, "openai", cfg, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
				if attempts.Add(1) == 1 {
					if !test.correction {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusBadRequest)
						_, _ = io.WriteString(w, nativeRejectionBody)
						return
					}
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, textSSE(`{"choices":[{"index":0,"delta":{"content":"{\"message\":\"invalid-correction-source\"}"},"finish_reason":"stop"}]}`, "[DONE]"))
					return
				}
				if test.rejectFinal {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = io.WriteString(w, `{"error":{"message":"second-request-rejected","request_id":"second-rejection-only"}}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, textSSE(`{"choices":[{"index":0,"delta":{"content":"{\"message\":\"second-request-completed\",\"actions\":[]}"},"finish_reason":"stop"}],"usage":{"total_tokens":31}}`, "[DONE]"))
			})
			input := `{"model":"log-model","stream":false,"messages":[{"role":"user","content":"original-tool-request"}],"max_tokens":4096,"reasoning_effort":"medium","tools":[{"type":"function","function":{"name":"canvas_actions","parameters":{"type":"object"}}}]}`
			status, body := postCanvasAgentLogProxy(t, proxy, input)
			if attempts.Load() != 2 {
				t.Fatalf("existing fallback/correction should issue exactly two requests, got %d", attempts.Load())
			}
			if !test.rejectFinal && (status != http.StatusOK || !strings.Contains(body, "second-request-completed")) {
				t.Fatalf("fallback/correction output changed: status=%d body=%s", status, body)
			}
			firstRequest, secondRequest := nextCanvasAgentLoggedRequest(t, requests), nextCanvasAgentLoggedRequest(t, requests)
			logs := canvasAgentProxyLogs(t, 2)
			for index, log := range logs {
				assertCanvasAgentLogContains(t, log.RequestBody, "run-log-proxy", "original-tool-request", `"stream":true`, `"max_tokens":4096`, `"reasoning_effort":"medium"`)
				if index == 1 && strings.Contains(log.ResponseBody, "native-rejection-only") {
					t.Fatal("fallback response log retained the rejected native response")
				}
			}
			if test.correction {
				if logs[0].Status != http.StatusOK || !strings.Contains(logs[0].Metadata, `"localHttpStatus":502`) {
					t.Fatalf("invalid action JSON lost upstream/local status distinction: %+v", logs[0])
				}
				assertCanvasAgentLogContains(t, logs[0].ResponseBody, "invalid-correction-source", `"upstreamStatus":200`)
				assertCanvasAgentLogContains(t, logs[1].RequestBody, "invalid-correction-source", "上一轮 action JSON 无效")
				assertCanvasAgentLogContains(t, secondRequest, "invalid-correction-source", "上一轮 action JSON 无效")
				if strings.Contains(logs[0].RequestBody, "上一轮 action JSON 无效") || strings.Contains(firstRequest, "上一轮 action JSON 无效") || strings.Contains(logs[1].ResponseBody, "invalid-correction-source") {
					t.Fatal("correction request/response logs were attributed to the wrong attempt")
				}
			} else {
				if logs[0].Status != http.StatusBadRequest {
					t.Fatalf("native rejection status lost: %+v", logs[0])
				}
				assertCanvasAgentLogContains(t, logs[0].RequestBody, `"tools":[`)
				assertCanvasAgentLogContains(t, firstRequest, `"tools":[`)
				assertCanvasAgentLogContains(t, logs[0].ResponseBody, "native-rejection-only", `"upstreamStatus":400`, fmt.Sprintf(`"bytesRead":%d`, len(nativeRejectionBody)))
				assertCanvasAgentLogContains(t, logs[1].RequestBody, "本渠道不支持原生 tool calling")
				assertCanvasAgentLogContains(t, secondRequest, "本渠道不支持原生 tool calling")
				if strings.Contains(logs[1].RequestBody, `"tools":[`) || strings.Contains(secondRequest, `"tools":[`) || strings.Contains(logs[0].RequestBody, "本渠道不支持原生 tool calling") {
					t.Fatal("fallback log does not describe the actual prompted request")
				}
			}
			if test.rejectFinal {
				if logs[1].Status != http.StatusTooManyRequests {
					t.Fatalf("second request rejection was not logged: %+v", logs[1])
				}
				assertCanvasAgentLogContains(t, logs[1].ResponseBody, "second-rejection-only", "second-request-rejected", `"upstreamStatus":429`)
			} else {
				if logs[1].Status != http.StatusOK {
					t.Fatalf("second request success was not logged: %+v", logs[1])
				}
				assertCanvasAgentLogContains(t, logs[1].ResponseBody, "second-request-completed", `"upstreamStatus":200`, `"total_tokens":31`, "[DONE]")
			}
		})
	}
}

func TestCanvasAgentInferenceLogProxyPreservesStreamingFlush(t *testing.T) {
	first := textSSE(`{"choices":[{"index":0,"delta":{"content":"stream-first"}}]}`)
	last := textSSE(`{"choices":[{"index":0,"delta":{"content":"-last"},"finish_reason":"stop"}],"usage":{"total_tokens":19}}`, "[DONE]")
	release := make(chan struct{})
	var releaseOnce sync.Once
	finish := func() { releaseOnce.Do(func() { close(release) }) }
	proxy, _ := newCanvasAgentLogProxyFixture(t, "openai", nil, func(w http.ResponseWriter, r *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, first)
		w.(http.Flusher).Flush()
		select {
		case <-release:
			_, _ = io.WriteString(w, last)
		case <-r.Context().Done():
		}
	})
	defer finish()
	request, err := http.NewRequest(http.MethodPost, proxy.URL+"/v1/chat/completions", strings.NewReader(`{"model":"log-model","stream":true,"messages":[{"role":"user","content":"stream input"}],"max_tokens":128}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+proxy.Key)
	type firstChunk struct {
		response *http.Response
		reader   *bufio.Reader
		body     string
		err      error
	}
	chunks := make(chan firstChunk, 1)
	go func() {
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			chunks <- firstChunk{err: err}
			return
		}
		reader := bufio.NewReader(response.Body)
		line, err := reader.ReadString('\n')
		chunks <- firstChunk{response: response, reader: reader, body: line, err: err}
	}()
	var chunk firstChunk
	select {
	case chunk = <-chunks:
		if chunk.err != nil {
			t.Fatal(chunk.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("logging delayed the first streamed event until upstream completion")
	}
	defer chunk.response.Body.Close()
	if !strings.Contains(chunk.body, "stream-first") {
		t.Fatalf("first provider event was not flushed intact: %q", chunk.body)
	}
	finish()
	rest, err := io.ReadAll(chunk.reader)
	if err != nil {
		t.Fatal(err)
	}
	if chunk.response.StatusCode != http.StatusOK || chunk.body+string(rest) != first+last {
		t.Fatalf("logging changed the live SSE body: status=%d body=%q", chunk.response.StatusCode, chunk.body+string(rest))
	}
	log := canvasAgentProxyLogs(t, 1)[0]
	assertCanvasAgentLogContains(t, log.ResponseBody, "stream-first", "-last", `"total_tokens":19`, "[DONE]")
	assertCanvasAgentLogContains(t, log.RequestBody, `"stream":true`, `"max_tokens":128`, "run-log-proxy")
}

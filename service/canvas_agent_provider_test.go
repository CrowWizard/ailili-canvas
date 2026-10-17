package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
)

func TestAgentTextContextWindowUsesRegisteredModel(t *testing.T) {
	for _, byok := range []bool{false, true} {
		for _, window := range []int{4096, 65536, 131072, 98304} {
			aiModel := model.AIModel{ModelID: "selected-model", ModelType: model.AIModelTypeText, ContextWindowTokens: window}
			got, err := agentTextContextWindow(aiModel, true, byok)
			if err != nil || got != window {
				t.Fatalf("registered model window=%d byok=%t: got=%d err=%v", window, byok, got, err)
			}
		}
	}
}

func TestAgentTextContextWindowDefaultsOnlyUnregisteredBYOK(t *testing.T) {
	got, err := agentTextContextWindow(model.AIModel{}, false, true)
	if err != nil || got != 32768 {
		t.Fatalf("unregistered BYOK budget: got=%d err=%v", got, err)
	}
	if _, err := agentTextContextWindow(model.AIModel{}, false, false); err == nil {
		t.Fatal("unregistered platform model acquired a fallback budget")
	}
	for _, byok := range []bool{false, true} {
		for _, invalid := range []model.AIModel{
			{ModelType: model.AIModelTypeImage, ContextWindowTokens: 65536},
			{ModelType: model.AIModelTypeText, ContextWindowTokens: 4095},
			{ModelType: model.AIModelTypeText, ContextWindowTokens: 0},
		} {
			if _, err := agentTextContextWindow(invalid, true, byok); err == nil {
				t.Fatalf("invalid registered model acquired a budget: model=%+v byok=%t", invalid, byok)
			}
		}
	}
}

func TestSaveAdminTextModelRejectsInvalidContextWindowBeforePersistence(t *testing.T) {
	for _, window := range []int{-1, 0, 4095} {
		input := model.AIModel{ModelID: "text-model", ModelType: model.AIModelTypeText, ContextWindowTokens: window}
		stored, err := SaveAdminAIModel(input)
		if err == nil || err.Error() != "文本模型的上下文窗口必须为不小于 4096 的整数" {
			t.Fatalf("window=%d did not fail service validation: %v", window, err)
		}
		if stored.ID != "" || stored.CreatedAt != "" || stored.UpdatedAt != "" {
			t.Fatalf("invalid window reached persistence: %+v", stored)
		}
	}
}

func TestAgentProviderStreamReportsUpstreamError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"已开始\"}}]}\r\n\r\n")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"上游模型服务暂时不可用。责任方：OpenAI。\",\"type\":\"upstream_error\"}}\r\n\r\n")
	}))
	defer upstream.Close()
	response, err := upstream.Client().Get(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	err = copyAgentProviderBody(downstream, response.Body)
	if err == nil || !strings.Contains(err.Error(), "责任方：OpenAI") {
		t.Fatalf("expected upstream stream failure despite HTTP 200, got %v", err)
	}
	if !strings.Contains(downstream.Body.String(), "已开始") || !strings.Contains(downstream.Body.String(), "upstream_error") {
		t.Fatalf("model consumer lost streamed text or error: %s", downstream.Body.String())
	}
}

func TestAgentProviderStreamPreservesSuccessfulEvents(t *testing.T) {
	stream := ": heartbeat\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"正文含 error 字样\"}}]}\n\ndata: {\"error\":null,\"choices\":[],\"usage\":{\"total_tokens\":12}}\n\ndata: [DONE]\n\n"
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", "text/event-stream")
	if err := copyAgentProviderBody(downstream, strings.NewReader(stream)); err != nil {
		t.Fatal(err)
	}
	if downstream.Body.String() != stream {
		t.Fatal("successful stream was altered")
	}
}

func TestAgentProviderStreamPreservesTransportFailure(t *testing.T) {
	failure := errors.New("connection interrupted")
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", "text/event-stream")
	if err := copyAgentProviderBody(downstream, io.MultiReader(strings.NewReader("data: {\"choices\":[]}\n\n"), agentFailedReader{failure})); !errors.Is(err, failure) {
		t.Fatalf("expected transport failure, got %v", err)
	}
}

type agentFailedReader struct{ err error }

func (r agentFailedReader) Read([]byte) (int, error) { return 0, r.err }

func TestAgentInferenceRetriesRejectedRequest(t *testing.T) {
	var attempts atomic.Int32
	const input = `{"model":"text-model","messages":[{"role":"user","content":"保留完整对白"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != input {
			t.Errorf("retry changed inference input: body=%q err=%v", body, err)
		}
		switch attempts.Add(1) {
		case 1:
			w.WriteHeader(http.StatusGatewayTimeout)
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			_, _ = io.WriteString(w, `{"result":"完整对白"}`)
		}
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doAgentInferenceRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || string(body) != `{"result":"完整对白"}` || attempts.Load() != 3 {
		t.Fatalf("retry result status=%d body=%q attempts=%d err=%v", response.StatusCode, body, attempts.Load(), err)
	}
}

func TestAgentInferenceExhaustionPreservesProviderResponse(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":"provider unavailable"}`)
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doAgentInferenceRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusBadGateway || string(body) != `{"error":"provider unavailable"}` || attempts.Load() != 3 {
		t.Fatalf("exhaustion lost final response: status=%d body=%q attempts=%d err=%v", response.StatusCode, body, attempts.Load(), err)
	}
}

func TestAgentInferenceDoesNotRetryPermanentRejections(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.WriteHeader(status)
			}))
			defer server.Close()
			request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			response, err := doAgentInferenceRequest(server.Client(), request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != status || attempts.Load() != 1 {
				t.Fatalf("permanent rejection replayed: status=%d attempts=%d", response.StatusCode, attempts.Load())
			}
		})
	}
}

func TestAgentInferenceCancellationStopsBackoff(t *testing.T) {
	var attempts atomic.Int32
	firstRequest := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			close(firstRequest)
		}
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		response, err := doAgentInferenceRequest(server.Client(), request)
		if response != nil {
			response.Body.Close()
		}
		done <- err
	}()
	select {
	case <-firstRequest:
		cancel()
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not arrive")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || attempts.Load() != 1 {
			t.Fatalf("cancelled request replayed: attempts=%d err=%v", attempts.Load(), err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not interrupt backoff")
	}
}

func TestAgentInferenceDoesNotReplayStartedStream(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"已开始\"}}]}\n\n")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"provider timeout\"}}\n\n")
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doAgentInferenceRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	err = copyAgentProviderBody(downstream, response.Body)
	if err == nil || !strings.Contains(err.Error(), "provider timeout") || !strings.Contains(downstream.Body.String(), "已开始") || attempts.Load() != 1 {
		t.Fatalf("started stream was hidden or replayed: body=%q attempts=%d err=%v", downstream.Body.String(), attempts.Load(), err)
	}
}

func TestAgentPromptCorrectionKeepsSeparateBillableUsage(t *testing.T) {
	price := model.ModelCost{Model: "text-model", Type: model.AIModelTypeText, ReserveCredits: 10, Text: &model.TextModelPrice{InputCredits: 1000000, OutputCredits: 2000000, CachedInputCredits: 250000}}
	for _, responses := range []bool{false, true} {
		mode := agentProtocolConversion{responses: responses, promptTools: true, stream: true}
		for attempt, test := range []struct {
			content               string
			input, output, cached int64
			credits               int
		}{
			{`{"message":"invalid without actions"}`, 10, 6, 4, 19},
			{`{"message":"corrected","actions":[]}`, 20, 3, 5, 23},
		} {
			var event map[string]any
			if responses {
				event = map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": test.content}}}}, "usage": map[string]any{"input_tokens": test.input, "output_tokens": test.output, "total_tokens": test.input + test.output, "input_tokens_details": map[string]any{"cached_tokens": test.cached}}}}
			} else {
				event = map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": test.content}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": test.input, "completion_tokens": test.output, "total_tokens": test.input + test.output, "prompt_tokens_details": map[string]any{"cached_tokens": test.cached}}}
			}
			encoded, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			writer := httptest.NewRecorder()
			raw, err := collectAgentPromptStream(writer, strings.NewReader(textSSE(string(encoded), "[DONE]")), responses)
			if err != nil {
				t.Fatal(err)
			}
			usage, err := ParseBillingUsage(model.AIModelTypeText, raw, "application/json")
			if err != nil || !usage.Reported || usage.InputTokens != test.input || usage.OutputTokens != test.output || usage.CachedInputTokens != test.cached {
				t.Fatalf("attempt %d lost its own canonical usage: %+v, %v", attempt, usage, err)
			}
			credits, err := CalculateModelBilling(price, model.BillingRequest{}, usage)
			if err != nil || credits != test.credits {
				t.Fatalf("attempt %d credits = %d, want %d: %v", attempt, credits, test.credits, err)
			}
			err = writeAgentConvertedResponse(writer, bytes.NewReader(raw), mode)
			var invalid *agentPromptJSONError
			if attempt == 0 && !errors.As(err, &invalid) {
				t.Fatalf("expected local invalid action JSON after successful billable inference: %v", err)
			}
			if attempt == 1 && err != nil {
				t.Fatalf("correction failed: %v", err)
			}
		}
	}
}

func TestAgentResponsesStreamCapturesAuthoritativeBillingUsage(t *testing.T) {
	stream := textSSE(
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"live"}`,
		`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":17,"output_tokens":9,"total_tokens":26,"input_tokens_details":{"cached_tokens":7},"output_tokens_details":{"reasoning_tokens":4}}}}`,
	)
	capture := NewBillingUsageCapture(model.AIModelTypeText)
	writer := httptest.NewRecorder()
	err := writeAgentConvertedResponse(writer, io.TeeReader(&textFragmentReader{data: []byte(stream)}, capture), agentProtocolConversion{responses: true, stream: true})
	if err != nil {
		t.Fatal(err)
	}
	usage, err := capture.Usage()
	if err != nil || !usage.Reported || usage.InputTokens != 17 || usage.OutputTokens != 9 || usage.CachedInputTokens != 7 || usage.TotalTokens != 26 {
		t.Fatalf("stream conversion lost final native usage or double-counted reasoning: %+v, %v", usage, err)
	}
	if !strings.Contains(writer.Body.String(), "live") || !strings.Contains(writer.Body.String(), "[DONE]") {
		t.Fatalf("capture changed the completed downstream stream: %s", writer.Body.String())
	}
}

func TestAgentInferenceBillingFailureRemainsVisibleAfterStreamStart(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := &agentInferenceResponseWriter{ResponseWriter: recorder}
	writer.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(writer, ": provider-progress\n\n")
	writer.Flush()
	writer.fail(http.StatusPaymentRequired, "inference settlement failed")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"error":{"message":"inference settlement failed"}`) {
		t.Fatalf("started stream hid the accounting failure: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

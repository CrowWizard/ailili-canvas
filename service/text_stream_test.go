package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
)

func textSSE(events ...string) string {
	var out strings.Builder
	for _, event := range events {
		fmt.Fprintf(&out, "data: %s\n\n", event)
	}
	return out.String()
}

func readTextFixture(t *testing.T, protocol, stream string) map[string]any {
	t.Helper()
	channel := model.ModelChannel{Protocol: protocol}
	endpoint := "/chat/completions"
	if protocol == "responses" {
		endpoint = "/responses"
	}
	response := &http.Response{Body: io.NopCloser(&textFragmentReader{data: []byte(stream)}), Header: make(http.Header)}
	raw, err := ReadStreamingTextResponse(response, channel, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

type textFragmentReader struct{ data []byte }

func (r *textFragmentReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	p[0] = r.data[0]
	r.data = r.data[1:]
	return 1, nil
}

func TestPrepareStreamingTextRequestPreservesPayloadAndReplay(t *testing.T) {
	for _, protocol := range []string{"openai", "responses", "gemini"} {
		t.Run(protocol, func(t *testing.T) {
			endpoint := "/chat/completions"
			if protocol == "responses" {
				endpoint = "/responses"
			}
			if protocol == "gemini" {
				endpoint = "/v1beta/models/test:generateContent"
			}
			request, err := http.NewRequest(http.MethodPost, "https://provider.example"+endpoint+"?key=preserved", strings.NewReader(`{"model":"test","stream":false,"temperature":0.25,"metadata":{"large":9007199254740993},"tools":[{"type":"function","function":{"name":"lookup"}}],"contents":[{"parts":[{"text":"reference"}]}]}`))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer test-secret")
			if err := PrepareStreamingTextRequest(request, model.ModelChannel{Protocol: protocol}, endpoint); err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(request.Body)
			if err != nil {
				t.Fatal(err)
			}
			if request.ContentLength != int64(len(body)) || request.Header.Get("Authorization") != "Bearer test-secret" || request.URL.Query().Get("key") != "preserved" {
				t.Fatal("request metadata changed")
			}
			replay, err := request.GetBody()
			if err != nil {
				t.Fatal(err)
			}
			defer replay.Close()
			replayed, err := io.ReadAll(replay)
			if err != nil || !bytes.Equal(body, replayed) {
				t.Fatal("stream request is not replayable")
			}
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			if string(payload["metadata"]) != `{"large":9007199254740993}` || string(payload["temperature"]) != "0.25" || !bytes.Contains(payload["tools"], []byte("lookup")) || !bytes.Contains(payload["contents"], []byte("reference")) {
				t.Fatalf("lost model parameters: %s", body)
			}
			if protocol == "gemini" {
				if _, ok := payload["stream"]; ok {
					t.Fatal("Gemini received unsupported stream field")
				}
				if !strings.HasSuffix(request.URL.Path, ":streamGenerateContent") || request.URL.Query().Get("alt") != "sse" {
					t.Fatal("Gemini endpoint is not streaming")
				}
			} else if string(payload["stream"]) != "true" {
				t.Fatal("upstream is not streaming")
			}
			if protocol == "openai" && string(payload["stream_options"]) != `{"include_usage":true}` {
				t.Fatal("streaming dropped usage collection")
			}
			if protocol == "responses" && payload["stream_options"] != nil {
				t.Fatal("Responses received unsupported stream_options")
			}
		})
	}
}

func TestReadStreamingChatAggregatesChoicesToolsAndUsage(t *testing.T) {
	payload := readTextFixture(t, "openai", textSSE(
		`{"id":"chat-1","model":"test","choices":[{"index":1,"delta":{"role":"assistant","content":"旁"}},{"index":0,"delta":{"role":"assistant","content":"你","reasoning_content":"想","tool_calls":[{"index":1,"id":"call-b","type":"function","function":{"name":"second","arguments":"{\"b\":"}},{"index":0,"id":"call-a","type":"function","function":{"name":"first","arguments":"{\"a\":\""}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"content":"好","reasoning_content":"清","tool_calls":[{"index":0,"function":{"arguments":"值\"}"}},{"index":1,"function":{"arguments":"2}"}}]},"finish_reason":"tool_calls"},{"index":1,"delta":{"content":"白"},"finish_reason":"stop"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":4,"completion_tokens":6,"total_tokens":10}}`, "[DONE]"))
	choices := payload["choices"].([]any)
	first := choices[0].(map[string]any)
	message := first["message"].(map[string]any)
	if len(choices) != 2 || message["content"] != "你好" || message["reasoning_content"] != "想清" || payload["object"] != "chat.completion" {
		t.Fatalf("bad aggregate: %#v", payload)
	}
	calls := message["tool_calls"].([]any)
	if len(calls) != 2 || calls[0].(map[string]any)["id"] != "call-a" || calls[0].(map[string]any)["function"].(map[string]any)["arguments"] != `{"a":"值"}` || calls[1].(map[string]any)["function"].(map[string]any)["arguments"] != `{"b":2}` {
		t.Fatalf("bad tool arguments: %#v", calls)
	}
	if payload["usage"].(map[string]any)["total_tokens"] != float64(10) || choices[1].(map[string]any)["message"].(map[string]any)["content"] != "旁白" {
		t.Fatalf("lost choices or usage: %#v", payload)
	}
}

func TestReadStreamingResponsesPreservesNativeOutput(t *testing.T) {
	payload := readTextFixture(t, "responses", textSSE(
		`{"type":"response.created","response":{"id":"resp-1","status":"in_progress","model":"test"}}`,
		`{"type":"response.output_item.added","output_index":0,"item":{"id":"msg-1","type":"message","role":"assistant","content":[]}}`,
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"你"}`,
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"好"}`,
		`{"type":"response.output_text.annotation.added","output_index":0,"content_index":0,"annotation":{"type":"url_citation","url":"https://example.com"}}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"id":"fc-2","type":"function_call","call_id":"call-2","name":"second","arguments":""}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"id":"fc-1","type":"function_call","call_id":"call-1","name":"first","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"x\":"}`,
		`{"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"y\":2}"}`,
		`{"type":"response.function_call_arguments.delta","output_index":1,"delta":"1}"}`,
		`{"type":"response.completed","response":{"id":"resp-1","status":"completed","usage":{"input_tokens":5,"output_tokens":7,"total_tokens":12}}}`))
	output := payload["output"].([]any)
	if len(output) != 3 || payload["id"] != "resp-1" || payload["model"] != "test" || payload["status"] != "completed" {
		t.Fatalf("bad native response: %#v", payload)
	}
	part := output[0].(map[string]any)["content"].([]any)[0].(map[string]any)
	if part["text"] != "你好" || len(part["annotations"].([]any)) != 1 || output[1].(map[string]any)["arguments"] != `{"x":1}` || output[2].(map[string]any)["arguments"] != `{"y":2}` || payload["usage"].(map[string]any)["total_tokens"] != float64(12) {
		t.Fatalf("lost native content: %#v", payload)
	}
}

func TestReadStreamingResponsesUsesCompletedNativeSnapshot(t *testing.T) {
	payload := readTextFixture(t, "responses", textSSE(
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"你"}`,
		`{"type":"response.completed","response":{"id":"resp-final","status":"completed","output":[{"id":"reason-1","type":"reasoning","summary":[{"type":"summary_text","text":"推理摘要"}]},{"id":"msg-1","type":"message","status":"completed","content":[{"type":"output_text","text":"你好","annotations":[]}]}],"usage":{"total_tokens":3}}}`))
	output := payload["output"].([]any)
	if len(output) != 2 || output[0].(map[string]any)["type"] != "reasoning" || output[1].(map[string]any)["content"].([]any)[0].(map[string]any)["text"] != "你好" {
		t.Fatalf("terminal snapshot was not preserved: %#v", output)
	}
}

func TestReadStreamingGeminiPreservesCandidatesPartsAndUsage(t *testing.T) {
	payload := readTextFixture(t, "gemini", textSSE(
		`{"responseId":"gem-1","modelVersion":"gemini-test","candidates":[{"index":1,"content":{"role":"model","parts":[{"text":"另"}]}},{"index":0,"content":{"role":"model","parts":[{"text":"思","thought":true},{"text":"你"}]}}]}`,
		`{"candidates":[{"index":0,"content":{"parts":[{"text":"好"},{"functionCall":{"id":"fn-1","name":"lookup","args":{"query":"完整参数","limit":2}},"thoughtSignature":"signed"}]},"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["source"]}},{"index":1,"content":{"parts":[{"text":"一条"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":4,"candidatesTokenCount":8,"totalTokenCount":12}}`))
	candidates := payload["candidates"].([]any)
	parts := candidates[0].(map[string]any)["content"].(map[string]any)["parts"].([]any)
	call := parts[2].(map[string]any)
	if len(candidates) != 2 || len(parts) != 3 || parts[0].(map[string]any)["thought"] != true || parts[1].(map[string]any)["text"] != "你好" || call["thoughtSignature"] != "signed" || call["functionCall"].(map[string]any)["args"].(map[string]any)["query"] != "完整参数" {
		t.Fatalf("lost Gemini parts: %#v", payload)
	}
	if payload["usageMetadata"].(map[string]any)["totalTokenCount"] != float64(12) || candidates[1].(map[string]any)["content"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"] != "另一条" {
		t.Fatalf("lost Gemini usage or choice: %#v", payload)
	}
}

func TestReadStreamingTextRejectsErrorsAndTruncation(t *testing.T) {
	cases := []struct {
		name, protocol, stream string
		definite               bool
	}{
		{"chat-no-done", "chat", textSSE(`{"choices":[{"delta":{"content":"partial"},"finish_reason":"stop"}]}`), false},
		{"chat-done-without-finish", "chat", textSSE(`{"choices":[{"delta":{"content":"partial"}}]}`, "[DONE]"), false},
		{"chat-unfinished-second-choice", "chat", textSSE(`{"choices":[{"index":0,"delta":{"content":"one"},"finish_reason":"stop"},{"index":1,"delta":{"content":"two"}}]}`, "[DONE]"), false},
		{"chat-invalid-tool-json", "chat", textSSE(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call","function":{"name":"lookup","arguments":"{"}}]},"finish_reason":"tool_calls"}]}`, "[DONE]"), false},
		{"chat-error", "chat", textSSE(`{"error":{"message":"secret provider failure"}}`), true},
		{"chat-filtered", "chat", textSSE(`{"choices":[{"delta":{"content":""},"finish_reason":"content_filter"}]}`, "[DONE]"), true},
		{"sse-error-event", "chat", "event: error\ndata: {\"message\":\"failure\"}\n\n", true},
		{"sse-truncated-frame", "chat", textSSE(`{"choices":[{"delta":{"content":"one"},"finish_reason":"stop"}]}`) + "data: [DONE]", false},
		{"responses-truncated", "responses", textSSE(`{"type":"response.output_text.delta","delta":"partial"}`), false},
		{"responses-failed", "responses", textSSE(`{"type":"response.failed","response":{"status":"failed"}}`), true},
		{"responses-incomplete", "responses", textSSE(`{"type":"response.incomplete","response":{"status":"incomplete"}}`), true},
		{"responses-cancelled", "responses", textSSE(`{"type":"response.cancelled","response":{"status":"cancelled"}}`), true},
		{"responses-bad-terminal", "responses", textSSE(`{"type":"response.completed","response":{"status":"incomplete","output":[]}}`), true},
		{"responses-done-only", "responses", textSSE("[DONE]"), false},
		{"gemini-truncated", "gemini", textSSE(`{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]}`), false},
		{"gemini-unfinished-second-candidate", "gemini", textSSE(`{"candidates":[{"index":0,"content":{"parts":[{"text":"one"}]},"finishReason":"STOP"},{"index":1,"content":{"parts":[{"text":"two"}]}}]}`), false},
		{"gemini-blocked-prompt", "gemini", textSSE(`{"promptFeedback":{"blockReason":"SAFETY"}}`), true},
		{"gemini-blocked-candidate", "gemini", textSSE(`{"candidates":[{"content":{"parts":[{"text":"partial"}]},"finishReason":"SAFETY"}]}`), true},
		{"gemini-unknown-finish", "gemini", textSSE(`{"candidates":[{"content":{"parts":[{"text":"partial"}]},"finishReason":"INVALID_PROTOCOL"}]}`), false},
		{"gemini-error", "gemini", textSSE(`{"error":{"code":503,"message":"unavailable"}}`), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readStreamingTextBody(strings.NewReader(tc.stream), tc.protocol, nil)
			if err == nil {
				t.Fatal("partial or failed inference was accepted")
			}
			if got := IsDefiniteTextFailure(fmt.Errorf("wrapped inference: %w", err)); got != tc.definite {
				t.Fatalf("definite provider failure = %t, want %t: %v", got, tc.definite, err)
			}
		})
	}
}

func TestReadStreamingTextPreservesProviderErrorMessage(t *testing.T) {
	_, err := readStreamingTextBody(strings.NewReader(textSSE(`{"error":{"message":"上游额度不足"}}`)), "chat", nil)
	if err == nil || !strings.Contains(err.Error(), "上游额度不足") || !IsDefiniteTextFailure(err) {
		t.Fatalf("provider error message was hidden: %v", err)
	}
}

func TestReadStreamingTextAcceptsOnlyRealCompleteJSON(t *testing.T) {
	for _, tc := range []struct{ protocol, body string }{
		{"chat", `{"id":"real-chat","choices":[{"message":{"role":"assistant","content":"complete"},"finish_reason":"stop"}],"usage":{"total_tokens":2}}`},
		{"responses", `{"id":"real-response","status":"completed","output":[],"usage":{"total_tokens":2}}`},
		{"gemini", `{"candidates":[{"content":{"parts":[{"text":"complete"}]},"finishReason":"STOP"}],"usageMetadata":{"totalTokenCount":2}}`},
	} {
		raw, err := readStreamingTextBody(strings.NewReader(tc.body), tc.protocol, nil)
		if err != nil || string(raw) != tc.body {
			t.Fatalf("real %s JSON changed: %s, %v", tc.protocol, raw, err)
		}
	}
	for _, body := range []string{`{"result":"not a completion"}`, `{"choices":[]}`, `{"error":{"message":"failure"}}`, `{"choices":[{"message":{"content":"partial"}}]}`} {
		if _, err := readStreamingTextBody(strings.NewReader(body), "chat", nil); err == nil {
			t.Fatalf("accepted invalid JSON completion: %s", body)
		}
	}
}

func TestReadStreamingTextEnforcesAggregateLimit(t *testing.T) {
	// Many individually small events must not bypass the aggregate limit.
	fragment := textSSE(`{"choices":[{"delta":{"content":"` + strings.Repeat("x", 2048) + `"}}]}`)
	body := io.MultiReader(io.LimitReader(&textRepeatedReader{fragment: []byte(fragment)}, textResponseLimit+1), strings.NewReader("data: [DONE]\n\n"))
	if _, err := readStreamingTextBody(body, "chat", nil); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("unbounded aggregate accepted: %v", err)
	}
}

type textRepeatedReader struct {
	fragment []byte
	offset   int
}

func (r *textRepeatedReader) Read(p []byte) (int, error) {
	n := copy(p, r.fragment[r.offset:])
	r.offset = (r.offset + n) % len(r.fragment)
	return n, nil
}

func TestReadStreamingTextCancellationStopsStartedBody(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, textSSE(`{"choices":[{"delta":{"content":"partial"}}]}`))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	<-started
	cancel()
	if _, err := ReadStreamingTextResponse(response, model.ModelChannel{}, "/chat/completions"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected request cancellation, got %v", err)
	}
}

func TestAgentNonstreamSummaryAggregatesUpstreamSSE(t *testing.T) {
	for _, protocol := range []string{"openai", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			channel := model.ModelChannel{Protocol: protocol}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var input map[string]any
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["stream"] != true {
					t.Errorf("summary did not request streaming: %#v, %v", input, err)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if protocol == "responses" {
					_, _ = io.WriteString(w, textSSE(`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"压缩"}`, `{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"摘要"}`, `{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}}`))
				} else {
					_, _ = io.WriteString(w, textSSE(`{"choices":[{"delta":{"content":"压缩"}}]}`, `{"choices":[{"delta":{"content":"摘要"},"finish_reason":"stop"}],"usage":{"total_tokens":5}}`, "[DONE]"))
				}
			}))
			defer server.Close()
			body, endpoint, mode, err := prepareAgentProtocolRequest(map[string]any{"model": "test", "stream": false, "messages": []any{map[string]any{"role": "user", "content": "请压缩上下文"}}}, channel, nil)
			if err != nil {
				t.Fatal(err)
			}
			request, err := http.NewRequest(http.MethodPost, server.URL+endpoint, bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if err := PrepareStreamingTextRequest(request, channel, endpoint); err != nil {
				t.Fatal(err)
			}
			response, err := doAgentInferenceRequest(server.Client(), request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			raw, err := ReadStreamingTextResponse(response, channel, endpoint)
			if err != nil {
				t.Fatal(err)
			}
			writer := httptest.NewRecorder()
			if err := writeAgentConvertedResponse(writer, bytes.NewReader(raw), mode); err != nil {
				t.Fatal(err)
			}
			var result map[string]any
			if err := json.Unmarshal(writer.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			message := result["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
			if mode.stream || writer.Header().Get("Content-Type") != "application/json" || message["content"] != "压缩摘要" || result["usage"].(map[string]any)["total_tokens"] != float64(5) {
				t.Fatalf("nonstream summary boundary changed: %#v", result)
			}
		})
	}
}

func TestAgentResponsesStreamFlushesBeforeCompletion(t *testing.T) {
	reader, upstream := io.Pipe()
	defer reader.Close()
	defer upstream.Close()
	writer := &textProgressWriter{header: make(http.Header), progressed: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- writeAgentResponsesStream(writer, reader) }()
	if _, err := io.WriteString(upstream, textSSE(`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"即时进度"}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-writer.progressed:
	case <-time.After(time.Second):
		t.Fatal("stream buffered the entire inference")
	}
	if _, err := io.WriteString(upstream, textSSE(`{"type":"response.completed","response":{"status":"completed","usage":{"total_tokens":2}}}`)); err != nil {
		t.Fatal(err)
	}
	_ = upstream.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	if err := readAgentSSE(bytes.NewReader(writer.body.Bytes()), func(raw []byte) error {
		if string(raw) == "[DONE]" {
			return nil
		}
		var chunk map[string]any
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return err
		}
		for _, rawChoice := range chunk["choices"].([]any) {
			choice := rawChoice.(map[string]any)
			delta := choice["delta"].(map[string]any)
			text.WriteString(agentRawText(delta["content"]))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if text.String() != "即时进度" {
		t.Fatalf("lost streamed content: %q", text.String())
	}
}

type textProgressWriter struct {
	header     http.Header
	body       bytes.Buffer
	progressed chan struct{}
	flushed    bool
}

func (w *textProgressWriter) Header() http.Header         { return w.header }
func (w *textProgressWriter) WriteHeader(int)             {}
func (w *textProgressWriter) Write(p []byte) (int, error) { return w.body.Write(p) }
func (w *textProgressWriter) Flush() {
	if !w.flushed {
		w.flushed = true
		close(w.progressed)
	}
}

func TestAgentPromptStreamDefersActionsUntilValidated(t *testing.T) {
	reader, upstream := io.Pipe()
	defer reader.Close()
	defer upstream.Close()
	writer := &textProgressWriter{header: make(http.Header), progressed: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		raw, err := collectAgentPromptStream(writer, reader, false)
		if err == nil {
			err = writeAgentConvertedResponse(writer, bytes.NewReader(raw), agentProtocolConversion{promptTools: true, stream: true})
		}
		done <- err
	}()
	first, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{
			"delta": map[string]any{"content": `{"message":"已安排","actions":[{"name":"create_node","arguments":{"text":"`},
		}},
	})
	if _, err := io.WriteString(upstream, textSSE(string(first))); err != nil {
		t.Fatal(err)
	}
	select {
	case <-writer.progressed:
	case <-time.After(time.Second):
		t.Fatal("prompt stream stopped reporting provider progress")
	}
	if strings.Contains(writer.body.String(), "tool_calls") || strings.Contains(writer.body.String(), "create_node") {
		t.Fatal("unvalidated action bytes reached the consumer")
	}
	last, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": `完成"}}]}`}, "finish_reason": "stop"}}, "usage": map[string]any{"total_tokens": 9}})
	if _, err := io.WriteString(upstream, textSSE(string(last), "[DONE]")); err != nil {
		t.Fatal(err)
	}
	_ = upstream.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var calls []any
	if err := readAgentSSE(bytes.NewReader(writer.body.Bytes()), func(raw []byte) error {
		if string(raw) == "[DONE]" {
			return nil
		}
		var chunk map[string]any
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return err
		}
		for _, rawChoice := range chunk["choices"].([]any) {
			delta := rawChoice.(map[string]any)["delta"].(map[string]any)
			if emitted, ok := delta["tool_calls"].([]any); ok {
				calls = append(calls, emitted...)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected one validated batch, got %#v", calls)
	}
	fn := calls[0].(map[string]any)["function"].(map[string]any)
	var batch canvasActionsInput
	if err := json.Unmarshal([]byte(fn["arguments"].(string)), &batch); err != nil {
		t.Fatal(err)
	}
	if fn["name"] != canvasAgentBatchTool || len(batch.Actions) != 1 || batch.Actions[0].Name != "create_node" || batch.Actions[0].Arguments["text"] != "完成" {
		t.Fatalf("action fragments changed: %#v", batch)
	}
}

func TestAgentPromptFallbackAndCorrectionStayStreaming(t *testing.T) {
	for _, protocol := range []string{"openai", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			channel := model.ModelChannel{Protocol: protocol}
			input := map[string]any{"model": "test", "stream": false, "messages": []any{map[string]any{"role": "user", "content": "规划"}}, "tools": []any{map[string]any{"type": "function", "function": map[string]any{"name": "lookup"}}}}
			body, endpoint, mode, err := prepareAgentProtocolRequest(input, channel, map[string]any{"toolCalling": false})
			if err != nil {
				t.Fatal(err)
			}
			if !mode.promptTools || mode.stream {
				t.Fatal("fallback changed the caller's nonstream boundary")
			}
			body, err = agentCorrectionRequest(body, mode.responses, `[]`)
			if err != nil {
				t.Fatal(err)
			}
			request, err := http.NewRequest(http.MethodPost, "https://provider.example"+endpoint, bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if err := PrepareStreamingTextRequest(request, channel, endpoint); err != nil {
				t.Fatal(err)
			}
			var corrected map[string]any
			if err := json.NewDecoder(request.Body).Decode(&corrected); err != nil {
				t.Fatal(err)
			}
			if corrected["stream"] != true || corrected["tools"] != nil {
				t.Fatalf("correction reintroduced nonstream/native tools: %#v", corrected)
			}
			var stream string
			if protocol == "responses" {
				stream = textSSE(`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"{\"message\":\"计划完成\",\"actions\":[]}"}`, `{"type":"response.completed","response":{"status":"completed","usage":{"total_tokens":3}}}`)
			} else {
				stream = textSSE(`{"choices":[{"delta":{"content":"{\"message\":\"计划完成\",\"actions\":[]}"},"finish_reason":"stop"}],"usage":{"total_tokens":3}}`, "[DONE]")
			}
			raw, err := readStreamingTextBody(strings.NewReader(stream), textStreamProtocol(channel, endpoint), nil)
			if err != nil {
				t.Fatal(err)
			}
			writer := httptest.NewRecorder()
			if err := writeAgentConvertedResponse(writer, bytes.NewReader(raw), mode); err != nil {
				t.Fatal(err)
			}
			var result map[string]any
			if err := json.Unmarshal(writer.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"] != "计划完成" || result["usage"].(map[string]any)["total_tokens"] != float64(3) {
				t.Fatalf("correction lost its complete result: %#v", result)
			}
		})
	}
}

func TestAgentTextPassthroughFlushesBeforeCompletion(t *testing.T) {
	for _, protocol := range []string{"chat", "gemini"} {
		t.Run(protocol, func(t *testing.T) {
			reader, upstream := io.Pipe()
			defer reader.Close()
			defer upstream.Close()
			writer := &textProgressWriter{header: make(http.Header), progressed: make(chan struct{})}
			done := make(chan error, 1)
			go func() {
				_, err := readStreamingTextBody(io.TeeReader(reader, agentFlushingWriter{writer}), protocol, nil)
				done <- err
			}()
			first := `{"choices":[{"delta":{"content":"即时进度"}}]}`
			last := textSSE(`{"choices":[{"delta":{},"finish_reason":"stop"}]}`, "[DONE]")
			if protocol == "gemini" {
				first = `{"candidates":[{"content":{"parts":[{"text":"即时进度"}]}}]}`
				last = textSSE(`{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"totalTokenCount":2}}`)
			}
			if _, err := io.WriteString(upstream, textSSE(first)); err != nil {
				t.Fatal(err)
			}
			select {
			case <-writer.progressed:
			case <-time.After(time.Second):
				t.Fatal("passthrough buffered the complete inference")
			}
			if _, err := io.WriteString(upstream, last); err != nil {
				t.Fatal(err)
			}
			_ = upstream.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAgentResponsesStreamPreservesInterleavedTools(t *testing.T) {
	stream := textSSE(
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","call_id":"call-b","name":"second","arguments":""}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","call_id":"call-a","name":"first","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"a\":"}`,
		`{"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"b\":2}"}`,
		`{"type":"response.function_call_arguments.done","output_index":1,"arguments":"{\"a\":1}"}`,
		`{"type":"response.function_call_arguments.done","output_index":2,"arguments":"{\"b\":2}"}`,
		`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7}}}`,
	)
	writer := httptest.NewRecorder()
	if err := writeAgentResponsesStream(writer, strings.NewReader(stream)); err != nil {
		t.Fatal(err)
	}
	payload := readTextFixture(t, "openai", writer.Body.String())
	message := payload["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	calls := message["tool_calls"].([]any)
	if len(calls) != 2 || calls[0].(map[string]any)["id"] != "call-b" || calls[0].(map[string]any)["function"].(map[string]any)["arguments"] != `{"b":2}` || calls[1].(map[string]any)["function"].(map[string]any)["arguments"] != `{"a":1}` || payload["usage"].(map[string]any)["total_tokens"] != float64(7) {
		t.Fatalf("tool stream conversion lost data: %#v", payload)
	}
}

func TestDefiniteTextFailureExcludesTransportAndMalformedJSON(t *testing.T) {
	for _, err := range []error{nil, context.Canceled, context.DeadlineExceeded, io.ErrUnexpectedEOF, errors.New("invalid text protocol")} {
		if IsDefiniteTextFailure(errors.Join(err, errors.New("billing persistence failed"))) {
			t.Fatalf("uncertain outcome became refundable: %v", err)
		}
	}
	for _, test := range []struct {
		protocol string
		body     string
		definite bool
	}{
		{"chat", `{"error":{"message":"provider rejected"}}`, true},
		{"chat", `{"choices":[{"message":{"content":"partial"}}]}`, false},
		{"responses", `{"status":"incomplete","output":[]}`, true},
		{"responses", `{"status":"unknown","output":[]}`, false},
		{"gemini", `{"promptFeedback":{"blockReason":"SAFETY"}}`, true},
		{"gemini", `{"candidates":[]}`, false},
	} {
		_, err := readStreamingTextBody(strings.NewReader(test.body), test.protocol, nil)
		if err == nil || IsDefiniteTextFailure(err) != test.definite {
			t.Errorf("%s JSON failure classification, definite=%t: %v", test.protocol, test.definite, err)
		}
	}
}

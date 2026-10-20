package service

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func billingTokensJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func billingInputCount(t *testing.T, model string, body map[string]any) int64 {
	t.Helper()
	count, err := EstimateBillingInputTokens(model, body)
	if err != nil || count <= 0 {
		t.Fatalf("input estimate = %d, %v", count, err)
	}
	return count
}

func billingOutputCount(t *testing.T, payload string) int64 {
	t.Helper()
	count, err := EstimateBillingOutputTokens("gpt-4o", []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestBillingTokenInputLanguagesAndLongText(t *testing.T) {
	for _, model := range []string{"gpt-3.5-turbo", "gpt-4-0613", "gpt-4o", "gpt-4.1", "gpt-5", "claude-local-approximation", "gemini-local-approximation"} {
		for _, text := range []string{"Hello, how are you?", "你好，请用中文解释这张画布。", strings.Repeat("a", 64*1024), strings.Repeat("中文🙂", 4096)} {
			body := map[string]any{"messages": []map[string]any{{"role": "user", "content": text}}}
			first := billingInputCount(t, model, body)
			if second := billingInputCount(t, model, body); second != first {
				t.Fatalf("non-deterministic estimate for %s: %d != %d", model, first, second)
			}
		}
	}
	if _, err := EstimateBillingInputTokens("gpt-4o", map[string]any{"model": "gpt-4o"}); err == nil {
		t.Fatal("accepted request without native text input")
	}
}

func TestBillingTokenCodecsAreReusableConcurrently(t *testing.T) {
	body := map[string]any{"input": "Concurrent English and 中文 input"}
	want := billingInputCount(t, "gpt-4o", body)
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			got, err := EstimateBillingInputTokens("gpt-4o", body)
			if err != nil || got != want {
				t.Errorf("concurrent estimate = %d, %v; want %d", got, err, want)
			}
		})
	}
	workers.Wait()
}

func TestBillingTokenInputNativeProtocolsAndTools(t *testing.T) {
	for _, body := range []map[string]any{
		{"messages": []any{map[string]any{"role": "user", "content": "查询画布"}, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "c", "function": map[string]any{"name": "lookup", "arguments": `{"query":"画布"}`}}}}, map[string]any{"role": "tool", "tool_call_id": "c", "content": "找到两个节点"}}},
		{"instructions": "请回答中文", "input": []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "input_text", "text": "查询画布"}}}, map[string]any{"type": "function_call", "call_id": "c", "name": "lookup", "arguments": `{"query":"画布"}`}, map[string]any{"type": "function_call_output", "call_id": "c", "output": "找到两个节点"}}},
		{"systemInstruction": map[string]any{"parts": []any{map[string]any{"text": "请回答中文"}}}, "contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "查询画布"}}}, map[string]any{"role": "model", "parts": []any{map[string]any{"functionCall": map[string]any{"name": "lookup", "args": map[string]any{"query": "画布"}}}}}, map[string]any{"role": "user", "parts": []any{map[string]any{"functionResponse": map[string]any{"name": "lookup", "response": map[string]any{"result": "找到两个节点"}}}}}}},
	} {
		without := billingInputCount(t, "gpt-4o", body)
		body["tools"] = []any{map[string]any{"type": "function", "function": map[string]any{"name": "lookup", "description": "查询画布节点", "parameters": map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}}}}}
		if with := billingInputCount(t, "gpt-4o", body); with <= without {
			t.Fatal("tool schema was not included in input estimate")
		}
	}
}

func TestBillingTokenMediaUsesFixedBudgets(t *testing.T) {
	for _, kind := range []string{"image_url", "input_image", "input_audio", "input_video", "input_file", "gemini-image", "gemini-audio", "gemini-video", "gemini-file"} {
		count := func(data string) int64 {
			part := map[string]any{"type": kind, "image_url": map[string]any{"url": data}, "data": data, "file_data": data}
			if strings.HasPrefix(kind, "gemini-") {
				mime := map[string]string{"gemini-image": "image/png", "gemini-audio": "audio/wav", "gemini-video": "video/mp4", "gemini-file": "application/pdf"}[kind]
				part = map[string]any{"inlineData": map[string]any{"mimeType": mime, "data": data}}
			}
			return billingInputCount(t, "gpt-4o", map[string]any{"messages": []any{map[string]any{"role": "user", "content": []any{part}}}})
		}
		if small, large := count("https://invalid.example/media"), count("data:image/png;base64,"+strings.Repeat("A", 256*1024)); small != large {
			t.Fatalf("%s media bytes affected token estimate: %d != %d", kind, small, large)
		}
	}
	low := map[string]any{"messages": []any{map[string]any{"content": []any{map[string]any{"type": "input_image", "image_url": "https://invalid.example/image", "detail": "low"}}}}}
	high := map[string]any{"messages": []any{map[string]any{"content": []any{map[string]any{"type": "input_image", "image_url": "https://invalid.example/image", "detail": "high"}}}}}
	if billingInputCount(t, "gpt-4o", low) >= billingInputCount(t, "gpt-4o", high) {
		t.Fatal("low-detail image budget was not lower")
	}
}

func TestBillingTokenOutputCompleteNativeProtocols(t *testing.T) {
	for _, payload := range []string{
		`{"choices":[{"finish_reason":"stop","message":{"content":"你好 Hello","reasoning_content":"先思考"}}]}`,
		`{"choices":[{"finish_reason":"tool_calls","message":{"content":null,"tool_calls":[{"id":"c","function":{"name":"lookup","arguments":"{\"query\":\"你好\"}"}}]}}]}`,
		`{"choices":[{"finish_reason":"function_call","message":{"function_call":{"name":"lookup","arguments":"{\"query\":\"你好\"}"}}}]}`,
		`{"status":"completed","output":[{"type":"message","status":"completed","content":[{"type":"output_text","text":"你好 Hello"}]},{"type":"reasoning","summary":[{"type":"summary_text","text":"先思考"}]},{"type":"function_call","call_id":"c","name":"lookup","arguments":"{\"query\":\"你好\"}"}]}`,
		`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"先思考","thought":true},{"text":"你好 Hello"},{"functionCall":{"name":"lookup","args":{"query":"你好"}}}]}}]}`,
	} {
		if got := billingOutputCount(t, payload); got <= 0 {
			t.Fatalf("complete output estimate = %d", got)
		}
	}
	for _, payload := range []string{
		`{"choices":[{"finish_reason":"stop","message":{"content":""}}]}`,
		`{"status":"completed","output":[]}`,
		`{"candidates":[{"finishReason":"STOP","content":{"parts":[]}}]}`,
	} {
		if got := billingOutputCount(t, payload); got != 0 {
			t.Fatalf("empty completed output estimate = %d", got)
		}
	}
}

func TestBillingTokenOutputExcludesMetadataAndJoinsText(t *testing.T) {
	plain := `{"choices":[{"finish_reason":"stop","message":{"content":"Hello世界"}}]}`
	parts := `{"choices":[{"finish_reason":"stop","message":{"content":[{"type":"text","text":"Hel"},{"type":"text","text":"lo世"},{"type":"text","text":"界"}]}}],"id":"ignored","usage":{"completion_tokens":999999},"metadata":{"text":"not generated output"}}`
	if billingOutputCount(t, plain) != billingOutputCount(t, parts) {
		t.Fatal("content fragments were not joined before tokenization")
	}
	gemini := map[string]any{"candidates": []any{map[string]any{"finishReason": "STOP", "content": map[string]any{"parts": []any{map[string]any{"text": "Hello世界", "thoughtSignature": strings.Repeat("A", 10000)}, map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": strings.Repeat("A", 10000)}}}}}}}
	got, err := EstimateBillingOutputTokens("gpt-4o", billingTokensJSON(t, gemini))
	if err != nil || got != billingOutputCount(t, plain) {
		t.Fatalf("metadata/media affected output: %d, %v", got, err)
	}
	tool := func(name string) string {
		return `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"id":"` + name + `","function":{"name":"` + name + `","arguments":"{\"x\":1}"}}]}}]}`
	}
	if billingOutputCount(t, tool("short")) != billingOutputCount(t, tool("long_tool_name_is_metadata")) {
		t.Fatal("tool ID/name was counted instead of only generated arguments")
	}
}

func TestBillingTokenOutputCountsReconstructedDeltas(t *testing.T) {
	for _, fixture := range []struct{ protocol, stream, complete string }{
		{"chat", textSSE(`{"choices":[{"index":0,"delta":{"content":"Hel"}}]}`, `{"choices":[{"index":0,"delta":{"content":"lo世界"},"finish_reason":"stop"}]}`, "[DONE]"), `{"choices":[{"finish_reason":"stop","message":{"content":"Hello世界"}}]}`},
		{"responses", textSSE(`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","content":[]}}`, `{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"Hel"}`, `{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"lo世界"}`, `{"type":"response.completed","response":{"status":"completed"}}`), `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hello世界"}]}]}`},
		{"gemini", textSSE(`{"candidates":[{"index":0,"content":{"parts":[{"text":"Hel"}]}}]}`, `{"candidates":[{"index":0,"content":{"parts":[{"text":"lo世界"}]},"finishReason":"STOP"}]}`), `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"Hello世界"}]}}]}`},
	} {
		raw, err := readStreamingTextBody(strings.NewReader(fixture.stream), fixture.protocol, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := EstimateBillingOutputTokens("gpt-4o", raw)
		if err != nil || got != billingOutputCount(t, fixture.complete) {
			t.Fatalf("%s reconstructed estimate = %d, %v", fixture.protocol, got, err)
		}
	}
}

func TestBillingTokenOutputRejectsIncompleteAndFailedResponses(t *testing.T) {
	for _, payload := range []string{
		`{`, `{}`, `{"usage":{"total_tokens":100}}`,
		`{"choices":[{"delta":{"content":"partial"},"finish_reason":"stop"}]}`,
		`{"choices":[{"message":{"content":"partial"}}]}`,
		`{"choices":[{"finish_reason":"length","message":{"content":"partial"}}]}`,
		`{"choices":[{"finish_reason":"content_filter","message":{"content":"blocked"}}]}`,
		`{"choices":[{"finish_reason":"error","message":{"content":"failed"}}]}`,
		`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"id":"c","function":{"name":"lookup","arguments":"{"}}]}}]}`,
		`{"status":"incomplete","output":[]}`, `{"status":"failed","output":[]}`,
		`{"status":"completed","output":[{}]}`,
		`{"status":"completed","output":[{"type":"message"}]}`,
		`{"status":"completed","output":[{"type":"message","status":"incomplete","content":[]}]}`,
		`{"status":"completed","output":[{"type":"function_call","call_id":"c","name":"lookup","arguments":"{"}]}`,
		`{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]}`,
		`{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"partial"}]}}]}`,
		`{"candidates":[{"finishReason":"SAFETY","content":{"parts":[]}}]}`,
		`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"functionCall":{"args":{}}}]}}]}`,
		`{"error":{"message":"failed"},"choices":[]}`,
		textSSE(`{"choices":[{"delta":{"content":"raw SSE is not complete JSON"}}]}`),
	} {
		if got, err := EstimateBillingOutputTokens("gpt-4o", []byte(payload)); err == nil || got != 0 {
			t.Fatalf("accepted incomplete/failed response: %s => %d, %v", payload, got, err)
		}
	}
}

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasInferenceLogStartReadsOnlyRequestCopy(t *testing.T) {
	payload := map[string]any{
		"model": "actual-model", "stream": true,
		"max_tokens": 4321, "max_completion_tokens": 8765, "max_output_tokens": 6543,
		"reasoning":        map[string]any{"effort": "high", "summary": "auto"},
		"reasoning_effort": "medium", "response_format": map[string]any{"type": "json_object"},
		"messages": []any{map[string]any{"role": "user", "content": "提示开头 " + strings.Repeat("正常提示词，不是媒体。 ", 14000) + " 提示结尾"}},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	live := &canvasInferenceObservedBody{reader: strings.NewReader(string(raw))}
	copyBody := &canvasInferenceObservedBody{reader: strings.NewReader(string(raw))}
	request, _ := http.NewRequest(http.MethodPost, "https://provider.example/v1/responses", live)
	request.GetBody = func() (io.ReadCloser, error) { return copyBody, nil }
	capture := newCanvasAgentInferenceLog(&AgentExecution{RunID: "run-actual", SessionID: "session-actual", Config: map[string]any{"model": "not-the-outbound-model"}}, model.ModelChannel{})
	capture.Start(request)
	if live.reads != 0 || live.closes != 0 || copyBody.reads == 0 || copyBody.closes != 1 {
		t.Fatalf("Start touched live body or failed to close copy: live=%+v copy=%+v", live, copyBody)
	}
	logged := capture.RequestBody()
	if len(logged) > aiLogRequestTextLimit || !utf8.ValidString(logged) {
		t.Fatalf("request log is not bounded UTF-8: bytes=%d valid=%v", len(logged), utf8.ValidString(logged))
	}
	header, body, found := strings.Cut(logged, "\nbody:\n")
	if !found {
		t.Fatal("request log has no separate actual body")
	}
	for _, expected := range []string{`"runId":"run-actual"`, `"sessionId":"session-actual"`, `"model":"actual-model"`, `"stream":true`, `"max_tokens":4321`, `"max_completion_tokens":8765`, `"max_output_tokens":6543`, `"reasoning":{"effort":"high","summary":"auto"}`, `"reasoning_effort":"medium"`, `"response_format":{"type":"json_object"}`} {
		if !strings.Contains(header, expected) || !strings.Contains(truncateLogText(logged, aiLogRequestTextLimit), expected) {
			t.Fatalf("diagnostic parameter lost before persistence: %s", expected)
		}
	}
	canvasInferenceRequireIncludes(t, body, "提示开头", "提示结尾", "[truncated; middle omitted]")
	consumed, err := io.ReadAll(request.Body)
	if err != nil || string(consumed) != string(raw) {
		t.Fatalf("actual outbound request changed: err=%v", err)
	}
}

func TestCanvasInferenceLogCaptureDoesNotReadAheadAndPreservesCloser(t *testing.T) {
	const raw = "data: {\"delta\":\"即时正文\"}\n\ndata: [DONE]\n\n"
	upstream := &canvasInferenceObservedBody{reader: strings.NewReader(raw), chunk: 3}
	response := &http.Response{StatusCode: 201, Header: http.Header{"Content-Type": {"text/event-stream; charset=utf-8"}}, Body: upstream}
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{})
	capture.Capture(response)
	beforeRead := capture.ResponseBody()
	if upstream.reads != 0 || upstream.closes != 0 {
		t.Fatal("Capture or ResponseBody read upstream before the consumer")
	}
	canvasInferenceRequireIncludes(t, beforeRead, `"upstreamStatus":201`, `"bytesRead":0`, `"eof":false`)
	first := make([]byte, 7)
	if _, err := io.ReadFull(response.Body, first); err != nil || string(first) != raw[:len(first)] {
		t.Fatalf("consumer's first bytes changed: %q err=%v", first, err)
	}
	reads := upstream.reads
	partial := capture.ResponseBody()
	canvasInferenceRequireIncludes(t, partial, `"bytesRead":7`, `"eof":false`)
	if upstream.reads != reads || strings.Contains(partial, "[DONE]") {
		t.Fatal("log inspection read ahead into the stream")
	}
	// Callers may replace Content-Type/body after adapting a provider response.
	// Metadata must continue to identify the original upstream response.
	response.StatusCode = http.StatusBadGateway
	response.Header.Set("Content-Type", "application/json")
	rest, err := io.ReadAll(response.Body)
	if err != nil || string(first)+string(rest) != raw {
		t.Fatalf("capture altered response bytes: err=%v", err)
	}
	if err := response.Body.Close(); err != nil || upstream.closes != 1 {
		t.Fatalf("original closer was not preserved: closes=%d err=%v", upstream.closes, err)
	}
	canvasInferenceRequireIncludes(t, capture.ResponseBody(), `"upstreamStatus":201`, `"contentType":"text/event-stream; charset=utf-8"`, fmt.Sprintf(`"bytesRead":%d`, len(raw)), `"eof":true`, "即时正文", "data: [DONE]")
}

func TestCanvasInferenceLogSplitSSECredentialsAndUsage(t *testing.T) {
	for _, chunk := range []int{1, 2, 7, 31} {
		t.Run(fmt.Sprintf("chunk_%d", chunk), func(t *testing.T) {
			const channelSecret = "channel-secret-value"
			const byokSecret = "byok-secret-value"
			const proxySecret = "run-local-proxy-secret"
			const configuredSecret = "nested-channel-secret"
			capture := newCanvasAgentInferenceLog(&AgentExecution{Config: map[string]any{
				"apiKey":        byokSecret,
				"localChannels": []model.ModelChannel{{APIKey: configuredSecret}},
			}}, model.ModelChannel{APIKey: channelSecret})
			request, _ := http.NewRequest(http.MethodPost, "https://provider.example/v1/chat/completions", strings.NewReader(`{"model":"m","stream":true,"max_tokens":8192}`))
			request.Header.Set("Authorization", "Bearer "+proxySecret)
			capture.Start(request)
			stream := ": heartbeat\r\n\r\nevent: response.output_text.delta\r\n" +
				`data: {"delta":"正常摘要正文 ` + channelSecret + " " + byokSecret + " " + proxySecret + " " + configuredSecret + `","apiKey":"event-secret","nested":{"access_token":"access-secret","password":"password-secret"},"max_tokens":8192}` + "\r\n\r\n" +
				`data: {"authorization":"Bearer unknown-auth-secret","api\u005fkey":"escaped-secret","credentials":{"private":"object-secret"},"token":123456789,"choices":[],"usage":{"total_tokens":17,"completion_tokens_details":{"reasoning_tokens":9}}}` + "\n\n" +
				"event: response.completed\n" + `data: {"type":"response.completed","response":{"status":"completed","usage":{"output_tokens":17}}}` + "\n\ndata: [DONE]\n\n"
			reader := &canvasInferenceObservedBody{reader: strings.NewReader(stream), chunk: chunk}
			response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: reader}
			capture.Capture(response)
			actual, err := io.ReadAll(response.Body)
			if err != nil || string(actual) != stream {
				t.Fatalf("SSE bytes changed for consumer: err=%v", err)
			}
			logged := capture.ResponseBody()
			canvasInferenceRequireIncludes(t, logged, "正常摘要正文", "event: response.output_text.delta", "event: response.completed", "response.completed", "[DONE]", `"max_tokens":8192`, `"reasoning_tokens":9`, `"total_tokens":17`, `"output_tokens":17`, `"upstreamStatus":200`, fmt.Sprintf(`"bytesRead":%d`, len(stream)))
			canvasInferenceRequireSecretsAbsent(t, logged, channelSecret, byokSecret, proxySecret, configuredSecret, "event-secret", "access-secret", "password-secret", "unknown-auth-secret", "escaped-secret", "object-secret", "123456789")
			if !utf8.ValidString(logged) {
				t.Fatal("split UTF-8 SSE did not produce UTF-8 log")
			}
		})
	}
}

func TestCanvasInferenceLogLargeStreamRetainsHeadAndErrorTerminal(t *testing.T) {
	stream := "event: first\ndata: {\"delta\":\"开头正文\"}\n\n" +
		strings.Repeat("data: {\"delta\":\"很长的正常摘要输出，不是媒体。\"}\n\n", 5000) +
		"event: response.incomplete\n" + `data: {"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"output_tokens":32768,"output_tokens_details":{"reasoning_tokens":30000}}}}` +
		"\n\ndata: [DONE]\n\n"
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{})
	response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: &canvasInferenceObservedBody{reader: strings.NewReader(stream), chunk: 19}}
	capture.Capture(response)
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	logged := capture.ResponseBody()
	if len(logged) > canvasInferenceLogLimit || !utf8.ValidString(logged) {
		t.Fatalf("large response log is not bounded UTF-8: bytes=%d valid=%v", len(logged), utf8.ValidString(logged))
	}
	canvasInferenceRequireIncludes(t, logged, `"truncated":true`, fmt.Sprintf(`"bytesRead":%d`, len(stream)), "event: first", "开头正文", "[truncated; middle omitted]", "event: response.incomplete", `"reason":"max_output_tokens"`, `"output_tokens":32768`, `"reasoning_tokens":30000`, "[DONE]")
}

func TestCanvasInferenceLogRemovesSecretsAtBothRetentionBoundaries(t *testing.T) {
	const secret = "KNOWN-CHANNEL-SECRET-VALUE"
	const half = canvasInferenceLogLimit / 2
	cut := len(secret) / 2
	prefix := canvasInferencePatternText(half - cut)
	suffix := canvasInferencePatternText(half - (len(secret) - cut))
	suffix = suffix[:len(suffix)-3] + "END"
	stream := prefix + secret + canvasInferencePatternText(canvasInferenceLogLimit) + secret + suffix
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{APIKey: secret})
	response := &http.Response{StatusCode: 200, Body: &canvasInferenceObservedBody{reader: strings.NewReader(stream), chunk: 5}}
	capture.Capture(response)
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	logged := capture.ResponseBody()
	canvasInferenceRequireSecretsAbsent(t, logged, secret, secret[:cut], secret[cut:])
	canvasInferenceRequireIncludes(t, logged, "[truncated; middle omitted]", "END")
}

func TestCanvasInferenceLogRedactsHugeUnknownCredentialAcrossTail(t *testing.T) {
	secret := "private-start-" + strings.Repeat("sensitive/", 12000) + "-private-end"
	stream := `data: {"access_token":"` + secret + `","credentials":{"password":"nested-secret"},"delta":"摘要保留","usage":{"total_tokens":29}}` + "\n\ndata: [DONE]\n\n"
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{})
	response := &http.Response{StatusCode: 200, Body: &canvasInferenceObservedBody{reader: strings.NewReader(stream), chunk: 11}}
	capture.Capture(response)
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	logged := capture.ResponseBody()
	canvasInferenceRequireSecretsAbsent(t, logged, "private-start", "sensitive/", "private-end", "nested-secret")
	canvasInferenceRequireIncludes(t, logged, "摘要保留", `"total_tokens":29`, "[DONE]", fmt.Sprintf(`"bytesRead":%d`, len(stream)))
}

func TestCanvasInferenceLogRequestRedactsCredentialsAndMediaNotPrompt(t *testing.T) {
	media := "data:image/png;base64," + strings.Repeat("YWJj", 3000)
	payload := map[string]any{
		"model": "actual", "max_tokens": 777, "reasoning_tokens": 333,
		"apiKey": "body-api-secret", "api_key": "body-underscore-secret",
		"nested":   []any{map[string]any{"access_token": "body-access-secret", "authorization": "body-auth-secret", "password": "body-password-secret"}},
		"messages": []any{map[string]any{"content": "正常提示词：请保留完整台词和摘要。", "image_url": media}},
	}
	raw, _ := json.Marshal(payload)
	request, _ := http.NewRequest(http.MethodPost, "https://provider.example/v1/chat/completions?key=url-secret", strings.NewReader(string(raw)))
	request.Header.Set("Authorization", "Bearer header-secret")
	request.Header.Set("Cookie", "session=cookie-secret")
	request.Header.Set("X-Trace-Private", "header-must-not-be-logged")
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{APIKey: "channel-secret"})
	capture.Start(request)
	logged := capture.RequestBody()
	canvasInferenceRequireSecretsAbsent(t, logged, "body-api-secret", "body-underscore-secret", "body-access-secret", "body-auth-secret", "body-password-secret", "url-secret", "header-secret", "cookie-secret", "header-must-not-be-logged", media, strings.Repeat("YWJj", 100))
	canvasInferenceRequireIncludes(t, logged, "正常提示词：请保留完整台词和摘要。", `"max_tokens":777`, `"reasoning_tokens":333`, "[redacted", `"stream":null`)
}

func TestCanvasInferenceLogGeminiActualTransportAndGenerationConfig(t *testing.T) {
	const raw = `{"contents":[{"parts":[{"text":"Gemini 实际提示词"}]}],"generationConfig":{"maxOutputTokens":16384,"thinkingConfig":{"thinkingBudget":12000},"responseMimeType":"application/json"}}`
	request, _ := http.NewRequest(http.MethodPost, "https://gemini.example/v1beta/models/gemini-actual:streamGenerateContent?alt=sse&key=gemini-url-secret", strings.NewReader(raw))
	capture := newCanvasAgentInferenceLog(&AgentExecution{RunID: "gemini-run", SessionID: "gemini-session", Config: map[string]any{"model": "configured-not-actual"}}, model.ModelChannel{Protocol: "gemini"})
	capture.Start(request)
	logged := capture.RequestBody()
	canvasInferenceRequireIncludes(t, logged, `"model":"gemini-actual"`, `"stream":true`, `"generationConfig":`, `"maxOutputTokens":16384`, `"thinkingBudget":12000`, `"responseMimeType":"application/json"`, `"max_tokens":null`, `"reasoning_effort":null`, "Gemini 实际提示词")
	canvasInferenceRequireSecretsAbsent(t, logged, "gemini-url-secret", "https://gemini.example", "configured-not-actual")
}

func TestCanvasInferenceLogReadFailureAndConsecutiveStart(t *testing.T) {
	capture := newCanvasAgentInferenceLog(&AgentExecution{RunID: "one-run", Config: map[string]any{}}, model.ModelChannel{APIKey: "read-error-secret"})
	first, _ := http.NewRequest(http.MethodPost, "https://provider.example/first", strings.NewReader(`{"model":"first-model","stream":true,"max_tokens":123,"messages":[{"content":"first-prompt"}]}`))
	capture.Start(first)
	failure := errors.New("upstream interrupted read-error-secret")
	response := &http.Response{StatusCode: 200, Body: io.NopCloser(io.MultiReader(strings.NewReader("data: {\"error\":{\"message\":\"provider-error-terminal\"}}\n\n"), canvasInferenceErrorReader{err: failure}))}
	capture.Capture(response)
	_, err := io.ReadAll(response.Body)
	if !errors.Is(err, failure) {
		t.Fatalf("capture changed upstream read error: %v", err)
	}
	canvasInferenceRequireIncludes(t, capture.ResponseBody(), `"upstreamStatus":200`, `"eof":false`, `"readError":`, "upstream interrupted", "provider-error-terminal")
	canvasInferenceRequireSecretsAbsent(t, capture.ResponseBody(), "read-error-secret")
	second, _ := http.NewRequest(http.MethodPost, "https://provider.example/second", strings.NewReader(`{"model":"second-model","stream":false,"max_output_tokens":456,"reasoning":{"effort":"low"},"messages":[{"content":"second-prompt"}]}`))
	capture.Start(second)
	canvasInferenceRequireIncludes(t, capture.ResponseBody(), `"received":false`, `"upstreamStatus":0`, `"bytesRead":0`)
	canvasInferenceRequireSecretsAbsent(t, capture.ResponseBody(), "provider-error-terminal", "upstream interrupted")
	canvasInferenceRequireIncludes(t, capture.RequestBody(), "second-model", "second-prompt", `"stream":false`, `"max_output_tokens":456`, `"max_tokens":null`, `"reasoning":{"effort":"low"}`)
	canvasInferenceRequireSecretsAbsent(t, capture.RequestBody(), "first-model", "first-prompt", "provider-error-terminal", `"max_tokens":123`)
	secondResponse := &http.Response{StatusCode: 422, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"second-rejection"}}`))}
	capture.Capture(secondResponse)
	_, _ = io.ReadAll(secondResponse.Body)
	canvasInferenceRequireIncludes(t, capture.ResponseBody(), `"upstreamStatus":422`, "second-rejection")
	canvasInferenceRequireSecretsAbsent(t, capture.ResponseBody(), "provider-error-terminal", "upstream interrupted")
}

func TestCanvasInferenceLogJSONAndMalformedResponseRedaction(t *testing.T) {
	const prefix = `{"max_tokens":2048,"usage":{"total_tokens":81,"completion_tokens_details":{"reasoning_tokens":55}},"api_key":"unknown-json-secret","nested":{"password":"unknown-password","authorization":"Bearer unknown-authorization"},"message":"保留摘要 configured-token`
	for _, ending := range []string{`"}`, ""} {
		t.Run(fmt.Sprintf("complete_%v", ending != ""), func(t *testing.T) {
			raw := prefix + ending
			capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{APIKey: "configured-token"})
			response := &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: &canvasInferenceObservedBody{reader: strings.NewReader(raw), chunk: 1}}
			capture.Capture(response)
			actual, err := io.ReadAll(response.Body)
			if err != nil || string(actual) != raw {
				t.Fatalf("JSON response changed: err=%v", err)
			}
			logged := capture.ResponseBody()
			canvasInferenceRequireSecretsAbsent(t, logged, "unknown-json-secret", "unknown-password", "unknown-authorization", "configured-token")
			canvasInferenceRequireIncludes(t, logged, `"upstreamStatus":400`, `"max_tokens":2048`, `"total_tokens":81`, `"reasoning_tokens":55`, "保留摘要", "[redacted]")
		})
	}
}

func TestCanvasInferenceLogMultilineSSEUsesJSONCredentialRedaction(t *testing.T) {
	const raw = "event: response.delta\r\n" +
		"data: {\"api_key\":\r\n" +
		"data: \"multiline-secret\",\"max_tokens\":1234,\r\n" +
		"data: \"usage\":{\"reasoning_tokens\":8},\"delta\":\"多行正文\"}\r\n\r\ndata: [DONE]\r\n\r\n"
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{})
	response := &http.Response{StatusCode: 200, Body: &canvasInferenceObservedBody{reader: strings.NewReader(raw), chunk: 1}}
	capture.Capture(response)
	actual, err := io.ReadAll(response.Body)
	if err != nil || string(actual) != raw {
		t.Fatalf("multiline SSE changed for consumer: err=%v", err)
	}
	canvasInferenceRequireIncludes(t, capture.ResponseBody(), "event: response.delta", "多行正文", `"max_tokens":1234`, `"reasoning_tokens":8`, "[DONE]")
	canvasInferenceRequireSecretsAbsent(t, capture.ResponseBody(), "multiline-secret")
}

func TestCanvasInferenceLogOversizedRecordContinuesCapturingTerminal(t *testing.T) {
	const prefix = "event: oversized\ndata: {\"access_token\":\""
	const suffix = "\"}\n\n"
	const terminal = "event: response.completed\ndata: {\"usage\":{\"output_tokens\":73},\"status\":\"completed\"}\n\ndata: [DONE]\n\n"
	secret := strings.Repeat("z", textResponseLimit+1)
	reader := io.MultiReader(strings.NewReader(prefix), strings.NewReader(secret), strings.NewReader(suffix), strings.NewReader(terminal))
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{})
	response := &http.Response{StatusCode: 200, Body: &canvasInferenceObservedBody{reader: reader, chunk: 4093}}
	capture.Capture(response)
	consumed, err := io.Copy(io.Discard, response.Body)
	want := int64(len(prefix) + len(secret) + len(suffix) + len(terminal))
	if err != nil || consumed != want {
		t.Fatalf("oversized capture changed consumption: bytes=%d want=%d err=%v", consumed, want, err)
	}
	logged := capture.ResponseBody()
	canvasInferenceRequireIncludes(t, logged, "[omitted record exceeding 16 MiB log buffer]", `"truncated":true`, fmt.Sprintf(`"bytesRead":%d`, want), "event: response.completed", `"output_tokens":73`, "[DONE]")
	canvasInferenceRequireSecretsAbsent(t, logged, strings.Repeat("z", 16))
	if len(logged) > canvasInferenceLogLimit || !utf8.ValidString(logged) {
		t.Fatalf("oversized record log is not bounded UTF-8: bytes=%d", len(logged))
	}
}

func TestCanvasInferenceLogSchemaFieldsAreNotCredentialValues(t *testing.T) {
	const raw = `{"model":"schema-model","stream":true,"max_tokens":2048,"apiKey":"actual-body-secret","response_format":{"type":"json_schema","json_schema":{"name":"result","schema":{"type":"object","properties":{"password":{"type":"string"},"apiKey":{"type":"string"}}}}},"text":{"format":{"type":"json_schema","schema":{"type":"object","properties":{"password":{"type":"string"},"apiKey":{"type":"string"}}}}},"generationConfig":{"maxOutputTokens":4096,"responseSchema":{"type":"OBJECT","properties":{"password":{"type":"STRING"},"apiKey":{"type":"STRING"}}}},"tools":[{"type":"function","function":{"name":"inspect","parameters":{"type":"object","properties":{"password":{"type":"string"},"apiKey":{"type":"string"}}}}}],"messages":[{"content":"string object 正常提示词，schema仅描述字段。"}]}`
	var config map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest(http.MethodPost, "https://provider.example/responses", strings.NewReader(raw))
	capture := newCanvasAgentInferenceLog(&AgentExecution{Config: config}, model.ModelChannel{})
	capture.Start(request)
	logged := capture.RequestBody()
	canvasInferenceRequireIncludes(t, logged, `"type":"string"`, `"type":"object"`, `"type":"STRING"`, `"password":{"type":"string"}`, `"apiKey":{"type":"string"}`, `"password":{"type":"STRING"}`, "string object 正常提示词，schema仅描述字段。", `"max_tokens":2048`, `"maxOutputTokens":4096`)
	canvasInferenceRequireSecretsAbsent(t, logged, "actual-body-secret")
}

func TestCanvasInferenceLogNoGetBodyDoesNotConsumeLiveRequest(t *testing.T) {
	body := &canvasInferenceObservedBody{reader: strings.NewReader("private live request")}
	request, _ := http.NewRequest(http.MethodPost, "https://provider.example", body)
	capture := newCanvasAgentInferenceLog(nil, model.ModelChannel{})
	capture.Start(request)
	if body.reads != 0 || body.closes != 0 {
		t.Fatal("missing GetBody caused capture to consume live request")
	}
	canvasInferenceRequireIncludes(t, capture.RequestBody(), "GetBody unavailable", "live body was not read")
	capture.Capture(nil)
	canvasInferenceRequireIncludes(t, capture.ResponseBody(), `"received":false`, `"upstreamStatus":0`, `"bytesRead":0`)
	capture.Start(nil)
	if capture.RequestBody() != "" {
		t.Fatal("nil Start retained previous request")
	}
	var nilCapture *canvasAgentInferenceLog
	nilCapture.Start(nil)
	nilCapture.Capture(nil)
	if nilCapture.RequestBody() != "" || nilCapture.ResponseBody() != "" {
		t.Fatal("nil capture produced content")
	}
}

type canvasInferenceObservedBody struct {
	reader io.Reader
	chunk  int
	reads  int
	closes int
}

func (body *canvasInferenceObservedBody) Read(p []byte) (int, error) {
	body.reads++
	if body.chunk > 0 && len(p) > body.chunk {
		p = p[:body.chunk]
	}
	return body.reader.Read(p)
}

func (body *canvasInferenceObservedBody) Close() error {
	body.closes++
	return nil
}

type canvasInferenceErrorReader struct{ err error }

func (reader canvasInferenceErrorReader) Read([]byte) (int, error) { return 0, reader.err }

func canvasInferenceRequireIncludes(t *testing.T, logged string, values ...string) {
	t.Helper()
	for _, value := range values {
		if !strings.Contains(logged, value) {
			t.Errorf("log missing %q", value)
		}
	}
}

func canvasInferenceRequireSecretsAbsent(t *testing.T, logged string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(logged, secret) {
			t.Errorf("log leaked forbidden value %q", secret)
		}
	}
}

func canvasInferencePatternText(length int) string {
	return strings.Repeat("x ", (length+1)/2)[:length]
}

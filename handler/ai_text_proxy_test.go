package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func TestStreamingTextAIRequestExcludesMedia(t *testing.T) {
	tests := []struct {
		name        string
		modelType   model.AIModelType
		endpoint    string
		body        string
		contentType string
		want        bool
	}{
		{name: "chat text", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"messages":[{"role":"user","content":"hi"}]}`, want: true},
		{name: "responses text", modelType: model.AIModelTypeText, endpoint: "/responses", body: `{"input":"hi","stream":false}`, want: true},
		{name: "function tool", modelType: model.AIModelTypeText, endpoint: "/responses", body: `{"tools":[{"type":"function","name":"lookup"}]}`, want: true},
		{name: "vision text", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.com/reference.png"}},{"type":"text","text":"describe"}]}]}`, want: true},
		{name: "image model", modelType: model.AIModelTypeImage, endpoint: "/responses", body: `{}`},
		{name: "video model", modelType: model.AIModelTypeVideo, endpoint: "/chat/completions", body: `{}`},
		{name: "audio model", modelType: model.AIModelTypeAudio, endpoint: "/chat/completions", body: `{}`},
		{name: "image tool", modelType: model.AIModelTypeText, endpoint: "/responses", body: `{"tools":[{"type":"image_generation"}]}`},
		{name: "selected image tool", modelType: model.AIModelTypeText, endpoint: "/responses", body: `{"tool_choice":{"type":"image_generation"}}`},
		{name: "audio modality", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"modalities":["text","audio"]}`},
		{name: "audio config", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"audio":{"format":"wav"}}`},
		{name: "null audio", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"audio":null}`, want: true},
		{name: "Gemini image", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"generationConfig":{"responseModalities":["TEXT","IMAGE"]}}`},
		{name: "Gemini audio", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{"generationConfig":{"speechConfig":{"voiceConfig":{}}}}`},
		{name: "image endpoint", modelType: model.AIModelTypeText, endpoint: "/images/generations", body: `{}`},
		{name: "speech endpoint", modelType: model.AIModelTypeText, endpoint: "/audio/speech", body: `{}`},
		{name: "multipart", modelType: model.AIModelTypeText, endpoint: "/chat/completions", body: `{}`, contentType: "multipart/form-data; boundary=test"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isStreamingTextAIRequest(test.modelType, test.endpoint, []byte(test.body), test.contentType); got != test.want {
				t.Fatalf("isStreamingTextAIRequest = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTextAIProxyStreamsUpstreamAndReturnsProtocolJSON(t *testing.T) {
	isolateTextProxyLogs(t)
	tests := []struct {
		name     string
		endpoint string
		protocol string
		stream   string
		assert   func(*testing.T, map[string]any)
	}{
		{
			name: "chat", endpoint: "/chat/completions",
			stream: "data: {\"id\":\"chat-1\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"hello\"},\"finish_reason\":null}]}\n\ndata: {\"id\":\"chat-1\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n",
			assert: func(t *testing.T, payload map[string]any) {
				choices, ok := payload["choices"].([]any)
				if !ok || len(choices) != 1 || choices[0].(map[string]any)["message"].(map[string]any)["content"] != "hello" {
					t.Fatalf("unexpected chat payload: %#v", payload)
				}
			},
		},
		{
			name: "responses", endpoint: "/responses",
			stream: "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-1\",\"object\":\"response\",\"status\":\"completed\",\"output\":[{\"id\":\"message-1\",\"type\":\"message\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"hello\",\"annotations\":[]}]}],\"usage\":{\"input_tokens\":1,\"output_tokens\":1,\"total_tokens\":2}}}\n\n",
			assert: func(t *testing.T, payload map[string]any) {
				if payload["id"] != "resp-1" || payload["status"] != "completed" || payload["output"] == nil || payload["usage"] == nil {
					t.Fatalf("unexpected Responses payload: %#v", payload)
				}
			},
		},
		{
			name: "Gemini", endpoint: "/chat/completions", protocol: "gemini",
			stream: "data: {\"candidates\":[{\"index\":0,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"hello\"}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"totalTokenCount\":2}}\n\n",
			assert: func(t *testing.T, payload map[string]any) {
				if payload["candidates"] == nil || payload["usageMetadata"] == nil {
					t.Fatalf("unexpected Gemini payload: %#v", payload)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Errorf("decode upstream request: %v", err)
				}
				if test.protocol == "gemini" {
					if !strings.HasSuffix(r.URL.Path, ":streamGenerateContent") || r.URL.Query().Get("alt") != "sse" || payload["stream"] != nil {
						t.Errorf("unexpected Gemini stream request: %s %#v", r.URL, payload)
					}
				} else if payload["stream"] != true {
					t.Errorf("upstream stream = %#v, want true", payload["stream"])
				}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, test.stream)
			}))
			defer server.Close()
			channel := model.ModelChannel{BaseURL: server.URL, Protocol: test.protocol}
			upstreamPath := test.endpoint
			if test.protocol == "gemini" {
				upstreamPath = service.GeminiModelActionPath("text-model", "generateContent")
			}
			request, err := http.NewRequest(http.MethodPost, service.BuildModelChannelURL(channel, upstreamPath), strings.NewReader(`{"model":"text-model","stream":false}`))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			if err := service.PrepareStreamingTextRequest(request, channel, upstreamPath); err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			failed := false
			copyAIResponse(recorder, request, channel, aiLogContext{Endpoint: test.endpoint, TextStream: true}, func() { failed = true })
			if failed {
				t.Fatalf("unexpected proxy failure: %s", recorder.Body.String())
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			var payload map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("response is not protocol JSON: %v: %s", err, recorder.Body.String())
			}
			test.assert(t, payload)
		})
	}
}

func TestTextAIProxyFlushesBeforeReadingNextChunk(t *testing.T) {
	isolateTextProxyLogs(t)
	first := "data: {\"id\":\"chat-1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"},\"finish_reason\":null}]}\n\n"
	last := "data: {\"id\":\"chat-1\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
	recorder := httptest.NewRecorder()
	body := &stagedAITextBody{chunks: []string{first, last}, beforeRead: func(index int) {
		if index == 1 && (!recorder.Flushed || recorder.Body.String() != first) {
			t.Errorf("first SSE chunk was not flushed before next upstream read: %q", recorder.Body.String())
		}
	}}
	response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: body}
	failed := false
	copyAITextResponse(recorder, response, model.ModelChannel{}, aiLogContext{Endpoint: "/chat/completions", ClientStream: true}, func() { failed = true })
	if failed || recorder.Body.String() != first+last {
		t.Fatalf("stream changed or failed: failed=%v body=%q", failed, recorder.Body.String())
	}
}

func TestTextAIProxyRefundsStreamingFailures(t *testing.T) {
	isolateTextProxyLogs(t)
	for _, streaming := range []bool{false, true} {
		for _, body := range []string{
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"},\"finish_reason\":null}]}\n\n",
			"data: {\"error\":{\"message\":\"upstream failed\"}}\n\n",
		} {
			recorder := httptest.NewRecorder()
			response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}
			refunds := 0
			copyAITextResponse(recorder, response, model.ModelChannel{}, aiLogContext{Endpoint: "/chat/completions", ClientStream: streaming}, func() { refunds++ })
			if refunds != 1 {
				t.Fatalf("streaming=%v refunds=%d, want 1", streaming, refunds)
			}
			if !streaming && !strings.Contains(recorder.Body.String(), `"code":1`) {
				t.Fatalf("partial response was returned as success: %s", recorder.Body.String())
			}
			if streaming && (!strings.Contains(recorder.Body.String(), `"error"`) || strings.Contains(recorder.Body.String(), "[DONE]")) {
				t.Fatalf("failed stream did not report an error: %s", recorder.Body.String())
			}
		}
	}
}

func TestTextAIProxyPreservesRequestCancellation(t *testing.T) {
	isolateTextProxyLogs(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:1/chat/completions", strings.NewReader(`{"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	failed := false
	copyAIResponse(httptest.NewRecorder(), request, model.ModelChannel{}, aiLogContext{Endpoint: "/chat/completions", TextStream: true}, func() { failed = true })
	if !failed || !errors.Is(request.Context().Err(), context.Canceled) {
		t.Fatal("canceled request was not failed and refunded")
	}
}

func isolateTextProxyLogs(t *testing.T) {
	t.Helper()
	previous := config.Cfg.AILogDir
	config.Cfg.AILogDir = t.TempDir()
	t.Cleanup(func() { config.Cfg.AILogDir = previous })
}

type stagedAITextBody struct {
	chunks     []string
	index      int
	beforeRead func(int)
}

func (body *stagedAITextBody) Read(buffer []byte) (int, error) {
	if body.beforeRead != nil {
		body.beforeRead(body.index)
	}
	if body.index == len(body.chunks) {
		return 0, io.EOF
	}
	n := copy(buffer, body.chunks[body.index])
	body.chunks[body.index] = body.chunks[body.index][n:]
	if body.chunks[body.index] == "" {
		body.index++
	}
	return n, nil
}

func (body *stagedAITextBody) Close() error { return nil }

func TestTextProviderRetriesTransientHTTPFailuresBeforeResponse(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, bytes.NewBufferString(`{"prompt":"safe text"}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doTextProviderRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || attempts != 3 {
		t.Fatalf("status=%d attempts=%d, want status=%d attempts=3", response.StatusCode, attempts, http.StatusOK)
	}
}

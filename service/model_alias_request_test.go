package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
)

func TestReplaceUpstreamModelPreservesInput(t *testing.T) {
	original := []byte(`{"model":"wan3.0-video-pro","seconds":5,"metadata":{"model":"keep"}}`)
	body, _, err := ReplaceUpstreamModel(original, "application/json", "wan3.0-video")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if json.Unmarshal(body, &fields) != nil || fields["model"] != "wan3.0-video" || fields["metadata"].(map[string]any)["model"] != "keep" || !bytes.Contains(original, []byte("wan3.0-video-pro")) {
		t.Fatalf("unexpected conversion: %s", body)
	}
	var source bytes.Buffer
	writer := multipart.NewWriter(&source)
	_ = writer.WriteField("model", "wan3.0-video-pro")
	part, _ := writer.CreateFormFile("image", "reference.png")
	_, _ = part.Write([]byte{0, 1, 2, 255})
	_ = writer.Close()
	body, contentType, err := ReplaceUpstreamModel(source.Bytes(), writer.FormDataContentType(), "wan3.0-video")
	if err != nil {
		t.Fatal(err)
	}
	_, params, _ := mime.ParseMediaType(contentType)
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	field, _ := reader.NextPart()
	value, _ := io.ReadAll(field)
	file, _ := reader.NextPart()
	data, _ := io.ReadAll(file)
	if string(value) != "wan3.0-video" || file.FileName() != "reference.png" || !bytes.Equal(data, []byte{0, 1, 2, 255}) {
		t.Fatal("multipart conversion damaged fields or file")
	}
}

func TestAliasVideoProviderURLUsesUpstreamIdentity(t *testing.T) {
	channel := model.ModelChannel{Protocol: "gemini", BaseURL: "https://example.test", Models: []string{"veo-3"}, ModelAliases: map[string]string{"veo-3": "premium-video"}}
	path, err := canvasGraphVideoProviderURL(channel, "premium-video", "operations/task", false)
	if err != nil || path == "" {
		t.Fatalf("provider URL: %s %v", path, err)
	}
}

func TestAliasVideoDispatchUsesSnapshot(t *testing.T) {
	task := model.VideoTask{Model: "premium", UpstreamModel: "agnes-video"}
	updated, _ := videoTaskDispatchUpdate(task, []byte(`{"status":"processing","url":"video_original"}`), nil, nil, true)
	if updated.UpstreamVideoID != "video_original" || updated.Model != "premium" || updated.UpstreamModel != "agnes-video" {
		t.Fatalf("video snapshot identity lost: %+v", updated)
	}
}

func TestAliasAgentProviderWireIdentity(t *testing.T) {
	for _, protocol := range []string{"openai", "responses", "gemini"} {
		t.Run(protocol, func(t *testing.T) {
			aiCallLogTestMu.Lock()
			defer aiCallLogTestMu.Unlock()
			previousClient, previousWriter := safeProxyHTTPClient, aiCallLogWriter
			var logs []model.AICallLog
			aiCallLogWriter = func(item model.AICallLog) error { logs = append(logs, item); return nil }
			defer func() { safeProxyHTTPClient, aiCallLogWriter = previousClient, previousWriter }()
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != "upstream-text" {
					t.Errorf("wire model: %+v %v", body, err)
				}
				if protocol == "gemini" && r.URL.Path != "/v1beta/models/upstream-text:streamGenerateContent" {
					t.Errorf("Gemini wire path = %s", r.URL.Path)
				}
				w.WriteHeader(http.StatusForbidden)
			}))
			defer upstream.Close()
			safeProxyHTTPClient = upstream.Client()
			exec := &AgentExecution{Config: map[string]any{"textModel": "platform-text"}}
			channel := model.ModelChannel{ID: "byok", Protocol: protocol, BaseURL: upstream.URL,
				Models: []string{"upstream-text"}, ModelAliases: map[string]string{"upstream-text": "platform-text"}}
			proxy, err := openCanvasAgentProviderProxy(context.Background(), exec, channel)
			if err != nil {
				t.Fatal(err)
			}
			defer proxy.Close()
			path := "/v1/chat/completions"
			if protocol == "gemini" {
				path = "/v1beta/models/platform-text:generateContent"
			}
			request, err := http.NewRequest(http.MethodPost, proxy.URL+path, strings.NewReader(`{"model":"platform-text","messages":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+proxy.Key)
			response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			response.Body.Close()
			if response.StatusCode != http.StatusForbidden || len(logs) != 1 {
				t.Fatalf("status=%d logs=%+v", response.StatusCode, logs)
			}
			if logs[0].Model != "platform-text" || !strings.Contains(logs[0].Metadata, "upstream-text") {
				t.Fatalf("platform/upstream log identities lost: %+v", logs[0])
			}
		})
	}
}

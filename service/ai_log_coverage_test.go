package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
)

func TestAICallLogTextIsPostgresSafeAndTruncatesAtRuneBoundary(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	SaveAICallLog(AICallLogInput{UserID: "user\x00", UserDisplayName: "用户\xff", BillingID: "billing-1", Model: "MJ", RequestBody: strings.Repeat("中", aiLogRequestTextLimit/3+1), ResponseBody: "PNG\x89\x00", Error: "failed\x00\xff"})
	item := canvasAgentDiagnosticTestLogSink[0]
	if item.BillingID != "billing-1" {
		t.Fatalf("billing ID = %q", item.BillingID)
	}
	for _, field := range []string{item.UserID, item.UserDisplayName, item.RequestBody, item.ResponseBody, item.Error} {
		if !utf8.ValidString(field) || strings.ContainsRune(field, 0) {
			t.Fatalf("unsafe PostgreSQL text: %q", field)
		}
	}
	if !strings.HasSuffix(item.RequestBody, "... [truncated]") || !strings.Contains(item.Error, `\u0000`) {
		t.Fatalf("lost truncation/NUL diagnostic: %+v", item)
	}
}

func TestCanvasMediaMultipartFailureLogsMetadataNotImageBytes(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("model", "MJ-v8.2")
	_ = form.WriteField("prompt", "test reference")
	part, err := form.CreateFormFile("image", "reference.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("\x89PNG\r\n\x00private-image-bytes"))
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"content rejected"}}`)
	}))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	_, _, _, _, err = ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{User: model.AuthUser{ID: "u", Username: "WPC"}, Channel: model.ModelChannel{ID: "agent-byok:test", BaseURL: upstream.URL, APIKey: "secret"}, BYOK: true, Model: "MJ-v8.2", Endpoint: "/images/edits", Body: body.Bytes(), ContentType: form.FormDataContentType()})
	if err == nil {
		t.Fatal("expected provider failure")
	}
	if len(canvasAgentDiagnosticTestLogSink) != 1 {
		t.Fatalf("logs=%+v", canvasAgentDiagnosticTestLogSink)
	}
	item := canvasAgentDiagnosticTestLogSink[0]
	if item.Status != 400 || item.UserDisplayName != "WPC" || strings.Contains(item.RequestBody, "private-image-bytes") || strings.ContainsRune(item.RequestBody, 0) || !utf8.ValidString(item.RequestBody) || !json.Valid([]byte(item.RequestBody)) || !strings.Contains(item.RequestBody, "reference.png") || !strings.Contains(item.RequestBody, "test reference") {
		t.Fatalf("multipart log lost metadata or retained image: %+v", item)
	}
}

func TestCanvasMediaPreparationFailureIsLoggedWithoutUpstreamStatus(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	_, _, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{User: model.AuthUser{ID: "u", Username: "WPC"}, BYOK: true, Model: "MJ", Endpoint: "/images/edits", Body: []byte("bad"), ContentType: "multipart/form-data"})
	if err == nil || len(canvasAgentDiagnosticTestLogSink) != 1 {
		t.Fatalf("err=%v logs=%+v", err, canvasAgentDiagnosticTestLogSink)
	}
	item := canvasAgentDiagnosticTestLogSink[0]
	if item.Status != 0 || item.Error == "" || item.UserDisplayName != "WPC" || !strings.Contains(item.Metadata, `"phase":"local_prepare"`) {
		t.Fatalf("wrong local failure record: %+v", item)
	}
}

func TestCanvasAgentDiagnosticUsernameFallback(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	for _, nickname := range []string{"", "昵称"} {
		exec, channel := canvasAgentDiagnosticTestExecution()
		exec.User.DisplayName, exec.User.Username = nickname, "WPC"
		logCanvasAgentRuntimeFailure(exec, channel, nil, io.ErrUnexpectedEOF)
		item := canvasAgentDiagnosticTestLogSink[len(canvasAgentDiagnosticTestLogSink)-1]
		if item.UserDisplayName != firstNonEmpty(nickname, "WPC") {
			t.Fatalf("name=%q nickname=%q", item.UserDisplayName, nickname)
		}
	}
}

func TestCanvasAgentInvalidInferenceInputLogsLocalFailure(t *testing.T) {
	proxy, requests := newCanvasAgentLogProxyFixture(t, "openai", nil, func(w http.ResponseWriter, r *http.Request, body []byte) { t.Error("invalid input reached provider") })
	status, _ := postCanvasAgentLogProxy(t, proxy, "not-json")
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d", status)
	}
	logs := canvasAgentProxyLogs(t, 1)
	if logs[0].Status != 0 || logs[0].Error == "" || !strings.Contains(logs[0].Metadata, `"upstreamRequestSent":false`) {
		t.Fatalf("local failure=%+v", logs[0])
	}
	select {
	case <-requests:
		t.Fatal("provider was called")
	default:
	}
}

func TestCanvasMediaConcurrencyFailureIsLoggedBeforeBilling(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	previous := aiConcurrencyLimits[model.AIModelTypeImage]
	aiConcurrencyLimits[model.AIModelTypeImage] = make(chan struct{}, 1)
	aiConcurrencyLimits[model.AIModelTypeImage] <- struct{}{}
	t.Cleanup(func() { aiConcurrencyLimits[model.AIModelTypeImage] = previous })
	_, status, _, billing, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{User: model.AuthUser{ID: "u", Username: "WPC"}, Model: "MJ", Endpoint: "/images/generations", Body: []byte(`{"model":"MJ"}`), ContentType: "application/json"})
	if err == nil || status != http.StatusServiceUnavailable || billing != nil || len(canvasAgentDiagnosticTestLogSink) != 1 {
		t.Fatalf("status=%d billing=%v err=%v logs=%+v", status, billing, err, canvasAgentDiagnosticTestLogSink)
	}
	item := canvasAgentDiagnosticTestLogSink[0]
	if item.Status != 0 || !strings.Contains(item.Error, "服务繁忙") || !strings.Contains(item.Metadata, `"upstreamRequestSent":false`) {
		t.Fatalf("wrong concurrency failure log: %+v", item)
	}
}

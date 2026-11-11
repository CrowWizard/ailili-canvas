package service

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func TestStorageDurationRequestPriority(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int64
	}{
		{`{"seconds":6}`, 6000}, {`{"parameters":{"duration":"6.25"}}`, 6250},
		{`{"body":{"fields":{"seconds":["8"]}}}`, 8000},
		{`{"metadata":"{\"duration\":9}"}`, 9000},
		{`{"seconds":6,"duration":7}`, 0}, {`{"seconds":-1}`, 0},
		{`{"seconds":"NaN"}`, 0}, {`{"seconds":"Inf"}`, 0}, {`{"seconds":86401}`, 0},
		{`{"seconds":null}`, 0}, {`{"prompt":"duration 6"}`, 0},
	} {
		if got := requestedMediaDuration([]byte(tc.body), "application/json"); got != tc.want {
			t.Fatalf("%s: duration=%d want=%d", tc.body, got, tc.want)
		}
	}
	var data bytes.Buffer
	writer := multipart.NewWriter(&data)
	_ = writer.WriteField("duration", "7")
	_ = writer.Close()
	if got := requestedMediaDuration(data.Bytes(), writer.FormDataContentType()); got != 7000 {
		t.Fatalf("multipart duration=%d", got)
	}
	values := []repository.StorageGenerationDuration{{DurationMs: 6300}, {RequestJSON: `{"duration":6}`}}
	if got := generationDuration(values); got.Milliseconds != 6000 || got.Source != "request" {
		t.Fatalf("requested duration did not win over measured duration: %+v", got)
	}
	values[1].RequestJSON = `{"duration":-1}`
	if got := generationDuration(values); got.Milliseconds != 6300 || got.Source != "generated" {
		t.Fatalf("automatic duration did not use generated result: %+v", got)
	}
}

func TestStorageDurationGeneratedUploadsAndCache(t *testing.T) {
	task := model.VideoTask{RequestPayload: []byte(`{"duration":6}`), RequestContentType: "application/json", Seconds: "6.4"}
	ctx := withGeneratedMediaDuration(videoTaskDurationContext(context.Background(), task), 6400)
	object := model.StorageObject{ID: "existing", MimeType: "video/mp4"}
	applyStorageDuration(ctx, &object)
	if object.DurationMs != 6000 || object.DurationSource != "request" {
		t.Fatalf("generated upload lost request duration: %+v", object)
	}
	// 缓存命中不能访问数据库或调用 FFprobe，空后台上下文即可完成。
	for range 2 {
		if got, err := storedMediaDuration(context.Background(), object); err != nil || got != 6 {
			t.Fatalf("cached duration=%v err=%v", got, err)
		}
	}
	for _, kind := range []string{"audio/wav", "image/png", "application/json"} {
		output := model.StorageObject{MimeType: kind}
		applyStorageDuration(ctx, &output)
		if (output.DurationMs > 0) != strings.HasPrefix(kind, "audio/") {
			t.Fatalf("unexpected duration on %s: %+v", kind, output)
		}
	}
	if got := withGeneratedMediaDuration(context.Background(), 86_400_001).Value(storageDurationContextKey{}); got != nil {
		t.Fatal("invalid generated duration cached")
	}
}

func TestVideoProviderReadableErrors(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"InvalidParameter: reference_video fps must be between 24 and 60", "帧率"},
		{"unsupported image codec", "格式"}, {"InvalidParameter: width is too small", "尺寸"},
		{"reference aspect ratio out of range", "宽高比"}, {"duration exceeds maximum", "时长"},
		{"InvalidParameter: https://x.example/a?ticket=t duration should be at most 15s, got 25.731s", "最长 15 秒，当前 25.731 秒"},
		{"请更换参考视频", "请更换参考视频"}, {"unknown_provider_error", "视频生成失败"},
	} {
		body, _ := json.Marshal(map[string]any{"status": "failed", "error": map[string]any{"message": tc.input}})
		parsed := MediaParseVideoTaskPayload(body, "wan3.0-video")
		if !strings.Contains(parsed.Error, tc.want) || !strings.Contains(MediaReadVideoStatusErrorMessage(body, body, model.ModelChannel{}, ""), tc.want) {
			t.Fatalf("%s: %+v", tc.input, parsed)
		}
		result := finishCanvasGraphVideo(context.Background(), repository.CanvasAttemptResult{}, parsed, nil)
		if result.Status != "failed" || !strings.Contains(result.ErrorMessage, tc.want) {
			t.Fatalf("graph lost provider hint: %+v", result)
		}
	}
	message := MediaVideoErrorMessage("读取失败 https://private.example/file?token=hidden Bearer private-token sk-private")
	for _, secret := range []string{"private.example", "private-token", "sk-private", "token=hidden"} {
		if strings.Contains(message, secret) {
			t.Fatalf("provider error leaked %q", secret)
		}
	}
	if message := MediaVideoErrorMessage("unknown https://private.example/file"); message != "视频生成失败，请稍后重试" {
		t.Fatalf("unknown English error should use a safe fallback: %s", message)
	}
	unknown := canvasGraphVideoRequestFailure(context.DeadlineExceeded, nil, true)
	if unknown.Status != "processing" || !strings.Contains(unknown.ErrorMessage, "勿重复生成") {
		t.Fatalf("uncertain submission was treated as rejected: %+v", unknown)
	}
}

func TestVideoProviderReadableHTTPRejection(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"InvalidParameter: reference video fps must be at least 24"}}`))
	}))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
		User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: "wan3.0-video",
		Channel:  model.ModelChannel{ID: "agent-byok:test", BaseURL: upstream.URL, APIKey: "fixture-secret"},
		Endpoint: "/videos", Body: []byte(`{"seconds":6}`), ContentType: "application/json",
	})
	if err == nil || status != http.StatusBadRequest || !strings.Contains(err.Error(), "帧率") {
		t.Fatalf("HTTP rejection was not translated: status=%d err=%v", status, err)
	}
}

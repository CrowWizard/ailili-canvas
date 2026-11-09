package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasMediaPreparationRetainsRejectedSeedRequest(t *testing.T) {
	for _, invalidJSON := range []bool{false, true} {
		t.Run(map[bool]string{false: "audio format", true: "JSON"}[invalidJSON], func(t *testing.T) {
			canvasAgentDiagnosticTestLogs(t)
			encoded := base64.StdEncoding.EncodeToString([]byte("private-reference-not-audio"))
			body := `{"model":"seed-audio-1.0","text_prompt":"参考@音频1","references":[{"audio_data":"` + encoded + `"}]}`
			if invalidJSON {
				body = `{"model":"seed-audio-1.0",`
			}
			_, status, _, billing, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
				User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: "seed-audio-1.0",
				Channel:  model.ModelChannel{Protocol: ModelChannelProtocolVolcengineSpeech, APIKey: "test-secret"},
				Endpoint: "/audio/speech", Body: []byte(body), ContentType: "application/json",
			})
			if err == nil || status != http.StatusBadRequest || billing != nil || len(canvasAgentDiagnosticTestLogSink) != 1 {
				t.Fatalf("status=%d billing=%v err=%v logs=%d", status, billing, err, len(canvasAgentDiagnosticTestLogSink))
			}
			item := canvasAgentDiagnosticTestLogSink[0]
			var request struct {
				Body         string `json:"body"`
				RequestStage string `json:"requestStage"`
			}
			if json.Unmarshal([]byte(item.RequestBody), &request) != nil || request.Body == "" || request.RequestStage != "received" {
				t.Fatalf("lost original request: %s", item.RequestBody)
			}
			if item.Status != 0 || !strings.Contains(item.Metadata, `"upstreamRequestSent":false`) ||
				!strings.Contains(item.ResponseBody, "local_prepare") || !strings.Contains(item.ResponseBody, item.Error) {
				t.Fatalf("incorrect failure phase: %+v", item)
			}
			all := item.RequestBody + item.ResponseBody + item.Metadata + item.Error
			for _, secret := range []string{encoded, "private-reference-not-audio", "test-secret"} {
				if strings.Contains(all, secret) {
					t.Fatal("log contains private reference or key")
				}
			}
			if !invalidJSON && (!strings.Contains(request.Body, "参考@音频1") ||
				!strings.Contains(item.Metadata, `"referenceIndex":1`) ||
				!strings.Contains(item.Metadata, `"referenceDetectedMime":"text/plain; charset=utf-8"`)) {
				t.Fatalf("lost reference diagnostics: %s", item.Metadata)
			}
		})
	}
}

func TestCanvasMediaPreparationProviderFailureRetainsSentRequest(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	requests := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"format":"mp3"`) {
			t.Error("provider did not receive prepared request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"code":45001115,"message":"speaker not found"}`)
	}))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
		User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: "seed-audio-1.0",
		Channel: model.ModelChannel{ID: "agent-byok:test", Protocol: ModelChannelProtocolVolcengineSpeech,
			BaseURL: upstream.URL, APIKey: "test-secret"},
		Endpoint: "/audio/speech", ContentType: "application/json",
		Body: []byte(`{"model":"seed-audio-1.0","text_prompt":"场景"}`),
	})
	if err == nil || status != 400 || requests != 1 || len(canvasAgentDiagnosticTestLogSink) != 1 {
		t.Fatalf("err=%v status=%d provider calls=%d", err, status, requests)
	}
	item := canvasAgentDiagnosticTestLogSink[0]
	var request struct{ Body, RequestStage string }
	if json.Unmarshal([]byte(item.RequestBody), &request) != nil || request.RequestStage != "upstream" ||
		!strings.Contains(request.Body, `"format": "mp3"`) {
		t.Fatalf("lost sent request: %s", item.RequestBody)
	}
	if !strings.Contains(item.Metadata, `"phase":"provider_response"`) ||
		!strings.Contains(item.Metadata, `"upstreamRequestSent":true`) || !strings.Contains(item.ResponseBody, "45001115") {
		t.Fatalf("provider failure incorrectly classified: %+v", item)
	}
}

func TestSeedAudioReferenceDiagnosticDoesNotRetainMimeParameters(t *testing.T) {
	err := validateSeedAudioReference(context.Background(), []byte("not audio"), "audio/wav; private=secret", 2)
	diagnostic, ok := err.(*seedAudioReferenceError)
	if !ok || diagnostic.Index != 2 || diagnostic.Bytes != 9 || diagnostic.DeclaredMime != "audio/wav" ||
		diagnostic.DetectedMime != "text/plain; charset=utf-8" || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unsafe or incomplete diagnostics: %+v", err)
	}
}

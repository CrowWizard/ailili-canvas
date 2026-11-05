package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphAudioUnknownOutcomeNeverBecomesRetryableFailure(t *testing.T) {
	for _, status := range []model.BillingStatus{model.BillingReserved, model.BillingAwaitingUsage,
		model.BillingAwaitingPayment, model.BillingSettled} {
		result := canvasGraphAudioFailure(errors.New("unknown"), &ModelBilling{Charge: model.BillingCharge{Status: status}})
		if result.Status != "processing" || result.ErrorCode != "AUDIO_RESULT_UNCONFIRMED" {
			t.Fatal("uncertain result became terminal", status, result)
		}
	}
	if result := canvasGraphAudioFailure(errors.New("rejected"), nil); result.Status != "failed" {
		t.Fatal(result)
	}
	if result := canvasGraphAudioFailure(errCanvasAudioCancelled, nil); result.Status != "cancelled" {
		t.Fatal(result)
	}
}

func TestCanvasGraphAudioBillingBindingFailureNeverDispatches(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	rejected := errors.New("billing binding unavailable")
	_, _, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
		User: model.AuthUser{ID: "owner"}, BYOK: true,
		Channel: model.ModelChannel{ID: "agent-byok:test", BaseURL: upstream.URL},
		Model:   "tts", Endpoint: "/audio/speech", Body: []byte(`{"model":"tts","input":"hello"}`),
		ContentType: "application/json", BillingReady: func(string) error { return rejected },
	})
	if !errors.Is(err, rejected) || calls != 0 {
		t.Fatal("provider called before binding", calls, err)
	}
}

func TestCanvasGraphAudioRejectsCredentialsAndKeepsThreeOutputs(t *testing.T) {
	for _, raw := range []string{`{"api_key":"private"}`, `{"nested":[{"Authorization":"private"}]}`,
		`{"nested":{"secret_access_key":"private"}}`} {
		if err := validateCanvasAudioRequest(json.RawMessage(raw)); err == nil {
			t.Fatal("credential accepted")
		}
	}
	if err := validateCanvasAudioRequest(json.RawMessage(`{"model":"tts","input":"hello"}`)); err != nil {
		t.Fatal(err)
	}
	outputs := canvasGraphAudioOutputs(CanvasAudioResult{StorageKey: "server:audio", MimeType: "audio/mpeg",
		Bytes: 123, DurationMs: 4000, OriginalDurationMs: 5000, SubtitleStorageKey: "server:subtitle",
		DownloadStorageKey: "server:download", DownloadMimeType: "audio/pcm"})
	if len(outputs) != 3 || outputs[0].StorageObjectID != "audio" || outputs[1].Role != "subtitle" ||
		outputs[2].Role != "download" || outputs[0].DurationMs != 4000 {
		t.Fatal(outputs)
	}
}

func TestCanvasGraphAudioProbesActualFileAndWrapsPCM(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Fatal("audio verification requires ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Fatal("audio verification requires ffprobe")
	}
	pcm := make([]byte, 24000*2)
	wav, mediaType, duration, err := prepareCanvasGraphAudio(context.Background(), pcm,
		"audio/pcm;rate=24000;channels=1;codec=pcm")
	if err != nil {
		t.Fatal(err)
	}
	if mediaType != "audio/wav" || !bytes.HasPrefix(wav, []byte("RIFF")) || duration != 1000 {
		t.Fatalf("unexpected PCM result: type=%s duration=%d bytes=%d", mediaType, duration, len(wav))
	}
	unchanged, mediaType, duration, err := prepareCanvasGraphAudio(context.Background(), wav, "audio/wav")
	if err != nil || !bytes.Equal(unchanged, wav) || mediaType != "audio/wav" || duration != 1000 {
		t.Fatal("playable WAV changed", mediaType, duration, err)
	}
	for _, invalid := range []struct {
		data      []byte
		mediaType string
	}{
		{[]byte("not audio"), "audio/wav"}, {nil, "audio/wav"},
		{pcm, "audio/pcm"}, {pcm, "text/plain"},
	} {
		if _, _, _, err := prepareCanvasGraphAudio(context.Background(), invalid.data, invalid.mediaType); err == nil {
			t.Fatal("invalid audio accepted", invalid.mediaType)
		}
	}
}

func TestCanvasGraphAudioRejectsCredentialKeyVariants(t *testing.T) {
	for _, raw := range []string{`{"api-key":"private"}`, `{"nested":{"access-token":"private"}}`,
		`{"secret":"private"}`, `{"credentials":{"token":"private"}}`, `null`, `[]`} {
		if validateCanvasAudioRequest(json.RawMessage(raw)) == nil {
			t.Fatal("unsafe request accepted")
		}
	}
}

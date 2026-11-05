package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestSeedAudioPromptAndRequestValidation(t *testing.T) {
	if got := BuildSeedAudioPrompt("场景", "低沉、克制"); got != "场景\n\n声音与演绎说明：\n低沉、克制" {
		t.Fatalf("prompt = %q", got)
	}
	body := []byte(`{"model":"seed-audio-1.0","text_prompt":"一声门响","audio_config":{"format":"mp3","speech_rate":0,"loudness_rate":0,"pitch_rate":0,"enable_subtitle":false},"watermark":{"aigc_watermark":false,"aigc_metadata":{"enable":false}}}`)
	encoded, config, err := prepareSeedAudioRequest(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["model"] != "seed-audio-1.0" || config.Format != "mp3" || payload["references"] != nil {
		t.Fatalf("unexpected native request: %#v", payload)
	}
}

func TestSeedAudioRequestRejectsMixedReferences(t *testing.T) {
	body := []byte(`{"model":"seed-audio-1.0","text_prompt":"场景","references":[{"speaker":"voice"},{"audio_data":"bad"}],"audio_config":{"format":"mp3"}}`)
	if _, _, err := prepareSeedAudioRequest(context.Background(), body); err == nil {
		t.Fatal("mixed speaker and audio references must be rejected")
	}
}

func TestSeedAudioChannelAuth(t *testing.T) {
	request, err := http.NewRequest(http.MethodPost, "https://openspeech.bytedance.com/api/v3/tts/create", nil)
	if err != nil {
		t.Fatal(err)
	}
	SetModelChannelAuthHeader(request, model.ModelChannel{Protocol: ModelChannelProtocolVolcengineSpeech, APIKey: "secret"})
	if request.Header.Get("X-Api-Key") != "secret" || request.Header.Get("Authorization") != "" {
		t.Fatalf("unexpected headers: %v", request.Header)
	}
}

package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestKuaiziAudioRequestConversion(t *testing.T) {
	body := []byte(`{"model":"seed-audio-1.0","text_prompt":"@音频1：大家好。\n@音频2：你好。\n\n声音与演绎说明：\n低沉","references":[{"audio_url":"https://example.com/a.wav"},{"audio_url":"https://example.com/b.wav"}],"audio_config":{"format":"pcm","speech_rate":50,"loudness_rate":0,"pitch_rate":2,"enable_subtitle":false}}`)
	encoded, config, err := prepareKuaiziAudioRequest(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Text       string              `json:"text"`
		References []map[string]string `json:"references"`
		Options    map[string]any      `json:"options"`
	}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Text != "参考录音1：大家好。\n参考录音2：你好。" {
		t.Fatalf("text = %q", payload.Text)
	}
	if len(payload.References) != 2 || payload.References[1]["audio_url"] != "https://example.com/b.wav" {
		t.Fatalf("references = %#v", payload.References)
	}
	if config.Format != "pcm" || payload.Options["format"] != "wav" || payload.Options["speed"] != 1.5 ||
		payload.Options["volume"] != 1.0 || payload.Options["pitch"] != 2.0 {
		t.Fatalf("options = %#v config = %#v", payload.Options, config)
	}
}

func TestKuaiziAudioRequestRejectsUnsupportedInput(t *testing.T) {
	cases := map[string]string{
		"no references": `{"model":"seed-audio-1.0","text_prompt":"你好","audio_config":{"format":"mp3"}}`,
		"speaker":       `{"model":"seed-audio-1.0","text_prompt":"你好","references":[{"speaker":"voice"}],"audio_config":{"format":"mp3"}}`,
		"image":         `{"model":"seed-audio-1.0","text_prompt":"你好","references":[{"image_url":"https://example.com/a.png"}],"audio_config":{"format":"mp3"}}`,
		"plain http":    `{"model":"seed-audio-1.0","text_prompt":"你好","references":[{"audio_url":"http://example.com/a.wav"}],"audio_config":{"format":"mp3"}}`,
		"bad rate":      `{"model":"seed-audio-1.0","text_prompt":"你好","references":[{"audio_url":"https://example.com/a.wav"}],"audio_config":{"format":"mp3","speech_rate":101}}`,
		"bad model":     `{"model":"other","text_prompt":"你好","references":[{"audio_url":"https://example.com/a.wav"}],"audio_config":{"format":"mp3"}}`,
		"too long":      `{"model":"seed-audio-1.0","text_prompt":"` + strings.Repeat("啊", kuaiziAudioTextMaxRunes+1) + `","references":[{"audio_url":"https://example.com/a.wav"}],"audio_config":{"format":"mp3"}}`,
	}
	for name, body := range cases {
		if _, _, err := prepareKuaiziAudioRequest(context.Background(), []byte(body)); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}

func TestKuaiziAudioChannelAndErrors(t *testing.T) {
	if !IsKuaiziChannel(model.ModelChannel{Protocol: " Kuaizi "}) || IsKuaiziChannel(model.ModelChannel{Protocol: ModelChannelProtocolVolcengineSpeech}) {
		t.Fatal("channel protocol detection is wrong")
	}
	if got := kuaiziAudioErrorMessage(40001, "insufficient wallet balance", "secret"); !strings.Contains(got, "余额不足") {
		t.Fatalf("balance message = %q", got)
	}
	if got := kuaiziAudioErrorMessage(1, "bad secret value", "secret"); strings.Contains(got, "secret") {
		t.Fatalf("api key leaked: %q", got)
	}
}

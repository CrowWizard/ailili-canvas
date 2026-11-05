package service

import "testing"

func TestUserGenerationOverrides(t *testing.T) {
	for _, test := range []struct {
		name, modelConfig, options string
		wantAudioModel             bool
	}{
		{name: "no-model-config", modelConfig: `{"videoModel":"video","imageModel":"image"}`},
		{name: "audio-model-only", modelConfig: `{"audioModel":"seed-audio-1.0"}`, wantAudioModel: true},
		{name: "audio-model-in-options", options: `{"audioModel":"seed-audio-1.0"}`, wantAudioModel: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := userGenerationOverrides(test.modelConfig, []byte(test.options))
			if got["audioModel"] != test.wantAudioModel {
				t.Fatalf("overrides = %#v, want audioModel=%t", got, test.wantAudioModel)
			}
		})
	}
}

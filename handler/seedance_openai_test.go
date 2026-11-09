package handler

import (
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestResolveAIProxyPathSeedanceUsesOpenAIVideoPaths(t *testing.T) {
	channel := model.ModelChannel{Protocol: "apimart"}
	newAPIChannel := model.ModelChannel{Protocol: "newapi"}
	for _, test := range []struct{ path, want string }{{"/videos", "/v1/videos"}, {"/videos/task-1", "/v1/videos/task-1"}, {"/videos/task-1/content", "/v1/videos/task-1/content"}} {
		if got := resolveAIProxyPath(newAPIChannel, "doubao-seedance-2-5-260628", test.path); got != test.want {
			t.Errorf("path %q = %q, want %q", test.path, got, test.want)
		}
	}
	models := []string{"seedance-2.0", "seedance-2.0-fast", "seedance-2.0-mini", "seedance-2.5"}
	for _, modelName := range models {
		t.Run(modelName, func(t *testing.T) {
			if got := resolveAIProxyPath(channel, modelName, "/videos"); got != "/videos" {
				t.Fatalf("create path = %q, want /videos", got)
			}
			if got := resolveAIProxyPath(channel, modelName, "/videos/task-1"); got != "/videos/task-1" {
				t.Fatalf("poll path = %q, want /videos/task-1", got)
			}
		})
	}
	if got := resolveAIProxyPath(channel, "kling-v2-6", "/videos"); got != "/videos/generations" {
		t.Fatalf("APIMart path = %q, want /videos/generations", got)
	}
}

func TestShouldPersistSeedanceContentAtFullProgress(t *testing.T) {
	if !shouldPersistVideoContent("seedance-2.0", parsedVideoTaskPayload{Status: "processing", Progress: 100}) {
		t.Fatal("expected Seedance content persistence at 100% progress")
	}
	if !shouldPersistVideoContent("seedance-2.0-fast", parsedVideoTaskPayload{Status: "processing", Progress: 100}) {
		t.Fatal("expected Seedance fast content persistence at 100% progress")
	}
	if shouldPersistVideoContent("seedance-2.0-mini", parsedVideoTaskPayload{Status: "processing", Progress: 99}) {
		t.Fatal("did not expect content persistence before 100% progress")
	}
}

func TestNormalizeSeedanceVideoBody(t *testing.T) {
	body, contentType, err := normalizeSeedanceVideoBody([]byte(`{"model":"old","prompt":"make a clip","seconds":8}`), "application/json", "seedance-2.5")
	if err != nil || contentType != "application/json" {
		t.Fatalf("normalize returned contentType=%q err=%v", contentType, err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got["model"] != "seedance-2.5" || got["prompt"] != "make a clip" || got["seconds"] != float64(8) {
		t.Fatalf("normalized payload = %#v", got)
	}
}

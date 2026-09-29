package handler

import (
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

func TestResolveAIProxyPathSeedanceUsesOpenAIVideoPaths(t *testing.T) {
	channel := model.ModelChannel{Protocol: "apimart"}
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

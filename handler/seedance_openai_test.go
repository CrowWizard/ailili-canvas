package handler

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestResolveAIProxyPathSeedanceUsesArkPaths(t *testing.T) {
	channel := model.ModelChannel{Protocol: "apimart"}
	for _, tc := range []struct{ path, want string }{
		{"/videos", "/doubao/api/v3/contents/generations/tasks"},
		{"/videos/task-1", "/doubao/api/v3/contents/generations/tasks/task-1"},
		{"/videos/task-1/content", "/v1/videos/task-1/content"},
	} {
		for _, proto := range []string{"openai", "newapi", "doubao", ""} {
			ch := model.ModelChannel{Protocol: proto}
			if got := resolveAIProxyPath(ch, "doubao-seedance-2-5-260628", tc.path); got != tc.want {
				t.Errorf("proto=%q path=%q got=%q want=%q", proto, tc.path, got, tc.want)
			}
		}
	}
	for _, modelName := range []string{"seedance-2.0", "seedance-2.0-fast", "seedance-2.0-mini", "seedance-2.5"} {
		t.Run(modelName, func(t *testing.T) {
			if got := resolveAIProxyPath(channel, modelName, "/videos"); got != "/videos" {
				t.Fatalf("apimart create path = %q, want /videos", got)
			}
			if got := resolveAIProxyPath(channel, modelName, "/videos/task-1"); got != "/videos/task-1" {
				t.Fatalf("apimart poll path = %q, want /videos/task-1", got)
			}
		})
	}
	if got := resolveAIProxyPath(channel, "kling-v2-6", "/videos"); got != "/videos/generations" {
		t.Fatalf("APIMart kling path = %q, want /videos/generations", got)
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



package handler

import (
	"testing"

	"github.com/CrowWizard/ailili-canvas/model"
)

func TestH32APIPaths(t *testing.T) {
	channel := model.ModelChannel{Protocol: "h32api"}
	if got := resolveAIProxyPath(channel, "MiniMax-H3", "/videos"); got != "/v1/videos?async=true" {
		t.Fatalf("create path = %q", got)
	}
	if got := resolveAIProxyPath(channel, "MiniMax-H3", "/videos/task-1"); got != "/v1/videos/task-1" {
		t.Fatalf("task path = %q", got)
	}
	if got := resolveAIProxyPath(channel, "MiniMax-H3", "/videos/task-1/content"); got != "/videos/task-1/content" {
		t.Fatalf("content path = %q", got)
	}
}

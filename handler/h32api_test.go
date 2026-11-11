package handler

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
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

func TestSeedanceNewAPIVideoPaths(t *testing.T) {
	for _, protocol := range []string{"newapi", "openai-seedance", "openai-seedance-tun"} {
		t.Run(protocol, func(t *testing.T) {
			channel := model.ModelChannel{Protocol: protocol}
			for _, test := range []struct{ input, want string }{
				{"/videos", "/v1/videos"},
				{"/videos/task-1", "/v1/videos/task-1"},
				{"/videos/task-1/content", "/v1/videos/task-1/content"},
			} {
				if got := resolveAIProxyPath(channel, "doubao-seedance-2-5-260628", test.input); got != test.want {
					t.Errorf("resolveAIProxyPath(%q) = %q, want %q", test.input, got, test.want)
				}
			}
		})
	}
}

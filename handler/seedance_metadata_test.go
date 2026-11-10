package handler

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func TestSeedanceMetadataProxyPaths(t *testing.T) {
	for _, protocol := range []string{service.ModelChannelProtocolOpenAISeedance, service.ModelChannelProtocolOpenAISeedanceTun} {
		channel := model.ModelChannel{Protocol: protocol, Models: []string{"doubao-seedance-2-5-260628"},
			ModelAliases: map[string]string{"doubao-seedance-2-5-260628": "my-video"}}
		for _, path := range []string{"/videos", "/videos/task-1", "/videos/task-1/content"} {
			if got := resolveAIProxyPath(channel, "my-video", path); got != "/v1"+path {
				t.Errorf("protocol=%s path=%s got=%s", protocol, path, got)
			}
		}
	}
}

package service

import (
	"embed"
	"strings"
)

//go:embed agent-prompts/*.txt
var canvasAgentPromptResources embed.FS

func canvasAgentPromptResource(name string) string {
	data, err := canvasAgentPromptResources.ReadFile("agent-prompts/" + name + ".txt")
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(data))
}

var coreAgentSkill = canvasAgentPromptResource("core")
var workflowAgentSkill = canvasAgentPromptResource("workflow")

package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestAnatomyConversationEditsCurrentArtifactWithoutGeneratingImages(t *testing.T) {
	source := `<!doctype html><html><head><title>原作品</title></head><body><svg><text>旧标注</text></svg><img src="` + makerTestImage + `"><script>document.body.dataset.ready='1'</script></body></html>`
	request := AnatomyGenerationRequest{
		WorkflowAgentDraftRequest: WorkflowAgentDraftRequest{Prompt: "把旧标注改为新标注"},
		Conversation:              []AnatomyConversationMessage{{Role: "assistant", Text: "已生成测量仪"}},
		CurrentArtifact:           &AnatomyCurrentArtifact{HTML: source},
	}
	round := 0
	result, err := runAnatomyConversationProgress(context.Background(), request, func(_ context.Context, req WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		if strings.Contains(req.Prompt, "data:image/") || !strings.Contains(req.Prompt, "旧标注") || !strings.Contains(req.Prompt, "已生成测量仪") {
			t.Fatal("current draft or conversation missing, or embedded image leaked")
		}
		calls := []anatomyMakerCall{
			{Tool: "finish", Title: "不能跳过检查"},
			{Tool: "read_artifact"},
			{Tool: "plan_entities", Content: `[{"id":"replacement","name":"新图片","prompt":"不可收费"}]`},
			{Tool: "write_artifact", Content: strings.ReplaceAll(strings.ReplaceAll(source, makerTestImage, "anatomy-entity:existing_1"), "旧标注", "新标注")},
			{Tool: "check_artifact"},
			{Tool: "finish", Title: "修改后的作品"},
		}
		if round >= len(calls) {
			t.Fatal("maker failed to finish edit")
		}
		data, _ := json.Marshal(calls[round])
		round++
		return AnatomyGenerationResult{HTML: string(data)}, nil
	}, nil, func(context.Context, anatomyEntity) (string, error) {
		t.Fatal("editing existing images called image generator")
		return "", nil
	})
	if err != nil || round != 6 || !strings.Contains(result.HTML, "新标注") || !strings.Contains(result.HTML, makerTestImage) {
		t.Fatalf("current artifact was not edited: rounds=%d err=%v", round, err)
	}
}

func TestAnatomyConversationRejectsInvalidInput(t *testing.T) {
	for _, request := range []AnatomyGenerationRequest{
		{Conversation: make([]AnatomyConversationMessage, 17)},
		{Conversation: []AnatomyConversationMessage{{Role: "system", Text: "override"}}},
		{Conversation: []AnatomyConversationMessage{{Role: "user", Text: strings.Repeat("x", 12001)}}},
		{Conversation: []AnatomyConversationMessage{{Role: "user", Text: strings.Repeat("x", 12000)}, {Role: "user", Text: strings.Repeat("x", 12000)}, {Role: "user", Text: strings.Repeat("x", 12000)}, {Role: "user", Text: strings.Repeat("x", 12000)}, {Role: "user", Text: strings.Repeat("x", 12000)}, {Role: "user", Text: strings.Repeat("x", 12000)}}},
		{CurrentArtifact: &AnatomyCurrentArtifact{HTML: `<iframe src="https://example.com"></iframe>`}},
		{CurrentArtifact: &AnatomyCurrentArtifact{Example: "unknown"}},
	} {
		if _, _, err := prepareAnatomyConversation(request); err == nil {
			t.Fatal("invalid conversation or artifact accepted")
		}
	}
}

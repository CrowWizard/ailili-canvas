package service

import (
	"context"
	"strings"
	"testing"
)

func TestAnatomyEntityImagesAreEmbeddedAndAllRequired(t *testing.T) {
	state := &anatomyMakerState{
		artifact: `<!doctype html><html><head><title>x</title></head><body><svg></svg><img src="anatomy-entity:meter"><script>document.body.dataset.ready='1'</script></body></html>`,
		entities: []anatomyEntity{{ID: "meter", Name: "百分表", Prompt: "精密测量仪"}},
		images:   map[string]string{"meter": makerTestImage},
	}
	output, err := state.renderEntityImages()
	if err != nil || !strings.Contains(output, makerTestImage) || strings.Contains(output, "anatomy-entity:") {
		t.Fatalf("entity image was not embedded: %v %s", err, output)
	}
	state.artifact = strings.Replace(state.artifact, `src="anatomy-entity:meter"`, `src="anatomy-entity:missing"`, 1)
	if _, err := state.renderEntityImages(); err == nil {
		t.Fatal("unknown entity placeholder accepted")
	}
}

func TestAnatomyMakerStopsAfterEntityImageFailure(t *testing.T) {
	calls := []anatomyMakerCall{
		{Tool: "read_reference", Resource: "example-dial"},
		{Tool: "read_reference", Resource: "example-desk"},
		{Tool: "read_reference", Resource: "craft"},
		{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)},
		{Tool: "plan_entities", Content: `{"entities":[{"id":"meter","name":"百分表","prompt":"精密测量仪"}],"scenes":[{"id":"s1","name":"正面","entities":["meter"]},{"id":"s2","name":"侧面","entities":["meter"]}]}`},
	}
	index, images := 0, 0
	_, err := runAnatomyMaker(context.Background(), WorkflowAgentDraftRequest{Prompt: "测量仪"}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		value := calls[index]
		index++
		return AnatomyGenerationResult{HTML: mustJSON(value)}, nil
	}, func(context.Context, anatomyEntity) (string, error) {
		images++
		return "", context.DeadlineExceeded
	})
	if err == nil || index != 5 || images != 1 || !strings.Contains(err.Error(), "未自动重试") {
		t.Fatalf("image failure was retried or hidden: index=%d images=%d err=%v", index, images, err)
	}
}

func mustJSON(value anatomyMakerCall) string {
	return `{"tool":"` + value.Tool + `","resource":"` + value.Resource + `","content":` + `"` + strings.ReplaceAll(strings.ReplaceAll(value.Content, `\`, `\\`), `"`, `\"`) + `"}`
}

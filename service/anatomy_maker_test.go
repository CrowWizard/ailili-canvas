package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const makerTestHTML = `<!doctype html><html lang="zh"><head><title>请求工作台</title><style>body{margin:0}</style></head><body><svg viewBox="0 0 200 100"><text>浏览器</text></svg><img src="anatomy-entity:meter"><button onclick="step()">下一步</button><script>function step(){document.body.dataset.step='1'}</script></body></html>`
const makerTestImage = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestAnatomyMakerCallAcceptsArrayContent(t *testing.T) {
	var call anatomyMakerCall
	if err := json.Unmarshal([]byte(`{"tool":"plan_entities","content":[{"id":"shop","name":"鞋油作坊","prompt":"老式作坊"}]}`), &call); err != nil {
		t.Fatal(err)
	}
	state := &anatomyMakerState{design: "已规划"}
	if _, _, err := state.execute(call); err != nil {
		t.Fatal(err)
	}
	if len(state.entities) != 1 || state.entities[0].Name != "鞋油作坊" {
		t.Fatalf("array tool content was not decoded: %+v", state.entities)
	}
}
func TestAnatomyMakerTools(t *testing.T) {
	s := &anatomyMakerState{}
	for _, tool := range []string{"finish", "write_artifact", "design", "check_artifact"} {
		if _, _, err := s.execute(anatomyMakerCall{Tool: tool, Content: makerTestHTML}); err == nil {
			t.Fatalf("allowed premature %s", tool)
		}
	}
	if text, err := readAnatomyReference("references/craft.md"); err != nil || !strings.Contains(text, "Painter") {
		t.Fatalf("reference resource unavailable: %v", err)
	}
	if text, err := readAnatomyReference("kit/iso-kit.mjs"); err != nil || text == "" {
		t.Fatalf("kit resource unavailable: %v", err)
	}
	if text, err := readAnatomyReference("scripts/capture.mjs"); err != nil || text == "" {
		t.Fatalf("script resource unavailable: %v", err)
	}
	if _, err := readAnatomyReference("references/../SKILL.md"); err == nil {
		t.Fatal("path traversal accepted")
	}
	s.skill, s.example = true, true
	if _, _, err := s.execute(anatomyMakerCall{Tool: "design", Content: strings.Repeat("只有部件和数据路径，没有完整视觉方案。", 3)}); err == nil {
		t.Fatal("design without visual sections must fail")
	}
	if _, _, err := s.execute(anatomyMakerCall{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)}); err != nil {
		t.Fatal(err)
	}
	s.entities = []anatomyEntity{{ID: "meter", Name: "百分表", Prompt: "精密测量仪"}}
	s.images = map[string]string{"meter": makerTestImage}
	s.artifact = `<html>bad</html>`
	if _, _, err := s.execute(anatomyMakerCall{Tool: "check_artifact"}); err == nil {
		t.Fatal("bad structure")
	}
	s.artifact = makerTestHTML
	if _, _, err := s.execute(anatomyMakerCall{Tool: "check_artifact"}); err != nil {
		t.Fatal(err)
	}
	if _, done, err := s.execute(anatomyMakerCall{Tool: "finish", Title: "工作台"}); err != nil || !done {
		t.Fatalf("finish: %v", err)
	}
	if _, _, err := s.execute(anatomyMakerCall{Tool: "write_artifact", Content: makerTestHTML}); err != nil {
		t.Fatal(err)
	}
	if s.checked {
		t.Fatal("write must invalidate check")
	}
}

func TestAnatomyMakerLoop(t *testing.T) {
	calls := []anatomyMakerCall{
		{Tool: "read_reference", Path: "SKILL.md"},
		{Tool: "read_reference", Path: "dial-indicator.html"},
		{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)},
		{Tool: "plan_entities", Content: `[{"id":"meter","name":"百分表","prompt":"精密测量仪"}]`},
		{Tool: "write_artifact", Content: "<html>错误作品</html>"},
		{Tool: "check_artifact"},
		{Tool: "write_artifact", Content: makerTestHTML},
		{Tool: "check_artifact"},
		{Tool: "finish", Title: "浏览器请求"},
	}
	count := 0
	result, err := runAnatomyMaker(context.Background(), WorkflowAgentDraftRequest{Prompt: "HTTP请求"}, func(ctx context.Context, req WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		if count == 6 && !strings.Contains(req.Prompt, "工具失败") {
			t.Fatal("missing repair feedback")
		}
		data, _ := json.Marshal(calls[count])
		count++
		return AnatomyGenerationResult{HTML: string(data)}, nil
	}, func(context.Context, anatomyEntity) (string, error) {
		return makerTestImage, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 9 || result.Title != "浏览器请求" || !strings.Contains(result.HTML, "data:image/png") || !strings.Contains(strings.Join(result.Report, " "), "not_run") {
		t.Fatalf("invalid result: %#v", result)
	}
}

func TestAnatomyMakerProgress(t *testing.T) {
	calls := []anatomyMakerCall{
		{Tool: "read_reference", Path: "SKILL.md"},
		{Tool: "read_reference", Path: "dial-indicator.html"},
		{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)},
		{Tool: "plan_entities", Content: `[{"id":"meter","name":"百分表","prompt":"精密测量仪"}]`},
		{Tool: "write_artifact", Content: makerTestHTML},
		{Tool: "check_artifact"},
		{Tool: "finish", Title: "浏览器请求"},
	}
	var events []AnatomyProgress
	count := 0
	_, err := runAnatomyMakerProgress(context.Background(), WorkflowAgentDraftRequest{Prompt: "HTTP请求"}, func(ctx context.Context, req WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		data, _ := json.Marshal(calls[count])
		count++
		return AnatomyGenerationResult{HTML: string(data)}, nil
	}, func(progress AnatomyProgress) error {
		events = append(events, progress)
		return nil
	}, func(context.Context, anatomyEntity) (string, error) {
		return makerTestImage, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var stages []AnatomyProgress
	for _, event := range events {
		if event.Phase != "model" {
			stages = append(stages, event)
		}
	}
	if len(stages) < 6 || stages[0].Phase != "references" || stages[1].Phase != "references" || stages[2].Phase != "design" || stages[3].Phase != "entities" {
		t.Fatalf("unexpected progress sequence: %#v", events)
	}
	if stages[4].Phase != "entity_image" || stages[4].Status != "running" || stages[5].Status != "success" || stages[5].EntityName != "百分表" {
		t.Fatalf("missing entity progress: %#v", events)
	}
}

func TestAnatomyMakerReportsModelWaitAndFailure(t *testing.T) {
	var events []AnatomyProgress
	_, err := runAnatomyMakerProgress(context.Background(), WorkflowAgentDraftRequest{Prompt: "test"}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		return AnatomyGenerationResult{}, errors.New("upstream unavailable")
	}, func(progress AnatomyProgress) error {
		events = append(events, progress)
		return nil
	})
	if err == nil || len(events) != 2 || events[0].Phase != "model" || events[0].Status != "running" || events[0].Round != 1 || events[0].RoundTotal != 24 || events[1].Status != "error" {
		t.Fatalf("missing model wait/failure progress: events=%+v err=%v", events, err)
	}
}

func TestAnatomyMakerReportsRepairFeedback(t *testing.T) {
	var events []AnatomyProgress
	count := 0
	_, err := runAnatomyMakerProgress(context.Background(), WorkflowAgentDraftRequest{Prompt: "test"}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		count++
		return AnatomyGenerationResult{HTML: `{"tool":"unknown"}`}, nil
	}, func(progress AnatomyProgress) error {
		events = append(events, progress)
		return nil
	})
	if err == nil || count != 24 {
		t.Fatalf("invalid tool sequence should stop at the bounded loop: count=%d err=%v", count, err)
	}
	for _, event := range events {
		if event.Phase == "repair" && event.Status == "warning" && strings.Contains(event.Message, "函数调用未通过本地校验") {
			return
		}
	}
	t.Fatalf("missing repair progress: %+v", events)
}

func TestAnatomyMakerLimits(t *testing.T) {
	count := 0
	_, err := runAnatomyMaker(context.Background(), WorkflowAgentDraftRequest{Prompt: "test"}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		count++
		return AnatomyGenerationResult{HTML: `{"tool":"finish","title":"x"}`}, nil
	})
	if err == nil || count != 24 {
		t.Fatalf("limit %d %v", count, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = runAnatomyMaker(ctx, WorkflowAgentDraftRequest{}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		t.Fatal("called after cancel")
		return AnatomyGenerationResult{}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	count = 0
	_, err = runAnatomyMaker(context.Background(), WorkflowAgentDraftRequest{}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		count++
		return AnatomyGenerationResult{}, errors.New("unknown paid result")
	})
	if err == nil || count != 1 {
		t.Fatal("must not retry paid calls")
	}
}

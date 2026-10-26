package service

import (
	"context"
	"encoding/json"
	"errors"

	"strconv"
	"strings"
	"testing"
)

const makerTestHTML = `<!doctype html><html lang="zh"><head><title>请求工作台</title><style>body{margin:0}</style></head><body><section data-scene="s1"><svg viewBox="0 0 200 100"><image xlink:href="anatomy-entity:meter" x="10" y="10" width="80" height="80"></image><image xlink:href="anatomy-entity:dial" x="100" y="10" width="80" height="80"></image><text>浏览器</text></svg></section><section data-scene="s2" hidden><svg viewBox="0 0 200 100"><image xlink:href="anatomy-entity:meter" x="0" y="0" width="80" height="80"></image><image xlink:href="anatomy-entity:dial" x="90" y="0" width="80" height="80"></image></svg></section><button onclick="step()">下一步</button><script>function step(){document.body.dataset.step='1'}</script></body></html>`
const makerTestPlan = `{"entities":[{"id":"meter","name":"表体","prompt":"表体外壳"},{"id":"dial","name":"表盘","prompt":"圆形表盘"}],"scenes":[{"id":"s1","name":"准备","entities":["meter","dial"]},{"id":"s2","name":"测量","entities":["meter","dial"]}]}`
const makerTestImage = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestAnatomyMakerCallAcceptsArrayContent(t *testing.T) {
	var call anatomyMakerCall
	if err := json.Unmarshal([]byte(`{"tool":"plan_entities","content":{"entities":[{"id":"shop","name":"作坊建筑","prompt":"老式作坊建筑"},{"id":"bench","name":"工作台","prompt":"木制工作台"}],"scenes":[{"id":"s1","name":"准备","entities":["shop","bench"]}]}}`), &call); err != nil {
		t.Fatal(err)
	}
	state := &anatomyMakerState{design: "已规划"}
	if _, _, err := state.execute(call); err != nil {
		t.Fatal(err)
	}
	if len(state.entities) != 2 || state.entities[0].Name != "作坊建筑" || len(state.scenes) != 1 {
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
	if text, err := readAnatomyReference("craft"); err != nil || !strings.Contains(text, "Painter") {
		t.Fatalf("reference resource unavailable: %v", err)
	}
	if text, err := readAnatomyReference("kit"); err != nil || text == "" {
		t.Fatalf("kit resource unavailable: %v", err)
	}
	if text, err := readAnatomyReference("example-dial"); err != nil || text == "" {
		t.Fatalf("example resource unavailable: %v", err)
	}
	if _, err := readAnatomyReference("../../etc/passwd"); err == nil {
		t.Fatal("arbitrary path accepted")
	}
	s.skill, s.example = true, true
	if _, _, err := s.execute(anatomyMakerCall{Tool: "design", Content: strings.Repeat("只有部件和数据路径，没有完整视觉方案。", 3)}); err == nil {
		t.Fatal("design without visual sections must fail")
	}
	if _, _, err := s.execute(anatomyMakerCall{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)}); err != nil {
		t.Fatal(err)
	}
	s.entities = []anatomyEntity{{ID: "meter", Name: "表体", Prompt: "表体外壳"}, {ID: "dial", Name: "表盘", Prompt: "圆形表盘"}}
	s.scenes = []anatomyScene{{ID: "s1", Name: "准备", Entities: []string{"meter", "dial"}}, {ID: "s2", Name: "测量", Entities: []string{"meter", "dial"}}}
	s.images = map[string]string{"meter": makerTestImage, "dial": makerTestImage}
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
		{Tool: "read_reference", Resource: "example-dial"},
		{Tool: "read_reference", Resource: "craft"},
		{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)},
		{Tool: "plan_entities", Content: makerTestPlan},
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
		{Tool: "read_reference", Resource: "example-dial"},
		{Tool: "read_reference", Resource: "craft"},
		{Tool: "design", Content: strings.Repeat("等距构图：固定轴线和比例；部件层次：背景、主体和前景；绘制顺序：由后到前；交互设计：按钮和状态缓动。", 2)},
		{Tool: "plan_entities", Content: makerTestPlan},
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
	if stages[4].Phase != "entity_image" || stages[4].Status != "running" || stages[5].Status != "success" || stages[5].EntityName != "表体" {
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
	if err == nil || len(events) != 1+anatomyModelMaxRetries || events[0].Phase != "model" || events[0].Status != "running" || events[0].Round != 1 || events[0].RoundTotal != anatomyMakerMaxRounds || !strings.Contains(events[0].Message, "Skill") || events[1].Status != "warning" || events[len(events)-1].Status != "error" {
		t.Fatalf("missing model wait/failure progress: events=%+v err=%v", events, err)
	}
}

func TestAnatomyMakerReportsRepairFeedback(t *testing.T) {
	var events []AnatomyProgress
	count := 0
	_, err := runAnatomyMakerProgress(context.Background(), WorkflowAgentDraftRequest{Prompt: "test"}, func(_ context.Context, _ WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		count++
		return AnatomyGenerationResult{HTML: `{"tool":"unknown` + strconv.Itoa(count) + `"}`}, nil
	}, func(progress AnatomyProgress) error {
		events = append(events, progress)
		return nil
	})
	if err == nil || count != anatomyMakerMaxRounds {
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
		return AnatomyGenerationResult{HTML: `{"tool":"read_artifact"}`}, nil
	})
	if err == nil || count != 3 {
		t.Fatalf("repeated-call guard %d %v", count, err)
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
	if err == nil || count != anatomyModelMaxRetries {
		t.Fatalf("model request should be attempted %d times, got %d", anatomyModelMaxRetries, count)
	}
}

func TestAnatomyMakerStopsRepeatedCalls(t *testing.T) {
	count := 0
	_, err := runAnatomyMaker(context.Background(), WorkflowAgentDraftRequest{Prompt: "test"}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		count++
		return AnatomyGenerationResult{HTML: `{"tool":"read_artifact"}`}, nil
	})
	if err == nil || count != 3 || !strings.Contains(err.Error(), "相同制作指令") {
		t.Fatalf("repeated calls were not stopped: count=%d err=%v", count, err)
	}
}


func TestAnatomyMakerRetriesModelInSameRound(t *testing.T) {
	calls, failures := 0, 0
	_, err := runAnatomyMaker(context.Background(), WorkflowAgentDraftRequest{Prompt: "test"}, func(context.Context, WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
		if failures < 2 {
			failures++
			return AnatomyGenerationResult{}, errors.New("connection reset by peer")
		}
		calls++
		return AnatomyGenerationResult{HTML: `{"tool":"read_artifact"}`}, nil
	})
	if failures != 2 || calls != 3 || err == nil || !strings.Contains(err.Error(), "相同制作指令") {
		t.Fatalf("transient model failure was not retried in place: failures=%d calls=%d err=%v", failures, calls, err)
	}
}

func TestAnatomyPlanRejectsCompositeScene(t *testing.T) {
	s := &anatomyMakerState{design: "已规划"}
	_, _, err := s.execute(anatomyMakerCall{Tool: "plan_entities", Content: `{"entities":[{"id":"harbor","name":"港口与鞋油作坊","prompt":"整幅场景"}],"scenes":[{"id":"s1","name":"童年","entities":["harbor"]}]}`})
	if err == nil {
		t.Fatal("single composite scene image must be rejected")
	}
}

func TestAnatomySceneMustAssembleComponentsInSVG(t *testing.T) {
	s := &anatomyMakerState{
		entities: []anatomyEntity{{ID: "meter", Name: "表体"}, {ID: "dial", Name: "表盘"}},
		scenes:   []anatomyScene{{ID: "s1", Name: "准备", Entities: []string{"meter", "dial"}}},
		images:   map[string]string{"meter": makerTestImage, "dial": makerTestImage},
		artifact: `<!doctype html><html><head><title>x</title></head><body><div data-scene="s1"><img src="anatomy-entity:meter"><img src="anatomy-entity:dial"><svg></svg></div><script>1</script></body></html>`,
	}
	if _, err := s.renderEntityImages(); err == nil || !strings.Contains(err.Error(), "SVG") {
		t.Fatalf("flat img layout should fail SVG assembly check: %v", err)
	}
}

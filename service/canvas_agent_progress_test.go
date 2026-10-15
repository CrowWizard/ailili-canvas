package service

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/ailili-canvas/model"
)

func TestAgentProgressFinalKeepsEarlierSteps(t *testing.T) {
	r := &canvasAgentRun{run: model.CanvasAgentRun{ID: "run"}, blocks: []model.CanvasAgentBlock{
		{ID: "first", RunID: "run", Order: 0, Kind: "commentary", Status: "success", Text: "先读取画布"},
		{ID: "tool", RunID: "run", Order: 1, Kind: "tool", Status: "success", Title: "读取画布"},
		{ID: "second", RunID: "run", Order: 2, Kind: "commentary", Status: "success", Text: "再创建节点"},
		{ID: "third", RunID: "run", Order: 3, Kind: "commentary", Status: "success", Text: "已经完成"},
	}}
	r.finishProgressLocked("success", "", "已经完成")
	if len(r.blocks) != 4 || r.blocks[0].Text != "先读取画布" || r.blocks[2].Text != "再创建节点" || r.blocks[3].Kind != "final" {
		t.Fatalf("earlier segments lost or final duplicated: %+v", r.blocks)
	}
	if r.run.Text != "已经完成" {
		t.Fatalf("incorrect final summary: %s", r.run.Text)
	}
	r.finishProgressLocked("success", "", "已经完成")
	if len(r.blocks) != 4 {
		t.Fatal("repeated terminal projection duplicated final")
	}
}

func TestAgentProgressFailureKeepsPublicTextAndTasks(t *testing.T) {
	r := &canvasAgentRun{run: model.CanvasAgentRun{ID: "run"}, blocks: []model.CanvasAgentBlock{
		{ID: "first", Kind: "commentary", Status: "success", Text: "已提交参考图"},
		{ID: "tool", Kind: "tool", Status: "running", TaskIDs: []string{"task"}},
		{ID: "partial", Kind: "commentary", Status: "running", Text: "正在检查"},
	}, plan: []model.CanvasAgentPlanItem{{ID: "image", Status: "running", TaskIDs: []string{"task"}}, {ID: "next", Status: "pending"}}}
	r.finishProgressLocked("error", "上游失败", "")
	if len(r.blocks) != 4 || r.blocks[0].Text != "已提交参考图" || r.blocks[2].Text != "正在检查" || r.blocks[3].Kind != "error" {
		t.Fatalf("failure erased progress: %+v", r.blocks)
	}
	if r.blocks[1].Status != "running" || r.plan[0].Status != "running" || r.plan[1].Status != "failed" {
		t.Fatal("Agent failure incorrectly stopped detached media")
	}
}

func TestAgentProgressMediaDoesNotTrustClaimedCompletion(t *testing.T) {
	blocks := []model.CanvasAgentBlock{{Kind: "tool", Tool: "generate_image", Status: "success", TaskIDs: []string{"one", "two"}}}
	plan := []model.CanvasAgentPlanItem{{ID: "media", Status: "completed", TaskIDs: []string{"one", "two"}}}
	project := map[string]any{"nodes": []any{
		map[string]any{"id": "root", "metadata": map[string]any{"isBatchRoot": true, "imageTaskId": "one", "status": "error"}},
		map[string]any{"id": "first", "metadata": map[string]any{"imageTaskId": "one", "status": "success"}},
		map[string]any{"id": "second", "metadata": map[string]any{"imageTaskId": "two", "status": "loading"}},
	}}
	reconcileAgentProgress(blocks, plan, project)
	if blocks[0].Media.Completed != 1 || blocks[0].Media.Pending != 1 || blocks[0].Media.Failed != 0 || plan[0].Status != "running" {
		t.Fatalf("incorrect batch/media state: %+v %+v", blocks, plan)
	}
	project["nodes"].([]any)[2].(map[string]any)["metadata"].(map[string]any)["status"] = "error"
	reconcileAgentProgress(blocks, plan, project)
	if blocks[0].Status != "error" || blocks[0].Media.Failed != 1 || plan[0].Status != "failed" {
		t.Fatal("failed media falsely completed plan")
	}
}

func TestAgentProgressTaskReadRemainsSuccessfulWhenMediaFails(t *testing.T) {
	blocks := []model.CanvasAgentBlock{{Kind: "tool", Tool: "get_media_task_status", Status: "success", TaskIDs: []string{"failed"}}}
	plan := []model.CanvasAgentPlanItem{{ID: "image", Status: "completed", NodeIDs: []string{"image"}}}
	project := map[string]any{"nodes": []any{map[string]any{"id": "image", "metadata": map[string]any{"imageTaskId": "failed", "status": "error"}}}}
	reconcileAgentProgress(blocks, plan, project)
	if blocks[0].Status != "success" || blocks[0].Media.Failed != 1 || plan[0].Status != "failed" {
		t.Fatal("media failure changed successful query semantics or allowed false plan completion")
	}
}

func TestAgentProgressPromptFallbackKeepsPublicCommentary(t *testing.T) {
	envelope := agentJSON(map[string]any{"message": "先读取画布，再执行下一步", "actions": []AgentAction{{Name: "get_canvas_summary", Arguments: map[string]any{}}}})
	payload := agentJSON(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": envelope}}}})
	w := httptest.NewRecorder()
	if err := writeAgentConvertedResponse(w, strings.NewReader(payload), agentProtocolConversion{promptTools: true, stream: true}); err != nil {
		t.Fatal(err)
	}
	text := ""
	calls := 0
	err := readAgentSSE(strings.NewReader(w.Body.String()), func(raw []byte) error {
		if string(raw) == "[DONE]" {
			return nil
		}
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		choices, _ := p["choices"].([]any)
		for _, c := range choices {
			delta, _ := c.(map[string]any)["delta"].(map[string]any)
			text += agentRawText(delta["content"])
			if xs, ok := delta["tool_calls"].([]any); ok {
				calls += len(xs)
			}
		}
		return nil
	})
	if err != nil || text != "先读取画布，再执行下一步" || calls != 1 {
		t.Fatalf("fallback erased public step or tool call: %q %d %v", text, calls, err)
	}
}

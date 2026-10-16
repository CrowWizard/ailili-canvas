package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasAgentPlanRejectsInvalidWholeBatch(t *testing.T) {
	valid := map[string]any{"id": "prepare", "title": "整理素材", "status": "pending"}
	cases := []struct {
		name        string
		plan        any
		explanation any
	}{
		{"not array", "plan", ""},
		{"not object", []any{"item"}, ""},
		{"duplicate id", []any{valid, valid}, ""},
		{"blank id", []any{map[string]any{"id": " ", "title": "任务", "status": "pending"}}, ""},
		{"blank title", []any{map[string]any{"id": "one", "title": " ", "status": "pending"}}, ""},
		{"invalid status", []any{map[string]any{"id": "one", "title": "任务", "status": "success"}}, ""},
		{"unknown field", []any{map[string]any{"id": "one", "title": "任务", "status": "pending", "credential": "secret"}}, ""},
		{"nonstring ref", []any{map[string]any{"id": "one", "title": "任务", "status": "pending", "nodeIds": []any{1}}}, ""},
		{"blank typed ref", []model.CanvasAgentPlanItem{{ID: "one", Title: "任务", Status: "pending", TaskIDs: []string{" "}}}, ""},
		{"null refs", []any{map[string]any{"id": "one", "title": "任务", "status": "pending", "taskIds": nil}}, ""},
		{"too many items", make([]any, maxCanvasAgentPlanItems+1), ""},
		{"explanation type", []any{valid}, false},
		{"explanation too long", []any{valid}, strings.Repeat("字", maxCanvasAgentPlanExplanation+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exec := agentTestExecution()
			callbacks := 0
			exec.Progress = func(string, AgentAction, AgentToolResult, error) { callbacks++ }
			_, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{
				{Name: "create_text_node", Arguments: map[string]any{"title": "不能创建", "content": "正文"}},
				{Name: "update_plan", Arguments: map[string]any{"plan": tc.plan, "explanation": tc.explanation}},
			})
			if err == nil || !strings.Contains(err.Error(), "invalid_args") {
				t.Fatalf("expected batch validation failure, got %v", err)
			}
			if callbacks != 0 || len(canvasNodes(exec.Project)) != 0 {
				t.Fatal("invalid batch attempted an action or changed the canvas")
			}
		})
	}
}

func TestCanvasAgentPlanValidatesReferencesWithoutCanvasSave(t *testing.T) {
	exec := agentTestExecution()
	exec.Project["autoTitlePending"] = true
	setCanvasNodes(exec.Project, []map[string]any{{"id": "image", "type": "image", "metadata": map[string]any{"imageTaskId": "job", "imageTaskResultId": "result", "status": "loading"}}})
	before, _ := json.Marshal(exec.Project)
	exec.Persist = func(context.Context, map[string]any, map[string]any) error {
		t.Fatal("update_plan must not save canvas")
		return nil
	}
	action := AgentAction{Name: "update_plan", Arguments: map[string]any{"plan": []any{map[string]any{"id": "render", "title": "生成图片", "status": "running", "nodeIds": []any{"image"}, "taskIds": []any{"job"}}}, "explanation": "已提交图片"}}
	results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{action})
	if err != nil || results[0]["ok"] != true {
		t.Fatalf("valid plan failed: %#v %v", results, err)
	}
	plan, ok := results[0]["plan"].([]model.CanvasAgentPlanItem)
	if !ok || len(plan) != 1 || len(exec.Plan) != 1 || plan[0].TaskIDs[0] != "job" {
		t.Fatalf("missing typed plan: %#v", results)
	}
	for _, ref := range []struct{ nodeID, taskID, code string }{{"missing", "job", "node_not_found"}, {"image", "result", "task_not_found"}} {
		action.Arguments["plan"] = []any{map[string]any{"id": "render", "title": "生成图片", "status": "running", "nodeIds": []any{ref.nodeID}, "taskIds": []any{ref.taskID}}}
		results, err = ExecuteAgentActions(context.Background(), exec, []AgentAction{action})
		if err != nil || results[0]["ok"] != false || results[0]["code"] != ref.code {
			t.Fatalf("reference validation: %#v %v", results, err)
		}
		if exec.Plan[0].TaskIDs[0] != "job" {
			t.Fatal("failed update replaced the previous plan")
		}
	}
	after, _ := json.Marshal(exec.Project)
	if string(before) != string(after) {
		t.Fatal("plan update changed canvas or auto title state")
	}
}

func TestCanvasAgentToolLifecycleOutsideLock(t *testing.T) {
	exec := agentTestExecution()
	stages, ids := []string{}, []string{}
	exec.Progress = func(stage string, action AgentAction, result AgentToolResult, err error) {
		if !exec.Mu.TryLock() {
			t.Fatal("progress callback holds execution lock")
		}
		exec.Mu.Unlock()
		stages, ids = append(stages, stage), append(ids, action.ID)
		if action.ID == "model-id" || action.ID == "" {
			t.Fatal("server did not assign action identity")
		}
	}
	exec.Approve = func(context.Context, AgentAction) error { return errors.New("rejected secret protocol") }
	results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{
		{ID: "model-id", Name: "get_node", Arguments: map[string]any{"nodeId": "missing"}},
		{ID: "model-id", Name: "delete_node", Arguments: map[string]any{"nodeId": "missing"}},
		{ID: "model-id", Name: "get_canvas_summary"},
	})
	if err != nil || len(results) != 3 || results[0]["ok"] != false || results[1]["ok"] != false || results[2]["ok"] != true {
		t.Fatalf("unexpected results: %#v %v", results, err)
	}
	if !reflect.DeepEqual(stages, []string{"start", "end", "start", "waiting", "end", "start", "end"}) {
		t.Fatalf("unexpected lifecycle: %#v", stages)
	}
	if ids[0] != ids[1] || ids[2] != ids[3] || ids[3] != ids[4] || ids[5] != ids[6] || ids[0] == ids[2] || ids[2] == ids[5] {
		t.Fatalf("unstable or reused action IDs: %#v", ids)
	}
	block := agentActionBlock(AgentAction{Name: "delete_node"}, results[1], nil)
	if block.Status != "error" || !strings.Contains(block.Details, "未获批准") || strings.Contains(block.Details, "secret") {
		t.Fatalf("approval failure display: %#v", block)
	}
}

func TestCanvasAgentAttemptCancellationAndPersistenceFailureFinishRows(t *testing.T) {
	for _, cancelAtStart := range []bool{false, true} {
		exec := agentTestExecution()
		ctx, cancel := context.WithCancel(context.Background())
		stages := []string{}
		var final model.CanvasAgentBlock
		exec.Progress = func(stage string, action AgentAction, result AgentToolResult, err error) {
			stages = append(stages, stage)
			if stage == "start" && cancelAtStart {
				cancel()
			}
			if stage == "end" {
				final = agentActionBlock(action, result, err)
			}
		}
		exec.Persist = func(context.Context, map[string]any, map[string]any) error { return errors.New("revision conflict") }
		_, err := ExecuteAgentActions(ctx, exec, []AgentAction{{Name: "create_text_node", Arguments: map[string]any{"title": "创建", "content": "正文"}}})
		cancel()
		wantStatus := "error"
		if cancelAtStart {
			wantStatus = "cancelled"
		}
		if err == nil || !reflect.DeepEqual(stages, []string{"start", "end"}) || final.Status != wantStatus || len(canvasNodes(exec.Project)) != 0 {
			t.Fatalf("failed attempt lifecycle: %v %#v %#v", err, stages, final)
		}
	}
}

func TestCanvasAgentMediaPlanAssociation(t *testing.T) {
	exec := agentTestExecution()
	media := AgentAction{Name: "generate_image", Arguments: map[string]any{"prompt": "生成角色参考", "sourceNodeIds": []any{}, "planItemId": "render"}}
	results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{media})
	if err != nil || results[0]["code"] != "plan_item_not_found" || len(canvasNodes(exec.Project)) != 0 {
		t.Fatalf("missing plan association should fail before mutation: %#v %v", results, err)
	}
	results, err = ExecuteAgentActions(context.Background(), exec, []AgentAction{
		{Name: "update_plan", Arguments: map[string]any{"plan": []any{map[string]any{"id": "render", "title": "生成图片", "status": "pending"}}}},
		media,
	})
	if err != nil || results[1]["ok"] != true || len(exec.Plan[0].NodeIDs) != 1 || exec.Plan[0].Status != "pending" || len(exec.Plan[0].TaskIDs) != 0 {
		t.Fatalf("manual media association: %#v %#v %v", exec.Plan, results, err)
	}
	planFromResult := results[0]["plan"].([]model.CanvasAgentPlanItem)
	if len(planFromResult[0].NodeIDs) != 0 || planFromResult[0].Status != "pending" {
		t.Fatal("later media changed an earlier plan result")
	}
}

func TestCanvasAgentMediaProgressExcludesBatchRootAndResultIDs(t *testing.T) {
	exec := agentTestExecution()
	setCanvasNodes(exec.Project, []map[string]any{
		{"id": "source", "type": "image", "metadata": map[string]any{"status": "success", "imageTaskId": "old-job"}},
		{"id": "root", "type": "image", "metadata": map[string]any{"status": "success", "imageTaskId": "job-1", "isBatchRoot": true, "batchChildIds": []any{"child-1", "child-2"}}},
		{"id": "child-1", "type": "image", "metadata": map[string]any{"status": "success", "imageTaskId": "job-1", "imageTaskResultId": "result-1"}},
		{"id": "child-2", "type": "image", "metadata": map[string]any{"status": "error", "imageTaskId": "job-2", "imageTaskResultId": "result-2"}},
	})
	result := enrichCanvasAgentMediaResult(exec, AgentToolResult{"ok": true, "submitted": true, "nodeId": "root", "taskId": "job-1", "createdNodeIds": []string{"root", "child-1", "child-2"}})
	block := agentActionBlock(AgentAction{Name: "generate_image", Arguments: map[string]any{"sourceNodeIds": []any{"source"}}}, result, nil)
	if !reflect.DeepEqual(block.NodeIDs, []string{"child-1", "child-2"}) || !reflect.DeepEqual(block.TaskIDs, []string{"job-1", "job-2"}) {
		t.Fatalf("duplicated root, source or result IDs: %#v", block)
	}
	if block.Media == nil || *block.Media != (model.CanvasAgentMediaProgress{Total: 2, Completed: 1, Failed: 1}) || block.Status != "error" {
		t.Fatalf("untruthful media counters: %#v", block)
	}
}

func TestCanvasAgentBlockOmitsSensitiveProtocolAndSummarizesReads(t *testing.T) {
	for _, name := range canvasAgentActionNames {
		block := agentActionBlock(AgentAction{Name: name}, nil, nil)
		if block.Title == "" || block.Status != "running" {
			t.Fatalf("missing initial action display for %s", name)
		}
	}
	block := agentActionBlock(AgentAction{Name: "get_generation_config", Arguments: map[string]any{"apiKey": "secret-token", "prompt": "raw-protocol"}}, AgentToolResult{"ok": true, "config": map[string]any{"apiKey": "secret-token"}}, nil)
	encoded, _ := json.Marshal(block)
	if strings.Contains(string(encoded), "secret-token") || strings.Contains(string(encoded), "raw-protocol") {
		t.Fatalf("sensitive display projection: %s", encoded)
	}
	block = agentActionBlock(AgentAction{Name: "get_node"}, nil, errors.New("Authorization: Bearer secret-token raw-protocol"))
	encoded, _ = json.Marshal(block)
	if strings.Contains(string(encoded), "secret-token") || strings.Contains(string(encoded), "raw-protocol") || block.Status != "error" {
		t.Fatalf("raw error leaked: %s", encoded)
	}
	block = agentActionBlock(AgentAction{Name: "get_media_task_status"}, AgentToolResult{"ok": true, "status": "failed", "task": map[string]any{"requestBody": "secret-token"}}, nil)
	if block.Status != "success" || block.Details != "任务状态：失败" {
		t.Fatalf("query should succeed while describing task failure: %#v", block)
	}
}

func TestCanvasAgentPlanRetainsMediaRefsAndRejectsPrematureCompletion(t *testing.T) {
	exec := agentTestExecution()
	node := map[string]any{"id": "image", "type": "image", "metadata": map[string]any{"imageTaskId": "job", "status": "loading"}}
	setCanvasNodes(exec.Project, []map[string]any{node})
	exec.Plan = []model.CanvasAgentPlanItem{{ID: "render", Title: "生成图片", Status: "running", NodeIDs: []string{"image"}, TaskIDs: []string{"job"}}}
	for _, status := range []string{"loading", "error", "idle"} {
		node["metadata"].(map[string]any)["status"] = status
		results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{{Name: "update_plan", Arguments: map[string]any{"plan": []any{map[string]any{"id": "render", "title": "图片已完成", "status": "completed"}}}}})
		if err != nil || results[0]["ok"] != false || results[0]["code"] != "media_not_completed" || exec.Plan[0].Status != "running" {
			t.Fatalf("premature completion accepted for %s: %#v %v", status, results, err)
		}
	}
	node["metadata"].(map[string]any)["status"] = "success"
	results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{{Name: "update_plan", Arguments: map[string]any{"plan": []any{map[string]any{"id": "render", "title": "图片已完成", "status": "completed"}}}}})
	if err != nil || results[0]["ok"] != true {
		t.Fatalf("completed media rejected: %#v %v", results, err)
	}
	plan := results[0]["plan"].([]model.CanvasAgentPlanItem)
	if !reflect.DeepEqual(plan[0].NodeIDs, []string{"image"}) || !reflect.DeepEqual(plan[0].TaskIDs, []string{"job"}) {
		t.Fatalf("media associations were dropped: %#v", plan)
	}
	plan[0].NodeIDs[0], plan[0].TaskIDs[0] = "modified-node", "modified-task"
	if exec.Plan[0].NodeIDs[0] != "image" || exec.Plan[0].TaskIDs[0] != "job" {
		t.Fatal("result plan references share mutable execution state")
	}
}

func TestCanvasAgentResultReadProgressOmitsRecoveredContent(t *testing.T) {
	action := AgentAction{Name: "read_result", Arguments: map[string]any{"artifactId": "private-artifact"}}
	for _, failure := range []error{nil, errors.New("private full exchange raw-provider-error")} {
		block := agentActionBlock(action, AgentToolResult{"ok": true, "artifactId": "private-artifact", "text": "private full exchange", "nextOffset": 4096}, failure)
		encoded, err := json.Marshal(block)
		if err != nil {
			t.Fatal(err)
		}
		if block.Title != "读取执行结果" || strings.Contains(string(encoded), "private-artifact") || strings.Contains(string(encoded), "private full exchange") || strings.Contains(string(encoded), "raw-provider-error") {
			t.Fatalf("result read exposed private content: %s", encoded)
		}
		if failure == nil && (block.Status != "success" || block.Details != "已读取执行结果片段" || block.Text != "") {
			t.Fatalf("unexpected result read progress: %#v", block)
		}
	}
}

package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func agentTestExecution() *AgentExecution {
	return &AgentExecution{
		Local:   true,
		Project: map[string]any{"id": "project", "nodes": []any{}, "connections": []any{}},
		State:   map[string]any{"phase": "intake"},
		Config:  map[string]any{"autoSubmitMedia": false, "imageModel": "gpt-image-2", "size": "1024x1024"},
		Persist: func(context.Context, map[string]any, map[string]any) error { return nil },
	}
}

func TestCanvasAgentRejectsWholeInvalidBatch(t *testing.T) {
	valid := AgentAction{Name: "create_text_node", Arguments: map[string]any{"title": "保留文本", "content": "正文"}}
	cases := []struct {
		name    string
		actions []AgentAction
		code    string
	}{
		{"invalid tail", []AgentAction{valid, {Name: "update_node", Arguments: map[string]any{"nodeId": "x", "title": 42}}}, "invalid_args"},
		{"unknown field", []AgentAction{valid, {Name: "get_canvas_summary", Arguments: map[string]any{"apiKey": "secret"}}}, "unknown_field"},
		{"unknown tool", []AgentAction{valid, {Name: "shell", Arguments: map[string]any{}}}, "unknown_tool"},
		{"too many", make([]AgentAction, 13), "too_many_actions"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exec := agentTestExecution()
			_, err := ExecuteAgentActions(context.Background(), exec, tc.actions)
			if err == nil || !strings.Contains(err.Error(), tc.code) {
				t.Fatalf("expected %s, got %v", tc.code, err)
			}
			if len(canvasNodes(exec.Project)) != 0 || len(canvasConnections(exec.Project)) != 0 {
				t.Fatal("invalid batch changed canvas")
			}
		})
	}
}

func TestCanvasAgentFailedPersistenceDoesNotPublishMutation(t *testing.T) {
	exec := agentTestExecution()
	before, _ := json.Marshal(exec.Project)
	exec.Persist = func(context.Context, map[string]any, map[string]any) error { return errors.New("revision conflict") }
	_, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{{Name: "create_text_node", Arguments: map[string]any{"title": "冲突", "content": "不能提交"}}})
	if err == nil {
		t.Fatal("expected persistence conflict")
	}
	after, _ := json.Marshal(exec.Project)
	if string(before) != string(after) {
		t.Fatal("failed persistence exposed an uncommitted node")
	}
}

func TestCanvasAgentManualMediaRemainsIdle(t *testing.T) {
	exec := agentTestExecution()
	results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{{Name: "generate_image", Arguments: map[string]any{"prompt": "手动确认后再生成", "sourceNodeIds": []any{}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0]["submitted"] != false || results[0]["status"] != "idle" {
		t.Fatalf("unexpected media result: %#v", results)
	}
	nodes := canvasNodes(exec.Project)
	if len(nodes) != 1 || nodeMetadata(nodes[0])["status"] != "idle" || mediaTaskID(nodes[0]) != "" {
		t.Fatalf("manual media should have no task: %#v", nodes)
	}
}

func TestCanvasAgentCancellationPreventsNextWrite(t *testing.T) {
	exec := agentTestExecution()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ExecuteAgentActions(ctx, exec, []AgentAction{{Name: "create_text_node", Arguments: map[string]any{"title": "不应创建", "content": "已取消"}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if len(canvasNodes(exec.Project)) != 0 {
		t.Fatal("cancelled run created a node")
	}
}

func TestCanvasAgentReadResultValidatesWholeBatch(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
	}{
		{"missing artifact", map[string]any{}},
		{"empty artifact", map[string]any{"artifactId": " "}},
		{"numeric artifact", map[string]any{"artifactId": 42}},
		{"negative offset", map[string]any{"artifactId": "result", "offset": -1}},
		{"fractional offset", map[string]any{"artifactId": "result", "offset": 1.5}},
		{"string offset", map[string]any{"artifactId": "result", "offset": "0"}},
		{"null offset", map[string]any{"artifactId": "result", "offset": nil}},
		{"boolean offset", map[string]any{"artifactId": "result", "offset": true}},
		{"overflow offset", map[string]any{"artifactId": "result", "offset": 1e100}},
		{"caller user", map[string]any{"artifactId": "result", "userId": "other"}},
		{"caller session", map[string]any{"artifactId": "result", "sessionId": "other"}},
		{"caller page size", map[string]any{"artifactId": "result", "limit": 1000000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exec := agentTestExecution()
			called := false
			exec.ReadResult = func(context.Context, string, int) (AgentToolResult, error) {
				called = true
				return AgentToolResult{"ok": true}, nil
			}
			_, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{
				{Name: "create_text_node", Arguments: map[string]any{"title": "不可提交", "content": "正文"}},
				{Name: "read_result", Arguments: tc.args},
			})
			if err == nil || called || len(canvasNodes(exec.Project)) != 0 {
				t.Fatalf("invalid batch was not rejected before effects: called=%v err=%v", called, err)
			}
		})
	}
}

func TestCanvasAgentReadResultIsReadOnlyAndRequiresReader(t *testing.T) {
	exec := agentTestExecution()
	action := AgentAction{Name: "read_result", Arguments: map[string]any{"artifactId": "result"}}
	if _, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{action}); err == nil || !strings.Contains(err.Error(), "reader is unavailable") {
		t.Fatalf("missing reader was not explicit: %v", err)
	}
	before, _ := json.Marshal(exec.Project)
	exec.Persist = func(context.Context, map[string]any, map[string]any) error {
		t.Fatal("read_result attempted persistence")
		return nil
	}
	exec.ReadResult = func(_ context.Context, id string, offset int) (AgentToolResult, error) {
		if id != "result" || offset != 0 {
			t.Fatalf("incorrect reader arguments: %q %d", id, offset)
		}
		// A reader is not run under the project mutation lock.
		exec.Mu.Lock()
		exec.Mu.Unlock()
		return AgentToolResult{"ok": true, "text": "bounded result"}, nil
	}
	results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{action})
	if err != nil || len(results) != 1 || results[0]["text"] != "bounded result" {
		t.Fatalf("reader result was not returned: %#v %v", results, err)
	}
	after, _ := json.Marshal(exec.Project)
	if string(before) != string(after) || isCanvasWriteAction("read_result") {
		t.Fatal("read_result changed the canvas or acquired write authority")
	}
	failure := errors.New("artifact unavailable")
	exec.ReadResult = func(context.Context, string, int) (AgentToolResult, error) { return nil, failure }
	if _, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{action}); !errors.Is(err, failure) {
		t.Fatalf("reader failure was not propagated: %v", err)
	}
}

package service

import (
	"encoding/json"
	"testing"

	"github.com/CrowWizard/ailili-canvas/model"
)

func TestSplitCanvasProjectSeparatesWorkspaceAndFlow(t *testing.T) {
	raw := json.RawMessage(`{"id":"project-1","title":"测试","createdAt":"2026-09-19T00:00:00Z","updatedAt":"2026-09-19T00:01:00Z","nodes":[{"id":"node-1"}],"connections":[{"id":"edge-1"}],"viewport":{"x":10,"y":20,"k":1.2},"chatSessions":[]}`)
	project, flow, revision, err := splitCanvasProject(raw, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if revision != 0 {
		t.Fatalf("revision = %d, want 0", revision)
	}
	var workspace map[string]json.RawMessage
	if err := json.Unmarshal([]byte(project.WorkspaceData), &workspace); err != nil {
		t.Fatal(err)
	}
	if _, ok := workspace["nodes"]; ok {
		t.Fatal("workspace contains nodes")
	}
	if _, ok := workspace["connections"]; ok {
		t.Fatal("workspace contains connections")
	}
	if _, ok := workspace["viewport"]; !ok {
		t.Fatal("workspace does not contain viewport")
	}
	var data flowData
	if err := json.Unmarshal([]byte(flow.Data), &data); err != nil {
		t.Fatal(err)
	}
	var nodes []json.RawMessage
	if err := json.Unmarshal(data.Nodes, &nodes); err != nil || len(nodes) != 1 {
		t.Fatalf("nodes = %s", data.Nodes)
	}
}

func TestComposeCanvasProjectRestoresFlowAndWorkspace(t *testing.T) {
	project := model.CanvasProject{
		ID:            "project-1",
		Title:         "测试",
		CreatedAt:     "2026-09-19T00:00:00Z",
		UpdatedAt:     "2026-09-19T00:01:00Z",
		WorkspaceData: `{"viewport":{"x":1,"y":2,"k":1}}`,
	}
	flow := model.Flow{ID: "flow-1", Revision: 3, Data: `{"nodes":[{"id":"node-1"}],"connections":[]}`}
	raw, err := composeCanvasProject(project, flow)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if string(result["flowId"]) != `"flow-1"` || string(result["flowRevision"]) != "3" {
		t.Fatalf("flow identity = %s / %s", result["flowId"], result["flowRevision"])
	}
	if _, ok := result["viewport"]; !ok {
		t.Fatal("viewport was not restored")
	}
	if _, ok := result["nodes"]; !ok {
		t.Fatal("nodes were not restored")
	}
}

package service

import (
	"errors"
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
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

func TestCanvasAssistantDraftSurvivesWorkspaceRoundTrip(t *testing.T) {
	raw := json.RawMessage(`{"id":"draft-project","title":"草稿","createdAt":"2026-10-19T00:00:00Z","updatedAt":"2026-10-19T00:00:00Z","nodes":[],"connections":[],"assistantDraft":{"prompt":"未提交的Prompt","referenceIds":["node-1"]}}`)
	project, flow, _, err := splitCanvasProject(raw, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	combined, err := composeCanvasProject(project, flow)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		AssistantDraft struct {
			Prompt string `json:"prompt"`
			ReferenceIDs []string `json:"referenceIds"`
		} `json:"assistantDraft"`
	}
	if err := json.Unmarshal(combined, &result); err != nil {
		t.Fatal(err)
	}
	if result.AssistantDraft.Prompt != "未提交的Prompt" || len(result.AssistantDraft.ReferenceIDs) != 1 || result.AssistantDraft.ReferenceIDs[0] != "node-1" {
		t.Fatalf("assistant draft lost: %s", combined)
	}
}

func TestCanvasSemanticNormalizationSeparatesDisplayRuntimeAndConfig(t *testing.T) {
	raw := json.RawMessage(`{"id":"p","title":"title","createdAt":"now","updatedAt":"now","agentConfig":{"imageModel":"model"},"cover":{"mode":"canvas"},"autoTitlePending":true,"nodes":[{"id":"n","type":"image","position":{"x":12,"y":34},"width":640,"height":480,"metadata":{"content":"actual result","storageKey":"storage:key","groupId":"g","references":["r"],"primaryImageId":"r","fontSize":18,"freeResize":true,"imageBatchExpanded":false,"sequenceExpanded":true,"status":"loading","errorDetails":"retry","durationMs":1,"startedAt":2,"progress":0.5,"imageTaskId":"i","imageTaskResultId":"ir","videoTaskId":"v","videoTaskVideoId":"vr","audioTaskId":"a","audioTaskResultId":"ar","sequenceStatus":"generating","composeStartedAt":3}}],"connections":[]}`)
	project, flow, _, err := splitCanvasProject(raw, "u")
	if err != nil { t.Fatal(err) }
	var data struct { Nodes []map[string]json.RawMessage `json:"nodes"`; Config map[string]json.RawMessage `json:"config"` }
	if err := json.Unmarshal([]byte(flow.Data), &data); err != nil { t.Fatal(err) }
	for _, key := range []string{"position", "width", "height"} { if _, ok := data.Nodes[0][key]; ok { t.Fatalf("layout leaked into semantic node: %s", flow.Data) } }
	var metadata map[string]json.RawMessage
	_ = json.Unmarshal(data.Nodes[0]["metadata"], &metadata)
	for key := range canvasLayoutMetadata { if _, ok := metadata[key]; ok { t.Fatalf("display metadata leaked: %s", key) } }
	for key := range canvasRuntimeMetadata { if _, ok := metadata[key]; ok { t.Fatalf("runtime metadata leaked: %s", key) } }
	for _, key := range []string{"content", "storageKey", "groupId", "references", "primaryImageId"} { if _, ok := metadata[key]; !ok { t.Fatalf("semantic field stripped: %s", key) } }
	if len(data.Config["agentConfig"]) == 0 { t.Fatalf("agent config not semantic: %s", flow.Data) }
	composed, err := composeCanvasProject(project, flow)
	if err != nil { t.Fatal(err) }
	var result struct { Nodes []struct { Width int `json:"width"`; Metadata map[string]json.RawMessage `json:"metadata"` } `json:"nodes"`; AgentConfig json.RawMessage `json:"agentConfig"`; Cover json.RawMessage `json:"cover"` }
	if err := json.Unmarshal(composed, &result); err != nil { t.Fatal(err) }
	if result.Nodes[0].Width != 640 || string(result.Nodes[0].Metadata["status"]) != `"loading"` || len(result.AgentConfig) == 0 || len(result.Cover) == 0 { t.Fatalf("expanded response lost state: %s", composed) }
	if _, semantic, _, err := splitCanvasProject(composed, "u"); err != nil || !canvasJSONEqual(flow.Data, semantic.Data) { t.Fatalf("semantic roundtrip changed content: %s %v", semantic.Data, err) }
}

func TestCanvasWorkspacePatchMergesOnlyExistingAllowedFields(t *testing.T) {
	project := model.CanvasProject{WorkspaceData: `{"nodeLayouts":{"n":{"position":{"x":1,"y":2},"width":320,"height":240,"fontSize":18},"deleted":{"position":{"x":7,"y":8}}},"nodeRuntime":{"n":{"status":"loading","progress":0.2}},"assistantDraft":{"prompt":"kept"}}`}
	flow := model.Flow{Revision: 9, Data: `{"nodes":[{"id":"n","metadata":{"content":"result","groupId":"group"}}],"connections":[]}`}
	patch, _ := canvasObject([]byte(`{"nodeLayouts":{"n":{"position":{"x":100,"y":200},"fontSize":null}},"nodeRuntime":{"n":{"status":"success","progress":null}}}`))
	if err := mergeCanvasWorkspace(&project, flow, patch); err != nil { t.Fatal(err) }
	composed, err := composeCanvasProject(project, flow)
	if err != nil { t.Fatal(err) }
	var result struct { Nodes []struct { Width int `json:"width"`; Position struct { X int `json:"x"` } `json:"position"`; Metadata map[string]json.RawMessage `json:"metadata"` } `json:"nodes"`; AssistantDraft struct { Prompt string `json:"prompt"` } `json:"assistantDraft"` }
	_ = json.Unmarshal(composed, &result)
	node := result.Nodes[0]
	if node.Width != 320 || node.Position.X != 100 || string(node.Metadata["status"]) != `"success"` || string(node.Metadata["content"]) != `"result"` || result.AssistantDraft.Prompt != "kept" { t.Fatalf("partial patch replaced state: %s", composed) }
	if _, ok := node.Metadata["fontSize"]; ok { t.Fatal("null did not clear optional display field") }
	if _, ok := node.Metadata["progress"]; ok { t.Fatal("null did not clear runtime field") }
	before := project.WorkspaceData
	for _, invalid := range []string{`{"nodes":[]}`, `{"connections":[]}`, `{"agentConfig":{}}`, `{"title":"bad"}`, `{"nodeLayouts":{"n":{"content":"bad"}}}`, `{"nodeRuntime":{"n":{"groupId":"bad"}}}`, `{"nodeLayouts":{"missing":{"width":1}}}`, `{"nodeLayouts":{"deleted":{"width":1}}}`, `{"nodeRuntime":{"deleted":{"status":"success"}}}`, `{"nodeLayouts":{"n":{"position":{"x":0,"y":0,"nodes":[]}}}}`} {
		patch, _ := canvasObject([]byte(invalid))
		if err := mergeCanvasWorkspace(&project, flow, patch); err == nil { t.Fatalf("invalid patch accepted: %s", invalid) }
		if project.WorkspaceData != before { t.Fatalf("rejected patch mutated workspace: %s", invalid) }
	}
	if flow.Revision != 9 || flow.Data != `{"nodes":[{"id":"n","metadata":{"content":"result","groupId":"group"}}],"connections":[]}` { t.Fatal("workspace patch changed semantic flow") }
}

func TestCanvasRestoredNodesUseRetainedLayoutOrDefaultGeometry(t *testing.T) {
	project := model.CanvasProject{WorkspaceData: `{"nodeLayouts":{"restored":{"position":{"x":700,"y":800},"width":500,"height":400}}}`}
	flow := model.Flow{Data: `{"nodes":[{"id":"restored"},{"id":"missing-layout"}],"connections":[]}`}
	raw, err := composeCanvasProject(project, flow)
	if err != nil { t.Fatal(err) }
	var result struct { Nodes []struct { Position *struct { X int `json:"x"` } `json:"position"`; Width int `json:"width"`; Height int `json:"height"` } `json:"nodes"` }
	_ = json.Unmarshal(raw, &result)
	if len(result.Nodes) != 2 || result.Nodes[0].Position.X != 700 || result.Nodes[0].Width != 500 || result.Nodes[1].Position == nil || result.Nodes[1].Width <= 0 || result.Nodes[1].Height <= 0 { t.Fatalf("unusable restored geometry: %s", raw) }
}

func TestCanvasMetadataCASIsIndependentOfContentAndWorkspace(t *testing.T) {
	project := model.CanvasProject{Title: "old", MetadataData: `{"cover":{"mode":"image","nodeId":"n"},"autoTitlePending":true}`, MetadataRevision: 2, WorkspaceRevision: 7, WorkspaceData: `{"nodeLayouts":{"n":{"width":320}}}`}
	flow := model.Flow{Name: project.Title, Revision: 40, Data: `{"nodes":[{"id":"n"}],"connections":[]}`}
	patch, _ := canvasObject([]byte(`{"title":"renamed","cover":null,"autoTitlePending":false}`))
	if err := applyCanvasMetadata(&project, &flow, patch, 2); err != nil { t.Fatal(err) }
	if project.MetadataRevision != 3 || project.WorkspaceRevision != 7 || flow.Revision != 40 || flow.Name != "renamed" || flow.Data != `{"nodes":[{"id":"n"}],"connections":[]}` { t.Fatalf("metadata touched other state: %+v %+v", project, flow) }
	var metadata map[string]json.RawMessage
	_ = json.Unmarshal([]byte(project.MetadataData), &metadata)
	if _, ok := metadata["cover"]; ok { t.Fatal("null did not clear cover") }
	if string(metadata["autoTitlePending"]) != "false" { t.Fatal("metadata false was not saved") }
	if err := applyCanvasMetadata(&project, &flow, patch, 3); err != nil || project.MetadataRevision != 3 { t.Fatalf("metadata no-op advanced counter: %+v %v", project, err) }
	err := applyCanvasMetadata(&project, &flow, patch, 2)
	var conflict CanvasMetadataConflictError
	if !errors.As(err, &conflict) || conflict.CurrentRevision != 3 { t.Fatalf("missing metadata conflict: %v", err) }
	var contentConflict FlowRevisionConflictError
	if errors.As(err, &contentConflict) { t.Fatal("metadata failure became content conflict") }
}

func TestCanvasAgentWorkspaceDiffOnlyIncludesIntentionalExistingNodeChanges(t *testing.T) {
	before := json.RawMessage(`[{"id":"n","position":{"x":10,"y":20},"width":320,"height":240,"metadata":{"status":"loading","progress":0.5,"content":"old"}},{"id":"deleted","position":{"x":0,"y":0},"width":320,"height":240}]`)
	after := json.RawMessage(`[{"id":"n","position":{"x":50,"y":20},"width":320,"height":240,"metadata":{"status":"success","content":"new"}},{"id":"new","position":{"x":500,"y":0},"width":320,"height":240,"metadata":{"status":"idle"}}]`)
	patch, err := canvasNodeWorkspaceDiff(before, after)
	if err != nil { t.Fatal(err) }
	var layouts, runtime map[string]map[string]json.RawMessage
	_ = json.Unmarshal(patch["nodeLayouts"], &layouts); _ = json.Unmarshal(patch["nodeRuntime"], &runtime)
	if len(layouts) != 1 || len(layouts["n"]) != 1 || len(runtime) != 1 || string(runtime["n"]["status"]) != `"success"` || string(runtime["n"]["progress"]) != "null" { t.Fatalf("wrong Agent delta: %s %s", patch["nodeLayouts"], patch["nodeRuntime"]) }
	if _, ok := runtime["n"]["content"]; ok { t.Fatal("Agent workspace patch contains semantic result") }
	if unchanged, err := canvasNodeWorkspaceDiff(after, after); err != nil || len(unchanged) != 0 { t.Fatalf("unchanged Agent snapshot created patch: %+v %v", unchanged, err) }
}

func TestCanvasProjectHistoryStorageReferencesIncludeRetainedResults(t *testing.T) {
	ids := canvasProjectStorageObjectIDs([]string{`{"nodes":[{"metadata":{"storageKey":"server:current"}}]}`, `{"nodes":[{"metadata":{"storageKey":"server:historical"}}]}`, `{"nodes":[{"metadata":{"storageKey":"server:historical"}}]}`})
	if len(ids) != 2 { t.Fatalf("history references missing or duplicated: %+v", ids) }
	found := map[string]bool{}
	for _, id := range ids { found[id] = true }
	if !found["current"] || !found["historical"] { t.Fatalf("history media not retained: %+v", ids) }
}

func TestCanvasMediaDurationIsSemanticAndGenerationDurationIsRuntime(t *testing.T) {
	before := json.RawMessage(`{"id":"duration-project","title":"media","createdAt":"now","updatedAt":"now","nodes":[{"id":"audio","type":"audio","metadata":{"content":"audio-result","durationMs":10000,"generationDurationMs":2000}}],"connections":[]}`)
	project, flow, _, err := splitCanvasProject(before, "u")
	if err != nil { t.Fatal(err) }
	mediaChanged := json.RawMessage(`{"id":"duration-project","title":"media","createdAt":"now","updatedAt":"now","nodes":[{"id":"audio","type":"audio","metadata":{"content":"audio-result","durationMs":15000,"generationDurationMs":2000}}],"connections":[]}`)
	_, changedFlow, _, err := splitCanvasProject(mediaChanged, "u")
	if err != nil { t.Fatal(err) }
	if canvasJSONEqual(flow.Data, changedFlow.Data) { t.Fatal("actual media duration change was stripped from semantic content") }
	generationChanged := json.RawMessage(`{"id":"duration-project","title":"media","createdAt":"now","updatedAt":"now","nodes":[{"id":"audio","type":"audio","metadata":{"content":"audio-result","durationMs":10000,"generationDurationMs":9000}}],"connections":[]}`)
	_, sameFlow, _, err := splitCanvasProject(generationChanged, "u")
	if err != nil { t.Fatal(err) }
	if !canvasJSONEqual(flow.Data, sameFlow.Data) { t.Fatal("generation elapsed time changed semantic content") }
	patch, _ := canvasObject([]byte(`{"nodeRuntime":{"audio":{"generationDurationMs":9000}}}`))
	if err := mergeCanvasWorkspace(&project, flow, patch); err != nil { t.Fatal(err) }
	composed, err := composeCanvasProject(project, flow)
	if err != nil { t.Fatal(err) }
	var result struct { Nodes []struct { Metadata struct { DurationMs int `json:"durationMs"`; GenerationDurationMs int `json:"generationDurationMs"` } `json:"metadata"` } `json:"nodes"` }
	if err := json.Unmarshal(composed, &result); err != nil { t.Fatal(err) }
	if result.Nodes[0].Metadata.DurationMs != 10000 || result.Nodes[0].Metadata.GenerationDurationMs != 9000 { t.Fatalf("media and generation duration were mixed: %s", composed) }
	invalid, _ := canvasObject([]byte(`{"nodeRuntime":{"audio":{"durationMs":12000}}}`))
	if err := mergeCanvasWorkspace(&project, flow, invalid); err == nil { t.Fatal("workspace patch overwrote semantic media duration") }
}

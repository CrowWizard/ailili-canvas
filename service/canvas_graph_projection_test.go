package service

import (
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func TestCanvasGraphProjectionKeepsFactsSeparateAndUserMediaIntact(t *testing.T) {
	graph := repository.CanvasGraph{Project: model.CanvasProject{ID: "p", GraphVersion: 1,
		ContentRevision: 2, ConfigJSON: "{}"}, Nodes: []model.CanvasNode{{ID: "a", NodeType: "audio",
		ContentJSON: `{"metadata":{"prompt":"hello"}}`, LayoutJSON: "{}", Width: 320, Height: 240,
		CurrentAttemptID: "task"}}, Attempts: []model.CanvasGenerationAttempt{{ID: "task", Kind: "audio",
		Status: "completed", Progress: 100, StartedAt: "2026-01-01T00:00:00Z", CompletedAt: "2026-01-01T00:00:02Z"}},
		Outputs: []model.CanvasGenerationOutput{{AttemptID: "task", Role: "primary", StorageObjectID: "audio"},
			{AttemptID: "task", Role: "subtitle", InlineValue: "subtitle", MimeType: "text/plain"}}}
	raw, err := composeCanvasGraph(graph)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		GraphVersion int `json:"graphVersion"`
		Nodes        []struct {
			Metadata map[string]any `json:"metadata"`
		} `json:"nodes"`
		GraphState map[string]any `json:"graphState"`
	}
	if json.Unmarshal(raw, &result) != nil {
		t.Fatal(string(raw))
	}
	metadata := result.Nodes[0].Metadata
	if result.GraphVersion != 1 || result.GraphState == nil || metadata["generationDurationMs"] != float64(2000) {
		t.Fatal(string(raw))
	}
	if metadata["subtitleStorageKey"] != nil {
		t.Fatal("inline output has fake storage key", metadata)
	}
	graph.Nodes[0].ContentJSON = `{"metadata":{"content":"user-media","storageKey":"server:user"}}`
	project, _, err := canvasGraphProjection(graph)
	if err != nil || project.ID != "p" {
		t.Fatal(project, err)
	}
	fields := map[string]any{"metadata": map[string]any{"content": "user-media"}}
	canvasProjectOutput(fields, "task", graph.Outputs)
	if fields["metadata"].(map[string]any)["subtitleUrl"] != nil {
		t.Fatal("old subtitle mixed into user media")
	}
}

func TestCanvasGraphCancelIntentProjectionAndContentBoundary(t *testing.T) {
	intent := "2026-01-01T00:00:01Z"
	values := canvasAttemptRuntime(model.CanvasGenerationAttempt{ID: "task", Kind: "audio",
		Status: "processing", CancelRequestedAt: intent})
	if values["cancelRequestedAt"] != intent || values["status"] != "loading" {
		t.Fatal(values)
	}
	node := graphTestNode()
	node.ContentJSON = `{"metadata":{"cancelRequestedAt":"forged"}}`
	if validateCanvasGraphNode(node) == nil {
		t.Fatal("cancel intent accepted as content")
	}
}

func TestCanvasGraphImageOutputProjectsActualDimensions(t *testing.T) {
	fields := map[string]any{}
	canvasProjectOutput(fields, "image", []model.CanvasGenerationOutput{{AttemptID: "image", Role: "primary",
		StorageObjectID: "file", MimeType: "image/png", Width: 640, Height: 480}})
	metadata := fields["metadata"].(map[string]any)
	if metadata["naturalWidth"] != 640 || metadata["naturalHeight"] != 480 {
		t.Fatal("actual output dimensions missing", metadata)
	}
	manual := map[string]any{"metadata": map[string]any{"content": "manual", "naturalWidth": 100}}
	canvasProjectOutput(manual, "image", []model.CanvasGenerationOutput{{AttemptID: "image", Role: "primary",
		StorageObjectID: "file", MimeType: "image/png", Width: 640, Height: 480}})
	if manual["metadata"].(map[string]any)["naturalWidth"] != 100 {
		t.Fatal("manual dimensions overwritten")
	}
}

func TestCanvasGraphBatchRootProjectsSelectedChildWithoutOwnAttempt(t *testing.T) {
	graph := repository.CanvasGraph{Project: model.CanvasProject{ID: "p", GraphVersion: 1, ConfigJSON: "{}"},
		Nodes: []model.CanvasNode{
			{ID: "root", NodeType: "image", ContentJSON: `{"metadata":{"isBatchRoot":true,"primaryImageId":"child","batchChildIds":["child"]}}`, LayoutJSON: "{}"},
			{ID: "child", NodeType: "image", ContentJSON: `{"metadata":{"batchRootId":"root"}}`, LayoutJSON: "{}", CurrentAttemptID: "task"},
		}, Attempts: []model.CanvasGenerationAttempt{{ID: "task", NodeID: "child", Kind: "image", Status: "completed", Progress: 100}},
		Outputs: []model.CanvasGenerationOutput{{AttemptID: "task", NodeID: "child", Role: "primary", StorageObjectID: "image", Width: 640, Height: 480}}}
	raw, err := composeCanvasGraph(graph)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Nodes []struct {
			ID               string
			CurrentAttemptID string
			Metadata         map[string]any
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	root := result.Nodes[0]
	if root.Metadata["storageKey"] != "server:image" || root.Metadata["status"] != "success" ||
		root.Metadata["imageTaskId"] != "task" || root.CurrentAttemptID != "" {
		t.Fatal("batch root lost selected child facts or acquired a forged pointer", string(raw))
	}
	if graph.Nodes[0].CurrentAttemptID != "" || graph.Nodes[0].ContentJSON !=
		`{"metadata":{"isBatchRoot":true,"primaryImageId":"child","batchChildIds":["child"]}}` {
		t.Fatal("display projection changed stored content")
	}
	graph.Nodes[1].ContentJSON = `{"metadata":{"batchRootId":"another"}}`
	raw, err = composeCanvasGraph(graph)
	if err != nil {
		t.Fatal(err)
	}
	result.Nodes = nil
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Nodes[0].Metadata["imageTaskId"] != nil {
		t.Fatal("unrelated child projected", string(raw))
	}
}

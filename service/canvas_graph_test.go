package service

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func graphTestNode() model.CanvasNode {
	return model.CanvasNode{ID: "node", NodeType: "audio", ContentJSON: `{"prompt":"hello"}`,
		Width: 320, Height: 240, LayoutJSON: `{}`}
}

func TestCanvasGraphRejectsRuntimeAndInvalidGeometry(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{"status":"completed"}`,
		`{"metadata":{"audioTaskId":"forged"}}`, `{"metadata":{"metadata":{"progress":1}}}`} {
		node := graphTestNode()
		node.ContentJSON = raw
		if err := validateCanvasGraphNode(node); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	for _, value := range []float64{0, -1, math.Inf(1), math.NaN()} {
		node := graphTestNode()
		node.Width = value
		if err := validateCanvasGraphNode(node); err == nil {
			t.Fatalf("accepted width %v", value)
		}
	}
	node := graphTestNode()
	node.CurrentAttemptID = "forged"
	if err := validateCanvasGraphNode(node); err == nil {
		t.Fatal("accepted task pointer")
	}
	node = graphTestNode()
	node.LayoutJSON = `{"status":"processing"}`
	if err := validateCanvasGraphNode(node); err == nil {
		t.Fatal("accepted runtime in layout")
	}
	node.LayoutJSON = `{"fontSize":18,"freeResize":true}`
	if err := validateCanvasGraphNode(node); err != nil {
		t.Fatal(err)
	}
}

func TestCanvasGraphChangeValidatesIDsAndOwnsTimestamps(t *testing.T) {
	scope := repository.CanvasGraphScope{UserID: "user", ProjectID: "project"}
	for _, change := range []repository.CanvasGraphChange{
		{ExpectedRevision: -1}, {Nodes: []model.CanvasNode{graphTestNode(), graphTestNode()}},
		{Nodes: []model.CanvasNode{graphTestNode()}, DeleteNodeIDs: []string{"node"}},
		{DeleteNodeIDs: []string{" "}}, {DeleteEdgeIDs: []string{"e", "e"}},
		{Edges: []model.CanvasEdge{{ID: "e", FromNodeID: "n", ToNodeID: "n", ConfigJSON: `{}`}}},
	} {
		if err := prepareCanvasGraphChange(scope, &change); err == nil {
			t.Fatalf("accepted %+v", change)
		}
	}
	change := repository.CanvasGraphChange{Nodes: []model.CanvasNode{graphTestNode()}}
	if err := prepareCanvasGraphChange(scope, &change); err != nil {
		t.Fatal(err)
	}
	if change.Nodes[0].UserID != "user" || change.Nodes[0].ProjectID != "project" ||
		change.Revision.ID == "" || change.Revision.CreatedBy != "user" || change.Nodes[0].UpdatedAt == "" {
		t.Fatalf("missing server facts: %+v", change)
	}
}

func TestCanvasGraphRequiresAuthenticationBeforeDatabase(t *testing.T) {
	for _, ctx := range []context.Context{context.Background(),
		WithUser(context.Background(), model.AuthUser{ID: "visitor", Role: "guest"})} {
		if _, err := CurrentUserCanvasGraph(ctx, "project"); err == nil {
			t.Fatal("anonymous graph read")
		}
		if err := StopCurrentUserCanvasAttempt(ctx, "project", "attempt"); err == nil {
			t.Fatal("anonymous cancel")
		}
	}
}

func TestCanvasGraphInitialViewValidationAndOwnedReferences(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{"x":`} {
		view := model.CanvasProjectView{ViewportJSON: raw}
		if err := prepareCanvasGraphView(&view); err == nil {
			t.Fatal("invalid view accepted", raw)
		}
	}
	view := model.CanvasProjectView{ViewportJSON: `{"x":0,"y":0,"k":1}`,
		AssistantDraft: `{"prompt":"draft","references":["server:file"]}`, StorageObjectIDs: []string{"forged"}}
	if err := prepareCanvasGraphView(&view); err != nil {
		t.Fatal(err)
	}
	if len(view.StorageObjectIDs) != 1 || view.StorageObjectIDs[0] != "file" || view.UpdatedAt == "" {
		t.Fatal("view trusted caller references or timestamp", view)
	}
}

func TestCanvasGraphInitialMetadataValidatesCoverAndOnlyAcceptsMetadata(t *testing.T) {
	nodes := []model.CanvasNode{{ID: "image", NodeType: "image"}, {ID: "text", NodeType: "text"}}
	for _, raw := range []string{`null`, `[]`, `{"status":"success"}`, `{"autoTitlePending":"yes"}`,
		`{"cover":{"mode":"image","nodeId":"missing"}}`, `{"cover":{"mode":"image","nodeId":"text"}}`,
		`{"cover":{"mode":"other"}}`, `{"cover":{"mode":"canvas","nodeId":"image"}}`,
		`{"cover":{"mode":"image","nodeId":"image","storageKey":"server:foreign"}}`} {
		if _, err := prepareCanvasGraphInitialMetadata(json.RawMessage(raw), nodes); err == nil {
			t.Fatal("invalid initial metadata accepted", raw)
		}
	}
	raw := json.RawMessage(`{"cover":{"mode":"image","nodeId":"image"},"autoTitlePending":false}`)
	metadata, err := prepareCanvasGraphInitialMetadata(raw, nodes)
	if err != nil || !canvasJSONEqual(metadata, string(raw)) {
		t.Fatal(metadata, err)
	}
	if metadata, err := prepareCanvasGraphInitialMetadata(nil, nodes); err != nil || metadata != "{}" {
		t.Fatal("missing metadata must default to object", metadata, err)
	}
}

func TestCanvasGraphRestoreDerivesAllSemanticReferences(t *testing.T) {
	snapshot := repository.CanvasGraphRevision{
		Revision: model.CanvasRevision{ConfigJSON: `{"reference":"server:config"}`},
		Nodes:    []model.CanvasRevisionNode{{ContentJSON: `{"metadata":{"storageKey":"server:node"}}`}},
		Edges:    []model.CanvasRevisionEdge{{ConfigJSON: `{"reference":"server:edge"}`}},
	}
	if got := canvasGraphRevisionStorageObjectIDs(snapshot); !reflect.DeepEqual(got, []string{"config", "node", "edge"}) {
		t.Fatal("restore did not derive every semantic reference", got)
	}
}

func TestCanvasGraphAttemptResultValidation(t *testing.T) {
	output := model.CanvasGenerationOutput{Role: "primary", StorageObjectID: "object", MimeType: "audio/mpeg"}
	for _, result := range []repository.CanvasAttemptResult{
		{Status: "success"}, {Status: "processing", Progress: 101}, {Status: "completed"},
		{Status: "failed", Outputs: []model.CanvasGenerationOutput{output}},
		{Status: "completed", Outputs: []model.CanvasGenerationOutput{output, output}},
		{Status: "completed", Outputs: []model.CanvasGenerationOutput{{Role: "primary", InlineValue: "data:audio", MimeType: "audio/mpeg"}}},
	} {
		if err := prepareCanvasAttemptResult(&result); err == nil {
			t.Fatalf("accepted %+v", result)
		}
	}
	result := repository.CanvasAttemptResult{Status: "completed", Outputs: []model.CanvasGenerationOutput{output,
		{Role: "subtitle", InlineValue: "text", MimeType: "text/plain"}}}
	if err := prepareCanvasAttemptResult(&result); err != nil {
		t.Fatal(err)
	}
	if result.Progress != 100 || result.CompletedAt == "" || result.Outputs[0].ID == "" ||
		result.Outputs[0].ID == result.Outputs[1].ID {
		t.Fatalf("missing output facts: %+v", result)
	}
}

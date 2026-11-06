package service

import (
	"bytes"
	"context"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func TestAgentGraphMultipartPreservesReferencesAndStructuredParameters(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", "video")
	_ = writer.WriteField("input_reference[]", "https://example.test/image.png")
	_ = writer.WriteField("multi_prompt", `[{"prompt":"shot"}]`)
	file, _ := writer.CreateFormFile("input_reference[]", "image.png")
	_, _ = file.Write([]byte("image"))
	_ = writer.Close()
	request, err := agentCanvasGraphRequest(CanvasMediaRequest{Body: body.Bytes(), ContentType: writer.FormDataContentType()})
	if err != nil || request.ContentType != "application/json" {
		t.Fatal(request, err)
	}
	fields := agentObject(string(request.Body))
	refs, ok := fields["input_reference"].([]any)
	if !ok || len(refs) != 2 || !strings.HasPrefix(agentString(refs[1]), "data:") {
		t.Fatal(fields)
	}
	if _, ok := fields["multi_prompt"].([]any); !ok {
		t.Fatal(fields)
	}
}

func TestAgentGraphMediaPreparationDoesNotCommitOrDispatchRejectedRequest(t *testing.T) {
	commits := 0
	exec := &AgentExecution{Project: map[string]any{"id": "p"}, Persist: func(context.Context, map[string]any, map[string]any) error {
		commits++
		return nil
	}}
	_, err := submitAgentCanvasGraphMedia(context.Background(), exec, exec.Project, []agentMediaJob{{byok: true}})
	if err == nil || commits != 0 {
		t.Fatal(commits, err)
	}
}

func TestAgentGraphChangeStripsRuntimeAndPreservesSemanticMedia(t *testing.T) {
	old := map[string]any{"id": "n", "type": "video", "title": "video", "width": 320, "height": 240,
		"position": map[string]any{"x": 1, "y": 2}, "currentAttemptId": "original",
		"metadata": map[string]any{"prompt": "before", "content": "generated", "storageKey": "server:generated",
			"status": "success", "videoTaskId": "original"}}
	previous := map[string]any{"nodes": []any{old}}
	project := agentMediaClone(previous)
	project["flowRevision"] = 3
	agentMediaMetadata(agentMediaFindNode(project, "n"))["prompt"] = "after"
	graph := repository.CanvasGraph{Nodes: []model.CanvasNode{{ID: "n", ContentJSON: `{"metadata":{"prompt":"before"}}`, LayoutJSON: `{}`}}}
	change, err := agentCanvasGraphChange(project, previous, graph)
	if err != nil || len(change.Nodes) != 1 || change.ExpectedRevision != 3 {
		t.Fatal(change, err)
	}
	content := change.Nodes[0].ContentJSON
	for _, forbidden := range []string{"generated", "status", "videoTaskId", "currentAttemptId"} {
		if strings.Contains(content, forbidden) {
			t.Fatal(content)
		}
	}
	if !strings.Contains(content, "after") {
		t.Fatal(content)
	}
	if err := validateCanvasGraphNode(change.Nodes[0]); err != nil {
		t.Fatal(err)
	}
}

func TestAgentGraphChangeRetainsManualMediaAndDeletesMissingElements(t *testing.T) {
	node := map[string]any{"id": "n", "type": "image", "width": 320, "height": 240,
		"position": map[string]any{"x": 0, "y": 0}, "metadata": map[string]any{"content": "manual", "storageKey": "server:manual"}}
	project := map[string]any{"nodes": []any{node}, "connections": []any{}}
	graph := repository.CanvasGraph{Nodes: []model.CanvasNode{{ID: "n", ContentJSON: `{"metadata":{"content":"manual","storageKey":"server:manual"}}`}, {ID: "deleted"}},
		Edges: []model.CanvasEdge{{ID: "edge"}}}
	change, err := agentCanvasGraphChange(project, project, graph)
	if err != nil || len(change.DeleteNodeIDs) != 1 || len(change.DeleteEdgeIDs) != 1 || !strings.Contains(change.Nodes[0].ContentJSON, "manual") {
		t.Fatal(change, err)
	}
}

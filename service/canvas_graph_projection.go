package service

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

// Flow 仅作界面传输投影，不作为关系画布的持久化入口。
func canvasGraphProjection(graph repository.CanvasGraph) (model.CanvasProject, model.Flow, error) {
	project := graph.Project
	nodes := []map[string]any{}
	layouts := map[string]any{}
	runtime := map[string]any{}
	attempts := map[string]model.CanvasGenerationAttempt{}
	for _, attempt := range graph.Attempts {
		attempts[attempt.ID] = attempt
	}
	for _, node := range graph.Nodes {
		fields := map[string]any{}
		if json.Unmarshal([]byte(node.ContentJSON), &fields) != nil || fields == nil {
			return project, model.Flow{}, errors.New("关系节点内容无效")
		}
		fields["id"], fields["type"], fields["title"] = node.ID, node.NodeType, node.Title
		layout := map[string]any{}
		if node.LayoutJSON != "" && json.Unmarshal([]byte(node.LayoutJSON), &layout) != nil {
			return project, model.Flow{}, errors.New("关系节点布局无效")
		}
		layout["position"] = map[string]float64{"x": node.PositionX, "y": node.PositionY}
		layout["width"], layout["height"] = node.Width, node.Height
		layouts[node.ID] = layout
		if attempt, ok := attempts[node.CurrentAttemptID]; ok {
			runtime[node.ID] = canvasAttemptRuntime(attempt)
			fields["currentAttemptId"] = attempt.ID
			canvasProjectOutput(fields, attempt.ID, graph.Outputs)
		}
		nodes = append(nodes, fields)
	}
	canvasGraphBatchProjection(nodes, graph, runtime)
	edges := []map[string]any{}
	for _, edge := range graph.Edges {
		edges = append(edges, map[string]any{"id": edge.ID, "fromNodeId": edge.FromNodeID,
			"toNodeId": edge.ToNodeID, "edgeType": edge.EdgeType, "configJson": edge.ConfigJSON})
	}
	workspace := canvasGraphViewProjection(graph.View)
	workspace["nodeLayouts"], workspace["nodeRuntime"] = layouts, runtime
	workspaceJSON, err := json.Marshal(workspace)
	if err != nil {
		return project, model.Flow{}, err
	}
	content := map[string]any{"nodes": nodes, "connections": edges}
	if project.ConfigJSON != "" {
		content["config"] = json.RawMessage(project.ConfigJSON)
	}
	raw, err := json.Marshal(content)
	project.WorkspaceData, project.WorkspaceRevision = string(workspaceJSON), project.ViewRevision
	return project, model.Flow{ID: project.ID, UserID: project.UserID, ProjectID: project.ID,
		Name: project.Title, Data: string(raw), Revision: project.ContentRevision,
		CreatedAt: project.CreatedAt, UpdatedAt: project.UpdatedAt}, err
}

func canvasGraphBatchProjection(nodes []map[string]any, graph repository.CanvasGraph, runtime map[string]any) {
	byID := map[string]map[string]any{}
	for _, node := range nodes {
		byID[node["id"].(string)] = node
	}
	for _, root := range nodes {
		metadata, _ := root["metadata"].(map[string]any)
		selected, _ := metadata["primaryImageId"].(string)
		children, _ := metadata["batchChildIds"].([]any)
		child := byID[selected]
		childMetadata, _ := child["metadata"].(map[string]any)
		if metadata["isBatchRoot"] != true || root["type"] != "image" || child["type"] != "image" ||
			childMetadata["batchRootId"] != root["id"] || root["currentAttemptId"] != nil {
			continue
		}
		listed := false
		for _, id := range children {
			if id == selected {
				listed = true
			}
		}
		attemptID, _ := child["currentAttemptId"].(string)
		if !listed || selected == root["id"] || attemptID == "" {
			continue
		}
		if facts, ok := runtime[selected]; ok {
			runtime[root["id"].(string)] = facts
		}
		canvasProjectOutput(root, attemptID, graph.Outputs)
	}
}

func canvasGraphViewProjection(view model.CanvasProjectView) map[string]any {
	values := map[string]any{"backgroundMode": view.BackgroundMode, "showImageInfo": view.ShowImageInfo,
		"activeChatId": view.ActiveChatID}
	for key, raw := range map[string]string{"viewport": view.ViewportJSON, "sidePanel": view.SidePanelJSON,
		"agentPanel": view.AgentPanelJSON, "assistantDraft": view.AssistantDraft,
		"pendingAgentRequest": view.PendingAgentRequest} {
		if raw != "" {
			values[key] = json.RawMessage(raw)
		}
	}
	return values
}

func canvasAttemptRuntime(attempt model.CanvasGenerationAttempt) map[string]any {
	status := "loading"
	switch attempt.Status {
	case "completed":
		status = "success"
	case "failed", "cancelled":
		status = "error"
	}
	values := map[string]any{"status": status, "progress": attempt.Progress, "errorDetails": attempt.ErrorMessage,
		attempt.Kind + "TaskId": attempt.ID}
	if attempt.CancelRequestedAt != "" {
		values["cancelRequestedAt"] = attempt.CancelRequestedAt
	}
	started, startErr := time.Parse(time.RFC3339Nano, attempt.StartedAt)
	if startErr == nil {
		values["startedAt"] = started.UnixMilli()
	}
	completed, completeErr := time.Parse(time.RFC3339Nano, attempt.CompletedAt)
	if startErr == nil && completeErr == nil && !completed.Before(started) {
		values["generationDurationMs"] = completed.Sub(started).Milliseconds()
	}
	if attempt.Status == "completed" && (attempt.Kind == "audio" || attempt.Kind == "image") {
		values[attempt.Kind+"TaskResultId"] = attempt.ID
	}
	return values
}

func canvasProjectOutput(fields map[string]any, attemptID string, outputs []model.CanvasGenerationOutput) {
	metadata, _ := fields["metadata"].(map[string]any)
	if metadata == nil {
		metadata = map[string]any{}
		fields["metadata"] = metadata
	}
	// 用户手动替换媒体后，不把旧任务的字幕或下载文件混到新媒体上。
	if value, exists := metadata["content"]; exists && value != "" {
		return
	}
	for _, output := range outputs {
		if output.AttemptID != attemptID {
			continue
		}
		url := "/api/files/" + output.StorageObjectID + "/content"
		if output.StorageObjectID == "" {
			url = output.InlineValue
		}
		switch output.Role {
		case "primary":
			// 用户已替换的媒体保持编辑内容，输出仍可从任务历史读取。
			if value, exists := metadata["content"]; exists && value != "" {
				continue
			}
			metadata["content"], metadata["mimeType"], metadata["bytes"] = url, output.MimeType, output.Bytes
			if output.StorageObjectID != "" {
				metadata["storageKey"] = "server:" + output.StorageObjectID
			}
			metadata["durationMs"] = output.DurationMs
			if output.Width > 0 && output.Height > 0 {
				metadata["naturalWidth"], metadata["naturalHeight"] = output.Width, output.Height
			}
		case "subtitle", "download":
			metadata[output.Role+"Url"] = url
			if output.StorageObjectID != "" {
				metadata[output.Role+"StorageKey"] = "server:" + output.StorageObjectID
			}
			if output.Role == "download" {
				metadata["downloadMimeType"] = output.MimeType
			}
		}
	}
}

func composeCanvasGraph(graph repository.CanvasGraph) (json.RawMessage, error) {
	project, flow, err := canvasGraphProjection(graph)
	if err != nil {
		return nil, err
	}
	raw, err := composeCanvasProject(project, flow)
	if err != nil {
		return nil, err
	}
	fields, err := canvasObject(raw)
	if err != nil {
		return nil, err
	}
	fields["graphState"], err = json.Marshal(struct {
		Nodes      []model.CanvasNode              `json:"nodes"`
		Edges      []model.CanvasEdge              `json:"edges"`
		ConfigJSON string                          `json:"configJson"`
		View       model.CanvasProjectView         `json:"view"`
		Attempts   []model.CanvasGenerationAttempt `json:"attempts"`
		Outputs    []model.CanvasGenerationOutput  `json:"outputs"`
	}{graph.Nodes, graph.Edges, graph.Project.ConfigJSON, graph.View, graph.Attempts, graph.Outputs})
	if err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

func CanvasGraphProjectData(graph repository.CanvasGraph) (json.RawMessage, error) {
	return composeCanvasGraph(graph)
}

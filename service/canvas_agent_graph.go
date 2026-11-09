package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"reflect"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

var agentGraphOutputFields = []string{"content", "storageKey", "mimeType", "bytes", "durationMs", "originalDurationMs",
	"subtitleUrl", "subtitleStorageKey", "downloadUrl", "downloadStorageKey", "downloadMimeType",
	"thumbnailUrl", "naturalWidth", "naturalHeight"}

func agentCanvasGraphRequest(input CanvasMediaRequest) (CanvasMediaRequest, error) {
	kind, params, err := mime.ParseMediaType(input.ContentType)
	if err != nil {
		return input, err
	}
	if kind == "application/json" {
		return input, nil
	}
	if kind != "multipart/form-data" || params["boundary"] == "" {
		return input, errors.New("媒体请求类型不支持")
	}
	reader := multipart.NewReader(bytes.NewReader(input.Body), params["boundary"])
	fields := map[string]any{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return input, err
		}
		data, err := io.ReadAll(io.LimitReader(part, 50<<20+1))
		_ = part.Close()
		if err != nil {
			return input, err
		}
		if len(data) > 50<<20 {
			return input, errors.New("媒体引用超过 50 MiB")
		}
		name := part.FormName()
		var value any = string(data)
		if part.FileName() != "" {
			contentType := part.Header.Get("Content-Type")
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			value = "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
		} else if name == "multi_prompt" || name == "element_list" || name == "metadata" ||
			name == "input" || name == "content" || name == "parameters" {
			if err := json.Unmarshal(data, &value); err != nil {
				return input, err
			}
		}
		if strings.HasSuffix(name, "[]") {
			name = strings.TrimSuffix(name, "[]")
			values, _ := fields[name].([]any)
			fields[name] = append(values, value)
		} else {
			fields[name] = value
		}
	}
	input.Body, err = json.Marshal(fields)
	input.ContentType = "application/json"
	return input, err
}

func agentCanvasGraphChange(project, previous map[string]any, graph repository.CanvasGraph) (repository.CanvasGraphChange, error) {
	draft := agentMediaClone(project)
	stored := map[string]model.CanvasNode{}
	for _, node := range graph.Nodes {
		stored[node.ID] = node
	}
	for _, node := range canvasNodes(draft) {
		delete(node, "currentAttemptId")
		old := agentMediaFindNode(previous, agentString(node["id"]))
		source, exists := stored[agentString(node["id"])]
		if !exists || old == nil {
			continue
		}
		semantic := agentObject(source.ContentJSON)
		original := agentMediaMetadata(semantic)
		metadata, displayed := agentMediaMetadata(node), agentMediaMetadata(old)
		for _, key := range agentGraphOutputFields {
			if _, manual := original[key]; !manual && reflect.DeepEqual(metadata[key], displayed[key]) {
				delete(metadata, key)
			}
		}
	}
	nodes, err := backfillCanvasNodes([]byte(agentJSON(draft["nodes"])))
	change := repository.CanvasGraphChange{ExpectedRevision: agentNumber(project["flowRevision"]), Nodes: nodes,
		Revision: model.CanvasRevision{ChangeType: "agent"}}
	if err != nil {
		return change, err
	}
	presentNodes, presentEdges := map[string]bool{}, map[string]bool{}
	for _, node := range nodes {
		presentNodes[node.ID] = true
	}
	for index, value := range agentMediaArray(project["connections"]) {
		edge, ok := value.(map[string]any)
		if !ok {
			return change, errors.New("Agent 连线数据无效")
		}
		config := agentString(edge["configJson"])
		if config == "" {
			config = "{}"
		}
		id := agentString(edge["id"])
		presentEdges[id] = true
		change.Edges = append(change.Edges, model.CanvasEdge{ID: id, FromNodeID: agentString(edge["fromNodeId"]),
			ToNodeID: agentString(edge["toNodeId"]), EdgeType: agentString(edge["edgeType"]), ConfigJSON: config, Ordinal: index})
	}
	for _, node := range graph.Nodes {
		if !presentNodes[node.ID] {
			change.DeleteNodeIDs = append(change.DeleteNodeIDs, node.ID)
		}
	}
	for _, edge := range graph.Edges {
		if !presentEdges[edge.ID] {
			change.DeleteEdgeIDs = append(change.DeleteEdgeIDs, edge.ID)
		}
	}
	return change, nil
}

func persistAgentCanvasGraph(ctx context.Context, projectID string, project, previous map[string]any) (map[string]any, error) {
	graph, err := CurrentUserCanvasGraph(ctx, projectID)
	if err != nil {
		return nil, err
	}
	change, err := agentCanvasGraphChange(project, previous, graph)
	if err != nil {
		return nil, err
	}
	graph, err = SaveCurrentUserCanvasGraph(ctx, projectID, change)
	if err != nil {
		return nil, err
	}
	raw, err := CanvasGraphProjectData(graph)
	if err != nil {
		return nil, err
	}
	confirmed := agentObject(string(raw))
	metadata := map[string]any{"metadataRevision": confirmed["metadataRevision"]}
	for _, key := range []string{"title", "cover", "autoTitlePending"} {
		if next, ok := project[key]; ok && !reflect.DeepEqual(next, previous[key]) {
			metadata[key] = next
		}
	}
	if len(metadata) > 1 {
		raw, err = SaveCurrentUserCanvasMetadata(ctx, projectID, []byte(agentJSON(metadata)))
		if err != nil {
			return nil, err
		}
		confirmed = agentObject(string(raw))
	}
	return confirmed, nil
}

func submitAgentCanvasGraphMedia(ctx context.Context, exec *AgentExecution, project map[string]any,
	jobs []agentMediaJob) (AgentToolResult, error) {
	if len(jobs) == 0 {
		return nil, errors.New("缺少媒体生成任务")
	}
	requests := make([]CanvasMediaRequest, len(jobs))
	for i, job := range jobs {
		if job.byok {
			return nil, errors.New("关系画布 Agent 请使用服务端共享模型渠道")
		}
		request, err := job.buildRequest(WithUser(ctx, exec.User), agentMediaFindNode(project, job.nodeID))
		if err != nil {
			return nil, err
		}
		request, err = agentCanvasGraphRequest(request)
		if err != nil {
			return nil, err
		}
		requests[i] = request
	}
	if err := agentMediaCommit(ctx, exec, project); err != nil {
		return nil, err
	}
	for i, job := range jobs {
		request := requests[i]
		var err error
		switch job.kind {
		case "video":
			_, err = StartCurrentUserCanvasGraphVideo(WithUser(ctx, exec.User), agentString(project["id"]),
				CanvasGraphVideoInput{NodeID: job.nodeID, RequestID: job.taskID, Request: json.RawMessage(request.Body)})
		case "audio":
			_, err = StartCurrentUserCanvasGraphAudio(WithUser(ctx, exec.User), agentString(project["id"]),
				CanvasGraphAudioInput{NodeID: job.nodeID, RequestID: job.taskID, Request: json.RawMessage(request.Body)})
		case "image":
			_, err = StartCurrentUserCanvasGraphImage(WithUser(ctx, exec.User), agentString(project["id"]),
				CanvasGraphImageInput{NodeID: job.nodeID, RequestID: job.taskID, Endpoint: request.Endpoint, Request: json.RawMessage(request.Body)})
		}
		if err != nil {
			return nil, errors.Join(err, refreshAgentCanvasGraph(exec))
		}
	}
	if err := refreshAgentCanvasGraph(exec); err != nil {
		return nil, err
	}
	return AgentToolResult{"ok": true, "submitted": true, "status": "queued", "nodeId": jobs[0].rootID,
		"taskId": jobs[0].taskID, "message": "媒体尝试已受理，结果由服务端记录"}, nil
}

func refreshAgentCanvasGraph(exec *AgentExecution) error {
	project, err := loadAgentSyncedProject(exec.User.ID, agentString(exec.Project["id"]))
	if err != nil {
		return err
	}
	exec.Project = project
	if exec.Emit != nil {
		exec.Emit("canvas", map[string]any{"project": project, "state": exec.State})
	}
	return nil
}

func readAgentCanvasGraphMedia(ctx context.Context, exec *AgentExecution, node map[string]any) (AgentToolResult, error) {
	nodeID := agentString(node["id"])
	if err := refreshAgentCanvasGraph(exec); err != nil {
		return nil, err
	}
	node = agentMediaFindNode(exec.Project, nodeID)
	if node == nil {
		return nil, errors.New("媒体节点已删除")
	}
	kind := agentString(node["type"])
	if kind == "panorama" {
		kind = "image"
	}
	id := agentString(agentMediaMetadata(node)[kind+"TaskId"])
	if id == "" {
		return AgentToolResult{"ok": true, "submitted": false, "status": "idle", "nodeId": node["id"]}, nil
	}
	snapshot, err := CurrentUserCanvasAttempt(WithUser(ctx, exec.User), agentString(exec.Project["id"]), id)
	if err != nil {
		return nil, err
	}
	if snapshot.Attempt.NodeID != agentString(node["id"]) || snapshot.Attempt.Kind != kind {
		return nil, errors.New("媒体任务与节点不一致")
	}
	if err := refreshAgentCanvasGraph(exec); err != nil {
		return nil, err
	}
	return AgentToolResult{"ok": true, "submitted": true, "nodeId": node["id"], "taskId": id,
		"status": snapshot.Attempt.Status, "progress": snapshot.Attempt.Progress, "task": snapshot.Attempt, "outputs": snapshot.Outputs}, nil
}

package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func canvasGraphScope(ctx context.Context, projectID string) (repository.CanvasGraphScope, error) {
	user, ok := UserFromContext(ctx)
	scope := repository.CanvasGraphScope{UserID: user.ID, ProjectID: strings.TrimSpace(projectID)}
	if !ok || user.ID == "" || user.Role == "guest" {
		return scope, errors.New("请先登录")
	}
	if scope.ProjectID == "" {
		return scope, errors.New("画布项目 ID 不能为空")
	}
	return scope, nil
}

func CurrentUserCanvasGraph(ctx context.Context, projectID string) (repository.CanvasGraph, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasGraph{}, err
	}
	return repository.GetCanvasGraph(scope)
}

func CreateCurrentUserCanvasGraph(ctx context.Context, projectID, title string,
	change repository.CanvasGraphChange, metadata json.RawMessage, views ...model.CanvasProjectView) (repository.CanvasGraph, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasGraph{}, err
	}
	if strings.TrimSpace(title) == "" {
		return repository.CanvasGraph{}, errors.New("画布标题不能为空")
	}
	if err := prepareCanvasGraphChange(scope, &change); err != nil {
		return repository.CanvasGraph{}, err
	}
	if change.ExpectedRevision != 0 || len(change.DeleteNodeIDs)+len(change.DeleteEdgeIDs) != 0 {
		return repository.CanvasGraph{}, errors.New("画布创建参数无效")
	}
	metadataJSON, err := prepareCanvasGraphInitialMetadata(metadata, change.Nodes)
	if err != nil {
		return repository.CanvasGraph{}, err
	}
	if len(views) > 1 {
		return repository.CanvasGraph{}, errors.New("初始视图只能包含一个对象")
	}
	if len(views) == 1 {
		view := views[0]
		if err := prepareCanvasGraphView(&view); err != nil {
			return repository.CanvasGraph{}, err
		}
		change.InitialView = &view
	}
	return repository.CreateCanvasGraphProject(model.CanvasProject{UserID: scope.UserID, ID: scope.ProjectID,
		Title: strings.TrimSpace(title), ConfigJSON: "{}", MetadataData: metadataJSON, MetadataRevision: 1,
		CreatedAt: change.Revision.CreatedAt, UpdatedAt: change.Revision.CreatedAt}, change)
}

func prepareCanvasGraphInitialMetadata(raw json.RawMessage, nodes []model.CanvasNode) (string, error) {
	if len(raw) == 0 {
		return "{}", nil
	}
	fields, err := canvasObject(raw)
	if err != nil {
		return "", err
	}
	for key, value := range fields {
		switch key {
		case "autoTitlePending":
			var pending bool
			if string(value) == "null" || json.Unmarshal(value, &pending) != nil {
				return "", errors.New("画布标题状态无效")
			}
		case "cover":
			if err := validateCanvasGraphInitialCover(value, nodes); err != nil {
				return "", err
			}
		default:
			return "", errors.New("画布初始信息包含未知字段: " + key)
		}
	}
	encoded, err := json.Marshal(fields)
	return string(encoded), err
}

func validateCanvasGraphInitialCover(raw json.RawMessage, nodes []model.CanvasNode) error {
	fields, err := canvasObject(raw)
	if err != nil {
		return err
	}
	var mode, nodeID string
	if json.Unmarshal(fields["mode"], &mode) != nil {
		return errors.New("画布封面类型无效")
	}
	if mode == "canvas" && len(fields) == 1 {
		return nil
	}
	if mode != "image" || len(fields) != 2 || json.Unmarshal(fields["nodeId"], &nodeID) != nil {
		return errors.New("画布图片封面无效")
	}
	for _, node := range nodes {
		if node.ID == nodeID && (node.NodeType == "image" || node.NodeType == "panorama") {
			return nil
		}
	}
	return errors.New("画布封面必须引用本项目的图片节点")
}

func CurrentUserCanvasAttempt(ctx context.Context, projectID, id string) (repository.CanvasAttemptSnapshot, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasAttemptSnapshot{}, err
	}
	if strings.TrimSpace(id) == "" {
		return repository.CanvasAttemptSnapshot{}, errors.New("任务 ID 不能为空")
	}
	return repository.GetCanvasAttempt(scope, id)
}

func CurrentUserCanvasGraphRevisions(ctx context.Context, projectID string) ([]model.CanvasRevision, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return repository.ListCanvasGraphRevisions(scope)
}

func CurrentUserCanvasGraphRevision(ctx context.Context, projectID string, number int) (repository.CanvasGraphRevision, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasGraphRevision{}, err
	}
	if number < 1 {
		return repository.CanvasGraphRevision{}, errors.New("画布版本无效")
	}
	return repository.GetCanvasGraphRevision(scope, number)
}

func SaveCurrentUserCanvasGraph(ctx context.Context, projectID string,
	change repository.CanvasGraphChange) (repository.CanvasGraph, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasGraph{}, err
	}
	if err := prepareCanvasGraphChange(scope, &change); err != nil {
		return repository.CanvasGraph{}, err
	}
	return repository.ApplyCanvasGraph(scope, change)
}

func prepareCanvasGraphChange(scope repository.CanvasGraphScope, change *repository.CanvasGraphChange) error {
	if change.ExpectedRevision < 0 {
		return errors.New("画布内容版本无效")
	}
	if len(change.Nodes)+len(change.Edges)+len(change.DeleteNodeIDs)+len(change.DeleteEdgeIDs) > 10000 {
		return errors.New("单次画布编辑过大")
	}
	if err := canvasGraphIDs(change.DeleteNodeIDs); err != nil {
		return err
	}
	if err := canvasGraphIDs(change.DeleteEdgeIDs); err != nil {
		return err
	}
	nodes, edges := map[string]bool{}, map[string]bool{}
	for _, id := range change.DeleteNodeIDs {
		nodes[id] = true
	}
	for _, id := range change.DeleteEdgeIDs {
		edges[id] = true
	}
	at := now()
	change.StorageObjectIDs = nil
	for i := range change.Nodes {
		node := &change.Nodes[i]
		if node.ID == "" || node.ID != strings.TrimSpace(node.ID) || nodes[node.ID] {
			return errors.New("节点 ID 为空、重复或同时被删除")
		}
		if err := validateCanvasGraphNode(*node); err != nil {
			return err
		}
		nodes[node.ID] = true
		node.UserID, node.ProjectID = scope.UserID, scope.ProjectID
		node.CreatedAt, node.UpdatedAt, node.Revision = at, at, 1
		change.StorageObjectIDs = append(change.StorageObjectIDs, collectServerStorageObjectIDs([]byte(node.ContentJSON))...)
	}
	for i := range change.Edges {
		edge := &change.Edges[i]
		if edge.ID == "" || edge.ID != strings.TrimSpace(edge.ID) || edges[edge.ID] {
			return errors.New("连线 ID 为空、重复或同时被删除")
		}
		if edge.FromNodeID == "" || edge.ToNodeID == "" || edge.FromNodeID == edge.ToNodeID {
			return errors.New("连线端点无效")
		}
		if _, err := canvasObject([]byte(edge.ConfigJSON)); err != nil {
			return err
		}
		edges[edge.ID] = true
		edge.UserID, edge.ProjectID, edge.DeletedAt = scope.UserID, scope.ProjectID, ""
		edge.CreatedAt, edge.UpdatedAt = at, at
		change.StorageObjectIDs = append(change.StorageObjectIDs, collectServerStorageObjectIDs([]byte(edge.ConfigJSON))...)
	}
	if change.ConfigJSON != nil {
		if _, err := canvasObject([]byte(*change.ConfigJSON)); err != nil {
			return err
		}
		change.StorageObjectIDs = append(change.StorageObjectIDs, collectServerStorageObjectIDs([]byte(*change.ConfigJSON))...)
	}
	if change.Revision.ChangeType == "" {
		change.Revision.ChangeType = "edit"
	}
	change.Revision.ID, change.Revision.CreatedBy = newID("canvas-revision"), scope.UserID
	change.Revision.CreatedAt = at
	return nil
}

func canvasGraphIDs(ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || id != strings.TrimSpace(id) || seen[id] {
			return errors.New("画布 ID 为空或重复")
		}
		seen[id] = true
	}
	return nil
}

func validateCanvasGraphNode(node model.CanvasNode) error {
	if node.NodeType == "" || node.CurrentAttemptID != "" || node.DeletedAt != "" {
		return errors.New("节点类型无效，或包含服务端任务指针／删除状态")
	}
	for _, number := range []float64{node.PositionX, node.PositionY, node.Width, node.Height} {
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return errors.New("节点布局必须是有限数值")
		}
	}
	if node.Width <= 0 || node.Height <= 0 || node.Ordinal < 0 {
		return errors.New("节点尺寸或顺序无效")
	}
	content, err := canvasObject([]byte(node.ContentJSON))
	if err != nil {
		return err
	}
	for key := range content {
		if canvasRuntimeMetadata[key] || canvasLayoutMetadata[key] || key == "currentAttemptId" {
			return errors.New("节点内容不能保存运行状态或布局: " + key)
		}
	}
	if metadata, ok := content["metadata"]; ok {
		nested := node
		nested.ContentJSON = string(metadata)
		if err := validateCanvasGraphNode(nested); err != nil {
			return err
		}
	}
	layout, err := canvasObject([]byte(node.LayoutJSON))
	if err != nil {
		return err
	}
	for key, value := range layout {
		if !canvasLayoutMetadata[key] {
			return errors.New("节点布局包含未知字段: " + key)
		}
		if err := validateCanvasWorkspaceNodeField(key, value); err != nil {
			return err
		}
	}
	return nil
}

func SaveCurrentUserCanvasGraphView(ctx context.Context, projectID string,
	view model.CanvasProjectView, expected int) error {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return err
	}
	if expected < 0 {
		return errors.New("画布视图版本无效")
	}
	if err := prepareCanvasGraphView(&view); err != nil {
		return err
	}
	return repository.SaveCanvasGraphView(scope, view, expected)
}

func prepareCanvasGraphView(view *model.CanvasProjectView) error {
	for _, raw := range []string{view.ViewportJSON, view.SidePanelJSON, view.AgentPanelJSON,
		view.AssistantDraft, view.PendingAgentRequest} {
		if raw != "" {
			if _, err := canvasObject([]byte(raw)); err != nil {
				return err
			}
		}
	}
	view.StorageObjectIDs = canvasProjectStorageObjectIDs([]string{view.AssistantDraft, view.PendingAgentRequest})
	view.UpdatedAt = now()
	return nil
}

func CreateCurrentUserCanvasAttempt(ctx context.Context, projectID, nodeID, kind string,
	request json.RawMessage) (model.CanvasGenerationAttempt, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if strings.TrimSpace(nodeID) == "" || (kind != "image" && kind != "audio" && kind != "video") {
		return model.CanvasGenerationAttempt{}, errors.New("生成节点或类型无效")
	}
	if _, err := canvasObject(request); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := validateCanvasAudioRequest(request); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	at := now()
	return repository.CreateCanvasAttempt(model.CanvasGenerationAttempt{ID: newID("canvas-attempt"),
		UserID: scope.UserID, ProjectID: scope.ProjectID, NodeID: nodeID, Kind: kind,
		Status: "queued", RequestJSON: string(request), InputObjectIDs: collectServerStorageObjectIDs(request),
		CreatedAt: at, UpdatedAt: at})
}

// 仅供服务端执行器调用，不为浏览器提供写入任务事实的 HTTP 接口。
func SaveCanvasGenerationResult(ctx context.Context, projectID, attemptID string,
	result repository.CanvasAttemptResult) error {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return err
	}
	if attemptID == "" {
		return errors.New("生成尝试 ID 不能为空")
	}
	if err := prepareCanvasAttemptResult(&result); err != nil {
		return err
	}
	return repository.SaveCanvasAttemptResult(scope, attemptID, result)
}

func prepareCanvasAttemptResult(result *repository.CanvasAttemptResult) error {
	switch result.Status {
	case "queued", "processing", "completed", "failed", "cancelled":
	default:
		return errors.New("生成状态无效")
	}
	if result.Progress < 0 || result.Progress > 100 {
		return errors.New("生成进度无效")
	}
	if result.Status != "completed" && len(result.Outputs) > 0 {
		return errors.New("非成功任务不能提交输出")
	}
	if result.Status == "completed" && len(result.Outputs) == 0 {
		return errors.New("生成成功必须保存输出")
	}
	slots := map[string]map[int]bool{}
	at := now()
	for i := range result.Outputs {
		output := &result.Outputs[i]
		switch output.Role {
		case "primary", "subtitle", "download", "thumbnail", "preview", "additional":
		default:
			return errors.New("生成输出角色无效")
		}
		if slots[output.Role] == nil {
			slots[output.Role] = map[int]bool{}
		}
		if output.Ordinal < 0 || slots[output.Role][output.Ordinal] {
			return errors.New("生成输出槽位重复或无效")
		}
		slots[output.Role][output.Ordinal] = true
		hasObject, hasInline := output.StorageObjectID != "", output.InlineValue != ""
		if hasObject == hasInline || (hasInline && !strings.HasPrefix(output.MimeType, "text/")) {
			return errors.New("生成文件必须引用存储对象，仅文本可使用内联输出")
		}
		if output.Bytes < 0 || output.Width < 0 || output.Height < 0 || output.DurationMs < 0 {
			return errors.New("生成输出尺寸无效")
		}
		if output.MetadataJSON == "" {
			output.MetadataJSON = "{}"
		}
		if _, err := canvasObject([]byte(output.MetadataJSON)); err != nil {
			return err
		}
		output.ID, output.CreatedAt = newID("canvas-output"), at
	}
	result.UpdatedAt = at
	if result.Status == "completed" {
		result.Progress = 100
	}
	if result.Status == "completed" || result.Status == "failed" || result.Status == "cancelled" {
		result.CompletedAt = at
	}
	return nil
}

func StopCurrentUserCanvasAttempt(ctx context.Context, projectID, attemptID string) error {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(attemptID) == "" {
		return errors.New("生成尝试 ID 不能为空")
	}
	return repository.RequestCanvasAttemptCancel(scope, attemptID, now())
}

func RestoreCurrentUserCanvasGraph(ctx context.Context, projectID string, number, expected int) (
	repository.CanvasGraph, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasGraph{}, err
	}
	if number < 1 || expected < 0 {
		return repository.CanvasGraph{}, errors.New("画布版本无效")
	}
	change := repository.CanvasGraphChange{ExpectedRevision: expected, Revision: model.CanvasRevision{
		ID: newID("canvas-revision"), ChangeType: "restore", CreatedBy: scope.UserID, CreatedAt: now()}}
	snapshot, err := repository.GetCanvasGraphRevision(scope, number)
	if err != nil {
		return repository.CanvasGraph{}, err
	}
	change.StorageObjectIDs = canvasGraphRevisionStorageObjectIDs(snapshot)
	return repository.RestoreCanvasGraph(scope, number, change)
}

func canvasGraphRevisionStorageObjectIDs(snapshot repository.CanvasGraphRevision) []string {
	payloads := []string{snapshot.Revision.ConfigJSON}
	for _, node := range snapshot.Nodes {
		payloads = append(payloads, node.ContentJSON)
	}
	for _, edge := range snapshot.Edges {
		payloads = append(payloads, edge.ConfigJSON)
	}
	return canvasProjectStorageObjectIDs(payloads)
}

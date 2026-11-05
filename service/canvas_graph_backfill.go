package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"gorm.io/gorm"
)

// 仅供显式维护命令使用；有任何无法关联的数据时整项目拒绝写入。
func BackfillCurrentUserCanvasGraph(ctx context.Context, db *gorm.DB, projectID string, dryRun bool) (
	repository.CanvasBackfillReport, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return repository.CanvasBackfillReport{}, err
	}
	if db == nil {
		return repository.CanvasBackfillReport{}, errors.New("回填必须显式提供数据库连接")
	}
	return repository.BackfillCanvasGraph(db.WithContext(ctx), scope, dryRun, prepareCanvasBackfill)
}

type canvasBackfillBuilder struct {
	source    repository.CanvasBackfillSource
	data      repository.CanvasBackfillData
	issues    []repository.CanvasBackfillIssue
	runtime   map[string]map[string]json.RawMessage
	objects   map[string]model.StorageObject
	nodes     map[string]int
	taskNodes map[string]string
	taskIDs   map[string]string
	requests  map[string]string
}

func prepareCanvasBackfill(source repository.CanvasBackfillSource) (
	repository.CanvasBackfillData, []repository.CanvasBackfillIssue) {
	b := canvasBackfillBuilder{source: source, nodes: map[string]int{}, taskNodes: map[string]string{},
		taskIDs: map[string]string{}, objects: map[string]model.StorageObject{}, requests: map[string]string{},
		runtime: map[string]map[string]json.RawMessage{}}
	scope := repository.CanvasGraphScope{UserID: source.Project.UserID, ProjectID: source.Project.ID}
	nodes, edges, config, err := backfillCanvasContent(scope, source.Flow.Data, source.Project.WorkspaceData)
	if err != nil {
		b.issue("project", source.Project.ID, err.Error())
		return b.data, b.issues
	}
	b.data.Nodes, b.data.Edges, b.data.ConfigJSON = nodes, edges, config
	b.data.View, err = backfillCanvasView(source.Project)
	if err != nil {
		b.issue("view", source.Project.ID, err.Error())
	}
	if source.Flow.Revision < 1 {
		b.issue("flow", source.Flow.ID, "内容版本必须为正数")
	}
	for i := range b.data.Nodes {
		b.nodes[b.data.Nodes[i].ID] = i
	}
	for _, object := range source.Objects {
		b.objects[object.ID] = object
	}
	b.readTaskPointers()
	b.backfillTasks()
	b.backfillRevisions(scope)
	b.bindCurrentAttempts()
	b.collectProjectRefs()
	b.validateSourceAssociations()
	return b.data, b.issues
}

func (b *canvasBackfillBuilder) validateSourceAssociations() {
	project, flow := b.source.Project, b.source.Flow
	if flow.UserID != project.UserID || flow.ProjectID != project.ID {
		b.issue("flow", flow.ID, "Flow 与项目归属不一致")
	}
	for _, version := range b.source.Versions {
		if version.FlowID != flow.ID {
			b.issue("revision", version.ID, "版本不属于当前 Flow")
		}
	}
	for _, task := range b.source.Images {
		if task.UserID != project.UserID || task.SourceID != project.ID || task.Source != "canvas" {
			b.issue("image_task", task.ID, "任务归属不一致")
		}
	}
	for _, task := range b.source.Audios {
		if task.UserID != project.UserID || task.SourceID != project.ID || task.Source != "canvas" {
			b.issue("audio_task", task.ID, "任务归属不一致")
		}
	}
	for _, task := range b.source.Videos {
		if task.UserID != project.UserID || task.SourceID != project.ID || task.Source != "canvas" {
			b.issue("video_task", task.ID, "任务归属不一致")
		}
	}
}

func (b *canvasBackfillBuilder) issue(resource, id, reason string) {
	b.issues = append(b.issues, repository.CanvasBackfillIssue{Resource: resource, ID: id, Reason: reason})
}

func backfillCanvasContent(scope repository.CanvasGraphScope, raw, workspace string) (
	[]model.CanvasNode, []model.CanvasEdge, string, error) {
	data, err := flowDataFromJSON(raw)
	if err != nil {
		return nil, nil, "", err
	}
	view := map[string]json.RawMessage{}
	if workspace != "" && json.Unmarshal([]byte(workspace), &view) != nil {
		return nil, nil, "", errors.New("工作区数据无效")
	}
	delete(view, "nodeRuntime")
	expanded, err := expandCanvasNodes(data.Nodes, view)
	if err != nil {
		return nil, nil, "", err
	}
	nodes, err := backfillCanvasNodes(expanded)
	if err != nil {
		return nil, nil, "", err
	}
	edges := []model.CanvasEdge{}
	var connections []struct{ ID, FromNodeID, ToNodeID string }
	if json.Unmarshal(data.Connections, &connections) != nil {
		return nil, nil, "", errors.New("连线无效")
	}
	ids := map[string]bool{}
	for _, node := range nodes {
		ids[node.ID] = true
	}
	for i, edge := range connections {
		if !ids[edge.FromNodeID] || !ids[edge.ToNodeID] {
			return nil, nil, "", errors.New("连线端点不存在")
		}
		edges = append(edges, model.CanvasEdge{ID: edge.ID, FromNodeID: edge.FromNodeID,
			ToNodeID: edge.ToNodeID, ConfigJSON: "{}", Ordinal: i})
	}
	config := "{}"
	if len(data.Config) > 0 {
		config = string(data.Config)
	}
	change := repository.CanvasGraphChange{Nodes: nodes, Edges: edges, ConfigJSON: &config}
	if err := prepareCanvasGraphChange(scope, &change); err != nil {
		return nil, nil, "", err
	}
	return change.Nodes, change.Edges, config, nil
}

func backfillCanvasNodes(raw json.RawMessage) ([]model.CanvasNode, error) {
	values, err := canvasNodeMaps(raw)
	if err != nil {
		return nil, err
	}
	nodes := []model.CanvasNode{}
	for i, fields := range values {
		var node struct {
			ID       string                 `json:"id"`
			Type     string                 `json:"type"`
			Title    string                 `json:"title"`
			Position struct{ X, Y float64 } `json:"position"`
			Width    float64                `json:"width"`
			Height   float64                `json:"height"`
		}
		encoded, _ := json.Marshal(fields)
		if err := json.Unmarshal(encoded, &node); err != nil {
			return nil, err
		}
		metadata := map[string]json.RawMessage{}
		if value := fields["metadata"]; len(value) > 0 && json.Unmarshal(value, &metadata) != nil {
			return nil, errors.New("节点 metadata 无效")
		}
		layout := map[string]json.RawMessage{}
		for key, value := range metadata {
			if canvasLayoutMetadata[key] {
				layout[key] = value
				delete(metadata, key)
			}
			if canvasRuntimeMetadata[key] {
				delete(metadata, key)
			}
		}
		fields["metadata"], _ = json.Marshal(metadata)
		for _, key := range []string{"id", "type", "title", "position", "width", "height"} {
			delete(fields, key)
		}
		contentJSON, _ := json.Marshal(fields)
		layoutJSON, _ := json.Marshal(layout)
		nodes = append(nodes, model.CanvasNode{ID: node.ID, NodeType: node.Type, Title: node.Title,
			ContentJSON: string(contentJSON), PositionX: node.Position.X, PositionY: node.Position.Y,
			Width: node.Width, Height: node.Height, LayoutJSON: string(layoutJSON), Ordinal: i})
	}
	return nodes, nil
}

func backfillCanvasView(project model.CanvasProject) (model.CanvasProjectView, error) {
	view := model.CanvasProjectView{UserID: project.UserID, ProjectID: project.ID, Revision: 1,
		UpdatedAt: project.UpdatedAt}
	fields := map[string]json.RawMessage{}
	if project.WorkspaceData != "" && json.Unmarshal([]byte(project.WorkspaceData), &fields) != nil {
		return view, errors.New("工作区数据无效")
	}
	for key, dest := range map[string]*string{"viewport": &view.ViewportJSON, "sidePanel": &view.SidePanelJSON,
		"agentPanel": &view.AgentPanelJSON, "assistantDraft": &view.AssistantDraft,
		"pendingAgentRequest": &view.PendingAgentRequest} {
		value := fields[key]
		if len(value) == 0 || string(value) == "null" {
			continue
		}
		if _, err := canvasObject(value); err != nil {
			return view, err
		}
		*dest = string(value)
	}
	for key, dest := range map[string]any{"backgroundMode": &view.BackgroundMode,
		"showImageInfo": &view.ShowImageInfo, "activeChatId": &view.ActiveChatID} {
		if raw := fields[key]; len(raw) > 0 && json.Unmarshal(raw, dest) != nil {
			return view, errors.New("界面字段无效: " + key)
		}
	}
	return view, nil
}

func (b *canvasBackfillBuilder) backfillRevisions(scope repository.CanvasGraphScope) {
	seen := map[int]bool{}
	for _, old := range b.source.Versions {
		if old.Revision < 1 || seen[old.Revision] || old.Revision > b.source.Flow.Revision {
			b.issue("revision", old.ID, "版本号无效或重复")
			continue
		}
		seen[old.Revision] = true
		// 旧版本未保存布局时不能把当前布局伪装成历史布局，缺失布局使用既有默认值。
		nodes, edges, config, err := backfillCanvasContent(scope, old.Data, "{}")
		if err != nil {
			b.issue("revision", old.ID, err.Error())
			continue
		}
		revision := repository.CanvasGraphRevision{Revision: model.CanvasRevision{ID: newID("canvas-revision"),
			UserID: scope.UserID, ProjectID: scope.ProjectID, Revision: old.Revision, ConfigJSON: config,
			ChangeType: old.ChangeType, CreatedBy: old.CreatedBy, CreatedAt: old.CreatedAt}}
		for _, node := range nodes {
			revision.Nodes = append(revision.Nodes, model.CanvasRevisionNode{RevisionID: revision.Revision.ID,
				NodeID: node.ID, NodeType: node.NodeType, Title: node.Title, ContentJSON: node.ContentJSON,
				PositionX: node.PositionX, PositionY: node.PositionY, Width: node.Width, Height: node.Height,
				LayoutJSON: node.LayoutJSON, Ordinal: node.Ordinal})
		}
		for _, edge := range edges {
			revision.Edges = append(revision.Edges, model.CanvasRevisionEdge{RevisionID: revision.Revision.ID,
				EdgeID: edge.ID, FromNodeID: edge.FromNodeID, ToNodeID: edge.ToNodeID,
				ConfigJSON: edge.ConfigJSON, Ordinal: edge.Ordinal})
		}
		b.data.Revisions = append(b.data.Revisions, revision)
	}
	if !seen[b.source.Flow.Revision] {
		b.issue("flow", b.source.Flow.ID, "缺少当前版本快照")
	}
}

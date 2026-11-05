package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"gorm.io/gorm"
)

type canvasProjectMetadata struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
	FlowRevision int    `json:"flowRevision"`
}

type flowData struct {
	Nodes       json.RawMessage `json:"nodes"`
	Connections json.RawMessage `json:"connections"`
	Config      json.RawMessage `json:"config,omitempty"`
}

type CanvasFlowVersion struct {
	FlowID     string          `json:"flowId"`
	Revision   int             `json:"revision"`
	Data       json.RawMessage `json:"data"`
	CreatedBy  string          `json:"createdBy"`
	ChangeType string          `json:"changeType"`
	CreatedAt  string          `json:"createdAt"`
}

type FlowRevisionConflictError struct {
	CurrentRevision int
}

func (e FlowRevisionConflictError) Error() string { return "flow revision conflict" }
func (e FlowRevisionConflictError) SafeMessage() string {
	return "画布版本已更新，请重新加载后再保存"
}

func splitCanvasProject(raw json.RawMessage, userID string) (model.CanvasProject, model.Flow, int, error) {
	var values map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &values) != nil {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布项目数据无效")
	}
	var metadata canvasProjectMetadata
	if err := json.Unmarshal(raw, &metadata); err != nil {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布项目数据无效")
	}
	metadata.ID = strings.TrimSpace(metadata.ID)
	metadata.Title = strings.TrimSpace(metadata.Title)
	metadata.CreatedAt = strings.TrimSpace(metadata.CreatedAt)
	metadata.UpdatedAt = strings.TrimSpace(metadata.UpdatedAt)
	if metadata.ID == "" || metadata.CreatedAt == "" || metadata.UpdatedAt == "" {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布项目数据无效")
	}

	nodes := values["nodes"]
	connections := values["connections"]
	if len(nodes) == 0 {
		nodes = json.RawMessage("[]")
	}
	if len(connections) == 0 {
		connections = json.RawMessage("[]")
	}
	var nodeList []json.RawMessage
	var connectionList []json.RawMessage
	if json.Unmarshal(nodes, &nodeList) != nil || json.Unmarshal(connections, &connectionList) != nil {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布 Flow 数据无效")
	}
	nodes, layouts, runtime, err := splitCanvasNodes(nodes)
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, 0, err
	}
	var config json.RawMessage
	if value, ok := values["agentConfig"]; ok {
		config, _ = json.Marshal(map[string]json.RawMessage{"agentConfig": value})
	} else if value, ok := values["config"]; ok {
		config = value
	}
	flow := flowData{Nodes: nodes, Connections: connections, Config: config}
	flowJSON, err := json.Marshal(flow)
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布 Flow 数据无效")
	}
	workspace := map[string]json.RawMessage{"nodeLayouts": layouts, "nodeRuntime": runtime}
	metadataValues := map[string]json.RawMessage{}
	for key, value := range values {
		if canvasWorkspaceFields[key] {
			workspace[key] = value
		}
		if key == "cover" || key == "autoTitlePending" {
			metadataValues[key] = value
		}
	}
	metadataJSON, _ := json.Marshal(metadataValues)
	workspaceJSON, err := json.Marshal(workspace)
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布工作区数据无效")
	}
	flowID := ""
	if value, ok := values["flowId"]; ok {
		_ = json.Unmarshal(value, &flowID)
	}
	if strings.TrimSpace(flowID) == "" {
		flowID = newID("flow")
	}
	return model.CanvasProject{
			UserID:            strings.TrimSpace(userID),
			ID:                metadata.ID,
			Title:             metadata.Title,
			WorkspaceData:     string(workspaceJSON),
			MetadataData:      string(metadataJSON),
			MetadataRevision:  1,
			WorkspaceRevision: 1,
			CreatedAt:         metadata.CreatedAt,
			UpdatedAt:         metadata.UpdatedAt,
		}, model.Flow{
			ID:        flowID,
			UserID:    strings.TrimSpace(userID),
			ProjectID: metadata.ID,
			Name:      metadata.Title,
			Data:      string(flowJSON),
			CreatedAt: metadata.CreatedAt,
			UpdatedAt: metadata.UpdatedAt,
		}, metadata.FlowRevision, nil
}

func flowDataFromJSON(raw string) (flowData, error) {
	var data flowData
	if strings.TrimSpace(raw) == "" {
		data.Nodes = json.RawMessage("[]")
		data.Connections = json.RawMessage("[]")
		return data, nil
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return flowData{}, errors.New("画布 Flow 数据无效")
	}
	if len(data.Nodes) == 0 {
		data.Nodes = json.RawMessage("[]")
	}
	if len(data.Connections) == 0 {
		data.Connections = json.RawMessage("[]")
	}
	var nodes []json.RawMessage
	var connections []json.RawMessage
	if json.Unmarshal(data.Nodes, &nodes) != nil || json.Unmarshal(data.Connections, &connections) != nil {
		return flowData{}, errors.New("画布 Flow 数据无效")
	}
	return data, nil
}

func composeCanvasProject(project model.CanvasProject, flow model.Flow) (json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if strings.TrimSpace(project.WorkspaceData) != "" {
		if err := json.Unmarshal([]byte(project.WorkspaceData), &values); err != nil {
			return nil, errors.New("画布工作区数据无效")
		}
	}
	data, err := flowDataFromJSON(flow.Data)
	if err != nil {
		return nil, err
	}
	values["chatSessions"] = json.RawMessage("[]")
	values["agentConfig"] = json.RawMessage("null")
	values["autoTitlePending"] = json.RawMessage("false")
	values["id"], _ = json.Marshal(project.ID)
	values["graphVersion"], _ = json.Marshal(project.GraphVersion)
	values["runtimeRevision"], _ = json.Marshal(project.RuntimeRevision)
	values["title"], _ = json.Marshal(project.Title)
	values["createdAt"], _ = json.Marshal(project.CreatedAt)
	values["updatedAt"], _ = json.Marshal(project.UpdatedAt)
	values["flowId"], _ = json.Marshal(flow.ID)
	values["flowRevision"], _ = json.Marshal(flow.Revision)
	values["metadataRevision"], _ = json.Marshal(project.MetadataRevision)
	values["workspaceRevision"], _ = json.Marshal(project.WorkspaceRevision)
	values["nodes"], err = expandCanvasNodes(data.Nodes, values)
	if err != nil {
		return nil, err
	}
	delete(values, "nodeLayouts")
	delete(values, "nodeRuntime")
	if project.MetadataData != "" {
		metadata, err := canvasObject([]byte(project.MetadataData))
		if err != nil {
			return nil, err
		}
		for key, value := range metadata {
			values[key] = value
		}
	}
	values["connections"] = data.Connections
	if len(data.Config) > 0 {
		var config map[string]json.RawMessage
		if json.Unmarshal(data.Config, &config) != nil {
			return nil, errors.New("画布配置无效")
		}
		if value, ok := config["agentConfig"]; ok {
			values["agentConfig"] = value
		}
	}
	result, err := json.Marshal(values)
	if err != nil {
		return nil, errors.New("画布项目数据序列化失败")
	}
	return result, nil
}

func canvasProjectStorageJSON(project model.CanvasProject) (string, error) {
	if project.GraphVersion == 1 {
		graph, err := repository.GetCanvasGraph(repository.CanvasGraphScope{UserID: project.UserID, ProjectID: project.ID})
		if err != nil {
			return "", err
		}
		data, err := composeCanvasGraph(graph)
		return string(data), err
	}
	flow, err := repository.GetUserFlow(project.UserID, project.ID)
	if err == nil {
		data, composeErr := composeCanvasProject(project, flow)
		if composeErr != nil {
			return "", composeErr
		}
		return string(data), nil
	}
	return "", err
}

func canvasProjectData(projects []model.CanvasProject, flows map[string]model.Flow) ([]json.RawMessage, error) {
	result := make([]json.RawMessage, 0, len(projects))
	for _, project := range projects {
		if project.GraphVersion == 1 {
			data, err := canvasProjectStorageJSON(project)
			if err != nil {
				return nil, err
			}
			result = append(result, json.RawMessage(data))
			continue
		}
		flow := flows[project.ID]
		if flow.ProjectID == "" {
			return nil, errors.New("画布 Flow 不存在")
		}
		data, err := composeCanvasProject(project, flow)
		if err != nil {
			return nil, err
		}
		result = append(result, data)
	}
	return result, nil
}

func CurrentUserCanvasProjects(ctx context.Context) ([]json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	projects, err := repository.ListUserCanvasProjects(user.ID)
	if err != nil {
		return nil, err
	}
	flows, err := repository.ListUserFlows(user.ID)
	if err != nil {
		return nil, err
	}
	flowByProject := make(map[string]model.Flow, len(flows))
	for _, flow := range flows {
		flowByProject[flow.ProjectID] = flow
	}
	return canvasProjectData(projects, flowByProject)
}

func CurrentUserCanvasProjectRevision(ctx context.Context, projectID string) (model.CanvasProjectRevision, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return model.CanvasProjectRevision{}, errors.New("请先登录")
	}
	if strings.TrimSpace(projectID) == "" {
		return model.CanvasProjectRevision{}, errors.New("画布 ID 不能为空")
	}
	revision, err := repository.GetUserCanvasProjectRevision(user.ID, projectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return revision, repository.ErrCanvasProjectDeleted
	}
	return revision, err
}

func CurrentUserCanvasProject(ctx context.Context, projectID string) (json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	project, flow, err := repository.GetUserCanvasProjectBundle(user.ID, projectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.ErrCanvasProjectDeleted
	}
	if err != nil {
		return nil, err
	}
	if project.GraphVersion == 1 {
		graph, err := repository.GetCanvasGraph(repository.CanvasGraphScope{UserID: user.ID, ProjectID: project.ID})
		if err != nil {
			return nil, err
		}
		return composeCanvasGraph(graph)
	}
	if flow.ProjectID == "" {
		return nil, errors.New("画布 Flow 不存在")
	}
	return composeCanvasProject(project, flow)
}

func SaveCurrentUserCanvasProject(ctx context.Context, raw json.RawMessage, expectedRevision int, changeType string) (json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	project, flow, embeddedRevision, err := splitCanvasProject(raw, user.ID)
	if err != nil {
		return nil, err
	}
	if expectedRevision < 0 {
		expectedRevision = embeddedRevision
	}
	if changeType == "" {
		changeType = "autosave"
	}
	flow.UpdatedAt = project.UpdatedAt
	// Every changed semantic save is recoverable.
	version := &model.FlowVersion{ID: newID("flow-version"), Data: flow.Data, CreatedBy: user.ID, ChangeType: changeType, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	savedProject, savedFlow, err := repository.SaveCanvasProjectBundle(project, flow, expectedRevision, version)
	if errors.Is(err, repository.ErrFlowRevisionConflict) {
		current, currentErr := repository.GetUserFlow(user.ID, project.ID)
		if currentErr == nil {
			return nil, FlowRevisionConflictError{CurrentRevision: current.Revision}
		}
		return nil, FlowRevisionConflictError{CurrentRevision: expectedRevision}
	}
	if err != nil {
		return nil, err
	}
	result, err := composeCanvasProject(savedProject, savedFlow)
	if err != nil {
		return nil, err
	}
	if err := syncJSONStorageRefs(ctx, user.ID, model.StorageRefProject, savedProject.ID, result); err != nil {
		return nil, err
	}
	syncCanvasStorageOrigins(user.ID, savedProject.ID, string(result))
	return result, nil
}

func ListCurrentUserFlowVersions(ctx context.Context, projectID string) ([]CanvasFlowVersion, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	items, err := repository.ListUserFlowVersions(user.ID, projectID)
	if err != nil {
		return nil, err
	}
	result := make([]CanvasFlowVersion, 0, len(items))
	for _, item := range items {
		result = append(result, CanvasFlowVersion{FlowID: item.FlowID, Revision: item.Revision, Data: json.RawMessage(item.Data), CreatedBy: item.CreatedBy, ChangeType: item.ChangeType, CreatedAt: item.CreatedAt})
	}
	return result, nil
}

func GetCurrentUserFlowVersion(ctx context.Context, projectID string, revision int) (CanvasFlowVersion, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return CanvasFlowVersion{}, errors.New("请先登录")
	}
	_, item, err := repository.GetUserFlowVersion(user.ID, projectID, revision)
	if err != nil {
		return CanvasFlowVersion{}, err
	}
	return CanvasFlowVersion{FlowID: item.FlowID, Revision: item.Revision, Data: json.RawMessage(item.Data), CreatedBy: item.CreatedBy, ChangeType: item.ChangeType, CreatedAt: item.CreatedAt}, nil
}

func RestoreCurrentUserFlow(ctx context.Context, projectID string, revision, expectedRevision int) (json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	_, version, err := repository.GetUserFlowVersion(user.ID, projectID, revision)
	if err != nil {
		return nil, err
	}
	flow, err := repository.RestoreCanvasFlow(user.ID, projectID, expectedRevision, version.Data, time.Now().UTC().Format(time.RFC3339Nano), user.ID)
	if errors.Is(err, repository.ErrFlowRevisionConflict) {
		current, currentErr := repository.GetUserFlow(user.ID, projectID)
		if currentErr == nil {
			return nil, FlowRevisionConflictError{CurrentRevision: current.Revision}
		}
		return nil, FlowRevisionConflictError{CurrentRevision: expectedRevision}
	}
	if err != nil {
		return nil, err
	}
	projects, err := repository.ListUserCanvasProjects(user.ID)
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		if project.ID == projectID {
			result, composeErr := composeCanvasProject(project, flow)
			if composeErr != nil {
				return nil, composeErr
			}
			if refErr := syncJSONStorageRefs(ctx, user.ID, model.StorageRefProject, project.ID, result); refErr != nil {
				return nil, refErr
			}
			return result, nil
		}
	}
	return nil, errors.New("画布项目不存在")
}

func DeleteCurrentUserCanvasProjects(ctx context.Context, projectIDs []string) error {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return errors.New("请先登录")
	}
	ids := uniqueTrimmedStorageIDs(projectIDs)
	if len(ids) == 0 {
		return errors.New("画布项目参数无效")
	}
	objectIDs, err := collectProjectReleaseObjectIDs(user.ID, ids)
	if err != nil {
		return err
	}
	if err := repository.SoftDeleteUserCanvasProjects(user.ID, ids, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	for _, projectID := range ids {
		if err := syncJSONStorageRefs(ctx, user.ID, model.StorageRefProject, projectID, nil); err != nil {
			return err
		}
		if err := deleteCanvasProjectTasksAndRefs(user.ID, projectID); err != nil {
			return err
		}
	}
	return releaseUnreferencedStorageObjects(ctx, user.ID, objectIDs)
}

func collectProjectReleaseObjectIDs(userID string, projectIDs []string) ([]string, error) {
	projectSet := map[string]struct{}{}
	for _, id := range projectIDs {
		projectSet[id] = struct{}{}
	}
	refs, err := repository.ListStorageObjectRefsByUser(userID)
	if err != nil {
		return nil, err
	}
	objectIDs := make([]string, 0)
	operationProjects, err := canvasTaskSourceByID(userID)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if ref.RefType == model.StorageRefProject {
			if _, ok := projectSet[ref.RefID]; ok {
				objectIDs = append(objectIDs, ref.ObjectID)
			}
		} else if ref.RefType == model.StorageRefImageOperation {
			if _, ok := projectSet[operationProjects[ref.RefID]]; ok {
				objectIDs = append(objectIDs, ref.ObjectID)
			}
		}
	}
	for _, projectID := range projectIDs {
		images, err := repository.ListUserCanvasImageTasksBySource(userID, projectID, nil)
		if err != nil {
			return nil, err
		}
		for _, task := range images {
			if id := serverStorageObjectID(task.StorageKey); id != "" {
				objectIDs = append(objectIDs, id)
			}
		}
		audios, err := repository.ListUserCanvasAudioTasksBySource(userID, projectID, nil)
		if err != nil {
			return nil, err
		}
		for _, task := range audios {
			if id := serverStorageObjectID(task.StorageKey); id != "" {
				objectIDs = append(objectIDs, id)
			}
		}
	}
	return objectIDs, nil
}

func deleteCanvasProjectTasksAndRefs(userID, projectID string) error {
	images, err := repository.ListUserCanvasImageTasksBySource(userID, projectID, nil)
	if err != nil {
		return err
	}
	audios, err := repository.ListUserCanvasAudioTasksBySource(userID, projectID, nil)
	if err != nil {
		return err
	}
	if err := repository.DeleteUserCanvasTasks(userID, projectID, nil); err != nil {
		return err
	}
	for _, task := range images {
		if err := syncTaskStorageRef(userID, model.StorageRefCanvasImageTask, task.ID, ""); err != nil {
			return err
		}
	}
	for _, task := range audios {
		if err := syncTaskStorageRef(userID, model.StorageRefCanvasAudioTask, task.ID, ""); err != nil {
			return err
		}
	}
	return nil
}

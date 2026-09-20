package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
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
	flow := flowData{Nodes: nodes, Connections: connections, Config: values["config"]}
	flowJSON, err := json.Marshal(flow)
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, 0, errors.New("画布 Flow 数据无效")
	}
	workspace := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		switch key {
		case "id", "title", "createdAt", "updatedAt", "nodes", "connections", "config", "flowId", "flowRevision":
			continue
		default:
			workspace[key] = value
		}
	}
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
			UserID:        strings.TrimSpace(userID),
			ID:            metadata.ID,
			Title:         metadata.Title,
			WorkspaceData: string(workspaceJSON),
			CreatedAt:     metadata.CreatedAt,
			UpdatedAt:     metadata.UpdatedAt,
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
	values["id"], _ = json.Marshal(project.ID)
	values["title"], _ = json.Marshal(project.Title)
	values["createdAt"], _ = json.Marshal(project.CreatedAt)
	values["updatedAt"], _ = json.Marshal(project.UpdatedAt)
	values["flowId"], _ = json.Marshal(flow.ID)
	values["flowRevision"], _ = json.Marshal(flow.Revision)
	values["nodes"] = data.Nodes
	values["connections"] = data.Connections
	if len(data.Config) > 0 {
		values["config"] = data.Config
	}
	result, err := json.Marshal(values)
	if err != nil {
		return nil, errors.New("画布项目数据序列化失败")
	}
	return result, nil
}

func canvasProjectStorageJSON(project model.CanvasProject) (string, error) {
	flow, err := repository.GetUserFlow(project.UserID, project.ID)
	if err == nil {
		data, composeErr := composeCanvasProject(project, flow)
		if composeErr != nil {
			return "", composeErr
		}
		return string(data), nil
	}
	if strings.TrimSpace(project.ProjectData) != "" {
		return project.ProjectData, nil
	}
	return "", err
}

func canvasProjectData(projects []model.CanvasProject, flows map[string]model.Flow) ([]json.RawMessage, error) {
	result := make([]json.RawMessage, 0, len(projects))
	for _, project := range projects {
		flow := flows[project.ID]
		if flow.ProjectID == "" {
			flow = model.Flow{ID: newID("flow"), ProjectID: project.ID, Data: `{"nodes":[],"connections":[]}`, Revision: 0}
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

func SaveCurrentUserCanvasProject(ctx context.Context, raw json.RawMessage, expectedRevision int, createVersion bool, changeType string) (json.RawMessage, error) {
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
	version := (*model.FlowVersion)(nil)
	if createVersion {
		version = &model.FlowVersion{ID: newID("flow-version"), Data: flow.Data, CreatedBy: user.ID, ChangeType: changeType, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	}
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
	if err := syncJSONStorageRefs(user.ID, model.StorageRefProject, savedProject.ID, result); err != nil {
		return nil, err
	}
	syncCanvasStorageOrigins(user.ID, savedProject.ID, string(result))
	return result, nil
}

func SyncCurrentUserCanvasProjects(ctx context.Context, rawProjects []json.RawMessage) ([]json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	for _, raw := range rawProjects {
		var metadata canvasProjectMetadata
		if json.Unmarshal(raw, &metadata) != nil {
			return nil, errors.New("画布项目参数无效")
		}
		if _, err := SaveCurrentUserCanvasProject(ctx, raw, metadata.FlowRevision, false, "autosave"); err != nil {
			return nil, err
		}
	}
	return CurrentUserCanvasProjects(ctx)
}

func MigrateLegacyCanvasProjects() error {
	projects, err := repository.ListCanvasProjectsForMigration()
	if err != nil {
		return err
	}
	for _, project := range projects {
		composed, flow, _, err := splitCanvasProject([]byte(project.ProjectData), project.UserID)
		if err != nil {
			return err
		}
		flow.Revision = 0
		if err := repository.CompleteCanvasProjectMigration(composed, flow); err != nil {
			return err
		}
	}
	return nil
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
			if refErr := syncJSONStorageRefs(user.ID, model.StorageRefProject, project.ID, result); refErr != nil {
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
		if err := syncJSONStorageRefs(user.ID, model.StorageRefProject, projectID, nil); err != nil {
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
	for _, ref := range refs {
		if ref.RefType == model.StorageRefProject {
			if _, ok := projectSet[ref.RefID]; ok {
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

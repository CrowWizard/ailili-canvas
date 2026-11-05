package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

var canvasLayoutMetadata = map[string]bool{"fontSize": true, "freeResize": true, "imageBatchExpanded": true, "sequenceExpanded": true}
var canvasRuntimeMetadata = map[string]bool{"status": true, "errorDetails": true, "generationDurationMs": true, "startedAt": true, "generationStoppedAt": true, "progress": true, "imageTaskId": true, "imageTaskPhase": true, "imageTaskConfirmationStartedAt": true, "imageTaskResultId": true, "videoTaskId": true, "videoTaskVideoId": true, "audioTaskId": true, "audioTaskPhase": true, "audioTaskResultId": true, "cancelRequestedAt": true, "sequenceStatus": true, "composeStartedAt": true}
var canvasWorkspaceFields = map[string]bool{"viewport": true, "sidePanel": true, "agentPanel": true, "backgroundMode": true, "showImageInfo": true, "activeChatId": true, "assistantDraft": true, "pendingAgentRequest": true}

func canvasObject(raw []byte) (map[string]json.RawMessage, error) {
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, errors.New("画布数据必须是对象")
	}
	return values, nil
}

func canvasNodeMaps(raw json.RawMessage) ([]map[string]json.RawMessage, error) {
	var nodes []map[string]json.RawMessage
	if json.Unmarshal(raw, &nodes) != nil || nodes == nil {
		return nil, errors.New("画布节点数据无效")
	}
	seen := map[string]bool{}
	for _, node := range nodes {
		var id string
		if node == nil || json.Unmarshal(node["id"], &id) != nil || strings.TrimSpace(id) == "" || seen[id] {
			return nil, errors.New("画布节点 ID 无效或重复")
		}
		seen[id] = true
	}
	return nodes, nil
}

// Split expanded nodes once at the transport boundary. Only semantic node data enters a Flow.
func splitCanvasNodes(raw json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
	nodes, err := canvasNodeMaps(raw)
	if err != nil {
		return nil, nil, nil, err
	}
	layouts, runtime := map[string]map[string]json.RawMessage{}, map[string]map[string]json.RawMessage{}
	for _, node := range nodes {
		var id string
		_ = json.Unmarshal(node["id"], &id)
		layout, state := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		for _, key := range []string{"position", "width", "height"} {
			if value, ok := node[key]; ok {
				layout[key] = value
				delete(node, key)
			}
		}
		if rawMetadata, ok := node["metadata"]; ok && !bytes.Equal(rawMetadata, []byte("null")) {
			metadata, err := canvasObject(rawMetadata)
			if err != nil {
				return nil, nil, nil, err
			}
			for key, value := range metadata {
				if canvasLayoutMetadata[key] {
					layout[key] = value
					delete(metadata, key)
				}
				if canvasRuntimeMetadata[key] {
					state[key] = value
					delete(metadata, key)
				}
			}
			if len(metadata) == 0 {
				delete(node, "metadata")
			} else {
				node["metadata"], _ = json.Marshal(metadata)
			}
		} else {
			delete(node, "metadata")
		}
		if len(layout) > 0 {
			layouts[id] = layout
		}
		if len(state) > 0 {
			runtime[id] = state
		}
	}
	semantic, err := json.Marshal(nodes)
	if err != nil {
		return nil, nil, nil, err
	}
	layoutJSON, _ := json.Marshal(layouts)
	runtimeJSON, _ := json.Marshal(runtime)
	return semantic, layoutJSON, runtimeJSON, nil
}

func expandCanvasNodes(raw json.RawMessage, workspace map[string]json.RawMessage) (json.RawMessage, error) {
	nodes, err := canvasNodeMaps(raw)
	if err != nil {
		return nil, err
	}
	layouts, runtime := map[string]map[string]json.RawMessage{}, map[string]map[string]json.RawMessage{}
	if data := workspace["nodeLayouts"]; len(data) > 0 && json.Unmarshal(data, &layouts) != nil {
		return nil, errors.New("画布布局数据无效")
	}
	if data := workspace["nodeRuntime"]; len(data) > 0 && json.Unmarshal(data, &runtime) != nil {
		return nil, errors.New("画布运行状态无效")
	}
	for index, node := range nodes {
		var id string
		_ = json.Unmarshal(node["id"], &id)
		metadata := map[string]json.RawMessage{}
		if data := node["metadata"]; len(data) > 0 {
			_ = json.Unmarshal(data, &metadata)
		}
		for key, value := range layouts[id] {
			if key == "position" || key == "width" || key == "height" {
				node[key] = value
			} else if canvasLayoutMetadata[key] {
				metadata[key] = value
			}
		}
		for key, value := range runtime[id] {
			if canvasRuntimeMetadata[key] {
				metadata[key] = value
			}
		}
		if value, ok := node["position"]; !ok || validateCanvasWorkspaceNodeField("position", value) != nil {
			node["position"], _ = json.Marshal(map[string]int{"x": (index % 4) * 360, "y": (index / 4) * 280})
		}
		if value, ok := node["width"]; !ok || validateCanvasWorkspaceNodeField("width", value) != nil {
			node["width"] = json.RawMessage("320")
		}
		if value, ok := node["height"]; !ok || validateCanvasWorkspaceNodeField("height", value) != nil {
			node["height"] = json.RawMessage("240")
		}
		if len(metadata) > 0 {
			node["metadata"], _ = json.Marshal(metadata)
		}
	}
	return json.Marshal(nodes)
}

func mergeCanvasWorkspace(project *model.CanvasProject, flow model.Flow, patch map[string]json.RawMessage) error {
	workspace := map[string]json.RawMessage{}
	if project.WorkspaceData != "" && json.Unmarshal([]byte(project.WorkspaceData), &workspace) != nil {
		return errors.New("画布工作区数据无效")
	}
	data, err := flowDataFromJSON(flow.Data)
	if err != nil {
		return err
	}
	nodes, err := canvasNodeMaps(data.Nodes)
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, node := range nodes {
		var id string
		_ = json.Unmarshal(node["id"], &id)
		ids[id] = true
	}
	for key, value := range patch {
		if key != "nodeLayouts" && key != "nodeRuntime" {
			if !canvasWorkspaceFields[key] {
				return errors.New("工作区补丁包含未知或内容字段: " + key)
			}
			if bytes.Equal(value, []byte("null")) {
				delete(workspace, key)
			} else {
				workspace[key] = value
			}
			continue
		}
		entries, err := canvasObject(value)
		if err != nil {
			return err
		}
		stored := map[string]map[string]json.RawMessage{}
		if raw := workspace[key]; len(raw) > 0 && json.Unmarshal(raw, &stored) != nil {
			return errors.New("画布工作区节点数据无效")
		}
		for id, raw := range entries {
			if !ids[id] {
				return errors.New("工作区补丁引用不存在或已删除的节点: " + id)
			}
			fields, err := canvasObject(raw)
			if err != nil {
				return err
			}
			if stored[id] == nil {
				stored[id] = map[string]json.RawMessage{}
			}
			for field, fieldValue := range fields {
				allowed := canvasRuntimeMetadata[field]
				if key == "nodeLayouts" {
					allowed = canvasLayoutMetadata[field] || field == "position" || field == "width" || field == "height"
				}
				if !allowed {
					return errors.New("工作区补丁包含未知或内容字段: " + field)
				}
				if bytes.Equal(fieldValue, []byte("null")) {
					if field == "position" || field == "width" || field == "height" {
						return errors.New("节点位置和尺寸不能为空")
					}
					delete(stored[id], field)
				} else {
					if err := validateCanvasWorkspaceNodeField(field, fieldValue); err != nil {
						return err
					}
					stored[id][field] = fieldValue
				}
			}
			if len(stored[id]) == 0 {
				delete(stored, id)
			}
		}
		if len(stored) > 0 || len(workspace[key]) > 0 {
			workspace[key], _ = json.Marshal(stored)
		}
	}
	encoded, err := json.Marshal(workspace)
	if err != nil {
		return err
	}
	project.WorkspaceData = string(encoded)
	return nil
}

func validateCanvasWorkspaceNodeField(field string, value json.RawMessage) error {
	invalid := errors.New("节点工作区字段格式无效: " + field)
	switch field {
	case "position":
		position, err := canvasObject(value)
		if err != nil || len(position) != 2 {
			return invalid
		}
		for _, axis := range []string{"x", "y"} {
			var number float64
			if json.Unmarshal(position[axis], &number) != nil || bytes.Equal(position[axis], []byte("null")) {
				return invalid
			}
		}
	case "width", "height", "fontSize", "generationDurationMs", "startedAt", "progress", "composeStartedAt":
		var number float64
		if json.Unmarshal(value, &number) != nil || ((field == "width" || field == "height" || field == "fontSize") && number <= 0) {
			return invalid
		}
	case "freeResize", "imageBatchExpanded", "sequenceExpanded":
		var flag bool
		if json.Unmarshal(value, &flag) != nil {
			return invalid
		}
	default:
		var text string
		if json.Unmarshal(value, &text) != nil {
			return invalid
		}
	}
	return nil
}

// Metadata revisions are independent from semantic content conflicts.
type CanvasMetadataConflictError struct{ CurrentRevision int }

func (e CanvasMetadataConflictError) Error() string { return "canvas metadata revision conflict" }
func (e CanvasMetadataConflictError) SafeMessage() string {
	return "画布信息已更新，请重新加载后再保存"
}

type CanvasProjectPatchError struct{ Cause error }

func (e CanvasProjectPatchError) Error() string       { return e.Cause.Error() }
func (e CanvasProjectPatchError) SafeMessage() string { return e.Cause.Error() }

func SaveCurrentUserCanvasWorkspace(ctx context.Context, projectID string, raw json.RawMessage) (json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	patch, err := canvasObject(raw)
	if err != nil {
		return nil, CanvasProjectPatchError{err}
	}
	project, flow, err := repository.UpdateCanvasProjectState(user.ID, projectID, func(project *model.CanvasProject, flow *model.Flow) error {
		before := project.WorkspaceData
		if err := mergeCanvasWorkspace(project, *flow, patch); err != nil {
			return CanvasProjectPatchError{err}
		}
		if !canvasJSONEqual(before, project.WorkspaceData) {
			project.WorkspaceRevision++
			project.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return composeCanvasProject(project, flow)
}

func canvasJSONEqual(a, b string) bool {
	var left, right any
	l, r := json.NewDecoder(strings.NewReader(a)), json.NewDecoder(strings.NewReader(b))
	l.UseNumber()
	r.UseNumber()
	if l.Decode(&left) != nil || r.Decode(&right) != nil {
		return a == b
	}
	return reflect.DeepEqual(left, right)
}

func SaveCurrentUserCanvasMetadata(ctx context.Context, projectID string, raw json.RawMessage) (json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	patch, err := canvasObject(raw)
	if err != nil {
		return nil, CanvasProjectPatchError{err}
	}
	var expected int
	if revision, ok := patch["metadataRevision"]; !ok || bytes.Equal(revision, []byte("null")) || json.Unmarshal(revision, &expected) != nil || expected < 0 {
		return nil, CanvasProjectPatchError{errors.New("画布信息版本无效")}
	}
	for key, value := range patch {
		switch key {
		case "metadataRevision":
		case "title":
			var title string
			if json.Unmarshal(value, &title) != nil || strings.TrimSpace(title) == "" {
				return nil, CanvasProjectPatchError{errors.New("画布标题不能为空")}
			}
		case "cover":
			var cover any
			if json.Unmarshal(value, &cover) != nil {
				return nil, CanvasProjectPatchError{errors.New("画布封面无效")}
			}
		case "autoTitlePending":
			var pending bool
			if !bytes.Equal(value, []byte("null")) && json.Unmarshal(value, &pending) != nil {
				return nil, CanvasProjectPatchError{errors.New("画布标题状态无效")}
			}
		default:
			return nil, CanvasProjectPatchError{errors.New("画布信息补丁包含未知字段: " + key)}
		}
	}
	project, flow, err := repository.UpdateCanvasProjectMetadata(user.ID, projectID, func(project *model.CanvasProject, flow *model.Flow) error {
		return applyCanvasMetadata(project, flow, patch, expected)
	})
	if err != nil {
		return nil, err
	}
	if project.GraphVersion == 1 {
		graph, err := repository.GetCanvasGraph(repository.CanvasGraphScope{UserID: user.ID, ProjectID: projectID})
		if err != nil {
			return nil, err
		}
		return composeCanvasGraph(graph)
	}
	return composeCanvasProject(project, flow)
}

func applyCanvasMetadata(project *model.CanvasProject, flow *model.Flow, patch map[string]json.RawMessage, expected int) error {
	if project.MetadataRevision != expected {
		return CanvasMetadataConflictError{project.MetadataRevision}
	}
	metadata := map[string]json.RawMessage{}
	if project.MetadataData != "" && json.Unmarshal([]byte(project.MetadataData), &metadata) != nil {
		return errors.New("画布信息数据无效")
	}
	before, title := project.MetadataData, project.Title
	for key, value := range patch {
		switch key {
		case "title":
			_ = json.Unmarshal(value, &project.Title)
			project.Title = strings.TrimSpace(project.Title)
			flow.Name = project.Title
		case "cover", "autoTitlePending":
			if bytes.Equal(value, []byte("null")) {
				delete(metadata, key)
			} else {
				metadata[key] = value
			}
		}
	}
	encoded, _ := json.Marshal(metadata)
	project.MetadataData = string(encoded)
	if title != project.Title || !canvasJSONEqual(before, project.MetadataData) {
		project.MetadataRevision++
		project.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	return nil
}

// Agent actions persist intentional display/runtime deltas, not an older expanded snapshot.
func canvasNodeWorkspaceDiff(before, after json.RawMessage) (map[string]json.RawMessage, error) {
	if len(before) == 0 || bytes.Equal(before, []byte("null")) {
		before = json.RawMessage("[]")
	}
	_, oldLayouts, oldRuntime, err := splitCanvasNodes(before)
	if err != nil {
		return nil, err
	}
	_, newLayouts, newRuntime, err := splitCanvasNodes(after)
	if err != nil {
		return nil, err
	}
	oldNodes, err := canvasNodeMaps(before)
	if err != nil {
		return nil, err
	}
	newNodes, err := canvasNodeMaps(after)
	if err != nil {
		return nil, err
	}
	existing := map[string]bool{}
	for _, node := range oldNodes {
		var id string
		_ = json.Unmarshal(node["id"], &id)
		existing[id] = true
	}
	result := map[string]json.RawMessage{}
	for _, pair := range []struct {
		key           string
		before, after json.RawMessage
	}{{"nodeLayouts", oldLayouts, newLayouts}, {"nodeRuntime", oldRuntime, newRuntime}} {
		oldValues, newValues := map[string]map[string]json.RawMessage{}, map[string]map[string]json.RawMessage{}
		_ = json.Unmarshal(pair.before, &oldValues)
		_ = json.Unmarshal(pair.after, &newValues)
		changed := map[string]map[string]json.RawMessage{}
		for id, fields := range newValues {
			if !existing[id] {
				continue
			}
			for key, value := range fields {
				if canvasJSONEqual(string(oldValues[id][key]), string(value)) {
					continue
				}
				if changed[id] == nil {
					changed[id] = map[string]json.RawMessage{}
				}
				changed[id][key] = value
			}
		}
		for _, node := range newNodes {
			var id string
			_ = json.Unmarshal(node["id"], &id)
			if !existing[id] {
				continue
			}
			for key := range oldValues[id] {
				if _, ok := newValues[id][key]; ok || key == "position" || key == "width" || key == "height" {
					continue
				}
				if changed[id] == nil {
					changed[id] = map[string]json.RawMessage{}
				}
				changed[id][key] = json.RawMessage("null")
			}
		}
		if len(changed) > 0 {
			result[pair.key], _ = json.Marshal(changed)
		}
	}
	return result, nil
}

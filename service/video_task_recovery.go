package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

// Recovery accepts only project/node identity, never client-selected provider credentials or IDs.
func RecoverCanvasVideoTask(ctx context.Context, projectID, nodeID string) (model.VideoTask, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return model.VideoTask{}, errors.New("请先登录")
	}
	projectID, nodeID = strings.TrimSpace(projectID), strings.TrimSpace(nodeID)
	if projectID == "" || nodeID == "" {
		return model.VideoTask{}, errors.New("缺少画布或视频节点 ID")
	}
	task, err := repository.RecoverCanvasVideoTask(user.ID, projectID, func(project model.CanvasProject, flow model.Flow) (model.VideoTask, error) {
		task, err := legacyVideoRecoverySnapshot(project, flow, nodeID)
		if err != nil {
			return task, err
		}
		task.UserDisplayName = firstVideoTaskValue(user.DisplayName, user.Username)
		if task.StorageKey != "" {
			object, err := ReadableStorageObject(ctx, serverStorageObjectID(task.StorageKey))
			if err != nil || !strings.HasPrefix(object.MimeType, "video/") {
				return task, errors.New("原视频文件不存在或无权访问")
			}
		} else if _, err := VideoTaskChannel(task); err != nil {
			return task, errors.New("原视频渠道不可用，无法恢复关联；未重新生成")
		}
		return task, nil
	})
	if err == nil && task.StorageKey == "" {
		WakeVideoTaskPoller()
	}
	return task, err
}

func legacyVideoRecoverySnapshot(project model.CanvasProject, flow model.Flow, nodeID string) (model.VideoTask, error) {
	var task model.VideoTask
	if project.GraphVersion != 0 || project.DeletedAt != "" {
		return task, errors.New("仅支持恢复未删除的旧画布视频")
	}
	var data struct {
		Nodes json.RawMessage `json:"nodes"`
	}
	if json.Unmarshal([]byte(flow.Data), &data) != nil {
		return task, errors.New("画布内容无效")
	}
	workspace := map[string]json.RawMessage{}
	if project.WorkspaceData != "" && json.Unmarshal([]byte(project.WorkspaceData), &workspace) != nil {
		return task, errors.New("画布运行状态无效")
	}
	expanded, err := expandCanvasNodes(data.Nodes, workspace)
	if err != nil {
		return task, err
	}
	var nodes []struct {
		ID       string                     `json:"id"`
		Type     string                     `json:"type"`
		Metadata map[string]json.RawMessage `json:"metadata"`
	}
	if json.Unmarshal(expanded, &nodes) != nil {
		return task, errors.New("画布节点无效")
	}
	for _, node := range nodes {
		if node.ID != nodeID || node.Type != "video" {
			continue
		}
		value := func(key string) string {
			var s string
			_ = json.Unmarshal(node.Metadata[key], &s)
			return strings.TrimSpace(s)
		}
		task = model.VideoTask{UserID: project.UserID, Source: "canvas", SourceID: project.ID,
			Model: value("model"), ChannelID: value("channelId"), UserChannelID: value("userChannelId"),
			UpstreamTaskID: legacyVideoProviderID(value("videoTaskId")), UpstreamVideoID: legacyVideoProviderID(value("videoTaskVideoId")),
			RecoveryOnly: true, Status: "submission_unknown", ProviderStatus: "submission_unknown"}
		if key := value("storageKey"); IsServerStorageKey(key) {
			task.StorageKey, task.VideoURL = key, playbackURLForStorageKey(key, "")
			task.Status, task.ProviderStatus, task.Progress = "completed", "completed", 100
		} else if task.Model == "" || (task.ChannelID == "" && task.UserChannelID == "") || (task.UpstreamTaskID == "" && task.UpstreamVideoID == "") {
			return task, errors.New("老画布缺少原上游任务 ID、模型或渠道，无法恢复关联；请核对原请求，勿重复生成")
		}
		identity := strings.Join([]string{project.UserID, project.ID, nodeID, task.Model, task.ChannelID, task.UserChannelID, task.UpstreamTaskID, task.UpstreamVideoID, task.StorageKey}, "\x00")
		task.ID = "recovered_video_task_" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(identity)).String()
		task.CreatedAt, task.UpdatedAt = now(), now()
		if task.Status == "completed" {
			task.CompletedAt = task.CreatedAt
		}
		return task, nil
	}
	return task, errors.New("视频节点不存在或无权访问")
}

func legacyVideoProviderID(id string) string {
	if id == "" || strings.HasPrefix(id, "client_video_task_") || strings.HasPrefix(id, "video-task-") || strings.HasPrefix(id, "recovered_video_task_") || strings.ContainsAny(id, "/?#\\\r\n") {
		return ""
	}
	return id
}

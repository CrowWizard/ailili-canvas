package service

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

func (b *canvasBackfillBuilder) readTaskPointers() {
	var workspace struct {
		Runtime map[string]map[string]json.RawMessage `json:"nodeRuntime"`
	}
	if b.source.Project.WorkspaceData != "" && json.Unmarshal([]byte(b.source.Project.WorkspaceData), &workspace) != nil {
		b.issue("workspace", b.source.Project.ID, "任务指针无效")
		return
	}
	b.runtime = workspace.Runtime
	for nodeID, fields := range b.runtime {
		for _, key := range []string{"imageTaskId", "audioTaskId", "videoTaskId"} {
			var id string
			if raw := fields[key]; len(raw) > 0 && json.Unmarshal(raw, &id) != nil {
				b.issue("node", nodeID, "任务指针格式无效")
				continue
			}
			if id == "" {
				continue
			}
			if previous, ok := b.taskNodes[id]; ok && previous != nodeID {
				b.issue("task", id, "同一任务关联多个节点")
				continue
			}
			b.taskNodes[id] = nodeID
		}
	}
}

func (b *canvasBackfillBuilder) backfillTasks() {
	for _, task := range b.source.Images {
		attempt := b.attempt(task.ID, task.NodeID, "image", task.Status, task.RequestBody)
		attempt.Progress, attempt.ErrorMessage = task.Progress, task.Error
		attempt.CreatedAt, attempt.UpdatedAt = task.CreatedAt, task.UpdatedAt
		attempt.StartedAt, attempt.CompletedAt = task.StartedAt, task.CompletedAt
		values := append([]string{}, task.ImageURLs...)
		if len(values) == 0 && task.ImageURL != "" {
			values = append(values, task.ImageURL)
		}
		if len(values) == 0 && task.StorageKey != "" {
			values = append(values, task.StorageKey)
		}
		outputs := []model.CanvasGenerationOutput{}
		for i, value := range values {
			role := "additional"
			if i == 0 {
				role = "primary"
			}
			output, err := b.output(value, role, i)
			if err != nil {
				b.issue("image_task", task.ID, err.Error())
				continue
			}
			outputs = append(outputs, output)
		}
		b.addAttempt(task.ID, attempt, outputs)
	}
	for _, task := range b.source.Audios {
		attempt := b.attempt(task.ID, task.NodeID, "audio", task.Status, task.RequestBody)
		attempt.Progress, attempt.ErrorMessage = task.Progress, task.Error
		attempt.CreatedAt, attempt.UpdatedAt = task.CreatedAt, task.UpdatedAt
		attempt.StartedAt, attempt.CompletedAt = task.StartedAt, task.CompletedAt
		outputs := []model.CanvasGenerationOutput{}
		for _, item := range []struct{ role, key, url string }{
			{"primary", task.StorageKey, task.AudioURL}, {"subtitle", task.SubtitleStorageKey, task.SubtitleURL},
			{"download", task.DownloadStorageKey, task.DownloadURL}} {
			value := firstVideoTaskValue(item.key, item.url)
			if value == "" {
				continue
			}
			output, err := b.output(value, item.role, 0)
			if err != nil {
				b.issue("audio_task", task.ID, err.Error())
				continue
			}
			if item.role == "primary" {
				output.DurationMs = task.DurationMs
			}
			outputs = append(outputs, output)
		}
		b.addAttempt(task.ID, attempt, outputs)
	}
	for _, task := range b.source.Videos {
		// 旧视频表没有 node_id，仅接受保存过的明确任务指针，不能按 source_id 猜测。
		nodeID := b.taskNodes[task.ID]
		attempt := b.attempt(task.ID, nodeID, "video", task.Status, task.RequestBody)
		attempt.ProviderTaskID, attempt.ProviderStatus = task.UpstreamTaskID, task.ProviderStatus
		attempt.Progress, attempt.ErrorMessage, attempt.BillingID = task.Progress, task.Error, task.BillingID
		attempt.CreatedAt, attempt.UpdatedAt = task.CreatedAt, task.UpdatedAt
		attempt.StartedAt, attempt.CompletedAt = task.StartedAt, task.CompletedAt
		outputs := []model.CanvasGenerationOutput{}
		if value := firstVideoTaskValue(task.StorageKey, task.VideoURL); value != "" {
			output, err := b.output(value, "primary", 0)
			if err != nil {
				b.issue("video_task", task.ID, err.Error())
			} else {
				outputs = append(outputs, output)
			}
		}
		b.addAttempt(task.ID, attempt, outputs)
	}
}

func (b *canvasBackfillBuilder) attempt(id, nodeID, kind, status, request string) model.CanvasGenerationAttempt {
	requestJSON, _ := json.Marshal(map[string]string{"legacyTaskId": id, "requestSummary": request})
	attemptID := newID("canvas-attempt")
	b.requests[attemptID] = request
	return model.CanvasGenerationAttempt{ID: attemptID, UserID: b.source.Project.UserID,
		ProjectID: b.source.Project.ID, NodeID: nodeID, Kind: kind, Status: status, RequestJSON: string(requestJSON)}
}

func (b *canvasBackfillBuilder) output(value, role string, ordinal int) (model.CanvasGenerationOutput, error) {
	encoded, _ := json.Marshal(value)
	ids := collectServerStorageObjectIDs(encoded)
	if len(ids) != 1 {
		return model.CanvasGenerationOutput{}, errors.New("输出不能解析为唯一服务端存储对象")
	}
	object, ok := b.objects[ids[0]]
	if !ok || object.CreatedBy != b.source.Project.UserID || object.DeletedAt != "" {
		return model.CanvasGenerationOutput{}, errors.New("输出对象不存在或不属于项目账号")
	}
	return model.CanvasGenerationOutput{ID: newID("canvas-output"), Role: role, Ordinal: ordinal,
		StorageObjectID: object.ID, MimeType: object.MimeType, Bytes: object.Bytes, Width: object.Width,
		Height: object.Height, MetadataJSON: "{}", CreatedAt: object.CreatedAt}, nil
}

func (b *canvasBackfillBuilder) addAttempt(legacyID string, attempt model.CanvasGenerationAttempt,
	outputs []model.CanvasGenerationOutput) {
	if _, exists := b.taskIDs[legacyID]; exists {
		b.issue("task", legacyID, "任务 ID 跨类型重复")
		return
	}
	if _, ok := b.nodes[attempt.NodeID]; !ok {
		b.issue("task", legacyID, "无法关联有效节点")
		return
	}
	if pointer := b.taskNodes[legacyID]; pointer != "" && pointer != attempt.NodeID {
		b.issue("task", legacyID, "任务节点与 workspace 指针冲突")
		return
	}
	switch attempt.Status {
	case "queued", "processing":
		b.issue("task", legacyID, "任务仍在运行，请停写并等待终态后回填")
		return
	case "completed", "failed", "cancelled":
	default:
		b.issue("task", legacyID, "未知任务状态")
		return
	}
	if attempt.Progress < 0 || attempt.Progress > 100 {
		b.issue("task", legacyID, "任务进度无效")
	}
	if attempt.Status == "completed" && len(outputs) == 0 {
		b.issue("task", legacyID, "成功任务缺少输出")
	}
	b.taskIDs[legacyID] = attempt.ID
	for _, output := range outputs {
		output.AttemptID, output.NodeID = attempt.ID, attempt.NodeID
		b.data.Outputs = append(b.data.Outputs, output)
		b.data.Refs = append(b.data.Refs, model.StorageObjectRef{UserID: attempt.UserID,
			ObjectID: output.StorageObjectID, RefType: model.StorageRefCanvasGenerationOutput, RefID: output.ID})
	}
	requestRefs := collectServerStorageObjectIDs([]byte(b.requests[attempt.ID]))
	attempt.InputObjectIDs = requestRefs
	b.data.Attempts = append(b.data.Attempts, attempt)
	for _, id := range requestRefs {
		if _, ok := b.objects[id]; !ok {
			b.issue("task", legacyID, "请求输入对象不存在")
			continue
		}
		b.data.Refs = append(b.data.Refs, model.StorageObjectRef{UserID: attempt.UserID, ObjectID: id,
			RefType: model.StorageRefCanvasGenerationAttempt, RefID: attempt.ID})
	}
}

func (b *canvasBackfillBuilder) bindCurrentAttempts() {
	for legacyID, nodeID := range b.taskNodes {
		index, ok := b.nodes[nodeID]
		if !ok {
			b.issue("task", legacyID, "任务指针引用已不存在节点")
			continue
		}
		attemptID, ok := b.taskIDs[legacyID]
		if !ok {
			b.issue("task", legacyID, "任务指针对应记录不存在")
			continue
		}
		if b.data.Nodes[index].CurrentAttemptID != "" {
			b.issue("node", nodeID, "同一节点有多个当前任务指针")
			continue
		}
		b.data.Nodes[index].CurrentAttemptID = attemptID
		for i := range b.data.Attempts {
			attempt := &b.data.Attempts[i]
			if attempt.NodeID == nodeID && attempt.ID != attemptID {
				attempt.SupersededByID = attemptID
			}
		}
		b.detachMatchingOutput(index, attemptID)
	}
}

func (b *canvasBackfillBuilder) detachMatchingOutput(index int, attemptID string) {
	// 只有内容仍指向本次产物才去重，用户后来更换的媒体必须保留。
	content := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(b.data.Nodes[index].ContentJSON), &content)
	metadata := map[string]json.RawMessage{}
	_ = json.Unmarshal(content["metadata"], &metadata)
	matches := false
	for _, key := range []string{"content", "storageKey"} {
		for _, id := range collectServerStorageObjectIDs(metadata[key]) {
			for _, output := range b.data.Outputs {
				if output.AttemptID == attemptID && output.Role == "primary" && output.StorageObjectID == id {
					matches = true
				}
			}
		}
	}
	if !matches {
		return
	}
	for _, key := range strings.Fields("content thumbnailUrl storageKey mimeType bytes durationMs originalDurationMs subtitleStorageKey subtitleUrl downloadStorageKey downloadUrl downloadMimeType imageResultTaskId") {
		delete(metadata, key)
	}
	content["metadata"], _ = json.Marshal(metadata)
	raw, _ := json.Marshal(content)
	b.data.Nodes[index].ContentJSON = string(raw)
}

func (b *canvasBackfillBuilder) collectProjectRefs() {
	payloads := []string{b.data.ConfigJSON, b.source.Project.MetadataData}
	payloads = append(payloads, b.data.View.AssistantDraft, b.data.View.PendingAgentRequest)
	for _, node := range b.data.Nodes {
		payloads = append(payloads, node.ContentJSON)
	}
	for _, edge := range b.data.Edges {
		payloads = append(payloads, edge.ConfigJSON)
	}
	for _, revision := range b.data.Revisions {
		payloads = append(payloads, revision.Revision.ConfigJSON)
		for _, node := range revision.Nodes {
			payloads = append(payloads, node.ContentJSON)
		}
		for _, edge := range revision.Edges {
			payloads = append(payloads, edge.ConfigJSON)
		}
	}
	seen := map[string]bool{}
	for _, raw := range payloads {
		for _, id := range collectServerStorageObjectIDs([]byte(raw)) {
			if seen[id] {
				continue
			}
			seen[id] = true
			object, ok := b.objects[id]
			if !ok || object.CreatedBy != b.source.Project.UserID || object.DeletedAt != "" {
				b.issue("storage_object", id, "内容或版本中的文件不存在或无权访问")
				continue
			}
			b.data.Refs = append(b.data.Refs, model.StorageObjectRef{UserID: b.source.Project.UserID,
				ObjectID: id, RefType: model.StorageRefProject, RefID: b.source.Project.ID})
		}
	}
}

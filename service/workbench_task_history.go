package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"gorm.io/gorm"
)

// 任务状态由服务端推进，浏览器关闭后仍保留结果；删除墓碑不能被任务回写复活。
func syncWorkbenchTaskHistory(userID, resource, taskID string, patch func(map[string]any)) error {
	err := repository.UpdateBusinessResource(context.Background(), userID, resource, func(ctx context.Context) error {
		if resource == "image-history" {
			logs, err := repository.ImageGenerationLogsByTask(ctx, userID, taskID)
			if err != nil { return err }
			for _, item := range logs {
				if item.TaskID != taskID { continue }
				payload := parseGenerationLogRecord(json.RawMessage(item.PayloadJSON))
				patch(payload)
				raw, err := json.Marshal(payload)
				if err != nil { return err }
				next := imageGenerationLogFromPayload(raw)
				next.ID = item.ID
				if err := repository.UpsertImageGenerationLogs(ctx, userID, []model.ImageGenerationLog{next}); err != nil { return err }
				if err := syncJSONStorageRefs(ctx, userID, model.StorageRefImageLog, item.ID, raw); err != nil { return err }
			}
			return nil
		}
		logs, err := repository.VideoGenerationLogsByTask(ctx, userID, taskID)
		if err != nil { return err }
		for _, item := range logs {
			if item.TaskID != taskID { continue }
			payload := parseGenerationLogRecord(json.RawMessage(item.PayloadJSON))
			patch(payload)
			raw, err := json.Marshal(payload)
			if err != nil { return err }
			next := videoGenerationLogFromPayload(raw)
			next.ID = item.ID
			if err := repository.UpsertVideoGenerationLogs(ctx, userID, []model.VideoGenerationLog{next}); err != nil { return err }
			if err := syncJSONStorageRefs(ctx, userID, model.StorageRefVideoLog, item.ID, raw); err != nil { return err }
		}
		return nil
	})
	var conflict *repository.RevisionConflictError
	if errors.As(err, &conflict) && conflict.Deleted { return nil }
	return err
}

func syncWorkbenchImageTask(task model.CanvasImageTask) error {
	if task.Source != "image-workbench" && task.Source != "workflow" && task.Source != "canvas" { return nil }
	return syncWorkbenchTaskHistory(task.UserID, "image-history", task.ID, func(payload map[string]any) {
		patchWorkbenchImageTask(payload, task)
	})
}

func syncWorkbenchVideoTask(task model.VideoTask) error {
	if task.Source != "video-workbench" && task.Source != "canvas" { return nil }
	return syncWorkbenchTaskHistory(task.UserID, "video-history", task.ID, func(payload map[string]any) {
		patchWorkbenchVideoTask(payload, task)
	})
}

func workbenchTaskDuration(created, completed string) int64 {
	start, err := time.Parse(time.RFC3339Nano, created)
	if err != nil { return 0 }
	end := time.Now()
	if finished, err := time.Parse(time.RFC3339Nano, completed); err == nil { end = finished }
	return max(int64(0), end.Sub(start).Milliseconds())
}

// 浏览器可能晚于任务完成才提交排队快照，任务状态以同账号服务端记录为准。
func refreshWorkbenchImagePayload(ctx context.Context, userID string, raw json.RawMessage) (json.RawMessage, error) {
	payload := parseGenerationLogRecord(raw)
	id := generationLogString(generationLogRecord(payload["task"])["id"])
	if id == "" { return raw, nil }
	task, err := repository.ImageTaskForHistory(ctx, userID, id)
	if errors.Is(err, gorm.ErrRecordNotFound) { return raw, nil }
	if err != nil { return nil, err }
	patchWorkbenchImageTask(payload, task)
	return json.Marshal(payload)
}

func refreshWorkbenchVideoPayload(ctx context.Context, userID string, raw json.RawMessage) (json.RawMessage, error) {
	payload := parseGenerationLogRecord(raw)
	id := generationLogString(generationLogRecord(payload["task"])["id"])
	if id == "" { return raw, nil }
	task, err := repository.VideoTaskForHistory(ctx, userID, id)
	if errors.Is(err, gorm.ErrRecordNotFound) { return raw, nil }
	if err != nil { return nil, err }
	patchWorkbenchVideoTask(payload, task)
	return json.Marshal(payload)
}

func patchWorkbenchImageTask(payload map[string]any, task model.CanvasImageTask) {
	if payload["status"] == "成功" && !IsCompletedVideoTaskStatus(task.Status) { return }
	if payload["status"] == "失败" && !IsFailedVideoTaskStatus(task.Status) && !IsCompletedVideoTaskStatus(task.Status) { return }
	payload["task"] = CanvasImageTaskResponse(task)
	payload["durationMs"] = workbenchTaskDuration(task.CreatedAt, task.CompletedAt)
	payload["status"] = "生成中"
	if IsFailedVideoTaskStatus(task.Status) {
		payload["status"], payload["failCount"] = "失败", 1
		payload["errors"], payload["errorDetails"] = []string{task.Error}, []string{task.ErrorDetail}
		return
	}
	if !IsCompletedVideoTaskStatus(task.Status) || task.ImageURL == "" { return }
	urls := task.ImageURLs
	if len(urls) == 0 { urls = []string{task.ImageURL} }
	images := make([]map[string]any, 0, len(urls))
	for index, url := range urls {
		image := map[string]any{"id": task.ID + ":" + strconv.Itoa(index), "dataUrl": url,
			"durationMs": payload["durationMs"], "width": 0, "height": 0, "bytes": 0}
		if index == 0 {
			image["storageKey"], image["width"], image["height"] = task.StorageKey, task.Width, task.Height
			image["bytes"], image["mimeType"] = task.Bytes, task.MimeType
		}
		images = append(images, image)
	}
	payload["status"], payload["successCount"], payload["imageCount"] = "成功", len(images), len(images)
	payload["images"], payload["thumbnails"] = images, urls
	payload["failCount"], payload["errors"], payload["errorDetails"] = 0, []string{}, []string{}
}

func patchWorkbenchVideoTask(payload map[string]any, task model.VideoTask) {
	if payload["status"] == "成功" && !IsCompletedVideoTaskStatus(task.Status) { return }
	if payload["status"] == "失败" && !IsFailedVideoTaskStatus(task.Status) && !IsCompletedVideoTaskStatus(task.Status) { return }
	payload["task"] = VideoTaskResponse(task)
	payload["durationMs"] = workbenchTaskDuration(task.CreatedAt, task.CompletedAt)
	payload["status"] = "生成中"
	if IsFailedVideoTaskStatus(task.Status) {
		payload["status"], payload["error"], payload["errorDetail"] = "失败", task.Error, task.ErrorDetail
		return
	}
	if !IsCompletedVideoTaskStatus(task.Status) || strings.TrimSpace(task.VideoURL) == "" { return }
	payload["status"] = "成功"
	video := generationLogRecord(payload["video"])
	video["id"], video["url"], video["storageKey"] = task.ID, task.VideoURL, task.StorageKey
	video["durationMs"] = payload["durationMs"]
	payload["video"] = video
	delete(payload, "error")
	delete(payload, "errorDetail")
}

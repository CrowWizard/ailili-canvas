package service

import (
	"encoding/json"
	"log"
	"strings"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

func StartVideoMediaBackfill() {
	go func() {
		if err := BackfillStoredVideos(); err != nil {
			log.Printf("video media backfill failed err=%v", err)
		}
	}()
}

func BackfillStoredVideos() error {
	cache := map[string]RecoveredVideo{}
	recovered := 0
	failed := 0
	tasks, err := repository.ListVideoTasksMissingStorage()
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if next, ok := recoverCached(task.UserID, RecoverVideoInput{URL: task.VideoURL, StorageKey: task.StorageKey, TaskID: firstNonEmptyString(task.UpstreamTaskID, task.ID), VideoID: task.UpstreamVideoID, Model: task.Model}, cache); ok {
			recovered++
			_ = next
			continue
		}
		failed++
	}
	logs, err := repository.ListLiveVideoGenerationLogsForStorageRefs()
	if err != nil {
		return err
	}
	for _, item := range logs {
		next, changed := patchVideoLogPayload(item, cache)
		if !changed {
			continue
		}
		if err := repository.UpsertVideoGenerationLogs(item.UserID, []model.VideoGenerationLog{next}); err != nil {
			failed++
			log.Printf("video log backfill save failed id=%s err=%v", item.ID, err)
			continue
		}
		if err := syncJSONStorageRefs(item.UserID, model.StorageRefVideoLog, next.ID, []byte(next.PayloadJSON)); err != nil {
			log.Printf("video log backfill refs failed id=%s err=%v", item.ID, err)
		}
		recovered++
	}
	projects, err := repository.ListLiveCanvasProjectsForStorageRefs()
	if err != nil {
		return err
	}
	for _, project := range projects {
		data, changed, err := patchCanvasProjectVideos(project, cache)
		if err != nil {
			failed++
			log.Printf("canvas video backfill parse failed user=%s project=%s err=%v", project.UserID, project.ID, err)
			continue
		}
		if !changed {
			continue
		}
		if err := repository.PatchCanvasProjectData(project.UserID, project.ID, data); err != nil {
			failed++
			log.Printf("canvas video backfill save failed user=%s project=%s err=%v", project.UserID, project.ID, err)
			continue
		}
		if err := syncJSONStorageRefs(project.UserID, model.StorageRefProject, project.ID, []byte(data)); err != nil {
			log.Printf("canvas video backfill refs failed user=%s project=%s err=%v", project.UserID, project.ID, err)
		}
		recovered++
	}
	log.Printf("video media backfill finished recovered=%d failed=%d", recovered, failed)
	return nil
}

func recoverCached(userID string, input RecoverVideoInput, cache map[string]RecoveredVideo) (RecoveredVideo, bool) {
	if recovered, ok := recoveredFromStored(input); ok {
		return recovered, true
	}
	key := recoverCacheKey(input)
	if key != "" {
		if recovered, ok := cache[key]; ok {
			return recovered, recovered.StorageKey != ""
		}
	}
	recovered, err := RecoverVideoMedia(userID, input)
	if key != "" && err == nil && recovered.StorageKey != "" {
		cache[key] = recovered
	}
	if err != nil {
		log.Printf("recover video failed user=%s task=%s err=%v", userID, firstNonEmptyString(input.TaskID, input.VideoID), err)
		return RecoveredVideo{}, false
	}
	return recovered, recovered.StorageKey != ""
}

func recoverCacheKey(input RecoverVideoInput) string {
	if id := firstNonEmptyString(input.TaskID, input.VideoID); id != "" {
		return "id:" + id
	}
	if url := recoverableVideoURL(input.URL); url != "" {
		return "url:" + url
	}
	return ""
}

func patchCanvasProjectVideos(project model.CanvasProject, cache map[string]RecoveredVideo) (string, bool, error) {
	var data map[string]any
	if err := json.Unmarshal([]byte(project.ProjectData), &data); err != nil {
		return project.ProjectData, false, err
	}
	nodes, _ := data["nodes"].([]any)
	changed := false
	for _, item := range nodes {
		node, _ := item.(map[string]any)
		if jsonString(node["type"]) != "video" {
			continue
		}
		meta, _ := node["metadata"].(map[string]any)
		if meta == nil {
			continue
		}
		input := RecoverVideoInput{
			URL:        jsonString(meta["content"]),
			StorageKey: jsonString(meta["storageKey"]),
			TaskID:     firstNonEmptyString(jsonString(meta["videoTaskId"]), jsonString(meta["videoTaskVideoId"])),
			VideoID:    jsonString(meta["videoTaskVideoId"]),
			Model:      jsonString(meta["model"]),
		}
		recovered, ok := recoverCached(project.UserID, input, cache)
		if !ok {
			continue
		}
		meta["content"] = recovered.URL
		meta["storageKey"] = recovered.StorageKey
		node["metadata"] = meta
		changed = true
	}
	if !changed {
		return project.ProjectData, false, nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return project.ProjectData, false, err
	}
	return string(raw), true, nil
}

func patchVideoLogPayload(item model.VideoGenerationLog, cache map[string]RecoveredVideo) (model.VideoGenerationLog, bool) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(item.PayloadJSON), &payload); err != nil {
		return item, false
	}
	video, _ := payload["video"].(map[string]any)
	task, _ := payload["task"].(map[string]any)
	input := RecoverVideoInput{
		URL:        firstNonEmptyString(jsonString(video["url"]), jsonString(task["video_url"]), jsonString(task["url"])),
		StorageKey: firstNonEmptyString(jsonString(video["storageKey"]), jsonString(task["storageKey"])),
		TaskID:     firstNonEmptyString(item.TaskID, jsonString(task["id"]), jsonString(task["task_id"])),
		VideoID:    firstNonEmptyString(item.VideoID, jsonString(task["video_id"]), jsonString(video["id"])),
		Model:      firstNonEmptyString(jsonString(payload["model"]), jsonString(task["model"])),
	}
	recovered, ok := recoverCached(item.UserID, input, cache)
	if !ok {
		return item, false
	}
	if video == nil {
		video = map[string]any{}
	}
	video["url"] = recovered.URL
	video["storageKey"] = recovered.StorageKey
	payload["video"] = video
	if task != nil {
		task["url"] = recovered.URL
		task["video_url"] = recovered.URL
		task["storageKey"] = recovered.StorageKey
		payload["task"] = task
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return item, false
	}
	item.PayloadJSON = string(raw)
	return item, true
}

func jsonString(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

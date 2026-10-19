package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type videoBackfillStats struct {
	recovered int
	failed    int
	skipped   int
}

func (stats *videoBackfillStats) record(outcome videoRecoveryOutcome) {
	switch outcome {
	case videoRecoveryRecovered, videoRecoveryCached:
		stats.recovered++
	case videoRecoveryFailed:
		stats.failed++
	case videoRecoverySkipped:
		stats.skipped++
	}
}

type videoRecoveryOutcome uint8

const (
	videoRecoveryNoop videoRecoveryOutcome = iota
	videoRecoveryRecovered
	videoRecoveryCached
	videoRecoverySkipped
	videoRecoveryFailed
	videoRecoverySuppressed
)

type videoRecoveryCache struct {
	recovered           map[string]RecoveredVideo
	failed              map[string]struct{}
	skipped             map[string]struct{}
	unavailableChannels map[string]struct{}
}

func newVideoRecoveryCache() videoRecoveryCache {
	return videoRecoveryCache{
		recovered:           map[string]RecoveredVideo{},
		failed:              map[string]struct{}{},
		skipped:             map[string]struct{}{},
		unavailableChannels: map[string]struct{}{},
	}
}

func StartVideoMediaBackfill() {
	go func() {
		if err := BackfillStoredVideos(); err != nil {
			log.Printf("video media backfill failed err=%v", err)
		}
	}()
}

func BackfillStoredVideos() error {
	ctx := context.Background()
	cache := newVideoRecoveryCache()
	stats := videoBackfillStats{}
	tasks, err := repository.ListVideoTasksMissingStorage()
	if err != nil {
		return err
	}
	for _, task := range tasks {
		_, _, outcome := recoverCached(task.UserID, RecoverVideoInput{URL: task.VideoURL, StorageKey: task.StorageKey, TaskID: firstNonEmptyString(task.UpstreamTaskID, task.ID), VideoID: task.UpstreamVideoID, Model: task.Model}, &cache)
		stats.record(outcome)
	}
	logs, err := repository.ListLiveVideoGenerationLogsForStorageRefs()
	if err != nil {
		return err
	}
	for _, item := range logs {
		_, changed := patchVideoLogPayload(item, &cache, &stats)
		if !changed {
			continue
		}
		err := repository.UpdateBusinessResource(ctx, item.UserID, "video-history", func(ctx context.Context) error {
			current, err := repository.GetVideoGenerationLog(ctx, item.UserID, item.ID)
			if err != nil {
				return err
			}
			if current.DeletedAt != "" {
				return repository.BusinessRevisionConflict(ctx, true)
			}
			next, changed := patchVideoLogPayload(current, &cache, nil)
			if !changed {
				return nil
			}
			logs := []model.VideoGenerationLog{next}
			if err := repository.UpsertVideoGenerationLogs(ctx, item.UserID, logs); err != nil {
				return err
			}
			return syncJSONStorageRefs(ctx, item.UserID, model.StorageRefVideoLog, logs[0].ID, []byte(logs[0].PayloadJSON))
		})
		if err != nil {
			stats.failed++
			log.Printf("video log backfill save failed id=%s err=%v", item.ID, err)
		}
	}
	projects, err := repository.ListLiveCanvasProjectsForStorageRefs()
	if err != nil {
		return err
	}
	for _, project := range projects {
		data, changed, err := patchCanvasProjectVideos(project, &cache, &stats)
		if err != nil {
			stats.failed++
			log.Printf("canvas video backfill parse failed user=%s project=%s err=%v", project.UserID, project.ID, err)
			continue
		}
		if !changed {
			continue
		}
		currentFlow, err := repository.GetUserFlow(project.UserID, project.ID)
		if err != nil {
			stats.failed++
			log.Printf("canvas video backfill flow missing user=%s project=%s err=%v", project.UserID, project.ID, err)
			continue
		}
		nextProject, nextFlow, _, err := splitCanvasProject([]byte(data), project.UserID)
		if err != nil {
			stats.failed++
			log.Printf("canvas video backfill split failed user=%s project=%s err=%v", project.UserID, project.ID, err)
			continue
		}
		nextFlow.ID = currentFlow.ID
		savedProject, savedFlow, err := repository.SaveCanvasProjectBundle(nextProject, nextFlow, currentFlow.Revision, nil)
		if err != nil {
			stats.failed++
			log.Printf("canvas video backfill save failed user=%s project=%s err=%v", project.UserID, project.ID, err)
			continue
		}
		combined, err := composeCanvasProject(savedProject, savedFlow)
		if err != nil {
			stats.failed++
			continue
		}
		if err := syncJSONStorageRefs(ctx, project.UserID, model.StorageRefProject, project.ID, combined); err != nil {
			log.Printf("canvas video backfill refs failed user=%s project=%s err=%v", project.UserID, project.ID, err)
		}
	}
	log.Printf("video media backfill finished recovered=%d failed=%d skipped=%d", stats.recovered, stats.failed, stats.skipped)
	return nil
}

func recoverCached(userID string, input RecoverVideoInput, cache *videoRecoveryCache) (RecoveredVideo, bool, videoRecoveryOutcome) {
	if recovered, ok := recoveredFromStored(input); ok {
		return recovered, true, videoRecoveryNoop
	}
	if !hasRecoverableVideoSource(input) {
		return RecoveredVideo{}, false, videoRecoverySkipped
	}
	key := recoverCacheKey(userID, input)
	if recovered, ok := cache.recovered[key]; ok {
		return recovered, recovered.StorageKey != "", videoRecoveryCached
	}
	if _, ok := cache.failed[key]; ok {
		return RecoveredVideo{}, false, videoRecoverySuppressed
	}
	if _, ok := cache.skipped[key]; ok {
		return RecoveredVideo{}, false, videoRecoverySuppressed
	}
	if needsUpstreamVideoChannel(input) {
		channelKey := strings.TrimSpace(userID) + "|" + strings.TrimSpace(input.Model)
		if _, unavailable := cache.unavailableChannels[channelKey]; unavailable {
			cache.skipped[key] = struct{}{}
			return RecoveredVideo{}, false, videoRecoverySuppressed
		}
		user, found, err := repository.GetUserByID(userID)
		if err == nil && found {
			_, err = PlatformModelChannel(model.PublicUser(user), input.Model)
		}
		if err != nil || !found {
			cache.unavailableChannels[channelKey] = struct{}{}
			cache.skipped[key] = struct{}{}
			return RecoveredVideo{}, false, videoRecoverySkipped
		}
	}
	recovered, err := RecoverVideoMedia(userID, input)
	if err != nil {
		if errors.Is(err, errVideoTaskNotReady) {
			cache.skipped[key] = struct{}{}
			return RecoveredVideo{}, false, videoRecoverySkipped
		}
		cache.failed[key] = struct{}{}
		log.Printf("recover video failed user=%s task=%s err=%v", userID, firstNonEmptyString(input.TaskID, input.VideoID), err)
		return RecoveredVideo{}, false, videoRecoveryFailed
	}
	if recovered.StorageKey == "" {
		err = errors.New("视频恢复未返回存储地址")
		cache.failed[key] = struct{}{}
		log.Printf("recover video failed user=%s task=%s err=%v", userID, firstNonEmptyString(input.TaskID, input.VideoID), err)
		return RecoveredVideo{}, false, videoRecoveryFailed
	}
	cache.recovered[key] = recovered
	return recovered, true, videoRecoveryRecovered
}

func hasRecoverableVideoSource(input RecoverVideoInput) bool {
	return recoverableVideoURL(input.URL) != "" || firstNonEmptyString(input.TaskID, input.VideoID) != ""
}

func needsUpstreamVideoChannel(input RecoverVideoInput) bool {
	return recoverableVideoURL(input.URL) == "" && firstNonEmptyString(input.TaskID, input.VideoID) != ""
}

func recoverCacheKey(userID string, input RecoverVideoInput) string {
	prefix := strings.TrimSpace(userID) + "|" + strings.TrimSpace(input.Model) + "|"
	if id := firstNonEmptyString(input.TaskID, input.VideoID); id != "" {
		return prefix + "id:" + id
	}
	if url := recoverableVideoURL(input.URL); url != "" {
		return prefix + "url:" + url
	}
	return ""
}

func patchCanvasProjectVideos(project model.CanvasProject, cache *videoRecoveryCache, stats *videoBackfillStats) (string, bool, error) {
	projectData, err := canvasProjectStorageJSON(project)
	if err != nil {
		return projectData, false, err
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(projectData), &data); err != nil {
		return projectData, false, err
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
		recovered, ok, outcome := recoverCached(project.UserID, input, cache)
		stats.record(outcome)
		if !ok {
			continue
		}
		if jsonString(meta["content"]) == recovered.URL && jsonString(meta["storageKey"]) == recovered.StorageKey {
			continue
		}
		meta["content"] = recovered.URL
		meta["storageKey"] = recovered.StorageKey
		node["metadata"] = meta
		changed = true
	}
	if !changed {
		return projectData, false, nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return projectData, false, err
	}
	return string(raw), true, nil
}

func patchVideoLogPayload(item model.VideoGenerationLog, cache *videoRecoveryCache, stats *videoBackfillStats) (model.VideoGenerationLog, bool) {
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
	recovered, ok, outcome := recoverCached(item.UserID, input, cache)
	if stats != nil {
		stats.record(outcome)
	}
	if !ok {
		return item, false
	}
	currentURL := firstNonEmptyString(jsonString(video["url"]), jsonString(task["video_url"]), jsonString(task["url"]))
	currentStorageKey := firstNonEmptyString(jsonString(video["storageKey"]), jsonString(task["storageKey"]))
	if currentURL == recovered.URL && currentStorageKey == recovered.StorageKey {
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

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

var agentManagedMediaTasks sync.Map

// AgentMediaManagedVideoTask keeps the shared account poller from racing an
// Agent worker holding a run-scoped BYOK channel or completing its persistence.
func AgentMediaManagedVideoTask(id string) bool { _, ok := agentManagedMediaTasks.Load(id); return ok }

func SubmitAgentMedia(ctx context.Context, exec *AgentExecution, action AgentAction, node map[string]any, sources []map[string]any) (AgentToolResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	kind := "image"
	if action.Name == "generate_video" {
		kind = "video"
	}
	if action.Name == "generate_audio" {
		kind = "audio"
	}
	exec.Mu.Lock()
	defer exec.Mu.Unlock()
	if !exec.Local && agentNumber(exec.Project["graphVersion"]) == 1 {
		if err := refreshAgentCanvasGraph(exec); err != nil {
			return nil, err
		}
	}
	current := agentMediaFindNode(exec.Project, agentMediaString(node["id"]))
	if current == nil {
		return nil, errors.New("媒体节点不存在")
	}
	meta := agentMediaMetadata(current)
	if agentMediaString(meta[kind+"TaskId"]) != "" {
		return readAgentMediaTaskLocked(ctx, exec, current)
	}
	config := agentMediaEffectiveConfig(exec.Config, meta, kind)
	if kind == "audio" {
		if voice := agentMediaString(action.Arguments["voice"]); voice != "" {
			if IsSeedAudioModel(agentMediaString(config["model"])) {
				seed := agentSeedAudioConfig(config)
				seed["speaker"], seed["referenceMode"] = voice, "voice"
				config["seedAudio"] = seed
			} else {
				for _, key := range []string{"audioVoice", "grokTtsVoice", "glmTtsVoice", "mimoTtsVoice", "geminiTtsVoice"} {
					config[key] = voice
				}
			}
		}
		if instructions, ok := action.Arguments["instructions"]; ok {
			config["audioInstructions"] = instructions
		}
	}
	channel, byok, err := agentMediaChannel(exec.User, config, kind)
	if err != nil {
		return nil, agentMediaReject(ctx, exec, current, err)
	}
	modelName := agentMediaString(config["model"])
	if modelName == "" {
		return nil, agentMediaReject(ctx, exec, current, errors.New("媒体模型未配置"))
	}
	project := agentMediaClone(exec.Project)
	root := agentMediaFindNode(project, agentMediaString(current["id"]))
	rootID := agentMediaString(root["id"])
	targets := []map[string]any{root}
	created := []string{rootID}
	count := 1
	if kind == "image" {
		count = max(1, min(15, agentMediaInt(meta["count"])))
		if value, ok := action.Arguments["count"]; ok {
			count = max(1, min(15, agentMediaInt(value)))
		}
	}
	if count > 1 {
		targets = nil
		children := []string{}
		position, _ := root["position"].(map[string]any)
		width, height := agentMediaNumber(root["width"], 340), agentMediaNumber(root["height"], 240)
		for index := range count {
			child := agentMediaClone(root)
			id := "node_" + uuid.NewString()
			child["id"] = id
			child["position"] = map[string]any{"x": agentMediaNumber(position["x"], 0) + width + 120 + float64(index%2)*(width+36), "y": agentMediaNumber(position["y"], 0) + float64(index/2)*(height+36)}
			childMeta := agentMediaMetadata(child)
			childMeta["batchRootId"] = rootID
			childMeta["count"] = 1
			project["nodes"] = append(agentMediaArray(project["nodes"]), child)
			project["connections"] = append(agentMediaArray(project["connections"]), map[string]any{"id": "connection_" + uuid.NewString(), "fromNodeId": rootID, "toNodeId": id})
			children = append(children, id)
			created = append(created, id)
			targets = append(targets, child)
		}
		rootMeta := agentMediaMetadata(root)
		rootMeta["isBatchRoot"] = true
		rootMeta["batchChildIds"] = children
		rootMeta["primaryImageId"] = children[0]
		rootMeta["imageBatchExpanded"] = true
		rootMeta["batchUsesReferenceImages"] = action.Name == "edit_image"
	}
	jobs := make([]agentMediaJob, 0, len(targets))
	sharedSources := agentMediaCloneSources(sources)
	for _, source := range sharedSources {
		agentMediaMetadata(source)
	}
	for _, target := range targets {
		id := agentMediaString(target["id"])
		taskID := "client_" + kind + "_task_" + id
		m := agentMediaMetadata(target)
		m[kind+"TaskId"] = taskID
		m["status"] = "loading"
		m["progress"] = 0
		m["startedAt"] = time.Now().UnixMilli()
		m["model"] = modelName
		m["channelId"] = channel.ID
		delete(m, "errorDetails")
		job := agentMediaJob{exec: exec, kind: kind, nodeID: id, rootID: rootID, taskID: taskID, config: config, channel: channel, byok: byok, sources: sharedSources}
		if !exec.Local && agentNumber(exec.Project["graphVersion"]) == 1 {
			jobs = append(jobs, job)
			continue
		}
		summary := fmt.Sprintf(`{"model":%q,"source":"canvas","nodeId":%q}`, modelName, id)
		if kind == "image" {
			job.imageTask, err = CreateCanvasImageTask(CanvasImageTaskCreateInput{UserID: exec.User.ID, UserDisplayName: firstNonEmpty(exec.User.DisplayName, exec.User.Username), Source: "canvas", SourceID: agentMediaString(project["id"]), NodeID: id, ClientTaskID: taskID, Model: modelName, ChannelID: channel.ID, ChannelName: channel.Name, Prompt: agentMediaString(m["prompt"]), GenerationType: map[bool]string{true: "edit", false: "generation"}[action.Name == "edit_image"], RequestBody: summary})
		} else if kind == "audio" {
			job.audioTask, err = CreateCanvasAudioTask(CanvasAudioTaskCreateInput{UserID: exec.User.ID, UserDisplayName: firstNonEmpty(exec.User.DisplayName, exec.User.Username), SourceID: agentMediaString(project["id"]), NodeID: id, ClientTaskID: taskID, Model: modelName, ChannelID: channel.ID, ChannelName: channel.Name, Prompt: agentMediaString(m["prompt"]), RequestBody: summary})
		} else {
			request, prepareErr := job.buildRequest(WithUser(ctx, exec.User), target)
			if prepareErr != nil {
				return nil, prepareErr
			}
			rule, prepareErr := resolveVideoRequestCapability(request)
			if prepareErr != nil {
				return nil, prepareErr
			}
			if prepareErr = validateVideoRequest(rule, request.Body, request.ContentType); prepareErr != nil {
				return nil, prepareErr
			}
			snapshot, _ := json.Marshal(rule)
			request.VideoCapabilityJSON = string(snapshot)
			job.preparedVideoRequest = &request
			agentManagedMediaTasks.Store(taskID, true)
			job.videoTask, err = CreateVideoTask(VideoTaskCreateInput{UserID: exec.User.ID, UserDisplayName: firstNonEmpty(exec.User.DisplayName, exec.User.Username), Source: "canvas", SourceID: agentMediaString(project["id"]), ClientTaskID: taskID, Model: modelName, UpstreamModel: channel.UpstreamModel(modelName), ChannelID: channel.ID, ChannelName: channel.Name, Status: "queued", RequestBody: summary, VideoCapabilityJSON: request.VideoCapabilityJSON})
			if err != nil {
				agentManagedMediaTasks.Delete(taskID)
			}
		}
		if err != nil {
			for _, previous := range jobs {
				_, cleanupErr := previous.fail("媒体任务创建失败，未提交到上游")
				err = errors.Join(err, cleanupErr)
			}
			return nil, err
		}
		jobs = append(jobs, job)
	}
	rootMeta := agentMediaMetadata(root)
	rootMeta[kind+"TaskId"] = jobs[0].taskID
	rootMeta["status"] = "loading"
	rootMeta["startedAt"] = time.Now().UnixMilli()
	rootMeta["progress"] = 0
	if !exec.Local && agentNumber(exec.Project["graphVersion"]) == 1 {
		return submitAgentCanvasGraphMedia(ctx, exec, project, jobs)
	}
	if err = agentMediaCommit(ctx, exec, project); err != nil {
		for _, job := range jobs {
			_, cleanupErr := job.fail("画布保存失败，任务未提交到上游")
			err = errors.Join(err, cleanupErr)
		}
		return nil, err
	}
	for _, job := range jobs {
		go job.run()
	}
	return AgentToolResult{"ok": true, "submitted": true, "status": "queued", "nodeId": rootID, "createdNodeIds": created, "taskId": jobs[0].taskID, "task": map[string]any{"taskId": jobs[0].taskID, "status": "queued", "progress": 0}, "message": "媒体任务已提交，生成结果由服务端更新"}, nil
}

func ReadAgentMediaTask(ctx context.Context, exec *AgentExecution, node map[string]any) (AgentToolResult, error) {
	exec.Mu.Lock()
	defer exec.Mu.Unlock()
	current := agentMediaFindNode(exec.Project, agentMediaString(node["id"]))
	if current == nil {
		return nil, errors.New("媒体节点不存在")
	}
	return readAgentMediaTaskLocked(ctx, exec, current)
}

func readAgentMediaTaskLocked(ctx context.Context, exec *AgentExecution, node map[string]any) (AgentToolResult, error) {
	if !exec.Local && agentNumber(exec.Project["graphVersion"]) == 1 {
		return readAgentCanvasGraphMedia(ctx, exec, node)
	}
	meta := agentMediaMetadata(node)
	kind := agentMediaString(node["type"])
	if kind == "panorama" {
		kind = "image"
	}
	id := agentMediaString(meta[kind+"TaskId"])
	result := AgentToolResult{"ok": true, "nodeId": node["id"], "submitted": id != "", "status": "idle", "taskId": id, "task": map[string]any{"taskId": id, "status": "idle"}}
	if id == "" {
		return result, nil
	}
	var task map[string]any
	var found bool
	var err error
	switch kind {
	case "image":
		var value model.CanvasImageTask
		value, found, err = GetUserCanvasImageTask(exec.User.ID, id)
		if found {
			task = CanvasImageTaskResponse(value)
		}
	case "audio":
		var value model.CanvasAudioTask
		value, found, err = GetUserCanvasAudioTask(exec.User.ID, id)
		if found {
			task = CanvasAudioTaskResponse(value)
		}
	case "video":
		var value model.VideoTask
		value, found, err = repository.GetUserVideoTask(exec.User.ID, id)
		if found {
			task = VideoTaskResponse(value)
		}
	default:
		return nil, errors.New("节点不是媒体任务")
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return AgentToolResult{"ok": false, "nodeId": node["id"], "submitted": true, "status": "unknown", "taskId": id, "message": "任务记录不可用，禁止重复提交"}, nil
	}
	result["task"] = task
	result["status"] = task["status"]
	result["progress"] = task["progress"]
	if task["status"] == "completed" || task["status"] == "failed" {
		updated := agentMediaClone(node)
		agentMediaApplyTask(updated, kind, task)
		if err = agentMediaMerge(ctx, exec, []map[string]any{agentMediaNodePatch(updated)}); err != nil {
			return nil, err
		}
	}
	return result, nil
}

type agentMediaJob struct {
	exec                         *AgentExecution
	kind, nodeID, rootID, taskID string
	config                       map[string]any
	channel                      model.ModelChannel
	byok                         bool
	sources                      []map[string]any
	imageTask                    model.CanvasImageTask
	audioTask                    model.CanvasAudioTask
	videoTask                    model.VideoTask
	preparedVideoRequest         *CanvasMediaRequest
	billing                      *ModelBilling
}

func (job agentMediaJob) run() {
	ctx, cancel := context.WithTimeout(WithUser(context.Background(), job.exec.User), 30*time.Minute)
	defer cancel()
	defer agentManagedMediaTasks.Delete(job.taskID)
	started := time.Now()
	failPrepare := func(err error) {
		SaveAICallLog(AICallLogInput{UserID: job.exec.User.ID, UserDisplayName: firstNonEmpty(job.exec.User.DisplayName, job.exec.User.Username), Endpoint: "canvas-agent/media-prepare", Method: "LOCAL", Model: firstNonEmpty(job.imageTask.Model, job.audioTask.Model, job.videoTask.Model), ChannelID: job.channel.ID, ChannelName: job.channel.Name, DurationMs: time.Since(started).Milliseconds(), Error: redactMediaError(err.Error(), job.channel.APIKey), Metadata: `{"phase":"media_prepare","upstreamRequestSent":false}`})
		job.finishFailure(ctx, err)
	}
	job.exec.Mu.Lock()
	node := agentMediaClone(agentMediaFindNode(job.exec.Project, job.nodeID))
	job.exec.Mu.Unlock()
	if node == nil {
		failPrepare(errors.New("媒体节点已删除，任务未提交"))
		return
	}
	var request CanvasMediaRequest
	var err error
	if job.preparedVideoRequest != nil {
		request = *job.preparedVideoRequest
	} else {
		request, err = job.buildRequest(ctx, node)
	}
	if err != nil {
		failPrepare(err)
		return
	}
	ctx = withRequestedMediaDuration(ctx, request.Body, request.ContentType)
	if job.kind == "image" {
		job.imageTask.Endpoint = request.Endpoint
		job.imageTask.ContentType = request.ContentType
	}
	if job.kind == "audio" {
		job.audioTask.Endpoint = request.Endpoint
		job.audioTask.ContentType = request.ContentType
	}
	if err = job.markStarted(); err != nil {
		failPrepare(err)
		return
	}
	if job.kind == "audio" && IsSeedAudioModel(request.Model) {
		job.publish(ctx, CanvasAudioTaskResponse(job.audioTask))
		request.AudioResult = &CanvasAudioResult{}
	}
	payload, _, responseType, billing, err := ExecuteCanvasMediaRequest(ctx, request)
	if request.AudioResult != nil {
		job.audioTask.AudioURL = request.AudioResult.URL
		job.audioTask.StorageKey = request.AudioResult.StorageKey
		job.audioTask.MimeType = request.AudioResult.MimeType
		job.audioTask.Bytes = request.AudioResult.Bytes
		job.audioTask.DurationMs = request.AudioResult.DurationMs
		job.audioTask.OriginalDurationMs = request.AudioResult.OriginalDurationMs
		job.audioTask.SubtitleStorageKey = request.AudioResult.SubtitleStorageKey
		job.audioTask.SubtitleURL = request.AudioResult.SubtitleURL
		job.audioTask.DownloadStorageKey = request.AudioResult.DownloadStorageKey
		job.audioTask.DownloadURL = request.AudioResult.DownloadURL
		job.audioTask.DownloadMimeType = request.AudioResult.DownloadMimeType
	}
	job.billing = billing
	if job.kind == "video" {
		job.videoTask.BillingID = billing.ID()
		if saved, saveErr := repository.SaveVideoTask(job.videoTask); saveErr != nil {
			job.retainVideoOutcome(ctx, saveErr)
			return
		} else {
			job.videoTask = saved
		}
	}
	if err != nil {
		if job.kind == "video" && billing != nil && billing.Charge.Status != model.BillingRefunded {
			job.retainVideoOutcome(ctx, err)
			return
		}
		job.finishFailure(ctx, err)
		return
	}
	if job.kind == "video" {
		job.runVideo(ctx, payload)
		return
	}
	var uploaded UploadedStorageObject
	width, height := 0, 0
	if job.kind == "image" {
		urls, _, _, readErr := MediaImageURLsFromAIResponse(payload, responseType, false, request.Endpoint == "/chat/completions")
		if readErr != nil {
			job.finishFailure(ctx, readErr)
			return
		}
		payload, responseType, err = MediaImageCandidateBytes(urls[0])
		if err != nil {
			job.finishFailure(ctx, err)
			return
		}
		width, height = MediaImageSize(payload)
		if width <= 0 || height <= 0 {
			job.finishFailure(ctx, errors.New("图片接口没有返回可识别图片"))
			return
		}
	}
	var durationMs int64
	if request.AudioResult != nil {
		result := request.AudioResult
		if result.URL == "" || result.StorageKey == "" {
			job.finishFailure(ctx, errors.New("Seed-Audio 没有返回已持久化的音频结果"))
			return
		}
		uploaded = UploadedStorageObject{URL: result.URL, StorageKey: result.StorageKey, MimeType: result.MimeType, Bytes: result.Bytes}
		durationMs = result.DurationMs
	} else {
		if job.kind == "audio" && strings.HasPrefix(responseType, "audio/pcm") {
			payload, responseType, err = wrapCanvasMediaPCM(ctx, payload, responseType)
			if err != nil {
				job.finishFailure(ctx, err)
				return
			}
		}
		if job.kind == "audio" {
			var duration float64
			_, _, duration, err = probeAgentMedia(ctx, payload, false)
			if err != nil {
				job.finishFailure(ctx, err)
				return
			}
			durationMs = int64(duration * 1000)
		}
		persistCtx := ctx
		if job.kind == "audio" {
			persistCtx = withGeneratedMediaDuration(ctx, durationMs)
		}
		uploaded, err = job.persistOutput(persistCtx, payload, responseType)
		if err != nil {
			job.finishFailure(ctx, err)
			return
		}
	}
	var task map[string]any
	if job.kind == "image" {
		value := job.imageTask
		value.Status = "completed"
		value.Progress = 100
		value.CompletedAt = now()
		value.ImageURL = uploaded.URL
		value.ImageURLs = []string{uploaded.URL}
		value.StorageKey = uploaded.StorageKey
		value.MimeType = uploaded.MimeType
		value.Bytes = uploaded.Bytes
		value.Width = width
		value.Height = height
		value.ResponseBody = "[image persisted]"
		value, err = SaveCanvasImageTask(value)
		task = CanvasImageTaskResponse(value)
	} else {
		value := job.audioTask
		value.Status = "completed"
		value.Progress = 100
		value.CompletedAt = now()
		value.AudioURL = uploaded.URL
		value.StorageKey = uploaded.StorageKey
		value.MimeType = uploaded.MimeType
		value.Bytes = uploaded.Bytes
		value.DurationMs = durationMs
		if result := request.AudioResult; result != nil {
			value.OriginalDurationMs = result.OriginalDurationMs
			value.SubtitleStorageKey = result.SubtitleStorageKey
			value.SubtitleURL = result.SubtitleURL
			value.DownloadStorageKey = result.DownloadStorageKey
			value.DownloadURL = result.DownloadURL
			value.DownloadMimeType = result.DownloadMimeType
		}
		value.ResponseBody = "[audio persisted]"
		value, err = SaveCanvasAudioTask(value)
		task = CanvasAudioTaskResponse(value)
	}
	if err != nil {
		job.finishFailure(ctx, err)
		return
	}
	job.publish(ctx, task)
}

func (job *agentMediaJob) markStarted() error {
	if job.kind == "image" {
		task := job.imageTask
		task.Status = "processing"
		task.Progress = 10
		task.StartedAt = now()
		saved, saveErr := SaveCanvasImageTask(task)
		if saveErr == nil {
			job.imageTask = saved
		}
		return saveErr
	}
	if job.kind == "audio" {
		task := job.audioTask
		task.Status = "processing"
		if IsSeedAudioModel(task.Model) {
			task.Progress = 0
		} else {
			task.Progress = 10
		}
		task.StartedAt = now()
		saved, saveErr := SaveCanvasAudioTask(task)
		if saveErr == nil {
			job.audioTask = saved
		}
		return saveErr
	}
	task := job.videoTask
	task.StartedAt = now()
	task.Status = "processing"
	saved, saveErr := repository.SaveVideoTask(task)
	if saveErr == nil {
		job.videoTask = saved
	}
	return saveErr
}

func (job agentMediaJob) fail(message string) (map[string]any, error) {
	if job.kind == "image" {
		task := job.imageTask
		task.Status = "failed"
		task.CompletedAt = now()
		task.Error = message
		task.ErrorDetail = message
		saved, err := SaveCanvasImageTask(task)
		return CanvasImageTaskResponse(saved), err
	}
	if job.kind == "audio" {
		task := job.audioTask
		task.Status = "failed"
		task.CompletedAt = now()
		task.Error = message
		task.ErrorDetail = message
		saved, err := SaveCanvasAudioTask(task)
		return CanvasAudioTaskResponse(saved), err
	}
	task := job.videoTask
	task.Status = "failed"
	task.CompletedAt = now()
	task.Error = message
	task.ErrorDetail = message
	saved, err := repository.SaveVideoTask(task)
	agentManagedMediaTasks.Delete(job.taskID)
	return VideoTaskResponse(saved), err
}

func (job agentMediaJob) finishFailure(ctx context.Context, err error) {
	task, saveErr := job.fail(redactMediaError(err.Error(), job.channel.APIKey))
	if saveErr != nil {
		log.Printf("canvas agent media failure status save failed task=%s", job.taskID)
		if job.exec.Emit != nil {
			job.exec.Emit("status", map[string]any{"status": "error", "activity": "媒体任务失败且任务状态保存失败，禁止重复提交"})
		}
		return
	}
	job.publish(ctx, task)
}

func (job agentMediaJob) publish(ctx context.Context, task map[string]any) {
	if job.kind == "audio" && IsSeedAudioModel(job.audioTask.Model) && agentMediaString(task["status"]) == "processing" {
		task["progress"] = 0
	}
	job.exec.Mu.Lock()
	defer job.exec.Mu.Unlock()
	node := agentMediaClone(agentMediaFindNode(job.exec.Project, job.nodeID))
	if node == nil {
		return
	}
	agentMediaApplyTask(node, job.kind, task)
	patches := []map[string]any{agentMediaNodePatch(node)}
	if job.rootID != job.nodeID {
		root := agentMediaClone(agentMediaFindNode(job.exec.Project, job.rootID))
		if root != nil && agentMediaString(agentMediaMetadata(root)["primaryImageId"]) == job.nodeID {
			agentMediaApplyTask(root, job.kind, task)
			patches = append(patches, agentMediaNodePatch(root))
		}
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := agentMediaMerge(persistCtx, job.exec, patches); err != nil {
		log.Printf("canvas agent media persistence failed task=%s", job.taskID)
		if job.exec.Emit != nil {
			job.exec.Emit("status", map[string]any{"status": "error", "activity": "媒体任务状态已保存，但画布保存失败：" + err.Error()})
		}
	}
}

func agentMediaApplyTask(node map[string]any, kind string, task map[string]any) {
	meta := agentMediaMetadata(node)
	meta[kind+"TaskId"] = task["id"]
	meta["progress"] = task["progress"]
	status := agentMediaString(task["status"])
	if kind == "audio" && IsSeedAudioModel(agentMediaString(task["model"])) && status != "completed" {
		if url := agentMediaString(task["audio_url"]); url != "" {
			meta["content"] = url
		}
		for _, key := range []string{"storageKey", "mimeType", "bytes", "durationMs", "originalDurationMs", "subtitleStorageKey", "subtitleUrl", "downloadStorageKey", "downloadUrl", "downloadMimeType"} {
			if value, ok := task[key]; ok && agentMediaString(value) != "" {
				meta[key] = value
			}
		}
	}
	if status == "failed" {
		meta["status"] = "error"
		errorInfo, _ := task["error"].(map[string]any)
		meta["errorDetails"] = MediaFirstNonEmpty(agentMediaString(errorInfo["message"]), "媒体任务失败")
		return
	}
	if status != "completed" {
		meta["status"] = "loading"
		return
	}
	meta["status"] = "success"
	meta["errorDetails"] = ""
	meta["content"] = MediaFirstNonEmpty(agentMediaString(task[kind+"_url"]), agentMediaString(task["url"]))
	for _, key := range []string{"storageKey", "mimeType", "bytes"} {
		if value, ok := task[key]; ok {
			meta[key] = value
		}
	}
	if kind == "image" {
		meta["imageTaskResultId"] = task["id"]
		meta["naturalWidth"] = task["width"]
		meta["naturalHeight"] = task["height"]
		if node["type"] == "panorama" {
			meta["panoramaProjection"] = "equirectangular"
		}
	}
	if kind == "audio" {
		meta["audioTaskResultId"] = task["id"]
		for _, key := range []string{"durationMs", "originalDurationMs", "subtitleStorageKey", "subtitleUrl", "downloadStorageKey", "downloadUrl", "downloadMimeType"} {
			if value, ok := task[key]; ok {
				meta[key] = value
			}
		}
	}
	if kind == "video" {
		meta["videoTaskVideoId"] = task["video_id"]
		meta["durationMs"] = agentMediaNumber(task["seconds"], 0) * 1000
		if w, h := agentMediaDimensions(agentMediaString(task["size"])); w > 0 && h > 0 {
			meta["naturalWidth"] = w
			meta["naturalHeight"] = h
		}
	}
	if (kind == "image" || kind == "video") && node["type"] != "panorama" && !agentMediaBool(meta["freeResize"]) {
		width, height := agentMediaNumber(meta["naturalWidth"], 0), agentMediaNumber(meta["naturalHeight"], 0)
		if width > 0 && height > 0 {
			maxWidth, maxHeight := 340.0, 240.0
			if kind == "video" {
				maxWidth, maxHeight = 640, 360
			}
			scale := min(1, maxWidth/width, maxHeight/height)
			node["width"], node["height"] = width*scale, height*scale
		}
	}
}

func (job agentMediaJob) persistOutput(ctx context.Context, data []byte, mimeType string) (UploadedStorageObject, error) {
	mimeType = strings.TrimSpace(strings.Split(mimeType, ";")[0])
	if mimeType == "audio/wave" {
		mimeType = "audio/wav"
	}
	if job.exec.Local {
		return UploadedStorageObject{URL: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), MimeType: mimeType, Bytes: int64(len(data))}, nil
	}
	return UploadStorageObject(ctx, "canvas-"+job.kind, mimeType, data)
}

func (job agentMediaJob) runVideo(ctx context.Context, payload []byte) {
	upstreamModel := MediaFirstNonEmpty(job.videoTask.UpstreamModel, job.channel.UpstreamModel(job.videoTask.Model))
	parsed := MediaParseVideoTaskPayload(payload, upstreamModel)
	if parsed.UpstreamTaskID == "" && parsed.UpstreamVideoID == "" && parsed.VideoURL == "" {
		job.retainVideoOutcome(ctx, errors.New("视频接口没有返回任务 ID"))
		return
	}
	job.videoTask.UpstreamTaskID = parsed.UpstreamTaskID
	job.videoTask.UpstreamVideoID = parsed.UpstreamVideoID
	job.videoTask.BillingID = job.billing.ID()
	for {
		usage, _ := ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json")
		if usage.Reported || job.videoTask.BillingUsageJSON == "" {
			encoded, _ := json.Marshal(usage)
			job.videoTask.BillingUsageJSON = string(encoded)
		}
		job.videoTask.Seconds = MediaFirstNonEmpty(parsed.Seconds, job.videoTask.Seconds)
		job.videoTask.Size = MediaFirstNonEmpty(parsed.Size, job.videoTask.Size)
		if parsed.Error != "" || IsFailedVideoTaskStatus(parsed.Status) {
			job.videoTask.Status = "failed"
			job.videoTask.Error = MediaFirstNonEmpty(parsed.Error, "视频生成失败")
			job.videoTask.CompletedAt = now()
			if saved, saveErr := repository.SaveVideoTask(job.videoTask); saveErr == nil {
				job.videoTask = finalizeVideoTaskBilling(saved)
			} else {
				job.retainVideoOutcome(ctx, saveErr)
				return
			}
			job.publish(ctx, VideoTaskResponse(job.videoTask))
			return
		}
		if parsed.VideoURL != "" || IsCompletedVideoTaskStatus(parsed.Status) {
			job.videoTask.Status = "completed"
			job.videoTask.ProviderStatus = "completed"
			job.videoTask.Progress = 100
			job.videoTask.CompletedAt = now()
			job.videoTask.VideoURL = MediaFirstNonEmpty(parsed.VideoURL, job.videoTask.VideoURL)
			if job.videoTask.VideoURL == "" {
				job.videoTask.Status = "processing"
				job.videoTask.CompletedAt = ""
			}
			if saved, saveErr := repository.SaveVideoTask(job.videoTask); saveErr != nil {
				job.retainVideoOutcome(ctx, saveErr)
				return
			} else {
				job.videoTask = finalizeVideoTaskBilling(saved)
			}
		}
		if parsed.VideoURL != "" {
			data, mimeType, err := job.downloadVideo(ctx, parsed.VideoURL)
			if err != nil {
				job.retainVideoOutcome(ctx, err)
				return
			}
			job.completeVideo(ctx, data, mimeType)
			return
		}
		if IsCompletedVideoTaskStatus(parsed.Status) {
			id := MediaFirstNonEmpty(job.videoTask.UpstreamTaskID, job.videoTask.UpstreamVideoID)
			url := MediaResolveAIProxyURL(job.channel, upstreamModel, "/videos/"+id+"/content")
			data, mimeType, err := job.downloadProviderVideo(ctx, url)
			if err == nil && len(data) > 0 {
				job.completeVideo(ctx, data, mimeType)
				return
			}
		}
		if !IsCompletedVideoTaskStatus(job.videoTask.Status) {
			job.videoTask.Status = "processing"
		}
		job.videoTask.Progress = parsed.Progress
		job.videoTask.UpdatedAt = now()
		_, saveErr := repository.SaveVideoTask(job.videoTask)
		if saveErr != nil {
			job.retainVideoOutcome(ctx, saveErr)
			return
		}
		job.publish(ctx, VideoTaskResponse(job.videoTask))
		select {
		case <-ctx.Done():
			job.retainVideoOutcome(ctx, errors.New("视频任务查询超时；已有任务保留，请勿重复提交"))
			return
		case <-time.After(5 * time.Second):
		}
		id := MediaFirstNonEmpty(job.videoTask.UpstreamTaskID, job.videoTask.UpstreamVideoID)
		if MediaIsAgnesVideoModel(upstreamModel) && strings.HasPrefix(job.videoTask.UpstreamVideoID, "video_") {
			id = job.videoTask.UpstreamVideoID
		}
		path := MediaResolveAIProxyPath(job.channel, upstreamModel, "/videos/"+id)
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, MediaResolveAIProxyURL(job.channel, upstreamModel, path), nil)
		if err != nil {
			job.retainVideoOutcome(ctx, errors.New("视频任务查询地址无效"))
			return
		}
		SetModelChannelAuthHeader(request, job.channel)
		started := time.Now()
		logPoll := func(status int, body []byte, message string) {
			SaveAICallLog(AICallLogInput{UserID: job.exec.User.ID, UserDisplayName: firstNonEmpty(job.exec.User.DisplayName, job.exec.User.Username), Endpoint: "/videos/" + id, Method: http.MethodGet, Model: job.videoTask.Model, ChannelID: job.channel.ID, ChannelName: job.channel.Name, Status: status, DurationMs: time.Since(started).Milliseconds(), ResponseBody: string(body), Error: redactMediaError(message, job.channel.APIKey), Metadata: `{"phase":"video_poll"}`})
		}
		response, err := MediaHTTPClientForChannel(job.channel).Do(request)
		if err != nil {
			logPoll(0, nil, "视频任务轮询请求失败")
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 8<<20))
		response.Body.Close()
		if readErr != nil {
			logPoll(response.StatusCode, body, "视频任务轮询响应读取失败")
			continue
		}
		if response.StatusCode == 429 || response.StatusCode >= 500 {
			logPoll(response.StatusCode, body, MediaReadUpstreamAIErrorMessage(body, response.StatusCode))
			continue
		}
		if response.StatusCode >= 400 {
			logPoll(response.StatusCode, body, MediaReadUpstreamAIErrorMessage(body, response.StatusCode))
			continue
		}
		transformed := MediaTransformVideoStatusPayload(body, request, job.channel, upstreamModel)
		payload = MediaPreserveBillingUsage(body, transformed)
		parsed = MediaParseVideoTaskPayload(payload, upstreamModel)
		if message := MediaReadVideoStatusErrorMessage(body, transformed, job.channel, upstreamModel); message != "" {
			parsed.Status = "failed"
			parsed.Error = message
		}
		if ShouldLogVideoPoll(parsed.Status, response.StatusCode) && !(IsCompletedVideoTaskStatus(job.videoTask.ProviderStatus) && IsCompletedVideoTaskStatus(parsed.Status)) {
			logPoll(response.StatusCode, payload, parsed.Error)
		}
	}
}

// Local download/storage failures and expired polling contexts do not assert a
// provider failure. Keep task identity and held funds for polling/reconciliation.
func (job agentMediaJob) retainVideoOutcome(ctx context.Context, cause error) {
	message := redactMediaError(cause.Error(), job.channel.APIKey)
	outcome := MediaFirstNonEmpty(job.videoTask.ProviderStatus, job.videoTask.Status)
	if job.billing != nil && !IsCompletedVideoTaskStatus(outcome) && !IsFailedVideoTaskStatus(outcome) {
		if err := job.billing.Hold(message); err != nil {
			log.Printf("hold video billing failed task=%s err=%v", job.taskID, err)
		}
	}
	job.videoTask.ErrorDetail = message
	job.videoTask.UpdatedAt = now()
	saved, err := repository.SaveVideoTask(job.videoTask)
	if err != nil {
		log.Printf("retain video task failed task=%s err=%v", job.taskID, err)
		return
	}
	job.publish(ctx, VideoTaskResponse(saved))
	WakeVideoTaskPoller()
}

func (job agentMediaJob) downloadVideo(ctx context.Context, rawURL string) ([]byte, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", errors.New("视频地址无效")
	}
	// Only the provider's own protected content URL receives its credential.
	base, baseErr := http.NewRequest(http.MethodGet, job.channel.BaseURL, nil)
	if baseErr == nil && request.URL.Host == base.URL.Host && request.URL.Scheme == base.URL.Scheme {
		return job.downloadProviderVideo(ctx, rawURL)
	}
	response, err := SafeProxyHTTPClient().Do(request)
	if err != nil {
		return nil, "", errors.New("视频文件读取失败")
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, "", fmt.Errorf("视频文件读取失败：%d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 512<<20))
	mimeType := strings.Split(response.Header.Get("Content-Type"), ";")[0]
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = http.DetectContentType(data)
	}
	if !strings.HasPrefix(mimeType, "video/") {
		return nil, "", errors.New("上游没有返回视频文件")
	}
	return data, mimeType, err
}

func (job agentMediaJob) downloadProviderVideo(ctx context.Context, rawURL string) ([]byte, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	SetModelChannelAuthHeader(request, job.channel)
	response, err := MediaHTTPClientForChannel(job.channel).Do(request)
	if err != nil {
		return nil, "", errors.New("视频内容接口读取失败")
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 || response.StatusCode == http.StatusAccepted {
		return nil, "", errors.New("视频内容尚不可用")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 512<<20))
	mimeType := strings.Split(response.Header.Get("Content-Type"), ";")[0]
	if strings.Contains(mimeType, "json") {
		var payload any
		if json.Unmarshal(data, &payload) == nil {
			if url := MediaFindFirstHTTPURL(payload); url != "" {
				return job.downloadVideo(ctx, url)
			}
		}
	}
	if !strings.HasPrefix(mimeType, "video/") {
		mimeType = http.DetectContentType(data)
	}
	if !strings.HasPrefix(mimeType, "video/") {
		return nil, "", errors.New("视频内容接口没有返回视频文件")
	}
	return data, mimeType, err
}

func agentMediaCommit(ctx context.Context, exec *AgentExecution, project map[string]any) error {
	if exec.Persist == nil {
		return errors.New("画布持久化服务不可用")
	}
	if err := exec.Persist(ctx, project, exec.State); err != nil {
		return err
	}
	exec.Project = project
	if exec.Emit != nil {
		exec.Emit("canvas", map[string]any{"project": agentMediaClone(project), "state": agentMediaClone(exec.State)})
	}
	return nil
}
func agentMediaMetadata(node map[string]any) map[string]any {
	metadata, _ := node["metadata"].(map[string]any)
	if metadata == nil {
		metadata = map[string]any{}
		node["metadata"] = metadata
	}
	return metadata
}
func agentMediaFindNode(project map[string]any, id string) map[string]any {
	for _, value := range agentMediaArray(project["nodes"]) {
		node, _ := value.(map[string]any)
		if agentMediaString(node["id"]) == id {
			return node
		}
	}
	return nil
}
func agentMediaArray(value any) []any {
	if values, ok := value.([]any); ok {
		return values
	}
	if values, ok := value.([]map[string]any); ok {
		result := make([]any, len(values))
		for i, v := range values {
			result[i] = v
		}
		return result
	}
	return nil
}
func agentMediaClone(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	cloned := make(map[string]any, len(value))
	for key, item := range value {
		cloned[key] = cloneAgentMediaValue(item)
	}
	return cloned
}
func agentMediaCloneSources(values []map[string]any) []map[string]any {
	result := make([]map[string]any, len(values))
	for i, v := range values {
		result[i] = agentMediaClone(v)
	}
	return result
}
func agentMediaString(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}
func agentMediaInt(value any) int { return int(agentMediaNumber(value, 0)) }
func agentMediaNumber(value any, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	var number float64
	if _, err := fmt.Sscan(agentMediaString(value), &number); err != nil {
		return fallback
	}
	return number
}
func agentMediaDimensions(value string) (int, int) {
	var w, h int
	_, _ = fmt.Sscanf(value, "%dx%d", &w, &h)
	return w, h
}

func agentMediaNodePatch(node map[string]any) map[string]any {
	source := agentMediaMetadata(node)
	metadata := map[string]any{}
	for _, key := range []string{"status", "progress", "content", "storageKey", "mimeType", "bytes", "naturalWidth", "naturalHeight", "durationMs", "originalDurationMs", "subtitleStorageKey", "subtitleUrl", "downloadStorageKey", "downloadUrl", "downloadMimeType", "errorDetails", "imageTaskId", "imageTaskResultId", "audioTaskId", "audioTaskResultId", "videoTaskId", "videoTaskVideoId", "startedAt", "panoramaProjection"} {
		if value, ok := source[key]; ok {
			metadata[key] = value
		}
	}
	patch := map[string]any{"id": node["id"], "metadata": metadata}
	if source["status"] == "success" && !agentMediaBool(source["freeResize"]) {
		if node["type"] == "image" || node["type"] == "video" {
			patch["width"] = node["width"]
			patch["height"] = node["height"]
		}
	}
	return patch
}

func agentMediaMerge(ctx context.Context, exec *AgentExecution, patches []map[string]any) error {
	if exec.PersistMedia == nil {
		return errors.New("媒体结果合并持久化服务不可用")
	}
	project, err := exec.PersistMedia(ctx, patches)
	if err != nil {
		return err
	}
	exec.Project = project
	if exec.Emit != nil {
		exec.Emit("canvas", map[string]any{"project": agentMediaClone(project), "state": agentMediaClone(exec.State)})
	}
	return nil
}

func (job agentMediaJob) completeVideo(ctx context.Context, data []byte, mimeType string) {
	width, height, duration, err := probeAgentMedia(ctx, data, true)
	if err != nil {
		job.retainVideoOutcome(ctx, err)
		return
	}
	uploaded, err := job.persistOutput(withGeneratedMediaDuration(ctx, durationMilliseconds(duration)), data, mimeType)
	if err != nil {
		job.retainVideoOutcome(ctx, err)
		return
	}
	task := job.videoTask
	task.VideoURL = uploaded.URL
	task.StorageKey = uploaded.StorageKey
	task.Status = "completed"
	task.Progress = 100
	task.CompletedAt = now()
	task.Seconds = fmt.Sprint(duration)
	task.Size = fmt.Sprintf("%dx%d", width, height)
	task.ResponseBody = "[video persisted]"
	task.UpdatedAt = now()
	saved, err := repository.SaveVideoTask(task)
	if err != nil {
		job.retainVideoOutcome(ctx, err)
		return
	}
	response := VideoTaskResponse(saved)
	response["mimeType"] = uploaded.MimeType
	response["bytes"] = uploaded.Bytes
	job.publish(ctx, response)
}

func agentMediaReject(ctx context.Context, exec *AgentExecution, node map[string]any, reason error) error {
	project := agentMediaClone(exec.Project)
	target := agentMediaFindNode(project, agentMediaString(node["id"]))
	metadata := agentMediaMetadata(target)
	metadata["status"] = "error"
	metadata["errorDetails"] = reason.Error()
	return errors.Join(reason, agentMediaCommit(ctx, exec, project))
}

func cloneAgentMediaValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return agentMediaClone(typed)
	case []any:
		result := make([]any, len(typed))
		for index, item := range typed {
			result[index] = cloneAgentMediaValue(item)
		}
		return result
	case []map[string]any:
		return agentMediaCloneSources(typed)
	case []string:
		result := make([]string, len(typed))
		copy(result, typed)
		return result
	default:
		return value
	}
}

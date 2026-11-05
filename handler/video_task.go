package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
)

func StartVideoTaskPoller() {
	service.StartVideoTaskPoller(pollVideoTaskFromUpstream)
}

func UserVideoTasks(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	tasks, err := service.ListUserVideoTasks(user.ID, "video-workbench", 100)
	if err != nil {
		log.Printf("list video tasks failed: user=%s err=%v", user.ID, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, tasks)
}

func DeleteUserVideoTask(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	id = strings.TrimSpace(id)
	if id == "" {
		Fail(w, "视频任务不存在")
		return
	}
	if err := service.DeleteUserVideoTask(user.ID, id); err != nil {
		log.Printf("delete video task failed: user=%s id=%s err=%v", user.ID, id, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, map[string]any{"deleted": true})
}

func RecoverUserVideo(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	var input service.RecoverVideoInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "参数无效")
		return
	}
	recovered, err := service.RecoverVideoMedia(user.ID, input)
	if err != nil || recovered.StorageKey == "" {
		log.Printf("recover video failed user=%s task=%s err=%v", user.ID, firstNonEmpty(input.TaskID, input.VideoID), err)
		Fail(w, "视频无法从上游补回，可能已过期")
		return
	}
	OK(w, recovered)
}

func proxyAIVideoTaskRequest(w http.ResponseWriter, r *http.Request) {
	startedAt := time.Now()
	user, authorized := service.UserFromContext(r.Context())
	logContext := aiLogContext{StartedAt: startedAt, Endpoint: "/videos", Method: http.MethodPost, UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username)}
	handedOff := false
	localError := "视频请求未提交"
	defer func() {
		if authorized && !handedOff {
			saveAIProxyLog(logContext, 0, "", localError)
		}
	}()
	body, contentType, modelName, err := readAIRequest(r)
	if err != nil {
		localError = err.Error()
		log.Printf("AI video request read failed: %v", err)
		FailError(w, err)
		return
	}
	logContext.Model, logContext.RequestBody = modelName, summarizeAIRequest(body, contentType)
	if !authorized {
		Fail(w, "未登录或权限不足")
		return
	}
	clientTaskID := readClientVideoTaskID(r)
	if clientTaskID != "" {
		existing, found, findErr := service.GetUserVideoTask(user.ID, clientTaskID)
		if findErr != nil {
			localError = findErr.Error()
			log.Printf("read existing video task failed: user=%s task=%s err=%v", user.ID, clientTaskID, findErr)
			Fail(w, "AI 接口请求失败")
			return
		}
		if found {
			handedOff = true // An idempotent read is not another model invocation.
			OK(w, service.VideoTaskResponse(existing))
			return
		}
	}
	channel, err := service.PlatformModelChannel(user, modelName)
	if err != nil {
		localError = "模型渠道选择失败：" + err.Error()
		log.Printf("AI video select channel failed: model=%s err=%v", modelName, err)
		failAIChannelSelect(w, err, "AI 接口请求失败")
		return
	}
	handedOff = true
	payload, status, _, billing, err := service.ExecuteVideoTaskRequest(r.Context(), service.CanvasMediaRequest{
		User: user, Channel: channel, Model: modelName, Endpoint: "/videos", Body: body, ContentType: contentType,
	}, readVideoTaskSource(r), readVideoTaskSourceID(r), clientTaskID)
	if err != nil {
		if billing != nil && billing.Charge.Status == model.BillingAwaitingUsage &&
			!errors.Is(err, service.ErrLegacyCanvasVideoNotDispatched) {
			// The provider may have accepted the request. Keep its charge linked
			// to a visible task instead of inviting another paid submission.
			task, saveErr := service.CreateVideoTask(service.VideoTaskCreateInput{
				UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
				Model: modelName, ChannelID: channel.ID, ChannelName: channel.Name,
				Source: readVideoTaskSource(r), SourceID: readVideoTaskSourceID(r), ClientTaskID: readClientVideoTaskID(r),
				Status: "processing", BillingID: billing.ID(), ErrorDetail: err.Error(),
				RequestBody: fmt.Sprintf(`{"model":%q,"endpoint":"/videos"}`, modelName),
			})
			if saveErr == nil {
				OK(w, service.VideoTaskResponse(task))
				return
			}
			log.Printf("save uncertain video task failed model=%s billing=%s err=%v", modelName, billing.ID(), saveErr)
		}
		if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
			FailWithStatus(w, status, err.Error())
		} else {
			FailError(w, err)
		}
		return
	}
	parsed := parseVideoTaskPayload(payload, modelName)
	usage, _ := service.ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json")
	requestSummary := fmt.Sprintf(`{"model":%q,"endpoint":"/videos"}`, modelName)
	task, err := service.CreateVideoTask(service.VideoTaskCreateInput{
		UserID:          user.ID,
		UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
		Model:           modelName,
		ChannelID:       channel.ID,
		ChannelName:     channel.Name,
		Source:          readVideoTaskSource(r),
		SourceID:        readVideoTaskSourceID(r),
		ClientTaskID:    readClientVideoTaskID(r),
		UpstreamTaskID:  parsed.UpstreamTaskID,
		UpstreamVideoID: parsed.UpstreamVideoID,
		Status:          parsed.Status,
		Progress:        parsed.Progress,
		Seconds:         parsed.Seconds,
		Size:            parsed.Size,
		VideoURL:        parsed.VideoURL,
		Error:           parsed.Error,
		ErrorDetail:     parsed.ErrorDetail,
		RequestBody:     requestSummary,
		ResponseBody:    "[video task submitted]",
		BillingID:       billing.ID(),
		BillingUsage:    &usage,
		Credits:         billing.Credits(),
	})
	if err != nil {
		log.Printf("save video task failed: model=%s err=%v", modelName, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, service.VideoTaskResponse(task))
}

func readClientVideoTaskID(r *http.Request) string {
	id := strings.TrimSpace(r.Header.Get("X-Client-Video-Task-ID"))
	if isClientVideoTaskID(id) {
		return id
	}
	return ""
}

func readVideoTaskSource(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("X-Video-Task-Source"))
}

func readVideoTaskSourceID(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("X-Video-Task-Source-ID"))
}

func isClientVideoTaskID(id string) bool {
	return strings.HasPrefix(strings.TrimSpace(id), "client_video_task_")
}

func serveAIVideoTask(w http.ResponseWriter, r *http.Request, id string) bool {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		return false
	}
	task, found, err := service.GetUserVideoTask(user.ID, id)
	if err != nil {
		log.Printf("read video task failed: id=%s user=%s err=%v", id, user.ID, err)
		Fail(w, "AI 接口请求失败")
		return true
	}
	if !found {
		return false
	}
	OK(w, service.VideoTaskResponse(task))
	return true
}

func serveGeminiVideoTaskContent(w http.ResponseWriter, r *http.Request, id string) bool {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		return false
	}
	task, found, err := service.GetUserVideoTask(user.ID, strings.TrimSpace(id))
	if err != nil || !found {
		return false
	}
	channel, err := service.PlatformModelChannel(user, task.Model)
	if err != nil || !service.IsGeminiChannel(channel) {
		return false
	}
	if strings.TrimSpace(task.VideoURL) == "" {
		Fail(w, "Gemini Veo 任务完成但没有返回视频地址")
		return true
	}
	request, err := http.NewRequest(http.MethodGet, task.VideoURL, nil)
	if err != nil {
		Fail(w, "视频内容下载失败")
		return true
	}
	service.SetModelChannelAuthHeader(request, channel)
	response, err := service.HTTPClientForChannel(channel).Do(request)
	if err != nil {
		Fail(w, "视频内容下载失败")
		return true
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		Fail(w, readUpstreamAIErrorMessage(nil, response.StatusCode))
		return true
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
	return true
}

func pollVideoTaskFromUpstream(task model.VideoTask) (service.VideoTaskPollUpdate, error) {
	if strings.HasPrefix(task.ChannelID, "agent-byok:") {
		return service.VideoTaskPollUpdate{}, errors.New("模型凭据已从内存失效，无法继续查询已有视频任务，请补充凭据后查询，勿重复提交")
	}
	user, ok, err := repository.GetUserByID(task.UserID)
	if err != nil || !ok {
		return service.VideoTaskPollUpdate{}, errors.New("用户不存在")
	}
	channel, err := service.PlatformModelChannel(model.PublicUser(user), task.Model)
	if err != nil {
		return service.VideoTaskPollUpdate{}, err
	}
	pollID := firstNonEmpty(task.UpstreamTaskID, task.ID)
	if isAgnesVideoModel(task.Model) && strings.HasPrefix(task.UpstreamVideoID, "video_") {
		pollID = task.UpstreamVideoID
	}
	if strings.TrimSpace(pollID) == "" {
		return service.VideoTaskPollUpdate{}, errors.New("视频任务缺少上游任务 ID")
	}
	endpoint := "/videos/" + pollID
	upstreamPath := resolveAIProxyPath(channel, task.Model, endpoint)
	request, err := http.NewRequest(http.MethodGet, resolveAIProxyURL(channel, task.Model, upstreamPath), nil)
	if err != nil {
		return service.VideoTaskPollUpdate{}, err
	}
	service.SetModelChannelAuthHeader(request, channel)
	startedAt := time.Now()
	logContext := aiLogContext{
		StartedAt:       startedAt,
		Endpoint:        endpoint,
		Method:          http.MethodGet,
		Model:           task.Model,
		Channel:         channel,
		UserID:          task.UserID,
		UserDisplayName: task.UserDisplayName,
		RequestBody:     fmt.Sprintf(`{"taskId":%q}`, pollID),
	}
	payload, status, err := doAIRequest(request, channel)
	if err != nil {
		saveAIProxyLog(logContext, 0, "", err.Error())
		return service.VideoTaskPollUpdate{}, err
	}
	if status >= http.StatusBadRequest {
		message := readUpstreamAIErrorMessage(payload, status)
		saveAIProxyLog(logContext, status, string(payload), strings.TrimSpace(string(payload)))
		// A polling HTTP error is not a provider task outcome (including a
		// missing/expired task ID). Keep the reservation and keep polling.
		return service.VideoTaskPollUpdate{Status: task.Status, ErrorDetail: message}, nil
	}
	transformed := transformVideoStatusPayload(payload, request, channel, task.Model)
	transformed = service.MediaPreserveBillingUsage(payload, transformed)
	usage, _ := service.ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json")
	parsed := parseVideoTaskPayload(transformed, task.Model)
	if parsed.Status == "failed" && parsed.Error == "" {
		parsed.Error = firstNonEmpty(parsed.ErrorDetail, "视频任务生成失败")
	}
	if errMessage := readVideoStatusErrorMessage(payload, transformed, channel, task.Model); errMessage != "" {
		if parsed.Error == "" {
			parsed.Error = errMessage
		}
		parsed.Status = "failed"
	}
	if parsed.ErrorDetail == "" && len(payload) > 0 && parsed.Error != "" {
		parsed.ErrorDetail = string(payload)
	}
	storageKey := task.StorageKey
	if shouldPersistVideoContent(task.Model, parsed) {
		if parsed.VideoURL != "" {
			if next, err := service.PersistRemoteVideoURL(task, parsed.VideoURL); err != nil {
				log.Printf("persist video url failed model=%s task=%s err=%v", task.Model, task.ID, err)
			} else {
				parsed.VideoURL = next.VideoURL
				storageKey = next.StorageKey
			}
		} else if url, key, err := persistMiniMaxVideoContent(task, channel, pollID); err != nil {
			log.Printf("persist video content failed model=%s task=%s err=%v", task.Model, task.ID, err)
		} else if url != "" {
			parsed.VideoURL = url
			storageKey = key
		}
	}
	if service.ShouldLogVideoPoll(parsed.Status, status) && !(service.IsCompletedVideoTaskStatus(task.ProviderStatus) && service.IsCompletedVideoTaskStatus(parsed.Status)) && !(service.IsFailedVideoTaskStatus(task.ProviderStatus) && service.IsFailedVideoTaskStatus(parsed.Status)) {
		saveAIProxyLog(logContext, status, string(transformed), firstNonEmpty(parsed.Error, ""))
	}
	return service.VideoTaskPollUpdate{
		Status:       parsed.Status,
		Progress:     parsed.Progress,
		Seconds:      parsed.Seconds,
		Size:         parsed.Size,
		VideoURL:     parsed.VideoURL,
		StorageKey:   storageKey,
		Error:        parsed.Error,
		ErrorDetail:  parsed.ErrorDetail,
		ResponseBody: string(transformed),
		BillingUsage: &usage,
	}, nil
}

func shouldPersistVideoContent(modelName string, parsed parsedVideoTaskPayload) bool {
	if parsed.Error != "" {
		return false
	}
	if parsed.VideoURL != "" {
		return !service.IsStoredVideoURL(parsed.VideoURL)
	}
	if service.IsMiniMaxH3ModelName(modelName) {
		return service.IsCompletedVideoTaskStatus(parsed.Status)
	}
	if service.IsWan3VideoModelName(modelName) || isSeedanceVideoModelName(modelName) {
		return service.IsCompletedVideoTaskStatus(parsed.Status) || parsed.Progress >= 100
	}
	return false
}

func persistMiniMaxVideoContent(task model.VideoTask, channel model.ModelChannel, taskID string) (string, string, error) {
	request, err := http.NewRequest(http.MethodGet, resolveAIProxyURL(channel, task.Model, "/videos/"+taskID+"/content"), nil)
	if err != nil {
		return "", "", err
	}
	service.SetModelChannelAuthHeader(request, channel)
	response, err := service.HTTPClientForChannel(channel).Do(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusAccepted {
		return "", "", nil
	}
	if response.StatusCode >= http.StatusBadRequest {
		return "", "", fmt.Errorf("content request returned %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 512<<20))
	if err != nil {
		return "", "", err
	}
	if len(body) == 0 {
		return "", "", nil
	}
	contentType := response.Header.Get("Content-Type")
	if strings.Contains(contentType, "application/json") {
		var payload any
		if json.Unmarshal(body, &payload) == nil {
			return findFirstHTTPURL(payload), "", nil
		}
	}
	if !strings.HasPrefix(contentType, "video/") {
		contentType = http.DetectContentType(body)
	}
	if !strings.HasPrefix(contentType, "video/") {
		return "", "", fmt.Errorf("content response is %s", contentType)
	}
	user, found, err := repository.GetUserByID(task.UserID)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", errors.New("task user not found")
	}
	uploaded, err := service.UploadStorageObject(service.WithUser(context.Background(), model.PublicUser(user)), "generated-video.mp4", contentType, body)
	if err != nil {
		return "", "", err
	}
	return uploaded.URL, uploaded.StorageKey, nil
}

func doAIRequest(request *http.Request, channel model.ModelChannel) ([]byte, int, error) {
	response, err := service.HTTPClientForChannel(channel).Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(response.Body, 1024*1024))
	return payload, response.StatusCode, nil
}

func transformVideoStatusPayload(payload []byte, request *http.Request, channel model.ModelChannel, modelName string) []byte {
	return service.MediaTransformVideoStatusPayload(payload, request, channel, modelName)
}

func readVideoStatusErrorMessage(raw []byte, transformed []byte, unused2 model.ModelChannel, unused3 string) string {
	return service.MediaReadVideoStatusErrorMessage(raw, transformed, unused2, unused3)
}

type parsedVideoTaskPayload = service.MediaParsedVideoTaskPayload

func parseVideoTaskPayload(payload []byte, modelName string) parsedVideoTaskPayload {
	return service.MediaParseVideoTaskPayload(payload, modelName)
}

func findFirstHTTPURL(value any) string {
	return service.MediaFindFirstHTTPURL(value)
}

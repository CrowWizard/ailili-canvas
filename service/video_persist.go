package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type RecoverVideoInput struct {
	URL        string `json:"url"`
	StorageKey string `json:"storageKey"`
	TaskID     string `json:"taskId"`
	VideoID    string `json:"videoId"`
	Model      string `json:"-"`
}

type RecoveredVideo struct {
	URL        string `json:"url"`
	StorageKey string `json:"storageKey"`
}

var errVideoTaskNotReady = errors.New("上游视频任务尚未完成")
var ErrVideoTaskNotFound = errors.New("视频任务不存在或无权访问")
var ErrVideoMediaExpired = errors.New("视频文件已过期")

func IsStoredVideoURL(videoURL string) bool {
	value := strings.TrimSpace(videoURL)
	if value == "" {
		return false
	}
	if strings.Contains(value, "/api/files/") && strings.Contains(value, "/content") {
		return true
	}
	base := strings.TrimRight(strings.TrimSpace(config.Cfg.StoragePublicURL), "/")
	return base != "" && strings.HasPrefix(value, base)
}

func IsServerStorageKey(storageKey string) bool {
	value := strings.TrimSpace(storageKey)
	return strings.HasPrefix(value, "server:") && !strings.HasPrefix(value, "server:webdav:")
}

func PersistRemoteVideoURL(task model.VideoTask, videoURL string) (model.VideoTask, error) {
	if task.ID != "" {
		existing, found, err := repository.GetUserVideoTask(task.UserID, task.ID)
		if err != nil {
			return task, err
		}
		if found {
			task = existing
		}
	}
	uploaded, err := uploadRemoteVideoForUser(videoTaskDurationContext(context.Background(), task), task.UserID, videoURL)
	if err != nil {
		return task, err
	}
	if uploaded.StorageKey == "" {
		return task, nil
	}
	task.VideoURL = uploaded.URL
	task.StorageKey = uploaded.StorageKey
	if strings.TrimSpace(task.ID) == "" {
		return task, nil
	}
	saved, err := repository.SaveVideoTask(task)
	if err != nil {
		return task, err
	}
	saved = finalizeVideoTaskBilling(saved)
	return saved, syncWorkbenchVideoTask(saved)
}

func EnsureVideoTaskStored(task model.VideoTask) (model.VideoTask, error) {
	if !IsCompletedVideoTaskStatus(task.Status) || strings.TrimSpace(task.Error) != "" || strings.TrimSpace(task.StorageKey) != "" || IsStoredVideoURL(task.VideoURL) {
		return task, nil
	}
	if strings.TrimSpace(task.VideoURL) == "" {
		return task, nil
	}
	if task.MediaExpiredAt != "" {
		return task, ErrVideoMediaExpired
	}
	next, err := PersistRemoteVideoURL(task, task.VideoURL)
	if errors.Is(err, ErrVideoMediaExpired) {
		if markErr := repository.MarkVideoTaskMediaExpired(task.ID, now()); markErr != nil {
			return next, markErr
		}
	}
	return next, err
}

func RecoverVideoMedia(userID string, input RecoverVideoInput) (RecoveredVideo, error) {
	userID = strings.TrimSpace(userID)
	input.URL = recoverableVideoURL(input.URL)
	input.StorageKey = strings.TrimSpace(input.StorageKey)
	input.TaskID = strings.TrimSpace(input.TaskID)
	input.VideoID = strings.TrimSpace(input.VideoID)
	input.Model = strings.TrimSpace(input.Model)
	if userID == "" || (input.TaskID == "" && input.VideoID == "") {
		return RecoveredVideo{}, ErrVideoTaskNotFound
	}
	task, found, err := lookupVideoTaskForRecover(userID, input)
	if err != nil {
		return RecoveredVideo{}, err
	}
	if !found {
		return RecoveredVideo{}, ErrVideoTaskNotFound
	}
	if found {
		task = normalizeStoredVideoTaskFailure(task)
		if IsFailedVideoTaskStatus(task.Status) || strings.TrimSpace(task.Error) != "" {
			return RecoveredVideo{}, errors.New(firstNonEmptyString(task.Error, "视频任务失败"))
		}
		if stored, ok := recoveredFromStored(RecoverVideoInput{URL: task.VideoURL, StorageKey: task.StorageKey}); ok {
			return stored, nil
		}
		next, persistErr := EnsureVideoTaskStored(task)
		if errors.Is(persistErr, ErrVideoMediaExpired) {
			return RecoveredVideo{}, persistErr
		}
		if persistErr == nil && next.StorageKey != "" {
			return RecoveredVideo{URL: next.VideoURL, StorageKey: next.StorageKey}, nil
		}
		input.Model = task.Model
		input.TaskID = task.ID
		input.VideoID = task.UpstreamVideoID
		if input.URL == "" {
			input.URL = task.VideoURL
		}
	}
	if input.URL != "" && !IsStoredVideoURL(input.URL) {
		if next, persistErr := PersistRemoteVideoURL(model.VideoTask{ID: firstNonEmptyString(input.TaskID, input.VideoID), UserID: userID, Model: input.Model, VideoURL: input.URL}, input.URL); persistErr == nil && next.StorageKey != "" {
			return RecoveredVideo{URL: next.VideoURL, StorageKey: next.StorageKey}, nil
		}
	}
	return recoverVideoFromUpstream(userID, input)
}

func recoverableVideoURL(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "blob:") || strings.HasPrefix(value, "data:") {
		return ""
	}
	return value
}

func recoveredFromStored(input RecoverVideoInput) (RecoveredVideo, bool) {
	if IsServerStorageKey(input.StorageKey) {
		return RecoveredVideo{URL: playbackURLForStorageKey(input.StorageKey, input.URL), StorageKey: input.StorageKey}, true
	}
	if IsStoredVideoURL(input.URL) {
		return RecoveredVideo{URL: input.URL, StorageKey: input.StorageKey}, true
	}
	return RecoveredVideo{}, false
}

func playbackURLForStorageKey(storageKey, fallback string) string {
	objectID := serverStorageObjectID(storageKey)
	if objectID == "" {
		return fallback
	}
	return "/api/files/" + objectID + "/content"
}

func lookupVideoTaskForRecover(userID string, input RecoverVideoInput) (model.VideoTask, bool, error) {
	for _, id := range uniqueNonEmptyStrings(input.TaskID, input.VideoID) {
		task, found, err := repository.GetUserVideoTask(userID, id)
		if err != nil {
			return model.VideoTask{}, false, err
		}
		if found {
			return task, true, nil
		}
	}
	return model.VideoTask{}, false, nil
}

func recoverVideoFromUpstream(userID string, input RecoverVideoInput) (RecoveredVideo, error) {
	task, known, err := lookupVideoTaskForRecover(userID, input)
	if err != nil {
		return RecoveredVideo{}, err
	}
	if !known {
		return RecoveredVideo{}, ErrVideoTaskNotFound
	}
	ids := uniqueNonEmptyStrings(task.UpstreamVideoID, task.UpstreamTaskID)
	if len(ids) == 0 {
		return RecoveredVideo{}, errors.New("视频缺少任务 ID，无法从上游补回")
	}
	channel, err := VideoTaskChannel(task)
	if err != nil {
		return RecoveredVideo{}, err
	}
	client := HTTPClientForChannel(channel)
	var lastErr error
	for _, id := range ids {
		if recovered, err := recoverVideoByUpstreamID(userID, task.Model, channel, client, id); err != nil {
			lastErr = err
		} else if recovered.StorageKey != "" {
			return recovered, nil
		}
	}
	if lastErr != nil {
		return RecoveredVideo{}, lastErr
	}
	return RecoveredVideo{}, errors.New("上游视频已失效，无法补回")
}

func recoverVideoByUpstreamID(userID, modelName string, channel model.ModelChannel, client *http.Client, id string) (RecoveredVideo, error) {
	statusURL := BuildModelChannelURL(channel, "/videos/"+id)
	if payload, err := getJSONPayload(client, channel, statusURL); err == nil {
		status := upstreamVideoStatus(payload)
		raw, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			return RecoveredVideo{}, marshalErr
		}
		if task, found, findErr := repository.GetUserVideoTask(userID, id); findErr != nil {
			return RecoveredVideo{}, findErr
		} else if found {
			usage, _ := ParseBillingUsage(model.AIModelTypeVideo, raw, "application/json")
			update := VideoTaskPollUpdate{Status: status, VideoURL: firstHTTPURL(payload), BillingUsage: &usage}
			if IsFailedVideoTaskStatus(status) {
				update.Error = firstNonEmptyString(upstreamVideoErrorMessage(payload), "上游视频任务失败")
			}
			if err := UpdateVideoTaskFromPoll(task, update); err != nil {
				return RecoveredVideo{}, err
			}
		}
		if IsFailedVideoTaskStatus(status) {
			message := upstreamVideoErrorMessage(payload)
			return RecoveredVideo{}, errors.New(firstNonEmptyString(message, "上游视频任务失败"))
		}
		if remoteURL := firstHTTPURL(payload); remoteURL != "" && !IsStoredVideoURL(remoteURL) {
			next, persistErr := PersistRemoteVideoURL(model.VideoTask{ID: id, UserID: userID, Model: modelName, Status: "completed", VideoURL: remoteURL}, remoteURL)
			if persistErr == nil && next.StorageKey != "" {
				return RecoveredVideo{URL: next.VideoURL, StorageKey: next.StorageKey}, nil
			}
			if persistErr != nil {
				return RecoveredVideo{}, persistErr
			}
		}
		if status != "" && !IsCompletedVideoTaskStatus(status) {
			return RecoveredVideo{}, errVideoTaskNotReady
		}
	}
	contentURL := BuildModelChannelURL(channel, "/videos/"+id+"/content")
	body, contentType, err := getVideoBytes(client, channel, contentURL)
	if err != nil {
		return RecoveredVideo{}, err
	}
	if strings.Contains(contentType, "json") {
		var payload any
		if json.Unmarshal(body, &payload) == nil {
			if remoteURL := firstHTTPURL(payload); remoteURL != "" {
				next, persistErr := PersistRemoteVideoURL(model.VideoTask{ID: id, UserID: userID, Model: modelName, Status: "completed", VideoURL: remoteURL}, remoteURL)
				if persistErr != nil {
					return RecoveredVideo{}, persistErr
				}
				if next.StorageKey != "" {
					return RecoveredVideo{URL: next.VideoURL, StorageKey: next.StorageKey}, nil
				}
			}
		}
		return RecoveredVideo{}, errors.New("上游未返回视频文件")
	}
	task, _, err := repository.GetUserVideoTask(userID, id)
	if err != nil {
		return RecoveredVideo{}, err
	}
	uploaded, err := uploadVideoBytesForUser(videoTaskDurationContext(context.Background(), task), userID, contentType, body)
	if err != nil {
		return RecoveredVideo{}, err
	}
	task = model.VideoTask{ID: id, UserID: userID, Model: modelName, Status: "completed", VideoURL: uploaded.URL, StorageKey: uploaded.StorageKey, Progress: 100}
	if existing, found, findErr := repository.GetUserVideoTask(userID, id); findErr != nil {
		return RecoveredVideo{}, findErr
	} else if found {
		task = existing
		task.Status = "completed"
		task.Progress = 100
		task.CompletedAt = now()
		task.VideoURL = uploaded.URL
		task.StorageKey = uploaded.StorageKey
	}
	saved, saveErr := repository.SaveVideoTask(task)
	if saveErr != nil {
		return RecoveredVideo{URL: uploaded.URL, StorageKey: uploaded.StorageKey}, nil
	}
	finalizeVideoTaskBilling(saved)
	return RecoveredVideo{URL: uploaded.URL, StorageKey: uploaded.StorageKey}, nil
}

func upstreamVideoStatus(value any) string {
	object, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	for _, key := range []string{"status", "state"} {
		if status, ok := object[key].(string); ok && strings.TrimSpace(status) != "" {
			return NormalizeVideoTaskStatus(status)
		}
	}
	for _, key := range []string{"data", "result", "video"} {
		if status := upstreamVideoStatus(object[key]); status != "" {
			return status
		}
	}
	return ""
}

func upstreamVideoErrorMessage(value any) string {
	object, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	for _, key := range []string{"error", "error_detail", "detail", "message"} {
		switch item := object[key].(type) {
		case string:
			if strings.TrimSpace(item) != "" {
				return strings.TrimSpace(item)
			}
		default:
			if message := upstreamVideoErrorMessage(item); message != "" {
				return message
			}
		}
	}
	for _, key := range []string{"data", "result", "video"} {
		if message := upstreamVideoErrorMessage(object[key]); message != "" {
			return message
		}
	}
	return ""
}

func uploadRemoteVideoForUser(ctx context.Context, userID, videoURL string) (UploadedStorageObject, error) {
	videoURL = strings.TrimSpace(videoURL)
	if videoURL == "" || IsStoredVideoURL(videoURL) {
		return UploadedStorageObject{}, nil
	}
	request, err := http.NewRequest(http.MethodGet, videoURL, nil)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	request.Header.Set("User-Agent", "infinite-canvas")
	response, err := (&http.Client{Timeout: 10 * time.Minute}).Do(request)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone {
			return UploadedStorageObject{}, errors.Join(ErrVideoMediaExpired, errors.New(response.Status))
		}
		return UploadedStorageObject{}, errors.New(response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 512<<20))
	if err != nil {
		return UploadedStorageObject{}, err
	}
	contentType := response.Header.Get("Content-Type")
	if strings.Contains(contentType, "json") {
		var payload any
		if json.Unmarshal(body, &payload) == nil {
			if nested := firstHTTPURL(payload); nested != "" && nested != videoURL {
				return uploadRemoteVideoForUser(ctx, userID, nested)
			}
		}
		return UploadedStorageObject{}, errors.New("remote video url returned json")
	}
	return uploadVideoBytesForUser(ctx, userID, contentType, body)
}

func uploadVideoBytesForUser(ctx context.Context, userID, contentType string, body []byte) (UploadedStorageObject, error) {
	if len(body) == 0 {
		return UploadedStorageObject{}, errors.New("empty video body")
	}
	if !strings.HasPrefix(contentType, "video/") {
		contentType = http.DetectContentType(body)
	}
	if !strings.HasPrefix(contentType, "video/") {
		return UploadedStorageObject{}, errors.New("remote content is not a video")
	}
	user, found, err := repository.GetUserByID(userID)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	if !found {
		return UploadedStorageObject{}, errors.New("task user not found")
	}
	return UploadStorageObject(WithUser(ctx, model.PublicUser(user)), "generated-video.mp4", contentType, body)
}

func videoTaskDurationContext(ctx context.Context, task model.VideoTask) context.Context {
	value := generationDuration([]repository.StorageGenerationDuration{{RequestPayload: task.RequestPayload,
		RequestBody: task.RequestBody, ContentType: task.RequestContentType, Seconds: task.Seconds}})
	if value.Milliseconds > 0 {
		return context.WithValue(ctx, storageDurationContextKey{}, value)
	}
	return ctx
}

// UploadVideoTaskContent 在登记素材前复用生成任务的请求时长。
func UploadVideoTaskContent(ctx context.Context, task model.VideoTask, contentType string,
	body []byte) (UploadedStorageObject, error) {
	return uploadVideoBytesForUser(videoTaskDurationContext(ctx, task), task.UserID, contentType, body)
}

func getJSONPayload(client *http.Client, channel model.ModelChannel, rawURL string) (any, error) {
	body, contentType, err := getVideoBytes(client, channel, rawURL)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(contentType, "json") && !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) && !bytes.HasPrefix(bytes.TrimSpace(body), []byte("[")) {
		return nil, errors.New("upstream status is not json")
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func getVideoBytes(client *http.Client, channel model.ModelChannel, rawURL string) ([]byte, string, error) {
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	SetModelChannelAuthHeader(request, channel)
	response, err := client.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusAccepted {
		return nil, "", errors.New("upstream video not ready")
	}
	if response.StatusCode >= http.StatusBadRequest {
		return nil, "", errors.New(response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 512<<20))
	if err != nil {
		return nil, "", err
	}
	return body, response.Header.Get("Content-Type"), nil
}

func firstHTTPURL(value any) string {
	switch item := value.(type) {
	case string:
		trimmed := strings.TrimSpace(item)
		if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
			return trimmed
		}
	case map[string]any:
		for _, key := range []string{"video_url", "url", "output_url", "download_url"} {
			if found := firstHTTPURL(item[key]); found != "" {
				return found
			}
		}
		for _, nested := range item {
			if found := firstHTTPURL(nested); found != "" {
				return found
			}
		}
	case []any:
		for _, nested := range item {
			if found := firstHTTPURL(nested); found != "" {
				return found
			}
		}
	}
	return ""
}

func uniqueNonEmptyStrings(values ...string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

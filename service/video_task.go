package service

import (
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

const videoTaskPollInterval = 5 * time.Second
const videoTaskFinishedRetention = 10 * time.Minute
const videoTaskCleanupInterval = 10 * time.Minute

var (
	videoTaskPollerOnce  sync.Once
	videoTaskPollWake    = make(chan struct{}, 1)
	videoTaskPollerMu    sync.RWMutex
	videoTaskPoller      VideoTaskPollFunc
	videoTaskRunningMu   sync.Mutex
	videoTaskRunning     bool
	videoTaskWakePending bool
)

type VideoTaskCreateInput struct {
	UserID              string
	UserDisplayName     string
	Model               string
	UpstreamModel       string
	ChannelID           string
	UserChannelID       string
	ChannelName         string
	Source              string
	SourceID            string
	ClientTaskID        string
	UpstreamTaskID      string
	UpstreamVideoID     string
	Status              string
	Progress            int
	Seconds             string
	Size                string
	VideoURL            string
	Error               string
	ErrorDetail         string
	RequestBody         string
	ResponseBody        string
	BillingID           string
	VideoCapabilityJSON string
	BillingUsage        *model.BillingUsage
	Credits             int
}

type VideoTaskPollUpdate struct {
	Status       string
	Progress     int
	Seconds      string
	Size         string
	VideoURL     string
	StorageKey   string
	Error        string
	ErrorDetail  string
	ResponseBody string
	BillingUsage *model.BillingUsage
}

type VideoTaskPollFunc func(model.VideoTask) (VideoTaskPollUpdate, error)

func CreateVideoTask(input VideoTaskCreateInput) (model.VideoTask, error) {
	current := now()
	status := NormalizeVideoTaskStatus(input.Status)
	if status == "" {
		status = "queued"
	}
	task := model.VideoTask{
		ID:                  firstVideoTaskValue(input.ClientTaskID, input.UpstreamTaskID, input.UpstreamVideoID, "video-task-"+uuid.NewString()),
		UserID:              strings.TrimSpace(input.UserID),
		UserDisplayName:     strings.TrimSpace(input.UserDisplayName),
		Model:               strings.TrimSpace(input.Model),
		UpstreamModel:       strings.TrimSpace(input.UpstreamModel),
		ChannelID:           strings.TrimSpace(input.ChannelID),
		UserChannelID:       strings.TrimSpace(input.UserChannelID),
		ChannelName:         strings.TrimSpace(input.ChannelName),
		Source:              normalizeVideoTaskSource(input.Source),
		SourceID:            strings.TrimSpace(input.SourceID),
		UpstreamTaskID:      strings.TrimSpace(input.UpstreamTaskID),
		UpstreamVideoID:     strings.TrimSpace(input.UpstreamVideoID),
		Status:              status,
		ProviderStatus:      status,
		Progress:            clampProgress(input.Progress),
		Seconds:             strings.TrimSpace(input.Seconds),
		Size:                strings.TrimSpace(input.Size),
		VideoURL:            strings.TrimSpace(input.VideoURL),
		Error:               strings.TrimSpace(input.Error),
		ErrorDetail:         strings.TrimSpace(input.ErrorDetail),
		RequestBody:         input.RequestBody,
		VideoCapabilityJSON: input.VideoCapabilityJSON,
		ResponseBody:        input.ResponseBody,
		LastResponse:        input.ResponseBody,
		BillingID:           strings.TrimSpace(input.BillingID),
		Credits:             input.Credits,
		CreatedAt:           current,
		UpdatedAt:           current,
	}
	if input.BillingUsage != nil {
		usage, err := json.Marshal(input.BillingUsage)
		if err != nil {
			return task, err
		}
		task.BillingUsageJSON = string(usage)
	}
	task.Status = normalizedVideoTaskOutcome(task.Status, task.Error, task.VideoURL)
	task.ProviderStatus = task.Status
	if IsCompletedVideoTaskStatus(task.Status) {
		task.Progress = 100
		task.CompletedAt = current
	} else if IsFailedVideoTaskStatus(task.Status) {
		task.CompletedAt = current
	}
	if task.ProviderStatus == "completed" && task.VideoURL == "" {
		task.Status = "processing"
		task.CompletedAt = ""
	}
	saved, err := repository.SaveVideoTask(task)
	if err == nil {
		saved = finalizeVideoTaskBilling(saved)
	}
	if err == nil && !IsCompletedVideoTaskStatus(saved.Status) && !IsFailedVideoTaskStatus(saved.Status) {
		WakeVideoTaskPoller()
	}
	if err == nil {
		if syncErr := syncWorkbenchVideoTask(saved); syncErr != nil {
			log.Printf("sync video history failed task=%s err=%v", saved.ID, syncErr)
		}
	}
	return saved, err
}

func GetUserVideoTask(userID string, id string) (model.VideoTask, bool, error) {
	task, found, err := repository.GetUserVideoTask(strings.TrimSpace(userID), strings.TrimSpace(id))
	if err != nil || !found {
		return task, found, err
	}
	return normalizeStoredVideoTaskFailure(task), true, nil
}

func ListUserVideoTasks(userID string, source string, limit int) ([]map[string]any, error) {
	tasks, err := repository.ListUserVideoTasks(strings.TrimSpace(userID), normalizeVideoTaskSource(source), limit)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		result = append(result, VideoTaskResponse(task))
	}
	return result, nil
}

func DeleteUserVideoTask(userID string, id string) error {
	return repository.DeleteUserVideoTask(strings.TrimSpace(userID), strings.TrimSpace(id))
}

func VideoTaskResponse(task model.VideoTask) map[string]any {
	task = normalizeStoredVideoTaskFailure(task)
	result := map[string]any{
		"id":            task.ID,
		"object":        "video",
		"model":         task.Model,
		"channelId":     task.ChannelID,
		"userChannelId": task.UserChannelID,
		"channelName":   task.ChannelName,
		"source":        task.Source,
		"source_id":     task.SourceID,
		"status":        task.Status,
		"progress":      task.Progress,
		"task_id":       firstVideoTaskValue(task.UpstreamTaskID, task.ID),
		"video_id":      task.UpstreamVideoID,
		"seconds":       task.Seconds,
		"size":          task.Size,
		"created_at":    task.CreatedAt,
		"updated_at":    task.UpdatedAt,
		"started_at":    task.StartedAt,
		"completed_at":  task.CompletedAt,
		"createdAt":     task.CreatedAt,
		"updatedAt":     task.UpdatedAt,
		"request_body":  task.RequestBody,
	}
	if task.Status == "submission_unknown" {
		result["status_message"] = "视频提交结果尚未确认，请核对原任务，勿重复生成"
	}
	if task.VideoURL != "" && !IsFailedVideoTaskStatus(task.Status) {
		result["url"] = task.VideoURL
		result["video_url"] = task.VideoURL
		result["data"] = []map[string]any{{"url": task.VideoURL}}
	}
	if task.StorageKey != "" && !IsFailedVideoTaskStatus(task.Status) {
		result["storageKey"] = task.StorageKey
	}
	if IsFailedVideoTaskStatus(task.Status) && (task.Error != "" || task.ErrorDetail != "") {
		code := videoTaskErrorCode(task.ErrorDetail, task.Error)
		message := videoTaskUserMessage(code, task.Error, task.ErrorDetail)
		errorPayload := map[string]any{"message": message}
		if code != "" {
			errorPayload["code"] = code
		}
		result["error"] = errorPayload
		result["error_detail"] = task.ErrorDetail
	}
	return result
}

func StartVideoTaskPoller(poll VideoTaskPollFunc) {
	if poll == nil {
		return
	}
	videoTaskPollerMu.Lock()
	videoTaskPoller = poll
	videoTaskPollerMu.Unlock()
	videoTaskPollerOnce.Do(func() {
		go runVideoTaskPoller()
		go func() {
			ticker := time.NewTicker(videoTaskPollInterval)
			defer ticker.Stop()
			for range ticker.C {
				WakeVideoTaskPoller()
			}
		}()
	})
	WakeVideoTaskPoller()
}

func WakeVideoTaskPoller() {
	videoTaskRunningMu.Lock()
	if videoTaskRunning {
		videoTaskWakePending = true
		videoTaskRunningMu.Unlock()
		return
	}
	videoTaskRunning = true
	videoTaskWakePending = false
	videoTaskRunningMu.Unlock()
	select {
	case videoTaskPollWake <- struct{}{}:
	default:
		videoTaskRunningMu.Lock()
		videoTaskRunning = false
		videoTaskRunningMu.Unlock()
	}
}

func runVideoTaskPoller() {
	inFlight := sync.Map{}
	lastCleanupAt := time.Time{}
	for range videoTaskPollWake {
		for {
			current := time.Now()
			// 超过本地派发最长执行时间只标记待确认，不重新派发。
			if err := repository.MarkInterruptedVideoDispatches(videoTaskTime(current.Add(-20*time.Minute)), now()); err != nil {
				log.Printf("mark interrupted video dispatches failed err=%v", err)
			}
			tasks, err := repository.ListDueVideoTasks(200)
			if err != nil {
				log.Printf("list due video tasks failed err=%v", err)
				waitForNextVideoTaskPoll()
				continue
			}
			if len(tasks) == 0 {
				videoTaskRunningMu.Lock()
				if videoTaskWakePending {
					videoTaskWakePending = false
					videoTaskRunningMu.Unlock()
					continue
				}
				videoTaskRunning = false
				videoTaskRunningMu.Unlock()
				break
			}
			if lastCleanupAt.IsZero() || current.Sub(lastCleanupAt) >= videoTaskCleanupInterval {
				if err := repository.DeleteFinishedVideoTasksBefore(videoTaskTime(current.Add(-videoTaskFinishedRetention))); err != nil {
					log.Printf("cleanup finished video tasks failed err=%v", err)
				}
				lastCleanupAt = current
			}
			for _, task := range tasks {
				if err := repository.TouchVideoTaskPoll(task.ID, videoTaskTime(current)); err != nil {
					continue
				}
				outcome := firstVideoTaskValue(task.ProviderStatus, task.Status)
				if IsCompletedVideoTaskStatus(outcome) || IsFailedVideoTaskStatus(outcome) {
					finalizeVideoTaskBilling(task)
					if IsFailedVideoTaskStatus(task.Status) || task.StorageKey != "" {
						continue
					}
				}
				if AgentMediaManagedVideoTask(task.ID) {
					continue
				}
				if _, loaded := inFlight.LoadOrStore(task.ID, true); loaded {
					continue
				}
				go func(task model.VideoTask) {
					defer inFlight.Delete(task.ID)
					if IsCompletedVideoTaskStatus(task.Status) && task.VideoURL != "" {
						_, _ = EnsureVideoTaskStored(task)
						return
					}
					if !task.RecoveryOnly && task.Status == "queued" && len(task.RequestPayload) > 0 && task.DispatchStartedAt == "" {
						dispatchQueuedVideoTask(task)
						return
					}
					poll := currentVideoTaskPoller()
					if poll == nil {
						return
					}
					update, err := poll(task)
					if err != nil {
						update = VideoTaskPollUpdate{Status: task.Status, ErrorDetail: err.Error()}
					}
					if err := UpdateVideoTaskFromPoll(task, update); err != nil {
						log.Printf("update video task failed id=%s err=%v", task.ID, err)
					}
				}(task)
			}
			waitForNextVideoTaskPoll()
		}
	}
}

func currentVideoTaskPoller() VideoTaskPollFunc {
	videoTaskPollerMu.RLock()
	defer videoTaskPollerMu.RUnlock()
	return videoTaskPoller
}

func waitForNextVideoTaskPoll() {
	time.Sleep(videoTaskPollInterval)
}

func UpdateVideoTaskFromPoll(task model.VideoTask, update VideoTaskPollUpdate) error {
	latest, found, err := repository.GetVideoTask(task.ID)
	if err != nil {
		return err
	}
	if found {
		task = latest
		if IsFailedVideoTaskStatus(task.Status) {
			finalizeVideoTaskBilling(task)
			return nil
		}
		if IsCompletedVideoTaskStatus(firstVideoTaskValue(task.ProviderStatus, task.Status)) {
			update.Status = "completed"
			update.Error = ""
		}
	}
	if !found {
		return nil
	}
	current := now()
	task.Status = NormalizeVideoTaskStatus(firstVideoTaskValue(update.Status, task.Status))
	if task.Status == "" {
		task.Status = "processing"
	}
	task.ProviderStatus = NormalizeVideoTaskStatus(firstVideoTaskValue(update.Status, task.ProviderStatus, task.Status))
	if update.Progress > 0 || task.Progress == 0 {
		task.Progress = clampProgress(update.Progress)
	}
	if strings.TrimSpace(update.Seconds) != "" {
		task.Seconds = strings.TrimSpace(update.Seconds)
	}
	if strings.TrimSpace(update.Size) != "" {
		task.Size = strings.TrimSpace(update.Size)
	}
	if strings.TrimSpace(update.VideoURL) != "" {
		task.VideoURL = strings.TrimSpace(update.VideoURL)
	}
	if strings.TrimSpace(update.StorageKey) != "" {
		task.StorageKey = strings.TrimSpace(update.StorageKey)
	}
	if strings.TrimSpace(update.Error) != "" {
		task.Error = strings.TrimSpace(update.Error)
	}
	if strings.TrimSpace(update.ErrorDetail) != "" {
		task.ErrorDetail = strings.TrimSpace(update.ErrorDetail)
	}
	if update.ResponseBody != "" {
		task.LastResponse = update.ResponseBody
	}
	if update.BillingUsage != nil && (update.BillingUsage.Reported || task.BillingUsageJSON == "") {
		usage, err := json.Marshal(update.BillingUsage)
		if err != nil {
			return err
		}
		task.BillingUsageJSON = string(usage)
	}
	task.UpdatedAt = current
	task.LastPolledAt = videoTaskTime(time.Now())
	switch normalizedVideoTaskOutcome(task.Status, task.Error, task.VideoURL) {
	case "completed":
		if strings.TrimSpace(task.VideoURL) != "" {
			task.Status = "completed"
			task.ProviderStatus = "completed"
			task.Progress = 100
			task.CompletedAt = current
			task.Error = ""
			task.ErrorDetail = ""
		} else {
			task.ProviderStatus = "completed"
			task.Status = "processing"
		}
	case "failed":
		task.Status = "failed"
		task.ProviderStatus = "failed"
		task.CompletedAt = current
	}
	saved, err := repository.SaveVideoTask(task)
	if err == nil {
		finalizeVideoTaskBilling(saved)
		err = syncWorkbenchVideoTask(saved)
	}
	return err
}

// Billing follows the provider outcome, not local downloading/storage success.
// Repeated final events reuse the persisted charge and its immutable snapshot.
func finalizeVideoTaskBilling(task model.VideoTask) model.VideoTask {
	if task.RecoveryOnly {
		return task
	}
	outcome := firstVideoTaskValue(task.ProviderStatus, task.Status)
	if task.BillingID == "" || (!IsCompletedVideoTaskStatus(outcome) && !IsFailedVideoTaskStatus(outcome)) {
		return task
	}
	billing, err := LoadModelBilling(task.BillingID)
	if err != nil {
		log.Printf("load video billing failed task=%s err=%v", task.ID, err)
		return task
	}
	if IsFailedVideoTaskStatus(outcome) {
		err = billing.Refund(firstVideoTaskValue(task.Error, "视频供应商明确报告任务失败"))
	} else {
		var usage model.BillingUsage
		if task.BillingUsageJSON != "" && !billingUsesRequest(billing.Charge) {
			if decodeErr := json.Unmarshal([]byte(task.BillingUsageJSON), &usage); decodeErr != nil {
				err = billing.Hold("视频用量记录无效，需要管理员核对")
				log.Printf("decode video billing usage failed task=%s err=%v", task.ID, decodeErr)
				return task
			}
		}
		err = billing.settleConfirmed(usage)
	}
	if err != nil {
		log.Printf("finalize video billing pending task=%s billing=%s err=%v", task.ID, task.BillingID, err)
	}
	task.Credits = billing.Credits()
	if err := repository.UpdateVideoTaskBillingCredits(task.ID, task.Credits); err != nil {
		log.Printf("save video billing credits failed task=%s err=%v", task.ID, err)
	}
	return task
}

func NormalizeVideoTaskStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "complete", "done", "succeeded", "success":
		return "completed"
	case "failed", "failure", "fail", "error", "cancelled", "canceled", "expired":
		return "failed"
	case "running", "processing", "in_progress", "in-progress":
		return "processing"
	case "queued", "queue", "pending", "":
		return "queued"
	default:
		return strings.ToLower(strings.TrimSpace(status))
	}
}

func IsCompletedVideoTaskStatus(status string) bool {
	return NormalizeVideoTaskStatus(status) == "completed"
}

func IsFailedVideoTaskStatus(status string) bool {
	return NormalizeVideoTaskStatus(status) == "failed"
}

func ShouldLogVideoPoll(status string, httpStatus int) bool {
	if httpStatus < 200 || httpStatus >= 400 {
		return true
	}
	return IsCompletedVideoTaskStatus(status) || IsFailedVideoTaskStatus(status)
}

func normalizeStoredVideoTaskFailure(task model.VideoTask) model.VideoTask {
	if task.Status == "submission_unknown" {
		return task
	}
	if IsFailedVideoTaskStatus(task.Status) || strings.TrimSpace(task.Error) != "" || strings.TrimSpace(task.LastResponse) == "" {
		return task
	}
	var payload any
	if json.Unmarshal([]byte(task.LastResponse), &payload) != nil || !IsFailedVideoTaskStatus(upstreamVideoStatus(payload)) {
		return task
	}
	task.Status = "failed"
	task.ProviderStatus = "failed"
	task.Error = firstNonEmptyString(upstreamVideoErrorMessage(payload), "上游视频任务失败")
	return task
}
func normalizedVideoTaskOutcome(status, errorMessage, videoURL string) string {
	status = NormalizeVideoTaskStatus(status)
	if IsFailedVideoTaskStatus(status) || strings.TrimSpace(errorMessage) != "" {
		return "failed"
	}
	if IsCompletedVideoTaskStatus(status) {
		return "completed"
	}
	isContentURL := strings.Contains(videoURL, "/videos/") && strings.Contains(videoURL, "/content")
	if strings.TrimSpace(videoURL) != "" && !isContentURL {
		return "completed"
	}
	return status
}

func videoTaskErrorCode(detail, message string) string {
	combined := detail + "\n" + message
	if strings.Contains(combined, "FaceDetectionSuspect") {
		return "FaceDetectionSuspect"
	}
	if strings.Contains(combined, "DataInspectionFailed") || strings.Contains(strings.ToLower(combined), "green net check") {
		return "DataInspectionFailed"
	}
	var payload map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(detail)), &payload) == nil {
		if code := videoTaskErrorCodeFromPayload(payload); code != "" {
			return code
		}
	}
	if json.Unmarshal([]byte(strings.TrimSpace(message)), &payload) == nil {
		if code := videoTaskErrorCodeFromPayload(payload); code != "" {
			return code
		}
	}
	return ""
}

func videoTaskErrorCodeFromPayload(payload map[string]any) string {
	if errObj, ok := payload["error"].(map[string]any); ok {
		if code, _ := errObj["code"].(string); strings.TrimSpace(code) != "" {
			return strings.TrimSpace(code)
		}
	}
	if code, _ := payload["code"].(string); strings.TrimSpace(code) != "" {
		return strings.TrimSpace(code)
	}
	return ""
}

func videoTaskUserMessage(code, message, detail string) string {
	if code == "FaceDetectionSuspect" {
		return "疑似包含真人面部，模型风控生成失败"
	}
	hint := videoTaskErrorHint(code, message+"\n"+detail)
	if strings.TrimSpace(code) != "" {
		return strings.TrimSpace(code) + "：" + hint
	}
	return hint
}

func videoTaskErrorHint(code, combined string) string {
	normalized := strings.ToLower(strings.TrimSpace(code))
	text := strings.ToLower(combined)
	switch {
	case strings.Contains(text, "fps") || strings.Contains(text, "frame rate") || strings.Contains(text, "framerate"):
		return "参考视频帧率不受支持，请调整帧率后重新上传"
	case strings.Contains(text, "aspect ratio") || strings.Contains(text, "aspect_ratio"):
		return "参考素材宽高比不受支持，请调整比例后重新上传"
	case strings.Contains(text, "resolution") || strings.Contains(text, "dimensions") ||
		strings.Contains(text, "width") || strings.Contains(text, "height") || strings.Contains(text, "pixel"):
		return "视频尺寸或分辨率不受支持，请调整后重试"
	case strings.Contains(text, "format") || strings.Contains(text, "codec") || strings.Contains(text, "mime") ||
		strings.Contains(text, "file type") || strings.Contains(text, "transparent") || strings.Contains(text, "alpha channel"):
		return "参考素材格式或编码不受支持，请转换格式后重新上传"
	case strings.Contains(text, "duration") || strings.Contains(text, "seconds"):
		return videoDurationLimitHint(combined)
	case normalized == "datainspectionfailed" || strings.Contains(text, "green net") || strings.Contains(text, "inappropriate content") || strings.Contains(text, "sensitive") || strings.Contains(text, "content_filter") || strings.Contains(text, "responsible"):
		return "内容审核未通过，请修改提示词后重试"
	case strings.Contains(normalized, "invalidparameter") || strings.Contains(normalized, "invalid_request") || strings.Contains(text, "invalid parameter") || strings.Contains(text, "invalid_request"):
		if strings.Contains(text, "duration") || strings.Contains(normalized, "duration") || strings.Contains(text, "seconds") {
			return "视频时长不受支持，请修改时长后重试"
		}
		if strings.Contains(text, "resolution") || strings.Contains(text, "size") || strings.Contains(normalized, "size") {
			return "视频尺寸或分辨率不受支持，请修改后重试"
		}
		if strings.Contains(text, "url") || strings.Contains(text, "download") || strings.Contains(text, "image") {
			return "参考图或参考地址无效，请更换参考后重试"
		}
		return "请求参数无效，请检查提示词、时长、尺寸或参考后重试"
	case normalized == "insufficientbalance" || normalized == "arrearage" || strings.Contains(text, "balance") || strings.Contains(text, "quota") || strings.Contains(text, "额度"):
		return "账户余额或额度不足"
	case normalized == "throttling" || strings.Contains(normalized, "ratelimit") || strings.Contains(text, "too many requests") || strings.Contains(text, "rate limit") || strings.Contains(text, "throttl"):
		return "请求过于频繁，请稍后重试"
	case normalized == "authenticationerror" || normalized == "invalidapikey" || strings.Contains(text, "unauthorized") || strings.Contains(text, "invalid api key"):
		return "鉴权失败，请检查模型 Token"
	case normalized == "modelnotfound" || strings.Contains(text, "model not found") || strings.Contains(text, "does not exist"):
		return "当前模型不可用，请更换模型"
	case normalized == "tasknotexist" || strings.Contains(text, "task not found") || strings.Contains(text, "task not exist"):
		return "视频任务不存在或已过期"
	case strings.Contains(text, "timeout") || strings.Contains(text, "timed out"):
		return "生成超时，请稍后重试"
	case normalized == "serviceunavailable" || strings.Contains(text, "service unavailable") || strings.Contains(text, "overloaded"):
		return "上游服务暂不可用，请稍后重试"
	case normalized == "internalerror" || strings.Contains(text, "internal error") || strings.Contains(text, "internal_error"):
		return "上游服务内部错误，请稍后重试"
	}
	if message := firstReadableVideoError(combined); message != "" {
		return message
	}
	return "视频生成失败，请稍后重试"
}

func firstReadableVideoError(combined string) string {
	for _, line := range strings.Split(combined, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || looksLikeVideoErrorJSON(line) {
			continue
		}
		if hasCJK(line) {
			return line
		}
	}
	return ""
}

func looksLikeVideoErrorJSON(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[")
}

func hasCJK(value string) bool {
	for _, r := range value {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func videoTaskTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func firstVideoTaskValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func normalizeVideoTaskSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "canvas":
		return "canvas"
	case "video-workbench", "":
		return "video-workbench"
	default:
		return "video-workbench"
	}
}

func clampProgress(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

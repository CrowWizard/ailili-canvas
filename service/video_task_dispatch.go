package service

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

func EnqueueVideoTask(input CanvasMediaRequest, source, sourceID, clientID string) (model.VideoTask, error) {
	aiModel, err := ValidatePlatformModel(input.User, input.Model)
	if err != nil {
		return model.VideoTask{}, err
	}
	if aiModel.ModelType != model.AIModelTypeVideo {
		return model.VideoTask{}, errors.New("请选择视频模型")
	}
	if len(input.Body) == 0 || len(input.Body) > 80<<20 {
		return model.VideoTask{}, errors.New("视频请求大小无效")
	}
	snapshot, err := prepareVideoCapability(input, aiModel)
	if err != nil {
		return model.VideoTask{}, err
	}
	at := now()
	task, err := repository.EnqueueVideoTask(model.VideoTask{
		ID: firstVideoTaskValue(clientID, "client_video_task_"+uuid.NewString()), UserID: input.User.ID,
		UserDisplayName: firstVideoTaskValue(input.User.DisplayName, input.User.Username), Model: input.Model,
		ChannelID: input.Channel.ID, ChannelName: input.Channel.Name, UpstreamModel: input.Channel.UpstreamModel(input.Model),
		Source: normalizeVideoTaskSource(source), SourceID: strings.TrimSpace(sourceID),
		Status: "queued", ProviderStatus: "queued", CreatedAt: at, UpdatedAt: at,
		RequestPayload: input.Body, RequestContentType: input.ContentType, VideoCapabilityJSON: snapshot,
		InputObjectIDs: collectVideoTaskInputIDs(input.Body, input.ContentType),
		RequestBody:    SummarizeAIMediaRequest(input.Body, input.ContentType),
	})
	if err == nil {
		WakeVideoTaskPoller()
	}
	return task, err
}

// 查询和派发始终使用任务记录中的渠道，不能重新按权重选择其他供应商。
func VideoTaskChannel(task model.VideoTask) (model.ModelChannel, error) {
	if task.UserChannelID != "" {
		return SelectUserLocalModelChannelForModel(task.UserID, task.Model, task.UserChannelID)
	}
	if task.ChannelID == "" || strings.HasPrefix(task.ChannelID, "agent-byok:") {
		return model.ModelChannel{}, errors.New("原视频渠道不可用，请核对原任务，勿重复提交")
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return model.ModelChannel{}, err
	}
	for _, channel := range normalizePrivateSetting(settings.Private).Channels {
		if channel.ID == task.ChannelID && channel.Enabled && channel.BaseURL != "" && channel.APIKey != "" {
			if task.UpstreamModel != "" {
				channel.Models = []string{task.UpstreamModel}
				channel.ModelAliases = map[string]string{task.UpstreamModel: task.Model}
			}
			return channel, nil
		}
	}
	return model.ModelChannel{}, errors.New("原视频渠道不可用，请核对原任务，勿重复提交")
}

func dispatchQueuedVideoTask(task model.VideoTask) {
	at := videoTaskTime(time.Now())
	claimed, err := repository.ClaimVideoTaskDispatch(task, at)
	if err != nil || !claimed {
		return
	}
	task.Status, task.ProviderStatus, task.DispatchStartedAt, task.StartedAt = "dispatching", "dispatching", at, at
	user, found, err := repository.GetUserByID(task.UserID)
	if err != nil || !found {
		finishVideoTaskDispatch(task, nil, nil, errors.New("视频任务用户不可用"), false)
		return
	}
	channel, err := VideoTaskChannel(task)
	if err != nil {
		finishVideoTaskDispatch(task, nil, nil, err, false)
		return
	}
	ctx, cancel := context.WithTimeout(WithUser(context.Background(), model.PublicUser(user)), 15*time.Minute)
	defer cancel()
	dispatched := false
	request := CanvasMediaRequest{User: model.PublicUser(user), Channel: channel, Model: task.Model,
		Endpoint: "/videos", Body: task.RequestPayload, ContentType: task.RequestContentType,
		GenerationID: task.ID, DeferVideoBilling: true, VideoCapabilityJSON: task.VideoCapabilityJSON,
		BillingReady: func(id string) error {
			if err := repository.BindVideoTaskBilling(task, id, now()); err != nil {
				return err
			}
			task.BillingID, dispatched = id, true
			return nil
		}}
	payload, _, _, billing, err := ExecuteCanvasMediaRequest(ctx, request)
	finishVideoTaskDispatch(task, payload, billing, err, dispatched)
}

func videoTaskDispatchUpdate(task model.VideoTask, payload []byte, billing *ModelBilling,
	requestErr error, dispatched bool) (model.VideoTask, VideoTaskPollUpdate) {
	parsed := parseCanvasGraphVideoPayload(payload, firstVideoTaskValue(task.UpstreamModel, task.Model))
	task.UpstreamTaskID, task.UpstreamVideoID = parsed.UpstreamTaskID, parsed.UpstreamVideoID
	task.BillingID = firstVideoTaskValue(task.BillingID, billing.ID())
	update := VideoTaskPollUpdate{Status: parsed.Status, Progress: parsed.Progress, Seconds: parsed.Seconds,
		Size: parsed.Size, VideoURL: parsed.VideoURL, Error: parsed.Error, ErrorDetail: parsed.ErrorDetail,
		ResponseBody: string(payload)}
	usage, _ := ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json")
	update.BillingUsage = &usage
	if requestErr != nil {
		update.Status, update.ErrorDetail = "submission_unknown", "视频提交结果尚未确认，请核对原任务，勿重复生成"
		update.Error = ""
		update.VideoURL = ""
		if !dispatched || (billing != nil && billing.Charge.Status == model.BillingRefunded) {
			update.Status, update.Error = "failed", "视频请求未提交或已明确拒绝"
			update.ErrorDetail = requestErr.Error()
		}
	} else if task.UpstreamTaskID == "" && task.UpstreamVideoID == "" &&
		!IsCompletedVideoTaskStatus(update.Status) && !IsFailedVideoTaskStatus(update.Status) {
		update.Status = "submission_unknown"
	} else if update.Status == "queued" {
		update.Status = "submitted"
	}
	return task, update
}

func finishVideoTaskDispatch(task model.VideoTask, payload []byte, billing *ModelBilling, err error, dispatched bool) {
	task, update := videoTaskDispatchUpdate(task, payload, billing, err, dispatched)
	// 已发出但无响应、无上游任务 ID：标记失败，但保持 ProviderStatus 为待确认，不退款、不解冻。
	heldFailure := update.Status == "submission_unknown" && err != nil && task.UpstreamTaskID == "" && task.UpstreamVideoID == ""
	if heldFailure {
		at := now()
		task.Status, task.ProviderStatus, task.Error, task.ErrorDetail, task.CompletedAt, task.UpdatedAt = "failed", "submission_unknown", "上游请求超时或无响应，任务已标记失败；冻结的算力点保留，待管理员核对", err.Error(), at, at
	}
	// 先保存供应商标识与账单，后执行终态计费；保存失败时绝不重新提交。
	if _, saveErr := repository.SaveVideoTask(task); saveErr != nil {
		log.Printf("save video dispatch identity failed task=%s", task.ID)
		return
	}
	if heldFailure {
		return
	}
	if err := UpdateVideoTaskFromPoll(task, update); err != nil {
		log.Printf("save video dispatch outcome failed task=%s", task.ID)
	}
}

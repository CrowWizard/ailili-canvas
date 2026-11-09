package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type CanvasGraphVideoInput struct {
	NodeID    string          `json:"nodeId"`
	RequestID string          `json:"requestId"`
	Request   json.RawMessage `json:"request"`
}

func StartCurrentUserCanvasGraphVideo(ctx context.Context, projectID string, input CanvasGraphVideoInput) (
	model.CanvasGenerationAttempt, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := canvasGraphIDs([]string{input.NodeID}); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := canvasGraphIDs([]string{input.RequestID}); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := validateCanvasGraphVideoRequest(input.Request); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	var fields struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(input.Request, &fields); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	user, _ := UserFromContext(ctx)
	aiModel, err := ValidatePlatformModel(user, fields.Model)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if aiModel.ModelType != model.AIModelTypeVideo {
		return model.CanvasGenerationAttempt{}, errors.New("请选择视频模型")
	}
	channel, err := SelectModelChannel(aiModel.ModelID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	snapshot, err := prepareVideoCapability(CanvasMediaRequest{Channel: channel, Model: fields.Model,
		Body: input.Request, ContentType: "application/json"}, aiModel)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	body, _, err := NormalizeMediaReferenceRequest(ctx, input.Request, "application/json")
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	at := now()
	attempt, err := repository.CreateCanvasAttempt(model.CanvasGenerationAttempt{ID: input.RequestID,
		UserID: scope.UserID, ProjectID: scope.ProjectID, NodeID: input.NodeID, Kind: "video", Status: "queued",
		VideoCapabilityJSON: snapshot, ChannelID: channel.ID, UpstreamModel: channel.UpstreamModel(fields.Model), RequestJSON: string(body), InputObjectIDs: collectServerStorageObjectIDs(body), CreatedAt: at, UpdatedAt: at})
	if err != nil {
		return attempt, err
	}
	go processCanvasGraphVideo(context.Background(), attempt.ID)
	return attempt, nil
}

func runCanvasGraphVideo(user model.AuthUser, channel model.ModelChannel, modelName string,
	attempt model.CanvasGenerationAttempt, body []byte) {
	ctx, cancel := context.WithTimeout(WithUser(context.Background(), user), 15*time.Minute)
	defer cancel()
	runCanvasGraphVideoWithContext(ctx, user, channel, modelName, attempt, body)
}

func runCanvasGraphVideoWithContext(ctx context.Context, user model.AuthUser, channel model.ModelChannel,
	modelName string, attempt model.CanvasGenerationAttempt, body []byte) {
	ctx = withRequestedMediaDuration(ctx, body, "application/json")
	save := func(result repository.CanvasAttemptResult) error {
		saveCtx, done := context.WithTimeout(WithUser(context.Background(), user), 30*time.Second)
		defer done()
		return SaveCanvasGenerationResult(saveCtx, attempt.ProjectID, attempt.ID, result)
	}
	if attempt.StartedAt == "" && attempt.DispatchStartedAt == "" && attempt.BillingID == "" {
		if err := save(repository.CanvasAttemptResult{Status: "processing", StartedAt: now()}); err != nil {
			log.Printf("canvas video start save failed: attempt=%q", attempt.ID)
			return
		}
	}
	request := CanvasMediaRequest{User: user, Channel: channel, Model: modelName, Endpoint: "/videos",
		Body: body, ContentType: "application/json", GenerationID: attempt.ID,
		VideoCapabilityJSON: attempt.VideoCapabilityJSON,
		BillingReady: func(id string) error {
			allowed, err := repository.ClaimCanvasAttemptDispatch(repository.CanvasGraphScope{
				UserID: user.ID, ProjectID: attempt.ProjectID}, attempt.ID, id, now())
			if err != nil {
				return err
			}
			if !allowed {
				return errCanvasVideoCancelled
			}
			return nil
		}}
	ops := canvasGraphVideoOps{execute: ExecuteCanvasMediaRequest, save: save, finalize: finalizeCanvasGraphVideoBilling,
		poll: func(ctx context.Context, id string) ([]byte, error) {
			return pollCanvasGraphVideo(ctx, channel, modelName, id)
		},
		persist: func(ctx context.Context, parsed MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
			rawURL := parsed.VideoURL
			if rawURL == "" {
				var err error
				rawURL, err = canvasGraphVideoProviderURL(channel, modelName,
					MediaFirstNonEmpty(parsed.UpstreamVideoID, parsed.UpstreamTaskID), true)
				if err != nil {
					return nil, err
				}
			}
			data, err := downloadCanvasGraphVideo(ctx, channel, rawURL)
			if err != nil {
				return nil, err
			}
			return persistCanvasGraphVideo(ctx, data, UploadStorageObject)
		}, wait: waitCanvasGraphVideoPoll}
	var result repository.CanvasAttemptResult
	var err error
	if canvasGraphVideoNeedsRecovery(attempt) {
		var billing *ModelBilling
		if attempt.BillingID != "" {
			billing, err = LoadModelBilling(attempt.BillingID)
			if err != nil || billing.Charge.UserID != user.ID || billing.Charge.Model != modelName ||
				billing.Charge.Endpoint != "/videos" {
				return
			}
		}
		result, err = resumeCanvasGraphVideo(ctx, attempt, billing, ops)
	} else if canvasGraphVideoCanExecute(attempt) {
		result, err = executeCanvasGraphVideo(ctx, request, ops)
	} else {
		result = canvasGraphVideoUnconfirmed(repository.CanvasAttemptResult{Status: "processing"})
	}
	if err != nil {
		if !errors.Is(err, repository.ErrCanvasAttemptDispatched) {
			log.Printf("canvas video progress save failed: attempt=%q billing=%q", attempt.ID, result.BillingID)
		}
		return
	}
	if err := save(result); err != nil {
		log.Printf("canvas video result save failed: attempt=%q billing=%q", attempt.ID, result.BillingID)
	}
}

func finalizeCanvasGraphVideoBilling(billing *ModelBilling, status string, payload []byte) error {
	if IsFailedVideoTaskStatus(status) {
		return billing.Refund("视频供应商明确报告任务失败")
	}
	if !IsCompletedVideoTaskStatus(status) {
		return errors.New("视频供应商结果尚未确认")
	}
	return billing.SettleResponse(payload, "application/json")
}

func waitCanvasGraphVideoPoll(ctx context.Context) error {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

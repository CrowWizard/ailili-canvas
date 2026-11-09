package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

var errCanvasVideoCancelled = errors.New("视频请求在派发前已停止")

type canvasGraphVideoOps struct {
	execute  func(context.Context, CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error)
	poll     func(context.Context, string) ([]byte, error)
	save     func(repository.CanvasAttemptResult) error
	finalize func(*ModelBilling, string, []byte) error
	persist  func(context.Context, MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error)
	wait     func(context.Context) error
}

func executeCanvasGraphVideo(ctx context.Context, request CanvasMediaRequest, ops canvasGraphVideoOps) (
	repository.CanvasAttemptResult, error) {
	dispatched := false
	request.DeferVideoBilling = true
	claim := request.BillingReady
	request.BillingReady = func(id string) error {
		if claim != nil {
			if err := claim(id); err != nil {
				return err
			}
		}
		dispatched = true
		return nil
	}
	payload, _, _, billing, err := ops.execute(ctx, request)
	if err != nil {
		if errors.Is(err, repository.ErrCanvasAttemptDispatched) {
			return repository.CanvasAttemptResult{}, err
		}
		result := canvasGraphVideoRequestFailure(err, billing, dispatched)
		parsed := parseCanvasGraphVideoPayload(payload, request.Channel.UpstreamModel(request.Model))
		result.ProviderTaskID = MediaFirstNonEmpty(parsed.UpstreamTaskID, parsed.UpstreamVideoID)
		result.ProviderStatus, result.ProviderResponseJSON = parsed.Status, string(payload)
		return result, nil
	}
	result := repository.CanvasAttemptResult{Status: "processing", BillingID: billing.ID()}
	return continueCanvasGraphVideo(ctx, request.Channel.UpstreamModel(request.Model), payload, billing, result, ops)
}

func continueCanvasGraphVideo(ctx context.Context, modelName string, payload []byte, billing *ModelBilling,
	result repository.CanvasAttemptResult, ops canvasGraphVideoOps) (repository.CanvasAttemptResult, error) {
	var taskID, videoID string
	if result.ProviderTaskID != "" {
		if MediaIsAgnesVideoModel(modelName) {
			videoID = result.ProviderTaskID
		} else {
			taskID = result.ProviderTaskID
		}
	}
	var err error
	for {
		parsed := parseCanvasGraphVideoPayload(payload, modelName)
		if (taskID != "" && parsed.UpstreamTaskID != "" && taskID != parsed.UpstreamTaskID) ||
			(videoID != "" && parsed.UpstreamVideoID != "" && videoID != parsed.UpstreamVideoID) {
			return canvasGraphVideoUnconfirmed(result), nil
		}
		taskID = MediaFirstNonEmpty(taskID, parsed.UpstreamTaskID)
		videoID = MediaFirstNonEmpty(videoID, parsed.UpstreamVideoID)
		parsed.UpstreamTaskID, parsed.UpstreamVideoID = taskID, videoID
		if result.ProviderTaskID == "" {
			result.ProviderTaskID = MediaFirstNonEmpty(taskID, videoID)
			if MediaIsAgnesVideoModel(modelName) {
				result.ProviderTaskID = MediaFirstNonEmpty(videoID, taskID)
			}
		}
		result.ProviderStatus, result.ProviderResponseJSON = parsed.Status, string(payload)
		result.Progress = max(result.Progress, min(100, max(0, parsed.Progress)))
		if err := ops.save(result); err != nil {
			return result, err
		}
		if IsCompletedVideoTaskStatus(parsed.Status) || IsFailedVideoTaskStatus(parsed.Status) {
			if err := ops.finalize(billing, parsed.Status, payload); err != nil {
				return canvasGraphVideoUnconfirmed(result), nil
			}
			return finishCanvasGraphVideo(ctx, result, parsed, ops.persist), nil
		}
		if result.ProviderTaskID == "" {
			return canvasGraphVideoUnconfirmed(result), nil
		}
		payload, err = nextCanvasGraphVideoPayload(ctx, result.ProviderTaskID, ops)
		if err != nil {
			return canvasGraphVideoUnconfirmed(result), nil
		}
	}
}

func canvasGraphVideoRequestFailure(err error, billing *ModelBilling, dispatched bool) repository.CanvasAttemptResult {
	result := repository.CanvasAttemptResult{Status: "failed", BillingID: billing.ID(),
		ErrorCode: "VIDEO_REQUEST_REJECTED", ErrorMessage: "视频请求未完成，请核对原任务与账单"}
	if err != nil {
		result.ErrorMessage = MediaVideoErrorMessage(err.Error())
	}
	if errors.Is(err, errCanvasVideoCancelled) {
		result.Status, result.ErrorCode, result.ErrorMessage = "cancelled", "", ""
	} else if (billing != nil && billing.Charge.Status != model.BillingRefunded) || (dispatched && billing == nil) {
		result = canvasGraphVideoUnconfirmed(result)
	}
	return result
}

func nextCanvasGraphVideoPayload(ctx context.Context, id string, ops canvasGraphVideoOps) ([]byte, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := ops.wait(ctx); err != nil {
			return nil, err
		}
		if payload, err := ops.poll(ctx, id); err == nil {
			return payload, nil
		}
	}
}

func finishCanvasGraphVideo(ctx context.Context, result repository.CanvasAttemptResult,
	parsed MediaParsedVideoTaskPayload,
	persist func(context.Context, MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error)) repository.CanvasAttemptResult {
	if IsFailedVideoTaskStatus(parsed.Status) {
		result.Status, result.ErrorCode = "failed", "VIDEO_PROVIDER_FAILED"
		result.ErrorMessage = MediaFirstNonEmpty(MediaVideoErrorMessage(parsed.Error), "视频供应商已确认生成失败")
		return result
	}
	outputs, err := persist(ctx, parsed)
	if err != nil || len(outputs) == 0 {
		return canvasGraphVideoUnconfirmed(result)
	}
	result.Status, result.Progress, result.Outputs = "completed", 100, outputs
	return result
}

func parseCanvasGraphVideoPayload(payload []byte, modelName string) MediaParsedVideoTaskPayload {
	parsed := MediaParseVideoTaskPayload(payload, modelName)
	var value any
	if json.Unmarshal(payload, &value) != nil {
		return parsed
	}
	fields := mediaNormalizeVideoPayloadMap(value)
	status := MediaFirstNonEmpty(mediaReadStringPath(fields, "status"), mediaReadStringPath(fields, "state"),
		mediaReadStringPath(fields, "task_status"))
	if IsFailedVideoTaskStatus(status) || parsed.Error != "" {
		parsed.Status, parsed.VideoURL = "failed", ""
	}
	return parsed
}

func validateCanvasGraphVideoRequest(raw json.RawMessage) error {
	var fields struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(raw, &fields) != nil || strings.TrimSpace(fields.Model) == "" {
		return errors.New("缺少视频模型名称")
	}
	return validateCanvasAudioRequest(raw)
}

func canvasGraphVideoUnconfirmed(result repository.CanvasAttemptResult) repository.CanvasAttemptResult {
	result.Status, result.ErrorCode = "processing", "VIDEO_RESULT_UNCONFIRMED"
	result.ErrorMessage = "视频结果或账单尚未确认，请核对原任务，勿重复生成"
	result.Outputs = nil
	return result
}

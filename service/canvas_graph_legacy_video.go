package service

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

var ErrLegacyCanvasVideoNotDispatched = errors.New("画布视频未派发")

func prepareLegacyCanvasVideoDispatch(input CanvasMediaRequest, projectID, taskID, billingID string) (
	model.VideoTask, error) {
	if input.User.ID == "" || strings.TrimSpace(projectID) == "" || strings.TrimSpace(taskID) == "" ||
		strings.TrimSpace(billingID) == "" || strings.TrimSpace(input.Model) == "" {
		return model.VideoTask{}, errors.New("画布视频派发参数无效")
	}
	at := now()
	return model.VideoTask{ID: taskID, UserID: input.User.ID,
		UserDisplayName: firstNonEmpty(input.User.DisplayName, input.User.Username),
		Model:           input.Model, ChannelID: input.Channel.ID, ChannelName: input.Channel.Name, UpstreamModel: input.Channel.UpstreamModel(input.Model),
		Source: "canvas", SourceID: projectID, Status: "processing", BillingID: billingID,
		CreatedAt: at, UpdatedAt: at, StartedAt: at}, nil
}

func ExecuteVideoTaskRequest(ctx context.Context, input CanvasMediaRequest, source, projectID, taskID string) (
	[]byte, int, string, *ModelBilling, error) {
	if normalizeVideoTaskSource(source) == "canvas" {
		return ExecuteLegacyCanvasVideoRequest(ctx, input, projectID, taskID)
	}
	return ExecuteCanvasMediaRequest(ctx, input)
}

// 派发前插入任务与校验模式，失败保留已受理记录，不让未知收费结果变成可重发占位。
func ExecuteLegacyCanvasVideoRequest(ctx context.Context, input CanvasMediaRequest, projectID, taskID string) (
	[]byte, int, string, *ModelBilling, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(taskID) == "" || input.User.ID == "" {
		return nil, 0, "", nil, errors.New("画布视频派发参数无效")
	}
	var claimed model.VideoTask
	input.BillingReady = func(id string) error {
		task, err := prepareLegacyCanvasVideoDispatch(input, projectID, taskID, id)
		if err != nil {
			return errors.Join(ErrLegacyCanvasVideoNotDispatched, err)
		}
		if err := repository.ClaimLegacyCanvasVideoDispatch(task); err != nil {
			return errors.Join(ErrLegacyCanvasVideoNotDispatched, err)
		}
		claimed = task
		return nil
	}
	payload, status, contentType, billing, err := ExecuteCanvasMediaRequest(ctx, input)
	if err != nil && claimed.ID != "" {
		claimed.UpdatedAt = now()
		claimed.ErrorDetail = "视频请求结果尚未确认，请查询原任务，勿重复生成"
		if billing == nil || billing.Charge.Status == model.BillingRefunded {
			claimed.Status, claimed.CompletedAt = "failed", claimed.UpdatedAt
			claimed.Error = "视频请求未提交或已明确拒绝"
		}
		if _, saveErr := repository.SaveVideoTask(claimed); saveErr != nil {
			log.Printf("canvas video dispatch outcome save failed: task=%q billing=%q", claimed.ID, claimed.BillingID)
		}
	}
	return payload, status, contentType, billing, err
}

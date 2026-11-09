package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

// 有界并发扫描，任务执行权由数据库连接锁跨进程互斥。
func StartCanvasGraphVideoRecovery(ctx context.Context) {
	go func() {
		timer := time.NewTicker(30 * time.Second)
		defer timer.Stop()
		for {
			recoverCanvasGraphVideoBatch(ctx)
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
	}()
}

func recoverCanvasGraphVideoBatch(ctx context.Context) {
	after := ""
	for ctx.Err() == nil {
		attempts, err := repository.ListRecoverableCanvasVideos(after, 16)
		if err != nil {
			log.Printf("canvas video recovery scan failed")
			return
		}
		if len(attempts) == 0 {
			return
		}
		var workers sync.WaitGroup
		for _, attempt := range attempts {
			workers.Add(1)
			go func(id string) { defer workers.Done(); processCanvasGraphVideo(ctx, id) }(attempt.ID)
		}
		workers.Wait()
		after = attempts[len(attempts)-1].ID
	}
}

func processCanvasGraphVideo(parent context.Context, id string) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	_, err := repository.WithCanvasAttemptWorker(ctx, id, func() error {
		attempt, err := repository.GetCanvasAttemptForWorker(id)
		if err != nil {
			return err
		}
		if attempt.Kind != "video" || (attempt.Status != "queued" && attempt.Status != "processing") {
			return nil
		}
		user, found, err := repository.GetUserByID(attempt.UserID)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("视频任务用户不可用")
		}
		var request struct {
			Model string `json:"model"`
		}
		if json.Unmarshal([]byte(attempt.RequestJSON), &request) != nil || request.Model == "" {
			return errors.New("视频请求快照无效")
		}
		// 缺少原渠道时不按权重重新选择，避免向其他供应商查询或重发。
		if attempt.ChannelID == "" {
			return errors.New("原视频渠道未记录")
		}
		channel, err := VideoTaskChannel(model.VideoTask{Model: request.Model, ChannelID: attempt.ChannelID, UpstreamModel: attempt.UpstreamModel})
		if err != nil {
			return err
		}
		runCanvasGraphVideoWithContext(WithUser(ctx, model.PublicUser(user)), model.PublicUser(user), channel,
			request.Model, attempt, []byte(attempt.RequestJSON))
		return nil
	})
	if err != nil {
		log.Printf("canvas video recovery deferred: attempt=%q", id)
	}
}

// 重启恢复只消费已记录的响应或查询原任务，不能重放生成请求。
func resumeCanvasGraphVideo(ctx context.Context, attempt model.CanvasGenerationAttempt, billing *ModelBilling,
	ops canvasGraphVideoOps) (repository.CanvasAttemptResult, error) {
	result := repository.CanvasAttemptResult{Status: "processing", BillingID: attempt.BillingID,
		ProviderTaskID: attempt.ProviderTaskID, ProviderStatus: attempt.ProviderStatus,
		ProviderResponseJSON: attempt.ProviderResponseJSON, Progress: attempt.Progress}
	var request struct {
		Model string `json:"model"`
	}
	if json.Unmarshal([]byte(attempt.RequestJSON), &request) != nil || request.Model == "" {
		return canvasGraphVideoUnconfirmed(result), nil
	}
	if attempt.UpstreamModel != "" {
		request.Model = attempt.UpstreamModel
	}
	payload := []byte(attempt.ProviderResponseJSON)
	parsed := parseCanvasGraphVideoPayload(payload, request.Model)
	providerID := attempt.ProviderTaskID
	if providerID == "" {
		providerID = MediaFirstNonEmpty(parsed.UpstreamTaskID, parsed.UpstreamVideoID)
		if MediaIsAgnesVideoModel(request.Model) {
			providerID = MediaFirstNonEmpty(parsed.UpstreamVideoID, parsed.UpstreamTaskID)
		}
	}
	result.ProviderTaskID = providerID
	if providerID == "" {
		return canvasGraphVideoUnconfirmed(result), nil
	}
	if !IsCompletedVideoTaskStatus(parsed.Status) && !IsFailedVideoTaskStatus(parsed.Status) {
		var err error
		payload, err = ops.poll(ctx, providerID)
		if err != nil {
			return canvasGraphVideoUnconfirmed(result), nil
		}
	}
	if billing == nil {
		return canvasGraphVideoUnconfirmed(result), nil
	}
	return continueCanvasGraphVideo(ctx, request.Model, payload, billing, result, ops)
}

func canvasGraphVideoNeedsRecovery(attempt model.CanvasGenerationAttempt) bool {
	return attempt.DispatchStartedAt != "" || attempt.BillingID != "" || attempt.ProviderTaskID != "" || attempt.ProviderResponseJSON != ""
}

func canvasGraphVideoCanExecute(attempt model.CanvasGenerationAttempt) bool {
	return attempt.Status == "queued" && !canvasGraphVideoNeedsRecovery(attempt)
}

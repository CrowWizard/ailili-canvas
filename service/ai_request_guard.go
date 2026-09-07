package service

import (
	"context"
	"errors"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
)

const userAIRequestLimitPerMinute = 20

var aiConcurrencyLimits = map[model.AIModelType]chan struct{}{
	model.AIModelTypeText:  make(chan struct{}, 10),
	model.AIModelTypeImage: make(chan struct{}, 5),
	model.AIModelTypeVideo: make(chan struct{}, 2),
	model.AIModelTypeAudio: make(chan struct{}, 5),
}

// AcquireSharedAIRequest protects shared platform channels with Redis-backed per-user request limits and per-instance concurrency limits.
func AcquireSharedAIRequest(userID string, modelType model.AIModelType) (func(), error) {
	semaphore, ok := aiConcurrencyLimits[modelType]
	if !ok {
		return nil, errors.New("模型类型无效")
	}
	select {
	case semaphore <- struct{}{}:
		allowed, err := allowUserAIRequest(userID)
		if err != nil {
			<-semaphore
			return nil, err
		}
		if allowed {
			return func() { <-semaphore }, nil
		}
		<-semaphore
		return nil, errors.New("请求过于频繁，请稍后再试")
	default:
		return nil, errors.New("服务繁忙，请稍后再试")
	}
}

func allowUserAIRequest(userID string) (bool, error) {
	allowed, err := allowFixedWindow(
		context.Background(),
		redisKey("rate-limit", "ai", "user", userID),
		userAIRequestLimitPerMinute,
		time.Minute,
	)
	if err != nil {
		return false, errors.New("限流服务不可用，请稍后再试")
	}
	return allowed, nil
}

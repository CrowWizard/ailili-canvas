package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

type storageDurationContextKey struct{}
type storageDurationValue struct {
	Milliseconds int64
	Source       string
}

func durationMilliseconds(seconds float64) int64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds <= 0 || seconds > 86400 {
		return 0
	}
	return int64(math.Ceil(seconds * 1000))
}

// 请求秒数优先；智能时长、冲突值和未指定值不作为缓存。
func requestedMediaDuration(body []byte, contentType string) int64 {
	fields, err := videoRequestFields(body, contentType)
	if err != nil {
		return 0
	}
	seconds := 0.0
	valid := true
	var visit func(map[string]any)
	visit = func(values map[string]any) {
		for key, value := range values {
			switch key {
			case "seconds", "duration":
				if values, ok := value.([]any); ok && len(values) == 1 {
					value = values[0]
				}
				parsed, err := strconv.ParseFloat(fmt.Sprint(value), 64)
				if err != nil || durationMilliseconds(parsed) == 0 || seconds > 0 && parsed != seconds {
					valid = false
				}
				seconds = parsed
			case "parameters", "metadata", "input", "body", "fields":
				if raw, ok := value.(string); ok {
					var nested map[string]any
					if json.Unmarshal([]byte(raw), &nested) == nil {
						value = nested
					}
				}
				if nested, ok := value.(map[string]any); ok {
					visit(nested)
				}
			}
		}
	}
	visit(fields)
	if !valid {
		return 0
	}
	return durationMilliseconds(seconds)
}

func withRequestedMediaDuration(ctx context.Context, body []byte, contentType string) context.Context {
	if duration := requestedMediaDuration(body, contentType); duration > 0 {
		return context.WithValue(ctx, storageDurationContextKey{}, storageDurationValue{duration, "request"})
	}
	return ctx
}

func withGeneratedMediaDuration(ctx context.Context, duration int64) context.Context {
	if value, ok := ctx.Value(storageDurationContextKey{}).(storageDurationValue); ok && value.Milliseconds > 0 {
		return ctx
	}
	if duration <= 0 || duration > 86_400_000 {
		return ctx
	}
	return context.WithValue(ctx, storageDurationContextKey{}, storageDurationValue{duration, "generated"})
}

func applyStorageDuration(ctx context.Context, object *model.StorageObject) {
	if !strings.HasPrefix(object.MimeType, "audio/") && !strings.HasPrefix(object.MimeType, "video/") {
		return
	}
	if value, ok := ctx.Value(storageDurationContextKey{}).(storageDurationValue); ok && value.Milliseconds > 0 {
		object.DurationMs, object.DurationSource = value.Milliseconds, value.Source
	}
}

func generationDuration(values []repository.StorageGenerationDuration) storageDurationValue {
	for _, value := range values {
		for _, request := range []struct {
			body []byte
			kind string
		}{
			{value.RequestPayload, value.ContentType}, {[]byte(value.RequestJSON), "application/json"},
			{[]byte(value.RequestBody), "application/json"},
		} {
			if duration := requestedMediaDuration(request.body, request.kind); duration > 0 {
				return storageDurationValue{duration, "request"}
			}
		}
	}
	for _, value := range values {
		if value.DurationMs > 0 && value.DurationMs <= 86_400_000 {
			return storageDurationValue{value.DurationMs, "generated"}
		}
		seconds, _ := strconv.ParseFloat(value.Seconds, 64)
		if duration := durationMilliseconds(seconds); duration > 0 {
			return storageDurationValue{duration, "generated"}
		}
	}
	return storageDurationValue{}
}

// 先利用与文件关联的生成记录，只有确实缺少时长才下载探测。
func findStorageDuration(ctx context.Context, object model.StorageObject) (storageDurationValue, error) {
	if object.DurationMs > 0 {
		return storageDurationValue{object.DurationMs, object.DurationSource}, nil
	}
	values, err := repository.StorageGenerationDurations(ctx, object)
	if err != nil {
		return storageDurationValue{}, err
	}
	if value := generationDuration(values); value.Milliseconds > 0 {
		return value, nil
	}
	select {
	case videoMediaValidationSlots <- struct{}{}:
		defer func() { <-videoMediaValidationSlots }()
	case <-ctx.Done():
		return storageDurationValue{}, ctx.Err()
	}
	data, err := readVideoReference(ctx, videoReference{Value: "server:" + object.ID}, 100_000_000)
	if err != nil {
		return storageDurationValue{}, err
	}
	facts, err := videoReferenceFacts(ctx, data)
	if err != nil || durationMilliseconds(facts.Seconds) == 0 {
		return storageDurationValue{}, errors.New("无法取得素材时长，请更换文件后重试")
	}
	return storageDurationValue{durationMilliseconds(facts.Seconds), "probe"}, nil
}

func runStorageDurationJob(ctx context.Context, job model.StorageDurationJob) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	object, err := repository.GetStorageObjectContext(ctx, job.ObjectID)
	if err == nil {
		if object.Direct || object.DeletedAt != "" || object.CreatedBy == "" {
			err = errors.New("素材不可读取")
		} else {
			ctx = WithUser(ctx, model.AuthUser{ID: object.CreatedBy})
		}
	}
	var value storageDurationValue
	if err == nil {
		value, err = findStorageDuration(ctx, object)
	}
	job.Status, job.LastError, job.AvailableAt = "ready", "", time.Now().UTC()
	if err != nil {
		job.Status, job.LastError = "failed", "duration_unavailable"
		if job.Attempts < 3 {
			job.Status = "pending"
			job.AvailableAt = job.AvailableAt.Add(time.Duration(1<<job.Attempts) * time.Second)
		}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		job.Status, job.LastError = "pending", ""
		job.Attempts = max(0, job.Attempts-1)
	}
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	if saveErr := repository.FinishStorageDuration(finishCtx, job, value.Milliseconds, value.Source); saveErr != nil {
		return saveErr
	}
	return err
}

func storedMediaDuration(ctx context.Context, object model.StorageObject) (float64, error) {
	if object.Direct {
		return 0, errors.New("直连素材不支持时长缓存")
	}
	if object.DurationMs > 0 {
		return float64(object.DurationMs) / 1000, nil
	}
	if err := repository.EnqueueStorageDuration(ctx, object); err != nil {
		return 0, err
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, found, err := repository.ClaimStorageDuration(ctx, object.ID, uuid.NewString())
		if err != nil {
			return 0, err
		}
		if found {
			if err := runStorageDurationJob(ctx, job); err != nil {
				return 0, err
			}
		}
		object, err = repository.GetStorageObjectContext(ctx, object.ID)
		if err != nil {
			return 0, err
		}
		if object.DurationMs > 0 {
			return float64(object.DurationMs) / 1000, nil
		}
		if failed, err := repository.StorageDurationFailed(ctx, object.ID); err != nil {
			return 0, err
		} else if failed {
			return 0, errors.New("无法取得素材时长，请更换文件后重试")
		}
		select {
		case <-ctx.Done():
			return 0, errors.New("素材时长暂未取得，请稍后重试")
		case <-ticker.C:
		}
	}
}

func StartStorageDurationWorkers(ctx context.Context) (func(), error) {
	if _, err := repository.DB(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for ctx.Err() == nil {
				job, found, err := repository.ClaimStorageDuration(ctx, "", uuid.NewString())
				if err == nil && found {
					if err := runStorageDurationJob(ctx, job); err != nil {
						log.Printf("storage duration job failed object_id=%s", job.ObjectID)
					}
					continue
				}
				if err != nil && ctx.Err() == nil {
					log.Printf("storage duration claim failed")
				}
				select {
				case <-ctx.Done():
				case <-ticker.C:
				}
			}
		}()
	}
	return func() { cancel(); workers.Wait() }, nil
}

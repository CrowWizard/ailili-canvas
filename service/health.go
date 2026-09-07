package service

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/tigerowo/infinite-canvas/repository"
)

const healthCheckTimeout = 3 * time.Second

func CheckReadiness(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()

	db, err := repository.DB()
	if err != nil {
		return fmt.Errorf("database unavailable: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("database handle unavailable: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("database unavailable: %w", err)
	}
	if redisClient == nil {
		return fmt.Errorf("redis unavailable")
	}
	if err := redisClient.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis unavailable: %w", err)
	}
	provider := serverStorageProvider()
	if !storageProviderConfigured(provider) {
		return fmt.Errorf("storage unavailable: server object storage is not configured")
	}
	request, err := newS3Request(http.MethodHead, provider, "", nil, 0)
	if err != nil {
		return fmt.Errorf("storage request unavailable: %w", err)
	}
	response, err := serverStorageHTTPClient.Do(request.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("storage unavailable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("storage unavailable: %s", response.Status)
	}
	return nil
}

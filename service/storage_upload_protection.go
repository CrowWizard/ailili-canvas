package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/CrowWizard/ailili-canvas/repository"
)

const storageUploadCleanupCron = "0 4 * * *"

var (
	storageUploadCleanupCronOnce sync.Once
	storageUploadCron            *cron.Cron
)

func allowStorageUpload(ctx context.Context, userID, operation string, limit int) error {
	allowed, err := allowFixedWindow(ctx, redisKey("rate-limit", "upload", operation, "user", userID), limit, time.Minute)
	if err != nil {
		return fmt.Errorf("检查上传频率失败: %w", err)
	}
	if !allowed {
		return errors.New("上传操作过于频繁，请稍后重试")
	}
	return nil
}

func StartStorageUploadCleanupScheduler() {
	storageUploadCleanupCronOnce.Do(func() {
		storageUploadCron = cron.New()
		if _, err := storageUploadCron.AddFunc(storageUploadCleanupCron, cleanupExpiredStorageUploads); err != nil {
			log.Printf("add storage upload cleanup cron failed err=%v", err)
			return
		}
		storageUploadCron.Start()
	})
	cleanupExpiredStorageUploads()
}

func cleanupExpiredStorageUploads() {
	uploads, err := repository.ListExpiredPendingStorageUploads(time.Now().UTC())
	if err != nil {
		log.Printf("list expired storage uploads failed err=%v", err)
		return
	}
	provider := serverStorageProvider()
	for _, upload := range uploads {
		if err := deleteStorageObjectData(provider, upload.ObjectKey); err != nil {
			log.Printf("cleanup storage upload object failed upload_id=%s err=%v", upload.ID, err)
			continue
		}
		if err := repository.DeletePendingStorageUpload(upload.ID); err != nil {
			log.Printf("delete expired storage upload record failed upload_id=%s err=%v", upload.ID, err)
		}
	}
}

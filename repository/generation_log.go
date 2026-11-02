package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func ListVideoGenerationLogs(ctx context.Context, userID string, limit int) ([]model.VideoGenerationLog, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 500
	}
	var logs []model.VideoGenerationLog
	err = db.Where("user_id = ? AND deleted_at = ?", userID, "").Order("created_at DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

func GetVideoGenerationLog(ctx context.Context, userID, id string) (model.VideoGenerationLog, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.VideoGenerationLog{}, err
	}
	var log model.VideoGenerationLog
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&log).Error
	return log, err
}

func HasAnyVideoGenerationLog(ctx context.Context, userID string) (bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = db.Model(&model.VideoGenerationLog{}).Where("user_id = ?", userID).Count(&count).Error
	return count > 0, err
}

func UpsertVideoGenerationLogs(ctx context.Context, userID string, logs []model.VideoGenerationLog) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	for i := range logs {
		log := &logs[i]
		log.UserID = userID
		if strings.TrimSpace(log.ID) == "" {
			continue
		}
		deleted, err := isDeletedVideoGenerationLog(ctx, userID, *log)
		if err != nil {
			return err
		}
		if deleted {
			return BusinessRevisionConflict(ctx, true)
		}
		var existing model.VideoGenerationLog
		err = db.Where("user_id = ? AND id = ?", userID, log.ID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) && log.TaskID != "" {
			err = db.Where("user_id = ? AND deleted_at = ? AND task_id = ?", userID, "", log.TaskID).First(&existing).Error
		}
		if errors.Is(err, gorm.ErrRecordNotFound) && log.VideoID != "" {
			err = db.Where("user_id = ? AND deleted_at = ? AND video_id = ?", userID, "", log.VideoID).First(&existing).Error
		}
		log.DeletedAt = ""
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(log).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		log.ID = existing.ID
		if err := db.Model(&existing).Where("user_id = ?", userID).Select("*").Updates(log).Error; err != nil {
			return err
		}
	}
	return nil
}

func SoftDeleteVideoGenerationLogs(ctx context.Context, userID string, ids []string, deletedAt string) ([]string, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	keys := generationLogIdentityValues(ids...)
	if len(keys) == 0 {
		return nil, nil
	}
	query := db.Model(&model.VideoGenerationLog{}).
		Where("user_id = ? AND (id IN ? OR task_id IN ? OR video_id IN ?)", userID, keys, keys, keys)
	var canonicalIDs []string
	if err := query.Session(&gorm.Session{}).Pluck("id", &canonicalIDs).Error; err != nil {
		return nil, err
	}
	err = query.Updates(map[string]any{
		"deleted_at":   deletedAt,
		"updated_at":   deletedAt,
		"payload_json": "",
	}).Error
	return canonicalIDs, err
}

func ListImageGenerationLogs(ctx context.Context, userID string, limit int) ([]model.ImageGenerationLog, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 500
	}
	var logs []model.ImageGenerationLog
	err = db.Where("user_id = ? AND deleted_at = ?", userID, "").Order("created_at DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

func ImageGenerationLogsByTask(ctx context.Context, userID, taskID string) ([]model.ImageGenerationLog, error) {
	db, err := DBContext(ctx)
	if err != nil { return nil, err }
	var logs []model.ImageGenerationLog
	err = db.Where("user_id = ? AND task_id = ? AND deleted_at = ?", userID, taskID, "").Find(&logs).Error
	return logs, err
}

func VideoGenerationLogsByTask(ctx context.Context, userID, taskID string) ([]model.VideoGenerationLog, error) {
	db, err := DBContext(ctx)
	if err != nil { return nil, err }
	var logs []model.VideoGenerationLog
	err = db.Where("user_id = ? AND task_id = ? AND deleted_at = ?", userID, taskID, "").Find(&logs).Error
	return logs, err
}

func ImageTaskForHistory(ctx context.Context, userID, id string) (model.CanvasImageTask, error) {
	db, err := DBContext(ctx)
	if err != nil { return model.CanvasImageTask{}, err }
	var task model.CanvasImageTask
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&task).Error
	return task, err
}

func VideoTaskForHistory(ctx context.Context, userID, id string) (model.VideoTask, error) {
	db, err := DBContext(ctx)
	if err != nil { return model.VideoTask{}, err }
	var task model.VideoTask
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&task).Error
	return task, err
}

func HasAnyImageGenerationLog(ctx context.Context, userID string) (bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = db.Model(&model.ImageGenerationLog{}).Where("user_id = ?", userID).Count(&count).Error
	return count > 0, err
}

func UpsertImageGenerationLogs(ctx context.Context, userID string, logs []model.ImageGenerationLog) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	for i := range logs {
		log := &logs[i]
		log.UserID = userID
		if strings.TrimSpace(log.ID) == "" {
			continue
		}
		deleted, err := isDeletedImageGenerationLog(ctx, userID, *log)
		if err != nil {
			return err
		}
		if deleted {
			return BusinessRevisionConflict(ctx, true)
		}
		var existing model.ImageGenerationLog
		err = db.Where("user_id = ? AND id = ?", userID, log.ID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) && log.TaskID != "" {
			err = db.Where("user_id = ? AND deleted_at = ? AND task_id = ?", userID, "", log.TaskID).First(&existing).Error
		}
		if errors.Is(err, gorm.ErrRecordNotFound) && log.ImageID != "" {
			err = db.Where("user_id = ? AND deleted_at = ? AND image_id = ?", userID, "", log.ImageID).First(&existing).Error
		}
		log.DeletedAt = ""
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(log).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		log.ID = existing.ID
		if err := db.Model(&existing).Where("user_id = ?", userID).Select("*").Updates(log).Error; err != nil {
			return err
		}
	}
	return nil
}

func SoftDeleteImageGenerationLogs(ctx context.Context, userID string, ids []string, deletedAt string) ([]string, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	keys := generationLogIdentityValues(ids...)
	if len(keys) == 0 {
		return nil, nil
	}
	query := db.Model(&model.ImageGenerationLog{}).
		Where("user_id = ? AND (id IN ? OR task_id IN ? OR image_id IN ?)", userID, keys, keys, keys)
	var canonicalIDs []string
	if err := query.Session(&gorm.Session{}).Pluck("id", &canonicalIDs).Error; err != nil {
		return nil, err
	}
	err = query.Updates(map[string]any{
		"deleted_at":   deletedAt,
		"updated_at":   deletedAt,
		"payload_json": "",
	}).Error
	return canonicalIDs, err
}

func isDeletedVideoGenerationLog(ctx context.Context, userID string, log model.VideoGenerationLog) (bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return false, err
	}
	keys := generationLogIdentityValues(log.ID, log.TaskID, log.VideoID)
	if len(keys) == 0 {
		return false, nil
	}
	var count int64
	err = db.Model(&model.VideoGenerationLog{}).
		Where("user_id = ? AND deleted_at <> ? AND (id IN ? OR task_id IN ? OR video_id IN ?)", userID, "", keys, keys, keys).
		Count(&count).Error
	return count > 0, err
}

func isDeletedImageGenerationLog(ctx context.Context, userID string, log model.ImageGenerationLog) (bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return false, err
	}
	keys := generationLogIdentityValues(log.ID, log.TaskID, log.ImageID)
	if len(keys) == 0 {
		return false, nil
	}
	var count int64
	err = db.Model(&model.ImageGenerationLog{}).
		Where("user_id = ? AND deleted_at <> ? AND (id IN ? OR task_id IN ? OR image_id IN ?)", userID, "", keys, keys, keys).
		Count(&count).Error
	return count > 0, err
}

func generationLogIdentityValues(values ...string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			result = append(result, value)
			seen[value] = true
		}
	}
	return result
}


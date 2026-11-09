package repository

import (
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

// SaveStorageObject 保存存储对象记录。
func SaveStorageObject(object model.StorageObject, job *model.StorageThumbnailJob) (model.StorageObject, error) {
	db, err := DB()
	if err != nil {
		return model.StorageObject{}, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&object).Error; err != nil {
			return err
		}
		if err := enqueueStorageDuration(tx, object); err != nil {
			return err
		}
		return saveStorageThumbnailJob(tx, job)
	})
	return object, err
}

// GetStorageObject 根据 ID 获取存储对象。
func GetStorageObject(id string) (model.StorageObject, error) {
	db, err := DB()
	if err != nil {
		return model.StorageObject{}, err
	}
	var object model.StorageObject
	err = db.First(&object, "id = ?", id).Error
	return object, err
}

// DeleteStorageObjectRecord 删除存储对象记录（软删除）。
func DeleteStorageObjectRecord(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Delete(&model.StorageObject{}, "id = ?", id).Error
}

func NormalizeServerStorageObjectPublicURLs() error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.StorageObject{}).
		Where("provider_id = ? AND (public_url LIKE ? OR public_url LIKE ?)", "server-s3", "http://%", "https://%").
		Update("public_url", gorm.Expr("'/' || ltrim(object_key, '/')")).Error
}

func UpdateStorageObjectOrigin(userID, objectID, projectID, prompt, title, originJSON string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	updates := map[string]any{"source_project_id": strings.TrimSpace(projectID)}
	if strings.TrimSpace(prompt) != "" {
		updates["prompt"] = strings.TrimSpace(prompt)
	}
	if strings.TrimSpace(title) != "" {
		updates["source_title"] = strings.TrimSpace(title)
	}
	if strings.TrimSpace(originJSON) != "" {
		updates["origin_json"] = strings.TrimSpace(originJSON)
	}
	return db.Model(&model.StorageObject{}).Where("id = ? AND created_by = ?", strings.TrimSpace(objectID), strings.TrimSpace(userID)).Updates(updates).Error
}

func SavePendingStorageUpload(upload model.PendingStorageUpload) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Save(&upload).Error
}

func DeletePendingStorageUpload(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Delete(&model.PendingStorageUpload{}, "id = ?", id).Error
}

func CountPendingStorageUploads(userID string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var count int64
	err = db.Model(&model.PendingStorageUpload{}).Where("created_by = ?", userID).Count(&count).Error
	return count, err
}

func ListExpiredPendingStorageUploads(before time.Time) ([]model.PendingStorageUpload, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var uploads []model.PendingStorageUpload
	err = db.Where("expires_at < ?", before.UTC().Format(time.RFC3339Nano)).Find(&uploads).Error
	return uploads, err
}

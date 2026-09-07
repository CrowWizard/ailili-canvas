package repository

import (
	"time"

	"github.com/tigerowo/infinite-canvas/model"
)

// SaveStorageObject 保存存储对象记录。
func SaveStorageObject(object model.StorageObject) (model.StorageObject, error) {
	db, err := DB()
	if err != nil {
		return model.StorageObject{}, err
	}
	return object, db.Save(&object).Error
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

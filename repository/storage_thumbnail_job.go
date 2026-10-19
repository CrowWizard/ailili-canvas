package repository

import (
	"context"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func saveStorageThumbnailJob(tx *gorm.DB, job *model.StorageThumbnailJob) error {
	if job == nil {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(job).Error
}

// EnqueueStorageThumbnailJob also repairs evicted completed caches, but never steals a running lease.
func EnqueueStorageThumbnailJob(ctx context.Context, job model.StorageThumbnailJob, resetReady bool) (model.StorageThumbnailJob, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return job, err
	}
	conflict := clause.OnConflict{DoNothing: true}
	if resetReady {
		conflict = clause.OnConflict{
			Columns: []clause.Column{{Name: "object_id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"status": model.StorageThumbnailPending, "attempts": 0, "lease_id": "", "lease_until": time.Time{},
				"available_at": job.AvailableAt, "last_error": "", "updated_at": job.UpdatedAt,
			}),
			Where: clause.Where{Exprs: []clause.Expression{clause.Eq{Column: "storage_thumbnail_jobs.status", Value: model.StorageThumbnailReady}}},
		}
	}
	if err := db.Clauses(conflict).Create(&job).Error; err != nil {
		return job, err
	}
	var saved model.StorageThumbnailJob
	err = db.First(&saved, "object_id = ?", job.ObjectID).Error
	return saved, err
}

func StorageThumbnailStatuses(ids []string) (map[string]string, error) {
	result := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var jobs []struct{ ObjectID, Status string }
	if err := db.Model(&model.StorageThumbnailJob{}).Select("object_id", "status").Where("object_id IN ?", ids).Find(&jobs).Error; err != nil {
		return nil, err
	}
	for _, job := range jobs {
		result[job.ObjectID] = job.Status
	}
	return result, nil
}

func ClaimStorageThumbnailJob(ctx context.Context, leaseID string, now, leaseUntil time.Time) (model.StorageThumbnailJob, bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.StorageThumbnailJob{}, false, err
	}
	var job model.StorageThumbnailJob
	found := false
	err = db.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("(status = ? AND available_at <= ?) OR (status = ? AND lease_until <= ?)", model.StorageThumbnailPending, now, model.StorageThumbnailRunning, now).
			Order("available_at, object_id").Limit(1).Find(&job)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		job.Status, job.LeaseID, job.LeaseUntil = model.StorageThumbnailRunning, leaseID, leaseUntil
		job.Attempts++
		job.UpdatedAt = now
		if err := tx.Model(&model.StorageThumbnailJob{}).Where("object_id = ?", job.ObjectID).Updates(map[string]any{
			"status": job.Status, "lease_id": job.LeaseID, "lease_until": job.LeaseUntil, "attempts": job.Attempts, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		found = true
		return nil
	})
	return job, found, err
}

// FinishStorageThumbnailJob rejects completion from a worker whose lease was reclaimed.
func FinishStorageThumbnailJob(ctx context.Context, leaseID string, job model.StorageThumbnailJob) (bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return false, err
	}
	result := db.Model(&model.StorageThumbnailJob{}).
		Where("object_id = ? AND status = ? AND lease_id = ?", job.ObjectID, model.StorageThumbnailRunning, leaseID).
		Updates(map[string]any{
			"status": job.Status, "attempts": job.Attempts, "lease_id": "", "lease_until": time.Time{},
			"available_at": job.AvailableAt, "last_error": job.LastError, "updated_at": job.UpdatedAt,
		})
	return result.RowsAffected == 1, result.Error
}

func StorageThumbnailSource(ctx context.Context, id string) (model.StorageObject, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.StorageObject{}, err
	}
	var object model.StorageObject
	err = db.Select("id", "provider_id", "bucket", "object_key", "mime_type", "bytes", "sha256", "direct", "created_at").Where("id = ? AND (deleted_at = ? OR deleted_at IS NULL)", id, "").First(&object).Error
	return object, err
}

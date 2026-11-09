package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func enqueueStorageDuration(db *gorm.DB, object model.StorageObject) error {
	if object.Direct || object.DurationMs > 0 ||
		!strings.HasPrefix(object.MimeType, "audio/") && !strings.HasPrefix(object.MimeType, "video/") {
		return nil
	}
	at := time.Now().UTC()
	job := model.StorageDurationJob{ObjectID: object.ID, Status: "pending", AvailableAt: at, CreatedAt: at, UpdatedAt: at}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&job).Error
}

func EnqueueStorageDuration(ctx context.Context, object model.StorageObject) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return enqueueStorageDuration(db, object)
}

func GetStorageObjectContext(ctx context.Context, id string) (model.StorageObject, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.StorageObject{}, err
	}
	var object model.StorageObject
	err = db.First(&object, "id = ?", id).Error
	return object, err
}

func StorageDurationFailed(ctx context.Context, id string) (bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = db.Model(&model.StorageDurationJob{}).Where("object_id = ? AND status = ?", id, "failed").Count(&count).Error
	return count > 0, err
}

// ClaimStorageDuration 按素材认领，空 objectID 供后台扫描；前台与后台共享同一租约。
func ClaimStorageDuration(ctx context.Context, objectID, leaseID string) (model.StorageDurationJob, bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.StorageDurationJob{}, false, err
	}
	var job model.StorageDurationJob
	found := false
	at := time.Now().UTC()
	err = db.Transaction(func(tx *gorm.DB) error {
		query := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("(status = ? AND available_at <= ?) OR (status = ? AND lease_until <= ?)",
				"pending", at, "running", at)
		if objectID != "" {
			query = query.Where("object_id = ?", objectID)
		}
		result := query.Order("available_at, object_id").Limit(1).Find(&job)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		job.Status, job.LeaseID, job.LeaseUntil = "running", leaseID, at.Add(3*time.Minute)
		job.Attempts++
		found = true
		return tx.Model(&job).Updates(map[string]any{"status": job.Status, "lease_id": leaseID,
			"lease_until": job.LeaseUntil, "attempts": job.Attempts, "updated_at": at}).Error
	})
	return job, found, err
}

// SaveStorageDuration 只更新时长，探测及成品值不能覆盖优先的请求时长。
func SaveStorageDuration(ctx context.Context, object model.StorageObject, milliseconds int64, source string) error {
	if object.ID == "" || milliseconds <= 0 || milliseconds > 86_400_000 ||
		(source != "request" && source != "generated" && source != "probe") {
		return errors.New("素材时长无效")
	}
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return saveStorageDuration(db, object, milliseconds, source)
}

func saveStorageDuration(db *gorm.DB, object model.StorageObject, milliseconds int64, source string) error {
	if milliseconds <= 0 || milliseconds > 86_400_000 ||
		(source != "request" && source != "generated" && source != "probe") {
		return errors.New("素材时长无效")
	}
	query := db.Model(&model.StorageObject{}).Where("id = ? AND object_key = ? AND bytes = ? AND (deleted_at = '' OR deleted_at IS NULL)",
		object.ID, object.ObjectKey, object.Bytes)
	if source != "request" {
		query = query.Where("duration_ms IS NULL OR duration_ms <= 0")
	}
	return query.Updates(map[string]any{"duration_ms": milliseconds, "duration_source": source}).Error
}

func FinishStorageDuration(ctx context.Context, job model.StorageDurationJob, milliseconds int64, source string) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var current model.StorageDurationJob
		result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("object_id = ? AND status = ? AND lease_id = ?",
			job.ObjectID, "running", job.LeaseID).Limit(1).Find(&current)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		if milliseconds > 0 {
			var object model.StorageObject
			if err := tx.First(&object, "id = ?", job.ObjectID).Error; err != nil {
				return err
			}
			if err := saveStorageDuration(tx, object, milliseconds, source); err != nil {
				return err
			}
		}
		return tx.Model(&current).Updates(map[string]any{"status": job.Status, "lease_id": "",
			"lease_until": time.Time{}, "available_at": job.AvailableAt, "last_error": job.LastError,
			"attempts": job.Attempts, "updated_at": time.Now().UTC()}).Error
	})
}

// StorageGenerationDuration 只返回与目标成品关联的记录，不采用浏览器传来的来源信息。
type StorageGenerationDuration struct {
	RequestPayload []byte
	RequestJSON    string
	RequestBody    string
	ContentType    string
	Seconds        string
	DurationMs     int64
}

func StorageGenerationDurations(ctx context.Context, object model.StorageObject) ([]StorageGenerationDuration, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	key := "server:" + object.ID
	var videos []model.VideoTask
	if err := db.Where("user_id = ? AND storage_key = ? AND status = ?", object.CreatedBy, key, "completed").
		Limit(8).Find(&videos).Error; err != nil {
		return nil, err
	}
	values := make([]StorageGenerationDuration, 0, len(videos))
	for _, video := range videos {
		values = append(values, StorageGenerationDuration{RequestPayload: video.RequestPayload,
			RequestBody: video.RequestBody, ContentType: video.RequestContentType, Seconds: video.Seconds})
	}
	var outputs []StorageGenerationDuration
	if err := db.Table("canvas_generation_outputs AS o").Select("a.request_json, o.duration_ms").
		Joins("JOIN canvas_generation_attempts AS a ON a.id = o.attempt_id").
		Where("o.storage_object_id = ? AND a.user_id = ? AND a.status = ? AND a.kind IN ?",
			object.ID, object.CreatedBy, "completed", []string{"video", "audio"}).Limit(8).Scan(&outputs).Error; err != nil {
		return nil, err
	}
	values = append(values, outputs...)
	var audios []model.CanvasAudioTask
	if err := db.Where("user_id = ? AND storage_key = ? AND status = ?", object.CreatedBy, key, "completed").
		Limit(8).Find(&audios).Error; err != nil {
		return nil, err
	}
	for _, audio := range audios {
		values = append(values, StorageGenerationDuration{RequestBody: audio.RequestBody,
			ContentType: audio.ContentType, DurationMs: audio.DurationMs})
	}
	return values, nil
}

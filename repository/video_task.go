package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SaveVideoTask(task model.VideoTask) (model.VideoTask, error) {
	db, err := DB()
	if err != nil {
		return task, err
	}
	return saveVideoTask(db, task)
}

func saveVideoTask(db *gorm.DB, task model.VideoTask) (model.VideoTask, error) {
	if task.ID == "" || task.UserID == "" || (task.Source == "canvas" && task.SourceID == "") {
		return task, errors.New("视频任务归属不能为空")
	}
	if task.Status == "completed" || task.Status == "failed" {
		task.ProviderStatus = task.Status
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if task.Source == "canvas" {
			if err := lockCanvasProject(tx, task.UserID, task.SourceID); err != nil {
				return err
			}
		}
		var existing model.VideoTask
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, "id = ?", task.ID).Error
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			if task.Source == "canvas" {
				project, err := canvasProjectRoot(tx, CanvasGraphScope{task.UserID, task.SourceID})
				if err != nil {
					return err
				}
				if project.GraphVersion != 0 {
					return ErrCanvasGraphRequired
				}
			}
			return tx.Create(&task).Error
		}
		if findErr == nil {
			if existing.UserID != task.UserID {
				return errors.New("视频任务不属于当前用户")
			}
			if existing.Source != task.Source || existing.SourceID != task.SourceID {
				return errors.New("视频任务不能更换来源或所属项目")
			}
			if existing.BillingID != "" && task.BillingID != "" && existing.BillingID != task.BillingID {
				return errors.New("视频任务已绑定其他账单，请查询已有任务")
			}
			if task.BillingID == "" {
				task.BillingID = existing.BillingID
			}
			if task.BillingUsageJSON == "" {
				task.BillingUsageJSON = existing.BillingUsageJSON
			}
			if task.MediaExpiredAt == "" {
				task.MediaExpiredAt = existing.MediaExpiredAt
			}
			if existing.UpstreamTaskID != "" && task.UpstreamTaskID != "" && existing.UpstreamTaskID != task.UpstreamTaskID ||
				existing.UpstreamVideoID != "" && task.UpstreamVideoID != "" && existing.UpstreamVideoID != task.UpstreamVideoID {
				return errors.New("视频供应商任务标识不能变更")
			}
			// 执行快照和派发标记不可被后续进度或旧调用者覆盖。
			task.RequestPayload, task.RequestContentType = existing.RequestPayload, existing.RequestContentType
			task.InputObjectIDs, task.DispatchStartedAt = existing.InputObjectIDs, existing.DispatchStartedAt
			task.Model, task.ChannelID = existing.Model, existing.ChannelID
			task.UpstreamModel = existing.UpstreamModel
			task.VideoCapabilityJSON = existing.VideoCapabilityJSON
			task.ChannelName, task.UserChannelID = existing.ChannelName, existing.UserChannelID
			task.CreatedAt = existing.CreatedAt
			task.RecoveryOnly = existing.RecoveryOnly
			if task.UpstreamTaskID == "" {
				task.UpstreamTaskID = existing.UpstreamTaskID
			}
			if task.UpstreamVideoID == "" {
				task.UpstreamVideoID = existing.UpstreamVideoID
			}
			task.Credits = existing.Credits
			if existing.ProviderStatus == "completed" || existing.ProviderStatus == "failed" {
				task.ProviderStatus = existing.ProviderStatus
				if existing.ProviderStatus == "completed" && task.Status == "failed" {
					task.Status = existing.Status
					task.Error = existing.Error
				}
			}
			if existing.Status == "completed" || existing.Status == "failed" {
				task.Status = existing.Status
				task.Progress = existing.Progress
				task.CompletedAt = existing.CompletedAt
				task.Error = existing.Error
				task.ErrorDetail = existing.ErrorDetail
				if task.StorageKey == "" || task.VideoURL == "" {
					task.VideoURL = existing.VideoURL
					task.StorageKey = existing.StorageKey
				}
			}
		}
		return tx.Save(&task).Error
	})
	return task, err
}

func UpdateVideoTaskBillingCredits(id string, credits int) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.VideoTask{}).Where("id = ?", id).Update("credits", credits).Error
}

// 只标记仍没有本地副本的任务，已转存成功的任务不受影响。
func MarkVideoTaskMediaExpired(id, expiredAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.VideoTask{}).
		Where("id = ? AND (storage_key = '' OR storage_key IS NULL)", id).
		Update("media_expired_at", expiredAt).Error
}

func GetVideoTask(id string) (model.VideoTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.VideoTask{}, false, err
	}
	var task model.VideoTask
	err = db.First(&task, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.VideoTask{}, false, nil
	}
	if err != nil {
		return model.VideoTask{}, false, err
	}
	return task, true, nil
}

func GetUserVideoTask(userID string, id string) (model.VideoTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.VideoTask{}, false, err
	}
	var task model.VideoTask
	result := db.Where("user_id = ? AND (id = ? OR upstream_task_id = ? OR upstream_video_id = ?)", userID, id, id, id).Limit(1).Find(&task)
	if result.Error != nil {
		return model.VideoTask{}, false, result.Error
	}
	return task, result.RowsAffected > 0, nil
}

func ListUserVideoTasks(userID string, source string, limit int) ([]model.VideoTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	var tasks []model.VideoTask
	query := db.Where("user_id = ?", userID)
	if source != "" {
		if source == "video-workbench" {
			query = query.Where("(source = ? OR source = '' OR source IS NULL)", source)
		} else {
			query = query.Where("source = ?", source)
		}
	}
	err = query.
		Where("status IN ?", []string{"queued", "dispatching", "submission_unknown", "submitted", "in_progress", "processing", "running"}).
		Order("created_at DESC").
		Limit(limit).
		Find(&tasks).Error
	return tasks, err
}

func DeleteUserVideoTask(userID string, id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return deleteUserVideoTask(db, userID, id)
}

func deleteUserVideoTask(db *gorm.DB, userID string, id string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var tasks []model.VideoTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(
			"user_id = ? AND (id = ? OR upstream_task_id = ? OR upstream_video_id = ?)", userID, id, id, id).
			Find(&tasks).Error; err != nil {
			return err
		}
		if err := deleteCheckedVideoTask(tx, userID, id); err != nil {
			return err
		}
		for _, task := range tasks {
			if len(task.InputObjectIDs) == 0 {
				continue
			}
			if err := tx.Where("user_id = ? AND ref_type = ? AND ref_id = ?", userID,
				model.StorageRefVideoTask, task.ID).Delete(&model.StorageObjectRef{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func deleteCheckedVideoTask(db *gorm.DB, userID string, id string) error {
	var active int64
	if err := db.Model(&model.VideoTask{}).
		Where("user_id = ? AND (id = ? OR upstream_task_id = ? OR upstream_video_id = ?) AND request_payload IS NOT NULL AND status NOT IN ?", userID, id, id, id,
			[]string{"completed", "failed", "cancelled", "canceled"}).Count(&active).Error; err != nil {
		return err
	}
	if active > 0 {
		return errors.New("视频任务仍在生成或待确认，无法删除")
	}
	var pending int64
	if err := db.Model(&model.VideoTask{}).
		Where("user_id = ? AND (id = ? OR upstream_task_id = ? OR upstream_video_id = ?)", userID, id, id, id).
		Where("billing_id <> '' AND status NOT IN ?", []string{"completed", "failed", "cancelled", "canceled"}).
		Where("upstream_task_id <> '' OR upstream_video_id <> '' OR billing_id NOT IN (SELECT id FROM billing_charges WHERE status IN ?)", []model.BillingStatus{model.BillingSettled, model.BillingRefunded}).Count(&pending).Error; err != nil {
		return err
	}
	if pending > 0 {
		return errors.New("视频任务仍在生成中，完成后才能删除")
	}
	return db.Where("user_id = ? AND (id = ? OR upstream_task_id = ? OR upstream_video_id = ?)", userID, id, id, id).Delete(&model.VideoTask{}).Error
}

func ListDueVideoTasks(limit int) ([]model.VideoTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	var tasks []model.VideoTask
	err = db.Where("(status = 'queued' AND dispatch_started_at = '' AND request_payload IS NOT NULL) OR (status IN ? AND (upstream_task_id <> '' OR upstream_video_id <> '')) OR (status = ? AND (storage_key = '' OR storage_key IS NULL) AND (media_expired_at = '' OR media_expired_at IS NULL)) OR (status IN ? AND billing_id IN (SELECT id FROM billing_charges WHERE status IN ?))", []string{"queued", "submitted", "submission_unknown", "in_progress", "processing", "running"}, "completed", []string{"completed", "failed"}, []model.BillingStatus{model.BillingReserved, model.BillingAwaitingUsage}).
		Order("last_polled_at ASC, created_at ASC").
		Limit(limit).
		Find(&tasks).Error
	return tasks, err
}

func DeleteFinishedVideoTasksBefore(before string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.
		Where("request_payload IS NULL AND recovery_only = false").
		Where("completed_at <> ? AND completed_at < ?", "", before).
		Where("source <> ? OR source IS NULL", "video-workbench").
		Where("status IN ?", []string{"completed", "failed", "cancelled", "canceled"}).
		Where("status <> ? OR (storage_key <> '' AND storage_key IS NOT NULL)", "completed").
		Where("billing_id = '' OR billing_id IS NULL OR billing_id IN (SELECT id FROM billing_charges WHERE status IN ?)", []model.BillingStatus{model.BillingSettled, model.BillingRefunded}).
		Delete(&model.VideoTask{}).Error
}

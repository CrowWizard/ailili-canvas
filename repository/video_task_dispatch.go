package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func EnqueueVideoTask(task model.VideoTask) (model.VideoTask, error) {
	db, err := DB()
	if err != nil {
		return task, err
	}
	return enqueueVideoTask(db, task)
}

// 请求和素材引用先提交；相同 ID 的并发受理只读取原记录，不覆盖执行快照。
func enqueueVideoTask(db *gorm.DB, task model.VideoTask) (model.VideoTask, error) {
	if task.ID == "" || task.UserID == "" || task.Model == "" || task.ChannelID == "" ||
		len(task.RequestPayload) == 0 || task.RequestContentType == "" || task.Status != "queued" {
		return task, errors.New("视频任务参数无效")
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if task.Source == "canvas" {
			if err := lockCanvasProject(tx, task.UserID, task.SourceID); err != nil {
				return err
			}
			project, err := canvasProjectRoot(tx, CanvasGraphScope{task.UserID, task.SourceID})
			if err != nil {
				return err
			}
			if project.GraphVersion != 0 {
				return ErrCanvasGraphRequired
			}
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&task)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var existing model.VideoTask
			if err := tx.First(&existing, "id = ?", task.ID).Error; err != nil {
				return err
			}
			if existing.UserID != task.UserID || existing.Source != task.Source || existing.SourceID != task.SourceID {
				return errors.New("视频任务 ID 已被使用")
			}
			task = existing
			return nil
		}
		return addCanvasStorageRefs(tx, task.UserID, model.StorageRefVideoTask, task.ID, task.InputObjectIDs)
	})
	return task, err
}

func ClaimVideoTaskDispatch(task model.VideoTask, at string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	return claimVideoTaskDispatch(db, task, at)
}

// 持久化认领后不再自动重发，包括进程在计费或 HTTP 边界崩溃的情况。
func claimVideoTaskDispatch(db *gorm.DB, task model.VideoTask, at string) (bool, error) {
	if task.ID == "" || task.UserID == "" || at == "" {
		return false, errors.New("视频派发参数无效")
	}
	result := db.Model(&model.VideoTask{}).
		Where("id = ? AND user_id = ? AND status = 'queued' AND dispatch_started_at = '' AND request_payload IS NOT NULL AND billing_id = '' AND recovery_only = false", task.ID, task.UserID).
		Updates(map[string]any{"status": "dispatching", "provider_status": "dispatching",
			"dispatch_started_at": at, "started_at": at, "updated_at": at})
	return result.RowsAffected == 1, result.Error
}

func BindVideoTaskBilling(task model.VideoTask, billingID, at string) error {
	if task.ID == "" || task.UserID == "" || billingID == "" {
		return errors.New("视频账单绑定参数无效")
	}
	db, err := DB()
	if err != nil {
		return err
	}
	result := db.Model(&model.VideoTask{}).
		Where("id = ? AND user_id = ? AND status = 'dispatching' AND billing_id = ''", task.ID, task.UserID).
		Updates(map[string]any{"billing_id": billingID, "updated_at": at})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("视频任务不能重复绑定账单")
	}
	return nil
}

func MarkInterruptedVideoDispatches(before, at string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.VideoTask{}).
		Where("status = 'dispatching' AND dispatch_started_at <> '' AND dispatch_started_at < ?", before).
		Updates(map[string]any{"status": "submission_unknown", "provider_status": "submission_unknown", "updated_at": at}).Error
}

func ListVideoTaskInputRefs() ([]model.StorageObjectRef, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var tasks []model.VideoTask
	if err := db.Select("id", "user_id", "input_object_ids").Find(&tasks).Error; err != nil {
		return nil, err
	}
	refs := []model.StorageObjectRef{}
	for _, task := range tasks {
		for _, id := range task.InputObjectIDs {
			refs = append(refs, model.StorageObjectRef{UserID: task.UserID, RefType: model.StorageRefVideoTask,
				RefID: task.ID, ObjectID: id})
		}
	}
	return refs, nil
}

func TouchVideoTaskPoll(id, at string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.VideoTask{}).Where("id = ?", id).Update("last_polled_at", at).Error
}

package repository

import (
	"errors"
	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func ClaimLegacyCanvasVideoDispatch(task model.VideoTask) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return claimLegacyCanvasVideoDispatch(db, task)
}

// 先持久化待派发任务，再允许上游请求；项目模式切换与受理使用同一把锁。
func claimLegacyCanvasVideoDispatch(db *gorm.DB, task model.VideoTask) error {
	if task.ID == "" || task.UserID == "" || task.Source != "canvas" || task.SourceID == "" ||
		task.Status != "processing" || task.BillingID == "" {
		return errors.New("画布视频派发参数无效")
	}
	return createLegacyCanvasTask(db, CanvasGraphScope{task.UserID, task.SourceID}, &task)
}

// 与显式回填共用项目锁，旧任务不能在关系标记切换后受理。
func createLegacyCanvasTask(db *gorm.DB, scope CanvasGraphScope, task any) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		project, err := canvasProjectRoot(tx, scope)
		if err != nil {
			return err
		}
		if project.GraphVersion != 0 {
			return ErrCanvasGraphRequired
		}
		return tx.Create(task).Error
	})
}

func CreateLegacyCanvasAudioTask(task model.CanvasAudioTask) (model.CanvasAudioTask, error) {
	db, err := DB()
	if err != nil {
		return task, err
	}
	if task.SourceID == "" {
		return task, db.Create(&task).Error
	}
	return task, createLegacyCanvasTask(db, CanvasGraphScope{task.UserID, task.SourceID}, &task)
}

func CreateLegacyCanvasImageTask(task model.CanvasImageTask) (model.CanvasImageTask, error) {
	db, err := DB()
	if err != nil {
		return task, err
	}
	if task.Source != "canvas" || task.SourceID == "" {
		return task, db.Create(&task).Error
	}
	return task, createLegacyCanvasTask(db, CanvasGraphScope{task.UserID, task.SourceID}, &task)
}

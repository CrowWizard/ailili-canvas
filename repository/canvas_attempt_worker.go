package repository

import (
	"context"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func WithCanvasAttemptWorker(ctx context.Context, id string, work func() error) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	return withCanvasAttemptWorker(ctx, db, id, work)
}

// 独占连接持有会话锁，事务结果仍由业务仓库独立提交，进程退出自动释放锁。
func withCanvasAttemptWorker(ctx context.Context, db *gorm.DB, id string, work func() error) (bool, error) {
	if id == "" || work == nil {
		return false, errors.New("任务执行参数无效")
	}
	claimed := false
	err := db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		if err := conn.Raw("SELECT pg_try_advisory_lock(hashtextextended(?, 0))", "canvas-worker:"+id).
			Scan(&claimed).Error; err != nil {
			return err
		}
		if !claimed {
			return nil
		}
		defer conn.WithContext(context.Background()).Exec(
			"SELECT pg_advisory_unlock(hashtextextended(?, 0))", "canvas-worker:"+id)
		return work()
	})
	return claimed, err
}

func ListRecoverableCanvasVideos(after string, limit int) ([]model.CanvasGenerationAttempt, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	return listRecoverableCanvasVideos(db, after, limit)
}

func listRecoverableCanvasVideos(db *gorm.DB, after string, limit int) ([]model.CanvasGenerationAttempt, error) {
	if limit < 1 || limit > 100 {
		return nil, errors.New("任务批次大小无效")
	}
	var attempts []model.CanvasGenerationAttempt
	err := db.Where("kind = ? AND status IN ? AND id > ?", "video", []string{"queued", "processing"}, after).
		Order("id ASC").Limit(limit).Find(&attempts).Error
	return attempts, err
}

func GetCanvasAttemptForWorker(id string) (model.CanvasGenerationAttempt, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	var attempt model.CanvasGenerationAttempt
	err = db.Where("id = ?", id).First(&attempt).Error
	return attempt, err
}

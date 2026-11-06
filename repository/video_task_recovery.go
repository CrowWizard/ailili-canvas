package repository

import (
	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RecoverCanvasVideoTask serializes restoration with project edits/deletion.
// The callback derives identity exclusively from the persisted owner-scoped snapshot.
func RecoverCanvasVideoTask(userID, projectID string, snapshot func(model.CanvasProject, model.Flow) (model.VideoTask, error)) (model.VideoTask, error) {
	db, err := DB()
	if err != nil {
		return model.VideoTask{}, err
	}
	return recoverCanvasVideoTask(db, userID, projectID, snapshot)
}

func recoverCanvasVideoTask(db *gorm.DB, userID, projectID string, snapshot func(model.CanvasProject, model.Flow) (model.VideoTask, error)) (model.VideoTask, error) {
	var task model.VideoTask
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, userID, projectID); err != nil {
			return err
		}
		project, flow, err := getUserCanvasProjectBundle(tx, userID, projectID)
		if err != nil {
			return err
		}
		if project.GraphVersion != 0 {
			return ErrCanvasGraphRequired
		}
		task, err = snapshot(project, flow)
		if err != nil {
			return err
		}
		if task.UpstreamTaskID != "" || task.UpstreamVideoID != "" {
			var existing model.VideoTask
			query := tx.Where("user_id = ? AND model = ? AND channel_id = ? AND user_channel_id = ?", userID, task.Model, task.ChannelID, task.UserChannelID)
			if task.UpstreamTaskID != "" {
				query = query.Where("upstream_task_id = ?", task.UpstreamTaskID)
			}
			if task.UpstreamVideoID != "" {
				query = query.Where("upstream_video_id = ?", task.UpstreamVideoID)
			}
			result := query.Limit(1).Find(&existing)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected > 0 {
				task = existing
				return nil
			}
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&task).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND user_id = ?", task.ID, userID).First(&task).Error
	})
	return task, err
}

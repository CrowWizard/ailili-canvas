package repository

import (
	"encoding/json"
	"errors"
	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"strings"
	"gorm.io/gorm/clause"
)

func GetUserImageOperation(userID, id string) (model.ImageOperation, error) {
	db, err := DB()
	if err != nil { return model.ImageOperation{}, err }
	var op model.ImageOperation
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&op).Error
	return op, err
}
func ListUserImageOperations(userID, projectID string, limit int) ([]model.ImageOperation, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	ops := []model.ImageOperation{}
	err = db.Where("user_id = ? AND project_id = ?", userID, projectID).Order("created_at DESC").Limit(limit).Find(&ops).Error
	return ops, err
}
func ListImageOperationsForStorageRefs() ([]model.ImageOperation, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	ops := []model.ImageOperation{}
	err = db.Where("project_id IN (?)", db.Model(&model.CanvasProject{}).Select("id").Where("deleted_at = ''")).Find(&ops).Error
	return ops, err
}
func ListUserImageOperationSources(userID string) ([]model.ImageOperation, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	operations := []model.ImageOperation{}
	err = db.Select("id", "project_id").Where("user_id = ?", userID).Find(&operations).Error
	return operations, err
}
func ImageOperationStorageIDs(op model.ImageOperation) []string {
	keys := []string{op.Spec.Source.StorageKey}
	for _, input := range op.Spec.Inputs {
		keys = append(keys, input.StorageKey)
	}
	for _, result := range op.Results {
		keys = append(keys, result.StorageKey)
	}
	ids := []string{}
	for _, key := range uniqueTrimmedValues(keys...) {
		if strings.HasPrefix(key, "server:") {
			ids = append(ids, strings.TrimPrefix(key, "server:"))
		}
	}
	return ids
}
func replaceImageOperationRefs(tx *gorm.DB, op model.ImageOperation) error {
	if err := tx.Where("user_id = ? AND ref_type = ? AND ref_id = ?", op.UserID, model.StorageRefImageOperation, op.ID).Delete(&model.StorageObjectRef{}).Error; err != nil {
		return err
	}
	refs := []model.StorageObjectRef{}
	for _, id := range ImageOperationStorageIDs(op) {
		refs = append(refs, model.StorageObjectRef{UserID: op.UserID, ObjectID: id, RefType: model.StorageRefImageOperation, RefID: op.ID})
	}
	if len(refs) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&refs).Error
}

// The project CAS, derived nodes, operation, task, and input references commit together.
func CommitImageOperationBundle(project model.CanvasProject, flow model.Flow, expected int, op model.ImageOperation, task *model.CanvasImageTask, completing bool) (model.CanvasProject, model.Flow, error) {
	db, err := DB()
	if err != nil {
		return project, flow, err
	}
	return commitImageOperationBundle(db, project, flow, expected, op, task, completing)
}

func commitImageOperationBundle(db *gorm.DB, project model.CanvasProject, flow model.Flow, expected int, op model.ImageOperation, task *model.CanvasImageTask, completing bool) (model.CanvasProject, model.Flow, error) {
	var savedProject model.CanvasProject
	var savedFlow model.Flow
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, project.UserID, project.ID); err != nil {
			return err
		}
		if !completing && op.RetryOfID != "" {
			var previous model.ImageOperation
			if err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("user_id = ? AND id = ?",op.UserID,op.RetryOfID).First(&previous).Error; err != nil { return err }
			if previous.Execution == "local-transform" && previous.Status == "queued" {
				if err := tx.Model(&model.ImageOperation{}).Where("user_id = ? AND id = ?",op.UserID,previous.ID).Updates(map[string]any{"status":"failed","error_code":"LOCAL_EXECUTION_ABANDONED","error_message":"用户主动重新执行未完成的本地切分","completed_at":op.CreatedAt}).Error; err != nil { return err }
			} else if previous.Status != "failed" { return errors.New("只允许重试失败操作或未完成的本地切分") }
		}
		if completing {
			var current model.ImageOperation
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND id = ?", op.UserID, op.ID).First(&current).Error; err != nil {
				return err
			}
			if current.Status != "queued" || current.Execution != "local-transform" {
				return errors.New("操作已结束，不能重复确认")
			}
		}
		var saveErr error
		savedProject, savedFlow, saveErr = saveCanvasProjectBundle(tx, project, flow, expected, nil)
		if saveErr != nil {
			return saveErr
		}
		if completing {
			if err := tx.Model(&model.ImageOperation{}).Where("user_id = ? AND id = ?", op.UserID, op.ID).Select("result_node_ids", "results", "status", "error_code", "error_message", "completed_at").Updates(&op).Error; err != nil {
				return err
			}
		} else if err := tx.Create(&op).Error; err != nil {
			return err
		}
		if task != nil {
			if err := tx.Create(task).Error; err != nil {
				return err
			}
		}
		for _, result := range op.Results {
			if err := tx.Clauses(clause.OnConflict{DoNothing:true}).Create(&model.StorageObjectRef{UserID:op.UserID,ObjectID:strings.TrimPrefix(result.StorageKey,"server:"),RefType:model.StorageRefProject,RefID:op.ProjectID}).Error; err != nil { return err }
		}
		return replaceImageOperationRefs(tx, op)
	})
	return savedProject, savedFlow, err
}
func ProjectImageOperationBundle(userID, projectID string) (model.CanvasProject, model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, err
	}
	var project model.CanvasProject
	err = db.Where("user_id = ? AND id = ? AND deleted_at = ''", userID, projectID).First(&project).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrCanvasProjectDeleted
	}
	if err != nil {
		return project, model.Flow{}, err
	}
	flow, err := GetUserFlow(userID, projectID)
	return project, flow, err
}
func UpdateImageOperationProjection(op model.ImageOperation) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.ImageOperation{}).Where("user_id = ? AND id = ?", op.UserID, op.ID).Select("status", "results", "started_at", "completed_at", "error_code", "error_message").Updates(&op)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		return replaceImageOperationRefs(tx, op)
	})
}
func ImageOperationForTask(userID, taskID string) (model.ImageOperation, error) {
	db, err := DB()
	if err != nil {
		return model.ImageOperation{}, err
	}
	var op model.ImageOperation
	err = db.Where("user_id = ? AND task_id = ?", userID, taskID).First(&op).Error
	return op, err
}
func DeleteImageOperation(userID, id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var op model.ImageOperation
		if err := tx.Where("user_id = ? AND id = ?", userID, id).First(&op).Error; err != nil {
			return err
		}
		if op.Status != "completed" && op.Status != "failed" {
			return errors.New("运行中的操作不能删除")
		}
		var flow model.Flow
		err := tx.Where("user_id = ? AND project_id = ?", userID, op.ProjectID).First(&flow).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var data struct {
			Nodes []struct {
				ID string `json:"id"`
			} `json:"nodes"`
		}
		if flow.Data != "" && json.Unmarshal([]byte(flow.Data), &data) != nil {
			return errors.New("画布数据无效")
		}
		for _, node := range data.Nodes {
			for _, id := range op.ResultNodeIDs {
				if id == node.ID {
					return errors.New("请先删除该操作的结果节点")
				}
			}
		}
		return deleteImageOperationRecord(tx, op)
	})
}
func deleteImageOperationRecord(tx *gorm.DB, op model.ImageOperation) error {
	if err := tx.Where("user_id = ? AND (ref_type = ? AND ref_id = ? OR ref_type = ? AND ref_id = ?)", op.UserID, model.StorageRefImageOperation, op.ID, model.StorageRefCanvasImageTask, op.TaskID).Delete(&model.StorageObjectRef{}).Error; err != nil {
		return err
	}
	if op.TaskID != "" {
		if err := tx.Where("user_id = ? AND id = ?", op.UserID, op.TaskID).Delete(&model.CanvasImageTask{}).Error; err != nil {
			return err
		}
	}
	return tx.Where("user_id = ? AND id = ?", op.UserID, op.ID).Delete(&model.ImageOperation{}).Error
}
func PruneProjectImageOperations(tx *gorm.DB, userID, projectID, flowJSON string, deleting bool) error {
	var ops []model.ImageOperation
	if err := tx.Where("user_id = ? AND project_id = ?", userID, projectID).Find(&ops).Error; err != nil {
		return err
	}
	var data struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
	}
	if !deleting && json.Unmarshal([]byte(flowJSON), &data) != nil {
		return errors.New("画布数据无效")
	}
	present := map[string]bool{}
	for _, n := range data.Nodes {
		present[n.ID] = true
	}
	for _, op := range ops {
		retained := false
		for _, id := range op.ResultNodeIDs {
			if present[id] {
				retained = true
				break
			}
		}
		if deleting || (len(op.ResultNodeIDs) > 0 && !retained) {
			if err := deleteImageOperationRecord(tx, op); err != nil {
				return err
			}
		}
	}
	return nil
}

// A deleted operation/task is never recreated by an in-flight provider response.
func SaveImageOperationTask(op model.ImageOperation, task model.CanvasImageTask) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, op.UserID, op.ProjectID); err != nil {
			return err
		}
		var project model.CanvasProject
		if err := tx.Where("user_id = ? AND id = ? AND deleted_at = ''", op.UserID, op.ProjectID).First(&project).Error; err != nil {
			return err
		}
		var current model.ImageOperation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND id = ?", op.UserID, op.ID).First(&current).Error; err != nil {
			return err
		}
		if current.Status == "completed" || current.Status == "failed" {
			return errors.New("图片操作已结束")
		}
		result := tx.Model(&model.CanvasImageTask{}).Where("user_id = ? AND id = ?", task.UserID, task.ID).Select("*").Updates(&task)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Model(&model.ImageOperation{}).Where("user_id = ? AND id = ?", op.UserID, op.ID).Select("status", "results", "started_at", "completed_at", "error_code", "error_message").Updates(&op).Error; err != nil {
			return err
		}
		if err := replaceImageOperationRefs(tx, op); err != nil { return err }
		if task.StorageKey!=""{return tx.Clauses(clause.OnConflict{DoNothing:true}).Create(&model.StorageObjectRef{UserID:task.UserID,ObjectID:strings.TrimPrefix(task.StorageKey,"server:"),RefType:model.StorageRefCanvasImageTask,RefID:task.ID}).Error}
	 return nil
 })
}

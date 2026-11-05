package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 引用与业务写入共享事务及对象行锁，避免只提交部分文件引用。
func addCanvasStorageRefs(tx *gorm.DB, userID, refType, refID string, ids []string) error {
	ids = uniqueTrimmedValues(ids...)
	if len(ids) == 0 {
		return nil
	}
	var objects []model.StorageObject
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id IN ? AND created_by = ? AND deleted_at = ''", ids, userID).
		Order("id").Find(&objects).Error; err != nil {
		return err
	}
	if len(objects) != len(ids) {
		return errors.New("引用的文件不存在或无权访问")
	}
	refs := make([]model.StorageObjectRef, 0, len(ids))
	for _, id := range ids {
		refs = append(refs, model.StorageObjectRef{UserID: userID, ObjectID: id, RefType: refType, RefID: refID})
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(refs, 200).Error
}

type CanvasStoragePayload struct {
	UserID    string
	ProjectID string
	Payload   string
}

// 保留版本也属于项目引用；项目删除后任务历史仍单独保护输入和输出。
func ListCanvasGraphStoragePayloads() ([]CanvasStoragePayload, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	payloads := []CanvasStoragePayload{}
	queries := []*gorm.DB{
		db.Table("canvas_nodes AS n").Select("n.user_id, n.project_id, n.content_json AS payload").
			Joins("JOIN canvas_projects p ON p.user_id = n.user_id AND p.id = n.project_id").Where("p.deleted_at = '' AND n.deleted_at = ''"),
		db.Table("canvas_edges AS e").Select("e.user_id, e.project_id, e.config_json AS payload").
			Joins("JOIN canvas_projects p ON p.user_id = e.user_id AND p.id = e.project_id").Where("p.deleted_at = '' AND e.deleted_at = ''"),
		db.Table("canvas_projects").Select("user_id, id AS project_id, config_json AS payload").Where("deleted_at = ''"),
		db.Table("canvas_project_views AS v").Select("v.user_id, v.project_id, v.assistant_draft AS payload").
			Joins("JOIN canvas_projects p ON p.user_id = v.user_id AND p.id = v.project_id").Where("p.deleted_at = ''"),
		db.Table("canvas_project_views AS v").Select("v.user_id, v.project_id, v.pending_agent_request AS payload").
			Joins("JOIN canvas_projects p ON p.user_id = v.user_id AND p.id = v.project_id").Where("p.deleted_at = ''"),
		db.Table("canvas_revisions AS r").Select("r.user_id, r.project_id, r.config_json AS payload").
			Joins("JOIN canvas_projects p ON p.user_id = r.user_id AND p.id = r.project_id").Where("p.deleted_at = ''"),
		db.Table("canvas_revision_nodes AS n").Select("r.user_id, r.project_id, n.content_json AS payload").
			Joins("JOIN canvas_revisions r ON r.id = n.revision_id").
			Joins("JOIN canvas_projects p ON p.user_id = r.user_id AND p.id = r.project_id").Where("p.deleted_at = ''"),
		db.Table("canvas_revision_edges AS e").Select("r.user_id, r.project_id, e.config_json AS payload").
			Joins("JOIN canvas_revisions r ON r.id = e.revision_id").
			Joins("JOIN canvas_projects p ON p.user_id = r.user_id AND p.id = r.project_id").Where("p.deleted_at = ''"),
	}
	for _, query := range queries {
		var rows []CanvasStoragePayload
		if err := query.Scan(&rows).Error; err != nil {
			return nil, err
		}
		payloads = append(payloads, rows...)
	}
	return payloads, nil
}

func ListCanvasAttemptInputRefs() ([]model.StorageObjectRef, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var attempts []model.CanvasGenerationAttempt
	if err := db.Select("id", "user_id", "input_object_ids").Find(&attempts).Error; err != nil {
		return nil, err
	}
	refs := []model.StorageObjectRef{}
	for _, attempt := range attempts {
		for _, id := range attempt.InputObjectIDs {
			refs = append(refs, model.StorageObjectRef{UserID: attempt.UserID, RefType: model.StorageRefCanvasGenerationAttempt,
				RefID: attempt.ID, ObjectID: id})
		}
	}
	return refs, nil
}

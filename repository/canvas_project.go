package repository

import (
	"sort"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ListUserCanvasProjects(userID string) ([]model.CanvasProject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}

	var projects []model.CanvasProject
	err = db.Where(
		"user_id = ? AND deleted_at = ''",
		strings.TrimSpace(userID),
	).Order("updated_at DESC").Find(&projects).Error
	return projects, err
}


func SoftDeleteUserCanvasProjects(userID string, ids []string, deletedAt string) error {
	ids = uniqueTrimmedValues(ids...)
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil
	}
	db, err := DB()
	if err != nil {
		return err
	}
	return softDeleteUserCanvasProjects(db, userID, ids, deletedAt)
}

func softDeleteUserCanvasProjects(db *gorm.DB, userID string, ids []string, deletedAt string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		records := make([]model.CanvasProject, 0, len(ids))
		for _, id := range ids {
			if err := lockCanvasProject(tx, userID, id); err != nil {
				return err
			}
			records = append(records, model.CanvasProject{UserID: strings.TrimSpace(userID), ID: id, CreatedAt: deletedAt, UpdatedAt: deletedAt, DeletedAt: deletedAt})
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"title":          "",
				"workspace_data": "",
				"metadata_data": "",
				"updated_at":     deletedAt,
				"deleted_at":     deletedAt,
			}),
		}).Create(&records).Error; err != nil {
			return err
		}
		for _, id := range ids { if err := PruneProjectImageOperations(tx, userID, id, "", true); err != nil { return err } }
		if err := tx.Where("flow_id IN (?)", tx.Model(&model.Flow{}).Select("id").Where("user_id = ? AND project_id IN ?", strings.TrimSpace(userID), ids)).Delete(&model.FlowVersion{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND project_id IN ?", strings.TrimSpace(userID), ids).Delete(&model.Flow{}).Error; err != nil {
			return err
		}
		return nil
	})
}


// UpdateCanvasProjectState shares the content-save lock; patches can never recreate a project.
func UpdateCanvasProjectState(userID, projectID string, mutate func(*model.CanvasProject, *model.Flow) error) (model.CanvasProject, model.Flow, error) {
	db, err := DB()
	if err != nil { return model.CanvasProject{}, model.Flow{}, err }
	return updateCanvasProjectState(db, userID, projectID, mutate)
}

func updateCanvasProjectState(db *gorm.DB, userID, projectID string, mutate func(*model.CanvasProject, *model.Flow) error) (model.CanvasProject, model.Flow, error) {
	var project model.CanvasProject
	var flow model.Flow
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, userID, projectID); err != nil { return err }
		if err := tx.Where("user_id = ? AND id = ? AND deleted_at = ''", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&project).Error; err != nil {
			if err == gorm.ErrRecordNotFound { return ErrCanvasProjectDeleted }
			return err
		}
		if err := tx.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error; err != nil { return err }
		if err := mutate(&project, &flow); err != nil { return err }
		if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ? AND deleted_at = ''", project.UserID, project.ID).Updates(map[string]any{
			"title": project.Title, "metadata_data": project.MetadataData, "metadata_revision": project.MetadataRevision,
			"workspace_data": project.WorkspaceData, "workspace_revision": project.WorkspaceRevision, "updated_at": project.UpdatedAt,
		}).Error; err != nil { return err }
		return tx.Model(&model.Flow{}).Where("id = ? AND user_id = ?", flow.ID, project.UserID).Update("name", project.Title).Error
	})
	return project, flow, err
}

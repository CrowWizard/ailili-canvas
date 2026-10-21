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

func ListUserCanvasProjectRevisions(userID string) ([]model.CanvasProjectRevision, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	return listUserCanvasProjectRevisions(db, userID)
}

func listUserCanvasProjectRevisions(db *gorm.DB, userID string) ([]model.CanvasProjectRevision, error) {
	revisions := make([]model.CanvasProjectRevision, 0)
	err := db.Table("canvas_projects AS projects").
		Select("projects.id, COALESCE(flows.revision, 0) AS flow_revision, projects.metadata_revision, projects.workspace_revision").
		Joins("LEFT JOIN flows ON flows.user_id = projects.user_id AND flows.project_id = projects.id").
		Where("projects.user_id = ? AND projects.deleted_at = ''", strings.TrimSpace(userID)).
		Order("projects.id").Find(&revisions).Error
	return revisions, err
}

func GetUserCanvasProjectBundle(userID, projectID string) (model.CanvasProject, model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, err
	}
	return getUserCanvasProjectBundle(db, userID, projectID)
}

func getUserCanvasProjectBundle(db *gorm.DB, userID, projectID string) (model.CanvasProject, model.Flow, error) {
	var bundle struct {
		Project model.CanvasProject `gorm:"embedded"`
		Flow    model.Flow          `gorm:"embedded;embeddedPrefix:flow_"`
	}
	// One statement gives project state and flow content the same database snapshot.
	err := db.Table("canvas_projects AS projects").
		Select("projects.*, flows.id AS flow_id, flows.user_id AS flow_user_id, flows.project_id AS flow_project_id, flows.name AS flow_name, flows.data AS flow_data, flows.revision AS flow_revision, flows.created_at AS flow_created_at, flows.updated_at AS flow_updated_at").
		Joins("LEFT JOIN flows ON flows.user_id = projects.user_id AND flows.project_id = projects.id").
		Where("projects.user_id = ? AND projects.id = ? AND projects.deleted_at = ''", strings.TrimSpace(userID), strings.TrimSpace(projectID)).
		Take(&bundle).Error
	return bundle.Project, bundle.Flow, err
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

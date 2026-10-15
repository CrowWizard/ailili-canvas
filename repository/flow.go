package repository

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/CrowWizard/ailili-canvas/model"
	"gorm.io/gorm"
)

var ErrFlowRevisionConflict = errors.New("flow revision conflict")

func ListUserFlows(userID string) ([]model.Flow, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var flows []model.Flow
	err = db.Where("user_id = ?", strings.TrimSpace(userID)).Order("updated_at DESC").Find(&flows).Error
	return flows, err
}

func GetUserFlow(userID, projectID string) (model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.Flow{}, err
	}
	var flow model.Flow
	err = db.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error
	return flow, err
}

func ListUserFlowVersions(userID, projectID string) ([]model.FlowVersion, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var flow model.Flow
	if err := db.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error; err != nil {
		return nil, err
	}
	var versions []model.FlowVersion
	err = db.Where("flow_id = ?", flow.ID).Order("revision DESC").Find(&versions).Error
	return versions, err
}

func GetUserFlowVersion(userID, projectID string, revision int) (model.Flow, model.FlowVersion, error) {
	db, err := DB()
	if err != nil {
		return model.Flow{}, model.FlowVersion{}, err
	}
	var flow model.Flow
	if err := db.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error; err != nil {
		return model.Flow{}, model.FlowVersion{}, err
	}
	var version model.FlowVersion
	if err := db.Where("flow_id = ? AND revision = ?", flow.ID, revision).First(&version).Error; err != nil {
		return model.Flow{}, model.FlowVersion{}, err
	}
	return flow, version, nil
}

func SaveCanvasProjectBundle(project model.CanvasProject, flow model.Flow, expectedRevision int, version *model.FlowVersion) (model.CanvasProject, model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, err
	}
	var savedProject model.CanvasProject
	var savedFlow model.Flow
	err = db.Transaction(func(tx *gorm.DB) error {
		var currentProject model.CanvasProject
		projectErr := tx.Where("user_id = ? AND id = ?", project.UserID, project.ID).First(&currentProject).Error
		if projectErr != nil && !errors.Is(projectErr, gorm.ErrRecordNotFound) {
			return projectErr
		}
		if projectErr == nil && currentProject.DeletedAt != "" {
			return errors.New("canvas project deleted")
		}

		var currentFlow model.Flow
		flowErr := tx.Where("user_id = ? AND project_id = ?", flow.UserID, flow.ProjectID).First(&currentFlow).Error
		if flowErr != nil && !errors.Is(flowErr, gorm.ErrRecordNotFound) {
			return flowErr
		}
		flowChanged := true
		if flowErr == nil {
			flowChanged = currentFlow.Data != flow.Data || currentFlow.Name != flow.Name
			if flowChanged && currentFlow.Revision != expectedRevision {
				return ErrFlowRevisionConflict
			}
			flow.ID = currentFlow.ID
			flow.CreatedAt = currentFlow.CreatedAt
			flow.Revision = currentFlow.Revision
			if flowChanged {
				flow.Revision = currentFlow.Revision + 1
				result := tx.Model(&model.Flow{}).Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", currentFlow.ID, flow.UserID, flow.ProjectID, expectedRevision).Updates(map[string]any{
					"name":       flow.Name,
					"data":       flow.Data,
					"revision":   flow.Revision,
					"updated_at": flow.UpdatedAt,
				})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return ErrFlowRevisionConflict
				}
			}
		} else {
			if expectedRevision != 0 {
				return ErrFlowRevisionConflict
			}
			flow.Revision = 1
			if err := tx.Create(&flow).Error; err != nil {
				return err
			}
		}

		if projectErr == nil {
			if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ? AND deleted_at = ''", project.UserID, project.ID).Updates(map[string]any{
				"title":          project.Title,
				"workspace_data": project.WorkspaceData,
				"project_data":   "",
				"updated_at":     project.UpdatedAt,
			}).Error; err != nil {
				return err
			}
		} else if err := tx.Create(&project).Error; err != nil {
			return err
		}

		if version != nil && flowChanged {
			version.FlowID = flow.ID
			version.Revision = flow.Revision
			version.Data = flow.Data
			var existing model.FlowVersion
			versionErr := tx.Where("flow_id = ? AND revision = ?", version.FlowID, version.Revision).First(&existing).Error
			if errors.Is(versionErr, gorm.ErrRecordNotFound) {
				if err := tx.Create(version).Error; err != nil {
					return err
				}
			} else if versionErr != nil {
				return versionErr
			}
		}
		if err := tx.Where("user_id = ? AND id = ?", project.UserID, project.ID).First(&savedProject).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ?", flow.ID).First(&savedFlow).Error; err != nil {
			return err
		}
		return nil
	})
	return savedProject, savedFlow, err
}

func RestoreCanvasFlow(userID, projectID string, expectedRevision int, data, now, userIDForVersion string) (model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.Flow{}, err
	}
	var saved model.Flow
	err = db.Transaction(func(tx *gorm.DB) error {
		var current model.Flow
		if err := tx.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&current).Error; err != nil {
			return err
		}
		if current.Revision != expectedRevision {
			return ErrFlowRevisionConflict
		}
		newRevision := expectedRevision + 1
		result := tx.Model(&model.Flow{}).Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", current.ID, userID, projectID, expectedRevision).Updates(map[string]any{"data": data, "revision": newRevision, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrFlowRevisionConflict
		}
		if err := tx.Create(&model.FlowVersion{ID: newFlowRepositoryID("flow-version"), FlowID: current.ID, Revision: newRevision, Data: data, CreatedBy: userIDForVersion, ChangeType: "restore", CreatedAt: now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ? AND deleted_at = ''", userID, projectID).Update("updated_at", now).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", current.ID).First(&saved).Error
	})
	return saved, err
}

func newFlowRepositoryID(prefix string) string {
	return prefix + "-" + uuid.NewString()
}

func ListLiveFlowsForStorageRefs() ([]model.Flow, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var flows []model.Flow
	err = db.Joins("JOIN canvas_projects ON canvas_projects.user_id = flows.user_id AND canvas_projects.id = flows.project_id").Where("canvas_projects.deleted_at = ''").Find(&flows).Error
	return flows, err
}

func ListCanvasProjectsForMigration() ([]model.CanvasProject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var projects []model.CanvasProject
	err = db.Where("project_data <> ''").Find(&projects).Error
	return projects, err
}

func CompleteCanvasProjectMigration(project model.CanvasProject, flow model.Flow) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND project_id = ?", flow.UserID, flow.ProjectID).FirstOrCreate(&flow).Error; err != nil {
			return err
		}
		return tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", project.UserID, project.ID).Updates(map[string]any{
			"title":          project.Title,
			"workspace_data": project.WorkspaceData,
			"project_data":   "",
		}).Error
	})
}

func DeleteUserCanvasFlowData(tx *gorm.DB, userID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Where("user_id = ? AND project_id IN ?", userID, ids).Delete(&model.Flow{}).Error; err != nil {
		return err
	}
	return nil
}

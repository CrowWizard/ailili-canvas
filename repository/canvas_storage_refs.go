package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

// SyncCanvasProjectStorageRefs scans current content and retained versions under the same
// project lock as content saves, so an older response cannot drop newer history references.
func SyncCanvasProjectStorageRefs(ctx context.Context, userID, projectID string, collect func([]string) []string) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return syncCanvasProjectStorageRefs(db, userID, projectID, collect)
}

func syncCanvasProjectStorageRefs(db *gorm.DB, userID, projectID string, collect func([]string) []string) error {
	userID, projectID = strings.TrimSpace(userID), strings.TrimSpace(projectID)
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, userID, projectID); err != nil {
			return err
		}
		var project model.CanvasProject
		err := tx.Where("user_id = ? AND id = ? AND deleted_at = ''", userID, projectID).First(&project).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var objectIDs []string
		if err == nil {
			if project.GraphVersion != 0 {
				return nil
			}
			var flow model.Flow
			if err := tx.Where("user_id = ? AND project_id = ?", userID, projectID).First(&flow).Error; err != nil {
				return err
			}
			var payloads []string
			if err := tx.Model(&model.FlowVersion{}).Where("flow_id = ?", flow.ID).Pluck("data", &payloads).Error; err != nil {
				return err
			}
			payloads = append(payloads, flow.Data, project.WorkspaceData, project.MetadataData)
			ids := uniqueTrimmedValues(collect(payloads)...)
			if len(ids) > 0 {
				if err := tx.Model(&model.StorageObject{}).Where("id IN ?", ids).Pluck("id", &objectIDs).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Where("user_id = ? AND ref_type = ? AND ref_id = ?", userID, model.StorageRefProject, projectID).Delete(&model.StorageObjectRef{}).Error; err != nil {
			return err
		}
		if len(objectIDs) == 0 {
			return nil
		}
		refs := make([]model.StorageObjectRef, 0, len(objectIDs))
		for _, id := range objectIDs {
			refs = append(refs, model.StorageObjectRef{UserID: userID, RefType: model.StorageRefProject, RefID: projectID, ObjectID: id})
		}
		return tx.CreateInBatches(refs, 200).Error
	})
}

// FlowVersionStorageData is the ownership projection needed by reference rebuilding.
type FlowVersionStorageData struct {
	UserID    string
	ProjectID string
	Data      string
}

func ListLiveFlowVersionDataForStorageRefs() ([]FlowVersionStorageData, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var records []FlowVersionStorageData
	err = db.Table("flow_versions").Select("flows.user_id, flows.project_id, flow_versions.data").
		Joins("JOIN flows ON flows.id = flow_versions.flow_id").
		Joins("JOIN canvas_projects ON canvas_projects.user_id = flows.user_id AND canvas_projects.id = flows.project_id").
		Where("canvas_projects.deleted_at = ''").Scan(&records).Error
	return records, err
}

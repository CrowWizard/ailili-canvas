package repository

import (
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func activeShowcaseWorks(db *gorm.DB) *gorm.DB {
	return db.Model(&model.ShowcaseWork{}).Where(
		"EXISTS (SELECT 1 FROM users WHERE users.id = showcase_works.owner_user_id AND (users.status = '' OR users.status = ?) AND users.role IN ?)",
		model.UserStatusActive, []model.UserRole{model.UserRoleUser, model.UserRoleAdmin},
	)
}

func ListShowcaseWorks(query model.Query) (model.ShowcaseList, error) {
	result := model.ShowcaseList{Items: []model.ShowcaseWork{}}
	db, err := DB()
	if err != nil {
		return result, err
	}
	tx := activeShowcaseWorks(db)
	if query.Keyword != "" {
		like := "%" + query.Keyword + "%"
		tx = tx.Where("title LIKE ? OR description LIKE ? OR author_name LIKE ?", like, like, like)
	}
	if query.Type != "" {
		tx = tx.Where("type = ?", query.Type)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return result, err
	}
	result.Total = int(total)
	err = tx.Omit("snapshot_json").Order("created_at DESC, id DESC").Offset(query.Offset()).Limit(query.PageSize).Find(&result.Items).Error
	return result, err
}

func GetShowcaseWork(id string) (model.ShowcaseWork, error) {
	db, err := DB()
	if err != nil {
		return model.ShowcaseWork{}, err
	}
	var work model.ShowcaseWork
	err = activeShowcaseWorks(db).Where("id = ?", strings.TrimSpace(id)).First(&work).Error
	return work, err
}

func GetShowcaseWorkForDelete(id string) (model.ShowcaseWork, error) {
	db, err := DB()
	if err != nil {
		return model.ShowcaseWork{}, err
	}
	var work model.ShowcaseWork
	err = db.Where("id = ?", strings.TrimSpace(id)).First(&work).Error
	return work, err
}

func CreateShowcaseWork(work model.ShowcaseWork, objects []model.StorageObject, files []model.ShowcaseFile, jobs []model.StorageThumbnailJob) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if len(objects) > 0 {
			if err := tx.Create(&objects).Error; err != nil {
				return err
			}
		}
		if len(jobs) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&jobs).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&work).Error; err != nil {
			return err
		}
		if len(files) == 0 {
			return nil
		}
		if err := tx.Create(&files).Error; err != nil {
			return err
		}
		refs := make([]model.StorageObjectRef, 0, len(files))
		for _, file := range files {
			refs = append(refs, model.StorageObjectRef{
				ObjectID: file.ObjectID, RefType: model.StorageRefShowcase, RefID: work.ID, UserID: work.OwnerUserID,
			})
		}
		return tx.Create(&refs).Error
	})
}

func CreateShowcaseClone(project model.CanvasProject, flow model.Flow, objects []model.StorageObject, objectIDs []string, jobs []model.StorageThumbnailJob) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if len(objects) > 0 {
			if err := tx.Create(&objects).Error; err != nil {
				return err
			}
		}
		if len(jobs) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&jobs).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&project).Error; err != nil {
			return err
		}
		if err := tx.Create(&flow).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.FlowVersion{ID: newFlowRepositoryID("flow-version"), FlowID: flow.ID, Revision: flow.Revision, Data: flow.Data, CreatedBy: project.UserID, ChangeType: "import", CreatedAt: project.CreatedAt}).Error; err != nil {
			return err
		}
		refs := make([]model.StorageObjectRef, 0, len(objects)+len(objectIDs))
		seen := make(map[string]struct{}, len(objects)+len(objectIDs))
		add := func(objectID string) {
			if objectID == "" {
				return
			}
			if _, exists := seen[objectID]; exists {
				return
			}
			seen[objectID] = struct{}{}
			refs = append(refs, model.StorageObjectRef{
				ObjectID: objectID, RefType: model.StorageRefProject, RefID: project.ID, UserID: project.UserID,
			})
		}
		for _, object := range objects {
			add(object.ID)
		}
		for _, objectID := range objectIDs {
			add(objectID)
		}
		if len(refs) == 0 {
			return nil
		}
		return tx.Create(&refs).Error
	})
}

func DeleteShowcaseWork(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Delete(&model.ShowcaseWork{}).Error; err != nil {
			return err
		}
		if err := tx.Where("work_id = ?", id).Delete(&model.ShowcaseFile{}).Error; err != nil {
			return err
		}
		return tx.Where("ref_type = ? AND ref_id = ?", model.StorageRefShowcase, id).Delete(&model.StorageObjectRef{}).Error
	})
}

func ListShowcaseFiles(workID string) ([]model.ShowcaseFile, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var files []model.ShowcaseFile
	err = db.Where("work_id = ?", strings.TrimSpace(workID)).Order("object_id ASC").Find(&files).Error
	return files, err
}

func ShowcaseFileExists(workID, objectID string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	var count int64
	err = db.Model(&model.ShowcaseFile{}).
		Where("work_id = ? AND object_id = ?", strings.TrimSpace(workID), strings.TrimSpace(objectID)).Count(&count).Error
	return count > 0, err
}

func StorageObjectInShowcase(objectID string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	var count int64
	err = db.Model(&model.ShowcaseFile{}).Where("object_id = ?", strings.TrimSpace(objectID)).Count(&count).Error
	return count > 0, err
}

func ListShowcaseFilesForStorageRefs() ([]model.ShowcaseFile, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var files []model.ShowcaseFile
	err = db.Find(&files).Error
	return files, err
}

func GetOwnLiveCanvasProject(userID, projectID string) (model.CanvasProject, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasProject{}, err
	}
	var project model.CanvasProject
	err = db.Where("user_id = ? AND id = ? AND deleted_at = ''", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&project).Error
	return project, err
}

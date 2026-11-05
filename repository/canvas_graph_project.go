package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func CreateCanvasGraphProject(project model.CanvasProject, change CanvasGraphChange) (CanvasGraph, error) {
	db, err := DB()
	if err != nil {
		return CanvasGraph{}, err
	}
	return createCanvasGraphProject(db, project, change)
}

func createCanvasGraphProject(db *gorm.DB, project model.CanvasProject, change CanvasGraphChange) (CanvasGraph, error) {
	scope := CanvasGraphScope{UserID: project.UserID, ProjectID: project.ID}
	var graph CanvasGraph
	if scope.UserID == "" || scope.ProjectID == "" || change.ExpectedRevision != 0 {
		return graph, errors.New("画布创建参数无效")
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
			Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("画布 ID 已存在，不能重复创建或复活已删除项目")
		}
		project.ContentRevision, project.ViewRevision = 1, 0
		project.GraphVersion = 1
		project.WorkspaceData, project.WorkspaceRevision = "", 0
		project.DeletedAt = ""
		if change.ConfigJSON != nil {
			project.ConfigJSON = *change.ConfigJSON
		}
		if err := tx.Create(&project).Error; err != nil {
			return err
		}
		if err := writeCanvasGraphRows(tx, scope, change); err != nil {
			return err
		}
		if err := addCanvasStorageRefs(tx, scope.UserID, model.StorageRefProject, scope.ProjectID,
			change.StorageObjectIDs); err != nil {
			return err
		}
		if err := saveCanvasGraphRevision(tx, project, change.Revision); err != nil {
			return err
		}
		if change.InitialView != nil {
			view := *change.InitialView
			view.UserID, view.ProjectID, view.Revision = scope.UserID, scope.ProjectID, 1
			if err := addCanvasStorageRefs(tx, scope.UserID, model.StorageRefProject, scope.ProjectID,
				view.StorageObjectIDs); err != nil {
				return err
			}
			if err := tx.Create(&view).Error; err != nil {
				return err
			}
			project.ViewRevision = 1
			if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
				Update("view_revision", 1).Error; err != nil {
				return err
			}
		}
		graph.Project = project
		return readCanvasGraph(tx, scope, &graph)
	})
	return graph, err
}

type CanvasAttemptSnapshot struct {
	Attempt model.CanvasGenerationAttempt  `json:"attempt"`
	Outputs []model.CanvasGenerationOutput `json:"outputs"`
}

func GetCanvasAttempt(scope CanvasGraphScope, id string) (CanvasAttemptSnapshot, error) {
	db, err := DB()
	if err != nil {
		return CanvasAttemptSnapshot{}, err
	}
	return getCanvasAttempt(db, scope, id)
}

func getCanvasAttempt(db *gorm.DB, scope CanvasGraphScope, id string) (CanvasAttemptSnapshot, error) {
	snapshot := CanvasAttemptSnapshot{Outputs: []model.CanvasGenerationOutput{}}
	if scope.UserID == "" || scope.ProjectID == "" || id == "" {
		return snapshot, errors.New("任务查询参数无效")
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := canvasGraphProject(tx, scope); err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND project_id = ? AND id = ?", scope.UserID, scope.ProjectID, id).
			First(&snapshot.Attempt).Error; err != nil {
			return err
		}
		return tx.Where("attempt_id = ?", snapshot.Attempt.ID).Order("role, ordinal").Find(&snapshot.Outputs).Error
	}, canvasGraphReadOptions())
	return snapshot, err
}

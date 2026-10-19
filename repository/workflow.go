package repository

import (
	"context"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ListCreativeWorkflows(ctx context.Context, userID string) ([]model.CreativeWorkflow, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	var workflows []model.CreativeWorkflow
	err = db.Where("(scope = ? OR owner_user_id = ?)", "public", userID).Order("updated_at DESC").Find(&workflows).Error
	return workflows, err
}

// GetCreativeWorkflow includes tombstones so callers can authorize before reporting deletion.
func GetCreativeWorkflow(ctx context.Context, id string) (model.CreativeWorkflow, bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.CreativeWorkflow{}, false, err
	}
	var workflow model.CreativeWorkflow
	err = db.Unscoped().First(&workflow, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.CreativeWorkflow{}, false, nil
		}
		return model.CreativeWorkflow{}, false, err
	}
	return workflow, true, nil
}

func SaveCreativeWorkflow(ctx context.Context, workflow model.CreativeWorkflow) (model.CreativeWorkflow, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return workflow, err
	}
	workflow.DeletedAt = gorm.DeletedAt{}
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing model.CreativeWorkflow
		err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, "id = ?", workflow.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&workflow).Error
		}
		if err != nil {
			return err
		}
		if existing.OwnerUserID != workflow.OwnerUserID {
			return errors.New("只能编辑自己的工作流")
		}
		if existing.DeletedAt.Valid {
			return BusinessRevisionConflict(ctx, true)
		}
		return tx.Model(&model.CreativeWorkflow{}).Where("id = ? AND owner_user_id = ?", workflow.ID, workflow.OwnerUserID).
			Select("*").Omit("id", "owner_user_id", "deleted_at").Updates(&workflow).Error
	})
	return workflow, err
}

func DeleteCreativeWorkflow(ctx context.Context, id string) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return db.Delete(&model.CreativeWorkflow{}, "id = ?", id).Error
}

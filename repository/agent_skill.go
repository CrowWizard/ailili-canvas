package repository

import (
	"context"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ListAgentSkills(ctx context.Context, source model.AgentSkillSource, owner string, enabledOnly bool) ([]model.AgentSkill, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Where("source = ?", source)
	if source == model.AgentSkillSourceUser {
		tx = tx.Where("owner_user_id = ?", owner)
	}
	if enabledOnly {
		tx = tx.Where("enabled = ?", true)
	}
	var items []model.AgentSkill
	err = tx.Order("sort asc, updated_at desc").Find(&items).Error
	return items, err
}

// GetAgentSkill includes tombstones so callers can authorize before reporting deletion.
func GetAgentSkill(ctx context.Context, id string) (model.AgentSkill, bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.AgentSkill{}, false, err
	}
	var item model.AgentSkill
	err = db.Unscoped().First(&item, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return item, false, nil
	}
	return item, err == nil, err
}

func ListAgentSkillFiles(ctx context.Context, id string) ([]model.AgentSkillFile, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	var files []model.AgentSkillFile
	err = db.Where("skill_id = ? AND skill_id IN (?)", id, db.Model(&model.AgentSkill{}).Select("id").Where("id = ?", id)).Order("sort asc, path asc").Find(&files).Error
	return files, err
}

func GetAgentSkillFile(ctx context.Context, id, filePath string) (model.AgentSkillFile, bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.AgentSkillFile{}, false, err
	}
	var file model.AgentSkillFile
	err = db.Where("skill_id = ? AND path = ? AND skill_id IN (?)", id, filePath, db.Model(&model.AgentSkill{}).Select("id").Where("id = ?", id)).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return file, false, nil
	}
	return file, err == nil, err
}

func SaveAgentSkill(ctx context.Context, item model.AgentSkill, files []model.AgentSkillFile) (model.AgentSkill, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return item, err
	}
	item.DeletedAt = gorm.DeletedAt{}
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing model.AgentSkill
		err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, "id = ?", item.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		} else {
			if err != nil {
				return err
			}
			if existing.Source != item.Source || existing.OwnerUserID != item.OwnerUserID {
				return errors.New("Skill 不存在")
			}
			if existing.DeletedAt.Valid {
				return BusinessRevisionConflict(ctx, true)
			}
			if err := tx.Model(&model.AgentSkill{}).Where("id = ? AND source = ? AND owner_user_id = ?", item.ID, item.Source, item.OwnerUserID).
				Select("*").Omit("id", "source", "owner_user_id", "deleted_at").Updates(&item).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("skill_id = ?", item.ID).Delete(&model.AgentSkillFile{}).Error; err != nil {
			return err
		}
		for i := range files {
			if err := tx.Create(&files[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return item, err
}

func DeleteAgentSkill(ctx context.Context, id string) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&model.AgentSkill{}, "id = ?", id).Error; err != nil {
			return err
		}
		return tx.Where("skill_id = ?", id).Delete(&model.AgentSkillFile{}).Error
	})
}

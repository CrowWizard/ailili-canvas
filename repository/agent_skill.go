package repository

import (
	"errors"
	"github.com/tigerowo/infinite-canvas/model"
	"gorm.io/gorm"
)

func ListAgentSkills(source model.AgentSkillSource, owner string, enabledOnly bool) ([]model.AgentSkill, error) {
	db, err := DB()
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

func GetAgentSkill(id string) (model.AgentSkill, bool, error) {
	db, err := DB()
	if err != nil {
		return model.AgentSkill{}, false, err
	}
	var item model.AgentSkill
	err = db.First(&item, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return item, false, nil
	}
	return item, err == nil, err
}

func ListAgentSkillFiles(id string) ([]model.AgentSkillFile, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var files []model.AgentSkillFile
	err = db.Where("skill_id = ?", id).Order("sort asc, path asc").Find(&files).Error
	return files, err
}

func GetAgentSkillFile(id, filePath string) (model.AgentSkillFile, bool, error) {
	db, err := DB()
	if err != nil {
		return model.AgentSkillFile{}, false, err
	}
	var file model.AgentSkillFile
	err = db.Where("skill_id = ? AND path = ?", id, filePath).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return file, false, nil
	}
	return file, err == nil, err
}

func SaveAgentSkill(item model.AgentSkill, files []model.AgentSkillFile) (model.AgentSkill, error) {
	db, err := DB()
	if err != nil {
		return item, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&item).Error; err != nil {
			return err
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

func DeleteAgentSkill(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("skill_id = ?", id).Delete(&model.AgentSkillFile{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.AgentSkill{}, "id = ?", id).Error
	})
}

package repository

import (
	"errors"

	"github.com/CrowWizard/ailili-canvas/model"
	"gorm.io/gorm"
)

func ListAIModels() ([]model.AIModel, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var models []model.AIModel
	err = db.Order("sort_order ASC, model_id ASC").Find(&models).Error
	return models, err
}

func GetAIModel(id string) (model.AIModel, bool, error) {
	db, err := DB()
	if err != nil {
		return model.AIModel{}, false, err
	}
	var aiModel model.AIModel
	err = db.First(&aiModel, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.AIModel{}, false, nil
	}
	return aiModel, err == nil, err
}

func SaveAIModel(aiModel model.AIModel) (model.AIModel, error) {
	db, err := DB()
	if err != nil {
		return aiModel, err
	}
	return aiModel, db.Save(&aiModel).Error
}

func DeleteAIModel(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("ai_model_id = ?", id).Delete(&model.UserAIModel{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.AIModel{}, "id = ?", id).Error
	})
}

func ListUserAIModelPermissions(userID string) ([]model.UserAIModel, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var permissions []model.UserAIModel
	err = db.Where("user_id = ?", userID).Find(&permissions).Error
	return permissions, err
}

func SaveUserAIModelPermission(permission model.UserAIModel) (model.UserAIModel, error) {
	db, err := DB()
	if err != nil {
		return permission, err
	}
	var existing model.UserAIModel
	err = db.Where("user_id = ? AND ai_model_id = ?", permission.UserID, permission.AIModelID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return permission, db.Create(&permission).Error
	}
	if err != nil {
		return permission, err
	}
	permission.ID = existing.ID
	permission.CreatedAt = existing.CreatedAt
	return permission, db.Save(&permission).Error
}

func ListUserAIModels(userID string, role model.UserRole, modelType string) ([]model.AIModel, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	query := db.Model(&model.AIModel{}).Where("ai_models.enabled = ?", true)
	if modelType != "" {
		query = query.Where("ai_models.model_type = ?", modelType)
	}
	if role != model.UserRoleAdmin {
		query = query.Joins("JOIN user_ai_models ON user_ai_models.ai_model_id = ai_models.id").Where("user_ai_models.user_id = ? AND user_ai_models.is_enabled = ?", userID, true)
	}
	var models []model.AIModel
	err = query.Order("ai_models.sort_order ASC, ai_models.model_id ASC").Find(&models).Error
	return models, err
}

func GetAIModelByModelID(modelID string) (model.AIModel, bool, error) {
	db, err := DB()
	if err != nil {
		return model.AIModel{}, false, err
	}
	var aiModel model.AIModel
	err = db.First(&aiModel, "model_id = ?", modelID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.AIModel{}, false, nil
	}
	return aiModel, err == nil, err
}

func GetUserDefaultModelID(userID string, modelType model.AIModelType) (string, bool, error) {
	db, err := DB()
	if err != nil {
		return "", false, err
	}
	column := defaultModelColumn(modelType)
	if column == "" {
		return "", false, nil
	}
	var modelID string
	err = db.Model(&model.UserAIModel{}).
		Select("ai_models.model_id").
		Joins("JOIN ai_models ON ai_models.id = user_ai_models.ai_model_id").
		Where("user_ai_models.user_id = ? AND user_ai_models.is_enabled = ? AND ai_models.enabled = ? AND ai_models.model_type = ? AND user_ai_models."+column+" = ?", userID, true, true, modelType, true).
		Limit(1).
		Scan(&modelID).Error
	return modelID, modelID != "", err
}

func SetUserAIModelDefault(userID, aiModelID string, modelType model.AIModelType) error {
	db, err := DB()
	if err != nil {
		return err
	}
	column := defaultModelColumn(modelType)
	if column == "" {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var permission model.UserAIModel
		if err := tx.Joins("JOIN ai_models ON ai_models.id = user_ai_models.ai_model_id").Where("user_ai_models.user_id = ? AND user_ai_models.ai_model_id = ? AND user_ai_models.is_enabled = ? AND ai_models.enabled = ? AND ai_models.model_type = ?", userID, aiModelID, true, true, modelType).First(&permission).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.UserAIModel{}).Where("user_id = ?", userID).Update(column, false).Error; err != nil {
			return err
		}
		return tx.Model(&model.UserAIModel{}).Where("id = ?", permission.ID).Update(column, true).Error
	})
}

func defaultModelColumn(modelType model.AIModelType) string {
	switch modelType {
	case model.AIModelTypeText:
		return "is_default_text"
	case model.AIModelTypeImage:
		return "is_default_image"
	case model.AIModelTypeVideo:
		return "is_default_video"
	case model.AIModelTypeAudio:
		return "is_default_audio"
	default:
		return ""
	}
}

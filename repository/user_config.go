package repository

import (
	"errors"
	"time"

	"github.com/CrowWizard/ailili-canvas/model"
	"gorm.io/gorm"
)

func userConfigTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func GetUserConfig(userID string) (model.UserConfig, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserConfig{}, false, err
	}

	var config model.UserConfig
	err = db.First(&config, "user_id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserConfig{}, false, nil
	}
	if err != nil {
		return model.UserConfig{}, false, err
	}
	return config, true, nil
}

func SaveUserConfig(config model.UserConfig) (model.UserConfig, error) {
	db, err := DB()
	if err != nil {
		return config, err
	}

	config.UpdatedAt = userConfigTimestamp()
	return config, db.Save(&config).Error
}

func GetUserDefaultTextModelID(userID string) (string, bool, error) {
	db, err := DB()
	if err != nil {
		return "", false, err
	}
	var modelID string
	err = db.Model(&model.UserAIModel{}).
		Select("ai_models.model_id").
		Joins("JOIN ai_models ON ai_models.id = user_ai_models.ai_model_id").
		Where("user_ai_models.user_id = ? AND user_ai_models.is_enabled = ? AND user_ai_models.is_default_text = ?", userID, true, true).
		Limit(1).Scan(&modelID).Error
	return modelID, modelID != "", err
}

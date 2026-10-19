package repository

import (
	"context"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

func ListEnabledAIModels(modelType string) ([]model.AIModel, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	query := db.Model(&model.AIModel{}).Where("ai_models.enabled = ?", true)
	if modelType != "" {
		query = query.Where("ai_models.model_type = ?", modelType)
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

// GetAIModelTypes reads only catalog identity and type for the requested models.
func GetAIModelTypes(modelIDs []string) (map[string]model.AIModelType, error) {
	if len(modelIDs) == 0 {
		return map[string]model.AIModelType{}, nil
	}
	db, err := DB()
	if err != nil {
		return nil, err
	}
	return getAIModelTypes(db, modelIDs)
}

func getAIModelTypes(db *gorm.DB, modelIDs []string) (map[string]model.AIModelType, error) {
	var rows []struct {
		ModelID   string
		ModelType model.AIModelType
	}
	if err := db.Model(&model.AIModel{}).Select("model_id", "model_type").Where("model_id IN ?", modelIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	types := make(map[string]model.AIModelType, len(rows))
	for _, row := range rows {
		types[row.ModelID] = row.ModelType
	}
	return types, nil
}

func GetUserDefaultModelID(ctx context.Context, userID string, modelType model.AIModelType) (string, bool, error) {
	db, err := DBContext(ctx)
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
		Where("user_ai_models.user_id = ? AND ai_models.enabled = ? AND ai_models.model_type = ? AND user_ai_models."+column+" = ?", userID, true, modelType, true).
		Limit(1).
		Scan(&modelID).Error
	return modelID, modelID != "", err
}

func SetUserAIModelDefault(ctx context.Context, preference model.UserAIModel, modelType model.AIModelType) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	column := defaultModelColumn(modelType)
	if column == "" {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.UserAIModel{}).Where("user_id = ?", preference.UserID).Update(column, false).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "ai_model_id"}},
			DoUpdates: clause.Assignments(map[string]any{column: true, "updated_at": preference.UpdatedAt}),
		}).Create(&preference).Error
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

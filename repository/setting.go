package repository

import (
	"database/sql"
	"encoding/json"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetSettings reads a consistent public configuration and the private JSON row.
func GetSettings() (model.Settings, error) {
	db, err := DB()
	if err != nil {
		return model.Settings{}, err
	}
	return getSettings(db)
}

func getSettings(db *gorm.DB) (model.Settings, error) {
	result := model.Settings{}
	err := db.Transaction(func(tx *gorm.DB) error {
		var item model.Setting
		if err := tx.Where("key = ?", model.SettingKeyPrivate).Limit(1).Find(&item).Error; err != nil {
			return err
		}
		if len(item.Value) > 0 {
			if err := json.Unmarshal(item.Value, &result.Private); err != nil {
				return err
			}
		}
		var err error
		result.Public, err = readPublicSettings(tx)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}

func readPublicSettings(tx *gorm.DB) (model.PublicSetting, error) {
	var config model.PublicConfig
	var options []model.PublicModelOption
	var prices []model.ModelPrice
	var images []model.ImagePriceTier
	var videos []model.VideoPriceTier
	if err := tx.Where("id = ?", 1).Find(&config).Error; err != nil {
		return model.PublicSetting{}, err
	}
	for _, query := range []struct {
		rows  any
		order string
	}{{&options, "position, model"}, {&prices, "position, model"}, {&images, "model, position"}, {&videos, "model, position"}} {
		if err := tx.Order(query.order).Find(query.rows).Error; err != nil {
			return model.PublicSetting{}, err
		}
	}
	channel := model.PublicModelChannelSetting{
		DefaultModel: config.DefaultModel, DefaultImageModel: config.DefaultImageModel,
		DefaultVideoModel: config.DefaultVideoModel, DefaultTextModel: config.DefaultTextModel,
		SystemPrompt: config.SystemPrompt, AllowCustomChannel: config.AllowCustomChannel,
		AllowUserRemoteChannel: config.AllowUserRemoteChannel,
		AvailableModels:        make([]string, 0, len(options)), ModelCosts: make([]model.ModelCost, 0, len(prices)),
		SystemPrompts: model.SystemPromptSetting{Image: config.ImageSystemPrompt, Video: config.VideoSystemPrompt,
			Text: config.TextSystemPrompt, Workflow: config.WorkflowSystemPrompt, WorkflowAgent: config.WorkflowAgentPrompt},
	}
	for _, option := range options {
		channel.AvailableModels = append(channel.AvailableModels, option.Model)
	}
	imageRules := make(map[string][]model.ImagePriceRule)
	for _, rule := range images {
		imageRules[rule.Model] = append(imageRules[rule.Model], model.ImagePriceRule{Size: rule.Size, Quality: rule.Quality, Credits: rule.Credits})
	}
	videoRules := make(map[string][]model.VideoPriceRule)
	for _, rule := range videos {
		videoRules[rule.Model] = append(videoRules[rule.Model], model.VideoPriceRule{Size: rule.Size, Audio: rule.Audio, Credits: rule.Credits})
	}
	for _, row := range prices {
		price := model.ModelCost{Model: row.Model, Type: row.Type, ReserveCredits: row.ReserveCredits}
		switch row.Type {
		case model.AIModelTypeText:
			price.Text = &model.TextModelPrice{InputCredits: row.InputCredits, OutputCredits: row.OutputCredits, CachedInputCredits: row.CachedInputCredits}
		case model.AIModelTypeImage:
			price.Image = &model.ImageModelPrice{Rules: imageRules[row.Model]}
		case model.AIModelTypeVideo:
			price.Video = &model.VideoModelPrice{Unit: row.VideoUnit, TokenField: row.VideoTokenField, Rules: videoRules[row.Model]}
		case model.AIModelTypeAudio:
			price.Audio = &model.RequestModelPrice{Credits: row.AudioCredits}
		}
		channel.ModelCosts = append(channel.ModelCosts, price)
	}
	return model.PublicSetting{
		ModelChannel: channel, Auth: model.PublicAuthSetting{AllowRegister: config.AllowRegister},
		Storage: model.PublicStorageSetting{Mode: config.StorageMode, AllowUserProvider: config.AllowUserProvider,
			AllowUserGlobalProvider: config.AllowUserGlobalProvider, VideoReferenceInputMode: config.VideoReferenceInputMode},
	}, nil
}

// SavePrivateSettings updates only the private configuration row.
func SavePrivateSettings(settings model.PrivateSetting, now string) (model.PrivateSetting, error) {
	db, err := DB()
	if err != nil {
		return settings, err
	}
	return settings, savePrivateSettings(db, settings, now)
}

func savePrivateSettings(db *gorm.DB, settings model.PrivateSetting, now string) error {
	value, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	item := model.Setting{Key: model.SettingKeyPrivate, Value: value, CreatedAt: now, UpdatedAt: now}
	return db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&item).Error
}

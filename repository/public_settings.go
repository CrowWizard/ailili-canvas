package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func GetPublicAuthSettings() (model.PublicAuthSetting, error) {
	db, err := DB()
	if err != nil {
		return model.PublicAuthSetting{}, err
	}
	var settings model.PublicAuthSetting
	err = db.Model(&model.PublicConfig{}).Select("allow_register").Where("id = ?", 1).Find(&settings).Error
	return settings, err
}

func SavePublicSettingsGroup(group model.PublicSettingsGroup, settings model.PublicSetting, now string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return savePublicSettingsGroup(db, group, settings, now)
}

func savePublicSettingsGroup(db *gorm.DB, group model.PublicSettingsGroup, settings model.PublicSetting, now string) error {
	channel := settings.ModelChannel
	fields := map[string]any{"updated_at": now}
	switch group {
	case model.PublicSettingsModels:
		fields["default_model"], fields["default_image_model"] = channel.DefaultModel, channel.DefaultImageModel
		fields["default_video_model"], fields["default_text_model"] = channel.DefaultVideoModel, channel.DefaultTextModel
		fields["default_audio_model"] = channel.DefaultAudioModel
	case model.PublicSettingsPricing:
	case model.PublicSettingsPrompts:
		fields["system_prompt"], fields["image_system_prompt"] = channel.SystemPrompt, channel.SystemPrompts.Image
		fields["video_system_prompt"], fields["text_system_prompt"] = channel.SystemPrompts.Video, channel.SystemPrompts.Text
		fields["workflow_system_prompt"], fields["workflow_agent_prompt"] = channel.SystemPrompts.Workflow, channel.SystemPrompts.WorkflowAgent
	case model.PublicSettingsAccess:
		fields["allow_register"], fields["allow_custom_channel"] = settings.Auth.AllowRegister, channel.AllowCustomChannel
	default:
		return errors.New("未知公开配置分组")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// Lock the singleton before replacing child rows; never write another group's columns.
		row := model.PublicConfig{ID: 1, CreatedAt: now, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Model(&row).Updates(fields).Error; err != nil {
			return err
		}
		if group == model.PublicSettingsModels {
			if err := tx.Where("1 = 1").Delete(&model.PublicModelOption{}).Error; err != nil {
				return err
			}
			options := make([]model.PublicModelOption, 0, len(channel.AvailableModels))
			for i, name := range channel.AvailableModels {
				options = append(options, model.PublicModelOption{Model: name, Position: i})
			}
			if len(options) > 0 {
				return tx.Create(options).Error
			}
		}
		if group != model.PublicSettingsPricing {
			return nil
		}
		for _, rows := range []any{&model.ImagePriceTier{}, &model.VideoPriceTier{}, &model.ModelPrice{}} {
			if err := tx.Where("1 = 1").Delete(rows).Error; err != nil {
				return err
			}
		}
		prices := make([]model.ModelPrice, 0, len(channel.ModelCosts))
		images := []model.ImagePriceTier{}
		videos := []model.VideoPriceTier{}
		for i, price := range channel.ModelCosts {
			row := model.ModelPrice{Model: price.Model, Type: price.Type, Position: i,
				ReserveCredits: price.ReserveCredits, UsageSource: price.UsageSource}
			if price.Text != nil {
				row.InputCredits, row.OutputCredits, row.CachedInputCredits = price.Text.InputCredits, price.Text.OutputCredits, price.Text.CachedInputCredits
			}
			if price.Audio != nil {
				row.AudioCredits = price.Audio.Credits
			}
			if price.Image != nil {
				row.ImageUnit = price.Image.Unit
				for j, rule := range price.Image.Rules {
					images = append(images, model.ImagePriceTier{Model: price.Model, Size: rule.Size, Quality: rule.Quality, Credits: rule.Credits, Position: j})
				}
			}
			if price.Video != nil {
				row.VideoUnit, row.VideoTokenField = price.Video.Unit, price.Video.TokenField
				for j, rule := range price.Video.Rules {
					refVideo := rule.RefVideo
					if refVideo == "" {
						refVideo = "any"
					}
					videos = append(videos, model.VideoPriceTier{Model: price.Model, Size: rule.Size, Audio: rule.Audio, RefVideo: refVideo, Credits: rule.Credits, Position: j})
				}
			}
			prices = append(prices, row)
		}
		for _, batch := range []struct {
			rows  any
			count int
		}{{prices, len(prices)}, {images, len(images)}, {videos, len(videos)}} {
			if batch.count > 0 {
				if err := tx.Create(batch.rows).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

package service

import (
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type ModelDirectory struct {
	Text  []model.AIModel `json:"text"`
	Image []model.AIModel `json:"image"`
	Video []model.AIModel `json:"video"`
	Audio []model.AIModel `json:"audio"`
}

func ListModelsForUser(user model.AuthUser, modelType string) (any, error) {
	modelType = strings.TrimSpace(modelType)
	if modelType != "" && modelType != string(model.AIModelTypeText) && modelType != string(model.AIModelTypeImage) && modelType != string(model.AIModelTypeVideo) && modelType != string(model.AIModelTypeAudio) {
		return nil, errors.New("模型类型无效")
	}
	if modelType != "" {
		models, err := repository.ListEnabledAIModels(modelType)
		if err != nil {
			return nil, err
		}
		models = filterUserModels(user, models)
		if modelType == string(model.AIModelTypeVideo) {
			return decorateWangpaiVideoModels(models)
		}
		return models, nil
	}
	result := ModelDirectory{}
	var err error
	if result.Text, err = repository.ListEnabledAIModels(string(model.AIModelTypeText)); err != nil {
		return nil, err
	}
	if result.Image, err = repository.ListEnabledAIModels(string(model.AIModelTypeImage)); err != nil {
		return nil, err
	}
	if result.Video, err = repository.ListEnabledAIModels(string(model.AIModelTypeVideo)); err != nil {
		return nil, err
	}
	if result.Audio, err = repository.ListEnabledAIModels(string(model.AIModelTypeAudio)); err != nil {
		return nil, err
	}
	result.Text = filterUserModels(user, result.Text)
	result.Image = filterUserModels(user, result.Image)
	result.Video = filterUserModels(user, result.Video)
	if result.Video, err = decorateWangpaiVideoModels(result.Video); err != nil {
		return nil, err
	}
	result.Audio = filterUserModels(user, result.Audio)
	return result, nil
}

func filterUserModels(user model.AuthUser, models []model.AIModel) []model.AIModel {
	if user.Role == model.UserRoleAdmin || user.VIPExpiresAtActive() {
		return models
	}
	filtered := make([]model.AIModel, 0, len(models))
	for _, aiModel := range models {
		if !aiModel.VIPOnly {
			filtered = append(filtered, aiModel)
		}
	}
	return filtered
}

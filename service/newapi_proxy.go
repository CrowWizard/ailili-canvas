package service

import (
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

// PlatformModelChannel returns a shared, server-side model channel configured by an administrator.
func PlatformModelChannel(user model.AuthUser, modelName string) (model.ModelChannel, error) {
	aiModel, err := ValidatePlatformModel(user, modelName)
	if err != nil {
		return model.ModelChannel{}, err
	}
	return SelectModelChannel(aiModel.ModelID)
}

// ValidatePlatformModel returns an enabled global model available to a signed-in user.
func ValidatePlatformModel(user model.AuthUser, modelName string) (model.AIModel, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return model.AIModel{}, errors.New("请先登录")
	}
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return model.AIModel{}, errors.New("缺少模型名称")
	}
	aiModel, exists, err := repository.GetAIModelByModelID(modelName)
	if err != nil {
		return model.AIModel{}, err
	}
	if !exists || !aiModel.Enabled {
		return model.AIModel{}, errors.New("模型不可用")
	}
	if aiModel.VIPOnly && user.Role != model.UserRoleAdmin && !user.VIPExpiresAtActive() {
		return model.AIModel{}, errors.New("该模型仅限 VIP 用户使用")
	}
	return aiModel, nil
}

package service

import (
	"errors"
	"strings"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

// PlatformModelChannel returns a shared, server-side model channel configured by an administrator.
func PlatformModelChannel(user model.AuthUser, modelName string) (model.ModelChannel, error) {
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return model.ModelChannel{}, errors.New("缺少模型名称")
	}
	models, err := repository.ListUserAIModels(user.ID, user.Role, "")
	if err != nil {
		return model.ModelChannel{}, err
	}
	for _, item := range models {
		if item.ModelID == modelName {
			return SelectModelChannel(modelName)
		}
	}
	return model.ModelChannel{}, errors.New("模型不可用")
}

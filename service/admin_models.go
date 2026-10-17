package service

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func AdminAIModels() ([]model.AIModel, error) {
	return repository.ListAIModels()
}

func SaveAdminAIModel(input model.AIModel) (model.AIModel, error) {
	input.ModelID = strings.TrimSpace(input.ModelID)
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.Provider = strings.TrimSpace(input.Provider)
	if input.ModelID == "" {
		return input, errors.New("模型 ID 不能为空")
	}
	switch input.ModelType {
	case model.AIModelTypeText, model.AIModelTypeImage, model.AIModelTypeVideo, model.AIModelTypeAudio:
	default:
		return input, errors.New("模型类型无效")
	}
	if input.ModelType == model.AIModelTypeText && input.ContextWindowTokens < 4096 {
		return input, safeMessageError{message: "文本模型的上下文窗口必须为不小于 4096 的整数"}
	}
	if input.Capabilities == "" {
		input.Capabilities = "{}"
	}
	var capabilities any
	if err := json.Unmarshal([]byte(input.Capabilities), &capabilities); err != nil {
		return input, errors.New("Capabilities 必须是有效 JSON")
	}
	storedModelID := ""
	if input.ID != "" {
		stored, exists, err := repository.GetAIModel(input.ID)
		if err != nil {
			return input, err
		}
		if !exists {
			return input, safeMessageError{message: "模型不存在"}
		}
		storedModelID = stored.ModelID
		input.CreatedAt = stored.CreatedAt
	}
	if input.ID == "" || input.ModelID != storedModelID {
		stored, exists, err := repository.GetAIModelByModelID(input.ModelID)
		if err != nil {
			return input, err
		}
		if exists && stored.ID != input.ID {
			return input, safeMessageError{message: "模型 ID 已存在"}
		}
	}
	current := time.Now().UTC().Format(time.RFC3339Nano)
	if input.ID == "" {
		input.ID = newID("ai_model")
		input.CreatedAt = current
	}
	input.UpdatedAt = current
	return repository.SaveAIModel(input)
}

func DeleteAdminAIModel(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("模型 ID 不能为空")
	}
	if _, ok, err := repository.GetAIModel(id); err != nil {
		return err
	} else if !ok {
		return errors.New("模型不存在")
	}
	return repository.DeleteAIModel(id)
}

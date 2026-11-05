package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"gorm.io/datatypes"
)

type UserConfigPayload struct {
	ModelConfig         json.RawMessage       `json:"modelConfig,omitempty"`
	StorageProvider     *UserStorageProviders `json:"storageProvider,omitempty"`
	SyncCapabilities    map[string]bool       `json:"syncCapabilities,omitempty"`
	GenerationOverrides map[string]bool       `json:"generationOverrides,omitempty"`
}

type StorageObjectProviderInput struct {
	Enabled         *bool  `json:"enabled,omitempty"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
	PublicBaseURL   string `json:"publicBaseUrl"`
	PathPrefix      string `json:"pathPrefix"`
	Username        string `json:"username"`
	Password        string `json:"password"`
}

type UserStorageProviders struct {
	S3     *StorageObjectProviderInput `json:"s3,omitempty"`
	WebDAV *StorageObjectProviderInput `json:"webdav,omitempty"`
}

type userModelConfigInput struct {
	LocalChannels []userLocalModelChannelInput `json:"localChannels"`
}

type userLocalModelChannelInput struct {
	ID       string   `json:"id"`
	Protocol string   `json:"protocol"`
	Name     string   `json:"name"`
	BaseURL  string   `json:"baseUrl"`
	APIKey   string   `json:"apiKey"`
	Models   []string `json:"models"`
}

func SelectUserLocalModelChannelForModel(userID string, modelName string, channelID string) (model.ModelChannel, error) {
	userID = strings.TrimSpace(userID)
	modelName = strings.TrimSpace(modelName)
	channelID = strings.TrimSpace(channelID)
	if userID == "" {
		return model.ModelChannel{}, errors.New("请先登录")
	}
	if modelName == "" {
		return model.ModelChannel{}, errors.New("缺少模型名称")
	}
	if channelID == "" {
		return model.ModelChannel{}, errors.New("缺少模型渠道")
	}
	config, ok, err := repository.GetUserConfig(context.Background(), userID)
	if err != nil {
		return model.ModelChannel{}, err
	}
	if !ok || strings.TrimSpace(config.ModelConfig) == "" {
		return model.ModelChannel{}, errors.New("本地渠道不存在")
	}
	var modelConfig userModelConfigInput
	if err := json.Unmarshal([]byte(config.ModelConfig), &modelConfig); err != nil {
		return model.ModelChannel{}, err
	}
	for _, channel := range modelConfig.LocalChannels {
		if strings.TrimSpace(channel.ID) != channelID {
			continue
		}
		baseURL := strings.TrimSpace(channel.BaseURL)
		apiKey := strings.TrimSpace(channel.APIKey)
		if baseURL == "" || apiKey == "" {
			return model.ModelChannel{}, errors.New("本地渠道配置不完整")
		}
		models := userLocalChannelModels(channel.Models)
		if len(models) > 0 && !userLocalChannelHasModel(models, modelName) {
			return model.ModelChannel{}, errors.New("本地渠道不支持该模型")
		}
		protocol := strings.ToLower(strings.TrimSpace(channel.Protocol))
		if protocol == "" {
			protocol = "openai"
		}
		return model.ModelChannel{
			ID:       channelID,
			Protocol: protocol,
			Name:     firstVideoTaskValue(strings.TrimSpace(channel.Name), "本地直连"),
			BaseURL:  baseURL,
			APIKey:   apiKey,
			Models:   models,
			Weight:   1,
			Timeout:  600,
			Enabled:  true,
		}, nil
	}
	return model.ModelChannel{}, errors.New("本地渠道不存在")
}

func userLocalChannelModels(models []string) []string {
	result := make([]string, 0, len(models))
	seen := map[string]bool{}
	for _, item := range models {
		modelName := strings.TrimSpace(item)
		if modelName == "" || seen[modelName] {
			continue
		}
		result = append(result, modelName)
		seen[modelName] = true
	}
	return result
}

func userLocalChannelHasModel(models []string, modelName string) bool {
	for _, item := range models {
		if strings.EqualFold(strings.TrimSpace(item), modelName) {
			return true
		}
	}
	return false
}

func CurrentUserConfig(ctx context.Context) (UserConfigPayload, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return UserConfigPayload{}, errors.New("请先登录")
	}
	config, ok, err := repository.GetUserConfig(ctx, user.ID)
	if err != nil {
		return UserConfigPayload{}, err
	}
	result := UserConfigPayload{
		GenerationOverrides: map[string]bool{"audioModel": false},
		SyncCapabilities:    map[string]bool{"userData": true, "workflows": true, "assets": true},
	}
	if !ok {
		return result, nil
	}
	if strings.TrimSpace(config.ModelConfig) != "" {
		result.ModelConfig = sanitizeUserModelConfig(json.RawMessage(config.ModelConfig))
	}
	if len(config.GenerationOptions) > 0 {
		result.ModelConfig = mergeUserModelConfig(result.ModelConfig, config.GenerationOptions)
	}
	result.ModelConfig = mergeUserChannelIDs(result.ModelConfig, config)
	result.ModelConfig = mergeUserDefaultModels(ctx, user.ID, result.ModelConfig)
	result.GenerationOverrides = userGenerationOverrides(string(result.ModelConfig), config.GenerationOptions)
	if strings.TrimSpace(config.StorageProvider) != "" {
		providers := readUserStorageProviders(config.StorageProvider)
		var syncFlags struct {
			SyncStorageConfig       bool `json:"syncStorageConfig"`
			SyncWebDAVStorageConfig bool `json:"syncWebDAVStorageConfig"`
		}
		_ = json.Unmarshal(result.ModelConfig, &syncFlags)
		if !syncFlags.SyncStorageConfig {
			providers.S3 = nil
		}
		if !syncFlags.SyncWebDAVStorageConfig {
			providers.WebDAV = nil
		}
		if providers.S3 != nil || providers.WebDAV != nil {
			result.StorageProvider = &providers
		}
	}
	return result, nil
}

func userGenerationOverrides(modelConfig string, options []byte) map[string]bool {
	result := map[string]bool{"audioModel": false}
	for _, raw := range [][]byte{[]byte(modelConfig), options} {
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			continue
		}
		if _, exists := values["audioModel"]; exists {
			result["audioModel"] = true
		}
	}
	return result
}

func sanitizeUserModelConfig(raw json.RawMessage) json.RawMessage {
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return raw
	}
	for _, key := range []string{
		"baseUrl", "apiKey", "localChannels", "publicChannels",
		"activeChannelId", "imageChannelId", "videoChannelId", "textChannelId", "audioChannelId",
		"textModel", "imageModel", "videoModel", "audioModel",
	} {
		delete(config, key)
	}
	cleaned, err := json.Marshal(config)
	if err != nil {
		return raw
	}
	return cleaned
}

func mergeUserDefaultModels(ctx context.Context, userID string, raw json.RawMessage) json.RawMessage {
	var values map[string]any
	if json.Unmarshal(raw, &values) != nil {
		values = map[string]any{}
	}
	for _, item := range []struct {
		key       string
		modelType model.AIModelType
	}{
		{"textModel", model.AIModelTypeText},
		{"imageModel", model.AIModelTypeImage},
		{"videoModel", model.AIModelTypeVideo},
		{"audioModel", model.AIModelTypeAudio},
	} {
		if modelID, ok, err := repository.GetUserDefaultModelID(ctx, userID, item.modelType); err == nil && ok {
			values[item.key] = modelID
		}
	}
	merged, err := json.Marshal(values)
	if err != nil {
		return raw
	}
	return merged
}

func syncUserDefaultModels(ctx context.Context, userID string, raw json.RawMessage) error {
	var values map[string]any
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil
	}
	for _, item := range []struct {
		key       string
		modelType model.AIModelType
	}{
		{"textModel", model.AIModelTypeText},
		{"imageModel", model.AIModelTypeImage},
		{"videoModel", model.AIModelTypeVideo},
		{"audioModel", model.AIModelTypeAudio},
	} {
		value, _ := values[item.key].(string)
		modelID := strings.TrimSpace(value)
		if modelID == "" {
			continue
		}
		aiModel, exists, err := repository.GetAIModelByModelID(modelID)
		if err != nil {
			return err
		}
		if !exists || !aiModel.Enabled || aiModel.ModelType != item.modelType {
			return safeMessageError{message: "默认模型不可用或类型不匹配"}
		}
		current := now()
		preference := model.UserAIModel{
			ID: newID("user_model"), UserID: userID, AIModelID: aiModel.ID,
			IsDefaultText: item.modelType == model.AIModelTypeText, IsDefaultImage: item.modelType == model.AIModelTypeImage,
			IsDefaultVideo: item.modelType == model.AIModelTypeVideo, IsDefaultAudio: item.modelType == model.AIModelTypeAudio,
			CreatedAt: current, UpdatedAt: current,
		}
		if err := repository.SetUserAIModelDefault(ctx, preference, item.modelType); err != nil {
			return err
		}
	}
	return nil
}

func splitUserModelConfig(raw json.RawMessage) (json.RawMessage, map[string]string) {
	var config map[string]any
	if json.Unmarshal(raw, &config) != nil {
		return sanitizeUserModelConfig(raw), map[string]string{}
	}
	channels := make(map[string]string, 5)
	for _, key := range []string{"activeChannelId", "imageChannelId", "videoChannelId", "textChannelId", "audioChannelId"} {
		if value, ok := config[key].(string); ok {
			channels[key] = value
		}
	}
	return sanitizeUserModelConfig(raw), channels
}

func mergeUserModelConfig(base json.RawMessage, options []byte) json.RawMessage {
	var target map[string]any
	var source map[string]any
	if json.Unmarshal(base, &target) != nil {
		target = map[string]any{}
	}
	if json.Unmarshal(options, &source) != nil {
		return base
	}
	for key, value := range source {
		target[key] = value
	}
	merged, err := json.Marshal(target)
	if err != nil {
		return base
	}
	return merged
}

func mergeUserChannelIDs(raw json.RawMessage, config model.UserConfig) json.RawMessage {
	var values map[string]any
	if json.Unmarshal(raw, &values) != nil {
		values = map[string]any{}
	}
	for key, value := range map[string]string{
		"activeChannelId": config.ActiveChannelID,
		"imageChannelId":  config.ImageChannelID,
		"videoChannelId":  config.VideoChannelID,
		"textChannelId":   config.TextChannelID,
		"audioChannelId":  config.AudioChannelID,
	} {
		if value != "" {
			values[key] = value
		}
	}
	merged, err := json.Marshal(values)
	if err != nil {
		return raw
	}
	return merged
}

func readUserStorageProviders(raw string) UserStorageProviders {
	var providers UserStorageProviders
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &providers)
	}
	return providers
}

func SaveCurrentUserModelConfig(ctx context.Context, raw json.RawMessage) (UserConfigPayload, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return UserConfigPayload{}, errors.New("请先登录")
	}
	config, _, err := repository.GetUserConfig(ctx, user.ID)
	if err != nil {
		return UserConfigPayload{}, err
	}
	current := now()
	if config.UserID == "" {
		config.UserID = user.ID
		config.CreatedAt = current
	}
	if err := syncUserDefaultModels(ctx, user.ID, raw); err != nil {
		return UserConfigPayload{}, err
	}
	cleaned, channels := splitUserModelConfig(raw)
	config.ModelConfig = ""
	config.GenerationOptions = datatypes.JSON(cleaned)
	config.ActiveChannelID = channels["activeChannelId"]
	config.ImageChannelID = channels["imageChannelId"]
	config.VideoChannelID = channels["videoChannelId"]
	config.TextChannelID = channels["textChannelId"]
	config.AudioChannelID = channels["audioChannelId"]
	config.UpdatedAt = current
	if _, err := repository.SaveUserConfig(ctx, config, []string{"model_config", "generation_options", "active_channel_id", "image_channel_id", "video_channel_id", "text_channel_id", "audio_channel_id"}); err != nil {
		return UserConfigPayload{}, err
	}
	return CurrentUserConfig(ctx)
}

func CurrentUserImageHistory(ctx context.Context) (json.RawMessage, error) {
	config, err := currentUserConfig(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(config.ImageHistory) == "" {
		return json.RawMessage(`{"logs":[],"categories":[]}`), nil
	}
	return json.RawMessage(config.ImageHistory), nil
}

func SaveCurrentUserImageHistory(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	config, err := saveCurrentUserConfigField(ctx, "image_history", func(config *model.UserConfig) {
		config.ImageHistory = string(raw)
	})
	if err != nil {
		return nil, err
	}
	if err := syncImageHistoryStorageRefs(ctx, config.UserID, raw); err != nil {
		return nil, err
	}
	return json.RawMessage(config.ImageHistory), nil
}

func CurrentUserAssetData(ctx context.Context) (json.RawMessage, error) {
	config, err := currentUserConfig(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(config.AssetData) == "" {
		return json.RawMessage(`{"assets":[]}`), nil
	}
	return json.RawMessage(config.AssetData), nil
}

func SaveCurrentUserAssetData(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	config, err := saveCurrentUserConfigField(ctx, "asset_data", func(config *model.UserConfig) {
		config.AssetData = string(raw)
	})
	if err != nil {
		return nil, err
	}
	if err := syncAssetStorageRefs(ctx, config.UserID, raw); err != nil {
		return nil, err
	}
	return json.RawMessage(config.AssetData), nil
}

func currentUserConfig(ctx context.Context) (model.UserConfig, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return model.UserConfig{}, errors.New("请先登录")
	}
	config, _, err := repository.GetUserConfig(ctx, user.ID)
	if err != nil {
		return model.UserConfig{}, err
	}
	if config.UserID == "" {
		config.UserID = user.ID
	}
	return config, nil
}

func saveCurrentUserConfigField(ctx context.Context, field string, patch func(config *model.UserConfig)) (model.UserConfig, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return model.UserConfig{}, errors.New("请先登录")
	}
	config, _, err := repository.GetUserConfig(ctx, user.ID)
	if err != nil {
		return model.UserConfig{}, err
	}
	current := now()
	if config.UserID == "" {
		config.UserID = user.ID
		config.CreatedAt = current
	}
	var previous string
	var key, resource string
	if field == "asset_data" {
		previous, key, resource = config.AssetData, "assets", "assets"
	} else {
		previous, key, resource = config.ImageHistory, "categories", "image-history/categories"
	}
	patch(&config)
	next := config.AssetData
	if field == "image_history" {
		next = config.ImageHistory
	}
	if err := repository.ProtectBusinessSnapshot(ctx, user.ID, resource, snapshotEntityIDs(previous, key), snapshotEntityIDs(next, key)); err != nil {
		return model.UserConfig{}, err
	}
	config.UpdatedAt = current
	return repository.SaveUserConfig(ctx, config, []string{field})
}

func snapshotEntityIDs(raw, key string) []string {
	var snapshot map[string][]struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(raw), &snapshot) != nil {
		return nil
	}
	ids := make([]string, 0, len(snapshot[key]))
	for _, item := range snapshot[key] {
		ids = append(ids, item.ID)
	}
	return ids
}

package service

import (
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func SavePublicModels(input model.PublicModelDefaults) (model.PublicModelDefaults, error) {
	saved, err := repository.GetSettings()
	if err != nil {
		return input, err
	}
	public := normalizePublicSettingWithChannels(model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{
		AvailableModels: input.AvailableModels, DefaultModel: input.DefaultModel, DefaultImageModel: input.DefaultImageModel,
		DefaultVideoModel: input.DefaultVideoModel, DefaultTextModel: input.DefaultTextModel, DefaultAudioModel: input.DefaultAudioModel,
	}}, normalizePrivateSetting(saved.Private).Channels)
	channel := public.ModelChannel
	result := model.PublicModelDefaults{AvailableModels: channel.AvailableModels, DefaultModel: channel.DefaultModel,
		DefaultImageModel: channel.DefaultImageModel, DefaultVideoModel: channel.DefaultVideoModel, DefaultTextModel: channel.DefaultTextModel, DefaultAudioModel: channel.DefaultAudioModel}
	return result, repository.SavePublicSettingsGroup(model.PublicSettingsModels, public, now())
}

func SavePublicPrices(prices []model.ModelCost) ([]model.ModelCost, error) {
	if prices == nil {
		return nil, safeMessageError{message: "请提交价格列表，清空请使用空数组"}
	}
	for i := range prices {
		prices[i] = normalizeModelPrice(prices[i])
	}
	if err := validateConfiguredModelPrices(prices); err != nil {
		return nil, err
	}
	public := model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{ModelCosts: prices}}
	return prices, repository.SavePublicSettingsGroup(model.PublicSettingsPricing, public, now())
}

func SavePublicPrompts(prompts model.SystemPromptSetting) (model.SystemPromptSetting, error) {
	public := normalizePublicSetting(model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{SystemPrompts: prompts}})
	public.ModelChannel.SystemPrompt = firstNonEmpty(public.ModelChannel.SystemPrompts.Image, public.ModelChannel.SystemPrompts.Text)
	return public.ModelChannel.SystemPrompts, repository.SavePublicSettingsGroup(model.PublicSettingsPrompts, public, now())
}

func SavePublicAccess(access model.PublicAccessSettings) (model.PublicAccessSettings, error) {
	if access.AllowRegister == nil || access.AllowCustomChannel == nil {
		return access, safeMessageError{message: "请完整填写注册与自定义渠道开关"}
	}
	public := model.PublicSetting{Auth: model.PublicAuthSetting{AllowRegister: access.AllowRegister}, ModelChannel: model.PublicModelChannelSetting{AllowCustomChannel: access.AllowCustomChannel}}
	return access, repository.SavePublicSettingsGroup(model.PublicSettingsAccess, public, now())
}

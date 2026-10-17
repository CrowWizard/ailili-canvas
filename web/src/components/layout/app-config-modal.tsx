"use client";

import { getErrorMessage } from "@/lib/error-message";
import { App, Button, Form, Input, Modal, Select } from "antd";
import { useEffect, useState } from "react";

import { GrokTtsVoiceSelect } from "@/components/grok-tts-voice-select";
import { ModelPicker } from "@/components/model-picker";
import { clearStorageConfigCache as clearFileStorageCache } from "@/services/file-storage";
import { clearStorageConfigCache as clearImageStorageCache } from "@/services/image-storage";
import { audioFormatOptions, audioVoiceOptions, glmTtsFormatOptions, glmTtsVoiceOptions, isGlmTtsModel, normalizeAudioSpeedValue, normalizeGlmTtsFormat, normalizeGlmTtsSpeed, normalizeGlmTtsVoice } from "@/lib/audio-generation";
import { grokTtsFormatOptions, grokTtsLanguageOptions, isGrokTtsConfig, normalizeGrokTtsFormat, normalizeGrokTtsLanguage, normalizeGrokTtsSpeed } from "@/lib/grok-tts";
import { isGeminiConfig, isGeminiTtsModel } from "@/lib/gemini";
import { geminiTtsVoiceOptions, normalizeGeminiTtsVoice } from "@/lib/gemini-tts";
import { isMimoPresetTtsModel, isMimoTtsModel, isMimoVoiceCloneModel, isMimoVoiceDesignModel, mimoTtsFormatOptions, mimoTtsVoiceOptions } from "@/lib/mimo-tts";
import { useConfigStore, useEffectiveConfig, type AiConfig, type ModelCapability } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { fetchUserConfig, syncUserModelConfig } from "@/services/api/user-config";
import { fetchModelDirectory } from "@/services/api/models";
import { describeModelPrice } from "@/lib/model-pricing";

type ModelGroup = {
    capability: ModelCapability;
    modelKey: "imageModel" | "videoModel" | "textModel" | "audioModel";
    channelKey: "imageChannelId" | "videoChannelId" | "textChannelId" | "audioChannelId";
    modelsKey: "imageModels" | "videoModels" | "textModels" | "audioModels";
    defaultLabel: string;
    optionsLabel: string;
};

const modelGroups: ModelGroup[] = [
    { capability: "image", modelKey: "imageModel", channelKey: "imageChannelId", modelsKey: "imageModels", defaultLabel: "默认生图模型", optionsLabel: "生图模型可选项" },
    { capability: "video", modelKey: "videoModel", channelKey: "videoChannelId", modelsKey: "videoModels", defaultLabel: "默认视频模型", optionsLabel: "视频模型可选项" },
    { capability: "text", modelKey: "textModel", channelKey: "textChannelId", modelsKey: "textModels", defaultLabel: "默认文本模型", optionsLabel: "文本模型可选项" },
    { capability: "audio", modelKey: "audioModel", channelKey: "audioChannelId", modelsKey: "audioModels", defaultLabel: "默认音频模型", optionsLabel: "音频模型可选项" },
];

export function AppConfigModal() {
    const { message } = App.useApp();
    const [savingConfig, setSavingConfig] = useState(false);
    const [loadingConfig, setLoadingConfig] = useState(false);
    const persistedConfig = useConfigStore((state) => state.config);
    const applyConfig = useConfigStore((state) => state.updateConfig);
    const [draft, setDraft] = useState<AiConfig | null>(null);
    const isConfigOpen = useConfigStore((state) => state.isConfigOpen);
    const shouldPromptContinue = useConfigStore((state) => state.shouldPromptContinue);
    const setConfigDialogOpen = useConfigStore((state) => state.setConfigDialogOpen);
    const clearPromptContinue = useConfigStore((state) => state.clearPromptContinue);
    const setModelDirectory = useConfigStore((state) => state.setModelDirectory);
    const isModelDirectoryReady = useConfigStore((state) => state.isModelDirectoryReady);
    const token = useUserStore((state) => state.token);
    const modelCosts = useConfigStore((state) => state.publicSettings?.modelChannel.modelCosts);
    const effectiveConfig = useEffectiveConfig();
    const modelConfig = draft || effectiveConfig;
    const config = draft || persistedConfig;
    const updateDraft = <K extends keyof AiConfig>(key: K, value: AiConfig[K]) => {
        setDraft((current) => ({ ...(current || effectiveConfig), [key]: value }));
    };
    const glmTts = isGlmTtsModel(modelConfig.audioModel);
    const grokTts = isGrokTtsConfig({ ...modelConfig, model: modelConfig.audioModel, audioModel: modelConfig.audioModel }, modelConfig.audioModel);
    const geminiTts = isGeminiTtsModel(modelConfig.audioModel) && isGeminiConfig({ ...modelConfig, model: modelConfig.audioModel, audioModel: modelConfig.audioModel }, modelConfig.audioModel);

    useEffect(() => {
        if (!isConfigOpen) { setDraft(null); return; }
        setDraft(effectiveConfig);
        if (!token) return;
        let canceled = false;
        setLoadingConfig(true);
        void Promise.all([fetchUserConfig(token), fetchModelDirectory(token)])
            .then(([payload, directory]) => {
                if (canceled) return;
                const modelConfig = Object.fromEntries(Object.entries(payload.modelConfig || {}).filter(([key]) => !["baseUrl", "apiKey", "models", "imageModels", "videoModels", "textModels", "audioModels", "localChannels", "publicChannels"].includes(key)));
                setDraft({ ...effectiveConfig, ...modelConfig });
                setModelDirectory(directory);
            })
            .catch((error) => {
                if (!canceled) message.error(getErrorMessage(error, "读取配置失败"));
            })
            .finally(() => {
                if (!canceled) setLoadingConfig(false);
            });
        return () => {
            canceled = true;
        };
    }, [isConfigOpen, token, setModelDirectory, message]);


    const finishConfig = async () => {
        const modelIncomplete = !modelConfig.imageModel.trim() || !modelConfig.videoModel.trim() || !modelConfig.textModel.trim();
        setSavingConfig(true);
        try {
            const currentToken = useUserStore.getState().requireLogin();
            const sessionVersion = useUserStore.getState().sessionVersion;
            const {
                baseUrl: _baseUrl, apiKey: _apiKey, publicChannels: _publicChannels,
                models: _models, textModels: _textModels, imageModels: _imageModels, videoModels: _videoModels, audioModels: _audioModels,
                ...cloudConfig
            } = { ...modelConfig, channelMode: "remote" as const };
            const saved = await syncUserModelConfig(currentToken, cloudConfig);
            if (sessionVersion !== useUserStore.getState().sessionVersion) throw new Error("登录状态已变更，请重新保存配置");
            for (const [key, value] of Object.entries(saved.modelConfig || cloudConfig)) applyConfig(key as keyof AiConfig, value as never);
            clearImageStorageCache();
            clearFileStorageCache();
            setConfigDialogOpen(false);
            if (modelIncomplete) message.warning("部分模型尚未配置完整，配置已保存");
            else message.success(shouldPromptContinue ? "配置已保存，请继续刚才的请求" : "配置已保存");
            clearPromptContinue();
        } catch (error) {
            message.error(getErrorMessage(error, "同步配置失败"));
        } finally {
            setSavingConfig(false);
        }
    };

    return (
        <>
            <Modal
                title={
                    <div>
                        <div className="text-lg font-semibold">配置与用户偏好</div>
                        <div className="mt-1 text-xs font-normal text-stone-500">模型、渠道和画布默认行为</div>
                    </div>
                }
                open={isConfigOpen}
                width={960}
                centered
                onCancel={() => setConfigDialogOpen(false)}
                styles={{ body: { maxHeight: "72vh", overflowY: "auto", paddingRight: 18 } }}
                footer={
                    <Button type="primary" loading={savingConfig || loadingConfig} disabled={Boolean(token && !isModelDirectoryReady)} onClick={() => void finishConfig()}>
                        完成
                    </Button>
                }
            >
                <div className="pt-1">
                    <Form layout="vertical" requiredMark={false}>
                        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
                            {modelGroups.map((group) => (
                                <Form.Item key={group.modelKey} label={group.defaultLabel} extra={describeModelPrice(modelCosts?.find((price) => price.model === modelConfig[group.modelKey]))} className="mb-4">
                                    <ModelPicker
                                        config={modelConfig}
                                        value={modelConfig[group.modelKey]}
                                        channelId={modelConfig[group.channelKey]}
                                        onChange={(model, channelId) => {
                                            updateDraft(group.modelKey, model);
                                            if (channelId) updateDraft(group.channelKey, channelId);
                                        }}
                                        capability={group.capability}
                                        fullWidth
                                    />
                                </Form.Item>
                            ))}
                        </div>
                        <div className="grid gap-4 md:grid-cols-4">
                            <Form.Item label="画布默认生图张数" extra="新建画布生图和配置节点默认使用，单个节点仍可单独覆盖。" className="mb-4">
                                <Input
                                    type="number"
                                    min={1}
                                    max={15}
                                    value={config.canvasImageCount}
                                    onChange={(event) => updateDraft("canvasImageCount", event.target.value)}
                                    onBlur={(event) => updateDraft("canvasImageCount", normalizeImageCount(event.target.value))}
                                />
                            </Form.Item>
                            {geminiTts ? (
                                <Form.Item label="默认 Gemini 音色" className="mb-4">
                                    <Select showSearch optionFilterProp="label" value={normalizeGeminiTtsVoice(config.geminiTtsVoice)} options={geminiTtsVoiceOptions} onChange={(value) => updateDraft("geminiTtsVoice", value)} />
                                </Form.Item>
                            ) : isMimoPresetTtsModel(modelConfig.audioModel) ? (
                                <Form.Item label="默认 MiMo 音色" className="mb-4">
                                    <Select value={config.mimoTtsVoice} options={[...mimoTtsVoiceOptions]} onChange={(value) => updateDraft("mimoTtsVoice", value)} />
                                </Form.Item>
                            ) : isMimoVoiceDesignModel(modelConfig.audioModel) ? (
                                <Form.Item label="默认音色描述" className="mb-4">
                                    <Input value={config.mimoVoiceDesignPrompt} placeholder="例如：年轻女性，声音清亮自然，有亲和力。" onChange={(event) => updateDraft("mimoVoiceDesignPrompt", event.target.value)} />
                                </Form.Item>
                            ) : isMimoTtsModel(modelConfig.audioModel) ? null : (
                                <Form.Item label="默认音频声音" className="mb-4">
                                    {grokTts ? (
                                        <GrokTtsVoiceSelect config={modelConfig} model={modelConfig.audioModel} value={config.grokTtsVoice} enabled={isConfigOpen} onChange={(value) => updateDraft("grokTtsVoice", value)} />
                                    ) : (
                                        <Select
                                            value={glmTts ? normalizeGlmTtsVoice(config.glmTtsVoice) : config.audioVoice}
                                            options={glmTts ? glmTtsVoiceOptions : audioVoiceOptions}
                                            onChange={(value) => updateDraft(glmTts ? "glmTtsVoice" : "audioVoice", value)}
                                        />
                                    )}
                                </Form.Item>
                            )}
                            {grokTts ? (
                                <Form.Item label="默认音频语言" className="mb-4">
                                    <Select value={normalizeGrokTtsLanguage(config.grokTtsLanguage)} options={grokTtsLanguageOptions} showSearch optionFilterProp="label" onChange={(value) => updateDraft("grokTtsLanguage", value)} />
                                </Form.Item>
                            ) : null}
                            {!geminiTts ? (
                                <Form.Item label="默认音频格式" className="mb-4">
                                    <Select
                                        value={isMimoTtsModel(modelConfig.audioModel) ? config.mimoTtsFormat : glmTts ? normalizeGlmTtsFormat(config.glmTtsFormat) : grokTts ? normalizeGrokTtsFormat(config.grokTtsFormat) : config.audioFormat}
                                        options={isMimoTtsModel(modelConfig.audioModel) ? [...mimoTtsFormatOptions] : glmTts ? glmTtsFormatOptions : grokTts ? grokTtsFormatOptions : audioFormatOptions}
                                        onChange={(value) => (isMimoTtsModel(modelConfig.audioModel) ? updateDraft("mimoTtsFormat", value) : updateDraft(glmTts ? "glmTtsFormat" : grokTts ? "grokTtsFormat" : "audioFormat", value))}
                                    />
                                </Form.Item>
                            ) : null}
                            {!geminiTts && !isMimoTtsModel(modelConfig.audioModel) ? (
                                <Form.Item label="默认音频语速" className="mb-4">
                                    <Input
                                        type="number"
                                        min={glmTts ? 0.5 : grokTts ? 0.7 : 0.25}
                                        max={glmTts ? 2 : grokTts ? 1.5 : 4}
                                        step={0.05}
                                        value={glmTts ? config.glmTtsSpeed : grokTts ? config.grokTtsSpeed : config.audioSpeed}
                                        onChange={(event) => updateDraft(glmTts ? "glmTtsSpeed" : grokTts ? "grokTtsSpeed" : "audioSpeed", event.target.value)}
                                        onBlur={(event) =>
                                            updateDraft(glmTts ? "glmTtsSpeed" : grokTts ? "grokTtsSpeed" : "audioSpeed",
                                            glmTts ? normalizeGlmTtsSpeed(event.target.value) : grokTts ? normalizeGrokTtsSpeed(event.target.value) : normalizeAudioSpeedValue(event.target.value),)
                                        }
                                    />
                                </Form.Item>
                            ) : null}
                        </div>
                        {(!isMimoTtsModel(modelConfig.audioModel) || isMimoPresetTtsModel(modelConfig.audioModel) || isMimoVoiceCloneModel(modelConfig.audioModel)) && !glmTts && !grokTts ? (
                            <Form.Item label="默认音频指令" className="mb-4">
                                <Input.TextArea rows={2} value={config.audioInstructions} placeholder="例如：自然、温暖、适合旁白。" onChange={(event) => updateDraft("audioInstructions", event.target.value)} />
                            </Form.Item>
                        ) : null}
                    </Form>
                </div>
            </Modal>
        </>
    );
}


function normalizeImageCount(value: string) {
    return String(Math.max(1, Math.min(15, Math.floor(Math.abs(Number(value)) || 3))));
}

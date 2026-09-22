"use client";

import { App, Button, Collapse, Form, Input, Modal, Select, Switch, Tag } from "antd";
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
import { syncNewAPI } from "@/services/api/auth";
import { bindUserAIModelToken, fetchModelDirectory, fetchUserNewAPITokens, type AIModel, type UserNewAPIToken } from "@/services/api/models";
import { fetchUserConfig, syncUserModelConfig } from "@/services/api/user-config";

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
    const [newApiTokens, setNewApiTokens] = useState<UserNewAPIToken[]>([]);
    const [newApiModels, setNewApiModels] = useState<AIModel[]>([]);
    const [loadingNewApiSettings, setLoadingNewApiSettings] = useState(false);
    const [syncingNewApi, setSyncingNewApi] = useState(false);
    const [savingModelToken, setSavingModelToken] = useState<string | null>(null);
    const config = useConfigStore((state) => state.config);
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const isConfigOpen = useConfigStore((state) => state.isConfigOpen);
    const shouldPromptContinue = useConfigStore((state) => state.shouldPromptContinue);
    const setConfigDialogOpen = useConfigStore((state) => state.setConfigDialogOpen);
    const clearPromptContinue = useConfigStore((state) => state.clearPromptContinue);
    const publicSettings = useConfigStore((state) => state.publicSettings);
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const effectiveConfig = useEffectiveConfig();
    const modelChannel = publicSettings?.modelChannel;
    const modelConfig = effectiveConfig;
    const glmTts = isGlmTtsModel(config.audioModel);
    const grokTts = isGrokTtsConfig({ ...modelConfig, model: config.audioModel, audioModel: config.audioModel }, config.audioModel);
    const geminiTts = isGeminiTtsModel(config.audioModel) && isGeminiConfig({ ...modelConfig, model: config.audioModel, audioModel: config.audioModel }, config.audioModel);

    useEffect(() => {
        if (!isConfigOpen || !token) return;
        let canceled = false;
        void fetchUserConfig(token)
            .then((payload) => {
                if (canceled) return;
                if (payload.modelConfig) {
                    Object.entries(payload.modelConfig).forEach(([key, value]) => updateConfig(key as keyof AiConfig, value as never));
                }
            })
            .catch(() => {});
        return () => {
            canceled = true;
        };
    }, [isConfigOpen, token, updateConfig]);

    useEffect(() => {
        if (!isConfigOpen || !token) return;
        let canceled = false;
        setLoadingNewApiSettings(true);
        void Promise.all([fetchUserNewAPITokens(token), fetchModelDirectory(token)])
            .then(([tokens, directory]) => {
                if (canceled) return;
                const textModels = directory.text.map((item) => item.modelId);
                const imageModels = directory.image.map((item) => item.modelId);
                const videoModels = directory.video.map((item) => item.modelId);
                const audioModels = directory.audio.map((item) => item.modelId);
                setNewApiTokens(tokens);
                setNewApiModels(Object.values(directory).flat());
                updateConfig("models", [...textModels, ...imageModels, ...videoModels, ...audioModels]);
                updateConfig("textModels", textModels);
                updateConfig("imageModels", imageModels);
                updateConfig("videoModels", videoModels);
                updateConfig("audioModels", audioModels);
            })
            .catch((error) => {
                if (!canceled) message.error(error instanceof Error ? error.message : "读取 NewAPI 设置失败");
            })
            .finally(() => {
                if (!canceled) setLoadingNewApiSettings(false);
            });
        return () => {
            canceled = true;
        };
    }, [isConfigOpen, token, message, updateConfig]);

    const saveModelToken = async (aiModel: AIModel, newApiTokenId: string) => {
        if (!token) return;
        setSavingModelToken(aiModel.id);
        try {
            await bindUserAIModelToken(token, aiModel.id, newApiTokenId);
            setNewApiModels((models) => models.map((model) => (model.id === aiModel.id ? { ...model, newApiTokenId } : model)));
            message.success(`${aiModel.displayName || aiModel.modelId} 的 Token 已更新`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存模型 Token 失败");
        } finally {
            setSavingModelToken(null);
        }
    };
    const syncMyNewAPI = async () => {
        if (!token) return;
        setSyncingNewApi(true);
        try {
            await syncNewAPI(token);
            const [tokens, directory] = await Promise.all([fetchUserNewAPITokens(token), fetchModelDirectory(token)]);
            const textModels = directory.text.map((item) => item.modelId);
            const imageModels = directory.image.map((item) => item.modelId);
            const videoModels = directory.video.map((item) => item.modelId);
            const audioModels = directory.audio.map((item) => item.modelId);
            setNewApiTokens(tokens);
            setNewApiModels(Object.values(directory).flat());
            updateConfig("models", [...textModels, ...imageModels, ...videoModels, ...audioModels]);
            updateConfig("textModels", textModels);
            updateConfig("imageModels", imageModels);
            updateConfig("videoModels", videoModels);
            updateConfig("audioModels", audioModels);
            message.success("API Key 已同步");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "获取 API Key 失败");
        } finally {
            setSyncingNewApi(false);
        }
    };

    const finishConfig = async () => {
        const modelIncomplete = !modelConfig.imageModel.trim() || !modelConfig.videoModel.trim() || !modelConfig.textModel.trim();
        updateConfig("channelMode", "remote");
        setSavingConfig(true);
        try {
            if (token) {
                const { baseUrl: _baseUrl, apiKey: _apiKey, ...cloudConfig } = config;
                await syncUserModelConfig(token, { ...cloudConfig, channelMode: "remote" });
            }
            clearImageStorageCache();
            clearFileStorageCache();
            setConfigDialogOpen(false);
            if (modelIncomplete) message.warning("部分模型尚未配置完整，配置已保存");
            else message.success(shouldPromptContinue ? "配置已保存，请继续刚才的请求" : "配置已保存");
            clearPromptContinue();
        } catch (error) {
            message.error(error instanceof Error ? "同步配置失败：" + error.message : "同步配置失败");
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
                    <Button type="primary" loading={savingConfig} onClick={() => void finishConfig()}>
                        完成
                    </Button>
                }
            >
                <div className="pt-1">
                    <Form layout="vertical" requiredMark={false}>
                        <div className="mb-5 rounded-lg border border-stone-200 p-3 text-sm text-stone-500 dark:border-stone-800">
                            <div className="font-medium text-stone-900 dark:text-stone-100">云端渠道</div>
                            <div className="mt-1">由 NewAPI 后台渠道转发请求，当前可用 {modelChannel?.availableModels.length || 0} 个模型。</div>
                        </div>
                        <Collapse
                            className="mb-5"
                            items={[
                                {
                                    key: "newapi-token",
                                    label: "NewAPI Token 设置",
                                    children: !token ? (
                                        <div className="text-sm text-stone-500">请先登录后配置模型 Token。</div>
                                    ) : (
                                        <div className="space-y-3">
                                            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                                                <div className="min-w-0 text-xs text-stone-500">从 NewAPI 获取当前账号的 API Key 并安全同步到服务端，密钥不会显示在浏览器中。</div>
                                                <Button size="small" loading={syncingNewApi} onClick={() => void syncMyNewAPI()}>
                                                    主动获取 API Key
                                                </Button>
                                            </div>
                                            <div className="text-xs text-stone-500">为每个模型选择实际使用的 Token。未绑定 Token 的模型不会自动回退到默认或第一条 Token。</div>
                                            {newApiTokens.length === 0 ? <div className="text-sm text-stone-500">暂无可用 Token，请先完成 NewAPI 同步。</div> : null}
                                            {loadingNewApiSettings ? (
                                                <div className="text-sm text-stone-500">正在读取模型和 Token…</div>
                                            ) : (
                                                newApiModels.map((aiModel) => (
                                                    <div key={aiModel.id} className="flex flex-col gap-2 rounded-lg border border-stone-200 p-3 dark:border-stone-800 md:flex-row md:items-center md:justify-between">
                                                        <div className="min-w-0">
                                                            <div className="truncate text-sm font-medium">{aiModel.displayName || aiModel.modelId}</div>
                                                            <div className="mt-1 flex items-center gap-2 text-xs text-stone-500">
                                                                <span className="truncate">{aiModel.modelId}</span>
                                                                <Tag>{aiModel.modelType}</Tag>
                                                            </div>
                                                        </div>
                                                        <Select
                                                            className="w-full md:w-64"
                                                            loading={loadingNewApiSettings || savingModelToken === aiModel.id}
                                                            value={aiModel.newApiTokenId || undefined}
                                                            placeholder="选择 Token"
                                                            options={newApiTokens.map((item) => ({ label: `${item.name || item.tokenId}${item.isDefault ? "（默认）" : ""}`, value: item.tokenId, disabled: !item.enabled }))}
                                                            onChange={(value) => void saveModelToken(aiModel, value)}
                                                        />
                                                    </div>
                                                ))
                                            )}
                                        </div>
                                    ),
                                },
                            ]}
                        />
                        <div className="mt-6 grid gap-4 md:grid-cols-2 xl:grid-cols-4">
                            {modelGroups.map((group) => (
                                <Form.Item key={group.modelKey} label={group.defaultLabel} className="mb-4">
                                    <ModelPicker
                                        config={modelConfig}
                                        value={modelConfig[group.modelKey]}
                                        channelId={modelConfig[group.channelKey]}
                                        onChange={(model, channelId) => {
                                            updateConfig(group.modelKey, model);
                                            if (channelId) updateConfig(group.channelKey, channelId);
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
                                    onChange={(event) => updateConfig("canvasImageCount", event.target.value)}
                                    onBlur={(event) => updateConfig("canvasImageCount", normalizeImageCount(event.target.value))}
                                />
                            </Form.Item>
                            {geminiTts ? (
                                <Form.Item label="默认 Gemini 音色" className="mb-4">
                                    <Select showSearch optionFilterProp="label" value={normalizeGeminiTtsVoice(config.geminiTtsVoice)} options={geminiTtsVoiceOptions} onChange={(value) => updateConfig("geminiTtsVoice", value)} />
                                </Form.Item>
                            ) : isMimoPresetTtsModel(config.audioModel) ? (
                                <Form.Item label="默认 MiMo 音色" className="mb-4">
                                    <Select value={config.mimoTtsVoice} options={[...mimoTtsVoiceOptions]} onChange={(value) => updateConfig("mimoTtsVoice", value)} />
                                </Form.Item>
                            ) : isMimoVoiceDesignModel(config.audioModel) ? (
                                <Form.Item label="默认音色描述" className="mb-4">
                                    <Input value={config.mimoVoiceDesignPrompt} placeholder="例如：年轻女性，声音清亮自然，有亲和力。" onChange={(event) => updateConfig("mimoVoiceDesignPrompt", event.target.value)} />
                                </Form.Item>
                            ) : isMimoTtsModel(config.audioModel) ? null : (
                                <Form.Item label="默认音频声音" className="mb-4">
                                    {grokTts ? (
                                        <GrokTtsVoiceSelect config={modelConfig} model={config.audioModel} value={config.grokTtsVoice} enabled={isConfigOpen} onChange={(value) => updateConfig("grokTtsVoice", value)} />
                                    ) : (
                                        <Select
                                            value={glmTts ? normalizeGlmTtsVoice(config.glmTtsVoice) : config.audioVoice}
                                            options={glmTts ? glmTtsVoiceOptions : audioVoiceOptions}
                                            onChange={(value) => updateConfig(glmTts ? "glmTtsVoice" : "audioVoice", value)}
                                        />
                                    )}
                                </Form.Item>
                            )}
                            {grokTts ? (
                                <Form.Item label="默认音频语言" className="mb-4">
                                    <Select value={normalizeGrokTtsLanguage(config.grokTtsLanguage)} options={grokTtsLanguageOptions} showSearch optionFilterProp="label" onChange={(value) => updateConfig("grokTtsLanguage", value)} />
                                </Form.Item>
                            ) : null}
                            {!geminiTts ? (
                                <Form.Item label="默认音频格式" className="mb-4">
                                    <Select
                                        value={isMimoTtsModel(config.audioModel) ? config.mimoTtsFormat : glmTts ? normalizeGlmTtsFormat(config.glmTtsFormat) : grokTts ? normalizeGrokTtsFormat(config.grokTtsFormat) : config.audioFormat}
                                        options={isMimoTtsModel(config.audioModel) ? [...mimoTtsFormatOptions] : glmTts ? glmTtsFormatOptions : grokTts ? grokTtsFormatOptions : audioFormatOptions}
                                        onChange={(value) => (isMimoTtsModel(config.audioModel) ? updateConfig("mimoTtsFormat", value) : updateConfig(glmTts ? "glmTtsFormat" : grokTts ? "grokTtsFormat" : "audioFormat", value))}
                                    />
                                </Form.Item>
                            ) : null}
                            {!geminiTts && !isMimoTtsModel(config.audioModel) ? (
                                <Form.Item label="默认音频语速" className="mb-4">
                                    <Input
                                        type="number"
                                        min={glmTts ? 0.5 : grokTts ? 0.7 : 0.25}
                                        max={glmTts ? 2 : grokTts ? 1.5 : 4}
                                        step={0.05}
                                        value={glmTts ? config.glmTtsSpeed : grokTts ? config.grokTtsSpeed : config.audioSpeed}
                                        onChange={(event) => updateConfig(glmTts ? "glmTtsSpeed" : grokTts ? "grokTtsSpeed" : "audioSpeed", event.target.value)}
                                        onBlur={(event) =>
                                            updateConfig(
                                                glmTts ? "glmTtsSpeed" : grokTts ? "grokTtsSpeed" : "audioSpeed",
                                                glmTts ? normalizeGlmTtsSpeed(event.target.value) : grokTts ? normalizeGrokTtsSpeed(event.target.value) : normalizeAudioSpeedValue(event.target.value),
                                            )
                                        }
                                    />
                                </Form.Item>
                            ) : null}
                        </div>
                        <div className="mb-4 grid gap-3 md:grid-cols-3">
                            <FeatureSwitch title="流式传输" description="开启后请求中追加 stream，支持读取中间图片事件并避免长时间无数据。" checked={Boolean(config.streamImages)} onChange={(checked) => updateConfig("streamImages", checked ? "1" : "")} />
                            <FeatureSwitch
                                title="返回 Base64 图片数据"
                                description="默认请求返回 URL；开启后 Image API 请求改为 response_format: b64_json。"
                                checked={Boolean(config.responseFormatB64Json)}
                                onChange={(checked) => updateConfig("responseFormatB64Json", checked ? "1" : "")}
                            />
                            <FeatureSwitch title="Codex CLI 兼容模式" description="开启后减少不兼容参数，并追加防提示词改写前缀。" checked={Boolean(config.codexCli)} onChange={(checked) => updateConfig("codexCli", checked ? "1" : "")} />
                        </div>
                        {(!isMimoTtsModel(config.audioModel) || isMimoPresetTtsModel(config.audioModel) || isMimoVoiceCloneModel(config.audioModel)) && !glmTts && !grokTts ? (
                            <Form.Item label="默认音频指令" className="mb-4">
                                <Input.TextArea rows={2} value={config.audioInstructions} placeholder="例如：自然、温暖、适合旁白。" onChange={(event) => updateConfig("audioInstructions", event.target.value)} />
                            </Form.Item>
                        ) : null}
                    </Form>
                </div>
            </Modal>
        </>
    );
}

function FeatureSwitch({ title, description, checked, onChange }: { title: string; description: string; checked: boolean; onChange: (checked: boolean) => void }) {
    return (
        <div className="rounded-lg border border-stone-200 px-3 py-2 dark:border-stone-800">
            <div className="flex items-center justify-between gap-3">
                <div className="text-sm font-medium">{title}</div>
                <Switch checked={checked} onChange={onChange} />
            </div>
            <div className="mt-1 text-xs leading-5 text-stone-500">{description}</div>
        </div>
    );
}

function normalizeImageCount(value: string) {
    return String(Math.max(1, Math.min(15, Math.floor(Math.abs(Number(value)) || 3))));
}

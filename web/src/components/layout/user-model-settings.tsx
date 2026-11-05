"use client";

import { getErrorMessage } from "@/lib/error-message";
import { Alert, App, Button, Form, Input, Select } from "antd";
import { useCallback, useEffect, useRef, useState } from "react";

import { GrokTtsVoiceSelect } from "@/components/grok-tts-voice-select";
import { ModelPicker } from "@/components/model-picker";
import { SeedAudioSettings } from "@/components/seed-audio-settings";
import { workspaceSettingsTheme } from "@/components/image-settings-panel";
import { audioFormatOptions, audioVoiceOptions, glmTtsFormatOptions, glmTtsVoiceOptions, isGlmTtsModel, normalizeAudioSpeedValue, normalizeGlmTtsFormat, normalizeGlmTtsSpeed, normalizeGlmTtsVoice } from "@/lib/audio-generation";
import { grokTtsFormatOptions, grokTtsLanguageOptions, isGrokTtsConfig, normalizeGrokTtsFormat, normalizeGrokTtsLanguage, normalizeGrokTtsSpeed } from "@/lib/grok-tts";
import { isGeminiConfig, isGeminiTtsModel } from "@/lib/gemini";
import { geminiTtsVoiceOptions, normalizeGeminiTtsVoice } from "@/lib/gemini-tts";
import { isMimoPresetTtsModel, isMimoTtsModel, isMimoVoiceCloneModel, isMimoVoiceDesignModel, mimoTtsFormatOptions, mimoTtsVoiceOptions } from "@/lib/mimo-tts";
import { isSeedAudioModel } from "@/lib/seed-audio";
import { useConfigStore, useEffectiveConfig, type AiConfig, type ModelCapability } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { fetchUserConfig, syncUserModelConfig, userModelConfigSnapshot } from "@/services/api/user-config";
import { fetchModelDirectory } from "@/services/api/models";
import { describeModelPrice } from "@/lib/model-pricing";
import { subscribeBusinessChanges } from "@/services/business-events";
import { isBusinessConflict } from "@/services/api/request";
import styles from "./user-settings-modal.module.css";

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

export function UserModelSettings() {
    const { message, modal } = App.useApp();
    const [savingConfig, setSavingConfig] = useState(false);
    const [loadingConfig, setLoadingConfig] = useState(false);
    const applyAccountConfig = useConfigStore((state) => state.applyAccountConfig);
    const [draft, setDraft] = useState<Partial<AiConfig> | null>(null);
    const revisionRef = useRef<number | undefined>(undefined);
    const draftSessionRef = useRef(-1);
    const dirtyRef = useRef(false);
    const savingRef = useRef(false);
    const loadSequenceRef = useRef(0);
    const [remoteChanged, setRemoteChanged] = useState(false);
    const isModelsTabActive = useUserSettingsStore((state) => state.activeTab === "models");
    const shouldPromptContinue = useUserSettingsStore((state) => state.shouldPromptContinue);
    const closeSettings = useUserSettingsStore((state) => state.close);
    const setModelDirectory = useConfigStore((state) => state.setModelDirectory);
    const isModelDirectoryReady = useConfigStore((state) => state.isModelDirectoryReady);
    const token = useUserStore((state) => state.token);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const modelCosts = useConfigStore((state) => state.publicSettings?.modelChannel.modelCosts);
    const effectiveConfig = useEffectiveConfig();
	const personalGenerationOverrides = useConfigStore((state) => state.personalGenerationOverrides);
	const modelConfig = { ...effectiveConfig, ...draft };
	const config = modelConfig;
    const updateDraft = <K extends keyof AiConfig>(key: K, value: AiConfig[K]) => {
        dirtyRef.current = true;
        setDraft((current) => ({ ...current, [key]: value }));
    };
    const glmTts = isGlmTtsModel(modelConfig.audioModel);
    const grokTts = isGrokTtsConfig({ ...modelConfig, model: modelConfig.audioModel, audioModel: modelConfig.audioModel }, modelConfig.audioModel);
    const geminiTts = isGeminiTtsModel(modelConfig.audioModel) && isGeminiConfig({ ...modelConfig, model: modelConfig.audioModel, audioModel: modelConfig.audioModel }, modelConfig.audioModel);
    const seedAudio = isSeedAudioModel(modelConfig.audioModel);

    const loadConfig = useCallback(async (discardDraft = false) => {
        if (!token) return;
        const version = useUserStore.getState().sessionVersion;
        const sequence = ++loadSequenceRef.current;
        setLoadingConfig(true);
        try {
            const [snapshot, directory] = await Promise.all([fetchUserConfig(token), fetchModelDirectory(token)]);
            if (sequence !== loadSequenceRef.current || useUserStore.getState().token !== token || useUserStore.getState().sessionVersion !== version) return;
            if (revisionRef.current !== undefined && snapshot.revision < revisionRef.current) return;
            if (!discardDraft && (dirtyRef.current || savingRef.current)) {
                if (snapshot.revision !== revisionRef.current) setRemoteChanged(true);
                return;
            }
            const modelConfig = userModelConfigSnapshot(snapshot.data.modelConfig);
            revisionRef.current = snapshot.revision;
            draftSessionRef.current = version;
            dirtyRef.current = false;
            setRemoteChanged(false);
            setModelDirectory(directory);
            setDraft(null);
			applyAccountConfig(modelConfig, snapshot.revision, snapshot.data.generationOverrides);
        } catch (error) {
            if (useUserStore.getState().sessionVersion === version) message.error(getErrorMessage(error, "读取配置失败"));
        } finally {
            if (sequence === loadSequenceRef.current && useUserStore.getState().sessionVersion === version) setLoadingConfig(false);
        }
    }, [token, setModelDirectory, applyAccountConfig, message]);

    useEffect(() => {
        revisionRef.current = undefined;
        draftSessionRef.current = -1;
        dirtyRef.current = false;
        savingRef.current = false;
        setDraft(null);
        setRemoteChanged(false);
        void loadConfig();
        return () => { loadSequenceRef.current += 1; };
    }, [loadConfig, sessionVersion]);

    useEffect(() => subscribeBusinessChanges((change) => {
        if (change.resource === "config") void loadConfig();
    }), [loadConfig]);

    const refreshConfig = () => {
        if (dirtyRef.current) {
            modal.confirm({ title: "放弃当前配置草稿并刷新？", content: "尚未保存的模型与生成设置将被丢弃。", okText: "放弃并刷新", cancelText: "保留草稿", onOk: () => loadConfig(true) });
        } else void loadConfig(true);
    };


    const finishConfig = async () => {
        const modelIncomplete = !modelConfig.imageModel.trim() || !modelConfig.videoModel.trim() || !modelConfig.textModel.trim();
        setSavingConfig(true);
        savingRef.current = true;
        try {
            const currentToken = useUserStore.getState().requireLogin();
            const sessionVersion = useUserStore.getState().sessionVersion;
            if (draftSessionRef.current !== sessionVersion) throw new Error("配置尚未加载或登录状态已变化，请刷新配置后重试");
			const {
				baseUrl: _baseUrl, apiKey: _apiKey, publicChannels: _publicChannels,
				models: _models, textModels: _textModels, imageModels: _imageModels, videoModels: _videoModels, audioModels: _audioModels,
				...cloudConfig
			} = { ...modelConfig, channelMode: "remote" as const };
			const saveConfig = { ...cloudConfig } as Partial<AiConfig>;
			if (!personalGenerationOverrides.audioModel && !Object.hasOwn(draft || {}, "audioModel") && !Object.hasOwn(draft || {}, "audioChannelId")) {
				delete saveConfig.audioModel;
				delete saveConfig.audioChannelId;
			}
			const saved = await syncUserModelConfig(currentToken, saveConfig, revisionRef.current);
            if (sessionVersion !== useUserStore.getState().sessionVersion) throw new Error("登录状态已变更，请重新保存配置");
            revisionRef.current = saved.revision;
            dirtyRef.current = false;
			applyAccountConfig(saved.data.modelConfig || saveConfig, saved.revision, saved.data.generationOverrides || { audioModel: true });
            closeSettings();
            if (modelIncomplete) message.warning("部分模型尚未配置完整，配置已保存");
            else message.success(shouldPromptContinue ? "配置已保存，请继续刚才的请求" : "配置已保存");
        } catch (error) {
            if (useUserStore.getState().sessionVersion !== sessionVersion) return;
            if (isBusinessConflict(error)) setRemoteChanged(true);
            message.error(isBusinessConflict(error) ? "配置已在其他窗口或设备更新，当前草稿已保留，请刷新后重新编辑" : getErrorMessage(error, "同步配置失败"));
        } finally {
            if (useUserStore.getState().sessionVersion === sessionVersion) {
                savingRef.current = false;
                setSavingConfig(false);
            }
        }
    };

    return (
        <div className="flex h-full min-h-0 min-w-0 flex-col">
            <div className={`${styles.modelScroll} min-h-0 min-w-0 flex-1 overflow-y-auto p-4 sm:p-6`}>
                {remoteChanged ? <Alert type="warning" showIcon className="mb-4" title="配置已更新，当前草稿已保留" action={<Button disabled={savingConfig} onClick={refreshConfig}>刷新配置</Button>} /> : null}
                <div className={styles.modelHeader}>
                    <h2 className={styles.heading}>默认模型</h2>
                    <Button size="small" type="text" loading={loadingConfig} disabled={savingConfig} onClick={refreshConfig}>刷新配置</Button>
                </div>
                <p className="mb-4 text-sm text-(--ant-color-text-secondary)">未保存个人配置时使用系统设置的默认模型；保存后优先使用个人选择。</p>
                <Form layout="vertical" requiredMark={false} disabled={loadingConfig || savingConfig}>
                        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                            {modelGroups.map((group) => (
                                <Form.Item key={group.modelKey} label={group.defaultLabel} className="mb-4">
                                    <ModelPicker
                                        config={modelConfig}
                                        value={modelConfig[group.modelKey]}
                                        channelId={modelConfig[group.channelKey]}
                                        onChange={(model, channelId) => {
                                            updateDraft(group.modelKey, model);
                                            if (channelId) updateDraft(group.channelKey, channelId);
                                        }}
                                        capability={group.capability}
                                        disabled={loadingConfig || savingConfig}
                                        placeholder={`选择${group.defaultLabel.replace("默认", "")}`}
                                        fullWidth
                                    />
                                    <details className={styles.priceDetails}>
                                        <summary aria-label={`${group.defaultLabel}计费详情`}>计费详情</summary>
                                        <p>{describeModelPrice(modelCosts?.find((price) => price.model === modelConfig[group.modelKey])).replaceAll("；", "\n")}</p>
                                    </details>
                                </Form.Item>
                            ))}
                        </div>
                        <h3 className={styles.preferencesHeading}>生成偏好</h3>
                        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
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
                            {seedAudio ? null : geminiTts ? (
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
                                        <GrokTtsVoiceSelect config={modelConfig} model={modelConfig.audioModel} value={config.grokTtsVoice} enabled={isModelsTabActive} onChange={(value) => updateDraft("grokTtsVoice", value)} />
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
                            {!seedAudio && !geminiTts ? (
                                <Form.Item label="默认音频格式" className="mb-4">
                                    <Select
                                        value={isMimoTtsModel(modelConfig.audioModel) ? config.mimoTtsFormat : glmTts ? normalizeGlmTtsFormat(config.glmTtsFormat) : grokTts ? normalizeGrokTtsFormat(config.grokTtsFormat) : config.audioFormat}
                                        options={isMimoTtsModel(modelConfig.audioModel) ? [...mimoTtsFormatOptions] : glmTts ? glmTtsFormatOptions : grokTts ? grokTtsFormatOptions : audioFormatOptions}
                                        onChange={(value) => (isMimoTtsModel(modelConfig.audioModel) ? updateDraft("mimoTtsFormat", value) : updateDraft(glmTts ? "glmTtsFormat" : grokTts ? "grokTtsFormat" : "audioFormat", value))}
                                    />
                                </Form.Item>
                            ) : null}
                            {!seedAudio && !geminiTts && !isMimoTtsModel(modelConfig.audioModel) ? (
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
                        {seedAudio ? (
                            <fieldset disabled={loadingConfig || savingConfig} className="mb-4 min-w-0 border-0 p-0">
                                <legend className="mb-3 text-sm font-medium">默认 Seed-Audio 设置</legend>
                                <SeedAudioSettings
                                    config={modelConfig}
                                    theme={workspaceSettingsTheme}
                                    globalDefaults
                                    onChange={(patch) => {
                                        dirtyRef.current = true;
                                        setDraft((current) => ({ ...current, seedAudio: { ...modelConfig.seedAudio, ...current?.seedAudio, ...patch } }));
                                    }}
                                    onInstructionsChange={(value) => updateDraft("audioInstructions", value)}
                                />
                            </fieldset>
                        ) : null}
                        {!seedAudio && (!isMimoTtsModel(modelConfig.audioModel) || isMimoPresetTtsModel(modelConfig.audioModel) || isMimoVoiceCloneModel(modelConfig.audioModel)) && !glmTts && !grokTts ? (
                            <Form.Item label="默认音频指令" className="mb-4">
                                <Input.TextArea rows={2} value={config.audioInstructions} placeholder="例如：自然、温暖、适合旁白。" onChange={(event) => updateDraft("audioInstructions", event.target.value)} />
                            </Form.Item>
                        ) : null}
                </Form>
            </div>
            <div className="flex shrink-0 justify-end border-t border-border px-4 py-4 sm:px-6">
                <Button type="primary" loading={savingConfig || loadingConfig} disabled={Boolean(token && !isModelDirectoryReady) || revisionRef.current === undefined} onClick={() => void finishConfig()}>
                    保存配置
                </Button>
            </div>
        </div>
    );
}


function normalizeImageCount(value: string) {
    return String(Math.max(1, Math.min(15, Math.floor(Math.abs(Number(value)) || 3))));
}



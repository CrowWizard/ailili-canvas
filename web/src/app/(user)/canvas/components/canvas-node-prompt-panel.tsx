"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowUp, BookOpen, LoaderCircle, Maximize2, Sparkles, WandSparkles } from "lucide-react";
import { Button, Dropdown, Input, message, Modal, Tooltip, type MenuProps } from "antd";

import { requestImageQuestion, type ChatCompletionMessage } from "@/services/api/image";
import { ModelPicker } from "@/components/model-picker";
import { defaultConfig, useConfigStore, useEffectiveConfig, type AiConfig } from "@/stores/use-config-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { CreditSymbol } from "@/constant/credits";
import { describeModelPrice } from "@/lib/model-pricing";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasImageSettingsPopover } from "./canvas-image-settings-popover";
import { CanvasCameraControl } from "./canvas-camera-control";
import { CanvasPromptLibrary } from "./canvas-prompt-library";
import { CanvasAudioSettingsPopover, type CanvasAudioSettingKey } from "./canvas-audio-settings-popover";
import { CanvasPromptChipInput } from "./canvas-prompt-chip-input";
import { CanvasNodeReferenceBar } from "./canvas-node-reference-bar";
import { CanvasVideoSettingsPopover, type CanvasVideoFrameOption, type CanvasVideoResourceOption } from "./canvas-video-settings-popover";
import { CanvasNodeType, type CanvasGenerationMode, type CanvasNodeData, type CanvasNodeMetadata } from "../types";
import { PANORAMA_IMAGE_SIZE, isCanvasImageNodeType, isPanoramaNodeType } from "../utils/canvas-panorama";
import type { CanvasResourceReference } from "../utils/canvas-resource-references";
import { useCanvasNodeConfigDraft } from "./use-canvas-node-config-draft";

export type { CanvasVideoFrameOption };

export type CanvasNodeGenerationMode = CanvasGenerationMode;

type CanvasNodePromptPanelProps = {
    node: CanvasNodeData;
    isRunning: boolean;
    onPromptChange: (nodeId: string, prompt: string) => void;
    onConfigChange: (nodeId: string, patch: Partial<CanvasNodeMetadata>) => Promise<void>;
    onGenerate: (nodeId: string, mode: CanvasNodeGenerationMode, prompt: string, options?: { count?: number }) => void;
    mentionReferences?: CanvasResourceReference[];
    connectedNodes?: CanvasNodeData[];
    onDisconnectReference?: (fromNodeId: string, toNodeId: string) => void;
    onStartReferenceSelection?: (nodeId: string) => void;
    onContextMenuOpen?: () => void;
    onContextMenuError?: (message: string) => void;
    videoFrameOptions?: CanvasVideoFrameOption[];
    videoResourceOptions?: CanvasVideoResourceOption[];
    onImageSettingsOpenChange?: (open: boolean) => void;
};

export function CanvasNodePromptPanel({
    node: storedNode,
    isRunning,
    onPromptChange,
    onConfigChange: saveConfig,
    onGenerate,
    mentionReferences = [],
    connectedNodes = [],
    onDisconnectReference,
    onStartReferenceSelection,
    onContextMenuOpen,
    onContextMenuError,
    videoFrameOptions = [],
    videoResourceOptions = [],
    onImageSettingsOpenChange,
}: CanvasNodePromptPanelProps) {
    const { node, updateConfig: onConfigChange, flush: flushConfig, error: configError } = useCanvasNodeConfigDraft(storedNode, saveConfig);
    const [submitting, setSubmitting] = useState(false);
    const globalConfig = useEffectiveConfig();
    const modelCosts = useConfigStore((state) => state.publicSettings?.modelChannel.modelCosts);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const mode = defaultMode(node.type);
    const config = buildNodeConfig(globalConfig, node, mode);
    const isPanorama = isPanoramaNodeType(node.type);
    const hasTextContent = node.type === CanvasNodeType.Text && Boolean(node.metadata?.content?.trim());
    const hasImageContent = isCanvasImageNodeType(node.type) && Boolean(node.metadata?.content);
    const insertReferenceRef = useRef<((reference: CanvasResourceReference) => void) | null>(null);
    const expandedInsertReferenceRef = useRef<((reference: CanvasResourceReference) => void) | null>(null);
    const sourcePromptValue = isPanorama ? node.metadata?.panoramaSourcePrompt : node.metadata?.prompt;
    const sourcePrompt = typeof sourcePromptValue === "string" ? sourcePromptValue : "";
    const [prompt, setPrompt] = useState(sourcePrompt);
    const previousPromptRef = useRef({ id: node.id, value: sourcePrompt });
    const [expanded, setExpanded] = useState(false);
    const [promptType, setPromptType] = useState<ImagePromptType>("storyboard");
    const [promptInfoOpen, setPromptInfoOpen] = useState(false);
    const [promptInfo, setPromptInfo] = useState("");
    const [promptBusy, setPromptBusy] = useState(false);
    const [promptLibraryOpen, setPromptLibraryOpen] = useState(false);
    const textConfig = { ...buildNodeConfig(globalConfig, node, "text"), model: globalConfig.textModel || defaultConfig.textModel, textChannelId: globalConfig.textChannelId, activeChannelId: globalConfig.textChannelId };
    const promptLines = Math.min(10, Math.max(3, prompt.split("\n").length));
    const promptHeight = promptLines * 20 + 36;
    const price = modelCosts?.find((item) => item.model === config.model);
    const priceLabel = describeModelPrice(price) === "未定价" ? "未定价" : price?.type === "audio" ? `${price.audio?.credits} 点/次` : "按量结算";

    useEffect(() => {
        const previous = previousPromptRef.current;
        setPrompt((current) => previous.id !== node.id || current === previous.value ? sourcePrompt : current);
        previousPromptRef.current = { id: node.id, value: sourcePrompt };
    }, [node.id, sourcePrompt]);

    const updatePrompt = (value: string) => {
        setPrompt(value);
        onPromptChange(node.id, value);
    };

    const runPromptAssistant = async (task: "polish" | "generate", info = "") => {
        if (promptBusy) return;
        if (task === "polish" && !prompt.trim()) {
            message.warning("请先输入提示词");
            return;
        }
        if (task === "generate" && !info.trim()) {
            message.warning("请先输入图片信息");
            return;
        }
        setPromptBusy(true);
        try {
            const messages: ChatCompletionMessage[] = [
                { role: "system", content: `你是专业的 AI 图片提示词编写助手。当前图片用途：${imagePromptTypeLabels[promptType]}。${imagePromptTypeInstructions[promptType]}只输出可直接用于图片生成的提示词正文，不要解释、标题或 Markdown。` },
                { role: "user", content: task === "polish" ? `请优化以下提示词，保留原意并补充适合该图片用途的主体、构图、光线、材质、色彩和风格细节：\n${prompt}` : `根据以下信息，为${imagePromptTypeLabels[promptType]}编写完整的图片生成提示词：\n${info}` },
            ];
            const result = await requestImageQuestion(textConfig, messages, () => {});
            updatePrompt(result.trim());
            setPromptInfoOpen(false);
            setPromptInfo("");
            message.success(task === "polish" ? "提示词已美化" : "提示词已生成");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "提示词生成失败");
        } finally {
            setPromptBusy(false);
        }
    };

    const promptTypeItems: MenuProps["items"] = imagePromptTypes.map((type) => ({ key: type, label: imagePromptTypeLabels[type], onClick: () => setPromptType(type) }));
    const promptActionItems: MenuProps["items"] = [
        { key: "polish", label: "美化当前提示词", icon: <WandSparkles className="size-3.5" />, disabled: promptBusy, onClick: () => void runPromptAssistant("polish") },
        { key: "import", label: "导入提示词模型", icon: <BookOpen className="size-3.5" />, onClick: () => setPromptLibraryOpen(true) },
        { key: "generate", label: "输入信息生成提示词", icon: <Sparkles className="size-3.5" />, onClick: () => setPromptInfoOpen(true) },
        { type: "divider" },
        { key: "type", label: `图片类型：${imagePromptTypeLabels[promptType]}`, children: promptTypeItems },
    ];

    const canSubmit = Boolean(prompt.trim()) || (isPanorama && (hasImageContent || mentionReferences.length > 0));

    const submit = async (nextPrompt?: string) => {
        const text = (typeof nextPrompt === "string" ? nextPrompt : prompt).trim();
        if ((!text && !canSubmit) || isRunning || submitting) return;
        if (!text && !(isPanorama && (hasImageContent || mentionReferences.length > 0))) return;
        setSubmitting(true);
        try {
            if (await flushConfig()) onGenerate(node.id, mode, text, { count: Math.max(1, Math.min(10, Math.floor(Math.abs(Number(config.count)) || 1))) });
        } finally { setSubmitting(false); }
    };

    return (
        <div
            data-canvas-no-zoom
            className="rounded-xl border p-2.5"
            style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text, boxShadow: theme.overlay.shadow }}
            onContextMenu={(event) => {
                event.preventDefault();
                event.stopPropagation();
            }}
            onPointerDown={(event) => event.stopPropagation()}
            onWheel={(event) => event.stopPropagation()}
        >
            <div className="relative">
                <div className="absolute right-0 top-0 z-10 flex items-center gap-1">
                    {mode === "image" && !isPanorama ? <Dropdown menu={{ items: promptActionItems }} trigger={["click"]}>
                        <Button type="text" className="!h-7 !rounded-md !px-2 !text-xs" style={{ color: theme.node.text }} icon={<WandSparkles className="size-3.5" />} aria-label="提示词助手">提示词助手</Button>
                    </Dropdown> : null}
                    <Tooltip title="放大编辑">
                        <Button type="text" className="!h-7 !w-7 !min-w-7 !rounded-md !bg-transparent !p-0" style={{ color: theme.node.text }} icon={<Maximize2 className="size-3.5" />} onClick={() => setExpanded(true)} aria-label="放大编辑" />
                    </Tooltip>
                </div>
                <div className="pr-24">
                    <CanvasNodeReferenceBar nodeId={node.id} connectedNodes={connectedNodes} onDisconnect={onDisconnectReference} onStartSelection={onStartReferenceSelection} onInsertReference={(reference) => insertReferenceRef.current?.(reference)} trailing={<CanvasPromptLibrary onSelect={updatePrompt} inline open={promptLibraryOpen} onOpenChange={setPromptLibraryOpen} />} />
                </div>
                <CanvasPromptChipInput
                    value={prompt}
                    references={mentionReferences}
                    onChange={updatePrompt}
                    onInsertReferenceReady={(insert) => {
                        insertReferenceRef.current = insert;
                    }}
                    onContextMenuOpen={onContextMenuOpen}
                    onContextMenuError={onContextMenuError}
                    onSubmit={submit}
                    className="thin-scrollbar w-full resize-none rounded-xl px-3 py-2 text-sm leading-5 outline-none"
                    style={{ height: promptHeight, minHeight: 96, maxHeight: 236, background: theme.node.fill, color: theme.node.text, transition: "height 160ms ease" }}
                    placeholder={isPanorama ? "描述想生成的全景，或上传/连接图片作为参考" : promptPlaceholder(mode, hasImageContent, hasTextContent)}
                />
            </div>

            <div className="mt-1.5 flex min-w-0 items-center justify-between gap-1.5">
                <div className="flex min-w-0 items-center gap-1.5">
                    {mode === "image" ? (
                        <>
                            <ModelPicker
                                className="!h-9 !w-[164px] !min-w-0 !shrink-0"
                                config={config}
                                value={config.model}
                                channelId={config.imageChannelId}
                                onChange={(model, channelId) => onConfigChange(node.id, { model, channelId })}
                                capability="image"
                                onMissingConfig={() => openUserSettings("models", true)}
                            />
                            <CanvasImageSettingsPopover
                                config={config}
                                placement="topLeft"
                                buttonClassName="!h-9 !w-[136px] !shrink-0 !justify-start !rounded-xl !px-2.5"
                                onConfigChange={(key, value) => onConfigChange(node.id, key === "count" ? { count: Number(value) || 1 } : { [key]: value })}
                                onMissingConfig={() => openUserSettings("models", true)}
                                onOpenChange={onImageSettingsOpenChange}
                                showSize={!isPanorama}
                            />
                        </>
                    ) : mode === "video" ? (
                        <>
                            <ModelPicker
                                className="!h-9 !w-[164px] !min-w-0 !shrink-0"
                                config={config}
                                value={config.model}
                                channelId={config.videoChannelId}
                                onChange={(model, channelId) => onConfigChange(node.id, { model, channelId })}
                                capability="video"
                                onMissingConfig={() => openUserSettings("models", true)}
                            />
                            <CanvasVideoSettingsPopover
                                config={config}
                                buttonClassName="!h-9 !w-[136px] !shrink-0 !justify-start !rounded-xl !px-2.5"
                                frameOptions={videoFrameOptions}
                                resourceOptions={videoResourceOptions}
                                metadata={node.metadata}
                                firstFrameNodeId={node.metadata?.firstFrameNodeId}
                                lastFrameNodeId={node.metadata?.lastFrameNodeId}
                                onFrameChange={(patch) => onConfigChange(node.id, patch)}
                                onMetadataChange={(patch) => onConfigChange(node.id, patch)}
                                onConfigChange={(key, value) => onConfigChange(node.id, videoConfigPatch(key, value))}
                            />
                        </>
                    ) : mode === "audio" ? (
                        <>
                            <ModelPicker
                                className="!h-9 !w-[164px] !min-w-0 !shrink-0"
                                config={config}
                                value={config.model}
                                channelId={config.audioChannelId || config.activeChannelId}
                                onChange={(model, channelId) => onConfigChange(node.id, { model, channelId })}
                                capability="audio"
                                onMissingConfig={() => openUserSettings("models", true)}
                            />
                            <CanvasAudioSettingsPopover
                                config={config}
                                resourceOptions={videoResourceOptions}
                                metadata={node.metadata}
                                onMetadataChange={(patch) => onConfigChange(node.id, patch)}
                                buttonClassName="!h-9 !w-[136px] !shrink-0 !justify-start !rounded-xl !px-2.5"
                                onConfigChange={(key, value) => onConfigChange(node.id, audioConfigPatch(key, value))}
                            />
                        </>
                    ) : (
                        <ModelPicker config={config} value={config.model} channelId={config.textChannelId} onChange={(model, channelId) => onConfigChange(node.id, { model, channelId })} capability="text" onMissingConfig={() => openUserSettings("models", true)} />
                    )}
                    {mode === "video" || (mode === "image" && !isPanorama) ? (
                        <CanvasCameraControl value={node.metadata?.cameraControl} onChange={(cameraControl) => onConfigChange(node.id, { cameraControl })} buttonClassName="!h-9 !min-w-[80px] !justify-start !rounded-xl !px-2.5" />
                    ) : null}
                </div>
                <Button type="primary" title={describeModelPrice(price)} className="!h-8 !min-w-12 shrink-0 !rounded-lg !px-2.5" loading={submitting} disabled={isRunning || !canSubmit} onClick={submit} aria-label="生成">
                    <span className="flex items-center gap-1">
                        <span className="inline-flex items-center gap-1 text-[11px] font-medium tabular-nums">
                            <CreditSymbol />
                            {priceLabel}
                        </span>
                        {isRunning ? <LoaderCircle className="size-3.5 animate-spin" /> : <ArrowUp className="size-3.5" />}
                    </span>
                </Button>
            </div>
            {configError ? <p role="alert" className="mt-2 text-xs" style={{ color: theme.node.muted }}>{configError}</p> : null}
            <Modal title="编辑提示词" open={expanded} centered width={760} footer={null} onCancel={() => setExpanded(false)} destroyOnHidden>
                <div data-canvas-no-zoom className="pt-2" onWheelCapture={(event) => event.stopPropagation()}>
                    <CanvasNodeReferenceBar
                        nodeId={node.id}
                        connectedNodes={connectedNodes}
                        onInsertReference={(reference) => expandedInsertReferenceRef.current?.(reference)}
                        onDisconnect={onDisconnectReference}
                        onStartSelection={(nodeId) => {
                            setExpanded(false);
                            onStartReferenceSelection?.(nodeId);
                        }}
                    />
                    <CanvasPromptChipInput
                        value={prompt}
                        references={mentionReferences}
                        onChange={updatePrompt}
                        onInsertReferenceReady={(insert) => {
                            expandedInsertReferenceRef.current = insert;
                        }}
                        className="thin-scrollbar h-[52dvh] min-h-80 w-full cursor-text overflow-y-auto rounded-2xl border p-4 text-[15px] leading-6 outline-none"
                        style={{ background: theme.node.fill, borderColor: theme.toolbar.border, color: theme.node.text }}
                        onContextMenuOpen={onContextMenuOpen}
                        onContextMenuError={onContextMenuError}
                        placeholder={isPanorama ? "描述想生成的全景，或上传/连接图片作为参考" : promptPlaceholder(mode, hasImageContent, hasTextContent)}
                    />
                </div>
            </Modal>
            <Modal title={`生成${imagePromptTypeLabels[promptType]}提示词`} open={promptInfoOpen} centered onCancel={() => setPromptInfoOpen(false)} onOk={() => void runPromptAssistant("generate", promptInfo)} confirmLoading={promptBusy} okText="生成提示词" cancelText="取消">
                <Input.TextArea autoSize={{ minRows: 4, maxRows: 8 }} maxLength={4000} value={promptInfo} onChange={(event) => setPromptInfo(event.target.value)} placeholder="输入主体、场景、动作、风格、构图等信息" />
            </Modal>
        </div>
    );
}

type ImagePromptType = "storyboard" | "character" | "prop" | "scene";
const imagePromptTypes: ImagePromptType[] = ["storyboard", "character", "prop", "scene"];
const imagePromptTypeLabels: Record<ImagePromptType, string> = { storyboard: "分镜图", character: "角色设定图", prop: "道具设定图", scene: "场景设定图/俯视布局图" };
const imagePromptTypeInstructions: Record<ImagePromptType, string> = {
    storyboard: "突出单帧动作、表情、景别、机位、镜头、场景关系与光线；避免连续分镜和多格拼贴。",
    character: "突出角色身份、外貌、发型、服装、辨识特征和设定图排版，不混入场景或道具设定要求。",
    prop: "突出道具形状、结构、材质、颜色和设定图展示方式，不混入角色或场景设定要求。",
    scene: "突出空间结构、环境、材质、陈设、光线与氛围；需要俯视布局时明确写出俯视平面布局和位置关系。",
};

function defaultMode(type: CanvasNodeData["type"]): CanvasNodeGenerationMode {
    return type === CanvasNodeType.Text ? "text" : type === CanvasNodeType.Video ? "video" : type === CanvasNodeType.Audio ? "audio" : "image";
}

function buildNodeConfig(globalConfig: AiConfig, node: CanvasNodeData, mode: CanvasNodeGenerationMode): AiConfig {
    const defaultModel = mode === "image" ? globalConfig.imageModel : mode === "video" ? globalConfig.videoModel : mode === "audio" ? globalConfig.audioModel : globalConfig.textModel;
    const model = node.metadata?.model || defaultModel || (mode === "audio" ? defaultConfig.audioModel : globalConfig.model || defaultConfig.model);
    const channelId = node.metadata?.channelId || "";
    const imageChannelId = mode === "image" ? channelId || globalConfig.imageChannelId : globalConfig.imageChannelId;
    const videoChannelId = mode === "video" ? channelId || globalConfig.videoChannelId : globalConfig.videoChannelId;
    const textChannelId = mode === "text" ? channelId || globalConfig.textChannelId : globalConfig.textChannelId;
    const audioChannelId = mode === "audio" ? channelId || globalConfig.audioChannelId : globalConfig.audioChannelId;
    const activeChannelId = mode === "image" ? imageChannelId : mode === "video" ? videoChannelId : mode === "text" ? textChannelId : mode === "audio" ? audioChannelId || globalConfig.activeChannelId : globalConfig.activeChannelId;
    return {
        ...globalConfig,
        model,
        videoModel: mode === "video" ? model : globalConfig.videoModel,
        activeChannelId,
        imageChannelId,
        videoChannelId,
        textChannelId,
        audioChannelId,
        quality: node.metadata?.quality || globalConfig.quality || defaultConfig.quality,
        size: isPanoramaNodeType(node.type) ? PANORAMA_IMAGE_SIZE : node.metadata?.size || (mode === "video" ? globalConfig.videoSize || defaultConfig.videoSize : globalConfig.size || defaultConfig.size),
        videoSeconds: node.metadata?.seconds || globalConfig.videoSeconds || defaultConfig.videoSeconds,
        vquality: node.metadata?.vquality || globalConfig.vquality || defaultConfig.vquality,
        videoMode: node.metadata?.mode || globalConfig.videoMode || defaultConfig.videoMode,
        videoNegativePrompt: node.metadata?.negativePrompt || globalConfig.videoNegativePrompt || defaultConfig.videoNegativePrompt,
        videoMultiShot: node.metadata?.multiShot || globalConfig.videoMultiShot || defaultConfig.videoMultiShot,
        videoShotType: node.metadata?.shotType || globalConfig.videoShotType || defaultConfig.videoShotType,
        videoGenerateAudio: node.metadata?.generateAudio || globalConfig.videoGenerateAudio || defaultConfig.videoGenerateAudio,
        videoCharacterOrientation: node.metadata?.characterOrientation || globalConfig.videoCharacterOrientation || defaultConfig.videoCharacterOrientation,
        videoWatermark: node.metadata?.watermark || globalConfig.videoWatermark || defaultConfig.videoWatermark,
        audioVoice: node.metadata?.audioVoice || globalConfig.audioVoice || defaultConfig.audioVoice,
        audioFormat: node.metadata?.audioFormat || globalConfig.audioFormat || defaultConfig.audioFormat,
        audioSpeed: node.metadata?.audioSpeed || globalConfig.audioSpeed || defaultConfig.audioSpeed,
        audioInstructions: node.metadata?.audioInstructions || globalConfig.audioInstructions || defaultConfig.audioInstructions,
        grokTtsVoice: node.metadata?.grokTtsVoice || globalConfig.grokTtsVoice || defaultConfig.grokTtsVoice,
        grokTtsLanguage: node.metadata?.grokTtsLanguage || globalConfig.grokTtsLanguage || defaultConfig.grokTtsLanguage,
        grokTtsFormat: node.metadata?.grokTtsFormat || globalConfig.grokTtsFormat || defaultConfig.grokTtsFormat,
        grokTtsSpeed: node.metadata?.grokTtsSpeed || globalConfig.grokTtsSpeed || defaultConfig.grokTtsSpeed,
        glmTtsVoice: node.metadata?.glmTtsVoice || globalConfig.glmTtsVoice || defaultConfig.glmTtsVoice,
        glmTtsFormat: node.metadata?.glmTtsFormat || globalConfig.glmTtsFormat || defaultConfig.glmTtsFormat,
        glmTtsSpeed: node.metadata?.glmTtsSpeed || globalConfig.glmTtsSpeed || defaultConfig.glmTtsSpeed,
        mimoTtsVoice: node.metadata?.mimoTtsVoice || globalConfig.mimoTtsVoice || defaultConfig.mimoTtsVoice,
        mimoTtsFormat: node.metadata?.mimoTtsFormat || globalConfig.mimoTtsFormat || defaultConfig.mimoTtsFormat,
        mimoVoiceDesignPrompt: node.metadata?.mimoVoiceDesignPrompt || globalConfig.mimoVoiceDesignPrompt || defaultConfig.mimoVoiceDesignPrompt,
        geminiTtsVoice: node.metadata?.geminiTtsVoice || globalConfig.geminiTtsVoice || defaultConfig.geminiTtsVoice,
        count: String(node.metadata?.count || (mode === "image" ? globalConfig.canvasImageCount || globalConfig.count : globalConfig.count) || defaultConfig.count),
    };
}

function promptPlaceholder(mode: CanvasNodeGenerationMode, hasImageContent: boolean, hasTextContent: boolean) {
    if (mode === "video") return "描述要生成的视频内容";
    if (mode === "audio") return "描述要生成的音频内容";
    if (mode === "image") return hasImageContent ? "请输入你想要把这张图修改成什么" : "描述要生成的图片内容";
    return hasTextContent ? "请输入你想要将本段文本修改成什么" : "请输入你想要生成的文本内容";
}

function videoConfigPatch(key: keyof AiConfig, value: string) {
    if (key === "videoSeconds") return { seconds: value };
    if (key === "videoMode") return { mode: value };
    if (key === "videoNegativePrompt") return { negativePrompt: value };
    if (key === "videoMultiShot") return { multiShot: value };
    if (key === "videoShotType") return { shotType: value };
    if (key === "videoGenerateAudio") return { generateAudio: value };
    if (key === "videoCharacterOrientation") return { characterOrientation: value };
    if (key === "videoWatermark") return { watermark: value };
    return { [key]: value };
}

function audioConfigPatch(key: CanvasAudioSettingKey, value: string): Partial<CanvasNodeMetadata> {
    return { [key]: value } as Partial<CanvasNodeMetadata>;
}

"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowUp, ChevronDown, Maximize2, WandSparkles } from "lucide-react";
import { App, Button, Dropdown, Modal, Tooltip } from "antd";
import { ModelPicker } from "@/components/model-picker";
import { getErrorMessage } from "@/lib/error-message";
import { buildSeedAudioPrompt, isSeedAudioModel, remapSeedAudioReferenceMarkers, resolveSeedAudioConfig, type SeedAudioConfig } from "@/lib/seed-audio";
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
import { CanvasImagePromptAssistant } from "./canvas-image-prompt-assistant";
import { requestImageQuestion, type ChatCompletionMessage } from "@/services/api/image";
import { imagePromptContext } from "../utils/canvas-image-prompt-context";
import { compileImagePrompt, imagePromptKindLabels, type CanvasImagePromptKind } from "../utils/canvas-kinema-prompt";
import { imageToDataUrl } from "@/services/image-storage";
import { useUserStore } from "@/stores/use-user-store";
export type { CanvasVideoFrameOption };
import { LogoLoader } from "@/components/logo-loader";

const promptPolishKinds = [
    { key: "storyboard", label: "分镜图（单帧剧情画面）" },
    { key: "character", label: "角色图（三视设定）" },
    { key: "prop", label: "道具图（三视图与细节）" },
    { key: "scene", label: "场景图（连续全幅场景）" },
];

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
    const [assistantOpen, setAssistantOpen] = useState(false);
    const [assistantKind, setAssistantKind] = useState<CanvasImagePromptKind>(node.metadata?.imagePromptKind ?? "storyboard");
    const [promptBusy, setPromptBusy] = useState(false);
    const [polishing, setPolishing] = useState(false);
    const [promptLibraryOpen, setPromptLibraryOpen] = useState(false);
    const polishRequestRef = useRef(0);
    const { message } = App.useApp();
    const textConfig = { ...buildNodeConfig(globalConfig, node, "text"), model: globalConfig.textModel || defaultConfig.textModel, textChannelId: globalConfig.textChannelId, activeChannelId: globalConfig.textChannelId };
    const openPromptPolish = async (kind: CanvasImagePromptKind) => {
        if (promptBusy || polishing || isRunning) return;
        if (!textConfig.model?.trim() || !textConfig.textModels.includes(textConfig.model)) {
            message.warning("请先配置文本模型，再美化提示词");
            return;
        }
        const currentPrompt = prompt.trim();
        const context = imagePromptContext(node, connectedNodes, mentionReferences);
        const upstreamText = context.sources.map((source) => ({ title: source.title, text: source.text, prompt: source.prompt, fields: source.fields })).filter((source) => source.text || source.prompt || source.fields);
        if (!currentPrompt && !upstreamText.length) {
            message.warning("请先填写提示词，或连接包含文字／属性的节点");
            return;
        }
        const requestId = ++polishRequestRef.current;
        const requestNodeId = node.id;
        const session = useUserStore.getState();
        const draft = node.metadata?.imagePromptDraft?.kind === kind ? node.metadata.imagePromptDraft : { kind };
        const referenceRoles = context.images.map((image, index) => ({ label: `@图片${index + 1}`, role: "参考图的实际画面内容与视觉属性" }));
        const typeRules = compileImagePrompt(draft, { includeTypeRules: true, hasTemplate: Boolean(draft.templateIds?.length), referenceRoles });
        const messages: ChatCompletionMessage[] = [
            { role: "system", content: `你是图像生成提示词优化器。将输入整理成一条完整、可直接生图的最终 prompt。类型：${imagePromptKindLabels[kind]}。保留当前 prompt、上游文字及属性中已有的明确事实与创作意图，不臆造信息；去除节点说明和元数据格式；完整落实给定类型规则。只返回 prompt 正文，不输出解释、标题或 markdown。` },
            { role: "user", content: `当前 prompt 框内容：\n${currentPrompt || "（为空）"}\n\n上游文字与属性：\n${JSON.stringify(upstreamText)}\n\n类型规则（必须落实）：\n${typeRules}` },
        ];
        setPolishing(true);
        setPromptBusy(true);
        try {
            const result = await requestImageQuestion(textConfig, messages, () => {});
            const currentSession = useUserStore.getState();
            if (currentSession.sessionVersion !== session.sessionVersion || currentSession.user?.id !== session.user?.id || currentSession.token !== session.token || !currentSession.isReady) throw new Error("登录状态已变化，精修结果未保存");
            if (polishRequestRef.current !== requestId || node.id !== requestNodeId) return;
            const polishedPrompt = result.trim().replace(/^```(?:\w+)?\s*|\s*```$/gu, "").trim();
            if (!polishedPrompt) throw new Error("模型未返回有效提示词");
            await saveConfig(node.id, { prompt: polishedPrompt });
            if (polishRequestRef.current !== requestId || node.id !== requestNodeId) return;
            updatePrompt(polishedPrompt, true);
            message.success("提示词已精修并保存");
        } catch (error) {
            if (polishRequestRef.current === requestId && node.id === requestNodeId) message.error(getErrorMessage(error, "提示词精修失败，原内容已保留"));
        } finally {
            if (polishRequestRef.current === requestId) {
                setPolishing(false);
                setPromptBusy(false);
            }
        }
    };
    const openPromptAssistant = () => {
        setAssistantKind(node.metadata?.imagePromptKind ?? "storyboard");
        setAssistantOpen(true);
    };
    const promptLines = Math.min(10, Math.max(3, prompt.split("\n").length));
    const promptHeight = promptLines * 20 + 36;
    const price = modelCosts?.find((item) => item.model === config.model);
    const priceLabel = describeModelPrice(price) === "未定价" ? "未定价" : price?.type === "audio" ? `${price.audio?.credits} 点/次` : "按量结算";

    useEffect(() => {
        const previous = previousPromptRef.current;
        setPrompt((current) => previous.id !== node.id || current === previous.value ? sourcePrompt : current);
        previousPromptRef.current = { id: node.id, value: sourcePrompt };
    }, [node.id, sourcePrompt]);

    const updatePrompt = (value: string, force = false) => {
        if (promptBusy && !force) return;
        setPrompt(value);
        onPromptChange(node.id, value);
    };


    const canSubmit = Boolean(prompt.trim()) || (isPanorama && (hasImageContent || mentionReferences.length > 0));

    const submit = async (nextPrompt?: string) => {
        const text = (typeof nextPrompt === "string" ? nextPrompt : prompt).trim();
        if ((!text && !canSubmit) || isRunning || submitting || promptBusy) return;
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
                <div className="mb-1 flex items-start justify-between gap-2">
                    <div className="min-w-0 flex-1">
                        <CanvasNodeReferenceBar nodeId={node.id} connectedNodes={connectedNodes} onDisconnect={onDisconnectReference} onStartSelection={onStartReferenceSelection} onInsertReference={(reference) => insertReferenceRef.current?.(reference)} trailing={<CanvasPromptLibrary onSelect={updatePrompt} inline open={promptLibraryOpen} onOpenChange={setPromptLibraryOpen} />} />
                    </div>
                    <div className="flex shrink-0 items-center gap-0.5">
                        {mode === "image" && !isPanorama ? <div className="flex items-center gap-0.5"><Dropdown trigger={["click"]} placement="bottomRight" menu={{ items: promptPolishKinds, onClick: ({ key }) => openPromptPolish(key as CanvasImagePromptKind) }} disabled={promptBusy || isRunning}><Button type="text" className="!h-7 !rounded-md !px-2 !text-xs" style={{ color: theme.node.muted }} icon={<WandSparkles className="size-3.5" />} disabled={promptBusy || isRunning} aria-label="按类型美化提示词">美化提示词<ChevronDown className="ml-1 size-3" /></Button></Dropdown><Button type="text" className="!h-7 !rounded-md !px-2 !text-xs" style={{ color: theme.node.muted }} disabled={promptBusy || isRunning} onClick={openPromptAssistant} aria-label="打开提示词助手">提示词助手</Button></div> : null}
                        <Tooltip title="放大编辑">
                            <Button type="text" className="!h-7 !w-7 !min-w-7 !rounded-md !bg-transparent !p-0" style={{ color: theme.node.muted }} icon={<Maximize2 className="size-3.5" />} disabled={promptBusy} onClick={() => setExpanded(true)} aria-label="放大编辑" />
                        </Tooltip>
                    </div>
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
                        readOnly={promptBusy}
                        className="thin-scrollbar w-full resize-none rounded-xl px-3 py-2 text-sm leading-5 outline-none"
                        style={{ height: promptHeight, minHeight: 96, maxHeight: 236, background: theme.node.fill, color: theme.node.text, transition: "height 160ms ease" }}
                        placeholder={isPanorama ? "描述想生成的全景，或上传/连接图片作为参考" : mode === "audio" && isSeedAudioModel(config.model) ? "描述对白、音效和背景氛围；需要说出的正文请放在引号内" : promptPlaceholder(mode, hasImageContent, hasTextContent)}
                    />
                    {promptBusy ? <div className="absolute inset-x-0 bottom-0 top-9 z-10 flex items-center justify-center rounded-xl" style={{ background: `${theme.node.fill}e6`, color: theme.node.text }}><LogoLoader size={30} label={polishing ? "正在美化提示词" : "正在处理提示词"} /></div> : null}
                    {mode === "audio" && isSeedAudioModel(config.model) ? <p className="mt-1 text-xs leading-5" style={{ color: theme.node.muted }} aria-live="polite">{Array.from(buildSeedAudioPrompt(prompt, config.audioInstructions)).length}/3000 字符（含声音指令）；人声正文建议控制在 400 字符以内。</p> : null}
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
                                onSeedAudioReferenceOrderChange={(previous, next) => {
                                    updatePrompt(remapSeedAudioReferenceMarkers(prompt, previous, next));
                                    onConfigChange(node.id, { audioInstructions: remapSeedAudioReferenceMarkers(config.audioInstructions, previous, next) });
                                }}
                                buttonClassName="!h-9 !w-[136px] !shrink-0 !justify-start !rounded-xl !px-2.5"
                                onConfigChange={(key, value) => onConfigChange(node.id, audioConfigPatch(key, value, config))}
                            />
                        </>
                    ) : (
                        <ModelPicker config={config} value={config.model} channelId={config.textChannelId} onChange={(model, channelId) => onConfigChange(node.id, { model, channelId })} capability="text" onMissingConfig={() => openUserSettings("models", true)} />
                    )}
                    {mode === "video" || (mode === "image" && !isPanorama) ? (
                        <CanvasCameraControl value={node.metadata?.cameraControl} onChange={(cameraControl) => onConfigChange(node.id, { cameraControl })} buttonClassName="!h-9 !min-w-[80px] !justify-start !rounded-xl !px-2.5" />
                    ) : null}
                </div>
                <Button type="primary" title={describeModelPrice(price)} className="!h-8 !min-w-12 shrink-0 !rounded-lg !px-2.5" loading={false} disabled={isRunning || promptBusy || !canSubmit} onClick={() => void submit()} aria-label="生成">
                    <span className="flex items-center gap-1">
                        <span className="inline-flex items-center gap-1 text-[11px] font-medium tabular-nums">
                            <CreditSymbol />
                            {priceLabel}
                        </span>
                        {submitting || isRunning ? <LogoLoader size={14} /> : <ArrowUp className="size-3.5" />}
                    </span>
                </Button>
            </div>
            {configError ? <p role="alert" className="mt-2 text-xs" style={{ color: theme.node.muted }}>{configError}</p> : null}
            <Modal title={<div className="flex items-center gap-2"><Maximize2 className="size-4" />编辑提示词</div>} open={expanded} centered width="min(860px, calc(100vw - 24px))" onCancel={() => !promptBusy && setExpanded(false)} destroyOnHidden
                styles={{ body: { paddingTop: 16, maxHeight: "calc(100dvh - 220px)", overflowY: "auto" }, footer: { marginTop: 20 } }}
                footer={<div className="flex flex-wrap items-center justify-between gap-3 border-t pt-4" style={{ borderColor: theme.toolbar.border }}>
                    <span className="text-xs" style={{ color: theme.node.muted }}>与节点输入同步 · {prompt.length} 字</span>
                    <Button type="primary" className="!h-9 !rounded-lg !px-5" disabled={promptBusy} onClick={() => setExpanded(false)}>完成编辑</Button>
                </div>}>
                <div data-canvas-no-zoom className="space-y-4" onWheelCapture={(event) => event.stopPropagation()}>
                    <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
                        <div className="min-w-0 flex-1"><div className="mb-2 text-xs font-medium" style={{ color: theme.node.muted }}>参考内容</div>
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
                        </div>
                        {mode === "image" && !isPanorama ? <div className="flex shrink-0 items-center gap-1"><Dropdown trigger={["click"]} placement="bottomRight" menu={{ items: promptPolishKinds, onClick: ({ key }) => openPromptPolish(key as CanvasImagePromptKind) }} disabled={promptBusy || isRunning}><Button type="text" className="!h-9 !rounded-lg !px-3" style={{ color: theme.node.text }} icon={<WandSparkles className="size-4" />} disabled={promptBusy || isRunning} aria-label="按类型美化提示词">美化提示词<ChevronDown className="ml-1 size-3" /></Button></Dropdown><Button type="text" className="!h-9 !shrink-0 !rounded-lg !px-3" style={{ color: theme.node.text }} disabled={promptBusy || isRunning} onClick={openPromptAssistant} aria-label="打开提示词助手">提示词助手</Button></div> : null}
                    </div>
                    <div className="space-y-2"><div className="text-sm font-medium">提示词内容</div>
                    <CanvasPromptChipInput
                        value={prompt}
                        references={mentionReferences}
                        onChange={updatePrompt}
                        onInsertReferenceReady={(insert) => {
                            expandedInsertReferenceRef.current = insert;
                        }}
                        readOnly={promptBusy}
                        className="thin-scrollbar h-[min(48dvh,480px)] min-h-48 w-full cursor-text overflow-y-auto rounded-xl border p-4 text-[15px] leading-7 outline-none"
                        style={{ background: theme.node.fill, borderColor: theme.toolbar.border, color: theme.node.text }}
                        onContextMenuOpen={onContextMenuOpen}
                        onContextMenuError={onContextMenuError}
                        placeholder={isPanorama ? "描述想生成的全景，或上传/连接图片作为参考" : promptPlaceholder(mode, hasImageContent, hasTextContent)}
                    />
                    </div>
                    {mode === "image" && !isPanorama ? <p className="text-xs leading-5" style={{ color: theme.node.muted }}>使用提示词助手整理画风、主体和构图；有关联上下文时会一并分析，确认后再应用。</p> : null}
                </div>
            </Modal>
            <CanvasImagePromptAssistant
                key={node.id}
                open={assistantOpen}
                node={node}
                isRunning={isRunning}
                preferredKind={assistantKind}
                prompt={prompt}
                textConfig={textConfig}
                connectedNodes={connectedNodes}
                references={mentionReferences}
                onOpenChange={setAssistantOpen}
                onBusyChange={setPromptBusy}
                onApply={async (semanticPrompt, patch) => {
                    await saveConfig(node.id, { ...patch, prompt: semanticPrompt });
                    updatePrompt(semanticPrompt, true);
                }}
            />
        </div>
    );
}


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
        audioInstructions: node.metadata?.audioInstructions ?? globalConfig.audioInstructions ?? defaultConfig.audioInstructions,
        seedAudio: resolveSeedAudioConfig({ ...globalConfig.seedAudio, ...node.metadata?.seedAudio }),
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

function audioConfigPatch(key: CanvasAudioSettingKey, value: string | Partial<SeedAudioConfig>, config: AiConfig): Partial<CanvasNodeMetadata> {
    return key === "seedAudio" && typeof value !== "string" ? { seedAudio: { ...config.seedAudio, ...value } } : { [key]: value } as Partial<CanvasNodeMetadata>;
}

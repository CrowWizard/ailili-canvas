"use client";

import { useMemo } from "react";
import { ArrowUp, Box, Brain, ChevronDown, FolderOpen, ImageIcon, Mic, Plus, Square, Upload, Video } from "lucide-react";
import { Button, Dropdown, Switch } from "antd";

import { ModelPicker } from "@/components/model-picker";
import { canvasThemes } from "@/lib/canvas-theme";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { useResolvedTheme } from "@/components/layout/force-dark-theme";
import { useUserStore } from "@/stores/use-user-store";
import { CanvasNodeType, type CanvasAgentConfig, type CanvasAssistantReference } from "../types";
import type { CanvasResourceReference } from "../utils/canvas-resource-references";
import { CanvasImageSettingsPopover } from "./canvas-image-settings-popover";
import { CanvasPromptChipInput } from "./canvas-prompt-chip-input";
import { CanvasVideoSettingsPopover } from "./canvas-video-settings-popover";
import { useVoiceInput } from "./use-voice-input";

export type CanvasAssistantComposerProps = {
    variant?: "canvas" | "home";
    prompt: string;
    isRunning: boolean;
    references: CanvasAssistantReference[];
    availableReferences?: CanvasResourceReference[];
    pendingReferences?: CanvasResourceReference[];
    agentConfig: CanvasAgentConfig;
    onAgentConfigChange: (patch: Partial<CanvasAgentConfig>) => void;
    onPromptChange: (prompt: string) => void;
    onReferenceIdsChange: (ids: string[]) => void;
    onSubmit: (prompt?: string, referenceIds?: string[]) => void | Promise<void>;
    onStop?: () => void;
    onOpenUpload: () => void;
    onOpenAssets: () => void;
    onPasteImage: (file: File) => void;
};

export function CanvasAssistantComposer({
    variant = "canvas", prompt, isRunning, references, availableReferences, pendingReferences,
    agentConfig, onAgentConfigChange, onPromptChange, onReferenceIdsChange,
    onSubmit, onStop, onOpenUpload, onOpenAssets, onPasteImage,
}: CanvasAssistantComposerProps) {
    const voice = useVoiceInput(prompt, onPromptChange);
    const listening = voice.state !== "idle";
    const theme = canvasThemes[useResolvedTheme()];
    const effectiveConfig = useEffectiveConfig();
    const token = useUserStore((state) => state.token);
    const directoryReady = useConfigStore((state) => state.isModelDirectoryReady);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const textModel = agentConfig.textModel || effectiveConfig.textModel || effectiveConfig.model;
    const textChannelId = agentConfig.textModel ? agentConfig.textChannelId || "" : effectiveConfig.textChannelId || effectiveConfig.activeChannelId;
    const textModelUnavailable = Boolean(token && directoryReady && textModel && !effectiveConfig.textModels.includes(textModel));
    const textConfig = useMemo(() => ({ ...effectiveConfig, model: textModel, textModel, activeChannelId: textChannelId, textChannelId }), [effectiveConfig, textChannelId, textModel]);
    const imageConfig = useMemo(() => ({ ...effectiveConfig, quality: agentConfig.imageQuality, size: agentConfig.imageSize }), [agentConfig.imageQuality, agentConfig.imageSize, effectiveConfig]);
    const videoConfig = useMemo(() => ({ ...effectiveConfig, vquality: agentConfig.videoQuality, size: agentConfig.videoSize }), [agentConfig.videoQuality, agentConfig.videoSize, effectiveConfig]);
    const promptReferences = useMemo(() => {
        const seen = new Set<string>();
        return [...(availableReferences || []), ...references.map(assistantToPromptReference)].filter((reference) => {
            if (seen.has(reference.nodeId)) return false;
            seen.add(reference.nodeId);
            return true;
        });
    }, [availableReferences, references]);
    const submit = (nextPrompt = prompt, referenceIds = references.map((reference) => reference.id)) => onSubmit(nextPrompt, referenceIds);

    return (
        <div className={variant === "home" ? undefined : "px-3 pb-3"} onWheelCapture={(event) => event.stopPropagation()}>
            <div className={`${variant === "home" ? "rounded-[20px]" : "rounded-xl"} border px-3 pb-2.5 pt-2.5`} style={{ background: variant === "home" ? "#1c1c1f" : theme.toolbar.panel, borderColor: theme.node.stroke }}>
                {textModelUnavailable ? <div role="alert" className="mb-3 text-xs leading-5 text-[var(--destructive)]">当前模型「{textModel}」已停用或移除，请重新选择。</div> : null}
                <CanvasPromptChipInput
                    value={prompt}
                    references={promptReferences}
                    pendingReferences={pendingReferences}
                    onChange={onPromptChange}
                    onReferenceIdsChange={onReferenceIdsChange}
                    onPasteImage={onPasteImage}
                    onSubmit={submit}
                    className={`thin-scrollbar ${variant === "home" ? "min-h-12" : "min-h-20"} max-h-[220px] w-full px-1 py-0 text-sm leading-5`}
                    style={{ color: theme.node.text }}
                    placeholder={variant === "home" ? "说出你的创意，帮你在画布中实现…" : "描述创作目标，或让我继续操作画布"}
                    placeholderClassName="!left-1 !top-0"
                />
                <div className="mt-2 flex flex-wrap items-center gap-2" role="group" aria-label="Agent 创作设置">
                    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1">
                        <Dropdown trigger={["click"]} menu={{
                            items: [
                                { key: "upload", icon: <Upload className="size-4" />, label: "上传文件" },
                                { key: "assets", icon: <FolderOpen className="size-4" />, label: "我的素材" },
                            ],
                            onClick: ({ key }) => (key === "upload" ? onOpenUpload() : onOpenAssets()),
                        }}>
                            <Button type="text" shape="circle" className="!size-8 !min-w-8 !shrink-0 !rounded-md hover:!bg-[var(--surface-hover)]" style={{ color: theme.node.text }} icon={<Plus className="size-5" />} aria-label="添加素材" title="添加素材" />
                        </Dropdown>
                        <div className="relative min-w-0 max-w-40" style={{ color: theme.node.text }}>
                            <Box className="pointer-events-none absolute left-2 top-2 z-10 size-4" aria-hidden />
                            {token ? <ModelPicker
                                className="!h-8 !max-w-40 !rounded-md !pl-8 !pr-2 !text-xs !shadow-none"
                                config={textConfig} value={textModel} channelId={textChannelId} capability="text" disabled={isRunning}
                                onChange={(model, channelId) => { if (!isRunning) onAgentConfigChange({ textModel: model, textChannelId: channelId || "" }); }}
                                onMissingConfig={() => openUserSettings("models", true)}
                            /> : <Button type="text" className="!h-8 !rounded-md !pl-8 !pr-2 !text-xs" style={{ color: theme.node.text }} onClick={() => useUserStore.getState().requestLogin()} aria-label="选择模型">
                                选择模型<ChevronDown className="size-3.5" aria-hidden />
                            </Button>}
                        </div>
                        <CanvasImageSettingsPopover
                            config={imageConfig} placement="topLeft" showCount={false}
                            buttonIcon={<ImageIcon className="size-3.5" />}
                            buttonClassName="!h-8 !max-w-[116px] !justify-start !rounded-lg !border !border-[var(--workspace-border)] !px-2"
                            onConfigChange={(key, value) => {
                                if (key === "quality") onAgentConfigChange({ imageQuality: value });
                                else if (key === "size") onAgentConfigChange({ imageSize: value });
                            }}
                        />
                        <CanvasVideoSettingsPopover
                            config={videoConfig} placement="topLeft" visualOnly
                            buttonIcon={<Video className="size-3.5" />}
                            buttonClassName="!h-8 !max-w-[124px] !justify-start !rounded-lg !border !border-[var(--workspace-border)] !px-2"
                            onConfigChange={(key, value) => {
                                if (key === "vquality") onAgentConfigChange({ videoQuality: value });
                                else if (key === "size") onAgentConfigChange({ videoSize: value });
                            }}
                        />
                        <Switch size="small" checked={agentConfig.autoSubmitMedia !== false} onChange={(checked) => onAgentConfigChange({ autoSubmitMedia: checked })} title="自动提交媒体生成" aria-label="自动提交媒体生成" />
                        <button type="button" className="grid size-8 shrink-0 place-items-center rounded-md text-xs transition-colors hover:bg-[var(--surface-hover)]"
                            style={agentConfig.reasoningEnabled ? { background: theme.toolbar.activeBg, color: theme.toolbar.activeText } : { color: theme.node.text }}
                            aria-pressed={Boolean(agentConfig.reasoningEnabled)} title={agentConfig.reasoningEnabled ? "推理已开启" : "推理已关闭"}
                            aria-label={agentConfig.reasoningEnabled ? "推理已开启" : "推理已关闭"}
                            onClick={() => onAgentConfigChange({ reasoningEnabled: !agentConfig.reasoningEnabled })}>
                            <Brain className="size-4" />
                        </button>
                    </div>
                    <div className="ml-auto flex shrink-0 self-end items-center gap-1">
                        {listening ? <span role="status" className="text-xs text-[var(--weak-foreground)]">{voice.state === "finishing" ? "识别中…" : "录音中…"}</span> : null}
                        <Button type="text" shape="circle" className="!size-8 !min-w-8 !rounded-md hover:!bg-[var(--surface-hover)]" style={{ color: listening ? "var(--destructive)" : theme.node.text }} icon={<Mic className="size-4" />} aria-label={listening ? "停止语音输入" : "语音输入"} title={listening ? "停止语音输入" : "语音输入"} aria-pressed={listening} onClick={voice.toggle} />
                        <Button type="primary" shape="circle"
                            className={variant === "home" ? "!size-9 !min-w-9 !rounded-full !border-0 !bg-[#338cff] !text-white disabled:!opacity-50" : "!size-9 !min-w-9 !rounded-lg"}
                            disabled={!isRunning && (!prompt.trim() || textModelUnavailable || Boolean(token && !textModel))}
                            onClick={() => (isRunning ? onStop?.() : void submit())}
                            aria-label={isRunning ? "停止" : "发送"}
                            icon={isRunning ? <Square className="size-4 fill-current" /> : <ArrowUp className="size-4" />}
                        />
                    </div>
                </div>
            </div>
        </div>
    );
}

export function assistantToPromptReference(reference: CanvasAssistantReference): CanvasResourceReference {
    const kind = reference.type === CanvasNodeType.Video ? "video" : reference.type === CanvasNodeType.Audio ? "audio" : reference.type === CanvasNodeType.Text ? "text" : "image";
    return { id: reference.id, nodeId: reference.id, kind, label: reference.label || reference.title, title: reference.title, previewUrl: reference.dataUrl || reference.url, text: reference.text, active: true };
}

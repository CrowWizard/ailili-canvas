"use client";

import { useMemo, useRef, useState } from "react";
import { ArrowUp, Brain, Check, FolderOpen, ImageIcon, Menu, Mic, Sparkles, Square, Upload, Video, X } from "lucide-react";
import { App, Button, Dropdown, Input, List, Popover, Switch, Tabs } from "antd";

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

type AgentSkillOption = { id: string; name: string; description: string; source: "system" | "user"; enabled: boolean };

export type CanvasAssistantComposerProps = {
    variant?: "canvas" | "home";
    prompt: string;
    isRunning: boolean;
    references: CanvasAssistantReference[];
    availableReferences?: CanvasResourceReference[];
    pendingReferences?: CanvasResourceReference[];
    agentConfig: CanvasAgentConfig;
    skills?: AgentSkillOption[];
    selectedSkillIds?: string[];
    onSkillToggle?: (id: string) => void;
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
    variant = "canvas",
    prompt,
    isRunning,
    references,
    availableReferences,
    pendingReferences,
    agentConfig,
    skills = [],
    selectedSkillIds = [],
    onSkillToggle = () => undefined,
    onAgentConfigChange,
    onPromptChange,
    onReferenceIdsChange,
    onSubmit,
    onStop,
    onOpenUpload,
    onOpenAssets,
    onPasteImage,
}: CanvasAssistantComposerProps) {
    const { message } = App.useApp();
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
    const selectedSkills = useMemo(() => skills.filter((skill) => selectedSkillIds.includes(skill.id)), [selectedSkillIds, skills]);
    const systemSkills = useMemo(() => skills.filter((skill) => skill.source === "system"), [skills]);
    const userSkills = useMemo(() => skills.filter((skill) => skill.source === "user"), [skills]);
    const submit = (nextPrompt = prompt, referenceIds = references.map((reference) => reference.id)) => onSubmit(nextPrompt, referenceIds);

    const modelControl = (
        <div className={variant === "home" ? "flex min-w-0 max-w-full basis-56 flex-wrap items-center gap-2" : "mb-2.5 flex min-w-0 items-center gap-2"}>
            <span className="shrink-0 text-xs" style={{ color: theme.node.muted }}>文本模型</span>
            {token ? (
                <ModelPicker
                    className={`!h-8 !min-w-0 !flex-1 !rounded-md !px-2 !text-xs !shadow-none ${variant === "home" ? "!basis-24" : ""}`}
                    config={textConfig}
                    value={textModel}
                    channelId={textChannelId}
                    capability="text"
                    disabled={isRunning}
                    fullWidth
                    onChange={(model, channelId) => {
                        if (!isRunning) onAgentConfigChange({ textModel: model, textChannelId: channelId || "" });
                    }}
                    onMissingConfig={() => openUserSettings("models", true)}
                />
            ) : (
                <Button type="text" className={`!h-8 !min-w-0 !flex-1 !rounded-md !text-xs ${variant === "home" ? "!basis-24" : ""}`} onClick={() => useUserStore.getState().requestLogin()}>
                    登录后选择模型
                </Button>
            )}
            {variant === "canvas" ? <span className="shrink-0 text-[11px]" style={{ color: theme.node.muted }}>{isRunning ? "运行中锁定" : "仅当前画布"}</span> : null}
        </div>
    );

    return (
        <div className={variant === "home" ? undefined : "px-3 pb-3"} onWheelCapture={(event) => event.stopPropagation()}>
            <div className={`${variant === "home" ? "rounded-[20px]" : "rounded-xl"} border px-3 pb-2.5 pt-2.5`} style={{ background: variant === "home" ? "#1c1c1f" : theme.toolbar.panel, borderColor: theme.node.stroke }}>
                {variant === "canvas" ? modelControl : null}
                {textModelUnavailable ? <div role="alert" className="mb-3 text-xs leading-5 text-[var(--destructive)]">当前文本模型「{textModel}」已停用或移除，请重新选择。</div> : null}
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
                {selectedSkills.length ? (
                    <div className="mt-2 flex flex-wrap items-center gap-1.5">
                        <span className="text-xs opacity-50">已加载到本轮 Agent：</span>
                        {selectedSkills.map((skill) => (
                            <button
                                key={skill.id}
                                type="button"
                                className="inline-flex max-w-full items-center gap-1 rounded-md border px-1.5 py-1 text-xs transition-opacity hover:opacity-70"
                                style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }}
                                title={`移除 ${skill.name}`}
                                onClick={() => onSkillToggle(skill.id)}
                            >
                                <Sparkles className="size-3 shrink-0" />
                                <span className="max-w-28 truncate">{skill.name}</span>
                                <X className="size-3 shrink-0 opacity-60" />
                            </button>
                        ))}
                    </div>
                ) : null}
                <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                    <div className={variant === "home" ? "flex min-w-[min(100%,11rem)] flex-1 flex-wrap items-center gap-1" : "flex min-w-0 flex-1 flex-wrap items-center gap-1"}>
                        {variant === "home" ? modelControl : null}
                        <Dropdown
                            trigger={["click"]}
                            menu={{
                                items: [
                                    { key: "upload", icon: <Upload className="size-4" />, label: "上传文件" },
                                    { key: "assets", icon: <FolderOpen className="size-4" />, label: "我的素材" },
                                ],
                                onClick: ({ key }) => (key === "upload" ? onOpenUpload() : onOpenAssets()),
                            }}
                        >
                            <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8 !rounded-md hover:!bg-[var(--surface-hover)]" style={{ color: theme.node.text }} icon={<Menu className="size-4" />} aria-label="添加素材" />
                        </Dropdown>
                        <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8 !rounded-md hover:!bg-[var(--surface-hover)]" style={{ color: listening ? "#ef4444" : theme.node.text }} icon={<Mic className="size-4" />} aria-label={listening ? "停止语音输入" : "语音输入"} title={listening ? "停止语音输入" : "语音输入"} aria-pressed={listening} onClick={voice.toggle} />
                        {listening ? <span className="text-xs text-[var(--weak-foreground)]">{voice.state === "finishing" ? "识别中…" : "录音中…"}</span> : null}
                        <Popover trigger="click" placement="topLeft" arrow={false} content={<SkillPicker systemSkills={systemSkills} userSkills={userSkills} selectedIds={selectedSkillIds} onToggle={onSkillToggle} />}>
                            <Button type="text" className="!h-8 !min-w-8 !gap-1 !rounded-md !px-2 text-xs font-medium hover:!bg-[var(--surface-hover)]" style={{ color: theme.node.text }} icon={<Sparkles className="size-4" />} aria-label="选择 Agent Skill">
                                <span className="text-xs">Skill{selectedSkills.length ? ` ${selectedSkills.length}/5` : ""}</span>
                            </Button>
                        </Popover>
                        <CanvasImageSettingsPopover
                            config={imageConfig}
                            placement="topLeft"
                            showCount={false}
                            buttonIcon={<ImageIcon className="size-3.5" />}
                            buttonClassName="!h-8 !max-w-[116px] !justify-start !rounded-md !px-2"
                            onConfigChange={(key, value) => {
                                if (key === "quality") onAgentConfigChange({ imageQuality: value });
                                else if (key === "size") onAgentConfigChange({ imageSize: value });
                            }}
                        />
                        <CanvasVideoSettingsPopover
                            config={videoConfig}
                            placement="topLeft"
                            visualOnly
                            buttonIcon={<Video className="size-3.5" />}
                            buttonClassName="!h-8 !max-w-[124px] !justify-start !rounded-md !px-2"
                            onConfigChange={(key, value) => {
                                if (key === "vquality") onAgentConfigChange({ videoQuality: value });
                                else if (key === "size") onAgentConfigChange({ videoSize: value });
                            }}
                        />
                        <Switch size="small" checked={agentConfig.autoSubmitMedia !== false} onChange={(checked) => onAgentConfigChange({ autoSubmitMedia: checked })} title="自动提交媒体生成" aria-label="自动提交媒体生成" />
                        <button
                            type="button"
                            className="grid size-8 place-items-center rounded-md text-xs transition-colors hover:bg-[var(--surface-hover)]"
                            style={agentConfig.reasoningEnabled ? { background: theme.toolbar.activeBg, color: theme.toolbar.activeText } : { color: theme.node.text }}
                            aria-pressed={Boolean(agentConfig.reasoningEnabled)}
                            title={agentConfig.reasoningEnabled ? "推理已开启" : "推理已关闭"}
                            aria-label={agentConfig.reasoningEnabled ? "推理已开启" : "推理已关闭"}
                            onClick={() => onAgentConfigChange({ reasoningEnabled: !agentConfig.reasoningEnabled })}
                        >
                            <Brain className="size-4" />
                        </button>
                    </div>
                    <Button
                        type="primary"
                        shape="circle"
                        className={variant === "home" ? "!size-9 !min-w-9 !rounded-full !border-0 !bg-[#338cff] !text-white disabled:!opacity-50" : "!size-9 !min-w-9 !rounded-lg"}
                        disabled={!isRunning && (!prompt.trim() || textModelUnavailable || Boolean(token && !textModel))}
                        onClick={() => (isRunning ? onStop?.() : void submit())}
                        aria-label={isRunning ? "停止" : "发送"}
                        icon={isRunning ? <Square className="size-4 fill-current" /> : <ArrowUp className="size-4" />}
                    />
                </div>
            </div>
        </div>
    );
}

function SkillPicker({ systemSkills, userSkills, selectedIds, onToggle }: { systemSkills: AgentSkillOption[]; userSkills: AgentSkillOption[]; selectedIds: string[]; onToggle: (id: string) => void }) {
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const [keyword, setKeyword] = useState("");
    const match = (skills: AgentSkillOption[]) => {
        const query = keyword.trim().toLowerCase();
        if (!query) return skills;
        return skills.filter((skill) => skill.name.toLowerCase().includes(query) || skill.description.toLowerCase().includes(query));
    };
    const renderSkills = (skills: AgentSkillOption[], emptyText: string) => (
        <List
            size="small"
            className="max-h-72 overflow-y-auto pr-1"
            dataSource={match(skills)}
            locale={{ emptyText }}
            renderItem={(skill) => {
                const selected = selectedIds.includes(skill.id);
                return (
                    <List.Item className="!border-0 !p-0">
                        <button
                            type="button"
                            disabled={!skill.enabled}
                            className="flex w-full items-start gap-2 rounded-lg px-2 py-2 text-left transition-colors hover:bg-[var(--surface-hover)] disabled:cursor-not-allowed disabled:opacity-40"
                            onClick={() => onToggle(skill.id)}
                        >
                            <span className="mt-0.5 grid size-4 shrink-0 place-items-center rounded border border-current/30">{selected ? <Check className="size-3" /> : null}</span>
                            <span className="min-w-0">
                                <span className="block truncate text-sm">{skill.name}</span>
                                {skill.description ? <span className="mt-0.5 block truncate text-xs text-[var(--weak-foreground)]">{skill.description}</span> : null}
                            </span>
                        </button>
                    </List.Item>
                );
            }}
        />
    );
    return (
        <div className="w-[min(18rem,calc(100vw-2rem))] py-1">
            <Input size="small" allowClear placeholder="搜索 Skill" value={keyword} onChange={(event) => setKeyword(event.target.value)} className="mb-2" />
            <Tabs
                className="[&_.ant-tabs-nav]:mb-2 [&_.ant-tabs-tab]:px-2 [&_.ant-tabs-tab-btn]:text-sm"
                tabBarExtraContent={
                    <Button
                        type="text"
                        size="small"
                        className="!px-1.5 text-xs"
                        onClick={() => openUserSettings("skills")}
                    >
                        管理技能
                    </Button>
                }
                items={[
                    { key: "user", label: `个人${userSkills.length ? ` (${userSkills.length})` : ""}`, children: renderSkills(userSkills, "暂无个人 Skill") },
                    { key: "system", label: `通用${systemSkills.length ? ` (${systemSkills.length})` : ""}`, children: renderSkills(systemSkills, "暂无通用 Skill") },
                ]}
            />
        </div>
    );
}

export function assistantToPromptReference(reference: CanvasAssistantReference): CanvasResourceReference {
    const kind = reference.type === CanvasNodeType.Video ? "video" : reference.type === CanvasNodeType.Audio ? "audio" : reference.type === CanvasNodeType.Text ? "text" : "image";
    return { id: reference.id, nodeId: reference.id, kind, label: reference.label || reference.title, title: reference.title, previewUrl: reference.dataUrl || reference.url, text: reference.text, active: true };
}

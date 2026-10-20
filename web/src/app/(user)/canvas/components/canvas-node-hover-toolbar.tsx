"use client";

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { App, Dropdown, Modal, Segmented, Tooltip } from "antd";
import { AudioLines, Copy, Download, Ellipsis, FolderPlus, GalleryHorizontalEnd, Globe2, Info, Maximize2, MessageSquare, Minus, MousePointer2, Music2, Plus, RefreshCw, Scissors, Settings2, Trash2, Upload, Video, WandSparkles } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { getErrorMessage } from "@/lib/error-message";
import { formatBytes, getDataUrlByteSize } from "@/lib/image-utils";
import { useCopyText } from "@/hooks/use-copy-text";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasNodeType, type CanvasNodeData, type ViewportTransform } from "../types";
import { isCanvasImageNodeType, isPanoramaNodeType } from "../utils/canvas-panorama";
import { ImageToolSettingsModal, type ImageToolbarSettingsTool } from "./canvas-image-toolbar-settings-modal";
import { IMAGE_QUICK_TOOLS_STORAGE_KEY, PANORAMA_QUICK_TOOLS_STORAGE_KEY, buildImageToolbarTools, defaultImageQuickToolIds, defaultPanoramaQuickToolIds, readImageQuickToolsConfig, type ImageQuickToolId } from "./canvas-image-toolbar-tools";

type CanvasNodeHoverToolbarProps = {
    node: CanvasNodeData | null;
    canExtractAudio: boolean;
    viewport: ViewportTransform;
    onKeep: (nodeId: string) => void;
    onLeave: () => void;
    onInfo: (node: CanvasNodeData) => void;
    onEditText: (node: CanvasNodeData) => void;
    onDecreaseFont: (node: CanvasNodeData) => void;
    onIncreaseFont: (node: CanvasNodeData) => void;
    onToggleDialog: (node: CanvasNodeData) => void;
    textSelectionEnabled?: boolean;
    onSelectText: (node: CanvasNodeData) => void;
    onCopyText: (node: CanvasNodeData) => void;
    onUpload: (node: CanvasNodeData) => void;
    onDownload: (node: CanvasNodeData) => void;
    onSaveAsset: (node: CanvasNodeData) => void;
    onUploadMediaToCloud: (node: CanvasNodeData) => void;
    onUploadImageToCloud: (node: CanvasNodeData) => void;
    onMaskEdit: (node: CanvasNodeData) => void;
    onCrop: (node: CanvasNodeData) => void;
    onSplit: (node: CanvasNodeData) => void;
    onUpscale: (node: CanvasNodeData) => void;
    onEnhance: (node: CanvasNodeData) => void;
    onAngle: (node: CanvasNodeData) => void;
    onLighting: (node: CanvasNodeData) => void;
    onNineGrid: (node: CanvasNodeData) => void;
    onImageOperations: (node: CanvasNodeData) => void;
    onViewImage: (node: CanvasNodeData) => void;
    onReversePrompt: (node: CanvasNodeData) => void;
    onRetry: (node: CanvasNodeData) => void;
    onToggleFreeResize: (node: CanvasNodeData) => void;
    onCaptureLastFrame: (node: CanvasNodeData) => void;
    onExtractAudio?: (node: CanvasNodeData) => void;
    onTrimAudio?: (node: CanvasNodeData) => void;
    onGeneratePanorama?: (node: CanvasNodeData) => void;
    onDelete: (node: CanvasNodeData) => void;
};

type ToolbarTool = {
    id: string;
    title: string;
    label: string;
    icon: ReactNode;
    onClick: () => void;
    active?: boolean;
    danger?: boolean;
};

export function CanvasNodeHoverToolbar({
    node,
    canExtractAudio,
    viewport,
    onKeep,
    onLeave,
    onInfo,
    onEditText,
    onDecreaseFont,
    onIncreaseFont,
    onToggleDialog,
    textSelectionEnabled = false,
    onUpload,
    onDownload,
    onSelectText,
    onCopyText,
    onSaveAsset,
    onUploadMediaToCloud,
    onUploadImageToCloud,
    onMaskEdit,
    onCrop,
    onSplit,
    onUpscale,
    onEnhance,
    onAngle,
    onLighting,
    onNineGrid,
    onImageOperations,
    onViewImage,
    onReversePrompt,
    onRetry,
    onToggleFreeResize,
    onCaptureLastFrame,
    onExtractAudio,
    onTrimAudio,
    onGeneratePanorama,
    onDelete,
}: CanvasNodeHoverToolbarProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [quickToolsConfigs, setQuickToolsConfigs] = useState(() => ({
        [IMAGE_QUICK_TOOLS_STORAGE_KEY]: { ids: defaultImageQuickToolIds, showLabels: true },
        [PANORAMA_QUICK_TOOLS_STORAGE_KEY]: { ids: defaultPanoramaQuickToolIds, showLabels: true },
    }));
    const [draftImageToolIds, setDraftImageToolIds] = useState<ImageQuickToolId[]>(defaultImageQuickToolIds);
    const [draftShowImageToolLabels, setDraftShowImageToolLabels] = useState(true);
    const [imageToolSettingsOpen, setImageToolSettingsOpen] = useState(false);
    const { message } = App.useApp();
    const copyText = useCopyText();
    const isPanorama = isPanoramaNodeType(node?.type);
    const quickToolsStorageKey = isPanorama ? PANORAMA_QUICK_TOOLS_STORAGE_KEY : IMAGE_QUICK_TOOLS_STORAGE_KEY;
    const { ids: quickImageToolIds, showLabels: showImageToolLabels } = quickToolsConfigs[quickToolsStorageKey];

    useEffect(() => {
        const readQuickToolsConfig = (storageKey: string, defaultIds: ImageQuickToolId[]) => {
            try {
                const stored = window.localStorage.getItem(storageKey);
                if (stored === null) return { ids: defaultIds, showLabels: true };
                const config = readImageQuickToolsConfig(JSON.parse(stored) as unknown);
                return storageKey === PANORAMA_QUICK_TOOLS_STORAGE_KEY ? { ...config, ids: config.ids.filter((id) => id !== "replace") } : config;
            } catch {
                try {
                    window.localStorage.removeItem(storageKey);
                } catch {
                    // Ignore unavailable storage and use defaults.
                }
                return { ids: defaultIds, showLabels: true };
            }
        };

        setQuickToolsConfigs({
            [IMAGE_QUICK_TOOLS_STORAGE_KEY]: readQuickToolsConfig(IMAGE_QUICK_TOOLS_STORAGE_KEY, defaultImageQuickToolIds),
            [PANORAMA_QUICK_TOOLS_STORAGE_KEY]: readQuickToolsConfig(PANORAMA_QUICK_TOOLS_STORAGE_KEY, defaultPanoramaQuickToolIds),
        });
    }, []);

    useEffect(() => {
        setImageToolSettingsOpen(false);
    }, [node?.id]);

    if (!node) return null;

    const left = viewport.x + (node.position.x + node.width / 2) * viewport.k;
    const top = viewport.y + node.position.y * viewport.k - 14;
    const isImage = isCanvasImageNodeType(node.type);
    const isVideo = node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose;
    const isAudio = node.type === CanvasNodeType.Audio;
    const hasImage = isImage && Boolean(node.metadata?.content);
    const hasVideo = isVideo && Boolean(node.metadata?.content);
    const hasAudio = isAudio && Boolean(node.metadata?.content);
    const isText = node.type === CanvasNodeType.Text;
    const isConfig = node.type === CanvasNodeType.Config;
    const isImageGroup = node.type === CanvasNodeType.Group && Boolean(node.metadata?.imageGroup);
    const isSequenceOutput = node.type === CanvasNodeType.Video && Boolean(node.metadata?.sequenceOutput);
    const canRetry = node.metadata?.status === "error";
    const canOpenDialog = !isSequenceOutput && node.type !== CanvasNodeType.VideoCompose && (isText || hasImage || isVideo);
    const quickImageToolIdSet = new Set(quickImageToolIds);
    const copyImagePrompt = (target: CanvasNodeData) => {
        const prompt = (isPanoramaNodeType(target.type) ? target.metadata?.panoramaSourcePrompt : target.metadata?.prompt)?.trim();
        if (!prompt) {
            message.warning("暂无可复制的提示词");
            return;
        }
        copyText(prompt, "提示词已复制");
    };
    const imageTools = buildImageToolbarTools(node, { onUpload, onToggleFreeResize, onMaskEdit, onCrop, onSplit, onUpscale, onEnhance, onAngle, onLighting, onNineGrid, onViewImage, onCopyPrompt: copyImagePrompt, onReversePrompt }).filter(
        (tool) => !isPanorama || !["replace", "angle", "lighting", "nineGrid", "maskEdit"].includes(tool.id),
    );

    function openImageToolSettings() {
        onKeep(node!.id);
        setDraftImageToolIds(quickImageToolIds);
        setDraftShowImageToolLabels(showImageToolLabels);
        setImageToolSettingsOpen(true);
    }

    const baseToolbarTools: ToolbarTool[] = [
        { id: "info", title: "查看节点信息", label: "信息", icon: <Info className="size-4" />, onClick: () => onInfo(node) },
        { id: "delete", title: "移除节点", label: "删除", icon: <Trash2 className="size-4" />, onClick: () => onDelete(node), danger: true },
    ];
    const textToolbarTools: ToolbarTool[] = [
        { id: "selectText", title: "选择文字", label: "选择", icon: <MousePointer2 className="size-3.5" />, active: textSelectionEnabled, onClick: () => onSelectText(node) },
        { id: "copyText", title: "复制全文", label: "复制", icon: <Copy className="size-3.5" />, onClick: () => onCopyText(node) },
        { id: "editText", title: "放大编辑", label: "放大编辑", icon: <Maximize2 className="size-3.5" />, onClick: () => onEditText(node) },
    ];
    const nodeToolbarTools: ToolbarTool[] = [
        ...(canRetry ? [{ id: "retry", title: "重新生成", label: "重试", icon: <RefreshCw className="size-4" />, onClick: () => onRetry(node) }] : []),
        ...(hasImage || hasVideo || isText ? [{ id: "saveAsset", title: "加入我的素材", label: "存素材", icon: <FolderPlus className="size-4" />, onClick: () => onSaveAsset(node) }] : []),
        ...((hasVideo || hasAudio) && !node.metadata?.storageKey?.startsWith("server:") ? [{ id: "uploadMediaToCloud", title: "上传至云存储", label: "上传至云存储", icon: <Upload className="size-4" />, onClick: () => onUploadMediaToCloud(node) }] : []),
        ...(hasImage && !node.metadata?.storageKey?.startsWith("server:") ? [{ id: "uploadImageToCloud", title: "上传至云存储", label: "上传至云存储", icon: <Upload className="size-4" />, onClick: () => onUploadImageToCloud(node) }] : []),
        ...(hasImage || hasVideo || hasAudio ? [{ id: "download", title: hasAudio ? "下载音频" : hasVideo ? "下载视频" : "下载图片", label: "下载", icon: <Download className="size-4" />, onClick: () => onDownload(node) }] : []),
        ...(canOpenDialog ? [{ id: "edit", title: "编辑", label: "编辑", icon: <MessageSquare className="size-4" />, onClick: () => onToggleDialog(node) }] : []),
        ...(isConfig ? [{ id: "config", title: "生成配置", label: "生成配置", icon: <Settings2 className="size-4" />, onClick: () => onToggleDialog(node) }] : []),
        ...(isText ? [{ id: "decreaseFont", title: "减小字号", label: "缩小", icon: <Minus className="size-4" />, onClick: () => onDecreaseFont(node) }] : []),
        ...(isText ? [{ id: "increaseFont", title: "增大字号", label: "放大", icon: <Plus className="size-4" />, onClick: () => onIncreaseFont(node) }] : []),
        ...(isImage && !isPanorama && !hasImage ? [{ id: "uploadImage", title: "上传图片", label: "上传图片", icon: <Upload className="size-4" />, onClick: () => onUpload(node) }] : []),
        ...(!isSequenceOutput && isVideo ? [{ id: "uploadVideo", title: hasVideo ? "替换视频" : "上传视频", label: hasVideo ? "替换视频" : "上传视频", icon: <Video className="size-4" />, onClick: () => onUpload(node) }] : []),
        ...(hasVideo ? [{ id: "captureLastFrame", title: "截取尾帧", label: "截取尾帧", icon: <GalleryHorizontalEnd className="size-4" />, onClick: () => onCaptureLastFrame(node) }] : []),
        ...(canExtractAudio ? [{ id: "extractAudio", title: "分离音频", label: "分离音频", icon: <AudioLines className="size-4" />, onClick: () => onExtractAudio?.(node) }] : []),
        ...(isAudio ? [{ id: "uploadAudio", title: hasAudio ? "替换音频" : "上传音频", label: hasAudio ? "替换音频" : "上传音频", icon: <Music2 className="size-4" />, onClick: () => onUpload(node) }] : []),
        ...(hasAudio ? [{ id: "trimAudio", title: "截取", label: "截取", icon: <Scissors className="size-4" />, onClick: () => onTrimAudio?.(node) }] : []),
        ...(isImageGroup ? [{ id: "generatePanorama", title: "用组内图片生成全景图", label: "生成全景", icon: <Globe2 className="size-4" />, onClick: () => onGeneratePanorama?.(node) }] : []),
        ...(hasImage ? imageTools.map((tool) => ({ id: tool.id, title: tool.title, label: tool.label, icon: tool.icon, active: tool.active, onClick: tool.onClick })) : []),
    ];
    const toolbarTools = isText
        ? textToolbarTools
        : isImageGroup
          ? [...baseToolbarTools, ...nodeToolbarTools]
          : hasImage
            ? [...baseToolbarTools, ...nodeToolbarTools].filter((tool) => tool.id === "uploadImageToCloud" || quickImageToolIdSet.has(tool.id as ImageQuickToolId))
            : [...baseToolbarTools, ...nodeToolbarTools];
    const selectableImageToolbarTools = [...baseToolbarTools, ...nodeToolbarTools].filter((tool) => tool.id !== "retry" && tool.id !== "uploadImageToCloud") as ImageToolbarSettingsTool[];

    const closeImageToolSettings = () => {
        setImageToolSettingsOpen(false);
        onLeave();
    };

    const setDraftImageToolVisible = (id: ImageQuickToolId, visible: boolean) => {
        setDraftImageToolIds((current) => {
            const selected = new Set(current);
            if (visible) selected.add(id);
            else selected.delete(id);
            return selectableImageToolbarTools.filter((tool) => selected.has(tool.id)).map((tool) => tool.id);
        });
    };

    const saveImageToolSettings = () => {
        const config = {
            ids: isPanorama ? draftImageToolIds.filter((id) => id !== "replace") : draftImageToolIds,
            showLabels: draftShowImageToolLabels,
        };
        try {
            window.localStorage.setItem(quickToolsStorageKey, JSON.stringify(config));
        } catch {
            message.error("快捷工具配置保存失败");
            return;
        }
        setQuickToolsConfigs((current) => ({ ...current, [quickToolsStorageKey]: config }));
        closeImageToolSettings();
    };

    return (
        <>
            <div
                className="absolute z-[70] flex h-9 -translate-x-1/2 -translate-y-full items-center justify-center gap-0.5 rounded-lg border px-1.5 text-[13px]"
                style={{ left, top, maxWidth: "min(800px, calc(100vw - 32px))", background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.toolbar.item, boxShadow: theme.overlay.shadow }}
                onMouseEnter={() => onKeep(node.id)}
                onMouseLeave={() => {
                    if (!imageToolSettingsOpen) onLeave();
                }}
                onMouseDown={(event) => event.stopPropagation()}
                onPointerDown={(event) => event.stopPropagation()}
            >
                {hasImage ? (
                    <Dropdown trigger={["click"]} onOpenChange={(open) => open ? onKeep(node.id) : onLeave()} menu={{ items: [
                        ...imageTools.filter((tool) => ["angle", "lighting", "nineGrid", "enhance", "maskEdit", "split", "upscale", "crop"].includes(tool.id)).map((tool) => ({ key: tool.id, label: tool.label, icon: tool.icon, onClick: tool.onClick })),
                        { type: "divider" },
                        { key: "operations", label: "操作记录", icon: <Info className="size-4" />, onClick: () => onImageOperations(node) },
                    ] }}>
                        <button type="button" aria-label="图片工具" className="flex h-9 shrink-0 items-center gap-1.5 rounded-md px-2 hover:bg-[var(--canvas-hover)]"><WandSparkles className="size-4" /><span>图片工具</span></button>
                    </Dropdown>
                ) : null}
                {toolbarTools.map((tool) => (
                    <ToolbarAction key={tool.id} {...tool} showLabel={isText ? false : showImageToolLabels} />
                ))}
                {hasImage ? <ToolbarAction id="more" title="配置快捷工具" label="更多" icon={<Ellipsis className="size-4" />} active={imageToolSettingsOpen} onClick={openImageToolSettings} showLabel={showImageToolLabels} /> : null}
            </div>
            {hasImage ? (
                <ImageToolSettingsModal
                    open={imageToolSettingsOpen}
                    tools={selectableImageToolbarTools}
                    selectedIds={draftImageToolIds}
                    showLabels={draftShowImageToolLabels}
                    onToggle={setDraftImageToolVisible}
                    onShowLabelsChange={setDraftShowImageToolLabels}
                    onCancel={closeImageToolSettings}
                    onSave={saveImageToolSettings}
                />
            ) : null}
        </>
    );
}

export function CanvasNodeInfoModal({ node, open, onClose }: { node: CanvasNodeData | null; open: boolean; onClose: () => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [view, setView] = useState<"info" | "json">("info");
    const imageBytes = isCanvasImageNodeType(node?.type) && node?.metadata?.content ? getDataUrlByteSize(node.metadata.content) : 0;
    const batchCount = isCanvasImageNodeType(node?.type) ? node?.metadata?.batchChildIds?.length || 0 : 0;
    const json = useMemo(() => {
        if (!node) return "";
        return JSON.stringify(
            node,
            (key, value) => {
                if (key === "panoramaFinalPrompt") return undefined;
                if (key === "content" && typeof value === "string" && value.startsWith("data:image/")) {
                    return "[base64 image]";
                }
                return value;
            },
            2,
        );
    }, [node]);

    useEffect(() => {
        if (open) setView("info");
    }, [node?.id, open]);

    const title = (
        <div className="flex items-center justify-between gap-4 pr-12">
            <span>节点信息</span>
            <Segmented
                size="small"
                value={view}
                onChange={(value) => setView(value as "info" | "json")}
                options={[
                    { label: "信息", value: "info" },
                    { label: "JSON", value: "json" },
                ]}
            />
        </div>
    );

    return (
        <Modal className="canvas-node-info-modal" title={title} open={open && Boolean(node)} centered footer={null} onCancel={onClose}>
            {node ? (
                <div className="h-[56vh] min-h-[360px] text-sm">
                    {view === "info" ? (
                        <div className="thin-scrollbar h-full space-y-3 overflow-auto pr-1">
                            <InfoRow label="ID" value={node.id} />
                            <InfoRow label="名称" value={node.title || "未命名节点"} />
                            <InfoRow
                                label="类型"
                                value={
                                    node.type === CanvasNodeType.Text
                                        ? "文本"
                                        : node.type === CanvasNodeType.Image
                                          ? "图片"
                                          : node.type === CanvasNodeType.Panorama
                                            ? "全景图"
                                            : node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose
                                              ? node.type === CanvasNodeType.VideoCompose
                                                  ? "视频合成"
                                                  : "视频"
                                              : node.type === CanvasNodeType.Audio
                                                ? "音频"
                                                : node.type === CanvasNodeType.Director
                                                  ? "导演台"
                                                  : node.type === CanvasNodeType.Group
                                                    ? "组"
                                                    : "生成配置"
                                }
                            />
                            <InfoRow label="尺寸" value={`${Math.round(node.width)} x ${Math.round(node.height)}`} />
                            <InfoRow label="位置" value={`${Math.round(node.position.x)}, ${Math.round(node.position.y)}`} />
                            <InfoRow label="状态" value={node.metadata?.status || "idle"} />
                            {node.metadata?.imageOperation ? <>
                                <InfoRow label="操作" value={node.metadata.imageOperation.kind} />
                                <InfoRow label="来源节点" value={node.metadata.imageOperation.sourceNodeId} />
                                <InfoRow label="来源资产" value={node.metadata.imageOperation.sourceStorageKey} />
                                <InfoRow label="操作参数" value={JSON.stringify(node.metadata.imageOperation.parameters, null, 2)} />
                            </> : null}
                            {batchCount > 1 ? <InfoRow label="图片组" value={`${batchCount} 张`} /> : null}
                            {(isPanoramaNodeType(node.type) ? node.metadata?.panoramaSourcePrompt : node.metadata?.prompt) ? (
                                <InfoRow label="提示词" value={isPanoramaNodeType(node.type) ? node.metadata?.panoramaSourcePrompt : node.metadata?.prompt} />
                            ) : null}
                            {imageBytes ? <InfoRow label="图片大小" value={formatBytes(imageBytes)} /> : null}
                            {node.metadata?.errorDetails ? (
                                <div className="rounded-lg border p-3" style={{ borderColor: theme.node.stroke, color: theme.status.danger }}>
                                    {getErrorMessage(node.metadata.errorDetails, "节点处理失败")}
                                </div>
                            ) : null}
                        </div>
                    ) : (
                        <pre className="thin-scrollbar h-full overflow-auto rounded-lg border p-3 text-xs leading-5" style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }}>
                            {json}
                        </pre>
                    )}
                </div>
            ) : null}
        </Modal>
    );
}

function ToolbarAction({ title, label, icon, onClick, showLabel, active = false, danger = false }: ToolbarTool & { showLabel: boolean }) {
    const hasText = showLabel && Boolean(label);
    return (
        <Tooltip title={title} placement="top" mouseEnterDelay={0.2}>
            <button type="button" className={`group relative flex h-9 items-center whitespace-nowrap ${danger ? "text-[var(--canvas-danger)]" : ""}`} onClick={onClick} aria-label={title}>
                <span className={`flex h-7 items-center ${hasText ? "gap-1.5 px-2" : "w-7 justify-center"} rounded-md transition group-hover:bg-[var(--canvas-hover)] ${active ? "bg-[var(--canvas-selected)]" : ""}`}>
                    {icon}
                    {hasText ? <span>{label}</span> : null}
                </span>
            </button>
        </Tooltip>
    );
}

function InfoRow({ label, value }: { label: string; value: ReactNode }) {
    return (
        <div className="grid grid-cols-[72px_minmax(0,1fr)] gap-3">
            <span className="opacity-50">{label}</span>
            <span className="min-w-0 whitespace-pre-wrap break-words">{value}</span>
        </div>
    );
}

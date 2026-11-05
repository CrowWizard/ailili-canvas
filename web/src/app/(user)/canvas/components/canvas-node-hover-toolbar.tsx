"use client";

import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { App, Dropdown, Modal, Segmented, Tooltip, type MenuProps } from "antd";
import { AudioLines, ChevronDown, Copy, Download, GalleryHorizontalEnd, Globe2, History, Info, Maximize2, Menu, MessageSquare, Minus, MousePointer2, Music2, Plus, RefreshCw, Scissors, Settings2, Trash2, Upload, Video, WandSparkles } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { getErrorMessage } from "@/lib/error-message";
import { formatBytes, getDataUrlByteSize } from "@/lib/image-utils";
import { useCopyText } from "@/hooks/use-copy-text";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasNodeType, type CanvasNodeData, type ViewportTransform } from "../types";
import { isCanvasImageNodeType, isPanoramaNodeType } from "../utils/canvas-panorama";
import { buildImageToolbarTools } from "./canvas-image-toolbar-tools";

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
    onDownloadSubtitle?: (node: CanvasNodeData) => void;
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
    onOperations: (node: CanvasNodeData) => void;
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
    onDownloadSubtitle,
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
    onOperations,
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
    const toolbarRef = useRef<HTMLDivElement>(null);
    const dropdownOpenRef = useRef(false);
    const { message } = App.useApp();
    const copyText = useCopyText();
    const isPanorama = isPanoramaNodeType(node?.type);
    const [openMenu, setOpenMenu] = useState<"tools" | "management" | null>(null);

    useEffect(() => {
        dropdownOpenRef.current = false;
        setOpenMenu(null);
    }, [node?.id]);

    useLayoutEffect(() => {
        const toolbar = toolbarRef.current;
        const section = toolbar?.closest("section");
        if (!toolbar || !section || !node) return;
        const position = () => {
            const bounds = section.getBoundingClientRect();
            const offsetParent = toolbar.offsetParent;
            const origin = offsetParent instanceof HTMLElement ? offsetParent.getBoundingClientRect() : bounds;
            const width = toolbar.getBoundingClientRect().width;
            const height = toolbar.getBoundingClientRect().height;
            const inset = 8;
            const center = viewport.x + (node.position.x + node.width / 2) * viewport.k;
            const nodeTop = viewport.y + node.position.y * viewport.k;
            const above = nodeTop - height - 10;
            const below = nodeTop + node.height * viewport.k + 10;
            const left = Math.max(inset, Math.min(center - width / 2, bounds.width - width - inset));
            const top = Math.max(inset, Math.min(above >= inset ? above : below, bounds.height - height - inset));
            toolbar.style.left = `${bounds.left - origin.left + left}px`;
            toolbar.style.top = `${bounds.top - origin.top + top}px`;
            toolbar.style.visibility = "visible";
        };
        position();
        const observer = new ResizeObserver(position);
        observer.observe(section);
        observer.observe(toolbar);
        window.addEventListener("resize", position);
        return () => {
            observer.disconnect();
            window.removeEventListener("resize", position);
        };
    }, [node, viewport.x, viewport.y, viewport.k]);

    if (!node) return null;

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


    const textToolbarTools: ToolbarTool[] = [
        { id: "selectText", title: "选择文字", label: "选择", icon: <MousePointer2 className="size-3.5" />, active: textSelectionEnabled, onClick: () => onSelectText(node) },
        { id: "copyText", title: "复制全文", label: "复制", icon: <Copy className="size-3.5" />, onClick: () => onCopyText(node) },
        { id: "editText", title: "放大编辑", label: "放大编辑", icon: <Maximize2 className="size-3.5" />, onClick: () => onEditText(node) },
    ];
    const nodeToolbarTools: ToolbarTool[] = [
        ...(canRetry ? [{ id: "retry", title: "重新生成", label: "重试", icon: <RefreshCw className="size-4" />, onClick: () => onRetry(node) }] : []),
        ...((hasVideo || hasAudio) && !node.metadata?.storageKey?.startsWith("server:") ? [{ id: "uploadMediaToCloud", title: "上传至云存储", label: "上传至云存储", icon: <Upload className="size-4" />, onClick: () => onUploadMediaToCloud(node) }] : []),
        ...(hasImage && !node.metadata?.storageKey?.startsWith("server:") ? [{ id: "uploadImageToCloud", title: "上传至云存储", label: "上传至云存储", icon: <Upload className="size-4" />, onClick: () => onUploadImageToCloud(node) }] : []),
        ...(hasImage || hasVideo || hasAudio ? [{ id: "download", title: hasAudio ? "下载音频" : hasVideo ? "下载视频" : "下载图片", label: "下载", icon: <Download className="size-4" />, onClick: () => onDownload(node) }] : []),
        ...(hasAudio && (node.metadata?.subtitleStorageKey || node.metadata?.subtitleUrl) && onDownloadSubtitle ? [{ id: "subtitle", title: "下载字幕时间戳 JSON", label: "字幕 JSON", icon: <Download className="size-4" />, onClick: () => onDownloadSubtitle(node) }] : []),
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
    const toolbarTools = isText ? textToolbarTools : nodeToolbarTools;
    const primaryImageTool = imageTools.find((tool) => tool.id === "enhance");
    const downloadTool = toolbarTools.find((tool) => tool.id === "download");
    const changeMenu = (menu: "tools" | "management", open: boolean) => {
        if (!open && openMenu !== menu) return;
        dropdownOpenRef.current = open;
        setOpenMenu(open ? menu : null);
        if (open) onKeep(node.id);
        else onLeave();
    };
    const findTools = (ids: string[]) => ids.flatMap((id) => {
        const tool = toolbarTools.find((candidate) => candidate.id === id);
        return tool ? [{ key: tool.id, label: tool.label, icon: tool.icon, danger: tool.danger, onClick: tool.onClick }] : [];
    });
    const imageMenuItems: MenuProps["items"] = [
        { type: "group", key: "generation", label: "生成编辑", children: findTools(["enhance", "angle", "lighting", "nineGrid", "maskEdit"]) },
        { type: "group", key: "local", label: "本地处理", children: findTools(["crop", "split", "upscale"]) },
        { type: "group", key: "actions", label: "图片操作", children: findTools(["copyPrompt", "reversePrompt", "replace", "view", "resize", "edit", "uploadImage", "uploadImageToCloud"]) },
        { type: "group", key: "output", label: "结果", children: findTools(["download", "retry"]) },
    ].filter((group) => group.children.length > 0) as MenuProps["items"];
    const canSaveAsset = (isImage || isVideo || isAudio || isText) && Boolean(node.metadata?.content?.trim());
    const managementMenuItems: MenuProps["items"] = [
        { key: "operations", label: "操作记录", icon: <History className="size-4" />, onClick: () => onOperations(node) },
        { key: "info", label: "信息", icon: <Info className="size-4" />, onClick: () => onInfo(node) },
        { key: "saveAsset", label: "上传到素材", icon: <Upload className="size-4" />, disabled: !canSaveAsset, onClick: () => onSaveAsset(node) },
        { type: "divider" },
        { key: "delete", label: "删除", icon: <Trash2 className="size-4" />, danger: true, onClick: () => onDelete(node) },
    ];

    return (
        <div
            ref={toolbarRef}
            role="toolbar"
            aria-label={isImage ? "图片节点快捷工具" : "节点快捷工具"}
            className="absolute z-[70] flex h-8 flex-nowrap items-center gap-0.5 overflow-x-auto rounded-lg border px-1 text-xs"
            style={{ maxWidth: "calc(100% - 16px)", visibility: "hidden", background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.toolbar.item, boxShadow: theme.overlay.shadow }}
            onMouseEnter={() => onKeep(node.id)}
            onMouseLeave={() => { if (!dropdownOpenRef.current) onLeave(); }}
            onMouseDown={(event) => event.stopPropagation()}
            onPointerDown={(event) => event.stopPropagation()}
        >
            {isImage ? (
                <>
                    {hasImage && primaryImageTool ? <ToolbarAction {...primaryImageTool} showLabel /> : null}
                    <Dropdown
                        key={node.id}
                        open={openMenu === "tools"}
                        trigger={["click"]}
                        autoAdjustOverflow
                        placement="bottomLeft"
                        getPopupContainer={(trigger) => trigger.closest<HTMLElement>(".ant-app") || document.body}
                        overlayStyle={{ maxHeight: "calc(100dvh - 16px)", overflowY: "auto" }}
                        onOpenChange={(open) => changeMenu("tools", open)}
                        menu={{ items: imageMenuItems }}
                    >
                        <button type="button" title="图片工具" aria-label="图片工具" className="flex h-7 shrink-0 items-center gap-1 rounded-md px-2 hover:bg-[var(--canvas-hover)]">
                            <WandSparkles className="size-3.5" /><span>工具</span><ChevronDown className="size-3" />
                        </button>
                    </Dropdown>
                    {downloadTool ? <ToolbarAction {...downloadTool} showLabel={false} /> : null}
                </>
            ) : (
                <div className="flex min-w-0 items-center gap-0.5 overflow-x-auto">
                    {toolbarTools.map((tool) => <ToolbarAction key={tool.id} {...tool} showLabel={!isText} />)}
                </div>
            )}
            <Dropdown
                key={`management-${node.id}`}
                open={openMenu === "management"}
                trigger={["click"]}
                placement="bottom"
                getPopupContainer={(trigger) => trigger.closest<HTMLElement>(".ant-app") || document.body}
                onOpenChange={(open) => changeMenu("management", open)}
                menu={{ items: managementMenuItems }}
            >
                <button type="button" title="记录与管理" aria-label="节点菜单" className="flex h-7 shrink-0 items-center gap-1 rounded-md px-2 hover:bg-[var(--canvas-hover)]">
                    <Menu className="size-3.5" /><span>菜单</span><ChevronDown className="size-3" />
                </button>
            </Dropdown>
        </div>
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
                            {node.metadata?.imagePromptCompiled ? <InfoRow label="实际图片提示词" value={node.metadata.imagePromptCompiled} /> : null}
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
            <button type="button" className={`group relative flex h-7 shrink-0 items-center whitespace-nowrap ${danger ? "text-[var(--canvas-danger)]" : ""}`} onClick={onClick} aria-label={title}>
                <span className={`flex h-7 items-center ${hasText ? "gap-1 px-2" : "w-7 justify-center"} rounded-md transition group-hover:bg-[var(--canvas-hover)] ${active ? "bg-[var(--canvas-selected)]" : ""}`}>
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

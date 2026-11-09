"use client";
import { ControlledAudio, ControlledVideo, ProgressiveImage } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";
import React, { useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import dynamic from "next/dynamic";
import { App, Button, Modal } from "antd";
import { ChevronRight, Image as ImageIcon, Maximize2, Music2, Pause, Play, RefreshCw, Star, Video } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { formatBytes, formatDuration } from "@/lib/image-utils";
import { stableStorageMediaUrl, storageMediaId } from "@/lib/storage-media";
import type { StorageImageSize } from "@/lib/storage-media";
import { useCanvasPreviewSize } from "../use-canvas-preview-size";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasResourceMentionTextarea } from "./canvas-resource-mention-textarea";
import { LogoLoader } from "@/components/logo-loader";
import { CanvasNodeType, type CanvasNodeData, type Position } from "../types";
import { isCanvasImageNodeType } from "../utils/canvas-panorama";
import type { CanvasResourceReference } from "../utils/canvas-resource-references";

type ResizeCorner = "top-left" | "top-right" | "bottom-left" | "bottom-right";
const selectionBlue = "#2f80ff";
const activeBorderColor = "#fff";
const CanvasPanoramaViewer = dynamic(() => import("./canvas-panorama-viewer"), { ssr: false, loading: () => null });

type ComposeSourceView = { id: string; title: string; number: number; status: "idle" | "success" | "loading" | "error"; ready: boolean };

type CanvasNodeProps = {
    data: CanvasNodeData;
    scale: number;
    isSelected: boolean;
    isRelated: boolean;
    isFocusRelated: boolean;
    isConnectionTarget: boolean;
    isConnecting: boolean;
    referenceSelectionState?: "target" | "disabled" | "available";
    editRequestNonce?: number;
    titleEditRequestNonce?: number;
    isTextEditorOpen?: boolean;
    textSelectionEnabled?: boolean;
    showPanel: boolean;
    showImageInfo: boolean;
    mentionReferences?: CanvasResourceReference[];
    now?: number;
    composeSources?: ComposeSourceView[];
    onCompose?: () => void;
    videoNumber?: number;
    onVideoNumberChange?: (value: number) => void;
    renderPanel?: (node: CanvasNodeData) => ReactNode;
    renderNodeContent?: (node: CanvasNodeData) => ReactNode;
    batchCount?: number;
    groupPreview?: CanvasNodeData;
    groupChildCount?: number;
    isGroupDropTarget?: boolean;
    batchExpanded?: boolean;
    batchClosing?: boolean;
    batchOpening?: boolean;
    batchRecovering?: boolean;
    batchMotion?: { x: number; y: number; index: number };
    onMouseDown: (event: React.MouseEvent, nodeId: string) => void;
    onHoverStart: (nodeId: string) => void;
    onHoverEnd: (nodeId: string) => void;
    onConnectStart: (event: React.MouseEvent, nodeId: string, handleType: "source" | "target") => void;
    onResize: (nodeId: string, width: number, height: number, position?: Position) => void;
    onResizeEnd?: (nodeId: string) => void;
    onOpenTextEditor?: (node: CanvasNodeData) => void;
    onCloseTextEditor?: () => void;
    onContentChange: (nodeId: string, content: string) => Promise<void>;
    onTitleChange: (nodeId: string, title: string) => Promise<void>;
    onToggleBatch?: (nodeId: string) => void;
    onSetBatchPrimary?: (node: CanvasNodeData) => void;
    onRetry?: (node: CanvasNodeData) => void;
    onStop?: (node: CanvasNodeData) => void;
    onViewImage?: (node: CanvasNodeData) => void;
    onSelectReference?: (nodeId: string) => void;
    onContextMenu: (event: React.MouseEvent, nodeId: string) => void;
};
type NodeContentRendererProps = {
    node: CanvasNodeData;
    previewSize: StorageImageSize;
    theme: (typeof canvasThemes)[keyof typeof canvasThemes];
    isSelected: boolean;
    isEditingContent: boolean;
    textareaRef: React.RefObject<HTMLTextAreaElement | null>;
    isBatchRoot: boolean;
    batchCount: number;
    batchExpanded: boolean;
    batchOpening: boolean;
    batchRecovering: boolean;
    now?: number;
    composeSources?: ComposeSourceView[];
    onCompose?: () => void;
    videoNumber?: number;
    onVideoNumberChange?: (value: number) => void;
    renderNodeContent?: (node: CanvasNodeData) => ReactNode;
    mentionReferences: CanvasResourceReference[];
    onContentChange: (nodeId: string, content: string) => void;
    onStopEditing: () => void;
    textSelectionEnabled?: boolean;
    onRetry?: (node: CanvasNodeData) => void;
    onStop?: (node: CanvasNodeData) => void;
    onViewImage?: (node: CanvasNodeData) => void;
    onToggleBatch?: () => void;
    onSetBatchPrimary?: () => void;
    onMoveStart?: (event: React.MouseEvent<HTMLButtonElement>) => void;
    onOpenTextEditor?: (node: CanvasNodeData) => void;
};

export const CanvasNode = React.memo(function CanvasNode({
    data,
    scale,
    isSelected,
    isRelated,
    isFocusRelated,
    isConnectionTarget,
    isConnecting,
    referenceSelectionState,
    textSelectionEnabled = false,
    editRequestNonce = 0,
    isTextEditorOpen = false,
    titleEditRequestNonce = 0,
    onOpenTextEditor,
    showPanel,
    showImageInfo,
    mentionReferences = [],
    now,
    composeSources,
    onCompose,
    videoNumber,
    onVideoNumberChange,
    renderPanel,
    renderNodeContent,
    batchCount = 0,
    groupPreview,
    groupChildCount = 0,
    isGroupDropTarget = false,
    batchExpanded = false,
    batchClosing = false,
    batchOpening = false,
    batchRecovering = false,
    batchMotion,
    onMouseDown,
    onHoverStart,
    onHoverEnd,
    onConnectStart,
    onResize,
    onResizeEnd,
    onContentChange,
    onTitleChange,
    onCloseTextEditor,
    onToggleBatch,
    onSetBatchPrimary,
    onRetry,
    onStop,
    onViewImage,
    onSelectReference,
    onContextMenu,
}: CanvasNodeProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const previewSize = useCanvasPreviewSize(data.width, data.height, scale);
    const { message } = App.useApp();
    const [hovered, setHovered] = useState(false);
    const [isEditingContent, setIsEditingContent] = useState(false);
    const [isEditingTitle, setIsEditingTitle] = useState(false);
    const [titleDraft, setTitleDraft] = useState(data.title || "");
    const [contentDraft, setContentDraft] = useState(data.metadata?.content || "");
    const [contentSaveError, setContentSaveError] = useState("");
    const [savingContent, setSavingContent] = useState(false);
    const savingContentRef = useRef(false);
    const savingTitleRef = useRef(false);
    const isGroup = data.type === CanvasNodeType.Group;
    const isVideoSequenceGroup = isGroup && data.metadata?.groupKind === "video-sequence";
    const hasImageContent = isCanvasImageNodeType(data.type) && Boolean(data.metadata?.content);
    const textEditorOpen = isTextEditorOpen || isEditingContent;
    const hasVideoContent = (data.type === CanvasNodeType.Video || data.type === CanvasNodeType.VideoCompose) && Boolean(data.metadata?.content);
    const hasAudioContent = data.type === CanvasNodeType.Audio && Boolean(data.metadata?.content);
    const canConnect = !isGroup || Boolean(data.metadata?.imageGroup);
    const isBatchRoot = isCanvasImageNodeType(data.type) && Boolean(data.metadata?.isBatchRoot) && batchCount > 1;
    const isBatchVisual = isBatchRoot || (isGroup && Boolean(data.metadata?.imageGroup || data.metadata?.groupKind === "video-sequence"));
    const isBatchChild = isCanvasImageNodeType(data.type) && Boolean(data.metadata?.batchRootId);
    const isActive = isConnectionTarget || isSelected || isFocusRelated;
    const isSelectedText = data.type === CanvasNodeType.Text && isSelected;
    const imageBorderColor = isActive ? activeBorderColor : isRelated && !isBatchChild ? theme.node.muted : "transparent";
    const textareaRef = useRef<HTMLTextAreaElement>(null);
    const titleInputRef = useRef<HTMLInputElement>(null);
    const resizeRef = useRef({
        isResizing: false,
        corner: "bottom-right" as ResizeCorner,
        startX: 0,
        startY: 0,
        startLeft: 0,
        startTop: 0,
        startWidth: 0,
        startHeight: 0,
        keepRatio: false,
        ratio: 1,
    });
    useEffect(() => {
        setTitleDraft(data.title || "");
    }, [data.title]);
    useEffect(() => {
        if (!textEditorOpen) {
            setContentDraft(data.metadata?.content || "");
            setContentSaveError("");
        }
    }, [data.metadata?.content, textEditorOpen]);

    const persistContentDraft = useCallback(async (value: string) => {
        try {
            await onContentChange(data.id, value);
            setContentSaveError("");
            return true;
        } catch (error) {
            setContentSaveError(getErrorMessage(error, "文本保存失败，草稿已保留"));
            return false;
        }
    }, [data.id, onContentChange]);

    const closeTextEditor = async () => {
        if (savingContentRef.current) return;
        savingContentRef.current = true;
        setSavingContent(true);
        try {
            if (!await persistContentDraft(contentDraft)) return;
            setIsEditingContent(false);
            onCloseTextEditor?.();
        } finally {
            savingContentRef.current = false;
            setSavingContent(false);
        }
    };

    useEffect(() => {
        if (!isEditingTitle) return;
        titleInputRef.current?.focus();
        titleInputRef.current?.select();
    }, [isEditingTitle]);

    const finishTitleEditing = useCallback(async () => {
        if (savingTitleRef.current) return;
        savingTitleRef.current = true;
        const title = titleDraft.trim() || data.title || "未命名节点";
        setTitleDraft(title);
        try {
            if (title !== data.title) await onTitleChange(data.id, title);
            setIsEditingTitle(false);
        } catch (error) { message.error(getErrorMessage(error, "节点重命名失败")); }
        finally { savingTitleRef.current = false; }
    }, [data.id, data.title, message, onTitleChange, titleDraft]);

    useEffect(() => {
        if (!isEditingTitle) return;
        const handleOutsidePointerDown = (event: PointerEvent) => {
            const target = event.target;
            if (target instanceof Node && titleInputRef.current?.contains(target)) return;
            finishTitleEditing();
        };
        window.addEventListener("pointerdown", handleOutsidePointerDown, true);
        return () => window.removeEventListener("pointerdown", handleOutsidePointerDown, true);
    }, [finishTitleEditing, isEditingTitle]);

    useEffect(() => {
        const textarea = textareaRef.current;
        if (!textarea) return;
        const handleWheel = (event: WheelEvent) => event.stopPropagation();
        textarea.addEventListener("wheel", handleWheel, { passive: false });
        return () => textarea.removeEventListener("wheel", handleWheel);
    }, [data.type, isEditingContent]);

    useEffect(() => {
        if (!textEditorOpen) return;
        const timer = window.setTimeout(() => {
            const textarea = textareaRef.current;
            textarea?.focus();
            textarea?.setSelectionRange(textarea.value.length, textarea.value.length);
        });
        return () => window.clearTimeout(timer);
    }, [textEditorOpen]);

    useEffect(() => {
        if (!titleEditRequestNonce) return;
        setIsEditingTitle(true);
    }, [titleEditRequestNonce]);

    useEffect(() => {
        if (!editRequestNonce || data.type !== CanvasNodeType.Text) return;
        setIsEditingContent(true);
    }, [data.type, editRequestNonce]);

    const handleResizeMove = useCallback(
        (event: MouseEvent) => {
            if (!resizeRef.current.isResizing) return;

            const dx = (event.clientX - resizeRef.current.startX) / scale;
            const dy = (event.clientY - resizeRef.current.startY) / scale;
            const minWidth = 220;
            const minHeight = 160;
            const startRight = resizeRef.current.startLeft + resizeRef.current.startWidth;
            const startBottom = resizeRef.current.startTop + resizeRef.current.startHeight;
            const fromLeft = resizeRef.current.corner.includes("left");
            const fromTop = resizeRef.current.corner.includes("top");
            const rawWidth = Math.max(minWidth, resizeRef.current.startWidth + (fromLeft ? -dx : dx));
            const rawHeight = Math.max(minHeight, resizeRef.current.startHeight + (fromTop ? -dy : dy));
            let width = rawWidth;
            let height = rawHeight;
            if (resizeRef.current.keepRatio) {
                const ratio = resizeRef.current.ratio;
                if (Math.abs(dx) >= Math.abs(dy)) {
                    height = width / ratio;
                } else {
                    width = height * ratio;
                }
                if (height < minHeight) {
                    height = minHeight;
                    width = height * ratio;
                }
                if (width < minWidth) {
                    width = minWidth;
                    height = width / ratio;
                }
            }

            onResize(data.id, width, height, {
                x: fromLeft ? startRight - width : resizeRef.current.startLeft,
                y: fromTop ? startBottom - height : resizeRef.current.startTop,
            });
        },
        [data.id, onResize, scale],
    );

    const handleResizeUp = useCallback(() => {
        if (!resizeRef.current.isResizing) return;
        resizeRef.current.isResizing = false;
        window.removeEventListener("mousemove", handleResizeMove);
        window.removeEventListener("mouseup", handleResizeUp);
        window.removeEventListener("blur", handleResizeUp);
        onResizeEnd?.(data.id);
    }, [data.id, handleResizeMove, onResizeEnd]);

    const handleResizeMouseDown = (event: React.MouseEvent, corner: ResizeCorner) => {
        event.stopPropagation();
        event.preventDefault();
        resizeRef.current = {
            isResizing: true,
            corner,
            startX: event.clientX,
            startY: event.clientY,
            startLeft: data.position.x,
            startTop: data.position.y,
            startWidth: data.width,
            startHeight: data.height,
            keepRatio: (isCanvasImageNodeType(data.type) && !data.metadata?.freeResize) || data.type === CanvasNodeType.Video,
            ratio: (data.metadata?.naturalWidth || data.width) / (data.metadata?.naturalHeight || data.height || 1),
        };
        window.addEventListener("mousemove", handleResizeMove);
        window.addEventListener("mouseup", handleResizeUp);
        window.addEventListener("blur", handleResizeUp);
    };

    useEffect(() => {
        return () => {
            window.removeEventListener("mousemove", handleResizeMove);
            window.removeEventListener("mouseup", handleResizeUp);
            window.removeEventListener("blur", handleResizeUp);
        };
    }, [handleResizeMove, handleResizeUp]);

    return (
        <div
            data-node-id={data.id}
            className={`node-element absolute flex select-none flex-col transition-shadow duration-200 ${isGroup ? "z-[5]" : isSelected ? "z-50" : "z-10"} ${referenceSelectionState === "available" ? "cursor-pointer" : referenceSelectionState ? "cursor-not-allowed" : ""}`}
            style={{
                transform: `translate(${data.position.x}px, ${data.position.y}px)`,
                width: data.width,
                height: data.height,
                transition: "box-shadow 200ms ease",
                contain: "layout style",
            }}
            onMouseEnter={() => {
                setHovered(true);
                onHoverStart(data.id);
            }}
            onMouseLeave={() => {
                setHovered(false);
                onHoverEnd(data.id);
            }}
            onMouseDownCapture={(event) => {
                if (!referenceSelectionState) return;
                event.preventDefault();
                event.stopPropagation();
                if (event.button === 0 && referenceSelectionState === "available") onSelectReference?.(data.id);
            }}
            onContextMenu={(event) => {
                if (referenceSelectionState) event.preventDefault();
                else onContextMenu(event, data.id);
            }}
        >
            {!referenceSelectionState && data.type === CanvasNodeType.Video && videoNumber ? (
                <label className="absolute left-3 top-3 z-[66] flex h-7 items-center gap-1 rounded-md px-2 text-[11px] font-medium backdrop-blur" style={{ background: theme.toolbar.panel, color: theme.toolbar.item }} onMouseDown={(event) => event.stopPropagation()}>
                    <span>编号</span>
                    <input type="number" min={1} value={videoNumber} className="w-9 bg-transparent text-center outline-none" aria-label="视频编号" onChange={(event) => onVideoNumberChange?.(Number(event.target.value))} onPointerDown={(event) => event.stopPropagation()} />
                </label>
            ) : null}
            {!referenceSelectionState ? (
                <div
                    className="absolute left-3 top-[-28px] z-[65] max-w-[calc(100%-24px)]"
                    onMouseDown={(event) => {
                        if (isGroup) onMouseDown(event, data.id);
                        else event.stopPropagation();
                    }}
                    onPointerDown={(event) => event.stopPropagation()}
                >
                    {isEditingTitle ? (
                        <input
                            ref={titleInputRef}
                            data-canvas-node-title={data.id}
                            value={titleDraft}
                            maxLength={64}
                            className="h-6 max-w-full border-0 border-b border-dashed bg-transparent px-0 text-left text-xs font-medium outline-none"
                            style={{ borderColor: theme.node.muted, color: theme.node.text }}
                            onChange={(event) => setTitleDraft(event.target.value)}
                            onMouseDown={(event) => event.stopPropagation()}
                            onBlur={finishTitleEditing}
                            onKeyDown={(event) => {
                                if (event.key === "Enter") finishTitleEditing();
                                if (event.key === "Escape") {
                                    setTitleDraft(data.title || "");
                                    setIsEditingTitle(false);
                                }
                            }}
                        />
                    ) : (
                        <button
                            type="button"
                            className="block max-w-full truncate border-b border-dashed border-transparent px-0 py-0.5 text-left text-xs font-medium opacity-75 transition hover:border-current hover:opacity-100"
                            style={{ color: theme.node.text }}
                            title="双击修改节点名称"
                            onMouseDown={(event) => {
                                if (isGroup) onMouseDown(event, data.id);
                                event.stopPropagation();
                            }}
                            onDoubleClick={(event) => {
                                event.stopPropagation();
                                setIsEditingTitle(true);
                            }}
                        >
                            {data.title || "未命名节点"}
                        </button>
                    )}
                </div>
            ) : null}
            {isGroup && !referenceSelectionState ? (
                <div className="pointer-events-none absolute right-3 top-[-28px] z-[65] text-xs opacity-75" style={{ color: theme.node.text }}>
                    {data.metadata?.imageGroup ? `${groupChildCount} 张图片` : isVideoSequenceGroup ? `${groupChildCount} 个镜头` : `${groupChildCount} 个节点`}
                </div>
            ) : null}

            <div
                className={`relative h-full w-full overflow-visible border ${isGroup ? "rounded-xl" : "rounded-3xl border-2"}`}
                style={{
                    background: isGroup ? theme.node.panel : hasImageContent || hasVideoContent ? "transparent" : theme.node.fill,
                    borderColor: isGroup
                        ? isSelected
                            ? activeBorderColor
                            : isGroupDropTarget
                              ? selectionBlue
                              : isActive
                                ? activeBorderColor
                                : theme.node.stroke
                        : data.type === CanvasNodeType.Text
                          ? isActive
                              ? activeBorderColor
                              : isRelated
                                ? theme.node.muted
                                : theme.node.stroke
                          : hasImageContent
                            ? imageBorderColor
                            : isActive
                              ? activeBorderColor
                              : isRelated
                                ? theme.node.muted
                                : theme.node.stroke,
                    boxShadow:
                        isSelectedText || textSelectionEnabled
                            ? "inset 0 0 0 1px #fff"
                            : isGroupDropTarget
                              ? `0 0 0 2px ${selectionBlue}66`
                              : isGroup && isSelected
                                ? `0 0 0 1px ${activeBorderColor}55`
                                : isActive && data.type !== CanvasNodeType.Text
                                  ? `0 0 0 1px ${activeBorderColor}55`
                                  : isRelated && !isBatchChild
                                    ? `0 0 0 1px ${theme.node.muted}55, 0 18px 48px rgba(0,0,0,.14)`
                                    : undefined,
                }}
                onMouseDown={(event) => {
                    if (data.type === CanvasNodeType.Text && textSelectionEnabled) event.stopPropagation();
                    else onMouseDown(event, data.id);
                }}
                onDoubleClick={(event) => {
                    if (referenceSelectionState) {
                        event.preventDefault();
                        event.stopPropagation();
                        return;
                    }
                    if (isBatchRoot || (isGroup && Boolean(data.metadata?.imageGroup || data.metadata?.groupKind === "video-sequence"))) {
                        event.stopPropagation();
                        onToggleBatch?.(data.id);
                        return;
                    }
                    if ((isCanvasImageNodeType(data.type) && hasImageContent) || hasVideoContent) {
                        event.preventDefault();
                        event.stopPropagation();
                        if (hasVideoContent && event.target instanceof HTMLVideoElement) event.target.pause();
                        onViewImage?.(data);
                        return;
                    }
                    if (data.type !== CanvasNodeType.Text) return;
                    event.stopPropagation();
                    onOpenTextEditor?.(data);
                }}
            >
                {isGroup ? (
                    <div
                        className="absolute inset-x-0 top-0 z-[2] h-7 cursor-move"
                        aria-label="拖动组"
                        onMouseDown={(event) => {
                            onMouseDown(event, data.id);
                            event.stopPropagation();
                        }}
                        onPointerDown={(event) => event.stopPropagation()}
                    />
                ) : null}
                <div
                    className={`relative flex h-full w-full items-center justify-center rounded-[inherit] ${isBatchVisual ? "overflow-visible" : "overflow-hidden"}`}
                    style={
                        {
                            background: isGroup ? "transparent" : hasImageContent || hasVideoContent ? "transparent" : theme.node.fill,
                            "--batch-from-x": `${batchMotion?.x || 0}px`,
                            "--batch-from-y": `${batchMotion?.y || 0}px`,
                            "--batch-from-rotate": `${6 + (batchMotion?.index || 0) * 4}deg`,
                            animation: data.metadata?.batchRootId ? (batchClosing ? "canvas-batch-child-out 260ms cubic-bezier(.4,0,.2,1) both" : "canvas-batch-child-in 340ms cubic-bezier(.2,.85,.18,1) both") : undefined,
                            animationDelay: data.metadata?.batchRootId ? `${batchClosing ? 0 : 45 + (batchMotion?.index || 0) * 24}ms` : undefined,
                        } as React.CSSProperties
                    }
                >
                    {isGroup && data.metadata?.imageGroup ? (
                        <GroupImagePreview node={groupPreview} previewSize={previewSize} batchCount={groupChildCount} batchExpanded={Boolean(data.metadata?.imageBatchExpanded)} onToggleBatch={() => onToggleBatch?.(data.id)} theme={theme} />
                    ) : isVideoSequenceGroup ? (
                        <GroupVideoSequencePreview node={groupPreview} previewSize={previewSize} batchCount={groupChildCount} batchExpanded={batchExpanded} onToggleBatch={() => onToggleBatch?.(data.id)} theme={theme} />
                    ) : !isGroup ? (
                        <NodeContent
                            node={data}
                            previewSize={previewSize}
                            theme={theme}
                            isSelected={isSelected}
                            now={now}
                            isEditingContent={isEditingContent}
                            textareaRef={textareaRef}
                            isBatchRoot={isBatchRoot}
                            batchCount={batchCount}
                            batchExpanded={batchExpanded}
                            batchOpening={batchOpening}
                            batchRecovering={batchRecovering}
                            textSelectionEnabled={textSelectionEnabled}
                            composeSources={composeSources}
                            onCompose={onCompose}
                            videoNumber={videoNumber}
                            onVideoNumberChange={onVideoNumberChange}
                            renderNodeContent={renderNodeContent}
                            mentionReferences={mentionReferences}
                            onContentChange={onContentChange}
                            onStopEditing={() => setIsEditingContent(false)}
                            onRetry={onRetry}
                            onStop={onStop}
                            onViewImage={onViewImage}
                            onToggleBatch={() => onToggleBatch?.(data.id)}
                            onSetBatchPrimary={() => onSetBatchPrimary?.(data)}
                            onOpenTextEditor={onOpenTextEditor}
                            onMoveStart={(event) => onMouseDown(event, data.id)}
                        />
                    ) : null}
                </div>

                {showImageInfo && hasImageContent ? <ImageInfoBar node={data} /> : null}

                {!isGroup && !hasImageContent && !hasVideoContent && !hasAudioContent ? (
                    <div className="pointer-events-none absolute inset-x-0 bottom-0 h-12" style={{ background: `linear-gradient(to top, ${theme.canvas.background}66, transparent)` }} />
                ) : null}

                {referenceSelectionState && (referenceSelectionState !== "available" || hovered) ? (
                    <div
                        className="pointer-events-none absolute inset-0 z-[60] grid place-items-center rounded-[inherit]"
                        style={{
                            background: `color-mix(in srgb, ${theme.canvas.background} ${referenceSelectionState === "target" ? 78 : referenceSelectionState === "disabled" ? 60 : 34}%, transparent)`,
                            boxShadow: referenceSelectionState === "available" ? `inset 0 0 0 2px ${selectionBlue}` : undefined,
                        }}
                    >
                        {referenceSelectionState !== "disabled" ? (
                            <span className="rounded-lg px-3 py-2 text-sm font-medium shadow-sm" style={{ background: theme.toolbar.panel, color: theme.node.text }}>
                                {referenceSelectionState === "target" ? "正在添加参考" : "选择"}
                            </span>
                        ) : null}
                    </div>
                ) : null}

                {!referenceSelectionState ? <ResizeHandle corner="top-left" onMouseDown={handleResizeMouseDown} /> : null}
                {!referenceSelectionState ? <ResizeHandle corner="top-right" onMouseDown={handleResizeMouseDown} /> : null}
                {!referenceSelectionState ? <ResizeHandle corner="bottom-left" onMouseDown={handleResizeMouseDown} /> : null}
                {!referenceSelectionState ? <ResizeHandle corner="bottom-right" onMouseDown={handleResizeMouseDown} /> : null}
            </div>

            {!referenceSelectionState && canConnect ? (
                <>
                    <ConnectionHandleDot side="left" visible={hovered || isSelected || isConnecting} onMouseDown={(event) => onConnectStart(event, data.id, "target")} />
                    <ConnectionHandleDot side="right" visible={hovered || isSelected || isConnecting} onMouseDown={(event) => onConnectStart(event, data.id, "source")} />
                </>
            ) : null}

            {!referenceSelectionState && data.type !== CanvasNodeType.VideoCompose && showPanel && !isGroup && renderPanel ? (
                <div
                    className={
                        "absolute left-1/2 top-full z-[70] max-w-[calc(100vw-24px)] -translate-x-1/2 pt-4 " + (isCanvasImageNodeType(data.type) || data.type === CanvasNodeType.Video || data.type === CanvasNodeType.Audio ? "w-[622px]" : "w-[500px]")
                    }
                >
                    {renderPanel(data)}
                </div>
            ) : null}
            {data.type === CanvasNodeType.Text ? (
                <Modal
                    title="编辑文本"
                    open={textEditorOpen}
                    centered
                    width={760}
                    footer={<Button type="primary" loading={savingContent} onClick={() => void closeTextEditor()}>保存并关闭</Button>}
                    modalRender={(modal) => (
                        <div style={{ display: "contents" }} onMouseDown={(event) => event.stopPropagation()} onPointerDown={(event) => event.stopPropagation()}>
                            {modal}
                        </div>
                    )}
                    onCancel={() => void closeTextEditor()}
                    destroyOnHidden
                >
                    <CanvasResourceMentionTextarea
                        ref={textareaRef}
                        aria-label="节点文本内容"
                        className="thin-scrollbar h-[52dvh] min-h-80 w-full resize-none overflow-y-auto rounded-2xl border p-4 text-[15px] leading-6 outline-none"
                        style={{ background: "transparent", borderColor: theme.toolbar.border, color: theme.node.text }}
                        value={contentDraft}
                        references={mentionReferences}
                        highlightLabels={false}
                        onChange={setContentDraft}
                        onKeyDown={(event) => {
                            if (event.key === "Escape") {
                                event.preventDefault();
                                void closeTextEditor();
                            }
                        }}
                    />
                    {contentSaveError ? <p role="alert" className="mt-3 text-sm" style={{ color: theme.node.muted }}>{contentSaveError}</p> : null}
                </Modal>
            ) : null}
        </div>
    );
});

function GroupImagePreview({ node, previewSize, batchCount, batchExpanded, onToggleBatch, theme }: { node?: CanvasNodeData; previewSize: StorageImageSize; batchCount: number; batchExpanded: boolean; onToggleBatch: () => void; theme: (typeof canvasThemes)[keyof typeof canvasThemes] }) {
    const visibleCount = Math.max(batchCount, 1);
    return (
        <BatchFrame batchCount={visibleCount} batchExpanded={batchExpanded} batchOpening={false} batchRecovering={false} onToggleBatch={onToggleBatch}>
            <div className="flex h-full w-full items-center justify-center overflow-hidden rounded-3xl" style={{ background: theme.node.fill }}>
                {node?.metadata?.content ? (
                    <ProgressiveImage src={node.metadata.content} storageKey={node.metadata.storageKey} highThumbnail={previewSize} alt={node.title} draggable={false} className="pointer-events-none block h-full w-full select-none object-contain" />
                ) : (
                    <div className="text-xs opacity-55" style={{ color: theme.node.muted }}>
                        拖入图片
                    </div>
                )}
            </div>
            {batchCount > 1 ? (
                <button
                    type="button"
                    aria-label={batchExpanded ? "收起图片组" : "展开图片组"}
                    aria-expanded={batchExpanded}
                    className="absolute right-2.5 top-2.5 z-30 flex h-8 items-center justify-center gap-1 rounded-lg border px-2.5 text-xs font-semibold"
                    style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text, boxShadow: theme.overlay.shadow }}
                    onClick={(event) => {
                        event.stopPropagation();
                        onToggleBatch();
                    }}
                    onMouseDown={(event) => event.stopPropagation()}
                >
                    <span className="leading-none">{batchCount}</span>
                    <ChevronRight className={`size-3.5 opacity-55 transition-transform ${batchExpanded ? "rotate-90" : ""}`} />
                </button>
            ) : null}
        </BatchFrame>
    );
}

function GroupVideoSequencePreview({ node, previewSize, batchCount, batchExpanded, onToggleBatch, theme }: { node?: CanvasNodeData; previewSize: StorageImageSize; batchCount: number; batchExpanded: boolean; onToggleBatch: () => void; theme: (typeof canvasThemes)[keyof typeof canvasThemes] }) {
    const src = node?.metadata?.content?.startsWith("blob:") ? node.metadata.content : stableStorageMediaUrl(node?.metadata?.storageKey, node?.metadata?.content || "");
    const isServerVideo = Boolean(storageMediaId(undefined, src));
    const storedPoster = node?.metadata?.thumbnailUrl && storageMediaId(undefined, node.metadata.thumbnailUrl) ? node.metadata.thumbnailUrl : undefined;
    const posterSrc = storedPoster || (isServerVideo ? src : node?.metadata?.thumbnailUrl);
    const posterStorageKey = storedPoster ? undefined : isServerVideo ? node?.metadata?.storageKey : undefined;
    return (
        <BatchFrame batchCount={Math.max(batchCount, 1)} batchExpanded={batchExpanded} batchOpening={false} batchRecovering={false} onToggleBatch={onToggleBatch}>
            <div className="flex h-full w-full flex-col items-center justify-center gap-3 overflow-hidden rounded-3xl" style={{ background: theme.node.fill, color: theme.node.text }}>
                {posterSrc ? (
                    <ProgressiveImage src={posterSrc} storageKey={posterStorageKey} highThumbnail={previewSize} alt="视频序列首帧" draggable={false} className="pointer-events-none block h-full w-full object-cover opacity-80" />
                ) : (
                    <Video className="size-10 opacity-45" />
                )}
                <div className="absolute inset-x-0 bottom-3 flex items-center justify-center gap-2 text-xs font-medium" style={{ color: theme.node.text }}>
                    <span>视频序列</span>
                    {node?.metadata?.sequenceStatus === "composing" ? <span className="opacity-60">合成中</span> : null}
                </div>
            </div>
            {batchCount > 1 ? (
                <button
                    type="button"
                    aria-label={batchExpanded ? "收起视频序列" : "展开视频序列"}
                    aria-expanded={batchExpanded}
                    className="absolute right-2.5 top-2.5 z-30 flex h-8 items-center justify-center gap-1 rounded-lg border px-2.5 text-xs font-semibold"
                    style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text, boxShadow: theme.overlay.shadow }}
                    onClick={(event) => {
                        event.stopPropagation();
                        onToggleBatch();
                    }}
                    onMouseDown={(event) => event.stopPropagation()}
                >
                    <span className="leading-none">{batchCount}</span>
                    <ChevronRight className={`size-3.5 opacity-55 transition-transform ${batchExpanded ? "rotate-90" : ""}`} />
                </button>
            ) : null}
        </BatchFrame>
    );
}
function NodeContent(props: NodeContentRendererProps) {
    if (props.node.type === CanvasNodeType.Group) return null;
    if ((props.node.type === CanvasNodeType.Config || props.node.type === CanvasNodeType.Director) && props.renderNodeContent) return props.renderNodeContent(props.node);
    if (props.node.metadata?.generationStoppedAt) return <div className="flex h-full flex-col items-center justify-center gap-3 px-5 text-center" style={{ color: props.theme.node.text }}>
        <strong className="text-sm">已停止等待</strong><span className="text-xs" style={{ color: props.theme.node.muted }}>已提交任务继续生成并按实际结算，可在历史中查看结果</span>
        <button type="button" className="rounded-md px-3 py-1.5 text-sm hover:opacity-75" style={{ background: props.theme.toolbar.panel }} onMouseDown={(event) => event.stopPropagation()} onClick={(event) => { event.stopPropagation(); props.onRetry?.(props.node); }}>再次生成</button>
    </div>;
    if (props.node.metadata?.status === "loading" && props.node.type !== CanvasNodeType.Text) return <LoadingContent node={props.node} theme={props.theme} now={props.now} onStop={props.onStop} />;
    if (props.node.metadata?.status === "error") return <ErrorContent node={props.node} theme={props.theme} onRetry={props.onRetry} />;
    if (props.isBatchRoot) return props.node.type === CanvasNodeType.Panorama ? <PanoramaNodeContent {...props} /> : <ImageNodeContent {...props} />;
    const Renderer = nodeContentRenderers[props.node.type];
    return Renderer ? <Renderer {...props} /> : <UnknownNodeContent theme={props.theme} />;
}

const nodeContentRenderers = {
    [CanvasNodeType.Text]: TextContent,
    [CanvasNodeType.Image]: ImageNodeContent,
    [CanvasNodeType.Panorama]: PanoramaNodeContent,
    [CanvasNodeType.Config]: EmptyImageContent,
    [CanvasNodeType.Video]: VideoNodeContent,
    [CanvasNodeType.VideoCompose]: VideoComposeContent,
    [CanvasNodeType.Audio]: AudioNodeContent,
    [CanvasNodeType.Director]: EmptyImageContent,
} satisfies Partial<Record<CanvasNodeType, (props: NodeContentRendererProps) => ReactNode>>;

function LoadingContent({ node, theme, now, onStop }: Pick<NodeContentRendererProps, "node" | "theme" | "now" | "onStop">) {
    const startTimeRef = useRef(Date.now());
    const [localNow, setLocalNow] = useState(Date.now());
    useEffect(() => {
        if (now !== undefined) return;
        const timer = window.setInterval(() => setLocalNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [now]);
    const currentNow = now ?? localNow;
    const startedAt = typeof node.metadata?.startedAt === "number" ? node.metadata.startedAt : startTimeRef.current;
    const elapsedMs = Math.max(0, currentNow - startedAt);
    const progress = Math.max(0, Math.min(100, Math.round(node.metadata?.progress || 0)));
    const stoppable = onStop && !node.metadata?.imageOperation && !node.metadata?.sequenceOutput &&
        ([CanvasNodeType.Image, CanvasNodeType.Panorama, CanvasNodeType.Video].includes(node.type) ||
            node.type === CanvasNodeType.Audio && Boolean(node.currentAttemptId));
    const stopButton = stoppable ? <button type="button" disabled={Boolean(node.metadata?.cancelRequestedAt)}
        className="rounded-md px-3 py-1.5 text-xs hover:opacity-75 disabled:opacity-50"
        style={{ background: theme.toolbar.panel, color: theme.node.text }}
        title={node.currentAttemptId ? "向服务端记录停止意图，任务状态与费用以实际处理为准"
            : "停止当前等待，已提交任务继续按实际生成计费，并保留历史"}
        onMouseDown={(event) => event.stopPropagation()}
        onClick={(event) => { event.stopPropagation(); onStop(node); }}>
        {node.currentAttemptId ? node.metadata?.cancelRequestedAt ? "已请求停止" : "请求停止" : "停止等待"}
    </button> : null;


    if (node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose) {
        return (
            <div className="flex h-full w-full flex-col justify-between overflow-hidden p-4" style={{ color: theme.node.text }}>
                <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3">
                    <LogoLoader size={40} />
                    <div className="text-sm font-semibold" style={{ color: selectionBlue }}>
                        {node.type === CanvasNodeType.VideoCompose ? "正在合成" : "正在创作"} {progress}%
                    </div>
                    <span className="rounded-full px-2 py-1 text-xs" style={{ background: theme.toolbar.panel, color: theme.node.text }}>
                        {formatDuration(elapsedMs)}
                    </span>
                    {stopButton}
                </div>
                <div className="space-y-1">
                    <div className="flex items-center justify-between text-[11px]" style={{ color: theme.node.muted }}>
                        <span>当前创作进度</span>
                        <span>{progress}%</span>
                    </div>
                    <div className="h-1.5 overflow-hidden rounded-full" style={{ background: theme.node.stroke }}>
                        <div className="h-full rounded-full transition-all" style={{ width: `${progress}%`, background: selectionBlue }} />
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div className="flex h-full w-full flex-col items-center justify-center gap-3" style={{ color: theme.node.activeStroke }}>
            <LogoLoader size={40} />
            <span className="text-[10px] tracking-[0.2em]">{node.metadata?.cancelRequestedAt ? "已请求停止，等待任务确认" : node.metadata?.audioTaskPhase === "unconfirmed" || node.metadata?.imageTaskPhase === "confirming" ? "正在确认受理状态" : node.metadata?.imageTaskPhase === "preparing" ? "正在准备参考图" : node.metadata?.imageTaskPhase === "submitting" ? "正在提交任务" : progress > 0 ? `生成中 ${progress}%` : "生成中"}</span>
            <span className="rounded-full border px-2 py-1 text-xs tracking-normal" style={{ borderColor: theme.node.stroke, color: theme.node.text }}>
                {formatDuration(elapsedMs)}
            </span>
            {stopButton}
            {progress > 0 ? (
                <div className="h-1.5 w-28 overflow-hidden rounded-full" style={{ background: theme.node.stroke }}>
                    <div className="h-full rounded-full transition-all" style={{ width: `${progress}%`, background: theme.node.activeStroke }} />
                </div>
            ) : null}
        </div>
    );
}

function ErrorContent({ node, theme, onRetry }: Pick<NodeContentRendererProps, "node" | "theme" | "onRetry">) {
    return (
        <div className="flex max-w-[280px] flex-col items-center gap-3 px-5 text-center">
            {node.metadata?.errorDetails ? (
                <p className="m-0 text-xs leading-5" style={{ color: theme.node.text }}>
                    {node.metadata?.imageTaskPhase === "unconfirmed" ? node.metadata.errorDetails : getErrorMessage(node.metadata.errorDetails, "生成失败")}
                </p>
            ) : null}
            {node.metadata?.errorDetails ? <details className="max-w-full text-left text-xs" onClick={(event) => event.stopPropagation()} onMouseDown={(event) => event.stopPropagation()}><summary className="cursor-pointer" style={{ color: theme.node.muted }}>查看错误详情</summary><pre className="max-h-48 overflow-auto whitespace-pre-wrap break-words">{getErrorMessage(node.metadata.errorDetails, "生成失败")}</pre></details> : null}
            <button
                type="button"
                className="inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition hover:scale-[1.02]"
                style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
                onClick={(event) => {
                    event.stopPropagation();
                    onRetry?.(node);
                }}
                onMouseDown={(event) => event.stopPropagation()}
            >
                <RefreshCw className="size-3.5" />
                {node.metadata?.videoTaskPhase === "unconfirmed" ? "重新获取" : node.metadata?.imageTaskPhase === "unconfirmed" || node.metadata?.audioTaskPhase === "unconfirmed" ? "查询原任务" : "重试"}
            </button>
        </div>
    );
}
function UnknownNodeContent({ theme }: Pick<NodeContentRendererProps, "theme">) {
    return (
        <div className="flex h-full w-full items-center justify-center text-sm" style={{ color: theme.node.placeholder }}>
            未知节点
        </div>
    );
}

function TextContent({ node, theme, textSelectionEnabled = false }: NodeContentRendererProps) {
    const fontSize = node.metadata?.fontSize || 14;
    const textStyle = {
        fontSize: `${fontSize}px`,
        lineHeight: `${Math.round(fontSize * 1.65)}px`,
        color: theme.node.text,
        boxSizing: "border-box",
        cursor: textSelectionEnabled ? "text" : "default",
        userSelect: textSelectionEnabled ? "text" : "none",
    } as React.CSSProperties;

    return (
        <div
            className={`thin-scrollbar block h-full w-full overflow-y-auto whitespace-pre-wrap break-words bg-transparent pb-4 pl-4 pr-4 pt-0 font-mono ${textSelectionEnabled ? "cursor-text select-text" : "cursor-default"}`}
            style={textStyle}
            onMouseDown={(event) => {
                if (textSelectionEnabled) event.stopPropagation();
            }}
            onPointerDown={(event) => {
                if (textSelectionEnabled) event.stopPropagation();
            }}
            onWheel={(event) => event.stopPropagation()}
        >
            {node.metadata?.content || <span style={{ color: theme.node.placeholder }}>暂无文字</span>}
        </div>
    );
}

function ImageNodeContent(props: NodeContentRendererProps) {
    if (!props.node.metadata?.content && props.isBatchRoot) {
        const content =
            props.node.metadata?.status === "loading" ? (
                <LoadingContent node={props.node} theme={props.theme} now={props.now} />
            ) : props.node.metadata?.status === "error" ? (
                <ErrorContent node={props.node} theme={props.theme} onRetry={props.onRetry} />
            ) : (
                <EmptyImageContent {...props} isBatchRoot={false} />
            );
        return (
            <BatchFrame batchCount={props.batchCount} batchExpanded={props.batchExpanded} batchOpening={props.batchOpening} batchRecovering={props.batchRecovering} onToggleBatch={props.onToggleBatch}>
                {content}
            </BatchFrame>
        );
    }
    if (!props.node.metadata?.content) return <EmptyImageContent {...props} />;

    return (
        <ImageContent
            node={props.node}
            previewSize={props.previewSize}
            isBatchRoot={props.isBatchRoot}
            batchCount={props.batchCount}
            batchExpanded={props.batchExpanded}
            batchOpening={props.batchOpening}
            batchRecovering={props.batchRecovering}
            onToggleBatch={props.onToggleBatch}
            onSetBatchPrimary={props.onSetBatchPrimary}
        />
    );
}

function PanoramaNodeContent(props: NodeContentRendererProps) {
    const src = props.node.metadata?.content;
    if (!src) return <ImageNodeContent {...props} />;
    const proxyGeneratedPanorama = Boolean(props.node.metadata?.imageTaskId || props.node.metadata?.imageTaskResultId) && !props.node.metadata?.storageKey;

    return (
        <ImageContent
            node={props.node}
            previewSize={props.previewSize}
            isBatchRoot={props.isBatchRoot}
            batchCount={props.batchCount}
            batchExpanded={props.batchExpanded}
            batchOpening={props.batchOpening}
            batchRecovering={props.batchRecovering}
            onToggleBatch={props.onToggleBatch}
            onSetBatchPrimary={props.onSetBatchPrimary}
            media={
                <CanvasPanoramaViewer
                    src={src}
                    alt={props.node.title}
                    previewSize={props.previewSize}
                    proxyGeneratedPanorama={proxyGeneratedPanorama}
                    expandOnDoubleClick={!props.isBatchRoot}
                    onMoveStart={props.onMoveStart}
                    onOpen={props.onViewImage ? () => props.onViewImage?.(props.node) : undefined}
                />
            }
        />
    );
}

function EmptyImageContent({ node, theme, isBatchRoot, batchCount, batchExpanded, batchOpening, batchRecovering, onToggleBatch }: NodeContentRendererProps) {
    const content = (
        <div className="flex h-full w-full flex-col items-center justify-center gap-3" style={{ color: theme.node.placeholder }}>
            <div className="flex size-14 items-center justify-center rounded-2xl" style={{ background: theme.toolbar.activeBg }}>
                <ImageIcon className="size-6 opacity-30" />
            </div>
            <span className="text-[10px] tracking-[0.18em] opacity-50">{node.type === CanvasNodeType.Panorama ? "空全景图节点" : "空图片节点"}</span>
        </div>
    );
    if (isBatchRoot)
        return (
            <BatchFrame batchCount={batchCount} batchExpanded={batchExpanded} batchOpening={batchOpening} batchRecovering={batchRecovering} onToggleBatch={onToggleBatch}>
                {content}
            </BatchFrame>
        );
    return content;
}

function VideoNodeContent({ node, previewSize, theme, isSelected, onViewImage }: Pick<NodeContentRendererProps, "node" | "previewSize" | "theme" | "isSelected" | "onViewImage">) {
    const src = node.metadata?.content?.startsWith("blob:") ? node.metadata.content : stableStorageMediaUrl(node.metadata?.storageKey, node.metadata?.content || "");
    if (!src)
        return (
            <div className="flex h-full w-full flex-col items-center justify-center gap-3" style={{ color: theme.node.placeholder }}>
                <Video className="size-7 opacity-35" />
                <span className="text-sm">{node.metadata?.storageKey || node.metadata?.content ? "正在加载视频..." : "空视频节点"}</span>
            </div>
        );
    return <VideoNodePlayer key={src} src={src} node={node} previewSize={previewSize} theme={theme} isSelected={isSelected} onViewImage={onViewImage} />;
}

function watchVideoIdle(video: HTMLVideoElement, onTimeout: () => void) {
    let deadline = performance.now() + REQUEST_TIMEOUT_MS.mediaIdle;
    let lastTime = video.currentTime;
    let lastDuration = video.duration;
    let lastWidth = video.videoWidth;
    let lastHeight = video.videoHeight;
    let hadMetadata = video.readyState >= HTMLMediaElement.HAVE_METADATA;
    let hadFrame = video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA;
    let lastFrames = video.getVideoPlaybackQuality?.().totalVideoFrames ?? 0;
    const bufferedRanges: number[] = [];
    const observeProgress = () => {
        const frames = video.getVideoPlaybackQuality?.().totalVideoFrames ?? 0;
        const hasMetadata = video.readyState >= HTMLMediaElement.HAVE_METADATA;
        const hasFrame = video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA;
        let progressed = video.currentTime !== lastTime || frames > lastFrames || (!hadMetadata && hasMetadata) || (!hadFrame && hasFrame)
            || (!Number.isNaN(video.duration) && !Object.is(video.duration, lastDuration))
            || (video.videoWidth > 0 && video.videoWidth !== lastWidth) || (video.videoHeight > 0 && video.videoHeight !== lastHeight);
        const buffered = video.buffered;
        for (let index = 0; index < buffered.length; index += 1) {
            const start = buffered.start(index);
            const end = buffered.end(index);
            if (bufferedRanges[index * 2] === undefined || start < bufferedRanges[index * 2] || end > bufferedRanges[index * 2 + 1]) progressed = true;
            bufferedRanges[index * 2] = start;
            bufferedRanges[index * 2 + 1] = end;
        }
        bufferedRanges.length = buffered.length * 2;
        lastTime = video.currentTime;
        lastFrames = frames;
        hadMetadata ||= hasMetadata;
        hadFrame ||= hasFrame;
        lastDuration = video.duration;
        lastWidth = video.videoWidth;
        lastHeight = video.videoHeight;
        if (progressed) deadline = performance.now() + REQUEST_TIMEOUT_MS.mediaIdle;
    };
    // Events alone are not progress: repeated waiting/stalled events must not renew the deadline.
    const progressEvents = ["progress", "loadedmetadata", "loadeddata", "durationchange", "timeupdate", "resize"] as const;
    for (const event of progressEvents) video.addEventListener(event, observeProgress);
    observeProgress();
    let timer: number;
    const stop = () => {
        window.clearTimeout(timer);
        for (const event of progressEvents) video.removeEventListener(event, observeProgress);
    };
    const check = () => {
        // Sampling also detects buffered/frame advancement when a browser coalesces media events.
        observeProgress();
        const remaining = deadline - performance.now();
        if (remaining <= 0) {
            stop();
            onTimeout();
        } else timer = window.setTimeout(check, Math.min(1_000, remaining));
    };
    timer = window.setTimeout(check, Math.min(1_000, REQUEST_TIMEOUT_MS.mediaIdle));
    return stop;
}

function VideoNodePlayer({ src, node, previewSize, theme, isSelected, onViewImage }: Pick<NodeContentRendererProps, "node" | "previewSize" | "theme" | "isSelected" | "onViewImage"> & { src: string }) {
    const containerRef = useRef<HTMLDivElement>(null);
    const videoRef = useRef<HTMLVideoElement>(null);
    const seekingRef = useRef(false);
    const wantsPlaybackRef = useRef(false);
    const playRequestRef = useRef(0);
    const pendingPlayRef = useRef<{ video: HTMLVideoElement; request: number } | null>(null);
    const sourceLoadingRef = useRef(false);
    const loadingHintTimerRef = useRef<number | null>(null);
    const [loadAttempt, setLoadAttempt] = useState(0);
    const [status, setStatus] = useState<"idle" | "loading" | "ready" | "error">("idle");
    const [loadingHintVisible, setLoadingHintVisible] = useState(false);
    const [wantsPlayback, setWantsPlayback] = useState(false);
    const [awaitingPlayback, setAwaitingPlayback] = useState(false);
    const [error, setError] = useState("");
    const [hasFrame, setHasFrame] = useState(false);
    const [mediaDurationMs, setMediaDurationMs] = useState(0);
    const [currentTime, setCurrentTime] = useState(0);
    const isServerVideo = Boolean(storageMediaId(undefined, src));
    const storedPoster = node.metadata?.thumbnailUrl && storageMediaId(undefined, node.metadata.thumbnailUrl) ? node.metadata.thumbnailUrl : undefined;
    const posterSrc = storedPoster || (isServerVideo ? src : node.metadata?.thumbnailUrl);
    const posterStorageKey = storedPoster ? undefined : isServerVideo ? node.metadata?.storageKey : undefined;
    const clearLoadingHint = useCallback(() => {
        if (loadingHintTimerRef.current !== null) window.clearTimeout(loadingHintTimerRef.current);
        loadingHintTimerRef.current = null;
        setLoadingHintVisible(false);
    }, []);
    const beginLoading = useCallback(() => {
        setStatus("loading");
        if (loadingHintTimerRef.current !== null) return;
        loadingHintTimerRef.current = window.setTimeout(() => setLoadingHintVisible(true), 200);
    }, []);
    const pausePlayback = useCallback(() => {
        wantsPlaybackRef.current = false;
        playRequestRef.current += 1;
        pendingPlayRef.current = null;
        seekingRef.current = false;
        setWantsPlayback(false);
        setAwaitingPlayback(false);
        const video = videoRef.current;
        video?.pause();
        clearLoadingHint();
        setStatus((value) => value === "loading" ? (video && video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA ? "ready" : "idle") : value);
    }, [clearLoadingHint]);
    const failPlayback = useCallback((message: string) => {
        pausePlayback();
        sourceLoadingRef.current = false;
        setHasFrame(false);
        setError(message);
        setStatus("error");
    }, [pausePlayback]);
    const playVideo = (video: HTMLVideoElement) => {
        wantsPlaybackRef.current = true;
        setWantsPlayback(true);
        if (pendingPlayRef.current?.video === video) return;
        setAwaitingPlayback(true);
        const request = ++playRequestRef.current;
        const source = video.getAttribute("src");
        pendingPlayRef.current = { video, request };
        // Buffered resume goes straight to play(); only actual data waits need a hint.
        if (video.readyState < HTMLMediaElement.HAVE_FUTURE_DATA || video.seeking) beginLoading();
        void video.play().then(() => {
            if (pendingPlayRef.current?.request === request) pendingPlayRef.current = null;
        }, (reason: unknown) => {
            if (pendingPlayRef.current?.request === request) pendingPlayRef.current = null;
            if (videoRef.current !== video || request !== playRequestRef.current || !wantsPlaybackRef.current) return;
            if (reason instanceof DOMException && reason.name === "AbortError" && (sourceLoadingRef.current || video.getAttribute("src") !== source)) {
                beginLoading();
                return;
            }
            failPlayback(reason instanceof DOMException && reason.name === "NotAllowedError" ? "浏览器未允许播放，请重试" : "视频播放失败，请重试");
        });
    };
    const togglePlayback = () => {
        if (wantsPlaybackRef.current) {
            pausePlayback();
            return;
        }
        const video = videoRef.current;
        if (!video || status === "error") {
            wantsPlaybackRef.current = true;
            playRequestRef.current += 1;
            pendingPlayRef.current = null;
            seekingRef.current = false;
            sourceLoadingRef.current = true;
            setWantsPlayback(true);
            setError("");
            setHasFrame(false);
            setMediaDurationMs(0);
            setCurrentTime(0);
            beginLoading();
            setLoadAttempt((value) => value + 1);
        } else playVideo(video);
    };
    const seekFromEvent = (event: React.PointerEvent<HTMLDivElement>) => {
        const video = videoRef.current;
        if (!video || !Number.isFinite(video.duration) || video.duration <= 0) return;
        const rect = event.currentTarget.getBoundingClientRect();
        const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
        video.currentTime = ratio * video.duration;
        setCurrentTime(video.currentTime);
    };
    useEffect(() => {
        if (isSelected) containerRef.current?.focus({ preventScroll: true });
        else {
            pausePlayback();
            if (document.activeElement === containerRef.current) containerRef.current?.blur();
            if (document.activeElement === videoRef.current) videoRef.current?.blur();
        }
    }, [isSelected, pausePlayback]);
    // Pending play promises need the same idle deadline as data waits, even when a
    // buffered resume never emits waiting and never shows the delayed loading hint.
    const shouldMonitor = awaitingPlayback || status === "loading";
    useEffect(() => {
        const video = videoRef.current;
        if (!shouldMonitor || !isSelected || !video) return;
        return watchVideoIdle(video, () => {
            if (videoRef.current === video && (wantsPlaybackRef.current || video.seeking)) failPlayback("视频加载超时，请重试");
        });
    }, [shouldMonitor, isSelected, loadAttempt, failPlayback]);
    useEffect(() => () => {
        wantsPlaybackRef.current = false;
        playRequestRef.current += 1;
        pendingPlayRef.current = null;
        if (loadingHintTimerRef.current !== null) window.clearTimeout(loadingHintTimerRef.current);
        videoRef.current?.pause();
    }, []);
    const controlStyle = { background: theme.toolbar.panel, color: theme.toolbar.item };
    const controlClassName = "absolute bottom-2 z-20 flex size-7 items-center justify-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]";
    const keepVideoFocus = (event: React.MouseEvent<HTMLButtonElement>) => {
        event.preventDefault();
        if (!isSelected && event.button === 0) return;
        event.stopPropagation();
        if (isSelected) containerRef.current?.focus({ preventScroll: true });
    };
    const duration = mediaDurationMs / 1000;
    const loading = status === "loading";
    return (
        <div
            ref={containerRef}
            tabIndex={-1}
            className="relative h-full w-full overflow-hidden rounded-[18px] outline-none"
            style={{ background: theme.node.fill }}
            onKeyDown={(event) => {
                if (isSelected && event.code === "Space") {
                    event.preventDefault();
                    event.stopPropagation();
                    if (!event.repeat) togglePlayback();
                }
            }}
            onDoubleClick={(event) => {
                event.preventDefault();
                event.stopPropagation();
                pausePlayback();
                onViewImage?.(node);
            }}
        >
            {!hasFrame ? posterSrc ? (
                <ProgressiveImage src={posterSrc} storageKey={posterStorageKey} highThumbnail={previewSize} alt={`${node.title}首帧`} draggable={false} className="pointer-events-none absolute inset-0 h-full w-full select-none object-contain" />
            ) : (
                <div className="pointer-events-none absolute inset-0 grid place-items-center" style={{ color: theme.node.placeholder }}><Video className="size-7 opacity-35" /></div>
            ) : null}
            <ControlledVideo
                    key={loadAttempt}
                    ref={videoRef}
                    src={src}
                    tabIndex={-1}
                    playsInline
                    preload={loadAttempt ? "auto" : "none"}
                    className={`h-full w-full object-contain outline-none ${hasFrame ? "" : "opacity-0"}`}
                    onEmptied={() => {
                        sourceLoadingRef.current = true;
                        playRequestRef.current += 1;
                        pendingPlayRef.current = null;
                        if (wantsPlaybackRef.current) beginLoading();
                    }}
                    onLoadStart={() => {
                        sourceLoadingRef.current = true;
                        playRequestRef.current += 1;
                        pendingPlayRef.current = null;
                        if (wantsPlaybackRef.current) beginLoading();
                    }}
                    onLoadedMetadata={(event) => {
                        const video = event.currentTarget;
                        setMediaDurationMs(Number.isFinite(video.duration) ? video.duration * 1000 : 0);
                        // ControlledVideo restores a renewed URL before this callback.
                        // A pause/deselection made during renewal must override that saved intent.
                        if (!isSelected || !wantsPlaybackRef.current) video.pause();
                    }}
                    onLoadedData={() => { if (status !== "error") setHasFrame(true); }}
                    onCanPlay={(event) => {
                        sourceLoadingRef.current = false;
                        if (wantsPlaybackRef.current) {
                            if (event.currentTarget.paused) playVideo(event.currentTarget);
                        } else if (status !== "error") {
                            clearLoadingHint();
                            setHasFrame(true);
                            setStatus("ready");
                        }
                    }}
                    onPlaying={(event) => {
                        if (!isSelected || !wantsPlaybackRef.current) {
                            pausePlayback();
                            return;
                        }
                        sourceLoadingRef.current = false;
                        clearLoadingHint();
                        setAwaitingPlayback(false);
                        setHasFrame(true);
                        setStatus("ready");
                    }}
                    onWaiting={(event) => {
                        if (isSelected && status !== "error" && (wantsPlaybackRef.current || event.currentTarget.seeking)) beginLoading();
                    }}
                    onStalled={(event) => {
                        if (isSelected && status !== "error" && (wantsPlaybackRef.current || event.currentTarget.seeking) && event.currentTarget.readyState < HTMLMediaElement.HAVE_FUTURE_DATA) beginLoading();
                    }}
                    onSeeking={(event) => {
                        if (!isSelected || status === "error") return;
                        const video = event.currentTarget;
                        if (video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) {
                            for (let index = 0; index < video.buffered.length; index += 1) {
                                if (video.currentTime >= video.buffered.start(index) && video.currentTime <= video.buffered.end(index)) return;
                            }
                        }
                        beginLoading();
                    }}
                    onSeeked={(event) => {
                        const video = event.currentTarget;
                        if (status === "error" || video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) return;
                        setCurrentTime(video.currentTime);
                        setHasFrame(true);
                        if (!wantsPlaybackRef.current || video.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) {
                            clearLoadingHint();
                            setStatus("ready");
                        }
                        if (wantsPlaybackRef.current && video.paused && video.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) playVideo(video);
                    }}
                    onError={() => failPlayback("视频加载失败，请重试")}
                    onTimeUpdate={(event) => {
                        if (!seekingRef.current) setCurrentTime(event.currentTarget.currentTime);
                    }}
                    onPause={(event) => {
                        // A queued pause from a rapid pause/play pair is no longer current.
                        if (!event.currentTarget.paused) return;
                        // A renewed private URL resets the element before restoring playback.
                        if (wantsPlaybackRef.current && (sourceLoadingRef.current || event.currentTarget.readyState === HTMLMediaElement.HAVE_NOTHING)) {
                            beginLoading();
                            return;
                        }
                        pausePlayback();
                    }}
                    onEnded={() => {
                        pausePlayback();
                        setStatus("ready");
                    }}
                />
            {loading && loadingHintVisible ? (
                <div role="status" aria-label="正在加载视频" className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center">
                    <div className="flex flex-col items-center gap-2 rounded-2xl px-4 py-3 text-[11px]" style={controlStyle}>
                        <LogoLoader size={20} label="正在加载视频" />
                    </div>
                </div>
            ) : status === "error" ? (
                <div role="alert" className="absolute inset-0 z-10 flex items-center justify-center p-4">
                    <div className="flex max-w-full flex-col items-center gap-2 rounded-2xl px-4 py-3 text-center text-xs" style={controlStyle}>
                        <span>{error}</span>
                        <button type="button" className="flex items-center gap-1.5 rounded-md px-2 py-1 transition-opacity hover:opacity-70" onClick={(event) => { event.stopPropagation(); togglePlayback(); }} onMouseDown={keepVideoFocus} onDoubleClick={(event) => event.stopPropagation()}>
                            <RefreshCw className="size-3.5" />重试播放
                        </button>
                    </div>
                </div>
            ) : !hasFrame && !wantsPlayback ? (
                <button type="button" aria-label="播放视频" title="播放视频" className="absolute left-1/2 top-1/2 z-10 grid size-11 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full opacity-85 transition-opacity hover:opacity-100" style={controlStyle} onClick={(event) => { event.stopPropagation(); togglePlayback(); }} onMouseDown={keepVideoFocus} onDoubleClick={(event) => event.stopPropagation()}>
                    <Play className="size-5" />
                </button>
            ) : null}
            {mediaDurationMs > 0 ? (
                <span className="pointer-events-none absolute right-2 top-2 z-20 flex h-7 items-center justify-center rounded-md px-2 text-[11px] font-medium opacity-70 backdrop-blur" style={controlStyle}>
                    {new Date(mediaDurationMs).toISOString().slice(mediaDurationMs >= 3_600_000 ? 11 : 14, 19)}
                </span>
            ) : null}
            {duration > 0 ? (
                <div
                    className="absolute bottom-10 left-2 right-2 z-30 h-4 cursor-pointer"
                    onPointerDown={(event) => {
                        event.preventDefault();
                        event.stopPropagation();
                        seekingRef.current = true;
                        event.currentTarget.setPointerCapture(event.pointerId);
                        seekFromEvent(event);
                    }}
                    onPointerMove={(event) => {
                        if (!seekingRef.current) return;
                        event.stopPropagation();
                        seekFromEvent(event);
                    }}
                    onPointerUp={(event) => {
                        event.stopPropagation();
                        seekingRef.current = false;
                    }}
                    onPointerCancel={() => { seekingRef.current = false; }}
                    onWheel={(event) => event.stopPropagation()}
                >
                    <div className="absolute inset-x-0 top-1.5 h-1 rounded-full" style={{ background: theme.toolbar.border }}>
                        <div className="h-full rounded-full" style={{ width: `${Math.min(100, (currentTime / duration) * 100)}%`, background: theme.toolbar.item }} />
                    </div>
                </div>
            ) : null}
            <button
                type="button"
                title={wantsPlayback ? "暂停" : status === "error" ? "重试播放" : "播放"}
                aria-label={wantsPlayback ? "暂停" : status === "error" ? "重试播放" : "播放"}
                className={`${controlClassName} left-2`}
                style={controlStyle}
                onClick={(event) => {
                    event.stopPropagation();
                    togglePlayback();
                }}
                onMouseDown={keepVideoFocus}
                onDoubleClick={(event) => event.stopPropagation()}
            >
                {wantsPlayback ? <Pause className="size-3.5" /> : <Play className="size-3.5" />}
            </button>
            <button
                type="button"
                title="放大预览"
                aria-label="放大预览"
                className={`${controlClassName} right-2`}
                style={controlStyle}
                onClick={(event) => {
                    event.stopPropagation();
                    pausePlayback();
                    onViewImage?.(node);
                }}
                onMouseDown={keepVideoFocus}
                onDoubleClick={(event) => event.stopPropagation()}
            >
                <Maximize2 className="size-3.5" />
            </button>
        </div>
    );
}

function VideoComposeContent({ node, previewSize, theme, isSelected, composeSources = [], onCompose, onViewImage }: NodeContentRendererProps) {
    if (node.metadata?.content) return <VideoNodeContent node={node} previewSize={previewSize} theme={theme} isSelected={isSelected} onViewImage={onViewImage} />;
    const readyCount = composeSources.filter((source) => source.ready).length;
    const canCompose = composeSources.length >= 2 && readyCount === composeSources.length && node.metadata?.status !== "loading";
    return (
        <div className="flex h-full w-full flex-col gap-3 overflow-hidden p-3" style={{ background: theme.node.fill, color: theme.node.text }}>
            <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                    <Video className="size-4 shrink-0" style={{ color: selectionBlue }} />
                    <span className="truncate text-sm font-semibold">视频合成</span>
                </div>
                <span className="shrink-0 text-[11px]" style={{ color: theme.node.muted }}>
                    {readyCount}/{composeSources.length} 就绪
                </span>
            </div>
            {composeSources.length ? (
                <div className="thin-scrollbar min-h-0 flex-1 space-y-1 overflow-y-auto pr-1">
                    {composeSources.map((source) => (
                        <div key={source.id} className="flex items-center gap-1.5 rounded-lg px-2 py-1.5" style={{ background: theme.toolbar.panel }}>
                            <span className="w-6 shrink-0 text-[11px]" style={{ color: theme.node.muted }}>
                                {source.number}
                            </span>
                            <span className="min-w-0 flex-1 truncate text-xs">{source.title}</span>
                            <span className="shrink-0 text-[10px]" style={{ color: source.ready ? "#16a34a" : source.status === "error" ? "#dc2626" : theme.node.muted }}>
                                {source.ready ? "已就绪" : source.status === "error" ? "失败" : source.status === "loading" ? "生成中" : "待处理"}
                            </span>

                        </div>
                    ))}
                </div>
            ) : (
                <div className="flex min-h-0 flex-1 flex-col items-center justify-center text-center text-xs" style={{ color: theme.node.muted }}>
                    <span>连接 2 个以上视频节点</span>
                    <span className="mt-1 max-w-64 text-[10px] opacity-75">从视频节点右侧连接到此处；将按视频编号从小到大合成</span>
                </div>
            )}
            <button
                type="button"
                disabled={!canCompose}
                className="flex h-8 shrink-0 items-center justify-center gap-2 rounded-lg border text-xs font-medium transition disabled:cursor-not-allowed disabled:opacity-40"
                style={{ borderColor: theme.toolbar.border, background: canCompose ? selectionBlue : theme.toolbar.panel, color: canCompose ? "#fff" : theme.node.muted }}
                onClick={(event) => {
                    event.stopPropagation();
                    onCompose?.();
                }}
                onMouseDown={(event) => event.stopPropagation()}
            >
                <Play className="size-3.5" />
                {node.metadata?.status === "success" ? "重新合成" : "合成视频"}
            </button>
        </div>
    );
}

function AudioNodeContent({ node, theme }: NodeContentRendererProps) {
    const src = node.metadata?.content?.startsWith("blob:") ? node.metadata.content : stableStorageMediaUrl(node.metadata?.storageKey, node.metadata?.content || "");
    if (!src)
        return (
            <div className="flex h-full w-full flex-col items-center justify-center gap-2" style={{ color: theme.node.placeholder }}>
                <Music2 className="size-7 opacity-35" />
                <span className="text-sm">{node.metadata?.storageKey || node.metadata?.content ? "正在加载音频..." : "空音频节点"}</span>
            </div>
        );
    return (
        <div className="flex h-full w-full flex-col justify-center gap-3 px-4" style={{ background: theme.node.fill, color: theme.node.text }}>
            <div className="flex min-w-0 items-center gap-2 text-sm opacity-70">
                <Music2 className="size-4 shrink-0" />
                <span className="truncate">{node.title || "音频"}</span>
            </div>
            <ControlledAudio src={src} controls className="w-full" data-canvas-no-zoom />
        </div>
    );
}

function ImageContent({
    node,
    previewSize,
    isBatchRoot,
    batchCount,
    batchExpanded,
    batchOpening,
    batchRecovering,
    onToggleBatch,
    onSetBatchPrimary,
    media,
}: {
    node: CanvasNodeData;
    previewSize: StorageImageSize;
    isBatchRoot: boolean;
    batchCount: number;
    batchExpanded: boolean;
    batchOpening: boolean;
    batchRecovering: boolean;
    onToggleBatch?: () => void;
    onSetBatchPrimary?: () => void;
    media?: ReactNode;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const isBatchChild = Boolean(node.metadata?.batchRootId);

    return (
        <BatchFrame batchCount={isBatchRoot ? batchCount : 0} batchExpanded={batchExpanded} batchOpening={batchOpening} batchRecovering={batchRecovering} onToggleBatch={onToggleBatch}>
            <div className="h-full w-full overflow-hidden rounded-3xl">
                {media ?? (
                    <ProgressiveImage src={node.metadata!.content!}
                        storageKey={node.metadata?.storageKey}
                        highThumbnail={previewSize}
                        alt={node.title}
                        draggable={false}
                        onDragStart={(event) => event.preventDefault()}
                        className={`pointer-events-none block h-full w-full select-none ${node.metadata?.freeResize ? "object-fill" : "object-contain"}`} />
                )}
            </div>
            {isBatchRoot ? (
                <button
                    type="button"
                    className="absolute right-2.5 top-2.5 z-30 flex h-8 items-center justify-center gap-1 rounded-full border px-2.5 text-xs font-semibold shadow-[0_6px_18px_rgba(15,23,42,.10)] backdrop-blur-md transition hover:scale-[1.02]"
                    style={{ background: `${theme.toolbar.panel}d9`, borderColor: `${theme.toolbar.border}cc`, color: theme.node.text }}
                    aria-label={batchExpanded ? "图片组已展开" : "图片组已收起"}
                    onClick={(event) => {
                        event.stopPropagation();
                        onToggleBatch?.();
                    }}
                    onMouseDown={(event) => event.stopPropagation()}
                    onPointerDown={(event) => event.stopPropagation()}
                >
                    <span className="leading-none text-[#2f80ff]">{batchCount}</span>
                    <ChevronRight className={`size-3.5 opacity-55 transition-transform ${batchExpanded ? "rotate-90" : ""}`} />
                </button>
            ) : null}
            {isBatchChild ? (
                <button
                    type="button"
                    className="absolute right-3 top-3 z-30 flex h-9 items-center gap-1.5 rounded-xl border px-2.5 text-xs font-medium opacity-0 shadow-[0_8px_20px_rgba(68,64,60,.13)] backdrop-blur-md transition group-hover/batch:opacity-100 hover:scale-[1.02]"
                    style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
                    onClick={(event) => {
                        event.stopPropagation();
                        onSetBatchPrimary?.();
                    }}
                    onMouseDown={(event) => event.stopPropagation()}
                    onPointerDown={(event) => event.stopPropagation()}
                >
                    <Star className="size-3.5 text-[#2f80ff]" />
                    设为主图
                </button>
            ) : null}
        </BatchFrame>
    );
}

function ImageInfoBar({ node }: { node: CanvasNodeData }) {
    const width = Math.round(node.metadata?.naturalWidth || node.width);
    const height = Math.round(node.metadata?.naturalHeight || node.height);
    const size = formatBytes(node.metadata?.bytes || 0);
    return (
        <div className="pointer-events-none absolute bottom-3 right-3 z-40 max-w-[calc(100%-24px)]">
            <span className="max-w-full truncate rounded-md bg-black/55 px-2 py-1 text-[11px] font-medium leading-none text-white backdrop-blur-sm">
                {width} x {height}
                {size ? ` · ${size}` : ""}
            </span>
        </div>
    );
}

function BatchFrame({ batchCount, batchExpanded, batchOpening, batchRecovering, onToggleBatch, children }: { batchCount: number; batchExpanded: boolean; batchOpening: boolean; batchRecovering: boolean; onToggleBatch?: () => void; children: ReactNode }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const isBatchRoot = batchCount > 1;
    return (
        <div
            className="group/batch relative h-full w-full overflow-visible"
            onDoubleClick={
                isBatchRoot
                    ? (event) => {
                          event.stopPropagation();
                          onToggleBatch?.();
                      }
                    : undefined
            }
        >
            {isBatchRoot ? (
                <div className="pointer-events-none absolute inset-0 overflow-visible">
                    {Array.from({ length: Math.min(batchCount - 1, 5) }).map((_, index) => (
                        <div
                            key={index}
                            className="absolute rounded-[inherit] border shadow-[0_14px_34px_rgba(68,64,60,.16)] transition-all duration-300 group-hover/batch:translate-x-2"
                            style={{
                                inset: 0,
                                background: `linear-gradient(135deg, ${theme.node.panel}, ${theme.node.fill})`,
                                borderColor: theme.node.stroke,
                                opacity: batchExpanded && !batchOpening ? 0.34 : 1,
                                transform:
                                    batchOpening || batchRecovering ? `translate(${54 + index * 22}px, ${20 + index * 12}px) rotate(${8 + index * 5}deg) scale(.98)` : `translate(${34 + index * 18}px, ${14 + index * 10}px) rotate(${6 + index * 4}deg)`,
                                zIndex: -index - 1,
                            }}
                        />
                    ))}
                </div>
            ) : null}
            {children}
        </div>
    );
}
function ResizeHandle({ corner, onMouseDown }: { corner: ResizeCorner; onMouseDown: (event: React.MouseEvent, corner: ResizeCorner) => void }) {
    const positionClass = {
        "top-left": "-left-[14px] -top-[14px] cursor-nwse-resize",
        "top-right": "-right-[14px] -top-[14px] cursor-nesw-resize",
        "bottom-left": "-bottom-[14px] -left-[14px] cursor-nesw-resize",
        "bottom-right": "-bottom-[14px] -right-[14px] cursor-nwse-resize",
    }[corner];

    return <div className={`absolute z-50 size-7 ${positionClass}`} onMouseDown={(event) => onMouseDown(event, corner)} />;
}

function ConnectionHandleDot({ side, visible, onMouseDown }: { side: "left" | "right"; visible: boolean; onMouseDown: (event: React.MouseEvent) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];

    return (
        <div
            className={`absolute top-1/2 z-30 flex size-12 -translate-y-1/2 cursor-crosshair items-center justify-center transition-opacity duration-150 ${
                side === "left" ? "-left-6" : "-right-6"
            } ${visible ? "pointer-events-auto opacity-100" : "pointer-events-none opacity-0"}`}
            onMouseDown={onMouseDown}
        >
            <div className="size-3 rounded-full border-2 transition-all hover:scale-125" style={{ background: theme.node.panel, borderColor: theme.node.muted }} />
        </div>
    );
}

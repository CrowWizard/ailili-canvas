"use client";
import axios from "axios";
import { PublishShowcaseButton } from "../../showcase/components/PublishShowcaseButton";
import { ControlledImage, ControlledVideo } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { StaleSessionError } from "@/lib/auth-required";
import { stableStorageMediaUrl, storageMediaId } from "@/lib/storage-media";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { ChangeEvent as ReactChangeEvent, CSSProperties, DragEvent as ReactDragEvent, MouseEvent as ReactMouseEvent, PointerEvent as ReactPointerEvent, ReactNode, SetStateAction } from "react";
import dynamic from "next/dynamic";
import { useRouter } from "next/navigation";
import { ChevronLeft, ChevronRight, Download, Globe2, Home, ImageIcon, Images, Layers3, List, Maximize, Menu, Music2, Pause, Play, Plus, Redo2, Settings2, Trash2, Undo2, Upload, Video, Volume2, VolumeX, X } from "lucide-react";
import { saveAs } from "file-saver";

import { deleteCanvasTasks } from "@/services/api/canvas-tasks";
import { saveImageGenerationLogs, saveVideoGenerationLogs } from "@/services/api/generation-logs";
import { CanvasGenerationStoppedError, canvasGenerationCurrent, stoppedCanvasGenerationLog } from "../utils/canvas-generation-stop";
import { PendingGenerationTaskError } from "@/services/api/generation-task";
import { createVideoPollState, videoPollFailed, videoPollSucceeded, type VideoPollState } from "@/services/api/video-polling";
import { createCanvasImageTask, isImageTaskNotFound, pollCanvasImageTaskStatus, requestImageQuestion, requestStructuredText, type CanvasImageTask } from "@/services/api/image";
import { createCanvasAudioTask, downloadAudioSubtitle, pollCanvasAudioTaskStatus, type CanvasAudioTask } from "@/services/api/audio";
import { getCanvasGraphAudio, getCanvasGraphImage, getCanvasGraphVideo, stopCanvasGraphAudio } from "@/services/api/canvas-graph-audio";
import { refreshUserCredits } from "@/services/refresh-user-credits";
import { subscribeBusinessChanges } from "@/services/business-events";
import { CanvasGraphAudioSubmissions } from "../utils/canvas-graph-audio-submissions";
import { concatCanvasVideos, createCanvasGraphVideoTask, createVideoGenerationTask, formatVideoTaskError, pollVideoGenerationTaskStatus, recoverCanvasVideoTask, recoverVideoMedia, VIDEO_POLL_INTERVAL_MS, type VideoResponse, type VideoReferenceInput } from "@/services/api/video";
import { completeLocalImageOperation, createImageOperation, deleteImageOperation, getImageOperation, listImageOperationModels, listImageOperations, retryImageOperation, type ImageOperationResult } from "@/services/api/image-operations";
import { detachImageOperation, projectImageOperations, type ImageOperation, type ImageOperationInput, type ImageOperationModel, type ImageOperationParameters } from "../image-operation";
import {
    GROK_VIDEO_MAX_SECONDS,
    GROK_VIDEO_PROMPT_SPLIT_FAILED,
    GROK_VIDEO_SPLIT_MAX,
    buildGrokVideoShotJsonSchema,
    buildGrokVideoShotSplitPrompt,
    grokVideoMinimumShotCount,
    grokVideoPromptOverLimit,
    isGrokVideoModel,
    normalizeGrokVideoSplitCount,
    parseGrokVideoShotResponse,
} from "@/lib/grok-video";
import { channelProtocolForConfig, defaultConfig, type AiConfig, useConfigStore, useEffectiveConfig, videoCapabilityForModel } from "@/stores/use-config-store";
import { normalizeVideoCapabilityConfig } from "@/lib/video-capability";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { collectImageStorageKeys, deleteStoredImages, resolveImageSource, resolveImageUrl, uploadImage, uploadRemoteImageToServer, type UploadedImage } from "@/services/image-storage";
import { downloadRemoteMedia, resolveMediaSource, resolveMediaUrl, uploadMediaFile, uploadRemoteMediaToServer, type UploadedFile } from "@/services/file-storage";
import { nanoid } from "nanoid";
import { getDataUrlByteSize, readImageMeta } from "@/lib/image-utils";
import { normalizeSubmittedText } from "@/lib/submitted-text";
import { canvasThemes, type CanvasBackgroundMode } from "@/lib/canvas-theme";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { cropDataUrl, splitDataUrl, upscaleDataUrl } from "../utils/canvas-image-data";
import { fitNodeSize, nodeSizeFromRatio } from "../utils/canvas-node-size";
import { groupCanvasImageResults } from "../utils/canvas-image-results";
import { canPollCanvasImageTask, matchesCanvasImageTask, canvasImageTaskPollFailure, expireCanvasImageTaskConfirmation, awaitCanvasImagePreparation } from "../utils/canvas-image-task-state";
import { captureVideoFrame, type VideoFramePosition } from "../utils/canvas-video-frame";
import { extractAudioWavFromMedia, trimAudioWav } from "../utils/canvas-audio";
import { resolveCanvasVideoAudioSource } from "../utils/canvas-video-source";
import { PANORAMA_IMAGE_SIZE, PANORAMA_NODE_SIZE, buildPanoramaPrompt, isCanvasImageNodeType, isPanoramaNodeType } from "../utils/canvas-panorama";
import { applyCameraPrompt } from "../utils/canvas-camera";
import { prepareKinemaImageGeneration, restoreKinemaImageReferences } from "../utils/canvas-kinema-generation";
import { imagePromptSemanticText } from "../utils/canvas-kinema-prompt";
import { GROUP_PADDING, findContainingGroupId, findGroupDropTarget, getNodeBounds, layoutVideoSequenceNodes, snapNodesIntoGroup } from "../utils/canvas-group";
import { canConnectCanvasNodes, isCanvasVideoNode, validateCanvasConnection } from "../utils/canvas-edge-rules";
import { migrateLegacyVideoSequences } from "../utils/canvas-video-sequence";
import { canvasVideoNumberMap, orderedComposeSourceIds, setCanvasVideoNumber } from "../utils/canvas-video-order";
import { App, Button, Dropdown, Modal } from "antd";
import { isCogVideoX3Model, modelKey, supportsVideoAudioGeneration, supportsVideoFrameReferences } from "@/lib/video-model-capabilities";
import { isMimoVoiceCloneModel } from "@/lib/mimo-tts";
import { isGlmTtsModel } from "@/lib/audio-generation";
import { isGrokTtsConfig } from "@/lib/grok-tts";
import { isGeminiConfig, isGeminiTtsModel } from "@/lib/gemini";
import { buildSeedAudioNativeRequest, isSeedAudioModel, resolveSeedAudioConfig } from "@/lib/seed-audio";
import { NODE_DEFAULT_SIZE, getNodeSpec } from "../constants";
import { ActiveConnectionPath, ConnectionPath } from "../components/canvas-connections";
import { CanvasConfigComposer } from "../components/canvas-config-composer";
import { CanvasConfigNodePanel } from "../components/canvas-config-node-panel";
import { CanvasDirector } from "../components/canvas-director";
import { CanvasDirectorNodePanel } from "../components/canvas-director-node-panel";
import { CanvasAssistantPanel } from "../components/canvas-assistant-panel";
import { CanvasNodeContextMenu } from "../components/canvas-context-menu";
import type { ImageCamera, ImageElementEdit, ImageLighting } from "../image-operation";
import { CanvasNodeCropDialog, type CanvasImageCropRect } from "../components/canvas-node-crop-dialog";
import type { CanvasImageSplitParams, CanvasImageSplitOptions } from "../components/canvas-node-split-dialog";
import { CanvasNodeUpscaleDialog, type CanvasImageUpscaleParams } from "../components/canvas-node-upscale-dialog";
import { buildNodeChatMessages, buildNodeGenerationContext, buildNodeGenerationInputs, hydrateNodeGenerationContext, selectSeedAudioReferences, type NodeGenerationContext, type NodeGenerationInput } from "../components/canvas-node-generation";
import { CanvasNodeHoverToolbar, CanvasNodeInfoModal } from "../components/canvas-node-hover-toolbar";
import { CanvasNodeContentHistory } from "../components/canvas-node-content-history";
import { CanvasAudioTrimModal } from "../components/canvas-audio-trim-modal";
import { InfiniteCanvas } from "../components/infinite-canvas";
import { Minimap } from "../components/canvas-mini-map";
import { CanvasNode } from "../components/canvas-node";
import { CanvasNodePromptPanel, type CanvasNodeGenerationMode, type CanvasVideoFrameOption } from "../components/canvas-node-prompt-panel";
import type { CanvasVideoResourceOption } from "../components/canvas-video-settings-popover";
import { CanvasToolbar } from "../components/canvas-toolbar";
import { AssetPickerModal, type AssetPickerTab } from "../components/asset-picker-modal";
import { CanvasZoomControls } from "../components/canvas-zoom-controls";
import { CANVAS_ASSET_DRAG_TYPE, CanvasSidePanel } from "../components/canvas-side-panel";
import { DEFAULT_CANVAS_AGENT_PANEL, DEFAULT_CANVAS_SIDE_PANEL, useCanvasStore, type CanvasProject, type CanvasProjectPatch, type CanvasRestoreMediaPayload } from "../stores/use-canvas-store";
import { assistantReferenceContentFromNode, buildNodeMentionReferences, isCanvasReferenceNode } from "../utils/canvas-resource-references";
import { applyCanvasWorkspace, canvasContentChanged, canvasWorkspacePatch, NODE_LAYOUT_METADATA_KEYS, NODE_RUNTIME_METADATA_KEYS, type CanvasWorkspacePatch } from "../utils/canvas-project-state";
import { canvasGraphChange, canvasGraphHistoryNodes, canvasGraphImageDraft, copyGraphNode, mergeCanvasGraphDisplayNodes } from "../utils/canvas-graph-state";
import { readCanvasDeviceView, saveCanvasDeviceView } from "../utils/canvas-device-view";
import {
    CanvasNodeType,
    type CanvasAgentConfig,
    type CanvasAssistantImage,
    type CanvasAssistantReference,
    type CanvasAssistantSession,
    type CanvasConnection,
    type CanvasDirectorCapture,
    type CanvasDirectorPanorama,
    type CanvasDirectorVideo,
    type CanvasImageGenerationType,
    type CanvasNodeData,
    type CanvasNodeMetadata,
    type CanvasPendingAgentRequest,
    type ConnectionHandle,
    type ContextMenuState,
    type InsertAssetPayload,
    type Position,
    type SelectionBox,
    type ViewportTransform,
} from "../types";
import type { ReferenceImage } from "@/types/image";
import type { ReferenceAudio } from "@/types/media";

const CanvasPanoramaViewer = dynamic(() => import("../components/canvas-panorama-viewer"), { ssr: false, loading: () => null });
const CanvasNodeAngleDialog = dynamic(() => import("../components/canvas-node-angle-dialog").then((module) => module.CanvasNodeAngleDialog), { ssr: false });
const CanvasNodeMaskEditDialog = dynamic(() => import("../components/canvas-node-mask-edit-dialog").then((module) => module.CanvasNodeMaskEditDialog), { ssr: false });
const CanvasNodeSplitDialog = dynamic(() => import("../components/canvas-node-split-dialog").then((module) => module.CanvasNodeSplitDialog), { ssr: false });
const CanvasNodeLightingDialog = dynamic(() => import("../components/canvas-node-lighting-dialog").then((module) => module.CanvasNodeLightingDialog), { ssr: false });
const CanvasNodeImageEnhanceDialog = dynamic(() => import("../components/canvas-node-image-enhance-dialog").then((module) => module.CanvasNodeImageEnhanceDialog), { ssr: false });
const CanvasNodeNineGridDialog = dynamic(() => import("../components/canvas-node-nine-grid-dialog").then((module) => module.CanvasNodeNineGridDialog), { ssr: false });

type CanvasClipboard = {
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
};

type PendingConnectionCreate = {
    connection: ConnectionHandle;
    position: Position;
};

type ConnectionDropTarget = {
    nodeId: string | null;
    isNearNode: boolean;
};

type PendingPanoramaImport = {
    image: UploadedImage;
    title: string;
    position: Position;
};

type CanvasHistoryEntry = Pick<CanvasClipboard, "nodes" | "connections"> & {
    backgroundMode: CanvasBackgroundMode;
    showImageInfo: boolean;
    agentConfig: CanvasAgentConfig | null;
};

function historyNodes(nodes: CanvasNodeData[]) {
    return nodes.map((node) => {
        if (!node.metadata) return node;
        const metadata = { ...node.metadata };
        for (const key of NODE_RUNTIME_METADATA_KEYS) delete metadata[key];
        return { ...node, metadata };
    });
}

const VIDEO_NODE_MAX_WIDTH = 420;
const VIDEO_NODE_MAX_HEIGHT = 420;
const CONNECTION_HANDLE_HIT_RADIUS = 40;
const CONNECTION_NODE_HIT_PADDING = 32;
const NODE_STATUS_LOADING = "loading" as const;
const NODE_STATUS_SUCCESS = "success" as const;
const NODE_STATUS_ERROR = "error" as const;

function overlayGeneratingMetadata(current: CanvasNodeMetadata | undefined, next: CanvasNodeMetadata | undefined): CanvasNodeMetadata {
    return {
        ...current,
        ...next,
        generationStoppedAt: undefined,
        content: undefined,
        storageKey: "",
        bytes: undefined,
        mimeType: undefined,
        naturalWidth: undefined,
        naturalHeight: undefined,
        durationMs: undefined,
        generationDurationMs: undefined,
        errorDetails: undefined,
        videoTaskVideoId: undefined,
        imageTaskResultId: undefined,
        imageTaskPhase: next?.imageTaskPhase,
        imageTaskConfirmationStartedAt: next?.imageTaskConfirmationStartedAt,
        audioTaskResultId: undefined,
    };
}

function restoreOriginMediaUrl(storageKey?: string, fallback?: string) {
    if (storageKey?.startsWith("server:") && !storageKey.startsWith("server:webdav:")) return `/api/files/${encodeURIComponent(storageKey.slice("server:".length))}/content`;
    return fallback || "";
}

function restoreOriginReferenceNode(
    reference: NonNullable<CanvasRestoreMediaPayload["references"]>[number],
    position: Position,
    imageSpec: { width: number; height: number; title: string },
    audioSpec: { width: number; height: number; title: string },
    videoSpec: { width: number; height: number; title: string },
): CanvasNodeData | null {
    if (reference.kind === "text") {
        const content = reference.content?.trim();
        if (!content) return null;
        const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Text];
        return { id: nanoid(), type: CanvasNodeType.Text, title: reference.title || "参考文字", position, width: spec.width, height: spec.height, metadata: { content, prompt: content, status: NODE_STATUS_SUCCESS, fontSize: 14 } };
    }
    const storageKey = reference.storageKey || "";
    const url = restoreOriginMediaUrl(storageKey, reference.url);
    if (!url && !storageKey.startsWith("server:")) return null;
    if (reference.kind === "video") {
        return {
            id: nanoid(),
            type: CanvasNodeType.Video,
            title: reference.title || videoSpec.title,
            position,
            width: videoSpec.width,
            height: videoSpec.height,
            metadata: { content: url, storageKey, status: NODE_STATUS_SUCCESS, mimeType: reference.mimeType || "video/mp4" },
        };
    }
    if (reference.kind === "audio") {
        return {
            id: nanoid(),
            type: CanvasNodeType.Audio,
            title: reference.title || audioSpec.title,
            position,
            width: audioSpec.width,
            height: audioSpec.height,
            metadata: { content: url, storageKey, status: NODE_STATUS_SUCCESS, mimeType: reference.mimeType || "audio/mpeg" },
        };
    }
    return {
        id: nanoid(),
        type: CanvasNodeType.Image,
        title: reference.title || imageSpec.title,
        position,
        width: imageSpec.width,
        height: imageSpec.height,
        metadata: { content: url, storageKey, status: NODE_STATUS_SUCCESS, mimeType: reference.mimeType || "image/png" },
    };
}

function restoreOriginSettings(settings?: Record<string, unknown>): Partial<CanvasNodeMetadata> {
    if (!settings) return {};
    const next: Partial<CanvasNodeMetadata> = {};
    const keys: (keyof CanvasNodeMetadata)[] = [
        "prompt",
        "model",
        "channelId",
        "size",
        "quality",
        "count",
        "seconds",
        "vquality",
        "mode",
        "negativePrompt",
        "generateAudio",
        "characterOrientation",
        "watermark",
        "multiShot",
        "shotType",
        "cameraControl",
        "naturalWidth",
        "naturalHeight",
        "durationMs",
        "bytes",
        "mimeType",
        "audioVoice",
        "audioFormat",
        "audioSpeed",
        "audioInstructions",
        "seedAudio", "seedAudioReferenceNodeIds", "seedAudioReferenceDrafts", "originalDurationMs", "subtitleStorageKey", "subtitleUrl", "downloadStorageKey", "downloadUrl", "downloadMimeType",
        "generationMode",
        "generationType",
        "panoramaSourcePrompt",
        "panoramaFinalPrompt",
        "imagePromptKind", "imagePromptDraft", "imagePromptDraftPrompt", "imagePromptCompiled", "imagePromptVersion", "imagePromptTemplateIds",
        "sceneAssetId", "sceneBaseNodeId", "sceneTopviewNodeId",
        "imagePromptGeneration",
    ];
    keys.forEach((key) => {
        const value = settings[key];
        if (value !== undefined && value !== null && value !== "") (next as Record<string, unknown>)[key] = value;
    });
    return next;
}
const AGENT_PRIMARY_SCRIPT_NODE_SIZE = { width: 550, height: 600 };
const VIDEO_PREVIEW_CONTROL_CLASS = "flex size-9 items-center justify-center rounded-lg text-white transition-colors hover:bg-white/10";
const IMAGE_PROMPT_REVERSE_PRESET = `请根据参考图片反推一段适合用于 AI 生图的提示词。

要求：
1. 只输出提示词正文，不要解释。
2. 覆盖主体、构图、风格、光线、色彩、材质、镜头和氛围。
3. 尽量写成可直接用于生图模型的完整提示词。`;

function formatPreviewTime(value: number) {
    if (!Number.isFinite(value)) return "0:00";
    const seconds = Math.floor(value);
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const rest = String(seconds % 60).padStart(2, "0");
    return hours ? `${hours}:${String(minutes).padStart(2, "0")}:${rest}` : `${minutes}:${rest}`;
}

function createCanvasNode(type: CanvasNodeType, position: Position, metadata?: CanvasNodeMetadata, nodeId?: string): CanvasNodeData {
    const spec = getNodeSpec(type);
    const id = nodeId || `${type}-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;

    return {
        id,
        type,
        title: spec.title,
        position: {
            x: position.x - spec.width / 2,
            y: position.y - spec.height / 2,
        },
        width: spec.width,
        height: spec.height,
        metadata: { ...spec.metadata, ...metadata },
    };
}

export default function CanvasClientPage({ projectId }: { projectId: string }) {
    const [mounted, setMounted] = useState(false);
    const accountId = useUserStore((state) => state.user?.id);

    useEffect(() => {
        setMounted(true);
    }, []);

    if (!mounted) return <CanvasRefreshShell />;

    return <InfiniteCanvasPage key={`${accountId || "signed-out"}:${projectId}`} projectId={projectId} />;
}

function CanvasRefreshShell() {
    return (
        <main className="relative h-full min-h-0 overflow-hidden bg-background text-foreground">
            <div
                className="absolute inset-0 opacity-60"
                style={{
                    backgroundImage: "radial-gradient(circle, var(--border) 1px, transparent 1px)",
                    backgroundSize: "28px 28px",
                }}
            />

            <div className="absolute bottom-5 left-1/2 z-50 flex h-14 -translate-x-1/2 items-center gap-1 rounded-xl border px-2 shadow-lg backdrop-blur" style={{ background: "var(--background)", borderColor: "var(--border)" }} aria-hidden="true">
                {Array.from({ length: 7 }).map((_, index) => (
                    <div key={index} className="size-8 rounded-md bg-current opacity-10" />
                ))}
            </div>

            <div className="absolute bottom-24 left-6 z-50 h-40 w-[240px] rounded-lg border shadow-2xl backdrop-blur-sm" style={{ background: "var(--background)", borderColor: "var(--border)" }} aria-hidden="true">
                <div className="absolute left-7 top-7 h-5 w-12 rounded-sm bg-current opacity-10" />
                <div className="absolute left-28 top-16 h-6 w-16 rounded-sm bg-current opacity-10" />
                <div className="absolute bottom-7 left-16 h-8 w-20 rounded-sm bg-current opacity-10" />
                <div className="absolute inset-5 rounded border border-current opacity-15" />
            </div>

            <div className="absolute bottom-5 left-5 z-50 flex h-14 w-[260px] items-center gap-2 rounded-xl border px-2 shadow-lg backdrop-blur" style={{ background: "var(--background)", borderColor: "var(--border)" }} aria-hidden="true">
                <div className="size-8 rounded-md bg-current opacity-10" />
                <div className="size-8 rounded-md bg-current opacity-10" />
                <div className="h-1 flex-1 rounded-full bg-current opacity-10" />
                <div className="h-4 w-10 rounded bg-current opacity-10" />
                <div className="size-8 rounded-md bg-current opacity-10" />
            </div>
        </main>
    );
}

function ConnectionCreateMenu({ pending, onCreate, onClose }: { pending: PendingConnectionCreate; onCreate: (type: CanvasNodeType) => void; onClose: () => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    return (
        <div
            className="absolute z-[120] w-52 rounded-lg border p-1.5 shadow-[var(--canvas-shadow)]"
            data-connection-create-menu
            style={{ left: pending.position.x, top: pending.position.y, background: theme.node.panel, borderColor: theme.node.stroke, color: theme.node.text, transform: "scale(var(--canvas-inverse-scale, 1))", transformOrigin: "top left" }}
            onMouseDown={(event) => event.stopPropagation()}
            onPointerDown={(event) => event.stopPropagation()}
        >
            <div className="mb-2 flex items-center justify-between px-1">
                <span className="text-sm font-medium" style={{ color: theme.node.muted }}>
                    引用该节点生成
                </span>
                <button type="button" className="grid size-7 place-items-center rounded-md text-base transition-colors hover:bg-[var(--canvas-hover)]" onClick={onClose} aria-label="关闭">
                    ×
                </button>
            </div>
            <div className="grid gap-1">
                <ConnectionCreateOption theme={theme} icon={<List className="size-5" />} title="文本生成" description="脚本、广告词、品牌文案" onClick={() => onCreate(CanvasNodeType.Text)} />
                <ConnectionCreateOption theme={theme} icon={<ImageIcon className="size-5" />} title="图片生成" onClick={() => onCreate(CanvasNodeType.Image)} />
                <ConnectionCreateOption theme={theme} icon={<Video className="size-5" />} title="视频生成" onClick={() => onCreate(CanvasNodeType.Video)} />
                <ConnectionCreateOption theme={theme} icon={<Layers3 className="size-5" />} title="视频合成" description="连接视频后按顺序合成" onClick={() => onCreate(CanvasNodeType.VideoCompose)} />
                <ConnectionCreateOption theme={theme} icon={<Music2 className="size-5" />} title="音频参考" onClick={() => onCreate(CanvasNodeType.Audio)} />
                <ConnectionCreateOption theme={theme} icon={<Globe2 className="size-5" />} title="全景图" description="文生全景、图生全景" onClick={() => onCreate(CanvasNodeType.Panorama)} />
                <ConnectionCreateOption theme={theme} icon={<Layers3 className="size-5" />} title="3D 导演台" description="3D场景、角色、机位" onClick={() => onCreate(CanvasNodeType.Director)} />
                <ConnectionCreateOption theme={theme} icon={<Settings2 className="size-5" />} title="配置节点" description="模型、尺寸、数量和输入顺序" onClick={() => onCreate(CanvasNodeType.Config)} />
            </div>
        </div>
    );
}

function ConnectionCreateOption({ theme, icon, title, description, onClick }: { theme: (typeof canvasThemes)[keyof typeof canvasThemes]; icon: ReactNode; title: string; description?: string; onClick?: () => void }) {
    return (
        <button
            type="button"
            className="flex h-8 w-full cursor-pointer items-center gap-2 rounded-md px-2 text-left text-xs transition-colors hover:bg-[var(--canvas-hover)]"
            title={description}
            style={{ color: theme.node.text }}
            onClick={onClick}
        >
            <span className="grid size-4 shrink-0 place-items-center [&>svg]:size-4" style={{ color: theme.node.muted }}>
                {icon}
            </span>
            <span className="min-w-0 flex-1 truncate">{title}</span>
        </button>
    );
}

function NodeCreateMenu({
    position,
    onCreate,
    onCreateImageGroup,
    onUpload,
    onOpenAssetLibrary,
    onClose,
}: {
    position: Position;
    onCreate: (type: CanvasNodeType) => void;
    onCreateImageGroup: () => void;
    onUpload: () => void;
    onOpenAssetLibrary: () => void;
    onClose: () => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const menuRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        const handlePointerDown = (event: PointerEvent) => {
            if (menuRef.current && !menuRef.current.contains(event.target as Node)) onClose();
        };
        document.addEventListener("pointerdown", handlePointerDown, true);
        return () => document.removeEventListener("pointerdown", handlePointerDown, true);
    }, [onClose]);

    return (
        <div
            ref={menuRef}
            className="canvas-node-context-menu absolute z-[121] w-52 rounded-lg border p-1.5 shadow-[var(--canvas-shadow)]"
            data-canvas-no-zoom
            style={{ left: position.x, top: position.y, background: theme.node.panel, borderColor: theme.node.stroke, color: theme.node.text, transform: "scale(var(--canvas-inverse-scale, 1))", transformOrigin: "top left" }}
            onPointerDown={(event) => event.stopPropagation()}
        >
            <div className="grid gap-1">
                <ConnectionCreateOption theme={theme} icon={<List className="size-4" />} title="文本生成" onClick={() => onCreate(CanvasNodeType.Text)} />
                <ConnectionCreateOption theme={theme} icon={<ImageIcon className="size-4" />} title="图片生成" onClick={() => onCreate(CanvasNodeType.Image)} />
                <ConnectionCreateOption theme={theme} icon={<Images className="size-4" />} title="图片组" onClick={onCreateImageGroup} />
                <ConnectionCreateOption theme={theme} icon={<Video className="size-4" />} title="视频生成" onClick={() => onCreate(CanvasNodeType.Video)} />
                <ConnectionCreateOption theme={theme} icon={<Layers3 className="size-4" />} title="视频合成" onClick={() => onCreate(CanvasNodeType.VideoCompose)} />
                <ConnectionCreateOption theme={theme} icon={<Music2 className="size-4" />} title="音频参考" onClick={() => onCreate(CanvasNodeType.Audio)} />
                <ConnectionCreateOption theme={theme} icon={<Globe2 className="size-4" />} title="全景图" onClick={() => onCreate(CanvasNodeType.Panorama)} />
                <ConnectionCreateOption theme={theme} icon={<Layers3 className="size-4" />} title="3D 导演台" onClick={() => onCreate(CanvasNodeType.Director)} />
                <ConnectionCreateOption theme={theme} icon={<Settings2 className="size-4" />} title="配置节点" onClick={() => onCreate(CanvasNodeType.Config)} />
                <div className="my-1.5 h-px" style={{ background: theme.node.stroke }} />
                <ConnectionCreateOption theme={theme} icon={<Upload className="size-4" />} title="上传" onClick={onUpload} />
                <ConnectionCreateOption theme={theme} icon={<Images className="size-4" />} title="从素材库选择" onClick={onOpenAssetLibrary} />
            </div>
        </div>
    );
}

function InfiniteCanvasPage({ projectId }: { projectId: string }) {
    const { message, modal } = App.useApp();
    const router = useRouter();
    const containerRef = useRef<HTMLDivElement>(null);
    const imageInputRef = useRef<HTMLInputElement>(null);
    const assetInsertPositionRef = useRef<Position | null>(null);
    const draggedAssetPayloadRef = useRef<InsertAssetPayload | null>(null);
    const uploadTargetRef = useRef<{ nodeId?: string; position?: Position } | null>(null);
    const clipboardRef = useRef<CanvasClipboard | null>(null);
    const historyRef = useRef<{ past: CanvasHistoryEntry[]; future: CanvasHistoryEntry[] }>({ past: [], future: [] });
    const lastHistoryRef = useRef<CanvasHistoryEntry | null>(null);
    const historyCommitTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const deviceViewSaveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const focusAnimationRef = useRef<number | null>(null);
    const applyingHistoryRef = useRef(false);
    const historyPausedRef = useRef(false);
    const didInitialCenterRef = useRef(false);
    const rafRef = useRef<number | null>(null);
    const uploadingMediaNodeIdsRef = useRef(new Set<string>());
    const uploadingImageNodeIdsRef = useRef(new Set<string>());
    const nodeDraggingRef = useRef(false);
    const resizingNodeRef = useRef<string | null>(null);
    const titleRevisionRef = useRef(0);
    const titleSavingRef = useRef(false);
    const dragRef = useRef<{
        isDraggingNode: boolean;
        hasMoved: boolean;
        startX: number;
        startY: number;
        initialSelectedNodes: { id: string; x: number; y: number }[];
        clickedGroupId: string | null;
    }>({
        isDraggingNode: false,
        hasMoved: false,
        clickedGroupId: null,
        startX: 0,
        startY: 0,
        initialSelectedNodes: [],
    });

    const config = useConfigStore((state) => state.config);
    const effectiveConfig = useEffectiveConfig();
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const userToken = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const addAsset = useAssetStore((state) => state.addAsset);
    const cleanupAssetImages = useAssetStore((state) => state.cleanupImages);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const createProject = useCanvasStore((state) => state.createProject);
    const openProject = useCanvasStore((state) => state.openProject);
    const updateProject = useCanvasStore((state) => state.updateProject);
    const updateWorkspace = useCanvasStore((state) => state.updateWorkspace);
    const workspaceError = useCanvasStore((state) => state.workspaceErrors[projectId]);
    const workspaceDraft = useCanvasStore((state) => state.workspaceDrafts[projectId]);
    const retryWorkspaceSync = useCanvasStore((state) => state.retryWorkspaceSync);
    const renameProject = useCanvasStore((state) => state.renameProject);
    const deleteProjects = useCanvasStore((state) => state.deleteProjects);
    const currentProject = useCanvasStore((state) => state.projects.find((project) => project.id === projectId) || state.unsavedProjects[projectId]);
    const graphVersion = currentProject?.graphVersion;
    const [graphReadError, setGraphReadError] = useState("");
    const conflict = useCanvasStore((state) => state.conflicts[projectId]);
    const hasFailedDraft = useCanvasStore((state) => Boolean(state.failedDrafts[projectId]));
    const hasRemoteUpdate = useCanvasStore((state) => Object.hasOwn(state.remoteUpdates, projectId));
    const remoteSnapshotVersion = useCanvasStore((state) => state.remoteSnapshotVersions[projectId] || 0);
    const colorTheme = useThemeStore((state) => state.theme);
    const theme = canvasThemes[colorTheme];
    const [nodes, setLocalNodes] = useState<CanvasNodeData[]>([]);
    const [connections, setLocalConnections] = useState<CanvasConnection[]>([]);
    const [chatSessions, setChatSessions] = useState<CanvasAssistantSession[]>([]);
    const [activeChatId, setActiveChatId] = useState<string | null>(null);
    const [agentConfig, setLocalAgentConfig] = useState<CanvasAgentConfig | null>(null);
    const [initialAgentRequest, setInitialAgentRequest] = useState<{ prompt: CanvasPendingAgentRequest["prompt"]; references: CanvasAssistantReference[]; skillIds?: string[] } | null>(null);
    const [viewport, setViewport] = useState<ViewportTransform>({ x: 0, y: 0, k: 1 });
    const [canvasTool, setCanvasTool] = useState<"select" | "pan">("select");
    const [size, setSize] = useState({ width: 1200, height: 720 });
    const [selectedNodeIds, setSelectedNodeIds] = useState<Set<string>>(new Set());
    const [agentReferenceNodeClick, setAgentReferenceNodeClick] = useState<{ nodeId: string | null; version: number }>({ nodeId: null, version: 0 });
    const [selectedConnectionId, setSelectedConnectionId] = useState<string | null>(null);
    const [hoveredNodeId, setHoveredNodeId] = useState<string | null>(null);
    const [connectingParams, setConnectingParams] = useState<ConnectionHandle | null>(null);
    const [connectionTargetNodeId, setConnectionTargetNodeId] = useState<string | null>(null);
    const [pendingConnectionCreate, setPendingConnectionCreate] = useState<PendingConnectionCreate | null>(null);
    const [mouseWorld, setMouseWorld] = useState<Position>({ x: 0, y: 0 });
    const [selectionBox, setSelectionBox] = useState<SelectionBox | null>(null);
    const [contextMenu, setContextMenu] = useState<ContextMenuState | null>(null);
    const [nodeCreatePosition, setNodeCreatePosition] = useState<Position | null>(null);
    const [runningNodeId, setRunningNodeId] = useState<string | null>(null);
    const [isMiniMapOpen, setIsMiniMapOpen] = useState(false);
    const [backgroundMode, setLocalBackgroundMode] = useState<CanvasBackgroundMode>("dots");
    const [showImageInfo, setLocalShowImageInfo] = useState(false);
    const [sidePanel, setSidePanel] = useState(() => DEFAULT_CANVAS_SIDE_PANEL);
    const [clearConfirmOpen, setClearConfirmOpen] = useState(false);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [assetPickerTab, setAssetPickerTab] = useState<AssetPickerTab>("my-assets");
    const [pendingPanoramaImport, setPendingPanoramaImport] = useState<PendingPanoramaImport | null>(null);
    const [projectLoaded, setProjectLoaded] = useState(false);
    const [toolbarNodeId, setToolbarNodeId] = useState<string | null>(null);
    const [nodeImageSettingsOpen, setNodeImageSettingsOpen] = useState(false);
    const [dialogNodeId, setDialogNodeId] = useState<string | null>(null);
    const [textSelectionNodeId, setTextSelectionNodeId] = useState<string | null>(null);
    const [openDirectorNodeId, setOpenDirectorNodeId] = useState<string | null>(null);
    const [editingNodeId, setEditingNodeId] = useState<string | null>(null);
    const [editRequestNonce, setEditRequestNonce] = useState(0);
    const [titleEditRequestNonce, setTitleEditRequestNonce] = useState(0);
    const [editingTitleNodeId, setEditingTitleNodeId] = useState<string | null>(null);
    const [infoNodeId, setInfoNodeId] = useState<string | null>(null);
    const [cropNodeId, setCropNodeId] = useState<string | null>(null);
    const [maskEditNodeId, setMaskEditNodeId] = useState<string | null>(null);
    const [splitNodeId, setSplitNodeId] = useState<string | null>(null);
    const [upscaleNodeId, setUpscaleNodeId] = useState<string | null>(null);
    const [enhanceNodeId, setEnhanceNodeId] = useState<string | null>(null);
    const [angleNodeId, setAngleNodeId] = useState<string | null>(null);
    const [lightingNodeId, setLightingNodeId] = useState<string | null>(null);
    const [nineGridNodeId, setNineGridNodeId] = useState<string | null>(null);
    const [operationsNodeId, setOperationsNodeId] = useState<string | null>(null);
    const [imageOperationModels, setImageOperationModels] = useState<ImageOperationModel[]>([]);
    const [imageOperations, setImageOperations] = useState<ImageOperation[]>([]);
    const [imageOperationError, setImageOperationError] = useState("");
    const [previewNodeId, setPreviewNodeId] = useState<string | null>(null);
    const [trimAudioNodeId, setTrimAudioNodeId] = useState<string | null>(null);
    const [trimAudioSubmitting, setTrimAudioSubmitting] = useState(false);
    const [agentPanel, setAgentPanel] = useState(DEFAULT_CANVAS_AGENT_PANEL);
    const [assistantMounted, setAssistantMounted] = useState(false);
    const [titleEditing, setTitleEditing] = useState(false);
    const [titleDraft, setTitleDraft] = useState("");
    const [historyState, setHistoryState] = useState({ canUndo: false, canRedo: false });
    const [collapsingBatchIds, setCollapsingBatchIds] = useState<Set<string>>(new Set());
    const [openingBatchIds, setOpeningBatchIds] = useState<Set<string>>(new Set());
    const [isNodeDragging, setIsNodeDragging] = useState(false);
    const [dropTargetGroupId, setDropTargetGroupId] = useState<string | null>(null);
    const [referencePickerNodeId, setReferencePickerNodeId] = useState<string | null>(null);
    const [canvasNow, setCanvasNow] = useState(Date.now());
    const [resolvingDraft, setResolvingDraft] = useState(false);
    const resolvingDraftRef = useRef(false);
    const assistantDraftRef = useRef<CanvasProject["assistantDraft"]>(undefined);
    const editorPendingRef = useRef(0);
    const editorGuardStateRef = useRef({ titleEditing, titleDraft, chatSessions, activeChatId, sidePanel, agentPanel, projectLoaded, runningNodeId, editingNodeId, openDirectorNodeId, cropNodeId, maskEditNodeId, splitNodeId, upscaleNodeId, enhanceNodeId, angleNodeId, lightingNodeId, nineGridNodeId, operationsNodeId, trimAudioNodeId });
    editorGuardStateRef.current = { titleEditing, titleDraft, chatSessions, activeChatId, sidePanel, agentPanel, projectLoaded, runningNodeId, editingNodeId, openDirectorNodeId, cropNodeId, maskEditNodeId, splitNodeId, upscaleNodeId, enhanceNodeId, angleNodeId, lightingNodeId, nineGridNodeId, operationsNodeId, trimAudioNodeId };
    const resolvedAgentConfig = useMemo<CanvasAgentConfig>(
        () =>
            agentConfig || {
                imageQuality: effectiveConfig.quality,
                imageSize: "9:16",
                videoQuality: effectiveConfig.vquality,
                videoSize: "9:16",
                autoSubmitMedia: true,
                reasoningEnabled: false,
            },
        [agentConfig, effectiveConfig.quality, effectiveConfig.vquality],
    );
    const agentEffectiveConfig = useMemo(
        () => ({
            ...effectiveConfig,
            quality: resolvedAgentConfig.imageQuality,
            size: resolvedAgentConfig.imageSize,
            vquality: resolvedAgentConfig.videoQuality,
            videoSize: resolvedAgentConfig.videoSize,
            autoSubmitMedia: resolvedAgentConfig.autoSubmitMedia,
            count: "1",
            canvasImageCount: "1",
        }),
        [effectiveConfig, resolvedAgentConfig],
    );

    const nodesRef = useRef(nodes);
    const graphDisplayRef = useRef<CanvasProject | undefined>(undefined);
    const consumedAgentRequestProjectRef = useRef<string | null>(null);
    const connectionsRef = useRef(connections);
    const selectedNodeIdsRef = useRef(selectedNodeIds);
    const viewportRef = useRef(viewport);
    const connectingParamsRef = useRef(connectingParams);
    const connectionTargetNodeIdRef = useRef(connectionTargetNodeId);
    const selectionBoxRef = useRef(selectionBox);
    const pendingConnectionCreateRef = useRef(pendingConnectionCreate);
    const pollingVideoNodeIdsRef = useRef(new Set<string>());
    const videoPollStatesRef = useRef(new Map<string, VideoPollState>());
    const pollingImageNodeIdsRef = useRef(new Set<string>());
    const pollingComposeNodeIdsRef = useRef(new Set<string>());
    const pollingAudioNodeIdsRef = useRef(new Set<string>());
    const retryAttemptsRef = useRef(new Map<string, AbortController>());
    useEffect(() => () => {
        for (const controller of retryAttemptsRef.current.values()) controller.abort();
        retryAttemptsRef.current.clear();
    }, [projectId, userToken, userId]);
    const editorWriteRef = useRef<Promise<void>>(Promise.resolve());
    const editorEpochRef = useRef(0);
    const activeProjectIdRef = useRef(projectId);
    activeProjectIdRef.current = projectId;
    const [, setAudioSubmissionVersion] = useState(0);
    const graphAudioSubmissions = useMemo(() => new CanvasGraphAudioSubmissions({
        read: getCanvasGraphAudio,
        refresh: () => useCanvasStore.getState().refreshRemoteProjects(projectId),
        onChange: () => setAudioSubmissionVersion((version) => version + 1),
    }), [projectId, userToken, userId]);
    const graphImageSubmissions = useMemo(() => new CanvasGraphAudioSubmissions({
        read: getCanvasGraphImage,
        refresh: () => useCanvasStore.getState().refreshRemoteProjects(projectId),
        onChange: () => setAudioSubmissionVersion((version) => version + 1),
    }), [projectId, userToken, userId]);
    const graphVideoSubmissions = useMemo(() => new CanvasGraphAudioSubmissions({
        read: getCanvasGraphVideo,
        refresh: () => useCanvasStore.getState().refreshRemoteProjects(projectId),
        onChange: () => setAudioSubmissionVersion((version) => version + 1),
    }), [projectId, userToken, userId]);
    const submitGraphVideo = useCallback(async (sourceId: string, nodeId: string, requestId: string,
        config: AiConfig, prompt: string, references: VideoReferenceInput) => {
        const session = useUserStore.getState();
        const epoch = editorEpochRef.current;
        await editorWriteRef.current;
        const isCurrent = () => activeProjectIdRef.current === projectId && epoch === editorEpochRef.current &&
            session.sessionVersion === useUserStore.getState().sessionVersion &&
            nodesRef.current.some((node) => node.id === sourceId) && nodesRef.current.some((node) => node.id === nodeId);
        if (!isCurrent()) throw new StaleSessionError();
        await graphVideoSubmissions.submit({ projectId, sourceId, nodeId, requestId, isCurrent }, () =>
            createCanvasGraphVideoTask(config, prompt, references, { projectId, nodeId, requestId, isCurrent }), true);
    }, [graphVideoSubmissions, projectId]);
    const submitGraphImage = useCallback(async (sourceId: string, nodeId: string, requestId: string,
        config: AiConfig, prompt: string, references: ReferenceImage[]) => {
        const session = useUserStore.getState();
        const epoch = editorEpochRef.current;
        await editorWriteRef.current;
        const isCurrent = () => activeProjectIdRef.current === projectId && epoch === editorEpochRef.current &&
            session.sessionVersion === useUserStore.getState().sessionVersion &&
            nodesRef.current.some((node) => node.id === sourceId) &&
            nodesRef.current.some((node) => node.id === nodeId);
        if (!isCurrent()) throw new StaleSessionError();
        await graphImageSubmissions.submit({ projectId, sourceId, nodeId, requestId, isCurrent }, () =>
            createCanvasImageTask(config, prompt, references, {
                sourceId: projectId, nodeId, clientTaskId: requestId, graphVersion: 1, isCurrent,
            }), true);
    }, [graphImageSubmissions, projectId]);
    const editorBatchRef = useRef<{ patches: (CanvasProjectPatch | ((project: CanvasProject) => CanvasProjectPatch))[]; operation: Promise<void>; epoch: number; sessionVersion: number } | null>(null);
    const syncEditorWorkspace = useCallback((patch: CanvasWorkspacePatch) => {
        const operation = updateWorkspace(projectId, patch);
        void operation.catch(() => {});
        return operation;
    }, [projectId, updateWorkspace]);
    const visibleProject = useCallback((project: CanvasProject) => {
        const pending = useCanvasStore.getState().workspaceDrafts[projectId];
        const visible = pending ? applyCanvasWorkspace(project, pending) : project;
        if (!dragRef.current.isDraggingNode && !resizingNodeRef.current) return visible;
        const moving = new Set(dragRef.current.initialSelectedNodes.map((node) => node.id));
        if (resizingNodeRef.current) moving.add(resizingNodeRef.current);
        const previews = new Map(nodesRef.current.filter((node) => moving.has(node.id)).map((node) => [node.id, node]));
        return { ...visible, nodes: visible.nodes.map((node) => {
            const preview = previews.get(node.id);
            return preview ? { ...node, position: preview.position, width: preview.width, height: preview.height } : node;
        }) };
    }, [projectId]);
    const commitEditorPatch = useCallback((patch: CanvasProjectPatch | ((project: CanvasProject) => CanvasProjectPatch)) => {
        if (resolvingDraftRef.current) return Promise.reject(new Error("正在加载最新画布，请稍后再编辑"));
        const epoch = editorEpochRef.current;
        const sessionVersion = useUserStore.getState().sessionVersion;
        const pending = editorBatchRef.current;
        if (pending && pending.epoch === epoch && pending.sessionVersion === sessionVersion) {
            pending.patches.push(patch);
            return pending.operation;
        }
        const patches = [patch];
        editorPendingRef.current += 1;
        const operation = editorWriteRef.current.catch(() => {}).then(async () => {
            if (editorBatchRef.current?.operation === operation) editorBatchRef.current = null;
            if (epoch !== editorEpochRef.current) throw new Error("画布已加载新版本，请重新编辑");
            if (sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            await updateProject(projectId, (project) => {
                let candidate = project;
                let combined: CanvasProjectPatch = {};
                for (const value of patches) {
                    const next = typeof value === "function" ? value(candidate) : value;
                    combined = { ...combined, ...next };
                    candidate = { ...candidate, ...next };
                }
                return combined;
            });
            if (sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const saved = useCanvasStore.getState().openProject(projectId);
            if (!saved) throw new Error("画布不存在，请刷新后重试");
            const visible = visibleProject(saved);
            nodesRef.current = visible.nodes;
            connectionsRef.current = visible.connections;
            setLocalNodes(visible.nodes);
            setLocalConnections(visible.connections);
            setLocalAgentConfig(visible.agentConfig);
        });
        editorWriteRef.current = operation;
        editorBatchRef.current = { patches, operation, epoch, sessionVersion };
        void operation.catch((error) => {
            if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) return;
            const state = useCanvasStore.getState();
            const draft = state.conflicts[projectId]?.draft || state.failedDrafts[projectId];
            if (draft) {
                const visible = visibleProject(draft);
                nodesRef.current = visible.nodes;
                connectionsRef.current = visible.connections;
                setLocalNodes(visible.nodes);
                setLocalConnections(visible.connections);
                setLocalAgentConfig(visible.agentConfig);
            }
            if (!state.conflicts[projectId]) message.error(getErrorMessage(error, "保存画布失败，当前草稿已保留"));
        });
        void operation.then(() => { editorPendingRef.current -= 1; }, () => { editorPendingRef.current -= 1; });
        return operation;
    }, [message, projectId, updateProject, visibleProject]);
    const submitGraphAudio = useCallback(async (sourceId: string, config: AiConfig, prompt: string,
        context: NodeGenerationContext, targetId?: string) => {
        const source = nodesRef.current.find((node) => node.id === sourceId);
        if (!source) throw new Error("生成来源节点不存在");
        const session = useUserStore.getState();
        const epoch = editorEpochRef.current;
        const nodeId = targetId || (source.type === CanvasNodeType.Audio ? sourceId : nanoid());
        const requestId = `client_audio_task_${nodeId}_${nanoid()}`;
        const isCurrent = () => activeProjectIdRef.current === projectId && epoch === editorEpochRef.current &&
            session.sessionVersion === useUserStore.getState().sessionVersion;
        await graphAudioSubmissions.submit({ projectId, sourceId, nodeId, requestId, isCurrent }, async () => {
            const referenceAudio = selectMiMoVoiceCloneReference(config, source.metadata, context.referenceAudios);
            const seedAudioReferences = isSeedAudioModel(config.model)
                ? selectSeedAudioReferences(sourceId, nodesRef.current, connectionsRef.current, config.seedAudio) : undefined;
            if (seedAudioReferences) buildSeedAudioNativeRequest(config.model, prompt, config.audioInstructions,
                config.seedAudio, seedAudioReferences);
            if (!isCurrent()) throw new StaleSessionError();
            await commitEditorPatch((project) => {
                const origin = project.nodes.find((node) => node.id === sourceId);
                if (!origin || project.graphVersion !== 1) throw new Error("画布或来源节点已变更");
                const existing = project.nodes.find((node) => node.id === nodeId);
                const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
                const node: CanvasNodeData = { ...(existing || { id: nodeId, type: CanvasNodeType.Audio,
                    position: { x: origin.position.x + origin.width + 96, y: origin.position.y },
                    width: spec.width, height: spec.height }), title: prompt.slice(0, 32) || "生成音频",
                    metadata: { ...existing?.metadata, prompt, ...buildAudioGenerationMetadata(config, source.metadata) } };
                return { nodes: existing ? project.nodes.map((item) => item.id === nodeId ? node : item)
                    : [...project.nodes, node], connections: existing ? project.connections : [...project.connections,
                        { id: nanoid(), fromNodeId: sourceId, toNodeId: nodeId }] };
            });
            if (!isCurrent() || !nodesRef.current.some((node) => node.id === nodeId)) throw new StaleSessionError();
            return createCanvasAudioTask(config, prompt, { nodeId, sourceId: projectId,
                clientTaskId: requestId, seedAudioReferences, graphVersion: 1,
                isCurrent: () => isCurrent() && nodesRef.current.some((node) => node.id === sourceId) &&
                    nodesRef.current.some((node) => node.id === nodeId) }, referenceAudio);
        });
    }, [commitEditorPatch, graphAudioSubmissions, projectId]);
    const setNodes = useCallback((value: SetStateAction<CanvasNodeData[]>) => {
        const project = useCanvasStore.getState().openProject(projectId);
        if (!project) return Promise.reject(new Error("画布不存在，请刷新后重试"));
        const before = nodesRef.current;
        const next = typeof value === "function" ? value(before) : value;
        const candidate = { ...project, nodes: next };
        const delta = project.graphVersion === 1 ? canvasGraphChange(project, candidate) : null;
        const changed = delta ? Boolean(delta.nodes.length || delta.deleteNodeIds.length) :
            canvasContentChanged(typeof value === "function" ? { ...project, nodes: before } : project, candidate);
        if (changed) return commitEditorPatch((current) => {
            const nextNodes = typeof value === "function" ? value(current.nodes) : value;
            const existingIds = new Set(current.nodes.map((node) => node.id));
            const addedConnections = nextNodes.flatMap((node) => {
                const parentId = node.metadata?.groupId || node.metadata?.batchRootId;
                if (!parentId || existingIds.has(node.id) || !node.metadata?.imageResultTaskId) return [];
                return [{ id: `${parentId}:${node.id}`, fromNodeId: parentId, toNodeId: node.id }];
            });
            return { nodes: nextNodes, connections: [...current.connections, ...addedConnections] };
        });
        if (delta) return Promise.resolve();
        nodesRef.current = next;
        setLocalNodes(next);
        return syncEditorWorkspace(canvasWorkspacePatch(project, candidate));
    }, [commitEditorPatch, projectId, syncEditorWorkspace]);
    const setConnections = useCallback((value: SetStateAction<CanvasConnection[]>) => commitEditorPatch((project) => ({ connections: typeof value === "function" ? value(project.connections) : value })), [commitEditorPatch]);
    const setAgentConfig = useCallback((value: SetStateAction<CanvasAgentConfig | null>) => commitEditorPatch((project) => ({ agentConfig: typeof value === "function" ? value(project.agentConfig) : value })), [commitEditorPatch]);
    const setBackgroundMode = setLocalBackgroundMode;
    const setShowImageInfo = setLocalShowImageInfo;
    const hasLoadingTimedNodes = nodes.some(
        (node) => node.metadata?.status === NODE_STATUS_LOADING && !node.metadata.content && (node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose || isCanvasImageNodeType(node.type) || node.type === CanvasNodeType.Audio),
    );

    useEffect(() => {
        if (!hydrated) return;
        return useCanvasStore.getState().registerEditorGuard(projectId, {
            isEditing: () => {
                const state = editorGuardStateRef.current;
                const active = document.activeElement;
                return !state.projectLoaded || editorPendingRef.current > 0 || resolvingDraftRef.current || nodeDraggingRef.current || dragRef.current.isDraggingNode || resizingNodeRef.current !== null || Boolean(
                    state.titleEditing || state.editingNodeId || state.openDirectorNodeId || state.cropNodeId || state.maskEditNodeId || state.splitNodeId || state.upscaleNodeId || state.enhanceNodeId || state.angleNodeId || state.lightingNodeId || state.nineGridNodeId || state.operationsNodeId || state.trimAudioNodeId ||
                    state.runningNodeId || uploadingMediaNodeIdsRef.current.size || uploadingImageNodeIdsRef.current.size ||
                    state.chatSessions.some((session) => session.messages.some((item) => item.status === "thinking" || item.status === "running" || item.status === "waiting")) ||
                    assistantDraftRef.current?.prompt.trim() || assistantDraftRef.current?.referenceIds.length ||
                    document.querySelector("[data-canvas-node-title]") ||
                    active instanceof Element && active.matches("input, textarea, select, [contenteditable=true], [role=combobox]")
                );
            },
            captureDraft: (project) => {
                const state = editorGuardStateRef.current;
                if (!state.projectLoaded) return project;
                const titleInputs = document.querySelectorAll<HTMLInputElement>("input[data-canvas-node-title]");
                const titles = new Map(Array.from(titleInputs, (input) => [input.dataset.canvasNodeTitle!, input.value]));
                return {
                    ...project,
                    title: state.titleEditing ? state.titleDraft.trim() || project.title : project.title,
                    nodes: (titles.size ? nodesRef.current.map((node) => titles.has(node.id) ? { ...node, title: titles.get(node.id)!.trim() || node.title } : node) : nodesRef.current),
                    chatSessions: state.chatSessions,
                    activeChatId: state.activeChatId,
                    viewport: viewportRef.current,
                    sidePanel: state.sidePanel,
                    agentPanel: state.agentPanel,
                    assistantDraft: assistantDraftRef.current,
                };
            },
        });
    }, [hydrated, projectId, userId]);

    const loadLatestProject = useCallback(() => {
        modal.confirm({
            title: "加载最新画布？",
            content: conflict?.reason === "deleted" ? "该项目已在其他设备删除。继续将放弃当前草稿并返回项目列表；如需保留，请先另存草稿。" : "这会放弃当前尚未保存的画布、表单和 Prompt 草稿，替换为服务器最新版本。",
            okText: "放弃草稿并加载",
            cancelText: "继续保留草稿",
            onOk: async () => {
                resolvingDraftRef.current = true;
                setResolvingDraft(true);
                try {
                    await editorWriteRef.current.catch(() => undefined);
                    const latest = await useCanvasStore.getState().loadLatestProject(projectId);
                    editorEpochRef.current += 1;
                    editorBatchRef.current = null;
                    if (!latest) router.replace("/canvas");
                } catch (error) {
                    message.error(getErrorMessage(error, "加载最新画布失败，草稿已保留"));
                    throw error;
                } finally {
                    resolvingDraftRef.current = false;
                    setResolvingDraft(false);
                }
            },
        });
    }, [conflict?.reason, message, modal, projectId, router]);

    const saveDraftAsProject = useCallback(async () => {
        resolvingDraftRef.current = true;
        setResolvingDraft(true);
        try {
            await editorWriteRef.current.catch(() => undefined);
            const id = await useCanvasStore.getState().saveConflictAsProject(projectId);
            router.push(`/canvas?id=${encodeURIComponent(id)}`);
        } catch (error) {
            message.error(getErrorMessage(error, "另存草稿失败，原草稿已保留"));
        } finally {
            resolvingDraftRef.current = false;
            setResolvingDraft(false);
        }
    }, [message, projectId, router]);

    const createHistoryEntry = useCallback(
        (): CanvasHistoryEntry => {
            const project = useCanvasStore.getState().openProject(projectId);
            return {
                nodes: project?.graphVersion === 1 ? canvasGraphHistoryNodes(project, nodesRef.current)
                    : historyNodes(nodesRef.current),
                connections: connectionsRef.current,
                backgroundMode,
                showImageInfo,
                agentConfig,
            };
        },
        [agentConfig, backgroundMode, showImageInfo, projectId],
    );

    const cleanupCanvasFiles = useCallback(
        (extra?: unknown) => {
            cleanupAssetImages({ extra, history: historyRef.current, lastHistory: lastHistoryRef.current });
        },
        [cleanupAssetImages],
    );

    const getBatchGroupNodes = useCallback(
        (activeNode: CanvasNodeData | null) => {
            if (!activeNode) return [];
            const rootId = activeNode.metadata?.batchRootId || (activeNode.metadata?.isBatchRoot ? activeNode.id : null);
            if (!rootId) return [activeNode];
            return nodes.filter((n) => n.metadata?.batchRootId === rootId && isCanvasImageNodeType(n.type) && n.metadata?.content);
        },
        [nodes],
    );

    useEffect(() => {
        if (!previewNodeId) return;
        const handlePreviewKeyDown = (event: KeyboardEvent) => {
            const pn = previewNodeId ? nodesRef.current.find((n) => n.id === previewNodeId) : null;
            if (!pn) return;
            const group = getBatchGroupNodes(pn);
            if (group.length <= 1) {
                if (event.key === "Escape") {
                    event.preventDefault();
                    setPreviewNodeId(null);
                }
                return;
            }
            const idx = group.findIndex((n) => n.id === previewNodeId);
            if (event.key === "ArrowLeft") {
                event.preventDefault();
                if (idx > 0) setPreviewNodeId(group[idx - 1].id);
            } else if (event.key === "ArrowRight") {
                event.preventDefault();
                if (idx < group.length - 1) setPreviewNodeId(group[idx + 1].id);
            } else if (event.key === "Escape") {
                event.preventDefault();
                setPreviewNodeId(null);
            }
        };
        window.addEventListener("keydown", handlePreviewKeyDown);
        return () => window.removeEventListener("keydown", handlePreviewKeyDown);
    }, [previewNodeId, getBatchGroupNodes]);

    useEffect(() => {
        if (!hydrated) return;
        let cancelled = false;
        const sessionVersion = useUserStore.getState().sessionVersion;
        setProjectLoaded(false);
        setInitialAgentRequest(null);
        setReferencePickerNodeId(null);
        consumedAgentRequestProjectRef.current = null;
        const project = openProject(projectId);
        if (!project) {
            window.location.assign("/canvas");
            return;
        }
        graphDisplayRef.current = project;
        assistantDraftRef.current = project.assistantDraft;
        setTitleEditing(false);
        setEditingNodeId(null);
        setOpenDirectorNodeId(null);
        setCropNodeId(null);
        setMaskEditNodeId(null);
        setSplitNodeId(null);
        setUpscaleNodeId(null);
        setEnhanceNodeId(null);
        setAngleNodeId(null);
        setLightingNodeId(null);
        setNineGridNodeId(null);
        setOperationsNodeId(null);
        setImageOperations([]);
        setImageOperationModels([]);
        setTrimAudioNodeId(null);
        setSelectedNodeIds(new Set());
        setSelectedConnectionId(null);

        const restore = async () => {
            const migrated = migrateLegacyVideoSequences(project.nodes, project.connections);
            const deviceView = await readCanvasDeviceView(userId!, projectId).catch(() => { message.warning("无法读取本机画布偏好，将使用初始视图"); return null; });
            const view = { viewport: project.viewport, sidePanel: project.sidePanel || DEFAULT_CANVAS_SIDE_PANEL, agentPanel: project.agentPanel || DEFAULT_CANVAS_AGENT_PANEL, backgroundMode: project.backgroundMode, showImageInfo: project.showImageInfo || false, ...deviceView };
            const hydratedNodes = await hydrateCanvasImages(resetInterruptedGeneration(migrated.nodes), effectiveConfig);
            const restoredNodes = hydratedNodes.reduce((current, node) => (node.type === CanvasNodeType.Group && node.metadata?.groupKind === "video-sequence" ? layoutVideoSequenceNodes(current, node.id) : current), hydratedNodes);
            if (cancelled || sessionVersion !== useUserStore.getState().sessionVersion) return;
            const restoredConnections = migrated.connections;
            const restoredSessions = syncAssistantReferences(project.chatSessions || [], restoredNodes, true);
            nodesRef.current = restoredNodes;
            connectionsRef.current = restoredConnections;
            viewportRef.current = view.viewport;
            setLocalNodes(restoredNodes);
            setLocalConnections(restoredConnections);
            setChatSessions(restoredSessions);
            setActiveChatId(project.activeChatId || null);
            setLocalAgentConfig(project.agentConfig || null);
            setLocalBackgroundMode(view.backgroundMode);
            setLocalShowImageInfo(view.showImageInfo);
            setViewport(view.viewport);
            setSidePanel(view.sidePanel);
            const restoredAgentPanel = view.agentPanel;
            setAgentPanel(restoredAgentPanel);
            setAssistantMounted(restoredAgentPanel.open);
            historyRef.current = { past: [], future: [] };
            if (historyCommitTimerRef.current) {
                clearTimeout(historyCommitTimerRef.current);
                historyCommitTimerRef.current = null;
            }
            lastHistoryRef.current = {
                nodes: project.graphVersion === 1 ? canvasGraphHistoryNodes(project, restoredNodes) : historyNodes(restoredNodes),
                connections: restoredConnections,
                backgroundMode: view.backgroundMode,
                showImageInfo: view.showImageInfo,
                agentConfig: project.agentConfig || null,
            };
            setHistoryState({ canUndo: false, canRedo: false });
            setProjectLoaded(true);
        };
        void restore().catch((error) => { if (!cancelled) message.error(getErrorMessage(error, "加载画布内容失败")); });
        return () => { cancelled = true; };
    }, [hydrated, message, openProject, projectId, remoteSnapshotVersion, router, userId]);

    useEffect(() => {
        if (currentProject?.graphVersion === 1) return;
        if (!projectLoaded || !currentProject || isNodeDragging || resizingNodeRef.current || dragRef.current.isDraggingNode) return;
        const remote = visibleProject(currentProject);
        const views = new Map(remote.nodes.map((node) => [node.id, node]));
        const next = nodesRef.current.map((node) => {
            const view = views.get(node.id);
            if (!view) return node;
            const metadata = { ...node.metadata };
            for (const key of [...NODE_LAYOUT_METADATA_KEYS, ...NODE_RUNTIME_METADATA_KEYS]) {
                const value = view.metadata?.[key];
                if (value === undefined) delete metadata[key];
                else Object.assign(metadata, { [key]: value });
            }
            return { ...node, position: view.position, width: view.width, height: view.height, metadata };
        });
        if (JSON.stringify(next) === JSON.stringify(nodesRef.current)) return;
        nodesRef.current = next;
        setLocalNodes(next);
    }, [currentProject?.workspaceRevision, graphVersion, isNodeDragging, projectLoaded, visibleProject, workspaceDraft]);

    useEffect(() => {
        if (!projectLoaded || currentProject?.graphVersion !== 1) return;
        graphAudioSubmissions.reconcile(currentProject.graphState?.attempts || []);
        graphImageSubmissions.reconcile(currentProject.graphState?.attempts || []);
        graphVideoSubmissions.reconcile(currentProject.graphState?.attempts || []);
        for (const attempt of currentProject.graphState?.attempts || []) {
            void refreshUserCredits({ id: `${attempt.kind}:${attempt.id}`, status: attempt.status });
        }
        const previous = graphDisplayRef.current;
        graphDisplayRef.current = currentProject;
        if (!previous || previous.id !== currentProject.id) return;
        const next = mergeCanvasGraphDisplayNodes(nodesRef.current, previous.nodes, currentProject.nodes);
        if (JSON.stringify(next) === JSON.stringify(nodesRef.current)) return;
        nodesRef.current = next;
        setLocalNodes(next);
    }, [currentProject?.runtimeRevision, currentProject?.flowRevision, projectLoaded, graphVersion,
        graphAudioSubmissions, graphImageSubmissions, graphVideoSubmissions]);

    useEffect(() => {
        if (!projectLoaded || !currentProject || !userToken || !userId || conflict?.reason === "deleted") return;
        let cancelled = false;
        const sessionVersion = useUserStore.getState().sessionVersion;
        const poll = async () => {
            if (cancelled || sessionVersion !== useUserStore.getState().sessionVersion) return;
            try {
                await useCanvasStore.getState().refreshRemoteProjects(projectId);
                if (!cancelled && sessionVersion === useUserStore.getState().sessionVersion) setGraphReadError("");
            } catch (error) {
                if (!cancelled && sessionVersion === useUserStore.getState().sessionVersion) {
                    setGraphReadError(getErrorMessage(error, "暂时无法读取任务状态，将继续查询，不会重新提交生成"));
                }
            }
        };
        void poll();
        const timer = window.setInterval(() => void poll(), VIDEO_POLL_INTERVAL_MS);
        const unsubscribe = subscribeBusinessChanges((change) => {
            if (change.resource === "canvas" && (!change.id || change.id === projectId)) void poll();
        });
        return () => { cancelled = true; window.clearInterval(timer); unsubscribe(); };
    }, [projectLoaded, Boolean(currentProject), conflict?.reason, projectId, userToken, userId]);

    useEffect(() => {
        if (!projectLoaded || applyingHistoryRef.current || historyPausedRef.current) return;
        const next = createHistoryEntry();
        const previous = lastHistoryRef.current;
        if (previous && JSON.stringify(previous) === JSON.stringify(next)) return;

        if (historyCommitTimerRef.current) clearTimeout(historyCommitTimerRef.current);
        historyCommitTimerRef.current = setTimeout(() => {
            const current = createHistoryEntry();
            const last = lastHistoryRef.current;
            if (!last) return;
            historyRef.current.past = [...historyRef.current.past.slice(-49), last];
            historyRef.current.future = [];
            setHistoryState({ canUndo: true, canRedo: false });
            lastHistoryRef.current = current;
            historyCommitTimerRef.current = null;
        }, 180);

        return () => {
            if (historyCommitTimerRef.current) {
                clearTimeout(historyCommitTimerRef.current);
                historyCommitTimerRef.current = null;
            }
        };
    }, [agentConfig, backgroundMode, connections, createHistoryEntry, isNodeDragging, nodes, projectLoaded, showImageInfo]);


    useEffect(() => {
        if (!projectLoaded || !userToken || !userId || graphVersion === 1) return;
        let cancelled = false;
        const pollEpoch = editorEpochRef.current;
        const pollSession = useUserStore.getState().sessionVersion;
        const pollCurrent = () => !cancelled && pollEpoch === editorEpochRef.current && pollSession === useUserStore.getState().sessionVersion;
        const pollCanvasTasks = () => {
            if (!pollCurrent()) return;
            const expiredImages = expireCanvasImageTaskConfirmation(nodesRef.current);
            if (expiredImages.some((node, index) => node !== nodesRef.current[index])) void setNodes(expiredImages);
            const videoTargets = nodesRef.current.filter((node) => (node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose) && node.metadata?.status === NODE_STATUS_LOADING && Boolean(node.metadata.startedAt) && canvasVideoTaskId(node.metadata));
            videoTargets.forEach((node) => {
                if (pollingVideoNodeIdsRef.current.has(node.id)) return;
                const taskId = canvasVideoTaskId(node.metadata);
                const pollKey = `${pollSession}:${projectId}:${taskId}`;
                const pollState = videoPollStatesRef.current.get(pollKey) || createVideoPollState();
                videoPollStatesRef.current.set(pollKey, pollState);
                if (pollState.paused || pollState.nextAt > Date.now()) return;
                const generationConfig = buildGenerationConfig(effectiveConfig, node, "video");
                if (!taskId) return;
                pollingVideoNodeIdsRef.current.add(node.id);
                void pollVideoGenerationTaskStatus(generationConfig, canvasVideoTaskFromMetadata(node.metadata))
                    .then(async (task) => {
                        if (!pollCurrent()) return;
                        videoPollSucceeded(pollState, task.status);
                        setNodes((prev) => applyCanvasVideoTaskUpdate(prev, node.id, task, generationConfig, node.metadata?.startedAt || Date.now(), { width: node.width, height: node.height }));
                        if (pollState.paused) setNodes((prev) => applyCanvasTaskUncertainty(prev, taskId, "视频提交结果仍待确认，已暂停自动查询，点击重试仅查询原任务，勿重复生成"));
                        const uploaded = await persistCompletedCanvasVideo(node.id, task);
                        if (!uploaded || !pollCurrent()) return;
                        setNodes((prev) =>
                            prev.map((item) =>
                                item.id === node.id && canvasGenerationCurrent(item, node.metadata?.startedAt || 0)
                                    ? { ...item, metadata: { ...item.metadata, content: uploaded.url, thumbnailUrl: uploaded.thumbnailUrl, storageKey: uploaded.storageKey, bytes: uploaded.bytes, mimeType: uploaded.mimeType || "video/mp4" } }
                                    : item,
                            ),
                        );
                    })
                    .catch((error) => {
                        if (!pollCurrent()) return;
                        const notice = videoPollFailed(pollState, error);
                        if (pollState.recovered || graphVersion !== 0 || !axios.isAxiosError(error) || error.response?.status !== 404) {
                        const detail = `${notice}。${getErrorMessage(error, "查询失败")}`;
                        setNodes((prev) => pollState.paused ? applyCanvasVideoTaskUnconfirmed(prev, taskId, detail) : applyCanvasTaskUncertainty(prev, taskId, detail));
                        return;
                    }
                    pollState.recovered = true;
                    void recoverCanvasVideoTask(projectId, node.id)
                        .then((task) => {
                            if (!pollCurrent()) return;
                            pollState.paused = false;
                            pollState.nextAt = 0;
                            setNodes((prev) => applyCanvasVideoTaskUpdate(prev, node.id, task, generationConfig, node.metadata?.startedAt || Date.now(), { width: node.width, height: node.height }));
                        })
                        .catch((recoverError) => {
                            if (!pollCurrent()) return;
                            const status = axios.isAxiosError(recoverError) ? recoverError.response?.status : undefined;
                            setNodes((prev) => status && status < 500 && status !== 408 && status !== 429 ? applyCanvasVideoTaskMissing(prev, taskId, "原视频任务不存在且无法恢复，未提交到上游，可重新生成") : applyCanvasVideoTaskUnconfirmed(prev, taskId, `${notice}。${getErrorMessage(recoverError, "恢复查询失败")}`));
                        });
                    })
                    .finally(() => {
                        pollingVideoNodeIdsRef.current.delete(node.id);
                    });
            });
            const imageTargets = nodesRef.current.filter((node) => isCanvasImageNodeType(node.type) && canPollCanvasImageTask(node));
            imageTargets.forEach((node) => {
                if (pollingImageNodeIdsRef.current.has(node.id) || !node.metadata?.imageTaskId) return;
                const taskId = node.metadata.imageTaskId;
                const pollEpoch = editorEpochRef.current;
                const pollSession = useUserStore.getState().sessionVersion;
                const pollCurrent = () => pollEpoch === editorEpochRef.current && pollSession === useUserStore.getState().sessionVersion;
                pollingImageNodeIdsRef.current.add(node.id);
                void pollCanvasImageTaskStatus(taskId)
                    .then((task) => {
                        setNodes((prev) => {
                            if (!pollCurrent() || !prev.some((item) => item.id === node.id && matchesCanvasImageTask(item, taskId) && item.metadata?.status === NODE_STATUS_LOADING)) return prev;
                            const updated = applyCanvasImageTaskUpdate(prev, node.id, task, node.metadata?.startedAt || Date.now(), { width: node.width, height: node.height });
                            const rootId = node.metadata?.batchRootId || node.id;
                            const root = updated.find((item) => item.id === rootId);
                            const targetIds = root?.metadata?.batchChildIds?.length ? root.metadata.batchChildIds : [rootId];
                            const targets = updated.filter((item) => targetIds.includes(item.id));
                            if (targets.some((item) => item.metadata?.status === NODE_STATUS_LOADING)) return updated;
                            const hasSuccess = targets.some((item) => item.metadata?.status === NODE_STATUS_SUCCESS);
                            return updated.map((item) =>
                                item.type === CanvasNodeType.Config && item.metadata?.status === NODE_STATUS_LOADING && connectionsRef.current.some((connection) => connection.fromNodeId === item.id && connection.toNodeId === rootId)
                                    ? { ...item, metadata: { ...item.metadata, status: hasSuccess ? NODE_STATUS_SUCCESS : NODE_STATUS_ERROR, errorDetails: hasSuccess ? undefined : "全部图片任务生成失败" } }
                                    : item,
                            );
                        });
                    })
                    .catch((error) => { if (pollCurrent()) void setNodes((prev) => canvasImageTaskPollFailure(prev, node.id, taskId, error)); })
                    .finally(() => {
                        pollingImageNodeIdsRef.current.delete(node.id);
                    });
            });
            const audioTargets = nodesRef.current.filter((node) => node.type === CanvasNodeType.Audio && node.metadata?.status === NODE_STATUS_LOADING && node.metadata.audioTaskId);
            audioTargets.forEach((node) => {
                if (pollingAudioNodeIdsRef.current.has(node.id) || !node.metadata?.audioTaskId) return;
                const taskId = node.metadata.audioTaskId;
                pollingAudioNodeIdsRef.current.add(node.id);
                void pollCanvasAudioTaskStatus(taskId)
                    .then((task) => {
                        setNodes((prev) => applyCanvasAudioTaskUpdate(prev, node.id, task, node.metadata?.startedAt || Date.now()));
                    })
                    .catch((error) => setNodes((prev) => applyCanvasTaskUncertainty(prev, taskId, `暂时无法确认任务状态，将继续查询。${getErrorMessage(error, "查询失败")}`)))
                    .finally(() => {
                        pollingAudioNodeIdsRef.current.delete(node.id);
                    });
            });
            const composeTargets = nodesRef.current.filter((node) => node.type === CanvasNodeType.VideoCompose && node.metadata?.status === NODE_STATUS_LOADING);
            composeTargets.forEach((node) => {
                if (pollingComposeNodeIdsRef.current.has(node.id)) return;
                const sourceIds = orderedComposeSourceIds(node, nodesRef.current, connectionsRef.current);
                const sources = sourceIds.map((id) => nodesRef.current.find((item) => item.id === id));
                if (sources.some((item) => !item)) return;
                const outputId = node.metadata?.composeOutputNodeId || node.id;
                const sequenceGroup = nodesRef.current.find((item) => item.type === CanvasNodeType.Group && item.metadata?.groupKind === "video-sequence" && (item.id === node.metadata?.sequenceGroupId || item.metadata?.sequenceComposeId === node.id));
                const updateSequenceState = (status: CanvasNodeMetadata["status"], sequenceStatus: NonNullable<CanvasNodeMetadata["sequenceStatus"]>, errorDetails?: string) => {
                    setNodes((prev) =>
                        prev.map((item) => {
                            if (item.id !== node.id && item.id !== outputId && item.id !== sequenceGroup?.id) return item;
                            return { ...item, metadata: { ...item.metadata, status, sequenceStatus, errorDetails } };
                        }),
                    );
                };
                const sourceOrder = sourceIds;
                if (!(node.metadata?.composeSourceIds || []).length || JSON.stringify(node.metadata?.composeSourceOrder || []) !== JSON.stringify(sourceOrder)) {
                    setNodes((prev) => prev.map((item) => (item.id === node.id ? { ...item, metadata: { ...item.metadata, composeSourceIds: sourceOrder, composeSourceOrder: sourceOrder } } : item)));
                }
                if (sources.some((item) => item?.metadata?.status === NODE_STATUS_ERROR)) {
                    updateSequenceState(NODE_STATUS_ERROR, "error", "镜头生成失败，无法合成视频");
                    return;
                }
                if (sources.some((item) => item?.metadata?.status !== NODE_STATUS_SUCCESS || !item.metadata?.storageKey?.startsWith("server:"))) {
                    updateSequenceState(NODE_STATUS_LOADING, "generating");
                    return;
                }
                updateSequenceState(NODE_STATUS_LOADING, "composing");
                pollingComposeNodeIdsRef.current.add(node.id);
                void concatCanvasVideos(sources.map((item) => ({ storageKey: item?.metadata?.storageKey || "", sourceNodeId: item?.id || "" })))
                    .then((uploaded) => {
                        setNodes((prev) =>
                            prev.map((item) => {
                                if (item.id === node.id)
                                    return {
                                        ...item,
                                        metadata: {
                                            ...item.metadata,
                                            status: NODE_STATUS_SUCCESS,
                                            sequenceStatus: "success",
                                            content: outputId === node.id ? uploaded.url : item.metadata?.content,
                                            storageKey: outputId === node.id ? uploaded.storageKey : item.metadata?.storageKey,
                                            bytes: outputId === node.id ? uploaded.bytes : item.metadata?.bytes,
                                            mimeType: outputId === node.id ? uploaded.mimeType : item.metadata?.mimeType,
                                            composeOutputStorageKey: uploaded.storageKey,
                                            progress: 100,
                                            errorDetails: undefined,
                                        },
                                    };
                                if (item.id === outputId)
                                    return {
                                        ...item,
                                        metadata: {
                                            ...item.metadata,
                                            status: NODE_STATUS_SUCCESS,
                                            sequenceStatus: "success",
                                            content: uploaded.url,
                                            storageKey: uploaded.storageKey,
                                            bytes: uploaded.bytes,
                                            mimeType: uploaded.mimeType,
                                            progress: 100,
                                            errorDetails: undefined,
                                        },
                                    };
                                if (item.id === sequenceGroup?.id) return { ...item, metadata: { ...item.metadata, status: NODE_STATUS_SUCCESS, sequenceStatus: "success", progress: 100, errorDetails: undefined } };
                                return item;
                            }),
                        );
                    })
                    .catch((error) => updateSequenceState(NODE_STATUS_ERROR, "error", error instanceof Error ? error.message : "视频合成失败"))
                    .finally(() => pollingComposeNodeIdsRef.current.delete(node.id));
            });
        };
        pollCanvasTasks();
        const timer = window.setInterval(pollCanvasTasks, VIDEO_POLL_INTERVAL_MS);
        return () => { cancelled = true; window.clearInterval(timer); };
    }, [effectiveConfig, isAiConfigReady, projectLoaded, userToken, userId, graphVersion]);

    useEffect(() => {
        if (!hasLoadingTimedNodes) return;
        setCanvasNow(Date.now());
        const timer = window.setInterval(() => setCanvasNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [hasLoadingTimedNodes]);

    useEffect(() => {
        if (!dialogNodeId) setNodeImageSettingsOpen(false);
    }, [dialogNodeId]);

    useEffect(() => {
        if (!projectLoaded || !userId) return;
        if (deviceViewSaveTimerRef.current) clearTimeout(deviceViewSaveTimerRef.current);
        deviceViewSaveTimerRef.current = setTimeout(() => {
            if (!resolvingDraftRef.current) void saveCanvasDeviceView(userId, projectId, { viewport, sidePanel, agentPanel, backgroundMode, showImageInfo }).catch((error) => message.warning(getErrorMessage(error, "本机画布偏好保存失败")));
            deviceViewSaveTimerRef.current = null;
        }, 500);
        return () => {
            if (deviceViewSaveTimerRef.current) clearTimeout(deviceViewSaveTimerRef.current);
            deviceViewSaveTimerRef.current = null;
        };
    }, [agentPanel, backgroundMode, message, projectId, projectLoaded, showImageInfo, sidePanel, userId, viewport]);

    useLayoutEffect(() => {
        nodesRef.current = nodes;
        connectionsRef.current = connections;
        selectedNodeIdsRef.current = selectedNodeIds;
        viewportRef.current = viewport;
        connectingParamsRef.current = connectingParams;
        connectionTargetNodeIdRef.current = connectionTargetNodeId;
        pendingConnectionCreateRef.current = pendingConnectionCreate;
    }, [nodes, connections, selectedNodeIds, viewport, connectingParams, connectionTargetNodeId, pendingConnectionCreate]);

    useLayoutEffect(() => {
        selectionBoxRef.current = selectionBox;
    }, [selectionBox]);

    useEffect(() => {
        const el = containerRef.current;
        if (!el) return;

        const updateSize = () => {
            const rect = el.getBoundingClientRect();
            setSize({ width: rect.width, height: rect.height });
            if (!didInitialCenterRef.current) {
                didInitialCenterRef.current = true;
                setViewport({ x: rect.width / 2, y: rect.height / 2, k: 1 });
            }
        };

        updateSize();
        const resizeObserver = new ResizeObserver(updateSize);
        resizeObserver.observe(el);
        return () => resizeObserver.disconnect();
    }, []);

    const screenToCanvas = useCallback((clientX: number, clientY: number) => {
        const rect = containerRef.current?.getBoundingClientRect();
        const currentViewport = viewportRef.current;
        const localX = clientX - (rect?.left || 0);
        const localY = clientY - (rect?.top || 0);

        return {
            x: (localX - currentViewport.x) / currentViewport.k,
            y: (localY - currentViewport.y) / currentViewport.k,
        };
    }, []);

    const getCanvasCenter = useCallback(() => {
        const rect = containerRef.current?.getBoundingClientRect();
        return screenToCanvas((rect?.left || 0) + (rect?.width || size.width) / 2 + Math.random() * 360 - 180, (rect?.top || 0) + (rect?.height || size.height) / 2 + Math.random() * 240 - 120);
    }, [screenToCanvas, size.height, size.width]);

    useEffect(() => {
        if (!projectLoaded) return;
        const payload = useCanvasStore.getState().consumePendingRestore(projectId);
        if (!payload) return;
        const center = getCanvasCenter();
        const prompt = payload.prompt.trim();
        const isVideo = payload.mimeType.startsWith("video/");
        const isAudio = payload.mimeType.startsWith("audio/");
        const mediaType = isVideo ? CanvasNodeType.Video : isAudio ? CanvasNodeType.Audio : CanvasNodeType.Image;
        const mediaSpec = NODE_DEFAULT_SIZE[mediaType];
        const textSpec = NODE_DEFAULT_SIZE[CanvasNodeType.Text];
        const imageSpec = NODE_DEFAULT_SIZE[CanvasNodeType.Image];
        const audioSpec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
        const mediaId = nanoid();
        const textId = nanoid();
        const refs = payload.references || [];
        const mediaX = center.x + 120;
        const mediaY = center.y - mediaSpec.height / 2;
        const nextNodes: CanvasNodeData[] = [];
        const nextConnections: CanvasConnection[] = [];
        const selected = new Set<string>([mediaId]);
        if (prompt) {
            nextNodes.push({
                id: textId,
                type: CanvasNodeType.Text,
                title: "提示词",
                position: { x: mediaX - textSpec.width - 96, y: mediaY },
                width: textSpec.width,
                height: textSpec.height,
                metadata: { content: prompt, prompt, status: NODE_STATUS_SUCCESS, fontSize: 14 },
            });
            nextConnections.push({ id: nanoid(), fromNodeId: textId, toNodeId: mediaId });
            selected.add(textId);
        }
        let firstFrameNodeId = "";
        let lastFrameNodeId = "";
        refs.forEach((reference, index) => {
            const node = restoreOriginReferenceNode(reference, { x: mediaX - 96 - (prompt ? textSpec.width + 96 : 0) - imageSpec.width, y: mediaY + index * (imageSpec.height + 36) }, imageSpec, audioSpec, mediaSpec);
            if (!node) return;
            nextNodes.push(node);
            nextConnections.push({ id: nanoid(), fromNodeId: node.id, toNodeId: mediaId });
            selected.add(node.id);
            if (reference.role === "firstFrame") firstFrameNodeId = node.id;
            if (reference.role === "lastFrame") lastFrameNodeId = node.id;
        });
        const restoredWidth = payload.width || mediaSpec.width;
        const restoredHeight = payload.height || mediaSpec.height;
        nextNodes.push({
            id: mediaId,
            type: mediaType,
            title: payload.title || prompt.slice(0, 32) || mediaSpec.title,
            position: { x: mediaX, y: mediaY },
            width: restoredWidth,
            height: restoredHeight,
            metadata: {
                ...restoreOriginSettings(payload.settings),
                content: restoreOriginMediaUrl(payload.storageKey, payload.url),
                storageKey: payload.storageKey,
                status: NODE_STATUS_SUCCESS,
                prompt: prompt || undefined,
                bytes: payload.bytes,
                mimeType: payload.mimeType,
                ...(firstFrameNodeId ? { firstFrameNodeId } : {}),
                ...(lastFrameNodeId ? { lastFrameNodeId } : {}),
            },
        });
        setNodes((prev) => [...prev, ...nextNodes]);
        if (nextConnections.length) setConnections((prev) => [...prev, ...nextConnections]);
        setSelectedNodeIds(selected);
    }, [getCanvasCenter, projectId, projectLoaded]);

    const setConnecting = useCallback((next: ConnectionHandle | null) => {
        connectingParamsRef.current = next;
        setConnectingParams(next);
        if (!next) {
            connectionTargetNodeIdRef.current = null;
            setConnectionTargetNodeId(null);
        }
    }, []);

    const keepNodeToolbar = useCallback(
        (nodeId: string) => {
            if (nodeDraggingRef.current || nodeImageSettingsOpen || !selectedNodeIdsRef.current.has(nodeId)) return;
            setToolbarNodeId(nodeId);
        },
        [nodeImageSettingsOpen],
    );

    const hideNodeToolbar = useCallback(() => {}, []);

    const connectNodes = useCallback(
        (current: ConnectionHandle, targetNodeId: string) => {
            if (current.nodeId === targetNodeId) return;
            const connection = normalizeConnection(current.nodeId, targetNodeId, nodesRef.current, current.handleType);
            if (!connection) {
                message.warning("该节点类型不支持连接");
                return;
            }
            const source = nodesRef.current.find((node) => node.id === connection.fromNodeId);
            const target = nodesRef.current.find((node) => node.id === connection.toNodeId);
            const reason = validateCanvasConnection(source, target, connectionsRef.current);
            if (reason === "duplicate") return;
            if (reason === "cycle") {
                message.warning("不能创建循环连接");
                return;
            }
            if (reason) {
                message.warning("该节点类型不支持连接");
                return;
            }
            setConnections((prev) => [...prev, { id: nanoid(), ...connection }]);
            setContextMenu(null);
        },
        [message],
    );

    const createConnectedNode = useCallback(
        (type: CanvasNodeType, pending: PendingConnectionCreate) => {
            const metadata = type === CanvasNodeType.Config ? { model: effectiveConfig.imageModel || effectiveConfig.model, size: effectiveConfig.size, count: getGenerationCount(effectiveConfig.canvasImageCount || effectiveConfig.count) } : undefined;
            const newNode = createCanvasNode(type, pending.position, metadata);
            const connection = normalizeConnection(pending.connection.nodeId, newNode.id, [...nodesRef.current, newNode], pending.connection.handleType);
            if (!connection) {
                message.warning("配置节点之间不能连接");
                return;
            }
            setNodes((prev) => [...prev, newNode]);
            setConnections((prev) => [...prev, { id: nanoid(), ...connection }]);
            setSelectedNodeIds(new Set([newNode.id]));
            setSelectedConnectionId(null);
            if (type !== CanvasNodeType.Text && type !== CanvasNodeType.Audio && type !== CanvasNodeType.Director) setDialogNodeId(newNode.id);
            setPendingConnectionCreate(null);
            setConnecting(null);
        },
        [effectiveConfig.canvasImageCount, effectiveConfig.count, effectiveConfig.imageModel, effectiveConfig.model, effectiveConfig.size, message, setConnecting],
    );

    const cancelPendingConnectionCreate = useCallback(() => {
        setPendingConnectionCreate(null);
        setConnecting(null);
    }, [setConnecting]);

    const getConnectionDropTarget = useCallback(
        (clientX: number, clientY: number, current: ConnectionHandle): ConnectionDropTarget => {
            const world = screenToCanvas(clientX, clientY);
            const scale = Math.max(viewportRef.current.k, 0.05);
            const padding = CONNECTION_NODE_HIT_PADDING / scale;
            const handleRadius = CONNECTION_HANDLE_HIT_RADIUS / scale;
            let isNearNode = false;
            let bestNodeId: string | null = null;
            let bestPriority = Number.POSITIVE_INFINITY;

            [...nodesRef.current]
                .filter((node) => !isHiddenBatchChild(node, nodesRef.current))
                .reverse()
                .forEach((node) => {
                    const anchor = getConnectionTargetAnchor(node, current);
                    const dx = world.x - anchor.x;
                    const dy = world.y - anchor.y;
                    const hitsHandle = dx * dx + dy * dy <= handleRadius * handleRadius;
                    const hitsInside = world.x >= node.position.x && world.x <= node.position.x + node.width && world.y >= node.position.y && world.y <= node.position.y + node.height;
                    const hitsExpanded = world.x >= node.position.x - padding && world.x <= node.position.x + node.width + padding && world.y >= node.position.y - padding && world.y <= node.position.y + node.height + padding;

                    if (!hitsHandle && !hitsInside && !hitsExpanded) return;
                    isNearNode = true;
                    if (node.id === current.nodeId || !normalizeConnection(current.nodeId, node.id, nodesRef.current, current.handleType)) return;

                    const priority = hitsInside ? 0 : hitsHandle ? 1 : 2;
                    if (priority < bestPriority) {
                        bestNodeId = node.id;
                        bestPriority = priority;
                    }
                });

            return { nodeId: bestNodeId, isNearNode };
        },
        [screenToCanvas],
    );

    const renderedNodes = useMemo(() => nodes.filter((node) => !isHiddenBatchChild(node, nodes, collapsingBatchIds)), [collapsingBatchIds, nodes]);

    const nodeById = useMemo(() => new Map(nodes.map((node) => [node.id, node])), [nodes]);
    const videoNumbers = useMemo(() => canvasVideoNumberMap(nodes), [nodes]);
    const composeSourcesByNodeId = useMemo(() => {
        const map = new Map<string, { id: string; title: string; number: number; status: "idle" | "success" | "loading" | "error"; ready: boolean }[]>();
        nodes
            .filter((node) => node.type === CanvasNodeType.VideoCompose)
            .forEach((node) => {
                const sources = orderedComposeSourceIds(node, nodes, connections)
                    .map((id) => nodeById.get(id))
                    .filter((source): source is CanvasNodeData => Boolean(source && isCanvasVideoNode(source)))
                    .map((source) => ({ id: source.id, title: source.title || "视频", number: videoNumbers.get(source.id) || 1, status: source.metadata?.status || "idle", ready: source.metadata?.status === NODE_STATUS_SUCCESS && Boolean(source.metadata?.storageKey?.startsWith("server:")) }));
                map.set(node.id, sources);
            });
        return map;
    }, [connections, nodeById, nodes, videoNumbers]);
    const changeVideoNumber = useCallback((nodeId: string, value: number) => setNodes((prev) => setCanvasVideoNumber(prev, nodeId, value)), []);
    const startComposeNode = useCallback(
        (nodeId: string) => {
            if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
            const node = nodesRef.current.find((item) => item.id === nodeId);
            if (!node || node.type !== CanvasNodeType.VideoCompose || pollingComposeNodeIdsRef.current.has(nodeId)) return;
            const sourceIds = orderedComposeSourceIds(node, nodesRef.current, connectionsRef.current);
            const sources = sourceIds.map((id) => nodesRef.current.find((item) => item.id === id));
            if (sources.some((source) => !source || !isCanvasVideoNode(source) || source.metadata?.status !== NODE_STATUS_SUCCESS || !source.metadata?.storageKey?.startsWith("server:"))) return message.warning("所有来源视频完成并同步后才能合成");
            const outputId = node.metadata?.composeOutputNodeId || node.id;
            const sequenceGroup = nodesRef.current.find((item) => item.type === CanvasNodeType.Group && item.metadata?.groupKind === "video-sequence" && item.metadata?.sequenceComposeId === node.id);
            setNodes((prev) =>
                prev.map((item) => {
                    if (item.id === nodeId)
                        return {
                            ...item,
                            metadata: { ...item.metadata, status: NODE_STATUS_LOADING, content: undefined, storageKey: "", errorDetails: undefined, progress: 0, composeSourceIds: sourceIds, composeSourceOrder: sourceIds, composeStartedAt: Date.now() },
                        };
                    if (item.id === outputId) return { ...item, metadata: { ...item.metadata, status: NODE_STATUS_LOADING, content: undefined, storageKey: "", errorDetails: undefined, progress: 0, sequenceStatus: "composing" } };
                    if (item.id === sequenceGroup?.id) return { ...item, metadata: { ...item.metadata, status: NODE_STATUS_LOADING, errorDetails: undefined, progress: 0, sequenceStatus: "composing" } };
                    return item;
                }),
            );
        },
        [message],
    );
    const toolbarNode = toolbarNodeId ? nodeById.get(toolbarNodeId) || null : null;
    const infoNode = infoNodeId ? nodeById.get(infoNodeId) || null : null;
    const cropNode = cropNodeId ? nodeById.get(cropNodeId) || null : null;
    const maskEditNode = maskEditNodeId ? nodeById.get(maskEditNodeId) || null : null;
    const trimAudioNode = trimAudioNodeId ? nodeById.get(trimAudioNodeId) || null : null;
    const splitNode = splitNodeId ? nodeById.get(splitNodeId) || null : null;
    const upscaleNode = upscaleNodeId ? nodeById.get(upscaleNodeId) || null : null;
    const enhanceNode = enhanceNodeId ? nodeById.get(enhanceNodeId) || null : null;
    const angleNode = angleNodeId ? nodeById.get(angleNodeId) || null : null;
    const lightingNode = lightingNodeId ? nodeById.get(lightingNodeId) || null : null;
    const nineGridNode = nineGridNodeId ? nodeById.get(nineGridNodeId) || null : null;
    const contextMenuNode = contextMenu?.type === "node" ? nodeById.get(contextMenu.nodeId) || null : null;
    const previewNode = previewNodeId ? nodeById.get(previewNodeId) || null : null;
    const openDirectorNode = openDirectorNodeId ? nodeById.get(openDirectorNodeId) || null : null;
    const hasMultipleSelectedNodes = selectedNodeIds.size > 1;
    const canCreateGroup = useMemo(() => {
        if (selectedNodeIds.size < 2) return false;
        const selectedNodes = nodes.filter((node) => selectedNodeIds.has(node.id));
        return selectedNodes.length === selectedNodeIds.size && selectedNodes.every((node) => node.type !== CanvasNodeType.Group && node.type !== CanvasNodeType.Config && node.type !== CanvasNodeType.Director && !node.metadata?.groupId);
    }, [nodes, selectedNodeIds]);
    const canCreateImageGroup = useMemo(() => {
        if (selectedNodeIds.size < 2) return false;
        const selectedNodes = nodes.filter((node) => selectedNodeIds.has(node.id));
        return selectedNodes.length === selectedNodeIds.size && selectedNodes.every((node) => isCanvasImageNodeType(node.type) && Boolean(node.metadata?.content) && !node.metadata?.groupId && !node.metadata?.batchRootId && !node.metadata?.isBatchRoot);
    }, [nodes, selectedNodeIds]);
    const activeNodeId = hasMultipleSelectedNodes ? null : hoveredNodeId || (selectedNodeIds.size === 1 ? Array.from(selectedNodeIds)[0] : null);
    const batchChildCountById = useMemo(() => {
        const map = new Map<string, number>();
        nodes.forEach((node) => {
            if (node.metadata?.isBatchRoot) map.set(node.id, node.metadata.batchChildIds?.length || 0);
        });
        return map;
    }, [nodes]);
    const groupChildCountById = useMemo(() => {
        const map = new Map<string, number>();
        nodes.forEach((node) => {
            const groupId = node.metadata?.groupId;
            if (groupId) map.set(groupId, (map.get(groupId) || 0) + 1);
        });
        return map;
    }, [nodes]);
    const groupPreviewById = useMemo(() => {
        const map = new Map<string, CanvasNodeData>();
        const nodeById = new Map(nodes.map((node) => [node.id, node]));
        nodes.forEach((node) => {
            const groupId = node.metadata?.groupId;
            if (!groupId || !node.metadata?.content || map.has(groupId)) return;
            if (isCanvasImageNodeType(node.type)) map.set(groupId, node);
        });
        nodes.forEach((node) => {
            if (node.type !== CanvasNodeType.Group || node.metadata?.groupKind !== "video-sequence" || map.has(node.id)) return;
            const output = node.metadata.sequenceOutputId ? nodeById.get(node.metadata.sequenceOutputId) : undefined;
            if (output?.metadata?.content) map.set(node.id, output);
            if (map.has(node.id)) return;
            const firstShot = (node.metadata.sequenceShotIds || []).map((shotId) => nodeById.get(shotId)).find((shot) => shot?.metadata?.status === NODE_STATUS_SUCCESS && shot.metadata.content);
            if (firstShot) map.set(node.id, firstShot);
        });
        return map;
    }, [nodes]);
    const batchMotionById = useMemo(() => {
        const map = new Map<string, { x: number; y: number; index: number }>();
        nodes.forEach((node) => {
            const rootId = node.metadata?.batchRootId;
            if (!rootId) return;
            const root = nodeById.get(rootId);
            const index = root?.metadata?.batchChildIds?.indexOf(node.id) ?? 0;
            const stackX = root ? root.position.x + 34 + index * 14 : node.position.x;
            const stackY = root ? root.position.y + 14 + index * 8 : node.position.y;
            map.set(node.id, { x: stackX - node.position.x, y: stackY - node.position.y, index: Math.max(index, 0) });
        });
        return map;
    }, [nodeById, nodes]);
    const relatedHighlight = useMemo(() => {
        const nodeIds = new Set<string>();
        const connectionIds = new Set<string>();

        if (!activeNodeId) return { nodeIds, connectionIds };

        nodeIds.add(activeNodeId);
        connections.forEach((connection) => {
            if (connection.fromNodeId !== activeNodeId && connection.toNodeId !== activeNodeId) return;
            connectionIds.add(connection.id);
            nodeIds.add(connection.fromNodeId);
            nodeIds.add(connection.toNodeId);
        });

        return { nodeIds, connectionIds };
    }, [activeNodeId, connections]);

    const configInputsById = useMemo(() => {
        const map = new Map<string, NodeGenerationInput[]>();
        nodes.forEach((node) => {
            if (node.type !== CanvasNodeType.Config) return;
            map.set(node.id, buildNodeGenerationInputs(node.id, nodes, connections));
        });
        return map;
    }, [connections, nodes]);
    const directorPanoramasByNodeId = useMemo(() => {
        const map = new Map<string, CanvasDirectorPanorama[]>();
        nodes.forEach((node) => {
            if (node.type === CanvasNodeType.Director) map.set(node.id, []);
        });
        connections.forEach((connection) => {
            const target = nodeById.get(connection.toNodeId);
            const source = nodeById.get(connection.fromNodeId);
            if (target?.type !== CanvasNodeType.Director || !isCanvasImageNodeType(source?.type) || !source?.metadata?.content) return;
            map.get(target.id)?.push({
                edgeId: connection.id,
                sourceNodeId: source.id,
                imageUrl: source.metadata.content,
                fileName: source.title || "画布图片.png",
                projectionMode: source.metadata.panoramaProjection === "equirectangular" ? "equirectangular" : "backdrop",
            });
        });
        return map;
    }, [connections, nodeById, nodes]);
    const mentionReferencesByNodeId = useMemo(() => {
        const map = new Map<string, ReturnType<typeof buildNodeMentionReferences>>();
        nodes.forEach((node) => map.set(node.id, buildNodeMentionReferences(node, nodes, connections)));
        return map;
    }, [connections, nodes]);
    const connectedNodesByNodeId = useMemo(() => {
        const map = new Map<string, CanvasNodeData[]>();
        connections.forEach((connection) => {
            const source = nodeById.get(connection.fromNodeId);
            if (!source || !isCanvasReferenceNode(source)) return;
            const connected = map.get(connection.toNodeId);
            if (connected) connected.push(source);
            else map.set(connection.toNodeId, [source]);
        });
        return map;
    }, [connections, nodeById]);
    const referenceConnectedNodeIds = useMemo(
        () => new Set([referencePickerNodeId, ...(referencePickerNodeId ? connectedNodesByNodeId.get(referencePickerNodeId)?.map((node) => node.id) || [] : [])].filter((id): id is string => Boolean(id))),
        [connectedNodesByNodeId, referencePickerNodeId],
    );
    const videoFrameOptionsByNodeId = useMemo(() => {
        const map = new Map<string, CanvasVideoFrameOption[]>();
        nodes.forEach((node) => {
            if (node.type !== CanvasNodeType.Video && node.type !== CanvasNodeType.Config) return;
            const options = connections.flatMap((connection) => {
                if (connection.toNodeId !== node.id) return [];
                const imageNode = nodeById.get(connection.fromNodeId);
                return isCanvasImageNodeType(imageNode?.type) && imageNode?.metadata?.content ? [{ nodeId: imageNode.id, label: imageNode.title || "图片节点", previewUrl: imageNode.metadata.content }] : [];
            });
            map.set(node.id, options);
        });
        return map;
    }, [connections, nodeById, nodes]);
    const videoResourceOptionsByNodeId = useMemo(() => {
        const map = new Map<string, CanvasVideoResourceOption[]>();
        nodes.forEach((node) => {
            if (node.type !== CanvasNodeType.Video && node.type !== CanvasNodeType.Config && node.type !== CanvasNodeType.Audio) return;
            const options: CanvasVideoResourceOption[] = connections.flatMap<CanvasVideoResourceOption>((connection) => {
                if (connection.toNodeId !== node.id) return [];
                const source = nodeById.get(connection.fromNodeId);
                if (!source) return [];
                const label = source.title || source.id;
                if (source.type === CanvasNodeType.Text) {
                    const text = source.metadata?.content || source.metadata?.prompt || "";
                    return text.trim() ? [{ nodeId: source.id, kind: "text" as const, label, text }] : [];
                }
                if (isCanvasImageNodeType(source.type) && source.metadata?.content) return [{ nodeId: source.id, kind: "image" as const, label, previewUrl: source.metadata.content }];
                if (source.type === CanvasNodeType.Video && source.metadata?.content) return [{ nodeId: source.id, kind: "video" as const, label, previewUrl: source.metadata.thumbnailUrl || (storageMediaId(source.metadata?.storageKey, source.metadata.content) ? stableStorageMediaUrl(source.metadata?.storageKey, source.metadata.content) : undefined) }];
                if (source.type === CanvasNodeType.Audio && source.metadata?.content) return [{ nodeId: source.id, kind: "audio" as const, label }];
                return [];
            });
            map.set(node.id, options);
        });
        return map;
    }, [connections, nodeById, nodes]);
    const createNode = useCallback(
        (type: CanvasNodeType, position?: Position, textContent?: string, nodeId?: string) => {
            const targetPosition = position || getCanvasCenter();
            const configMetadata =
                type === CanvasNodeType.Config
                    ? {
                          model: effectiveConfig.imageModel || effectiveConfig.model,
                          size: effectiveConfig.size,
                          count: getGenerationCount(effectiveConfig.canvasImageCount || effectiveConfig.count),
                      }
                    : undefined;
            const newNode = createCanvasNode(type, targetPosition, type === CanvasNodeType.Text && textContent !== undefined ? { content: textContent, status: NODE_STATUS_SUCCESS } : configMetadata, nodeId);
            if (type === CanvasNodeType.Text && textContent !== undefined) newNode.title = textContent.slice(0, 32) || "Assistant Text";
            setNodes((prev) => [...prev, newNode]);
            setSelectedNodeIds(new Set([newNode.id]));
            setSelectedConnectionId(null);
            if (type !== CanvasNodeType.Text && type !== CanvasNodeType.Audio && type !== CanvasNodeType.Director && type !== CanvasNodeType.VideoCompose) setDialogNodeId(newNode.id);
        },
        [effectiveConfig.canvasImageCount, effectiveConfig.count, effectiveConfig.imageModel, effectiveConfig.model, effectiveConfig.size, getCanvasCenter],
    );

    const deleteCanvasTaskRecords = useCallback(
        (nodeIds?: string[]) => {
            if (useCanvasStore.getState().unsavedProjects[projectId]) return Promise.resolve();
            return deleteCanvasTasks(projectId, nodeIds);
        },
        [projectId],
    );

    const deleteNodes = useCallback(
        async (ids: Set<string>) => {
            if (!ids.size) return;
            try {
            const allIds = new Set(ids);
            nodesRef.current.forEach((node) => {
                if (ids.has(node.id)) node.metadata?.batchChildIds?.forEach((childId) => allIds.add(childId));
            });
            nodesRef.current.forEach((node) => {
                if (node.metadata?.isBatchRoot && node.metadata?.batchChildIds) {
                    const allChildrenDeleted = node.metadata.batchChildIds.every((childId) => allIds.has(childId));
                    if (allChildrenDeleted) allIds.add(node.id);
                }
            });
            nodesRef.current.forEach((node) => {
                const groupId = node.type === CanvasNodeType.Group && node.metadata?.groupKind === "video-sequence" ? node.id : node.metadata?.sequenceGroupId;
                if (!groupId || (!ids.has(node.id) && !ids.has(groupId))) return;
                const group = nodesRef.current.find((item) => item.id === groupId);
                allIds.add(groupId);
                group?.metadata?.sequenceShotIds?.forEach((shotId) => allIds.add(shotId));
                if (group?.metadata?.sequenceOutputId) allIds.add(group.metadata.sequenceOutputId);
            });
            const removedNodes = nodesRef.current.filter((node) => allIds.has(node.id));
            const remainingNodes = nodesRef.current.filter((node) => !allIds.has(node.id));
            const removedKeys = collectImageStorageKeys(removedNodes);
            const usedKeys = collectImageStorageKeys({ nodes: remainingNodes, assets: useAssetStore.getState().assets });
            const disposableKeys = [...removedKeys].filter((key) => !usedKeys.has(key));
            const nextNodes = remainingNodes.map((node) => {
                const nextNode = node.metadata?.groupId && allIds.has(node.metadata.groupId) ? { ...node, metadata: { ...node.metadata, groupId: undefined } } : node;
                const childIds = nextNode.metadata?.batchChildIds?.filter((childId) => !allIds.has(childId));
                if (!nextNode.metadata?.isBatchRoot || childIds?.length === nextNode.metadata.batchChildIds?.length) return nextNode;
                const primaryImageId = childIds?.includes(nextNode.metadata.primaryImageId || "") ? nextNode.metadata.primaryImageId : childIds?.[0];
                const primaryNode = remainingNodes.find((item) => item.id === primaryImageId);
                return {
                    ...nextNode,
                    metadata: {
                        ...nextNode.metadata,
                        batchChildIds: childIds,
                        primaryImageId,
                        content: primaryNode?.metadata?.content || nextNode.metadata.content,
                        storageKey: primaryNode?.metadata?.storageKey || nextNode.metadata.storageKey,
                        bytes: primaryNode?.metadata?.bytes || nextNode.metadata.bytes,
                        mimeType: primaryNode?.metadata?.mimeType || nextNode.metadata.mimeType,
                        naturalWidth: primaryNode?.metadata?.naturalWidth || nextNode.metadata.naturalWidth,
                        naturalHeight: primaryNode?.metadata?.naturalHeight || nextNode.metadata.naturalHeight,
                        panoramaProjection: primaryNode?.metadata?.panoramaProjection || nextNode.metadata.panoramaProjection,
                    },
                };
            });
            const nextConnections = connectionsRef.current.filter((connection) => !allIds.has(connection.fromNodeId) && !allIds.has(connection.toNodeId));
            await deleteCanvasTaskRecords([...allIds]);
            await commitEditorPatch({ nodes: nextNodes, connections: nextConnections });
            selectedNodeIdsRef.current = new Set();
            setSelectedNodeIds(new Set());
            setChatSessions((sessions) =>
                sessions.map((session) => ({
                    ...session,
                    messages: session.messages.map((message) => ({
                        ...message,
                        references: message.references?.map((reference) =>
                            allIds.has(reference.id)
                                ? {
                                      ...reference,
                                      dataUrl: undefined,
                                      url: undefined,
                                      storageKey: undefined,
                                  }
                                : reference,
                        ),
                    })),
                })),
            );
            setSelectedConnectionId(null);
            setHoveredNodeId((current) => (current && allIds.has(current) ? null : current));
            setToolbarNodeId((current) => (current && allIds.has(current) ? null : current));
            setDialogNodeId((current) => (current && allIds.has(current) ? null : current));
            setEditingNodeId((current) => (current && allIds.has(current) ? null : current));
            setInfoNodeId((current) => (current && allIds.has(current) ? null : current));
            setCropNodeId((current) => (current && allIds.has(current) ? null : current));
            setMaskEditNodeId((current) => (current && allIds.has(current) ? null : current));
            setAngleNodeId((current) => (current && allIds.has(current) ? null : current));
            setPreviewNodeId((current) => (current && allIds.has(current) ? null : current));
            setRunningNodeId((current) => (current && allIds.has(current) ? null : current));
            setReferencePickerNodeId((current) => (current && allIds.has(current) ? null : current));
            setContextMenu((current) => (current?.type === "node" && allIds.has(current.nodeId) ? null : current));
            cleanupCanvasFiles({ projectId, nodes: nextNodes, chatSessions });
            if (disposableKeys.length) await deleteStoredImages(disposableKeys);
            } catch (error) { message.error(getErrorMessage(error, "删除节点失败")); }
        },
        [chatSessions, cleanupCanvasFiles, commitEditorPatch, deleteCanvasTaskRecords, message, projectId],
    );

    const deleteConnection = useCallback((connectionId: string) => {
        const removed = connectionsRef.current.find((connection) => connection.id === connectionId);
        const nextConnections = connectionsRef.current.filter((connection) => connection.id !== connectionId);
        connectionsRef.current = nextConnections;
        setConnections(nextConnections);
        if (removed) {
            setNodes((prev) =>
                prev.map((node) => {
                    if (node.type !== CanvasNodeType.VideoCompose || node.id !== removed.toNodeId) return node;
                    const order = (node.metadata?.composeSourceOrder || []).filter((id) => id !== removed.fromNodeId);
                    return { ...node, metadata: { ...node.metadata, composeSourceIds: order, composeSourceOrder: order } };
                }),
            );
        }
        setSelectedConnectionId((current) => (current === connectionId ? null : current));
        setContextMenu((current) => (current?.type === "connection" && current.connectionId === connectionId ? null : current));
    }, []);

    const deselectCanvas = useCallback(() => {
        cancelPendingConnectionCreate();
        setSelectedNodeIds(new Set());
        setSelectedConnectionId(null);
        setContextMenu(null);
        setSelectionBox(null);
        setHoveredNodeId(null);
        setToolbarNodeId(null);
        setDialogNodeId(null);
        setEditingNodeId(null);
    }, [cancelPendingConnectionCreate]);

    const clearCanvas = useCallback(async () => {
        try {
        await deleteCanvasTaskRecords();
        await commitEditorPatch({ nodes: [], connections: [] });
        setInfoNodeId(null);
        setCropNodeId(null);
        setMaskEditNodeId(null);
        setAngleNodeId(null);
        setPreviewNodeId(null);
        setRunningNodeId(null);
        setReferencePickerNodeId(null);
        deselectCanvas();
        setClearConfirmOpen(false);
        cleanupCanvasFiles({ projectId, nodes: [], chatSessions: [] });
        } catch (error) { message.error(getErrorMessage(error, "清空画布失败")); }
    }, [cleanupCanvasFiles, commitEditorPatch, deleteCanvasTaskRecords, deselectCanvas, message, projectId]);

    const getGroupedNodeIds = useCallback((nodeId: string) => {
        const source = nodesRef.current.find((node) => node.id === nodeId);
        if (!source) return new Set<string>();

        const ids = new Set([source.id]);
        if (source.type === CanvasNodeType.Group) {
            nodesRef.current.forEach((node) => {
                if (node.metadata?.groupId === source.id || node.metadata?.sequenceGroupId === source.id) ids.add(node.id);
            });
            if (source.metadata?.groupKind === "video-sequence" && source.metadata.sequenceOutputId) ids.add(source.metadata.sequenceOutputId);
            if (source.metadata?.groupKind === "video-sequence" && source.metadata.sequenceComposeId) ids.add(source.metadata.sequenceComposeId);
        }
        return ids;
    }, []);

    const duplicateNode = useCallback(
        async (nodeId: string) => {
            const source = nodesRef.current.find((node) => node.id === nodeId);
            if (!source) return;

            const copiedIds = getGroupedNodeIds(nodeId);
            if (graphVersion === 1) {
                const epoch = editorEpochRef.current;
                const sessionVersion = useUserStore.getState().sessionVersion;
                const current = () => epoch === editorEpochRef.current &&
                    sessionVersion === useUserStore.getState().sessionVersion && activeProjectIdRef.current === projectId;
                const ids = new Map(nodesRef.current.map((node) => [node.id, node.id]));
                copiedIds.forEach((id) => ids.set(id, nanoid()));
                const copies = nodesRef.current.filter((node) => copiedIds.has(node.id)).map((node) => ({
                    ...copyGraphNode(structuredClone(node), ids),
                    title: node.id === source.id ? `${node.title} 副本` : node.title,
                    position: { x: node.position.x + 36, y: node.position.y + 36 },
                }));
                const edges = connectionsRef.current
                    .filter((edge) => copiedIds.has(edge.fromNodeId) && copiedIds.has(edge.toNodeId))
                    .map((edge) => ({ ...edge, id: nanoid(),
                        fromNodeId: ids.get(edge.fromNodeId)!, toNodeId: ids.get(edge.toNodeId)! }));
                try {
                    await commitEditorPatch((project) => ({
                        nodes: [...project.nodes, ...copies], connections: [...project.connections, ...edges],
                    }));
                    if (!current()) return;
                    setSelectedNodeIds(new Set(copies.map((node) => node.id)));
                    setSelectedConnectionId(null);
                    setDialogNodeId(source.type === CanvasNodeType.Group ? null : copies[0]?.id || null);
                } catch (error) {
                    if (current()) message.error(getErrorMessage(error, "复制节点失败"));
                }
                return;
            }
            const idMap = new Map<string, string>();
            const copiedNodes = nodesRef.current.filter((node) => copiedIds.has(node.id));
            const nextNodes: CanvasNodeData[] = copiedNodes.map((node, index) => {
                const id = `${node.type}-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 7)}`;
                idMap.set(node.id, id);
                return {
                    ...node,
                    id,
                    title: node.id === source.id ? `${node.title} Copy` : node.title,
                    position: { x: node.position.x + 36, y: node.position.y + 36 },
                    metadata: node.metadata ? { ...node.metadata } : undefined,
                };
            });
            const remappedNodes = nextNodes.map((node) => {
                node = detachImageOperation(node, idMap);
                if (!node.metadata) return node;
                const remap = (id: string) => idMap.get(id) || id;
                return {
                    ...node,
                    metadata: {
                        ...node.metadata,
                        ...(node.metadata.groupId ? { groupId: remap(node.metadata.groupId) } : {}),
                        ...(node.metadata.sequenceGroupId ? { sequenceGroupId: remap(node.metadata.sequenceGroupId) } : {}),
                        ...(node.metadata.sequenceOutputId ? { sequenceOutputId: remap(node.metadata.sequenceOutputId) } : {}),
                        ...(node.metadata.sequenceComposeId ? { sequenceComposeId: remap(node.metadata.sequenceComposeId) } : {}),
                        ...(node.metadata.composeOutputNodeId ? { composeOutputNodeId: remap(node.metadata.composeOutputNodeId) } : {}),
                        ...(node.metadata.composeSourceIds ? { composeSourceIds: node.metadata.composeSourceIds.map(remap) } : {}),
                        ...(node.metadata.composeSourceOrder ? { composeSourceOrder: node.metadata.composeSourceOrder.map(remap) } : {}),
                        ...(node.metadata.seedAudioReferenceNodeIds ? { seedAudioReferenceNodeIds: node.metadata.seedAudioReferenceNodeIds.map(remap) } : {}),
                        ...(node.metadata.seedAudio ? { seedAudio: { ...node.metadata.seedAudio } } : {}),
                        ...(node.metadata.seedAudioReferenceDrafts ? { seedAudioReferenceDrafts: { audio: node.metadata.seedAudioReferenceDrafts.audio.map(remap), image: node.metadata.seedAudioReferenceDrafts.image.map(remap) } } : {}),
                        ...(node.metadata.sceneBaseNodeId ? { sceneBaseNodeId: remap(node.metadata.sceneBaseNodeId) } : {}),
                        ...(node.metadata.sceneTopviewNodeId ? { sceneTopviewNodeId: idMap.get(node.metadata.sceneTopviewNodeId) } : {}),
                        scenePairStatus: undefined,
                    },
                };
            });
            const nextConnections = connectionsRef.current
                .filter((connection) => copiedIds.has(connection.fromNodeId) && copiedIds.has(connection.toNodeId))
                .map((connection, index) => ({
                    ...connection,
                    id: `conn-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 7)}`,
                    fromNodeId: idMap.get(connection.fromNodeId) || connection.fromNodeId,
                    toNodeId: idMap.get(connection.toNodeId) || connection.toNodeId,
                }));

            const nextAllNodes = [...nodesRef.current, ...remappedNodes];
            const nextAllConnections = [...connectionsRef.current, ...nextConnections];
            nodesRef.current = nextAllNodes;
            connectionsRef.current = nextAllConnections;
            setNodes(nextAllNodes);
            setConnections(nextAllConnections);
            setSelectedNodeIds(new Set(remappedNodes.map((node) => node.id)));
            setSelectedConnectionId(null);
            setDialogNodeId(source.type === CanvasNodeType.Group ? null : remappedNodes[0]?.id || null);
        },
        [commitEditorPatch, getGroupedNodeIds, graphVersion, message, projectId],
    );

    const createGroupFromSelection = useCallback((nodeIds?: string[], imageGroup = false, sourceNodes?: CanvasNodeData[]) => {
        const baseNodes = sourceNodes || nodesRef.current;
        const selectedIds = new Set(nodeIds || Array.from(selectedNodeIdsRef.current));
        const selectedNodes = baseNodes.filter((node) => selectedIds.has(node.id));
        if (selectedNodes.length < 2 || selectedNodes.some((node) => node.type === CanvasNodeType.Group || node.type === CanvasNodeType.Config || node.type === CanvasNodeType.Director || node.metadata?.groupId)) return null;

        const bounds = getNodeBounds(selectedNodes);
        const width = bounds.right - bounds.left + GROUP_PADDING * 2;
        const height = bounds.bottom - bounds.top + GROUP_PADDING * 2;
        const group = createCanvasNode(
            CanvasNodeType.Group,
            {
                x: bounds.left - GROUP_PADDING + width / 2,
                y: bounds.top - GROUP_PADDING + height / 2,
            },
            imageGroup ? { imageGroup: true } : undefined,
        );
        group.title = imageGroup ? "图片组" : group.title;
        group.width = width;
        group.height = height;
        group.position = { x: bounds.left - GROUP_PADDING, y: bounds.top - GROUP_PADDING };

        const nextNodes = [...baseNodes.map((node) => (selectedIds.has(node.id) ? { ...node, metadata: { ...node.metadata, groupId: group.id } } : node)), group];
        const nextConnections = imageGroup ? [...connectionsRef.current, ...selectedNodes.map((node) => ({ id: nanoid(), fromNodeId: group.id, toNodeId: node.id }))] : connectionsRef.current;
        nodesRef.current = nextNodes;
        connectionsRef.current = nextConnections;
        selectedNodeIdsRef.current = new Set([group.id]);
        void commitEditorPatch({ nodes: nextNodes, connections: nextConnections });
        setSelectedNodeIds(new Set([group.id]));
        setDialogNodeId(null);
        return group.id;
    }, [commitEditorPatch]);

    const createImageGroupFromSelection = useCallback(() => {
        const selectedIds = new Set(selectedNodeIdsRef.current);
        const selectedNodes = nodesRef.current.filter((node) => selectedIds.has(node.id));
        if (selectedNodes.length < 2 || selectedNodes.some((node) => !isCanvasImageNodeType(node.type) || !node.metadata?.content || node.metadata.groupId || node.metadata.batchRootId || node.metadata.isBatchRoot)) return null;
        return createGroupFromSelection(Array.from(selectedIds), true);
    }, [createGroupFromSelection]);

    const createPanoramaFromImageGroup = useCallback(
        (groupId: string) => {
            const group = nodesRef.current.find((node) => node.id === groupId);
            const imageNodes = nodesRef.current.filter((node) => node.metadata?.groupId === groupId && isCanvasImageNodeType(node.type) && node.metadata?.content);
            if (!group?.metadata?.imageGroup || !imageNodes.length) {
                message.warning("图片组中没有可用图片");
                return;
            }
            const panorama = createCanvasNode(CanvasNodeType.Panorama, {
                x: group.position.x + group.width + 96 + PANORAMA_NODE_SIZE.width / 2,
                y: group.position.y + group.height / 2,
            });
            panorama.title = `${group.title || "图片组"}全景图`;
            const nextNodes = [...nodesRef.current, panorama];
            const nextConnections = [...connectionsRef.current, ...imageNodes.map((node) => ({ id: nanoid(), fromNodeId: node.id, toNodeId: panorama.id }))];
            nodesRef.current = nextNodes;
            connectionsRef.current = nextConnections;
            setNodes(nextNodes);
            setConnections(nextConnections);
            setSelectedNodeIds(new Set([panorama.id]));
            setSelectedConnectionId(null);
            setDialogNodeId(panorama.id);
        },
        [message],
    );

    const copySelectedNodes = useCallback(() => {
        const selectedIds = selectedNodeIdsRef.current;
        if (!selectedIds.size) return;

        const copiedIds = new Set(selectedIds);
        nodesRef.current.forEach((node) => {
            if (node.type !== CanvasNodeType.Group || !selectedIds.has(node.id)) return;
            nodesRef.current.forEach((child) => {
                if (child.metadata?.groupId === node.id) copiedIds.add(child.id);
            });
        });

        const copiedNodes = nodesRef.current
            .filter((node) => copiedIds.has(node.id))
            .map((node) => ({
                ...node,
                position: { ...node.position },
                metadata: node.metadata ? { ...node.metadata } : undefined,
            }));

        if (!copiedNodes.length) return;

        clipboardRef.current = {
            nodes: copiedNodes,
            connections: connectionsRef.current.filter((connection) => copiedIds.has(connection.fromNodeId) && copiedIds.has(connection.toNodeId)).map((connection) => ({ ...connection })),
        };
    }, []);
    const copyNode = useCallback(
        (nodeId: string) => {
            const copiedIds = getGroupedNodeIds(nodeId);
            if (!copiedIds.size) return;
            clipboardRef.current = {
                nodes: nodesRef.current.filter((node) => copiedIds.has(node.id)).map((node) => ({ ...node, position: { ...node.position }, metadata: node.metadata ? { ...node.metadata } : undefined })),
                connections: connectionsRef.current.filter((connection) => copiedIds.has(connection.fromNodeId) && copiedIds.has(connection.toNodeId)).map((connection) => ({ ...connection })),
            };
            message.success("节点已复制");
        },
        [getGroupedNodeIds, message],
    );

    const pasteCopiedNodes = useCallback(
        (position?: Position) => {
            const clipboard = clipboardRef.current;
            if (!clipboard?.nodes.length) return false;

            const center = position || getCanvasCenter();
            const bounds = clipboard.nodes.reduce(
                (acc, node) => ({
                    left: Math.min(acc.left, node.position.x),
                    top: Math.min(acc.top, node.position.y),
                    right: Math.max(acc.right, node.position.x + node.width),
                    bottom: Math.max(acc.bottom, node.position.y + node.height),
                }),
                { left: Infinity, top: Infinity, right: -Infinity, bottom: -Infinity },
            );
            const dx = center.x - (bounds.left + bounds.right) / 2;
            const dy = center.y - (bounds.top + bounds.bottom) / 2;
            const idMap = new Map<string, string>();
            const nextNodes: CanvasNodeData[] = clipboard.nodes.map((node, index) => {
                const id = `${node.type}-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 7)}`;
                idMap.set(node.id, id);
                return {
                    ...node,
                    id,
                    title: node.title.endsWith(" Copy") ? node.title : `${node.title} Copy`,
                    position: {
                        x: node.position.x + dx,
                        y: node.position.y + dy,
                    },
                    metadata: node.metadata ? { ...node.metadata } : undefined,
                };
            });

            const pastedNodes = nextNodes.map((node) => {
                node = detachImageOperation(node, idMap);
                if (node.metadata?.imagePromptKind) node = { ...node, metadata: { ...node.metadata, sceneBaseNodeId: node.metadata.sceneBaseNodeId ? idMap.get(node.metadata.sceneBaseNodeId) : undefined, sceneTopviewNodeId: node.metadata.sceneTopviewNodeId ? idMap.get(node.metadata.sceneTopviewNodeId) : undefined, scenePairStatus: undefined } };
                const groupId = node.metadata?.groupId;
                const nextGroupId = groupId ? idMap.get(groupId) : undefined;
                if (!groupId || nextGroupId) return nextGroupId ? { ...node, metadata: { ...node.metadata, groupId: nextGroupId } } : node;
                return { ...node, metadata: { ...node.metadata, groupId: undefined } };
            });

            const nextConnections = clipboard.connections.flatMap((connection, index) => {
                const fromNodeId = idMap.get(connection.fromNodeId);
                const toNodeId = idMap.get(connection.toNodeId);
                if (!fromNodeId || !toNodeId) return [];
                return [
                    {
                        ...connection,
                        id: `conn-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 7)}`,
                        fromNodeId,
                        toNodeId,
                    },
                ];
            });

            setNodes((prev) => [...prev, ...pastedNodes]);
            setConnections((prev) => [...prev, ...nextConnections]);
            setSelectedNodeIds(new Set(pastedNodes.map((node) => node.id)));
            setSelectedConnectionId(null);
            setContextMenu(null);
            setDialogNodeId(pastedNodes[0]?.type === CanvasNodeType.Group ? null : pastedNodes[0]?.id || null);
            return true;
        },
        [getCanvasCenter],
    );

    const resetViewport = useCallback(() => {
        setViewport({ x: size.width / 2, y: size.height / 2, k: 1 });
        setContextMenu(null);
    }, [size.height, size.width]);

    const setZoomScale = useCallback(
        (scale: number) => {
            const nextScale = Math.min(Math.max(scale, 0.05), 5);
            setViewport((prev) => ({
                x: size.width / 2 - ((size.width / 2 - prev.x) / prev.k) * nextScale,
                y: size.height / 2 - ((size.height / 2 - prev.y) / prev.k) * nextScale,
                k: nextScale,
            }));
            setContextMenu(null);
        },
        [size.height, size.width],
    );

    const applyHistory = useCallback(async (entry: CanvasHistoryEntry) => {
        if (historyCommitTimerRef.current) {
            clearTimeout(historyCommitTimerRef.current);
            historyCommitTimerRef.current = null;
        }
        applyingHistoryRef.current = true;
        const project = useCanvasStore.getState().openProject(projectId);
        if (!project) { applyingHistoryRef.current = false; throw new Error("画布不存在"); }
        const currentNodes = new Map(nodesRef.current.map((node) => [node.id, node]));
        const restoredNodes = entry.nodes.map((node) => {
            const current = currentNodes.get(node.id);
            const runtime = Object.fromEntries(NODE_RUNTIME_METADATA_KEYS.filter((key) => current?.metadata?.[key] !== undefined).map((key) => [key, current!.metadata![key]]));
            return { ...node, metadata: { ...node.metadata, ...runtime } };
        });
        const candidate = { ...project, nodes: restoredNodes, connections: entry.connections, agentConfig: entry.agentConfig };
        setLocalBackgroundMode(entry.backgroundMode);
        setLocalShowImageInfo(entry.showImageInfo);
        try {
            if (project.graphVersion === 1 || canvasContentChanged(project, candidate))
                await commitEditorPatch({ nodes: restoredNodes, connections: entry.connections, agentConfig: entry.agentConfig });
            else {
                nodesRef.current = restoredNodes;
                setLocalNodes(restoredNodes);
                await syncEditorWorkspace(canvasWorkspacePatch(project, candidate));
            }
        } catch (error) { applyingHistoryRef.current = false; throw error; }
        setSelectedNodeIds(new Set());
        setSelectedConnectionId(null);
        setContextMenu(null);
        setReferencePickerNodeId(null);
        setTimeout(() => {
            lastHistoryRef.current = entry;
            applyingHistoryRef.current = false;
            setHistoryState({ canUndo: historyRef.current.past.length > 0, canRedo: historyRef.current.future.length > 0 });
        });
    }, [commitEditorPatch, projectId, syncEditorWorkspace]);

    const undoCanvas = useCallback(async () => {
        const previous = historyRef.current.past.at(-1);
        const current = lastHistoryRef.current;
        if (!previous || !current || applyingHistoryRef.current) return;
        try {
            await applyHistory(previous);
            historyRef.current.past.pop();
            historyRef.current.future.push(current);
        } catch (error) { message.error(getErrorMessage(error, "撤销失败")); }
    }, [applyHistory, message]);

    const redoCanvas = useCallback(async () => {
        const next = historyRef.current.future.at(-1);
        const current = lastHistoryRef.current;
        if (!next || !current || applyingHistoryRef.current) return;
        try {
            await applyHistory(next);
            historyRef.current.future.pop();
            historyRef.current.past.push(current);
        } catch (error) { message.error(getErrorMessage(error, "重做失败")); }
    }, [applyHistory, message]);

    const createAndOpenProject = useCallback(async () => {
        try {
            const id = await createProject(`画布 ${useCanvasStore.getState().projects.length + 1}`);
            window.location.assign(`/canvas?id=${encodeURIComponent(id)}`);
        } catch (error) { message.error(getErrorMessage(error, "创建画布失败")); }
    }, [createProject, message]);

    const deleteCurrentProject = useCallback(async () => {
        try {
            await deleteCanvasTaskRecords();
            await deleteProjects([projectId]);
            cleanupAssetImages();
            window.location.assign("/canvas");
        } catch (error) { message.error(getErrorMessage(error, "删除画布失败")); }
    }, [cleanupAssetImages, deleteCanvasTaskRecords, deleteProjects, message, projectId]);

    const handleCanvasMouseDown = useCallback(
        (event: ReactPointerEvent<HTMLDivElement>) => {
            setContextMenu(null);
            setNodeCreatePosition(null);
            setHoveredNodeId(null);
            setToolbarNodeId(null);
            setDialogNodeId(null);
            setEditingNodeId(null);
            setTextSelectionNodeId(null);
            if (pendingConnectionCreateRef.current) cancelPendingConnectionCreate();
            if (event.button !== 0) return;
            setAgentReferenceNodeClick((current) => ({ ...current, nodeId: null }));

            const world = screenToCanvas(event.clientX, event.clientY);
            const nextSelectionBox = {
                startWorldX: world.x,
                startWorldY: world.y,
                currentWorldX: world.x,
                currentWorldY: world.y,
                additive: event.shiftKey,
                initialSelectedNodeIds: event.shiftKey ? Array.from(selectedNodeIdsRef.current) : [],
            };
            selectionBoxRef.current = nextSelectionBox;
            setSelectionBox(nextSelectionBox);
            if (!event.shiftKey) {
                setSelectedNodeIds(new Set());
            }

            setSelectedConnectionId(null);
        },
        [cancelPendingConnectionCreate, screenToCanvas],
    );

    const handleNodeMouseDown = useCallback((event: ReactMouseEvent, nodeId: string) => {
        event.stopPropagation();
        if (event.button === 0) setAgentReferenceNodeClick((current) => ({ nodeId, version: current.version + 1 }));
        setContextMenu(null);
        setHoveredNodeId(null);
        setToolbarNodeId(null);
        setSelectedConnectionId(null);
        setTextSelectionNodeId(null);
        if (nodesRef.current.find((node) => node.id === nodeId)?.type === CanvasNodeType.Group) setDialogNodeId(null);

        const currentSelected = selectedNodeIdsRef.current;
        const currentNodes = nodesRef.current;
        const nextSelected = new Set(currentSelected);

        if (event.shiftKey || event.metaKey || event.ctrlKey) {
            if (nextSelected.has(nodeId)) nextSelected.delete(nodeId);
            else nextSelected.add(nodeId);
        } else if (!nextSelected.has(nodeId)) {
            nextSelected.clear();
            nextSelected.add(nodeId);
        }

        setSelectedNodeIds(nextSelected);
        setDialogNodeId(nextSelected.size === 1 && nextSelected.has(nodeId) && currentNodes.find((node) => node.id === nodeId)?.type !== CanvasNodeType.Group ? nodeId : null);
        setToolbarNodeId(nextSelected.size === 1 && nextSelected.has(nodeId) ? nodeId : null);
        const dragIds = new Set(nextSelected);
        currentNodes.forEach((node) => {
            if (!nextSelected.has(node.id)) return;
            node.metadata?.batchChildIds?.forEach((childId) => dragIds.add(childId));
            if (node.type === CanvasNodeType.Group) {
                currentNodes.forEach((child) => {
                    if (child.metadata?.groupId === node.id) dragIds.add(child.id);
                });
            }
        });
        dragRef.current = {
            isDraggingNode: true,
            hasMoved: false,
            clickedGroupId: currentNodes.find((node) => node.id === nodeId)?.type === CanvasNodeType.Group ? nodeId : null,
            startX: event.clientX,
            startY: event.clientY,
            initialSelectedNodes: currentNodes.filter((node) => dragIds.has(node.id)).map((node) => ({ id: node.id, x: node.position.x, y: node.position.y })),
        };
        historyPausedRef.current = true;
        nodeDraggingRef.current = true;
        setIsNodeDragging(true);
    }, []);

    const finishNodeDrag = useCallback((clientX?: number, clientY?: number) => {
        if (rafRef.current) {
            cancelAnimationFrame(rafRef.current);
            rafRef.current = null;
        }
        if (!dragRef.current.isDraggingNode) {
            setDropTargetGroupId(null);
            return;
        }

        const wasClick = !dragRef.current.hasMoved && dragRef.current.initialSelectedNodes.length === 1;
        const clickedNodeId = dragRef.current.clickedGroupId || dragRef.current.initialSelectedNodes[0]?.id;
        const currentViewport = viewportRef.current;
        const dx = clientX == null ? 0 : (clientX - dragRef.current.startX) / currentViewport.k;
        const dy = clientY == null ? 0 : (clientY - dragRef.current.startY) / currentViewport.k;
        const initialPositions = dragRef.current.initialSelectedNodes;

        historyPausedRef.current = false;
        nodeDraggingRef.current = false;
        setIsNodeDragging(false);
        if (dragRef.current.hasMoved && clientX != null && clientY != null) {
            const movedIds = new Set(initialPositions.map((item) => item.id));
            const moved = nodesRef.current.map((node) => {
                const initial = initialPositions.find((item) => item.id === node.id);
                return initial ? { ...node, position: { x: initial.x + dx, y: initial.y + dy } } : node;
            });
            nodesRef.current = moved;
            setLocalNodes(moved);
            const targetGroup = findGroupDropTarget(movedIds, moved);
            if (targetGroup) {
                const nextNodes = snapNodesIntoGroup(movedIds, moved, targetGroup);
                const movedIntoImageGroup = targetGroup.metadata?.imageGroup ? moved.filter((node) => movedIds.has(node.id) && isCanvasImageNodeType(node.type)) : [];
                const existingPairs = new Set(connectionsRef.current.filter((connection) => connection.fromNodeId === targetGroup.id).map((connection) => connection.toNodeId));
                const nextConnections = movedIntoImageGroup.length
                    ? [...connectionsRef.current, ...movedIntoImageGroup.filter((node) => !existingPairs.has(node.id)).map((node) => ({ id: nanoid(), fromNodeId: targetGroup.id, toNodeId: node.id }))]
                    : connectionsRef.current;
                nodesRef.current = nextNodes;
                connectionsRef.current = nextConnections;
                void commitEditorPatch({ nodes: nextNodes, connections: nextConnections });
            } else {
                const imageNodes = moved.filter((node) => movedIds.has(node.id));
                const canCreateImageGroup = imageNodes.length > 1 && imageNodes.every((node) => isCanvasImageNodeType(node.type) && Boolean(node.metadata?.content) && !node.metadata?.groupId && !node.metadata?.batchRootId && !node.metadata?.isBatchRoot);
                if (canCreateImageGroup) createGroupFromSelection(Array.from(movedIds), true, moved);
                else {
                    const layouts = Object.fromEntries(moved.filter((node) => movedIds.has(node.id)).map((node) => [node.id, { position: node.position }]));
                    void syncEditorWorkspace({ nodeLayouts: layouts });
                }
            }
        }
        else if (initialPositions.length) {
            const restored = nodesRef.current.map((node) => {
                const initial = initialPositions.find((item) => item.id === node.id);
                return initial ? { ...node, position: { x: initial.x, y: initial.y } } : node;
            });
            nodesRef.current = restored;
            setLocalNodes(restored);
        }

        dragRef.current.isDraggingNode = false;
        dragRef.current.hasMoved = false;
        dragRef.current.clickedGroupId = null;
        dragRef.current.initialSelectedNodes = [];
        setDropTargetGroupId(null);
        if (wasClick && clickedNodeId) {
            const clickedNode = nodesRef.current.find((node) => node.id === clickedNodeId);
            setDialogNodeId(clickedNode?.type === CanvasNodeType.Group ? null : clickedNodeId);
        }
    }, [commitEditorPatch, createGroupFromSelection, syncEditorWorkspace]);

    const handleGlobalMouseMove = useCallback(
        (event: MouseEvent) => {
            const currentViewport = viewportRef.current;

            if (dragRef.current.isDraggingNode) {
                const dx = (event.clientX - dragRef.current.startX) / currentViewport.k;
                const dy = (event.clientY - dragRef.current.startY) / currentViewport.k;
                const initialPositions = dragRef.current.initialSelectedNodes;
                if (Math.abs(event.clientX - dragRef.current.startX) > 3 || Math.abs(event.clientY - dragRef.current.startY) > 3) {
                    dragRef.current.hasMoved = true;
                }

                const movedIds = new Set(initialPositions.map((item) => item.id));
                const previewNodes = nodesRef.current.map((node) => {
                    const initial = initialPositions.find((item) => item.id === node.id);
                    return initial ? { ...node, position: { x: initial.x + dx, y: initial.y + dy } } : node;
                });
                setDropTargetGroupId(findGroupDropTarget(movedIds, previewNodes)?.id || null);

                if (rafRef.current) cancelAnimationFrame(rafRef.current);
                rafRef.current = requestAnimationFrame(() => {
                    const next = nodesRef.current.map((node) => {
                        const initial = initialPositions.find((item) => item.id === node.id);
                        return initial ? { ...node, position: { x: initial.x + dx, y: initial.y + dy } } : node;
                    });
                    nodesRef.current = next;
                    setLocalNodes(next);
                    rafRef.current = null;
                });
                return;
            }

            if (connectingParamsRef.current && !pendingConnectionCreateRef.current) {
                const dropTarget = getConnectionDropTarget(event.clientX, event.clientY, connectingParamsRef.current);
                connectionTargetNodeIdRef.current = dropTarget.nodeId;
                setConnectionTargetNodeId(dropTarget.nodeId);
                setMouseWorld(screenToCanvas(event.clientX, event.clientY));
            }
        },
        [finishNodeDrag, getConnectionDropTarget, screenToCanvas],
    );

    const handleGlobalPointerMove = useCallback(
        (event: PointerEvent) => {
            const currentSelection = selectionBoxRef.current;
            if (!currentSelection) return;

            if (event.buttons === 0) {
                selectionBoxRef.current = null;
                setSelectionBox(null);
                return;
            }

            const world = screenToCanvas(event.clientX, event.clientY);
            const rectX = Math.min(currentSelection.startWorldX, world.x);
            const rectY = Math.min(currentSelection.startWorldY, world.y);
            const rectW = Math.abs(world.x - currentSelection.startWorldX);
            const rectH = Math.abs(world.y - currentSelection.startWorldY);
            const nextSelected = new Set<string>(currentSelection.additive ? currentSelection.initialSelectedNodeIds : []);

            nodesRef.current
                .filter((node) => !isHiddenBatchChild(node, nodesRef.current))
                .forEach((node) => {
                    const intersects = rectX < node.position.x + node.width && rectX + rectW > node.position.x && rectY < node.position.y + node.height && rectY + rectH > node.position.y;

                    if (intersects) nextSelected.add(node.id);
                });

            const nextSelectionBox = { ...currentSelection, currentWorldX: world.x, currentWorldY: world.y };
            selectionBoxRef.current = nextSelectionBox;
            setSelectionBox(nextSelectionBox);
            setSelectedNodeIds(nextSelected);
        },
        [screenToCanvas],
    );

    const handleGlobalMouseUp = useCallback(
        (event: MouseEvent) => {
            finishNodeDrag(event.clientX, event.clientY);

            selectionBoxRef.current = null;
            setSelectionBox(null);

            if (pendingConnectionCreateRef.current) return;

            const currentConnection = connectingParamsRef.current;
            if (currentConnection) {
                const dropTarget = getConnectionDropTarget(event.clientX, event.clientY, currentConnection);
                if (dropTarget.nodeId) {
                    connectNodes(currentConnection, dropTarget.nodeId);
                    setConnecting(null);
                } else if (dropTarget.isNearNode) {
                    setConnecting(null);
                } else {
                    setMouseWorld(screenToCanvas(event.clientX, event.clientY));
                    setPendingConnectionCreate({ connection: currentConnection, position: screenToCanvas(event.clientX, event.clientY) });
                }
            }
        },
        [connectNodes, finishNodeDrag, getConnectionDropTarget, screenToCanvas, setConnecting],
    );

    useEffect(() => {
        const handlePointerUp = (event: PointerEvent) => finishNodeDrag(event.clientX, event.clientY);
        const cancelNodeDrag = () => finishNodeDrag();
        window.addEventListener("mousemove", handleGlobalMouseMove);
        window.addEventListener("mouseup", handleGlobalMouseUp);
        window.addEventListener("pointerup", handlePointerUp);
        window.addEventListener("pointercancel", cancelNodeDrag);
        window.addEventListener("blur", cancelNodeDrag);
        window.addEventListener("pointermove", handleGlobalPointerMove);
        return () => {
            window.removeEventListener("mousemove", handleGlobalMouseMove);
            window.removeEventListener("mouseup", handleGlobalMouseUp);
            window.removeEventListener("pointerup", handlePointerUp);
            window.removeEventListener("pointercancel", cancelNodeDrag);
            window.removeEventListener("blur", cancelNodeDrag);
            window.removeEventListener("pointermove", handleGlobalPointerMove);
        };
    }, [finishNodeDrag, handleGlobalMouseMove, handleGlobalMouseUp, handleGlobalPointerMove]);

    const appendImportedImageNode = useCallback((image: UploadedImage, title: string, position: Position, type: CanvasNodeType.Image | CanvasNodeType.Panorama) => {
        const isPanorama = type === CanvasNodeType.Panorama;
        const size = isPanorama ? PANORAMA_NODE_SIZE : fitNodeSize(image.width, image.height);
        const id = type + "-" + Date.now() + "-" + Math.random().toString(36).slice(2, 7);
        const newNode: CanvasNodeData = {
            id,
            type,
            title,
            position: { x: position.x - size.width / 2, y: position.y - size.height / 2 },
            width: size.width,
            height: size.height,
            metadata: isPanorama ? { ...imageMetadata(image), size: PANORAMA_IMAGE_SIZE, panoramaProjection: "equirectangular" } : imageMetadata(image),
        };
        setNodes((prev) => [...prev, newNode]);
        setSelectedNodeIds(new Set([id]));
        setSelectedConnectionId(null);
        setDialogNodeId(id);
    }, []);

    const createImageFileNode = useCallback(
        async (file: File, position: Position, choosePanoramaImport = false) => {
            const hideLoading = message.loading("正在上传图片...", 0);
            try {
                const image = await uploadImage(file);
                if (choosePanoramaImport && image.width === image.height * 2) {
                    setPendingPanoramaImport({ image, title: file.name, position });
                    return false;
                }
                appendImportedImageNode(image, file.name, position, CanvasNodeType.Image);
                await editorWriteRef.current;
                return true;
            } catch (error) {
                console.error("Upload image node failed:", error);
                message.error("图片上传失败");
                return false;
            } finally {
                hideLoading();
            }
        },
        [appendImportedImageNode, message],
    );

    const finishPanoramaImport = useCallback(
        (type: CanvasNodeType.Image | CanvasNodeType.Panorama) => {
            if (!pendingPanoramaImport) return;
            setPendingPanoramaImport(null);
            appendImportedImageNode(pendingPanoramaImport.image, pendingPanoramaImport.title, pendingPanoramaImport.position, type);
        },
        [appendImportedImageNode, pendingPanoramaImport],
    );
    const createVideoFileNode = useCallback(
        async (file: File, position: Position) => {
            const hideLoading = message.loading("正在上传视频...", 0);
            try {
                const video = await uploadMediaFile(file, "video");
                const node = buildImportedVideoNode(video, file.name, position);
                await setNodes((prev) => [...prev, node]);
                setSelectedNodeIds(new Set([node.id]));
                setSelectedConnectionId(null);
                setDialogNodeId(node.id);
                return true;
            } catch (error) {
                console.error("Upload video node failed:", error);
                message.error("视频上传失败");
                return false;
            } finally {
                hideLoading();
            }
        },
        [message],
    );

    const createAudioFileNode = useCallback(
        async (file: File, position: Position) => {
            const hideLoading = message.loading("正在上传音频...", 0);
            try {
                const audio = await uploadMediaFile(file, "audio");
                const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
                const id = `audio-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
                await setNodes((prev) => [
                    ...prev,
                    {
                        id,
                        type: CanvasNodeType.Audio,
                        title: file.name,
                        position: { x: position.x - spec.width / 2, y: position.y - spec.height / 2 },
                        width: spec.width,
                        height: spec.height,
                        metadata: audioMetadata(audio),
                    },
                ]);
                setSelectedNodeIds(new Set([id]));
                setSelectedConnectionId(null);
                return true;
            } catch (error) {
                console.error("Upload audio node failed:", error);
                message.error("音频上传失败");
                return false;
            } finally {
                hideLoading();
            }
        },
        [message],
    );

    const createTextNodeFromClipboard = useCallback(
        async (text: string, position = getCanvasCenter()) => {
            const trimmed = text.trim();
            if (!trimmed) return false;

            const node = {
                ...createCanvasNode(CanvasNodeType.Text, position, { content: trimmed, status: NODE_STATUS_SUCCESS }),
                title: trimmed.slice(0, 32) || "剪切板文本",
            };

            setNodes((prev) => [...prev, node]);
            setSelectedNodeIds(new Set([node.id]));
            setSelectedConnectionId(null);
            setContextMenu(null);
            setDialogNodeId(node.id);
            await editorWriteRef.current;
            return true;
        },
        [getCanvasCenter],
    );

    const pasteSystemClipboard = useCallback(
        async (position = getCanvasCenter()) => {
            if (!navigator.clipboard) return;

            try {
                const items = await navigator.clipboard.read();
                const media = items.flatMap((item) => item.types.map((type) => ({ item, type })).filter(({ type }) => type.startsWith("image/") || type.startsWith("video/") || type.startsWith("audio/")))[0];
                if (media) {
                    const blob = await media.item.getType(media.type);
                    const file = new File([blob], `clipboard.${media.type.split("/")[1] || "media"}`, { type: media.type });
                    const added = media.type.startsWith("image/") ? await createImageFileNode(file, position) : media.type.startsWith("video/") ? await createVideoFileNode(file, position) : await createAudioFileNode(file, position);
                    if (!added) return;
                    await editorWriteRef.current;
                    message.success(`已从剪切板添加${media.type.startsWith("image/") ? "图片" : media.type.startsWith("video/") ? "视频" : "音频"}`);
                    return;
                }
            } catch {
                // 部分浏览器不支持读取二进制剪贴板，继续尝试读取文本。
            }

            try {
                const text = await navigator.clipboard.readText();
                if (await createTextNodeFromClipboard(text, position)) message.success("已从剪切板添加文本");
            } catch {
                message.warning("无法读取剪切板内容");
            }
        },
        [createAudioFileNode, createImageFileNode, createTextNodeFromClipboard, createVideoFileNode, getCanvasCenter, message],
    );

    useEffect(() => {
        const handleKeyDown = (event: KeyboardEvent) => {
            const target = event.target instanceof Element ? event.target : null;
            const targetNodeId = target?.closest<HTMLElement>("[data-node-id]")?.dataset.nodeId;
            const isSelectedVideo = event.target instanceof HTMLVideoElement && Boolean(targetNodeId && selectedNodeIdsRef.current.has(targetNodeId));
            if (
                event.target instanceof HTMLInputElement ||
                event.target instanceof HTMLTextAreaElement ||
                event.target instanceof HTMLSelectElement ||
                target?.closest("[contenteditable='true']") ||
                (target?.closest("[data-canvas-no-zoom]") && !isSelectedVideo)
            )
                return;

            const key = event.key.toLowerCase();
            const isModifierShortcut = event.metaKey || event.ctrlKey;

            if (isModifierShortcut && !event.altKey && key === "z") {
                event.preventDefault();
                if (event.shiftKey) redoCanvas();
                else undoCanvas();
                return;
            }

            if (isModifierShortcut && !event.altKey && key === "y") {
                event.preventDefault();
                redoCanvas();
                return;
            }

            if (isModifierShortcut && !event.altKey && key === "a") {
                event.preventDefault();
                setSelectedNodeIds(new Set(nodesRef.current.map((node) => node.id)));
                setSelectedConnectionId(null);
                setContextMenu(null);
                setSelectionBox(null);
                return;
            }

            if (isModifierShortcut && !event.altKey && key === "g") {
                event.preventDefault();
                createGroupFromSelection();
                return;
            }

            if (isModifierShortcut && !event.altKey && key === "c") {
                const selection = window.getSelection();
                if (selection && !selection.isCollapsed && selection.toString()) return;

                event.preventDefault();
                copySelectedNodes();
                return;
            }

            if (isModifierShortcut && !event.altKey && key === "v") {
                event.preventDefault();
                if (!pasteCopiedNodes()) void pasteSystemClipboard();
                return;
            }

            if (event.key === "Delete" || event.key === "Backspace") {
                if (selectedNodeIdsRef.current.size) {
                    deleteNodes(new Set(selectedNodeIdsRef.current));
                } else if (selectedConnectionId) {
                    deleteConnection(selectedConnectionId);
                }
            }

            if (event.key === "Escape") {
                setSelectedNodeIds(new Set());
                setSelectedConnectionId(null);
                setContextMenu(null);
                setNodeCreatePosition(null);
                setSelectionBox(null);
                setConnecting(null);
                setHoveredNodeId(null);
                setToolbarNodeId(null);
                setDialogNodeId(null);
                setEditingNodeId(null);
                setInfoNodeId(null);
                setCropNodeId(null);
                setMaskEditNodeId(null);
                setPendingConnectionCreate(null);
            }
        };

        window.addEventListener("keydown", handleKeyDown);
        return () => window.removeEventListener("keydown", handleKeyDown);
    }, [copySelectedNodes, createGroupFromSelection, deleteConnection, deleteNodes, pasteCopiedNodes, pasteSystemClipboard, redoCanvas, selectedConnectionId, setConnecting, undoCanvas]);

    const handleConnectStart = useCallback(
        (event: ReactMouseEvent, nodeId: string, handleType: "source" | "target") => {
            event.stopPropagation();
            setMouseWorld(screenToCanvas(event.clientX, event.clientY));
            setConnecting({ nodeId, handleType });
            connectionTargetNodeIdRef.current = null;
            setConnectionTargetNodeId(null);
            setSelectedConnectionId(null);
        },
        [screenToCanvas, setConnecting],
    );

    const handleNodeResize = useCallback((nodeId: string, width: number, height: number, position?: Position) => {
        resizingNodeRef.current = nodeId;
        historyPausedRef.current = true;
        setIsNodeDragging(true);
        const next = nodesRef.current.map((node) => node.id === nodeId ? { ...node, width, height, position: position || node.position } : node);
        nodesRef.current = next;
        setLocalNodes(next);
    }, []);
    const finishNodeResize = useCallback((nodeId: string) => {
        if (resizingNodeRef.current !== nodeId) return;
        resizingNodeRef.current = null;
        historyPausedRef.current = false;
        setIsNodeDragging(false);
        const node = nodesRef.current.find((item) => item.id === nodeId);
        if (node) void syncEditorWorkspace({ nodeLayouts: { [nodeId]: { position: node.position, width: node.width, height: node.height } } });
    }, [syncEditorWorkspace]);

    const toggleNodeFreeResize = useCallback((nodeId: string) => {
        setNodes((prev) =>
            prev.map((node) => {
                if (node.id !== nodeId) return node;
                const freeResize = !node.metadata?.freeResize;
                if (freeResize || !isCanvasImageNodeType(node.type)) return { ...node, metadata: { ...node.metadata, freeResize } };
                const ratio = (node.metadata?.naturalWidth || node.width) / (node.metadata?.naturalHeight || node.height || 1);
                const height = node.width / ratio;
                return { ...node, height, position: { x: node.position.x, y: node.position.y + node.height / 2 - height / 2 }, metadata: { ...node.metadata, freeResize } };
            }),
        );
    }, []);

    const handleNodeContentChange = useCallback((nodeId: string, content: string) => {
        return setNodes((prev) => prev.map((node) => (node.id === nodeId ? { ...node, metadata: { ...node.metadata, content } } : node)));
    }, [setNodes]);

    const handleNodeTitleChange = useCallback((nodeId: string, title: string) => {
        return setNodes((prev) => prev.map((node) => (node.id === nodeId ? { ...node, title } : node)));
    }, [setNodes]);

    const toggleBatchExpanded = useCallback((nodeId: string) => {
        const target = nodesRef.current.find((node) => node.id === nodeId);
        const sequence = target?.metadata?.groupKind === "video-sequence";
        const isExpanded = Boolean(sequence ? target?.metadata?.sequenceExpanded : target?.metadata?.imageBatchExpanded);
        if (isExpanded) {
            setCollapsingBatchIds((prev) => new Set(prev).add(nodeId));
            window.setTimeout(() => {
                setCollapsingBatchIds((prev) => {
                    const next = new Set(prev);
                    next.delete(nodeId);
                    return next;
                });
            }, 320);
        } else {
            setOpeningBatchIds((prev) => new Set(prev).add(nodeId));
            window.setTimeout(() => {
                setOpeningBatchIds((prev) => {
                    const next = new Set(prev);
                    next.delete(nodeId);
                    return next;
                });
            }, 260);
        }
        setNodes((prev) => {
            const laidOut = sequence ? layoutVideoSequenceNodes(prev, nodeId) : prev;
            return laidOut.map((node) => {
                if (node.id !== nodeId) return node;
                return { ...node, metadata: { ...node.metadata, ...(sequence ? { sequenceExpanded: !node.metadata?.sequenceExpanded } : { imageBatchExpanded: !node.metadata?.imageBatchExpanded }) } };
            });
        });
    }, []);

    const setBatchPrimary = useCallback((child: CanvasNodeData) => {
        const rootId = child.metadata?.batchRootId;
        if (!rootId || !child.metadata?.content) return;
        setNodes((prev) =>
            prev.map((node) =>
                node.id === rootId
                    ? {
                          ...node,
                          width: child.width,
                          height: child.height,
                          metadata: {
                              ...node.metadata,
                              content: child.metadata?.content,
                              storageKey: child.metadata?.storageKey,
                              bytes: child.metadata?.bytes,
                              mimeType: child.metadata?.mimeType,
                              primaryImageId: child.id,
                              naturalWidth: child.metadata?.naturalWidth,
                              naturalHeight: child.metadata?.naturalHeight,
                              freeResize: child.metadata?.freeResize,
                              panoramaProjection: child.metadata?.panoramaProjection,
                          },
                      }
                    : node,
            ),
        );
    }, []);

    const openTextEditor = useCallback((node: CanvasNodeData) => {
        if (node.type !== CanvasNodeType.Text) return;
        setSelectedNodeIds(new Set([node.id]));
        setSelectedConnectionId(null);
        setDialogNodeId(node.id);
        setEditingNodeId(node.id);
        setEditRequestNonce((value) => value + 1);
    }, []);

    const handleNodePromptChange = useCallback((nodeId: string, prompt: string) => {
        setNodes((prev) => {
            const next = prev.map((node) => (node.id === nodeId ? { ...node, metadata: node.type === CanvasNodeType.Panorama ? { ...node.metadata, prompt, panoramaSourcePrompt: prompt } : { ...node.metadata, prompt } } : node));
            nodesRef.current = next;
            return next;
        });
    }, []);

    const handleConfigNodeChange = useCallback((nodeId: string, patch: Partial<CanvasNodeData["metadata"]>) => {
        return setNodes((prev) => {
            const next = prev.map((node) => (node.id === nodeId ? applyNodeConfigPatch(node, patch) : node));
            nodesRef.current = next;
            return next;
        });
    }, [setNodes]);

    const handleDirectorProjectChange = useCallback(
        (project: unknown) => {
            if (!openDirectorNodeId) return;
            setNodes((prev) => prev.map((node) => (node.id === openDirectorNodeId && node.type === CanvasNodeType.Director ? { ...node, metadata: { ...node.metadata, directorProject: project } } : node)));
        },
        [openDirectorNodeId],
    );

    const handleDirectorPanoramaRemoved = useCallback(
        ({ edgeId, sourceNodeId }: Pick<CanvasDirectorPanorama, "edgeId" | "sourceNodeId">) => {
            if (!openDirectorNodeId) return;
            const connection = connectionsRef.current.find((item) => item.id === edgeId && item.fromNodeId === sourceNodeId && item.toNodeId === openDirectorNodeId);
            if (!connection) return;
            setConnections((prev) => prev.filter((item) => item.id !== connection.id));
        },
        [openDirectorNodeId],
    );

    const handleDirectorCapturesSent = useCallback(
        async (directorNodeId: string, captures: CanvasDirectorCapture[]) => {
            const director = nodesRef.current.find((node) => node.id === directorNodeId && node.type === CanvasNodeType.Director);
            if (!director || captures.length === 0) return;

            const hideLoading = message.loading(captures.length > 1 ? "正在发送 " + captures.length + " 张截图到画布..." : "正在发送截图到画布...", 0);
            try {
                const images = await Promise.all(
                    captures.map(async (capture) => {
                        const image = await uploadImage(capture.dataUrl);
                        return {
                            id: nanoid(),
                            title: capture.fileName,
                            size: fitNodeSize(image.width, image.height),
                            metadata: imageMetadata(image),
                        };
                    }),
                );
                let y = getNextDirectorOutputY(director, nodesRef.current, connectionsRef.current);
                const imageNodes = images.map((image) => {
                    const node = {
                        id: image.id,
                        type: CanvasNodeType.Image,
                        title: image.title,
                        position: { x: director.position.x + director.width + 96, y },
                        width: image.size.width,
                        height: image.size.height,
                        metadata: image.metadata,
                    } satisfies CanvasNodeData;
                    y += node.height + 36;
                    return node;
                });
                setNodes((prev) => [...prev, ...imageNodes]);
                setConnections((prev) => [...prev, ...imageNodes.map((node) => ({ id: nanoid(), fromNodeId: director.id, toNodeId: node.id }))]);
                setSelectedNodeIds(new Set(imageNodes.map((node) => node.id)));
                setSelectedConnectionId(null);
                await editorWriteRef.current;
                message.success(captures.length > 1 ? "已发送 " + captures.length + " 张截图到画布" : "截图已发送到画布");
            } catch (error) {
                console.error("Send director captures to canvas failed:", error);
                message.error("截图发送到画布失败");
            } finally {
                hideLoading();
            }
        },
        [message],
    );

    const handleDirectorVideoSent = useCallback(
        async (directorNodeId: string, output: CanvasDirectorVideo) => {
            const director = nodesRef.current.find((node) => node.id === directorNodeId && node.type === CanvasNodeType.Director);
            if (!director) return;

            const hideLoading = message.loading("正在发送视频到画布...", 0);
            try {
                const uploaded = await uploadMediaFile(output.blob, "video");
                const video = {
                    ...uploaded,
                    width: uploaded.width || output.width,
                    height: uploaded.height || output.height,
                    durationMs: uploaded.durationMs || Math.round(output.durationSeconds * 1000),
                };
                const y = getNextDirectorOutputY(director, nodesRef.current, connectionsRef.current);
                const size = fitNodeSize(video.width, video.height, VIDEO_NODE_MAX_WIDTH, VIDEO_NODE_MAX_HEIGHT);
                const node = buildImportedVideoNode(video, output.fileName, {
                    x: director.position.x + director.width + 96 + size.width / 2,
                    y: y + size.height / 2,
                });
                setNodes((prev) => [...prev, node]);
                setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: director.id, toNodeId: node.id }]);
                setSelectedNodeIds(new Set([node.id]));
                setSelectedConnectionId(null);
                setDialogNodeId(node.id);
                await editorWriteRef.current;
                message.success("视频已发送到画布");
            } catch (error) {
                console.error("Send director video to canvas failed:", error);
                message.error("视频发送到画布失败");
            } finally {
                hideLoading();
            }
        },
        [message],
    );

    const downloadNodeImage = useCallback(async (node: CanvasNodeData) => {
        if ((!isCanvasImageNodeType(node.type) && node.type !== CanvasNodeType.Video && node.type !== CanvasNodeType.VideoCompose && node.type !== CanvasNodeType.Audio) || !node.metadata?.content) return;
        try {
            const useOriginal = node.type === CanvasNodeType.Audio && Boolean(node.metadata.downloadStorageKey || node.metadata.downloadUrl);
            const url = await resolveMediaUrl(useOriginal ? node.metadata.downloadStorageKey : node.metadata.storageKey, useOriginal ? node.metadata.downloadUrl || "" : node.metadata.content);
            const isVideo = node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose;
            const filename = `canvas-${node.type}-${node.id}.${isVideo ? "mp4" : node.type === CanvasNodeType.Audio ? audioExtension(useOriginal ? node.metadata.downloadMimeType : node.metadata.mimeType) : imageExtension(node.metadata.content)}`;
            if (isVideo) {
                const link = document.createElement("a");
                link.href = url;
                link.download = filename;
                link.rel = "noopener";
                document.body.appendChild(link);
                link.click();
                link.remove();
            } else {
                saveAs(await downloadRemoteMedia(url), filename);
            }
        } catch (error) {
            message.error(getErrorMessage(error, "媒体下载失败"));
        }
    }, [message]);

    const downloadNodeSubtitle = useCallback(async (node: CanvasNodeData) => {
        try {
            saveAs(await downloadAudioSubtitle(node.metadata?.subtitleStorageKey, node.metadata?.subtitleUrl), `canvas-audio-${node.id}-subtitles.json`);
        } catch (error) { message.error(getErrorMessage(error, "字幕下载失败")); }
    }, [message]);

    const disconnectNodeReference = useCallback((fromNodeId: string, toNodeId: string) => {
        setConnections((prev) => prev.filter((connection) => connection.fromNodeId !== fromNodeId || connection.toNodeId !== toNodeId));
        setNodes((prev) =>
            prev.map((node) => {
                if (node.type !== CanvasNodeType.VideoCompose || node.id !== toNodeId) return node;
                const order = (node.metadata?.composeSourceOrder || []).filter((id) => id !== fromNodeId);
                return { ...node, metadata: { ...node.metadata, composeSourceIds: order, composeSourceOrder: order } };
            }),
        );
    }, []);

    const startNodeReferenceSelection = useCallback((nodeId: string) => {
        setReferencePickerNodeId(nodeId);
        setSelectedNodeIds(new Set([nodeId]));
        setSelectedConnectionId(null);
        setContextMenu(null);
        setToolbarNodeId(null);
        setDialogNodeId(null);
    }, []);

    const exitNodeReferenceSelection = useCallback(() => {
        if (!referencePickerNodeId) return;
        setSelectedNodeIds(new Set([referencePickerNodeId]));
        setDialogNodeId(referencePickerNodeId);
        setReferencePickerNodeId(null);
    }, [referencePickerNodeId]);

    const selectNodeReference = useCallback(
        (fromNodeId: string) => {
            if (!referencePickerNodeId || referenceConnectedNodeIds.has(fromNodeId)) return;
            const source = nodesRef.current.find((node) => node.id === fromNodeId);
            if (!source || !isCanvasReferenceNode(source)) return;
            setConnections((prev) => [...prev, { id: nanoid(), fromNodeId, toNodeId: referencePickerNodeId }]);
        },
        [referenceConnectedNodeIds, referencePickerNodeId],
    );

    useEffect(() => {
        if (!referencePickerNodeId) return;
        const exit = (event: KeyboardEvent) => {
            if (event.key !== "Escape") return;
            event.preventDefault();
            event.stopImmediatePropagation();
            exitNodeReferenceSelection();
        };
        window.addEventListener("keydown", exit, true);
        return () => window.removeEventListener("keydown", exit, true);
    }, [exitNodeReferenceSelection, referencePickerNodeId]);

    const captureVideoNodeFrame = useCallback(
        async (nodeId: string, position: VideoFramePosition) => {
            if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
            setContextMenu(null);
            const node = nodesRef.current.find((item) => item.id === nodeId);
            const video = containerRef.current?.querySelector<HTMLVideoElement>(`[data-node-id="${CSS.escape(nodeId)}"] video`);
            if (!isCanvasVideoNode(node) || !node.metadata?.content || (position === "current" && !video)) return message.error("无法截取该画面，请重试");
            try {
                const mediaUrl = video?.readyState ? "" : await resolveMediaUrl(node.metadata.storageKey, node.metadata.content);
                const blob = await captureVideoFrame(mediaUrl, position, video?.currentTime ?? 0, video);
                const image = await uploadImage(blob);
                const size = fitNodeSize(image.width, image.height, VIDEO_NODE_MAX_WIDTH, VIDEO_NODE_MAX_HEIGHT);
                const id = nanoid();
                const x = node.position.x + node.width + 96;
                let y = node.position.y + node.height / 2 - size.height / 2;
                while (nodesRef.current.some((item) => item.id !== node.id && item.position.x < x + size.width && item.position.x + item.width > x && item.position.y < y + size.height && item.position.y + item.height > y)) y += size.height + 24;
                const frameName = position === "first" ? "首帧" : position === "last" ? "尾帧" : "当前帧";
                const child: CanvasNodeData = {
                    id,
                    type: CanvasNodeType.Image,
                    title: `${node.title || "视频"} ${frameName}`,
                    position: { x, y },
                    ...size,
                    metadata: imageMetadata(image),
                };
                setNodes((prev) => [...prev, child]);
                setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: node.id, toNodeId: id }]);
                setSelectedNodeIds(new Set([id]));
                setSelectedConnectionId(null);
                setDialogNodeId(id);
                await editorWriteRef.current;
                message.success("已生成图片节点");
            } catch {
                message.error("无法截取该画面，请重试");
            }
        },
        [message],
    );

    const extractAudioFromVideo = useCallback(
        async (node: CanvasNodeData) => {
            const mediaSource = resolveCanvasVideoAudioSource(nodesRef.current.find((item) => item.id === node.id), nodesRef.current);
            if (!mediaSource) return message.error("该节点没有可分离音频的视频");
            const source = mediaSource.node;
            const session = useUserStore.getState();
            if (!session.token || !session.user?.id) { session.requestLogin(); return; }
            const epoch = editorEpochRef.current;
            const isCurrent = () => {
                const current = useUserStore.getState();
                return current.token === session.token && current.user?.id === session.user?.id && current.sessionId === session.sessionId && current.sessionVersion === session.sessionVersion && editorEpochRef.current === epoch;
            };
            const hideLoading = message.loading("正在分离音频...", 0);
            try {
                const extracted = await extractAudioWavFromMedia(mediaSource.storageKey, mediaSource.url);
                if (!isCurrent()) return;
                const uploaded = await uploadMediaFile(extracted.blob, "extracted-audio");
                if (!isCurrent() || !nodesRef.current.some((item) => item.id === source.id)) return;
                const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
                const id = nanoid();
                const x = source.position.x + source.width + 96;
                let y = source.position.y + source.height / 2 - spec.height / 2;
                while (nodesRef.current.some((item) => item.id !== source.id && item.position.x < x + spec.width && item.position.x + item.width > x && item.position.y < y + spec.height && item.position.y + item.height > y)) y += spec.height + 24;
                setNodes((prev) => [
                    ...prev,
                    {
                        id,
                        type: CanvasNodeType.Audio,
                        title: `${source.title || "视频"} 音频`,
                        position: { x, y },
                        width: spec.width,
                        height: spec.height,
                        metadata: { content: uploaded.url, storageKey: uploaded.storageKey, status: NODE_STATUS_SUCCESS, bytes: uploaded.bytes, mimeType: extracted.mimeType, durationMs: extracted.durationMs },
                    },
                ]);
                setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: source.id, toNodeId: id }]);
                setSelectedNodeIds(new Set([id]));
                setSelectedConnectionId(null);
                await editorWriteRef.current;
                if (!isCurrent()) return;
                message.success("已分离音频");
            } catch (error) {
                if (!isCurrent()) return;
                message.error(getErrorMessage(error, "分离音频失败"));
            } finally {
                hideLoading();
            }
        },
        [message],
    );

    const confirmTrimAudio = useCallback(
        async (startSeconds: number, endSeconds: number) => {
            const source = nodesRef.current.find((item) => item.id === trimAudioNodeId);
            if (!source?.metadata?.content || source.type !== CanvasNodeType.Audio) return;
            setTrimAudioSubmitting(true);
            try {
                const mediaUrl = await resolveMediaUrl(source.metadata.storageKey, source.metadata.content);
                const trimmed = await trimAudioWav(mediaUrl, startSeconds, endSeconds);
                const uploaded = await uploadMediaFile(trimmed.blob, "trimmed-audio");
                const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
                const id = nanoid();
                const x = source.position.x + source.width + 96;
                let y = source.position.y;
                while (nodesRef.current.some((item) => item.id !== source.id && item.position.x < x + spec.width && item.position.x + item.width > x && item.position.y < y + spec.height && item.position.y + item.height > y)) y += spec.height + 24;
                setNodes((prev) => [
                    ...prev,
                    {
                        id,
                        type: CanvasNodeType.Audio,
                        title: `${source.title || "音频"} 截取`,
                        position: { x, y },
                        width: spec.width,
                        height: spec.height,
                        metadata: { content: uploaded.url, storageKey: uploaded.storageKey, status: NODE_STATUS_SUCCESS, bytes: uploaded.bytes, mimeType: trimmed.mimeType, durationMs: trimmed.durationMs },
                    },
                ]);
                setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: source.id, toNodeId: id }]);
                setSelectedNodeIds(new Set([id]));
                setSelectedConnectionId(null);
                setTrimAudioNodeId(null);
                await editorWriteRef.current;
                message.success("已截取音频");
            } catch (error) {
                message.error(getErrorMessage(error, "截取音频失败"));
            } finally {
                setTrimAudioSubmitting(false);
            }
        },
        [message, trimAudioNodeId],
    );

    const uploadNodeMediaToCloud = useCallback(
        async (node: CanvasNodeData) => {
            if (
                (node.type !== CanvasNodeType.Video && node.type !== CanvasNodeType.VideoCompose && node.type !== CanvasNodeType.Audio) ||
                !node.metadata?.content ||
                node.metadata.storageKey?.startsWith("server:") ||
                uploadingMediaNodeIdsRef.current.has(node.id)
            )
                return;
            uploadingMediaNodeIdsRef.current.add(node.id);
            const isAudio = node.type === CanvasNodeType.Audio;
            const mediaName = isAudio ? "音频" : "视频";
            const hideLoading = message.loading(`正在上传${mediaName}至云存储...`, 0);
            try {
                const mediaUrl = await resolveMediaUrl(node.metadata.storageKey, node.metadata.content);
                const filename = `canvas-${node.type}-${node.id}.${isAudio ? audioExtension(node.metadata.mimeType) : "mp4"}`;
                const uploaded = await uploadRemoteMediaToServer(mediaUrl, filename);
                setNodes((nodes) =>
                    nodes.map((item) =>
                        item.id === node.id
                            ? {
                                  ...item,
                                  metadata: {
                                      ...item.metadata,
                                      content: uploaded.url,
                                      storageKey: uploaded.storageKey,
                                      bytes: uploaded.bytes,
                                      mimeType: uploaded.mimeType,
                                      naturalWidth: uploaded.width || item.metadata?.naturalWidth,
                                      naturalHeight: uploaded.height || item.metadata?.naturalHeight,
                                  },
                              }
                            : item,
                    ),
                );
                await editorWriteRef.current;
                message.success(`${mediaName}已上传至云存储`);
            } catch (error) {
                const errorMessage = error instanceof Error ? error.message : "";
                if (errorMessage.includes("服务端对象存储未启用") || errorMessage.includes("用户对象存储配置不完整")) {
                    message.error("未添加云存储");
                } else {
                    message.error(getErrorMessage(errorMessage, `${mediaName}上传失败`));
                }
            } finally {
                hideLoading();
                uploadingMediaNodeIdsRef.current.delete(node.id);
            }
        },
        [message],
    );

    const uploadNodeImageToCloud = useCallback(
        async (node: CanvasNodeData) => {
            if (!isCanvasImageNodeType(node.type) || !node.metadata?.content || node.metadata.storageKey?.startsWith("server:") || uploadingImageNodeIdsRef.current.has(node.id)) return;
            uploadingImageNodeIdsRef.current.add(node.id);
            const hideLoading = message.loading("正在上传图片至云存储...", 0);
            try {
                const imageUrl = await resolveImageUrl(node.metadata.storageKey, node.metadata.content);
                const uploaded = await uploadRemoteImageToServer(imageUrl, "canvas-image-" + node.id + ".png");
                setNodes((nodes) =>
                    nodes.map((item) =>
                        item.id === node.id
                            ? {
                                  ...item,
                                  metadata: {
                                      ...item.metadata,
                                      content: uploaded.url,
                                      storageKey: uploaded.storageKey,
                                      bytes: uploaded.bytes,
                                      mimeType: uploaded.mimeType,
                                      naturalWidth: uploaded.width || item.metadata?.naturalWidth,
                                      naturalHeight: uploaded.height || item.metadata?.naturalHeight,
                                  },
                              }
                            : item,
                    ),
                );
                setChatSessions((sessions) =>
                    syncAssistantReferences(sessions, [
                        {
                            ...node,
                            metadata: {
                                ...node.metadata,
                                content: uploaded.url,
                                storageKey: uploaded.storageKey,
                                mimeType: uploaded.mimeType,
                            },
                        },
                    ]),
                );
                await editorWriteRef.current;
                message.success("图片已上传至云存储");
            } catch (error) {
                const errorMessage = error instanceof Error ? error.message : "";
                if (errorMessage.includes("服务端对象存储未启用") || errorMessage.includes("用户对象存储配置不完整")) {
                    message.error("未添加云存储");
                } else {
                    message.error(getErrorMessage(errorMessage, "图片上传失败"));
                }
            } finally {
                hideLoading();
                uploadingImageNodeIdsRef.current.delete(node.id);
            }
        },
        [message],
    );

    const saveNodeAsset = useCallback(
        async (node: CanvasNodeData) => {
            try {
            if (node.type === CanvasNodeType.Text) {
                const content = node.metadata?.content?.trim();
                if (!content) return message.error("没有可保存的文本");
                await addAsset({ kind: "text", title: node.metadata?.prompt?.slice(0, 24) || "画布文本", coverUrl: "", tags: [], source: "Canvas", data: { content }, metadata: { source: "canvas", nodeId: node.id } });
                message.success("已加入我的素材");
                return;
            }
            if (node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose || node.type === CanvasNodeType.Audio) {
                const isAudio = node.type === CanvasNodeType.Audio;
                if (!node.metadata?.content) return message.error(isAudio ? "没有可保存的音频" : "没有可保存的视频");
                await addAsset({
                    kind: isAudio ? "audio" : "video",
                    title: node.metadata?.prompt?.slice(0, 24) || (isAudio ? "画布音频" : "画布视频"),
                    coverUrl: "",
                    tags: [],
                    source: "Canvas",
                    data: isAudio
                        ? { url: node.metadata.content, storageKey: node.metadata.storageKey, bytes: node.metadata.bytes || 0, mimeType: node.metadata.mimeType || "audio/mpeg", durationMs: node.metadata.durationMs, originalDurationMs: node.metadata.originalDurationMs, subtitleStorageKey: node.metadata.subtitleStorageKey, subtitleUrl: node.metadata.subtitleUrl, downloadStorageKey: node.metadata.downloadStorageKey, downloadUrl: node.metadata.downloadUrl, downloadMimeType: node.metadata.downloadMimeType }
                        : { url: node.metadata.content, storageKey: node.metadata.storageKey, width: node.width, height: node.height, bytes: node.metadata.bytes || 0, mimeType: node.metadata.mimeType || "video/mp4" },
                    metadata: { source: "canvas", nodeId: node.id, prompt: node.metadata?.prompt, ...(isAudio ? { seedAudio: node.metadata.seedAudio, audioInstructions: node.metadata.audioInstructions, model: node.metadata.model } : {}) },
                });
                message.success("已加入我的素材");
                return;
            }
            if (!isCanvasImageNodeType(node.type)) return message.error("该节点不支持上传到素材");
            if (!node.metadata?.content) return message.error("没有可保存的图片");
            const dataUrl = node.metadata.storageKey ? "" : node.metadata.content;
            await addAsset({
                kind: "image",
                title: node.metadata?.prompt?.slice(0, 24) || "画布图片",
                coverUrl: node.metadata.content,
                tags: [],
                source: "Canvas",
                data: {
                    dataUrl,
                    storageKey: node.metadata.storageKey,
                    width: node.metadata.naturalWidth || node.width,
                    height: node.metadata.naturalHeight || node.height,
                    bytes: node.metadata.bytes || getDataUrlByteSize(dataUrl),
                    mimeType: node.metadata.mimeType || "image/png",
                },
                metadata: { source: "canvas", nodeId: node.id, prompt: node.metadata?.prompt },
            });
            message.success("已加入我的素材");
            } catch (error) { message.error(getErrorMessage(error, "加入素材失败")); }
        },
        [addAsset, message],
    );

    const createImageReversePromptNodes = useCallback(
        (node: CanvasNodeData) => {
            if (!isCanvasImageNodeType(node.type) || !node.metadata?.content) {
                message.warning("图片节点为空，无法反推提示词");
                return;
            }

            const gap = 96;
            const textSpec = NODE_DEFAULT_SIZE[CanvasNodeType.Text];
            const configSpec = NODE_DEFAULT_SIZE[CanvasNodeType.Config];
            const centerY = node.position.y + node.height / 2;
            const textNode = {
                ...createCanvasNode(CanvasNodeType.Text, { x: node.position.x + node.width + gap + textSpec.width / 2, y: centerY }, { content: IMAGE_PROMPT_REVERSE_PRESET, prompt: IMAGE_PROMPT_REVERSE_PRESET, status: NODE_STATUS_SUCCESS, fontSize: 14 }),
                title: "反推提示词",
            };
            const configNode = {
                ...createCanvasNode(
                    CanvasNodeType.Config,
                    { x: textNode.position.x + textNode.width + gap + configSpec.width / 2, y: centerY },
                    {
                        generationMode: "text",
                        model: effectiveConfig.textModel || effectiveConfig.model || defaultConfig.textModel,
                        count: 1,
                        composerContent: `参考图片：@[node:${node.id}]\n任务说明：@[node:${textNode.id}]`,
                    },
                ),
                title: "反推提示词配置",
            };

            setNodes((prev) => [...prev, textNode, configNode]);
            setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: node.id, toNodeId: configNode.id }, { id: nanoid(), fromNodeId: textNode.id, toNodeId: configNode.id }]);
            setSelectedNodeIds(new Set([configNode.id]));
            setSelectedConnectionId(null);
            setDialogNodeId(configNode.id);
            setContextMenu(null);
        },
        [effectiveConfig.model, effectiveConfig.textModel, message],
    );

    const cropImageNode = useCallback(async (node: CanvasNodeData, crop: CanvasImageCropRect) => {
        if (!node.metadata?.content) return;
        const cropped = await cropDataUrl(node.metadata.content, crop);
        const image = await uploadImage(cropped);
        const width = Math.min(node.width, Math.max(220, image.width));
        const childId = nanoid();
        const child: CanvasNodeData = {
            id: childId,
            type: CanvasNodeType.Image,
            title: "Cropped Image",
            position: { x: node.position.x + node.width + 96, y: node.position.y },
            width,
            height: width * (image.height / image.width),
            metadata: {
                ...imageMetadata(image),
                prompt: node.metadata?.prompt,
            },
        };
        setNodes((prev) => [...prev, child]);
        setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: node.id, toNodeId: childId }]);
        setSelectedNodeIds(new Set([childId]));
        setDialogNodeId(childId);
        setCropNodeId(null);
    }, []);

    const mutateImageOperation = useCallback((mutation: (project: CanvasProject) => Promise<ImageOperationResult>) => {
        const epoch = editorEpochRef.current;
        const sessionVersion = useUserStore.getState().sessionVersion;
        editorPendingRef.current += 1;
        const operation = editorWriteRef.current.then(async () => {
            const project = await useCanvasStore.getState().flushProjectSave(projectId);
            if (!project || resolvingDraftRef.current) throw new Error("请先保存或加载最新画布");
            if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const result = await mutation(project);
            if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            if (result.project) {
                const applied = useCanvasStore.getState().applyAgentProject(result.project);
                if (applied) {
                    const visible = visibleProject(applied);
                    nodesRef.current = visible.nodes;
                    connectionsRef.current = visible.connections;
                    setLocalNodes(visible.nodes);
                    setLocalConnections(visible.connections);
                }
            }
            setImageOperations((items) => [result.operation, ...items.filter((item) => item.id !== result.operation.id)]);
            return result;
        });
        editorWriteRef.current = operation.then(() => undefined, () => undefined);
        void operation.then(() => { editorPendingRef.current -= 1; }, () => { editorPendingRef.current -= 1; });
        return operation;
    }, [projectId, visibleProject]);

    const submitImageOperation = useCallback(async (node: CanvasNodeData, parameters: ImageOperationParameters, model = "", blobs: Array<{ role: ImageOperationInput["role"]; blob: Blob }> = []) => {
        useUserStore.getState().requireLogin();
        const epoch = editorEpochRef.current;
        const sessionVersion = useUserStore.getState().sessionVersion;
        let sourceStorageKey = node.metadata?.storageKey;
        const sourceContent = node.metadata?.content;
        if (!sourceContent) throw new Error("源图片为空");
        if (!sourceStorageKey?.startsWith("server:")) {
            const uploaded = await uploadImage(await resolveImageSource(sourceStorageKey, sourceContent));
            if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            await commitEditorPatch((project) => {
                const current = project.nodes.find((item) => item.id === node.id);
                if (current?.metadata?.content !== sourceContent || current.metadata.storageKey !== sourceStorageKey) throw new Error("源图片已变化，请重新打开工具");
                return { nodes: project.nodes.map((item) => item.id === node.id ? { ...item, metadata: { ...item.metadata, ...imageMetadata(uploaded) } } : item) };
            });
            sourceStorageKey = uploaded.storageKey;
        }
        const inputs: ImageOperationInput[] = [];
        for (const input of blobs) {
            if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const uploaded = await uploadImage(input.blob);
            inputs.push({ role: input.role, storageKey: uploaded.storageKey, width: uploaded.width, height: uploaded.height, mimeType: uploaded.mimeType });
        }
        if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
        const frozenKey = sourceStorageKey;
        const result = await mutateImageOperation((project) => createImageOperation({ ...parameters, projectId, expectedFlowRevision: project.flowRevision ?? 0, sourceNodeId: node.id, sourceStorageKey: frozenKey!, inputs, model }));
        setSelectedNodeIds(new Set(result.operation.resultNodeIds));
        setSelectedConnectionId(null);
        setDialogNodeId(null);
        return result;
    }, [commitEditorPatch, mutateImageOperation, projectId]);

    const splitImageNode = useCallback(async (node: CanvasNodeData, params: CanvasImageSplitParams, options: CanvasImageSplitOptions, retry?: ImageOperation) => {
        const epoch = editorEpochRef.current;
        const sessionVersion = useUserStore.getState().sessionVersion;
        const assertCurrent = () => {
            if (epoch !== editorEpochRef.current || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
        };
        const created = retry ? await mutateImageOperation((project) => retryImageOperation(retry.id, project.flowRevision ?? 0)) : await submitImageOperation(node, { kind: "grid_split", parameters: params });
        let completed = false;
        try {
            const source = created.operation.spec.source;
            const pieces = await splitDataUrl(await resolveImageSource(source.storageKey), params);
            const results: Array<{ storageKey: string; cellIndex: number }> = [];
            // Bounded batches avoid 144 simultaneous private uploads.
            for (let index = 0; index < pieces.length; index += 3) {
                assertCurrent();
                const batch = await Promise.allSettled(pieces.slice(index, index + 3).map(async (piece) => ({ storageKey: (await uploadImage(piece.blob)).storageKey, cellIndex: piece.cellIndex })));
                for (const entry of batch) if (entry.status === "fulfilled") results.push(entry.value);
                const failed = batch.find((entry) => entry.status === "rejected");
                if (failed?.status === "rejected") throw failed.reason;
            }
            assertCurrent();
            const confirmed = await mutateImageOperation((project) => completeLocalImageOperation(created.operation.id, { expectedFlowRevision: project.flowRevision ?? 0, outcome: "completed", results }));
            completed = true;
            const ids = confirmed.operation.resultNodeIds;
            setSelectedNodeIds(new Set(ids));
            setSelectedConnectionId(null);
            setSplitNodeId(null);
            if (options.group && ids.length > 1) {
                createGroupFromSelection(ids, true);
                await editorWriteRef.current;
            }
            if (options.enhance) {
                const model = effectiveConfig.imageModel;
                if (!model) throw new Error("切片已保存，请先设置默认图片模型再提交高清增强");
                const failures: string[] = [];
                for (const id of ids) {
                    assertCurrent();
                    const piece = nodesRef.current.find((item) => item.id === id);
                    if (!piece) continue;
                    try { await submitImageOperation(piece, { kind: "enhance", parameters: {} }, model); }
                    catch (error) { failures.push(getErrorMessage(error, "高清增强任务创建失败")); }
                }
                if (failures.length) throw new Error(`切片已保存，${failures.length} 项高清增强提交失败：${failures[0]}`);
            }
            message.success(`已保存 ${ids.length} 个切片${options.enhance ? "并提交独立高清增强任务" : ""}`);
        } catch (error) {
            if (!completed && epoch === editorEpochRef.current && sessionVersion === useUserStore.getState().sessionVersion) {
                try { await mutateImageOperation((project) => completeLocalImageOperation(created.operation.id, { expectedFlowRevision: project.flowRevision ?? 0, outcome: "failed", results: [], errorMessage: getErrorMessage(error, "切分失败") })); }
                catch { /* Keep the confirmed operation queryable if reporting the failure also fails. */ }
            }
            throw error;
        }
    }, [createGroupFromSelection, effectiveConfig.imageModel, message, mutateImageOperation, submitImageOperation]);

    const maskEditImageNode = useCallback(async (node: CanvasNodeData, payload: { parameters: ImageElementEdit; model: string; sourcePng: Blob; mask: Blob }) => {
        await submitImageOperation(node, { kind: "element_edit", parameters: payload.parameters }, payload.model, [{ role: "source_png", blob: payload.sourcePng }, { role: "mask", blob: payload.mask }]);
        setMaskEditNodeId(null);
    }, [submitImageOperation]);

    const upscaleImageNode = useCallback(
        async (node: CanvasNodeData, params: CanvasImageUpscaleParams) => {
            if (!node.metadata?.content) return;
            setUpscaleNodeId(null);
            const hideLoading = message.loading("正在放大图片...", 0);
            try {
                const upscaled = await upscaleDataUrl(node.metadata.content, params);
                const image = await uploadImage(upscaled);
                const size = fitNodeSize(image.width, image.height);
                const childId = nanoid();
                const child: CanvasNodeData = {
                    id: childId,
                    type: CanvasNodeType.Image,
                    title: "Upscaled Image",
                    position: { x: node.position.x + node.width + 96, y: node.position.y },
                    width: size.width,
                    height: size.height,
                    metadata: {
                        ...imageMetadata(image),
                        prompt: node.metadata?.prompt,
                    },
                };
                setNodes((prev) => [...prev, child]);
                setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: node.id, toNodeId: childId }]);
                setSelectedNodeIds(new Set([childId]));
                setDialogNodeId(childId);
            } catch (error) {
                message.error(getErrorMessage(error, "图片放大失败"));
            } finally {
                hideLoading();
            }
        },
        [message],
    );

    const generateAngleNode = useCallback(async (node: CanvasNodeData, parameters: ImageCamera, model: string) => {
        await submitImageOperation(node, { kind: "camera_reframe", parameters }, model);
        setAngleNodeId(null);
    }, [submitImageOperation]);

    const retryAdvancedImageOperation = useCallback(async (operation: ImageOperation) => {
        if (operation.kind === "grid_split") {
            const source = nodesRef.current.find((node) => node.id === operation.sourceNodeId);
            if (!source) throw new Error("来源节点已删除，无法重新切分");
            await splitImageNode(source, operation.spec.parameters as CanvasImageSplitParams, { enhance: false, group: false }, operation);
        } else {
            const result = await mutateImageOperation((project) => retryImageOperation(operation.id, project.flowRevision ?? 0));
            setSelectedNodeIds(new Set(result.operation.resultNodeIds));
            setSelectedConnectionId(null);
            setDialogNodeId(null);
        }
    }, [mutateImageOperation, splitImageNode]);

    const imageEditorOpen = Boolean(angleNodeId || lightingNodeId || nineGridNodeId);
    useEffect(() => {
        if (!imageEditorOpen) return;
        let cancelled = false;
        void listImageOperationModels().then((models) => { if (!cancelled) setImageOperationModels(models); }).catch((error) => {
            if (!cancelled) { setImageOperationModels([]); message.error(getErrorMessage(error, "读取图片操作模型失败")); }
        });
        return () => { cancelled = true; };
    }, [imageEditorOpen, message, userId]);

    const hasPendingImageOperations = nodes.some((node) => node.metadata?.status === "loading" && node.metadata.imageOperation?.id && node.metadata.imageOperation.execution === "image-edit")
        || imageOperations.some((operation) => operation.execution === "image-edit" && (operation.status === "queued" || operation.status === "processing"));
    const hasOpenImageOperations = nodes.some((node) => node.id === operationsNodeId && isCanvasImageNodeType(node.type));

    useEffect(() => {
        if (!projectLoaded || !userId || (!hasPendingImageOperations && !hasOpenImageOperations)) return;
        let cancelled = false;
        let timer: number;
        const sessionVersion = useUserStore.getState().sessionVersion;
        const refresh = async () => {
            if (cancelled || sessionVersion !== useUserStore.getState().sessionVersion) return;
            try {
                const operations = await listImageOperations(projectId);
                const found = new Set(operations.map((operation) => operation.id));
                const missing = [...new Set(nodesRef.current.flatMap((node) => node.metadata?.imageOperation?.id && node.metadata.status === "loading" && !found.has(node.metadata.imageOperation.id) ? [node.metadata.imageOperation.id] : []))];
                for (const id of missing) operations.push(await getImageOperation(id));
                if (cancelled || sessionVersion !== useUserStore.getState().sessionVersion) return;
                setImageOperations(operations);
                setImageOperationError("");
                const before = nodesRef.current;
                if (projectImageOperations(before, operations) !== before) await commitEditorPatch((project) => ({ nodes: projectImageOperations(project.nodes, operations) }));
            } catch (error) {
                if (!cancelled && sessionVersion === useUserStore.getState().sessionVersion) setImageOperationError(getErrorMessage(error, "读取图片操作失败，保留原任务状态"));
            } finally {
                if (!cancelled && hasPendingImageOperations && sessionVersion === useUserStore.getState().sessionVersion) timer = window.setTimeout(refresh, 3000);
            }
        };
        void refresh();
        return () => { cancelled = true; clearTimeout(timer); };
    }, [commitEditorPatch, hasOpenImageOperations, hasPendingImageOperations, operationsNodeId, projectId, projectLoaded, userId, userToken]);

    const handleFontSizeChange = useCallback((nodeId: string, fontSize: number) => {
        setNodes((prev) => prev.map((node) => (node.id === nodeId ? { ...node, metadata: { ...node.metadata, fontSize } } : node)));
    }, []);

    const handleUploadRequest = useCallback((nodeId?: string, position?: Position) => {
        uploadTargetRef.current = { nodeId, position };
        imageInputRef.current?.click();
    }, []);

    const handleImageInputChange = useCallback(
        async (event: ReactChangeEvent<HTMLInputElement>) => {
            const file = event.target.files?.[0];
            const target = uploadTargetRef.current;
            if (!file || (!file.type.startsWith("image/") && !file.type.startsWith("video/") && !isAudioFile(file))) return;
            const targetNode = target?.nodeId ? nodesRef.current.find((node) => node.id === target.nodeId) : null;
            if (isPanoramaNodeType(targetNode?.type) && !file.type.startsWith("image/")) {
                message.warning("全景图节点仅支持上传图片作为参考");
                uploadTargetRef.current = null;
                event.target.value = "";
                return;
            }

            if (target?.nodeId) {
                const hideLoading = message.loading(isAudioFile(file) ? "正在上传音频..." : file.type.startsWith("video/") ? "正在上传视频..." : "正在上传图片...", 0);
                try {
                    if (isAudioFile(file)) {
                        const audio = await uploadMediaFile(file, "audio");
                        const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
                        setNodes((prev) =>
                            prev.map((node) =>
                                node.id === target.nodeId
                                    ? {
                                          ...node,
                                          type: CanvasNodeType.Audio,
                                          title: file.name,
                                          position: { x: node.position.x + node.width / 2 - spec.width / 2, y: node.position.y + node.height / 2 - spec.height / 2 },
                                          width: spec.width,
                                          height: spec.height,
                                          metadata: { ...node.metadata, ...audioMetadata(audio), errorDetails: undefined },
                                      }
                                    : node,
                            ),
                        );
                        setSelectedNodeIds(new Set([target.nodeId]));
                        setSelectedConnectionId(null);
                    } else if (file.type.startsWith("video/")) {
                        const video = await uploadMediaFile(file, "video");
                        const nextSize = fitNodeSize(video.width || 1280, video.height || 720, VIDEO_NODE_MAX_WIDTH, VIDEO_NODE_MAX_HEIGHT);
                        setNodes((prev) =>
                            prev.map((node) =>
                                node.id === target.nodeId
                                    ? {
                                          ...node,
                                          type: CanvasNodeType.Video,
                                          title: file.name,
                                          position: { x: node.position.x + node.width / 2 - nextSize.width / 2, y: node.position.y + node.height / 2 - nextSize.height / 2 },
                                          width: nextSize.width,
                                          height: nextSize.height,
                                          metadata: { ...node.metadata, ...videoMetadata(video), errorDetails: undefined },
                                      }
                                    : node,
                            ),
                        );
                        setSelectedNodeIds(new Set([target.nodeId]));
                        setSelectedConnectionId(null);
                        setDialogNodeId(target.nodeId);
                    } else {
                        const image = await uploadImage(file);
                        const size = fitNodeSize(image.width, image.height);
                        setNodes((prev) =>
                            prev.map((node) => {
                                if (node.id !== target.nodeId) return node;
                                const isPanorama = isPanoramaNodeType(node.type);
                                const nextSize = isPanorama ? PANORAMA_NODE_SIZE : size;
                                return {
                                    ...node,
                                    type: isPanorama ? CanvasNodeType.Panorama : CanvasNodeType.Image,
                                    title: isPanorama ? node.title : file.name,
                                    position: isPanorama ? { x: node.position.x + node.width / 2 - nextSize.width / 2, y: node.position.y + node.height / 2 - nextSize.height / 2 } : node.position,
                                    width: nextSize.width,
                                    height: nextSize.height,
                                    metadata: {
                                        ...node.metadata,
                                        ...imageMetadata(image),
                                        errorDetails: undefined,
                                        freeResize: false,
                                        isBatchRoot: undefined,
                                        batchRootId: undefined,
                                        batchChildIds: undefined,
                                        batchUsesReferenceImages: undefined,
                                        generationType: undefined,
                                        model: isPanorama ? node.metadata?.model : undefined,
                                        size: isPanorama ? PANORAMA_IMAGE_SIZE : undefined,
                                        quality: isPanorama ? node.metadata?.quality : undefined,
                                        count: isPanorama ? node.metadata?.count : undefined,
                                        references: undefined,
                                        primaryImageId: undefined,
                                        imageBatchExpanded: undefined,
                                        imageTaskId: undefined,
                                        imageTaskResultId: undefined,
                                        panoramaSourcePrompt: isPanorama ? node.metadata?.panoramaSourcePrompt : undefined,
                                        panoramaFinalPrompt: undefined,
                                        panoramaProjection: undefined,
                                    },
                                };
                            }),
                        );
                        setSelectedNodeIds(new Set([target.nodeId]));
                        setSelectedConnectionId(null);
                        setDialogNodeId(target.nodeId);
                    }
                } catch (error) {
                    console.error("Upload node file failed:", error);
                    message.error("上传失败");
                } finally {
                    hideLoading();
                }
            } else {
                const position = target?.position || screenToCanvas((containerRef.current?.getBoundingClientRect().left || 0) + size.width / 2, (containerRef.current?.getBoundingClientRect().top || 0) + size.height / 2);
                void (isAudioFile(file) ? createAudioFileNode(file, position) : file.type.startsWith("video/") ? createVideoFileNode(file, position) : createImageFileNode(file, position, true));
            }

            uploadTargetRef.current = null;
            event.target.value = "";
        },
        [createAudioFileNode, createImageFileNode, createVideoFileNode, screenToCanvas, size.height, size.width],
    );

    function insertAssetAt(payload: InsertAssetPayload, position?: Position, nodeId?: string) {
        const center = position || screenToCanvas((containerRef.current?.getBoundingClientRect().left || 0) + size.width / 2, (containerRef.current?.getBoundingClientRect().top || 0) + size.height / 2);
        if (payload.kind === "text") {
            createNode(CanvasNodeType.Text, position, payload.content, nodeId);
            return;
        }
        if (payload.kind === "video") {
            const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Video];
            const id = nodeId || `video-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
            const nextSize = fitNodeSize(payload.width || spec.width, payload.height || spec.height, VIDEO_NODE_MAX_WIDTH, VIDEO_NODE_MAX_HEIGHT);
            setNodes((prev) => [
                ...prev,
                {
                    id,
                    type: CanvasNodeType.Video,
                    title: payload.title,
                    position: { x: center.x - nextSize.width / 2, y: center.y - nextSize.height / 2 },
                    width: nextSize.width,
                    height: nextSize.height,
                    metadata: { content: payload.url, storageKey: payload.storageKey, status: NODE_STATUS_SUCCESS, naturalWidth: payload.width, naturalHeight: payload.height },
                },
            ]);
            setSelectedNodeIds(new Set([id]));
            setSelectedConnectionId(null);
            return;
        }
        if (payload.kind === "audio") {
            const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
            const id = nodeId || `audio-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
            setNodes((prev) => [
                ...prev,
                {
                    id,
                    type: CanvasNodeType.Audio,
                    title: payload.title,
                    position: { x: center.x - spec.width / 2, y: center.y - spec.height / 2 },
                    width: spec.width,
                    height: spec.height,
                    metadata: { content: payload.url, storageKey: payload.storageKey, status: NODE_STATUS_SUCCESS, bytes: payload.bytes, mimeType: payload.mimeType || "audio/mpeg", durationMs: payload.durationMs, originalDurationMs: payload.originalDurationMs, subtitleStorageKey: payload.subtitleStorageKey, subtitleUrl: payload.subtitleUrl, downloadStorageKey: payload.downloadStorageKey, downloadUrl: payload.downloadUrl, downloadMimeType: payload.downloadMimeType },
                },
            ]);
            setSelectedNodeIds(new Set([id]));
            setSelectedConnectionId(null);
            return;
        }
        return insertAssistantImage({ id: nodeId || `asset-${Date.now()}`, prompt: payload.title, dataUrl: payload.dataUrl, storageKey: payload.storageKey, width: payload.width, height: payload.height, bytes: payload.bytes, mimeType: payload.mimeType, source: payload.source }, position, nodeId);
    }

    const handleDrop = useCallback(
        (event: ReactDragEvent<HTMLDivElement>) => {
            event.preventDefault();
            const payload = draggedAssetPayloadRef.current;
            if (event.dataTransfer.getData(CANVAS_ASSET_DRAG_TYPE) && payload) {
                const position = screenToCanvas(event.clientX, event.clientY);
                void (async () => {
                    if (payload.kind === "image" && payload.storageKey) {
                        await insertAssetAt(payload, position);
                    } else if ((payload.kind === "video" || payload.kind === "audio") && payload.storageKey) {
                        await insertAssetAt(payload, position);
                    } else {
                        await insertAssetAt(payload, position);
                    }
                })().catch((error) => message.error(getErrorMessage(error, "读取素材失败")));
                return;
            }
            const files = Array.from(event.dataTransfer.files).filter((item) => item.type.startsWith("image/") || item.type.startsWith("video/") || isAudioFile(item));
            if (!files.length) return;
            const position = screenToCanvas(event.clientX, event.clientY);
            const columns = Math.min(files.length, 3);
            void Promise.all(
                files.map((file, index) => {
                    const column = index % columns;
                    const row = Math.floor(index / columns);
                    const nodePosition = { x: position.x + (column - (columns - 1) / 2) * 460, y: position.y + row * 340 };
                    return isAudioFile(file) ? createAudioFileNode(file, nodePosition) : file.type.startsWith("video/") ? createVideoFileNode(file, nodePosition) : createImageFileNode(file, nodePosition, files.length === 1);
                }),
            );
        },
        [createAudioFileNode, createImageFileNode, createVideoFileNode, insertAssetAt, message, screenToCanvas],
    );

    const pasteAssistantImage = useCallback(
        async (file: File) => {
            const position = screenToCanvas((containerRef.current?.getBoundingClientRect().left || 0) + size.width / 2, (containerRef.current?.getBoundingClientRect().top || 0) + size.height / 2);
            if (!await createImageFileNode(file, position)) return;
            await editorWriteRef.current;
            message.success("已从剪切板添加图片");
        },
        [createImageFileNode, message, screenToCanvas, size.height, size.width],
    );

    const handleAssistantSessionsChange = useCallback((sessions: CanvasAssistantSession[], activeId: string | null) => {
        setChatSessions(sessions);
        setActiveChatId(activeId);
    }, []);
    const handleAgentProjectSnapshot = useCallback(
        (snapshot: CanvasProject) => {
            if (snapshot.id !== projectId || useUserStore.getState().user?.id !== userId) return;
            const applied = useCanvasStore.getState().applyAgentProject(snapshot);
            if (!applied) return;
            applyingHistoryRef.current = true;
            const visible = visibleProject(applied);
            nodesRef.current = visible.nodes;
            connectionsRef.current = visible.connections;
            setLocalNodes(visible.nodes);
            setLocalConnections(visible.connections);
            setLocalAgentConfig(visible.agentConfig);
            queueMicrotask(() => {
                applyingHistoryRef.current = false;
            });
        },
        [projectId, userId, visibleProject],
    );

    const handleAgentConfigChange = useCallback(
        (patch: Partial<CanvasAgentConfig>) => {
            setAgentConfig((current) => ({ ...(current || resolvedAgentConfig), ...patch }));
        },
        [resolvedAgentConfig],
    );

    const startTitleEditing = useCallback(() => {
        titleRevisionRef.current = currentProject?.metadataRevision ?? 0;
        setTitleDraft(currentProject?.title || "未命名画布");
        setTitleEditing(true);
    }, [currentProject?.metadataRevision, currentProject?.title]);

    const finishTitleEditing = useCallback(async () => {
        if (titleSavingRef.current) return;
        titleSavingRef.current = true;
        try {
            const nextTitle = titleDraft.trim();
            if (nextTitle) await renameProject(projectId, nextTitle, titleRevisionRef.current);
            setTitleEditing(false);
        } catch (error) { message.error(getErrorMessage(error, "重命名失败")); }
        finally { titleSavingRef.current = false; }
    }, [message, projectId, renameProject, titleDraft]);

    const handleCanvasContextMenu = useCallback(
        (event: ReactMouseEvent) => {
            if ((event.target as HTMLElement).closest("[data-node-id]")) return;
            event.preventDefault();
            setContextMenu({ type: "canvas", x: event.clientX, y: event.clientY, position: screenToCanvas(event.clientX, event.clientY) });
        },
        [screenToCanvas],
    );

    const typedImageSubmissionsRef = useRef(new Set<string>());
    const canvasRunTokensRef = useRef(new Map<string, symbol>());
    const canvasSubmissionStatesRef = useRef(new Map<string, { submitted: boolean; sourceId: string; stopping?: Promise<boolean> }>());
    const beforeCanvasSubmission = async (nodeId: string, taskId: string) => {
        const state = canvasSubmissionStatesRef.current.get(taskId);
        if (await state?.stopping) throw new CanvasGenerationStoppedError();
        const node = nodesRef.current.find((item) => item.id === nodeId);
        if (!node || node.metadata?.generationStoppedAt || ![node.metadata?.imageTaskId, node.metadata?.videoTaskId].includes(taskId)) throw new CanvasGenerationStoppedError();
        if (state) state.submitted = true;
    };
    const stoppingGraphAudioRef = useRef(new Set<string>());
    const handleStopNode = async (node: CanvasNodeData) => {
        const current = nodesRef.current.find((item) => item.id === node.id);
        if (!current || current.metadata?.status !== NODE_STATUS_LOADING) return;
        if (graphVersion === 1 && (current.metadata?.audioTaskId || current.metadata?.imageTaskId || current.metadata?.videoTaskId)) {
            const session = useUserStore.getState();
            const epoch = editorEpochRef.current;
            const taskId = (current.metadata.audioTaskId || current.metadata.imageTaskId || current.metadata.videoTaskId)!;
            if (stoppingGraphAudioRef.current.has(taskId) || current.metadata.cancelRequestedAt) return;
            stoppingGraphAudioRef.current.add(taskId);
            const isCurrent = () => activeProjectIdRef.current === projectId && epoch === editorEpochRef.current &&
                session.sessionVersion === useUserStore.getState().sessionVersion;
            try {
                await stopCanvasGraphAudio(projectId, taskId);
                if (!isCurrent()) return;
                await useCanvasStore.getState().refreshRemoteProjects(projectId);
                if (isCurrent()) message.info("已记录停止意图；原任务状态仍以服务端确认为准");
            } catch (error) {
                if (isCurrent()) message.error(getErrorMessage(error, "停止意图尚未确认，请查询原任务"));
            } finally {
                stoppingGraphAudioRef.current.delete(taskId);
            }
            return;
        }
        const rootId = current.metadata?.batchRootId || current.id;
        const root = nodesRef.current.find((item) => item.id === rootId);
        const ids = new Set(current.metadata?.batchRootId ? [current.id] : [rootId, ...(root?.metadata?.batchChildIds || [])]);
        const targets = nodesRef.current.filter((item) => ids.has(item.id) && item.metadata?.status === NODE_STATUS_LOADING &&
            (isCanvasImageNodeType(item.type) || item.type === CanvasNodeType.Video || graphVersion === 1 && item.type === CanvasNodeType.Audio));
        const byTask = new Map(targets.map((item) => [item.metadata?.imageTaskId || canvasVideoTaskId(item.metadata) || item.id, item]));
        if (!byTask.size || [...byTask.keys()].some((id) => canvasSubmissionStatesRef.current.get(id)?.stopping)) return;
        const session = useUserStore.getState();
        const epoch = editorEpochRef.current;
        let decide!: (stopped: boolean) => void;
        const decision = new Promise<boolean>((resolve) => { decide = resolve; });
        const sources = new Set<string>();
        for (const [id, target] of byTask) {
            const state = canvasSubmissionStatesRef.current.get(id) || { submitted: true, sourceId: target.id };
            state.stopping = decision;
            canvasSubmissionStatesRef.current.set(id, state);
            sources.add(state.sourceId);
        }
        try {
            const stoppedAt = Date.now();
            const entries = [...byTask].map(([id, target]) => ({ video: target.type === CanvasNodeType.Video, log: stoppedCanvasGenerationLog(target, buildGenerationConfig(effectiveConfig, target, target.type === CanvasNodeType.Video ? "video" : "image"), projectId, stoppedAt, !canvasSubmissionStatesRef.current.get(id)!.submitted) }));
            const images = entries.filter((entry) => !entry.video).map((entry) => entry.log);
            const videos = entries.filter((entry) => entry.video).map((entry) => entry.log);
            if (images.length) {
                const saved = await saveImageGenerationLogs<typeof images[number]>(session.token, images);
                if (images.some((item) => !saved.data.some((entry) => (entry.id === item.id || item.task?.id && entry.task?.id === item.task.id) && entry.stoppedAt === stoppedAt))) throw new Error("图片历史未确认停止记录");
            }
            if (videos.length) {
                const saved = await saveVideoGenerationLogs<typeof videos[number]>(session.token, videos);
                if (videos.some((item) => !saved.data.some((entry) => (entry.id === item.id || item.task?.id && entry.task?.id === item.task.id) && entry.stoppedAt === stoppedAt))) throw new Error("视频历史未确认停止记录");
            }
            if (epoch !== editorEpochRef.current || session.sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const stopNodes = (previous: CanvasNodeData[]) => previous.map((item) => targets.some((target) => target.id === item.id && target.metadata?.startedAt === item.metadata?.startedAt)
                ? { ...item, metadata: { ...item.metadata, generationStoppedAt: stoppedAt, status: item.metadata?.status === NODE_STATUS_LOADING ? "idle" as const : item.metadata?.status, imageTaskPhase: undefined, imageTaskConfirmationStartedAt: undefined } }
                : sources.has(item.id) && item.metadata?.status === NODE_STATUS_LOADING && item.type === CanvasNodeType.Config ? { ...item, metadata: { ...item.metadata, status: "idle" as const } } : item);
            const savedProject = useCanvasStore.getState().openProject(projectId);
            if (!savedProject) throw new Error("画布不存在");
            await syncEditorWorkspace(canvasWorkspacePatch(savedProject, { ...savedProject, nodes: stopNodes(nodesRef.current) }));
            if (epoch !== editorEpochRef.current || session.sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            nodesRef.current = stopNodes(nodesRef.current);
            setLocalNodes(nodesRef.current);
            for (const source of sources) { canvasRunTokensRef.current.delete(source); typedImageSubmissionsRef.current.delete(source); }
            for (const target of targets) retryAttemptsRef.current.delete(target.id);
            setRunningNodeId((value) => value && sources.has(value) ? null : value);
            decide(true);
            message.info("已停止等待，可以再次生成；原任务保留在历史，已提交任务继续按实际生成结算");
        } catch (error) {
            decide(false);
            for (const id of byTask.keys()) { const state = canvasSubmissionStatesRef.current.get(id); if (state?.stopping === decision) state.stopping = undefined; }
            if (epoch === editorEpochRef.current && session.sessionVersion === useUserStore.getState().sessionVersion) message.error(getErrorMessage(error, "停止记录保存失败，仍保留原任务状态"));
        }
    };
    const handleGenerateNode = useCallback(
        async (nodeId: string, mode: CanvasNodeGenerationMode, prompt: string, options?: { count?: number }) => {
            if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
            if (graphVersion === 1 && mode === "image" && graphImageSubmissions.has(nodeId)) {
                const entries = graphImageSubmissions.list().filter((entry) => entry.sourceId === nodeId || entry.nodeId === nodeId);
                try { await Promise.all(entries.map((entry) => graphImageSubmissions.query(entry.nodeId))); }
                catch (error) { message.warning(getErrorMessage(error, "原图片任务尚未确认，不会重新提交")); }
                return;
            }
            if (graphVersion === 1 && mode === "audio" && graphAudioSubmissions.has(nodeId)) {
                try { await graphAudioSubmissions.query(nodeId); }
                catch (error) { message.warning(getErrorMessage(error, "原任务尚未确认，不会重新提交")); }
                return;
            }
            if (graphVersion === 1 && mode === "video" && graphVideoSubmissions.has(nodeId)) {
                const entries = graphVideoSubmissions.list().filter((entry) => entry.sourceId === nodeId || entry.nodeId === nodeId);
                try { await Promise.all(entries.map((entry) => graphVideoSubmissions.query(entry.nodeId))); }
                catch (error) { message.warning(getErrorMessage(error, "原视频任务尚未确认，不会重新提交")); }
                return;
            }
            const sourceNode = nodesRef.current.find((node) => node.id === nodeId);
            if (graphVersion === 1 && (mode === "image" || mode === "audio" || mode === "video")) {
                const taskKey = mode === "image" ? "imageTaskId" : mode === "video" ? "videoTaskId" : "audioTaskId";
                const taskIds = new Set(nodesRef.current.filter((node) =>
                    node.id === nodeId || node.metadata?.batchRootId === nodeId ||
                    sourceNode?.metadata?.batchChildIds?.includes(node.id) ||
                    node.metadata?.sequenceGroupId === nodeId || sourceNode?.metadata?.sequenceShotIds?.includes(node.id)).filter((node) =>
                    node.metadata?.status === "loading" || node.metadata?.imageTaskPhase === "unconfirmed")
                    .map((node) => node.metadata?.[taskKey]).filter((id): id is string => Boolean(id)));
                if (taskIds.size) {
                    const epoch = editorEpochRef.current;
                    const session = useUserStore.getState().sessionVersion;
                    try {
                        const read = mode === "image" ? getCanvasGraphImage : mode === "video" ? getCanvasGraphVideo : getCanvasGraphAudio;
                        await Promise.all([...taskIds].map((id) => read(projectId, id)));
                        if (epoch === editorEpochRef.current && session === useUserStore.getState().sessionVersion)
                            await useCanvasStore.getState().refreshRemoteProjects(projectId);
                    } catch (error) {
                        if (epoch === editorEpochRef.current && session === useUserStore.getState().sessionVersion)
                            message.warning(getErrorMessage(error, "原任务尚未确认，不会重新提交生成"));
                    }
                    return;
                }
            }
            if (sourceNode?.type === CanvasNodeType.Video && sourceNode.metadata?.sequenceOutput) {
                message.warning("这是视频序列成片节点，请通过合成节点重新合成");
                return;
            }
            const generationConfig = buildGenerationConfig(effectiveConfig, sourceNode, mode);
            if (!isAiConfigReady(generationConfig, generationConfig.model)) {
                openUserSettings("models", true);
                return;
            }
            const typedImage = mode === "image" && Boolean(sourceNode?.metadata?.imagePromptKind);
            const guardedImage = typedImage || graphVersion === 1 && (mode === "image" || mode === "video");
            if (guardedImage && typedImageSubmissionsRef.current.has(nodeId)) return;
            if (guardedImage) typedImageSubmissionsRef.current.add(nodeId);
            const generationSessionVersion = useUserStore.getState().sessionVersion;
            const generationEpoch = editorEpochRef.current;
            const runToken = Symbol(nodeId);
            canvasRunTokensRef.current.set(nodeId, runToken);

            setRunningNodeId(nodeId);
            const sourceTextContent = sourceNode?.type === CanvasNodeType.Text ? sourceNode.metadata?.content?.trim() || "" : "";
            const editingTextNode = mode === "text" && Boolean(sourceTextContent);
            const generationContext = await hydrateNodeGenerationContext(
                buildNodeGenerationContext(nodeId, nodesRef.current, connectionsRef.current, editingTextNode ? `请根据要求修改以下文本。\n\n原文：\n${sourceTextContent}\n\n修改要求：\n${prompt}` : prompt, mode === "audio" ? generationConfig : undefined),
            ).catch((error) => { message.error(getErrorMessage(error, "读取参考素材失败")); return null; });
            if (!generationContext || canvasRunTokensRef.current.get(nodeId) !== runToken || generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion) {
                if (canvasRunTokensRef.current.get(nodeId) === runToken) {
                    canvasRunTokensRef.current.delete(nodeId);
                    typedImageSubmissionsRef.current.delete(nodeId);
                    setRunningNodeId((value) => value === nodeId ? null : value);
                }
                return;
            }
            const effectivePrompt = generationContext.prompt.trim();
            if (graphVersion === 1 && mode === "audio") {
                try {
                    if (effectivePrompt) await submitGraphAudio(nodeId, generationConfig, effectivePrompt, generationContext);
                } catch (error) {
                    if (generationEpoch === editorEpochRef.current &&
                        generationSessionVersion === useUserStore.getState().sessionVersion) {
                        message.warning(getErrorMessage(error, "音频请求尚未确认，请查询原任务，勿重复生成"));
                    }
                } finally {
                    if (canvasRunTokensRef.current.get(nodeId) === runToken) {
                        canvasRunTokensRef.current.delete(nodeId);
                        setRunningNodeId((value) => value === nodeId ? null : value);
                    }
                }
                return;
            }
            const requestPrompt = mode === "video" || (mode === "image" && !isPanoramaNodeType(sourceNode?.type)) ? applyCameraPrompt(effectivePrompt, sourceNode?.metadata?.cameraControl) : effectivePrompt;
            const markSourceStatus = !isCanvasImageNodeType(sourceNode?.type);
            const statusPrompt = sourceNode?.type === CanvasNodeType.Config ? effectivePrompt : prompt;
            if (!effectivePrompt && (mode === "text" || mode === "audio")) {
                if (canvasRunTokensRef.current.get(nodeId) === runToken) {
                    canvasRunTokensRef.current.delete(nodeId);
                    setRunningNodeId((value) => value === nodeId ? null : value);
                }
                return;
            }
            let pendingChildIds: string[] = [];
            const generationStartedAt = Date.now();
            if (markSourceStatus && !(graphVersion === 1 && (mode === "image" || mode === "video")))
                setNodes((prev) =>
                    prev.map((node) => {
                        if (node.id !== nodeId) return node;
                        const nextMetadata = { ...node.metadata, prompt: statusPrompt, status: NODE_STATUS_LOADING, startedAt: generationStartedAt, durationMs: undefined, errorDetails: undefined };
                        return node.type === CanvasNodeType.Video || node.type === CanvasNodeType.Audio ? { ...node, metadata: overlayGeneratingMetadata(node.metadata, nextMetadata) } : { ...node, metadata: nextMetadata };
                    }),
                );

            try {
                if (mode === "image" && isPanoramaNodeType(sourceNode?.type)) {
                    const panoramaSourcePrompt = prompt.trim();
                    const referenceImages = generationContext.referenceImages;
                    const panoramaPrompt = buildPanoramaPrompt(effectivePrompt, referenceImages.length > 0);
                    const panoramaGenerationConfig = { ...generationConfig, size: PANORAMA_IMAGE_SIZE };
                    const count = 1;
                    const isEmptyPanoramaNode = true;
                    const panoramaNodeConfig = NODE_DEFAULT_SIZE[CanvasNodeType.Panorama];
                    const parentPosition = sourceNode?.position || { x: 0, y: 0 };
                    const gap = 96;
                    const rowGap = 36;
                    const rootId = isEmptyPanoramaNode ? nodeId : nanoid();
                    const childIds = count > 1 ? Array.from({ length: count }, () => nanoid()) : [];
                    const targetIds = count > 1 ? childIds : [rootId];
                    const targetTaskIds = Object.fromEntries(targetIds.map((id) => [id, `client_image_task_${id}_${nanoid()}`]));
                    for (const id of targetIds) canvasSubmissionStatesRef.current.set(targetTaskIds[id], { submitted: false, sourceId: nodeId });
                    const primaryTargetId = targetIds[0];
                    pendingChildIds = isEmptyPanoramaNode ? childIds : [rootId, ...childIds];
                    const rootNode: CanvasNodeData = {
                        id: rootId,
                        type: CanvasNodeType.Panorama,
                        title: sourceNode?.title || "全景图",
                        position: {
                            x: isEmptyPanoramaNode ? parentPosition.x : parentPosition.x + panoramaNodeConfig.width + gap,
                            y: parentPosition.y + panoramaNodeConfig.height / 2 - panoramaNodeConfig.height / 2,
                        },
                        width: isEmptyPanoramaNode ? sourceNode?.width || panoramaNodeConfig.width : panoramaNodeConfig.width,
                        height: isEmptyPanoramaNode ? sourceNode?.height || panoramaNodeConfig.height : panoramaNodeConfig.height,
                        metadata: {
                            ...buildImageGenerationMetadata(referenceImages.length ? "edit" : "generation", panoramaGenerationConfig, count, referenceImages),
                            prompt: panoramaSourcePrompt,
                            panoramaSourcePrompt,
                            panoramaFinalPrompt: panoramaPrompt,
                            panoramaProjection: undefined,
                            status: NODE_STATUS_LOADING,
                            startedAt: generationStartedAt,
                            progress: 0,
                            imageTaskId: primaryTargetId ? targetTaskIds[primaryTargetId] : undefined,
                            primaryImageId: count > 1 ? primaryTargetId : undefined,
                            isBatchRoot: count > 1,
                            batchChildIds: count > 1 ? childIds : undefined,
                            batchUsesReferenceImages: referenceImages.length > 0,
                            imageBatchExpanded: count > 1 ? true : undefined,
                        },
                    };
                    const childNodes: CanvasNodeData[] = childIds.map((id, index) => ({
                        id,
                        type: CanvasNodeType.Panorama,
                        title: sourceNode?.title || "全景图",
                        position: {
                            x: rootNode.position.x + rootNode.width + 120 + (index % 2) * (panoramaNodeConfig.width + 36),
                            y: rootNode.position.y + Math.floor(index / 2) * (panoramaNodeConfig.height + rowGap),
                        },
                        width: panoramaNodeConfig.width,
                        height: panoramaNodeConfig.height,
                        metadata: {
                            ...buildImageGenerationMetadata(referenceImages.length ? "edit" : "generation", panoramaGenerationConfig, count, referenceImages),
                            prompt: panoramaSourcePrompt,
                            panoramaSourcePrompt,
                            panoramaFinalPrompt: panoramaPrompt,
                            panoramaProjection: undefined,
                            status: NODE_STATUS_LOADING,
                            startedAt: generationStartedAt,
                            progress: 0,
                            imageTaskId: targetTaskIds[id],
                            batchRootId: count > 1 ? rootId : undefined,
                        },
                    }));
                    const batchConnections = [...(isEmptyPanoramaNode ? [] : [{ id: nanoid(), fromNodeId: nodeId, toNodeId: rootId }]), ...childIds.map((childId) => ({ id: nanoid(), fromNodeId: rootId, toNodeId: childId }))];

                    const panoramaNodes = (prev: CanvasNodeData[]) => [
                        ...prev.map((node) =>
                            node.id === nodeId
                                ? isEmptyPanoramaNode
                                    ? {
                                          ...node,
                                          position: rootNode.position,
                                          width: rootNode.width,
                                          height: rootNode.height,
                                          title: rootNode.title,
                                          metadata: overlayGeneratingMetadata(node.metadata, rootNode.metadata),
                                      }
                                    : { ...node, metadata: { ...node.metadata, status: NODE_STATUS_SUCCESS, errorDetails: undefined } }
                                : node,
                        ),
                        ...(isEmptyPanoramaNode ? [] : [rootNode]),
                        ...childNodes,
                    ];
                    if (graphVersion === 1) {
                        await commitEditorPatch((project) => ({
                            nodes: canvasGraphImageDraft(project.nodes, panoramaNodes(project.nodes)),
                            connections: [...project.connections, ...batchConnections],
                        }));
                        await submitGraphImage(nodeId, rootId, targetTaskIds[rootId], {
                            ...panoramaGenerationConfig, count: "1",
                            quality: panoramaGenerationConfig.quality === "auto" ? "medium" : panoramaGenerationConfig.quality,
                        }, panoramaPrompt, referenceImages);
                        return;
                    }
                    setNodes(panoramaNodes);
                    setConnections((prev) => [...prev, ...batchConnections]);
                    setSelectedNodeIds(new Set([nodeId]));
                    setSelectedConnectionId(null);
                    setDialogNodeId(nodeId);

                    const taskResults = await Promise.all(
                        targetIds.map(async (targetId) => {
                            try {
                                await editorWriteRef.current;
                                const task = await createCanvasImageTask({ ...panoramaGenerationConfig, count: "1", quality: panoramaGenerationConfig.quality === "auto" ? "medium" : panoramaGenerationConfig.quality }, panoramaPrompt, referenceImages, {
                                    nodeId: targetId,
                                    sourceId: projectId,
                                    clientTaskId: targetTaskIds[targetId],
                                    onSubmitting: () => beforeCanvasSubmission(targetId, targetTaskIds[targetId]),
                                });
                                if (!canvasGenerationCurrent(nodesRef.current.find((item) => item.id === targetId), generationStartedAt)) return "pending" as const;
                                if (canvasImageTaskURLs(task).length || canvasTaskCompleted(task.status) || canvasTaskFailed(task.status)) {
                                    setNodes((prev) => {
                                        const root = prev.find((node) => node.id === rootId);
                                        let next = applyCanvasImageTaskUpdate(prev, targetId, task, generationStartedAt, { width: panoramaNodeConfig.width, height: panoramaNodeConfig.height });
                                        if (targetId !== rootId && root?.metadata?.primaryImageId === targetId) {
                                            next = applyCanvasImageTaskUpdate(next, rootId, task, generationStartedAt, { width: panoramaNodeConfig.width, height: panoramaNodeConfig.height });
                                        }
                                        return next;
                                    });
                                    return !canvasTaskFailed(task.status) && canvasImageTaskURLs(task).length > 0;
                                }
                                setNodes((prev) => {
                                    const root = prev.find((node) => node.id === rootId);
                                    return prev.map((node) => {
                                        if (node.id !== targetId && node.id !== rootId) return node;
                                        if (!canvasGenerationCurrent(node, generationStartedAt)) return node;
                                        if (node.id === rootId && (targetId === rootId || !root?.metadata?.primaryImageId)) {
                                            return {
                                                ...node,
                                                metadata: {
                                                    ...node.metadata,
                                                    status: NODE_STATUS_LOADING,
                                                    imageTaskId: task.id,
                                                    imageTaskPhase: "accepted",
                                                    imageTaskConfirmationStartedAt: undefined,
                                                    imageTaskResultId: undefined,
                                                    primaryImageId: targetId,
                                                    startedAt: parseCanvasTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || generationStartedAt,
                                                    progress: task.progress || 0,
                                                    errorDetails: undefined,
                                                },
                                            };
                                        }
                                        if (node.id === targetId) {
                                            return {
                                                ...node,
                                                metadata: {
                                                    ...node.metadata,
                                                    status: NODE_STATUS_LOADING,
                                                    imageTaskId: task.id,
                                                    imageTaskPhase: "accepted",
                                                    imageTaskConfirmationStartedAt: undefined,
                                                    imageTaskResultId: undefined,
                                                    startedAt: parseCanvasTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || generationStartedAt,
                                                    progress: task.progress || 0,
                                                    errorDetails: undefined,
                                                },
                                            };
                                        }
                                        return node;
                                    });
                                });
                                return true;
                            } catch (error) {
                                if (error instanceof CanvasGenerationStoppedError || !canvasGenerationCurrent(nodesRef.current.find((item) => item.id === targetId), generationStartedAt)) return "pending" as const;
                                if (error instanceof PendingGenerationTaskError) {
                                    setNodes((prev) => applyCanvasTaskUncertainty(prev, error.taskId, error.message));
                                    message.warning(error.message);
                                    return "pending" as const;
                                }
                                const errorDetails = error instanceof Error ? error.message : "全景图生成失败";
                                setNodes((prev) => prev.map((node) => (node.id === targetId ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, errorDetails } } : node)));
                                return false;
                            }
                        }),
                    );
                    const hasSuccess = taskResults.some((result) => result === true);
                    const hasPending = taskResults.some((result) => result === "pending");
                    const hasFailure = taskResults.some((result) => result === false);
                    if (hasFailure) message.error(hasSuccess || hasPending ? "部分全景图任务创建失败" : "全部全景图任务创建失败");
                    setNodes((prev) => prev.map((node) => (node.id === rootId && !hasSuccess && !hasPending ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, errorDetails: "全部全景图任务创建失败" } } : node)));
                    return;
                }

                if (mode === "image") {
                    const isConfigNode = sourceNode?.type === CanvasNodeType.Config;
                    const isImageNode = sourceNode?.type === CanvasNodeType.Image;
                    const count = sourceNode?.metadata?.imagePromptKind === "scene" ? 1 : getGenerationCount(String(options?.count ?? sourceNode?.metadata?.count ?? generationConfig.count));
                    const isEmptyImageNode = isImageNode;
                    const prepared = sourceNode?.metadata?.imagePromptKind
                        ? await prepareKinemaImageGeneration(sourceNode, nodesRef.current, effectivePrompt, generationContext.referenceImages, generationConfig)
                        : null;
                    if (typedImage && (generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion || !nodesRef.current.some((item) => item.id === nodeId))) return;
                    const referenceImages = prepared?.references || generationContext.referenceImages;
                    const imageGenerationConfig = prepared?.config || generationConfig;
                    const imageRequestPrompt = prepared ? sourceNode?.metadata?.imagePromptKind === "storyboard" ? applyCameraPrompt(prepared.prompt, sourceNode.metadata.cameraControl) : prepared.prompt : requestPrompt;
                    const generationType = referenceImages.length ? ("edit" as const) : ("generation" as const);
                    const generationMetadata = { ...buildImageGenerationMetadata(generationType, imageGenerationConfig, count, referenceImages), ...prepared?.snapshot };
                    if (prepared && sourceNode?.metadata?.imagePromptDraft) {
                        generationMetadata.imagePromptCompiled = imageRequestPrompt;
                        generationMetadata.imagePromptGeneration = {
                            prompt: imageRequestPrompt, kind: sourceNode.metadata.imagePromptDraft.kind, draft: sourceNode.metadata.imagePromptDraft,
                            version: prepared.snapshot.imagePromptVersion || "", model: imageGenerationConfig.model,
                            channelId: imageGenerationConfig.imageChannelId || imageGenerationConfig.activeChannelId,
                            size: imageGenerationConfig.size, quality: imageGenerationConfig.quality, references: generationMetadata.references || [],
                        };
                    }
                    const sceneAssetId = sourceNode?.metadata?.imagePromptKind === "scene" ? nanoid() : sourceNode?.metadata?.sceneAssetId;
                    const sceneTopviewId = sourceNode?.metadata?.imagePromptKind === "scene" ? nanoid() : undefined;
                    const parentConfig = NODE_DEFAULT_SIZE[isConfigNode ? CanvasNodeType.Config : isImageNode ? CanvasNodeType.Image : CanvasNodeType.Text];
                    const imageConfig = NODE_DEFAULT_SIZE[CanvasNodeType.Image];
                    const imageSize = nodeSizeFromRatio(imageGenerationConfig.size, imageConfig.width, imageConfig.height) || imageConfig;
                    const parentPosition = sourceNode?.position || { x: 0, y: 0 };
                    const gap = 96;
                    const rowGap = 36;
                    const rootId = isEmptyImageNode ? nodeId : nanoid();
                    const childIds = count > 1 ? Array.from({ length: count }, () => nanoid()) : [];
                    const targetIds = count > 1 ? childIds : [rootId];
                    const targetTaskIds = Object.fromEntries(targetIds.map((id) => [id, `client_image_task_${id}_${nanoid()}`]));
                    for (const id of targetIds) canvasSubmissionStatesRef.current.set(targetTaskIds[id], { submitted: false, sourceId: nodeId });
                    const primaryTargetId = targetIds[0];
                    pendingChildIds = isEmptyImageNode ? childIds : [rootId, ...childIds];
                    const rootNode: CanvasNodeData = {
                        id: rootId,
                        type: CanvasNodeType.Image,
                        title: effectivePrompt.slice(0, 32) || "Generated Image",
                        position: {
                            x: isEmptyImageNode ? parentPosition.x : parentPosition.x + parentConfig.width + gap,
                            y: parentPosition.y + parentConfig.height / 2 - imageSize.height / 2,
                        },
                        width: isEmptyImageNode ? sourceNode?.width || imageSize.width : imageSize.width,
                        height: isEmptyImageNode ? sourceNode?.height || imageSize.height : imageSize.height,
                        metadata: {
                            prompt: effectivePrompt,
                            cameraControl: sourceNode?.metadata?.cameraControl,
                            status: NODE_STATUS_LOADING,
                            startedAt: generationStartedAt,
                            progress: 0,
                            imageTaskId: primaryTargetId ? targetTaskIds[primaryTargetId] : undefined,
                            primaryImageId: count > 1 ? primaryTargetId : undefined,
                            isBatchRoot: count > 1,
                            batchChildIds: count > 1 ? childIds : undefined,
                            batchUsesReferenceImages: referenceImages.length > 0,
                            ...generationMetadata,
                            sceneAssetId,
                            sceneTopviewNodeId: sceneTopviewId,
                            imageBatchExpanded: count > 1 ? true : undefined,
                        },
                    };
                    const childNodes: CanvasNodeData[] = childIds.map((id, index) => ({
                        id,
                        type: CanvasNodeType.Image,
                        title: effectivePrompt.slice(0, 32) || "Generated Image",
                        position: {
                            x: rootNode.position.x + rootNode.width + 120 + (index % 2) * (imageSize.width + 36),
                            y: rootNode.position.y + Math.floor(index / 2) * (imageSize.height + rowGap),
                        },
                        width: imageSize.width,
                        height: imageSize.height,
                        metadata: {
                            prompt: effectivePrompt,
                            cameraControl: sourceNode?.metadata?.cameraControl,
                            status: NODE_STATUS_LOADING,
                            startedAt: generationStartedAt,
                            progress: 0,
                            imageTaskId: targetTaskIds[id],
                            batchRootId: count > 1 ? rootId : undefined,
                            ...generationMetadata,
                        },
                    }));
                    const sceneDraft = sourceNode?.metadata?.imagePromptDraft;
                    const layoutDraft = { kind: "topview" as const, name: sceneDraft?.name, stylePrompt: sceneDraft?.stylePrompt, sceneDescription: sceneDraft?.sceneDescription, creativeNotes: sceneDraft?.creativeNotes, negative: sceneDraft?.negative };
                    const sceneTopview: CanvasNodeData | undefined = sceneTopviewId && sourceNode?.metadata?.imagePromptDraft ? {
                        id: sceneTopviewId,
                        type: CanvasNodeType.Image,
                        title: "场景俯视布局图",
                        position: { x: rootNode.position.x + rootNode.width + 96, y: rootNode.position.y },
                        width: imageConfig.width,
                        height: imageConfig.width * 9 / 16,
                        metadata: {
                            imagePromptKind: "topview",
                            imagePromptDraft: layoutDraft,
                            prompt: imagePromptSemanticText(layoutDraft),
                            imagePromptDraftPrompt: imagePromptSemanticText(layoutDraft),
                            imagePromptTemplateIds: [],
                            model: imageGenerationConfig.model,
                            channelId: imageGenerationConfig.imageChannelId,
                            quality: imageGenerationConfig.quality,
                            size: "16:9", count: 1,
                            sceneAssetId, sceneBaseNodeId: rootId, scenePairStatus: "waiting", status: "idle",
                        },
                    } : undefined;
                    const batchConnections = [...(isEmptyImageNode ? [] : [{ id: nanoid(), fromNodeId: nodeId, toNodeId: rootId }]), ...childIds.map((childId) => ({ id: nanoid(), fromNodeId: rootId, toNodeId: childId }))];
                    if (sceneTopview) batchConnections.push({ id: nanoid(), fromNodeId: rootId, toNodeId: sceneTopview.id });

                    const imageNodes = (prev: CanvasNodeData[]) => [
                        ...prev.map((node) =>
                            node.id === nodeId
                                ? isConfigNode
                                    ? {
                                          ...node,
                                          metadata: { ...node.metadata, prompt: effectivePrompt, status: NODE_STATUS_LOADING, startedAt: generationStartedAt, durationMs: undefined, errorDetails: undefined },
                                      }
                                    : isEmptyImageNode
                                      ? {
                                            ...node,
                                            position: rootNode.position,
                                            width: rootNode.width,
                                            height: rootNode.height,
                                            title: rootNode.title,
                                            metadata: overlayGeneratingMetadata(node.metadata, rootNode.metadata),
                                        }
                                      : isImageNode
                                        ? {
                                              ...node,
                                              metadata: { ...node.metadata, status: NODE_STATUS_SUCCESS, errorDetails: undefined },
                                          }
                                        : {
                                              ...node,
                                              type: CanvasNodeType.Text,
                                              title: prompt.slice(0, 32) || "Prompt",
                                              width: parentConfig.width,
                                              height: parentConfig.height,
                                              metadata: { ...node.metadata, content: prompt, prompt, status: NODE_STATUS_SUCCESS, fontSize: 14, errorDetails: undefined },
                                          }
                                : node,
                        ),
                        ...(isEmptyImageNode ? [] : [rootNode]),
                        ...childNodes,
                        ...(sceneTopview ? [sceneTopview] : []),
                    ];
                    if (graphVersion === 1) {
                        await commitEditorPatch((project) => ({
                            nodes: canvasGraphImageDraft(project.nodes, imageNodes(project.nodes)),
                            connections: [...project.connections, ...batchConnections],
                        }));
                        const results = await Promise.allSettled(targetIds.map((targetId) =>
                            submitGraphImage(nodeId, targetId, targetTaskIds[targetId],
                                { ...imageGenerationConfig, count: "1" }, imageRequestPrompt, referenceImages)));
                        const failed = results.find((result) => result.status === "rejected");
                        if (failed?.status === "rejected") throw failed.reason;
                        return;
                    }
                    setNodes(imageNodes);
                    setConnections((prev) => [...prev, ...batchConnections]);
                    setSelectedNodeIds(new Set([nodeId]));
                    setSelectedConnectionId(null);
                    setDialogNodeId(nodeId);

                    const taskResults = await Promise.all(
                        targetIds.map(async (targetId) => {
                            try {
                                await editorWriteRef.current;
                                if (typedImage && (generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion || !nodesRef.current.some((item) => item.id === targetId))) throw new StaleSessionError();
                                const task = await createCanvasImageTask({ ...imageGenerationConfig, count: "1" }, imageRequestPrompt, referenceImages, { nodeId: targetId, sourceId: projectId, clientTaskId: targetTaskIds[targetId], onSubmitting: () => beforeCanvasSubmission(targetId, targetTaskIds[targetId]) });
                                if (!canvasGenerationCurrent(nodesRef.current.find((item) => item.id === targetId), generationStartedAt)) return "pending" as const;
                                if (typedImage && (generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion)) return "pending" as const;
                                if (canvasImageTaskURLs(task).length || canvasTaskCompleted(task.status) || canvasTaskFailed(task.status)) {
                                    setNodes((prev) => {
                                        const root = prev.find((node) => node.id === rootId);
                                        let next = applyCanvasImageTaskUpdate(prev, targetId, task, generationStartedAt, { width: imageSize.width, height: imageSize.height });
                                        if (targetId !== rootId && root?.metadata?.primaryImageId === targetId) {
                                            next = applyCanvasImageTaskUpdate(next, rootId, task, generationStartedAt, { width: imageSize.width, height: imageSize.height });
                                        }
                                        return next;
                                    });
                                    return !canvasTaskFailed(task.status) && canvasImageTaskURLs(task).length > 0;
                                }
                                setNodes((prev) => {
                                    const root = prev.find((node) => node.id === rootId);
                                    return prev.map((node) => {
                                        if (node.id !== targetId && node.id !== rootId) return node;
                                        if (!canvasGenerationCurrent(node, generationStartedAt)) return node;
                                        if (node.id === rootId && (targetId === rootId || !root?.metadata?.primaryImageId))
                                            return {
                                                ...node,
                                                metadata: {
                                                    ...node.metadata,
                                                    status: NODE_STATUS_LOADING,
                                                    imageTaskId: task.id,
                                                    imageTaskPhase: "accepted",
                                                    imageTaskConfirmationStartedAt: undefined,
                                                    imageTaskResultId: undefined,
                                                    primaryImageId: targetId,
                                                    startedAt: parseCanvasTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || generationStartedAt,
                                                    progress: task.progress || 0,
                                                    errorDetails: undefined,
                                                },
                                            };
                                        if (node.id === targetId)
                                            return {
                                                ...node,
                                                metadata: {
                                                    ...node.metadata,
                                                    status: NODE_STATUS_LOADING,
                                                    imageTaskId: task.id,
                                                    imageTaskPhase: "accepted",
                                                    imageTaskConfirmationStartedAt: undefined,
                                                    imageTaskResultId: undefined,
                                                    startedAt: parseCanvasTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || generationStartedAt,
                                                    progress: task.progress || 0,
                                                    errorDetails: undefined,
                                                },
                                            };
                                        return node;
                                    });
                                });
                                return true;
                            } catch (error) {
                                if (error instanceof CanvasGenerationStoppedError || !canvasGenerationCurrent(nodesRef.current.find((item) => item.id === targetId), generationStartedAt)) return "pending" as const;
                                if (typedImage && (generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion)) return "pending" as const;
                                if (error instanceof PendingGenerationTaskError) {
                                    setNodes((prev) => applyCanvasTaskUncertainty(prev, error.taskId, error.message));
                                    message.warning(error.message);
                                    return "pending" as const;
                                }
                                const errorDetails = error instanceof Error ? error.message : "生成失败";
                                setNodes((prev) => prev.map((node) => (node.id === targetId ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, errorDetails } } : node)));
                                return false;
                            }
                        }),
                    );
                    if (typedImage && (generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion)) return;
                    const hasSuccess = taskResults.some((result) => result === true);
                    const hasPending = taskResults.some((result) => result === "pending");
                    const hasFailure = taskResults.some((result) => result === false);
                    if (hasFailure) message.error(hasSuccess || hasPending ? "部分图片任务创建失败" : "全部图片任务创建失败");
                    setNodes((prev) => {
                        const pendingNode = hasPending ? prev.find((node) => node.metadata?.status === NODE_STATUS_LOADING && taskResults[targetIds.indexOf(node.id)] === "pending") : undefined;
                        const hasKnownSuccess = hasSuccess || prev.some((node) => targetIds.includes(node.id) && node.metadata?.status === NODE_STATUS_SUCCESS);
                        return prev.map((node) => {
                            if (node.id === nodeId && isConfigNode) {
                                return { ...node, metadata: { ...node.metadata, status: pendingNode ? NODE_STATUS_LOADING : hasKnownSuccess ? NODE_STATUS_SUCCESS : NODE_STATUS_ERROR, errorDetails: pendingNode ? pendingNode.metadata?.errorDetails : hasKnownSuccess ? undefined : "全部图片任务创建失败" } };
                            }
                            if (node.id !== rootId) return node;
                            if (!hasSuccess && !hasPending) return { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, errorDetails: "全部图片任务创建失败" } };
                            if (pendingNode && node.metadata?.primaryImageId && taskResults[targetIds.indexOf(node.metadata.primaryImageId)] === false) {
                                return { ...node, metadata: { ...node.metadata, status: NODE_STATUS_LOADING, primaryImageId: pendingNode.id, imageTaskId: pendingNode.metadata?.imageTaskId, startedAt: pendingNode.metadata?.startedAt, progress: pendingNode.metadata?.progress, errorDetails: pendingNode.metadata?.errorDetails } };
                            }
                            return node;
                        });
                    });
                    return;
                }

                if (mode === "video") {
                    if ((sourceNode?.metadata?.composeSourceIds || []).length) {
                        if (graphVersion === 1) throw new Error("请通过视频合成节点执行合成");
                        setNodes((prev) =>
                            prev.map((item) =>
                                item.id === nodeId
                                    ? {
                                          ...item,
                                          metadata: {
                                              ...item.metadata,
                                              status: NODE_STATUS_LOADING,
                                              errorDetails: undefined,
                                              content: undefined,
                                              storageKey: "",
                                              progress: 0,
                                              startedAt: generationStartedAt,
                                              videoTaskId: undefined,
                                              videoTaskVideoId: undefined,
                                          },
                                      }
                                    : item,
                            ),
                        );
                        return;
                    }
                    const videoGenerationConfig = withCanvasVideoAdvancedConfig(generationConfig, generationContext);
                    const capability = videoCapabilityForModel(videoGenerationConfig.model);
                    const frameReferencesEnabled = capability ? capability.inputs.first_frame.maxCount > 0 :
                        supportsVideoFrameReferences(videoGenerationConfig.model, channelProtocolForConfig(videoGenerationConfig));
                    const firstFrame = frameReferencesEnabled ? generationContext.firstFrame : null;
                    const lastFrame = frameReferencesEnabled ? generationContext.lastFrame : null;
                    const videoReferenceImages = frameReferencesEnabled
                        ? generationContext.referenceImages
                        : [...generationContext.referenceImages, ...[generationContext.firstFrame, generationContext.lastFrame].filter((image): image is ReferenceImage => Boolean(image))];
                    const spec = nodeSizeFromRatio(videoGenerationConfig.size, NODE_DEFAULT_SIZE[CanvasNodeType.Video].width, NODE_DEFAULT_SIZE[CanvasNodeType.Video].height) || NODE_DEFAULT_SIZE[CanvasNodeType.Video];
                    const isEmptyVideoNode = sourceNode?.type === CanvasNodeType.Video;
                    const grokModel = videoGenerationConfig.videoModel || videoGenerationConfig.model;
                    const systemPrompt = (videoGenerationConfig.systemPrompts.video || videoGenerationConfig.systemPrompt || "").trim();
                    if (isGrokVideoModel(grokModel) && grokVideoPromptOverLimit(systemPrompt, requestPrompt)) {
                        const splitConfig = buildGenerationConfig({ ...effectiveConfig, textModel: effectiveConfig.textModel || defaultConfig.textModel }, undefined, "text");
                        if (!splitConfig.model || !isAiConfigReady(splitConfig, splitConfig.model)) throw new Error(GROK_VIDEO_PROMPT_SPLIT_FAILED);
                        const minimumShotCount = grokVideoMinimumShotCount(systemPrompt, requestPrompt);
                        const configuredSplitMode = sourceNode?.metadata?.grokSplitMode;
                        const splitMode = configuredSplitMode === "auto" || configuredSplitMode === "custom" ? configuredSplitMode : "minimum";
                        const configuredShotCount = normalizeGrokVideoSplitCount(sourceNode?.metadata?.grokSplitCount);
                        const splitCount = splitMode === "custom" ? Math.max(minimumShotCount, configuredShotCount) : minimumShotCount;
                        if (splitCount > GROK_VIDEO_SPLIT_MAX) throw new Error(`提示词过长，最少需要超过 ${GROK_VIDEO_SPLIT_MAX} 个视频分片`);
                        const exactSplitCount = splitMode === "minimum" || splitMode === "custom";
                        const splitResponse = await requestStructuredText(splitConfig, [{ role: "user", content: buildGrokVideoShotSplitPrompt(requestPrompt, splitCount, exactSplitCount) }], {
                            name: "grok_video_shot_plan",
                            schema: buildGrokVideoShotJsonSchema(splitCount, exactSplitCount),
                        });
                        const shots = parseGrokVideoShotResponse(splitResponse, systemPrompt);
                        if (!shots || shots.length < splitCount || (exactSplitCount && shots.length !== splitCount)) throw new Error(GROK_VIDEO_PROMPT_SPLIT_FAILED);
                        const parent = sourceNode?.position || { x: 0, y: 0 };
                        const parentSize = { width: sourceNode?.width || spec.width, height: sourceNode?.height || spec.height };
                        const gap = 96;
                        const rowGap = 36;
                        const sequenceGroupWidth = spec.width + GROUP_PADDING * 2;
                        const sequenceGroupHeight = spec.height + GROUP_PADDING * 2;
                        const sequenceGroupX = parent.x + parentSize.width + gap;
                        const sequenceGroupY = parent.y + parentSize.height / 2 - sequenceGroupHeight / 2;
                        const shotX = sequenceGroupX + sequenceGroupWidth + gap;
                        const stackHeight = shots.length * spec.height + (shots.length - 1) * rowGap;
                        const shotStartY = parent.y + parentSize.height / 2 - stackHeight / 2;
                        const shotIds = shots.map(() => nanoid());
                        const composeId = nanoid();
                        const outputId = nanoid();
                        const sequenceGroupId = nanoid();
                        const composePosition = { x: shotX + spec.width + gap, y: shotStartY + stackHeight / 2 - spec.height / 2 };
                        const outputPosition = { x: composePosition.x + spec.width + gap, y: composePosition.y };
                        const sequenceGroup: CanvasNodeData = {
                            id: sequenceGroupId,
                            type: CanvasNodeType.Group,
                            title: "视频序列",
                            position: { x: sequenceGroupX, y: sequenceGroupY },
                            width: sequenceGroupWidth,
                            height: sequenceGroupHeight,
                            metadata: {
                                status: NODE_STATUS_LOADING,
                                groupKind: "video-sequence",
                                sequenceExpanded: false,
                                sequenceShotIds: shotIds,
                                sequenceOutputId: outputId,
                                sequenceComposeId: composeId,
                                sequencePrompt: requestPrompt,
                                model: grokModel,
                            },
                        };
                        pendingChildIds = [...shotIds, composeId, outputId];
                        const shotNodes: CanvasNodeData[] = shots.map((shot, index) => ({
                            id: shotIds[index],
                            type: CanvasNodeType.Video,
                            title: shot.title || `镜头${index + 1}`,
                            position: { x: shotX, y: shotStartY + index * (spec.height + rowGap) },
                            width: spec.width,
                            height: spec.height,
                            metadata: {
                                prompt: shot.prompt,
                                groupId: sequenceGroupId,
                                sequenceGroupId,
                                cameraControl: sourceNode?.metadata?.cameraControl,
                                status: NODE_STATUS_LOADING,
                                model: grokModel,
                                channelId: videoGenerationConfig.videoChannelId || videoGenerationConfig.activeChannelId,
                                size: videoGenerationConfig.size,
                                seconds: shot.seconds,

                                vquality: videoGenerationConfig.vquality,
                                mode: videoGenerationConfig.videoMode,
                                negativePrompt: videoGenerationConfig.videoNegativePrompt,
                                generateAudio: videoGenerationConfig.videoGenerateAudio,
                                references: generationReferenceUrls({ ...generationContext, referenceImages: videoReferenceImages, firstFrame, lastFrame }),
                                startedAt: generationStartedAt,
                                progress: 0,
                                videoTaskId: `client_video_task_${shotIds[index]}_${nanoid()}`,
                            },
                        }));
                        const composeNode: CanvasNodeData = {
                            id: composeId,
                            type: CanvasNodeType.VideoCompose,
                            title: "Grok分镜合成",
                            position: composePosition,
                            width: spec.width,
                            height: spec.height,
                            metadata: {
                                status: NODE_STATUS_LOADING,
                                sequenceGroupId,
                                sequenceStatus: "generating",
                                composeSourceIds: shotIds,
                                composeSourceOrder: shotIds,
                                composeOutputNodeId: outputId,
                                composeStartedAt: generationStartedAt,
                                startedAt: generationStartedAt,
                                progress: 0,
                            },
                        };
                        const outputNode: CanvasNodeData = {
                            id: outputId,
                            type: CanvasNodeType.Video,
                            title: "Grok分镜成片",
                            position: outputPosition,
                            width: spec.width,
                            height: spec.height,
                            metadata: {
                                prompt: requestPrompt,
                                sequenceGroupId,
                                sequenceOutput: true,
                                sequenceStatus: "generating",
                                status: NODE_STATUS_LOADING,
                                model: grokModel,
                                channelId: videoGenerationConfig.videoChannelId || videoGenerationConfig.activeChannelId,
                                size: videoGenerationConfig.size,
                                seconds: String(shots.reduce((total, shot) => total + Number(shot.seconds), 0)),
                                cameraControl: sourceNode?.metadata?.cameraControl,
                                startedAt: generationStartedAt,
                                progress: 0,
                            },
                        };
                        if (graphVersion === 1) {
                            delete sequenceGroup.metadata!.sequenceOutputId;
                            delete sequenceGroup.metadata!.sequenceComposeId;
                            const edges = shotIds.flatMap((shotId) => [
                                { id: nanoid(), fromNodeId: sequenceGroupId, toNodeId: shotId },
                                ...(!isEmptyVideoNode ? [{ id: nanoid(), fromNodeId: nodeId, toNodeId: shotId }] : []),
                            ]);
                            await commitEditorPatch((project) => ({
                                nodes: canvasGraphImageDraft(project.nodes, [...project.nodes, sequenceGroup, ...shotNodes]),
                                connections: [...project.connections, ...edges,
                                    ...(!isEmptyVideoNode ? [{ id: nanoid(), fromNodeId: nodeId, toNodeId: sequenceGroupId }] : [])],
                            }));
                            await Promise.all(shotNodes.map((shot) => submitGraphVideo(nodeId, shot.id,
                                shot.metadata!.videoTaskId!, { ...videoGenerationConfig, videoSeconds: shot.metadata!.seconds },
                                shot.metadata!.prompt || "", { references: videoReferenceImages, firstFrame, lastFrame,
                                    videoReferences: generationContext.referenceVideos, audioReferences: generationContext.referenceAudios })));
                            return;
                        }
                        setNodes((prev) => [...prev.map((node) => (node.id === nodeId && isEmptyVideoNode ? { ...node, metadata: sourceNode?.metadata } : node)), sequenceGroup, ...shotNodes, composeNode, outputNode]);
                        setConnections((prev) => [
                            ...prev,
                            ...(!isEmptyVideoNode ? [{ id: nanoid(), fromNodeId: nodeId, toNodeId: sequenceGroupId }] : []),
                            ...shotIds.flatMap((shotId) => [
                                { id: nanoid(), fromNodeId: sequenceGroupId, toNodeId: shotId },
                                ...(!isEmptyVideoNode ? [{ id: nanoid(), fromNodeId: nodeId, toNodeId: shotId }] : []),
                                { id: nanoid(), fromNodeId: shotId, toNodeId: composeId },
                            ]),
                            { id: nanoid(), fromNodeId: composeId, toNodeId: outputId },
                        ]);
                        for (const shot of shotNodes) if (shot.metadata?.videoTaskId) canvasSubmissionStatesRef.current.set(shot.metadata.videoTaskId, { submitted: false, sourceId: nodeId });
                        await Promise.all(
                            shotNodes.map(async (shotNode) => {
                                try {
                                    await editorWriteRef.current;
                                    const created = await createVideoGenerationTask(
                                        { ...videoGenerationConfig, videoSeconds: shotNode.metadata?.seconds || "3" },
                                        shotNode.metadata?.prompt || "",
                                        { references: videoReferenceImages, firstFrame, lastFrame, videoReferences: generationContext.referenceVideos, audioReferences: generationContext.referenceAudios },
                                        undefined,
                                        { clientTaskId: shotNode.metadata?.videoTaskId, source: "canvas", sourceId: projectId, onSubmitting: () => beforeCanvasSubmission(shotNode.id, shotNode.metadata!.videoTaskId!) },
                                    );
                                    if (!canvasGenerationCurrent(nodesRef.current.find((item) => item.id === shotNode.id), generationStartedAt)) return;
                                    setNodes((prev) => applyCanvasVideoTaskUpdate(prev, shotNode.id, created.task, videoGenerationConfig, generationStartedAt, spec));
                                    const uploaded = await persistCompletedCanvasVideo(shotNode.id, created.task);
                                    if (uploaded) {
                                        setNodes((prev) =>
                                            prev.map((item) =>
                                                item.id === shotNode.id && canvasGenerationCurrent(item, generationStartedAt)
                                                    ? {
                                                          ...item,
                                                          metadata: { ...item.metadata, content: uploaded.url, thumbnailUrl: uploaded.thumbnailUrl, storageKey: uploaded.storageKey, bytes: uploaded.bytes, mimeType: uploaded.mimeType || "video/mp4" },
                                                      }
                                                    : item,
                                            ),
                                        );
                                    }
                                } catch (error) {
                                    if (error instanceof CanvasGenerationStoppedError || !canvasGenerationCurrent(nodesRef.current.find((item) => item.id === shotNode.id), generationStartedAt)) return;
                                    if (error instanceof PendingGenerationTaskError) {
                                        setNodes((prev) => applyCanvasTaskUncertainty(prev, error.taskId, error.message));
                                        message.warning(error.message);
                                        return;
                                    }
                                    const errorDetails = error instanceof Error ? error.message : "生成失败";
                                    setNodes((prev) => prev.map((item) => (item.id === shotNode.id ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_ERROR, errorDetails } } : item)));
                                }
                            }),
                        );
                        return;
                    }
                    const videoId = isEmptyVideoNode ? nodeId : nanoid();
                    const clientTaskId = `client_video_task_${videoId}_${nanoid()}`;
                    canvasSubmissionStatesRef.current.set(clientTaskId, { submitted: false, sourceId: nodeId });
                    const parent = sourceNode?.position || { x: 0, y: 0 };
                    const videoNode: CanvasNodeData = {
                        id: videoId,
                        type: CanvasNodeType.Video,
                        title: effectivePrompt.slice(0, 32) || "Generated Video",
                        position: isEmptyVideoNode ? sourceNode.position : { x: parent.x + (sourceNode?.width || spec.width) + 96, y: parent.y },
                        width: isEmptyVideoNode ? sourceNode.width : spec.width,
                        height: isEmptyVideoNode ? sourceNode.height : spec.height,
                        metadata: {
                            prompt: effectivePrompt,
                            cameraControl: sourceNode?.metadata?.cameraControl,
                            status: NODE_STATUS_LOADING,
                            model: videoGenerationConfig.model,
                            channelId: videoGenerationConfig.videoChannelId || videoGenerationConfig.activeChannelId,
                            size: videoGenerationConfig.size,
                            seconds: videoGenerationConfig.videoSeconds,
                            vquality: videoGenerationConfig.vquality,
                            mode: videoGenerationConfig.videoMode,
                            negativePrompt: videoGenerationConfig.videoNegativePrompt,
                            multiShot: videoGenerationConfig.videoMultiShot,
                            shotType: videoGenerationConfig.videoShotType,
                            generateAudio: videoGenerationConfig.videoGenerateAudio,
                            characterOrientation: videoGenerationConfig.videoCharacterOrientation,
                            watermark: videoGenerationConfig.videoWatermark,
                            references: generationReferenceUrls({ ...generationContext, referenceImages: videoReferenceImages, firstFrame, lastFrame }),
                            firstFrameNodeId: sourceNode?.metadata?.firstFrameNodeId,
                            lastFrameNodeId: sourceNode?.metadata?.lastFrameNodeId,
                            klingImageNodeIds: sourceNode?.metadata?.klingImageNodeIds,
                            klingMultiPrompt: sourceNode?.metadata?.klingMultiPrompt,
                            klingElementList: sourceNode?.metadata?.klingElementList,
                            startedAt: generationStartedAt,
                            progress: 0,
                            videoTaskId: clientTaskId,
                        },
                    };
                    pendingChildIds = [videoId];
                    if (graphVersion === 1) {
                        await commitEditorPatch((project) => ({
                            nodes: canvasGraphImageDraft(project.nodes, isEmptyVideoNode
                                ? project.nodes.map((node) => node.id === videoId ? { ...node, title: videoNode.title,
                                    metadata: { ...node.metadata, ...videoNode.metadata } } : node)
                                : [...project.nodes, videoNode]),
                            connections: isEmptyVideoNode ? project.connections : [...project.connections,
                                { id: nanoid(), fromNodeId: nodeId, toNodeId: videoId }],
                        }));
                        await submitGraphVideo(nodeId, videoId, clientTaskId, videoGenerationConfig, requestPrompt,
                            { references: videoReferenceImages, firstFrame, lastFrame,
                                videoReferences: generationContext.referenceVideos, audioReferences: generationContext.referenceAudios });
                        return;
                    }
                    setNodes((prev) =>
                        isEmptyVideoNode
                            ? prev.map((node) => (node.id === nodeId ? { ...node, title: videoNode.title, metadata: overlayGeneratingMetadata(node.metadata, videoNode.metadata) } : node))
                            : [...prev.map((node) => (node.id === nodeId ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_SUCCESS } } : node)), videoNode],
                    );
                    if (!isEmptyVideoNode) setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: nodeId, toNodeId: videoId }]);
                    await editorWriteRef.current;
                    const created = await createVideoGenerationTask(
                        videoGenerationConfig,
                        requestPrompt,
                        { references: videoReferenceImages, firstFrame, lastFrame, videoReferences: generationContext.referenceVideos, audioReferences: generationContext.referenceAudios },
                        undefined,
                        { clientTaskId, source: "canvas", sourceId: projectId, onSubmitting: () => beforeCanvasSubmission(videoId, clientTaskId) },
                    );
                    if (!canvasGenerationCurrent(nodesRef.current.find((item) => item.id === videoId), generationStartedAt)) return;
                    setNodes((prev) => applyCanvasVideoTaskUpdate(prev, videoId, created.task, videoGenerationConfig, generationStartedAt, spec));
                    const uploaded = await persistCompletedCanvasVideo(videoId, created.task);
                    if (uploaded)
                        setNodes((prev) =>
                            prev.map((item) =>
                                item.id === videoId && canvasGenerationCurrent(item, generationStartedAt)
                                    ? { ...item, metadata: { ...item.metadata, content: uploaded.url, thumbnailUrl: uploaded.thumbnailUrl, storageKey: uploaded.storageKey, bytes: uploaded.bytes, mimeType: uploaded.mimeType || "video/mp4" } }
                                    : item,
                            ),
                        );
                    return;
                }

                if (mode === "audio") {
                    const referenceAudio = selectMiMoVoiceCloneReference(generationConfig, sourceNode?.metadata, generationContext.referenceAudios);
                    const seedAudioReferences = isSeedAudioModel(generationConfig.model) ? selectSeedAudioReferences(nodeId, nodesRef.current, connectionsRef.current, generationConfig.seedAudio) : undefined;
                    if (seedAudioReferences) buildSeedAudioNativeRequest(generationConfig.model, effectivePrompt, generationConfig.audioInstructions, generationConfig.seedAudio, seedAudioReferences);
                    const spec = NODE_DEFAULT_SIZE[CanvasNodeType.Audio];
                    const isEmptyAudioNode = sourceNode?.type === CanvasNodeType.Audio;
                    const audioId = isEmptyAudioNode ? nodeId : nanoid();
                    const clientAudioTaskId = `client_audio_task_${audioId}_${nanoid()}`;
                    const parent = sourceNode?.position || { x: 0, y: 0 };
                    const audioNode: CanvasNodeData = {
                        id: audioId,
                        type: CanvasNodeType.Audio,
                        title: effectivePrompt.slice(0, 32) || "Generated Audio",
                        position: isEmptyAudioNode ? sourceNode.position : { x: parent.x + (sourceNode?.width || spec.width) + 96, y: parent.y + ((sourceNode?.height || spec.height) - spec.height) / 2 },
                        width: isEmptyAudioNode ? sourceNode.width : spec.width,
                        height: isEmptyAudioNode ? sourceNode.height : spec.height,
                        metadata: { prompt: effectivePrompt, status: NODE_STATUS_LOADING, startedAt: generationStartedAt, progress: 0, audioTaskId: clientAudioTaskId, ...buildAudioGenerationMetadata(generationConfig, sourceNode?.metadata) },
                    };
                    pendingChildIds = [audioId];
                    setNodes((prev) =>
                        isEmptyAudioNode
                            ? prev.map((node) => (node.id === nodeId ? { ...node, title: audioNode.title, metadata: overlayGeneratingMetadata(node.metadata, audioNode.metadata) } : node))
                            : [...prev.map((node) => (node.id === nodeId ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_SUCCESS } } : node)), audioNode],
                    );
                    if (!isEmptyAudioNode) setConnections((prev) => [...prev, { id: nanoid(), fromNodeId: nodeId, toNodeId: audioId }]);
                    await editorWriteRef.current;
                    const task = await createCanvasAudioTask(generationConfig, effectivePrompt, { nodeId: audioId, sourceId: projectId, clientTaskId: clientAudioTaskId, seedAudioReferences, graphVersion }, referenceAudio);
                    if (graphVersion === 1) return;
                    setNodes((prev) => applyCanvasAudioTaskUpdate(prev, audioId, task, generationStartedAt));
                    return;
                }

                let streamed = "";
                const isConfigNode = sourceNode?.type === CanvasNodeType.Config;
                const textCount = isConfigNode ? getGenerationCount(generationConfig.count) : 1;
                const parentConfig = NODE_DEFAULT_SIZE[isConfigNode ? CanvasNodeType.Config : CanvasNodeType.Text];
                const textConfig = NODE_DEFAULT_SIZE[CanvasNodeType.Text];
                const parentPosition = sourceNode?.position || { x: 0, y: 0 };
                const childIds = isConfigNode ? Array.from({ length: textCount }, () => nanoid()) : [];
                pendingChildIds = childIds;
                if (isConfigNode) {
                    const childNodes: CanvasNodeData[] = childIds.map((id, index) => ({
                        id,
                        type: CanvasNodeType.Text,
                        title: effectivePrompt.slice(0, 32) || "Generated Text",
                        position: {
                            x: parentPosition.x + parentConfig.width + 96,
                            y: parentPosition.y + parentConfig.height / 2 - textConfig.height / 2 + (index - (textCount - 1) / 2) * (textConfig.height + 36),
                        },
                        width: textConfig.width,
                        height: textConfig.height,
                        metadata: { prompt: effectivePrompt, status: NODE_STATUS_LOADING, fontSize: 14 },
                    }));
                    setNodes((prev) => [...prev.map((node) => (node.id === nodeId && isConfigNode ? { ...node, metadata: { ...node.metadata, prompt: effectivePrompt, status: NODE_STATUS_LOADING, errorDetails: undefined } } : node)), ...childNodes]);
                    setConnections((prev) => [...prev, ...childIds.map((childId) => ({ id: nanoid(), fromNodeId: nodeId, toNodeId: childId }))]);
                }

                const answers = await Promise.all(
                    (childIds.length ? childIds : [nodeId]).map((targetNodeId) => {
                        let localStreamed = "";
                        return requestImageQuestion(generationConfig, buildNodeChatMessages({ ...generationContext, prompt: effectivePrompt }), (text) => {
                            localStreamed = text;
                            streamed = text;
                            if (isConfigNode) return;
                            setNodes((prev) => prev.map((node) => (node.id === targetNodeId ? { ...node, type: CanvasNodeType.Text, metadata: { ...node.metadata, content: text, status: NODE_STATUS_LOADING } } : node)));
                        }).then((answer) => ({ nodeId: targetNodeId, content: answer || localStreamed }));
                    }),
                );
                const answerByNodeId = new Map(answers.map((item) => [item.nodeId, item.content]));
                setNodes((prev) =>
                    prev.map((node) =>
                        childIds.includes(node.id)
                            ? { ...node, metadata: { ...node.metadata, content: answerByNodeId.get(node.id) || streamed, status: NODE_STATUS_SUCCESS } }
                            : node.id === nodeId && isConfigNode
                              ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_SUCCESS } }
                              : node.id === nodeId
                                ? { ...node, type: CanvasNodeType.Text, title: prompt.slice(0, 32) || "Generated Text", metadata: { ...node.metadata, content: answerByNodeId.get(node.id) || streamed, status: NODE_STATUS_SUCCESS } }
                                : node,
                    ),
                );
            } catch (error) {
                if (error instanceof CanvasGenerationStoppedError || canvasRunTokensRef.current.get(nodeId) !== runToken) return;
                if (graphVersion === 1 && (mode === "image" || mode === "video")) {
                    if (generationEpoch === editorEpochRef.current &&
                        generationSessionVersion === useUserStore.getState().sessionVersion) {
                        message.warning(getErrorMessage(error, "图片请求尚未确认，请查询原任务，勿重复生成"));
                    }
                    return;
                }
                if (typedImage && (generationEpoch !== editorEpochRef.current || generationSessionVersion !== useUserStore.getState().sessionVersion)) return;
                if (error instanceof PendingGenerationTaskError) {
                    setNodes((prev) => applyCanvasTaskUncertainty(prev, error.taskId, error.message));
                    message.warning(error.message);
                    return;
                }
                const errorDetails = error instanceof Error ? error.message : "生成失败";
                message.error(getErrorMessage(errorDetails));
                setNodes((prev) =>
                    prev.map((node) => (node.id === nodeId || pendingChildIds.includes(node.id) ? (node.id === nodeId && !markSourceStatus && !(node.metadata?.imagePromptKind && !node.metadata.content) ? node : { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, errorDetails } }) : node)),
                );
            } finally {
                if (canvasRunTokensRef.current.get(nodeId) === runToken) {
                    canvasRunTokensRef.current.delete(nodeId);
                    typedImageSubmissionsRef.current.delete(nodeId);
                    setRunningNodeId((value) => value === nodeId ? null : value);
                }
            }
        },
        [effectiveConfig, openUserSettings, graphVersion, graphAudioSubmissions, submitGraphAudio,
            graphImageSubmissions, submitGraphImage, graphVideoSubmissions, submitGraphVideo,
            commitEditorPatch, projectId, message, setNodes, setConnections],
    );

    const scenePairSubmissionsRef = useRef(new Set<string>());
    const scenePairMountedRef = useRef(true);
    useEffect(() => {
        scenePairMountedRef.current = true;
        return () => { scenePairMountedRef.current = false; };
    }, []);
    useEffect(() => {
        if (!projectLoaded || !userToken || !userId) return;
        for (const layout of nodes) {
            if (layout.metadata?.scenePairStatus !== "waiting" || scenePairSubmissionsRef.current.has(layout.id)) continue;
            const base = nodes.find((item) => item.id === layout.metadata?.sceneBaseNodeId);
            if (!base || base.metadata?.status === "error") {
                scenePairSubmissionsRef.current.add(layout.id);
                void setNodes((previous) => previous.map((item) => item.id === layout.id ? { ...item, metadata: { ...item.metadata, scenePairStatus: "error", status: "error", errorDetails: "场景基准图未完成，请完成基准图后手动重试俯视图" } } : item)).catch((error) => message.error(getErrorMessage(error, "保存场景依赖状态失败")));
                continue;
            }
            if (base.metadata?.status !== "success" || !base.metadata.content) continue;
            scenePairSubmissionsRef.current.add(layout.id);
            const sessionVersion = useUserStore.getState().sessionVersion;
            void (async () => {
                try {
                    await setNodes((previous) => previous.map((item) => item.id === layout.id ? { ...item, metadata: { ...item.metadata, scenePairStatus: "submitted" } } : item));
                    if (!scenePairMountedRef.current || useUserStore.getState().sessionVersion !== sessionVersion || !nodesRef.current.some((item) => item.id === layout.id)) return;
                    await handleGenerateNode(layout.id, "image", layout.metadata?.prompt || "", { count: 1 });
                } catch (error) {
                    if (scenePairMountedRef.current && useUserStore.getState().sessionVersion === sessionVersion) message.error(getErrorMessage(error, "保存场景关联失败，请手动重试"));
                }
            })();
        }
    }, [nodes, projectLoaded, userToken, userId, handleGenerateNode, setNodes, message]);



    const handleRetryNode = useCallback(
        async (node: CanvasNodeData) => {
            if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
            if (retryAttemptsRef.current.has(node.id)) return;
            node = nodesRef.current.find((item) => item.id === node.id) || node;
            const retryController = new AbortController();
            retryAttemptsRef.current.set(node.id, retryController);
            const retryEpoch = editorEpochRef.current;
            const retrySession = useUserStore.getState().sessionVersion;
            const retryCurrent = () => !retryController.signal.aborted && retryEpoch === editorEpochRef.current && retrySession === useUserStore.getState().sessionVersion && retryAttemptsRef.current.get(node.id) === retryController && nodesRef.current.some((item) => item.id === node.id && !item.metadata?.generationStoppedAt);
            try {
            if (graphVersion === 1 && node.type === CanvasNodeType.Video && !node.metadata?.sequenceOutput) {
                if (graphVideoSubmissions.has(node.id)) {
                    await graphVideoSubmissions.query(node.id);
                } else if (node.metadata?.videoTaskId && node.metadata?.status === NODE_STATUS_LOADING) {
                    await getCanvasGraphVideo(projectId, node.metadata.videoTaskId);
                    if (retryCurrent()) await useCanvasStore.getState().refreshRemoteProjects(projectId);
                } else {
                    await handleGenerateNode(node.id, "video", node.metadata?.prompt || "");
                }
                return;
            }
            if (graphVersion === 1 && graphImageSubmissions.has(node.id)) {
                try { await graphImageSubmissions.query(node.id); }
                catch (error) { if (retryCurrent()) message.warning(getErrorMessage(error, "原图片任务尚未确认，不会重新提交")); }
                return;
            }
            if (graphVersion === 1 && graphAudioSubmissions.has(node.id)) {
                try { await graphAudioSubmissions.query(node.id); }
                catch (error) { if (retryCurrent()) message.warning(getErrorMessage(error, "原任务尚未确认，不会重新提交")); }
                return;
            }
            const taskId = node.metadata?.status === NODE_STATUS_LOADING || node.metadata?.imageTaskPhase === "unconfirmed" || node.metadata?.videoTaskPhase === "unconfirmed" ? node.type === CanvasNodeType.Video ? canvasVideoTaskId(node.metadata)
                : isCanvasImageNodeType(node.type) ? node.metadata?.imageTaskId
                    : node.type === CanvasNodeType.Audio ? node.metadata?.audioTaskId : "" : "";
            if (taskId && (node.type === CanvasNodeType.Video || isCanvasImageNodeType(node.type) || !node.metadata?.errorDetails ||
                graphVersion === 1 && node.type === CanvasNodeType.Audio)) {
                message.info("正在查询原任务，不会重新提交生成");
                try {
                    if (node.type === CanvasNodeType.Video) {
                        const config = buildGenerationConfig(effectiveConfig, node, "video");
                        let task: VideoResponse;
                        try {
                            task = await pollVideoGenerationTaskStatus(config, canvasVideoTaskFromMetadata(node.metadata));
                        } catch (error) {
                            if (!retryCurrent()) return;
                            if (graphVersion !== 0 || !axios.isAxiosError(error) || error.response?.status !== 404) throw error;
                            task = await recoverCanvasVideoTask(projectId, node.id);
                        }
                        if (!retryCurrent()) return;
                        const pollKey = `${retrySession}:${projectId}:${taskId}`;
                        const state = createVideoPollState();
                        videoPollSucceeded(state, task.status);
                        videoPollStatesRef.current.set(pollKey, state);
                        setNodes((previous) => applyCanvasVideoTaskUpdate(previous, node.id, task, config, node.metadata?.startedAt || Date.now(), { width: node.width, height: node.height }));
                    } else if (isCanvasImageNodeType(node.type)) {
                        if (graphVersion === 1) {
                            await getCanvasGraphImage(projectId, taskId);
                            if (retryCurrent()) await useCanvasStore.getState().refreshRemoteProjects(projectId);
                            return;
                        }
                        const task = await pollCanvasImageTaskStatus(taskId);
                        if (retryCurrent()) await setNodes((previous) => applyCanvasImageTaskUpdate(previous, node.id, task, node.metadata?.startedAt || Date.now(), { width: node.width, height: node.height }));
                    } else if (node.type === CanvasNodeType.Audio) {
                        if (graphVersion === 1) {
                            await getCanvasGraphAudio(projectId, taskId);
                            if (retryCurrent()) await useCanvasStore.getState().refreshRemoteProjects(projectId);
                            return;
                        }
                        const task = await pollCanvasAudioTaskStatus(taskId);
                        setNodes((previous) => applyCanvasAudioTaskUpdate(previous, node.id, task, node.metadata?.startedAt || Date.now()));
                    }
                } catch (error) {
                    if (!retryCurrent()) return;
                    if (isCanvasImageNodeType(node.type) && graphVersion !== 1) await setNodes((previous) => canvasImageTaskPollFailure(previous, node.id, taskId, error));
                    const isMissingImageTask = isCanvasImageNodeType(node.type) && isImageTaskNotFound(error);
                    if (isMissingImageTask) message.warning("原任务暂不可用，正在确认是否已受理；请勿重新提交");
                    else message.error(getErrorMessage(error, "查询原任务状态失败，未重新提交生成"));
                }
                return;
            }
            if (node.metadata?.imagePromptKind && !node.metadata.generationType) {
                await handleGenerateNode(node.id, "image", node.metadata.prompt || "", { count: 1 });
                return;
            }
            if (node.metadata?.imageOperation) {
                const operation = imageOperations.find((item) => item.id === node.metadata?.imageOperation?.id);
                if (!operation) { setOperationsNodeId(node.id); return; }
                modal.confirm({ title: "按原参数重新执行？", content: "将保留失败记录并创建新操作；模型任务可能再次计费，费用以实际模型计费为准。", okText: "确认重新执行", cancelText: "取消", onOk: () => retryAdvancedImageOperation(operation) });
                return;
            }
            if (node.type === CanvasNodeType.VideoCompose) {
                startComposeNode(node.id);
                return;
            }
            if (node.type === CanvasNodeType.Video && node.metadata?.sequenceOutput) {
                const sequenceGroup = nodesRef.current.find((item) => item.type === CanvasNodeType.Group && item.metadata?.groupKind === "video-sequence" && item.metadata?.sequenceOutputId === node.id);
                if (sequenceGroup?.metadata?.sequenceComposeId) startComposeNode(sequenceGroup.metadata.sequenceComposeId);
                return;
            }
            const sourceNode = findRetrySourceNode(node.id, nodesRef.current, connectionsRef.current) || node;
            const isPanorama = isPanoramaNodeType(node.type);
            const batchRoot = node.metadata?.batchRootId ? nodesRef.current.find((item) => item.id === node.metadata?.batchRootId) : null;
            const savedImageMetadata = isCanvasImageNodeType(node.type) ? { ...batchRoot?.metadata, ...node.metadata } : undefined;
            const typedSnapshot = savedImageMetadata?.imagePromptGeneration;
            if (savedImageMetadata && typedSnapshot) Object.assign(savedImageMetadata, {
                model: typedSnapshot.model, channelId: typedSnapshot.channelId, size: typedSnapshot.size, quality: typedSnapshot.quality,
                references: typedSnapshot.references, generationType: typedSnapshot.references.length ? "edit" : "generation",
                imagePromptCompiled: typedSnapshot.prompt,
            });
            const hasSavedImageMetadata = Boolean(savedImageMetadata?.generationType);
            const generationConfig =
                hasSavedImageMetadata && savedImageMetadata
                    ? {
                          ...effectiveConfig,
                          model: savedImageMetadata.model || effectiveConfig.imageModel || effectiveConfig.model,
                          imageChannelId: savedImageMetadata.channelId || effectiveConfig.imageChannelId,
                          activeChannelId: savedImageMetadata.channelId || effectiveConfig.imageChannelId,
                          quality: savedImageMetadata.quality || effectiveConfig.quality,
                          size: isPanorama ? PANORAMA_IMAGE_SIZE : savedImageMetadata.size || effectiveConfig.size,
                          count: "1",
                      }
                    : { ...buildGenerationConfig(effectiveConfig, sourceNode, node.type === CanvasNodeType.Text ? "text" : node.type === CanvasNodeType.Video ? "video" : node.type === CanvasNodeType.Audio ? "audio" : "image"), count: "1" };
            if (!isAiConfigReady(generationConfig, generationConfig.model)) {
                openUserSettings("models", true);
                return;
            }
            if (graphVersion === 1 && isCanvasImageNodeType(node.type)) {
                try {
                    const context = hasSavedImageMetadata ? null : await hydrateNodeGenerationContext(
                        buildNodeGenerationContext(sourceNode.id, nodesRef.current, connectionsRef.current,
                            sourceNode.metadata?.prompt || node.metadata?.prompt || ""));
                    const prompt = (isPanorama ? savedImageMetadata?.panoramaFinalPrompt || ""
                        : savedImageMetadata?.prompt || context?.prompt || "").trim();
                    if (!prompt) throw new Error("找不到提示词，尚未提交生成任务");
                    const requestPrompt = savedImageMetadata?.imagePromptCompiled || (isPanorama ? prompt
                        : applyCameraPrompt(prompt, savedImageMetadata?.cameraControl || node.metadata?.cameraControl));
                    const references = hasSavedImageMetadata && savedImageMetadata?.generationType === "edit"
                        ? savedImageMetadata.imagePromptKind ? await restoreKinemaImageReferences(savedImageMetadata)
                            : await resolveMetadataReferences(savedImageMetadata)
                        : context?.referenceImages || [];
                    if (!retryCurrent()) return;
                    await submitGraphImage(node.id, node.id, `client_image_task_${node.id}_${nanoid()}`, {
                        ...generationConfig,
                        quality: isPanorama && generationConfig.quality === "auto" ? "medium" : generationConfig.quality,
                    }, requestPrompt, references || []);
                } catch (error) {
                    if (retryCurrent()) message.warning(getErrorMessage(error,
                        "图片请求尚未确认，请查询原任务，勿重复生成"));
                }
                return;
            }
            if (isCanvasImageNodeType(node.type)) {
                const preparationStartedAt = Date.now();
                const retryImageTaskId = `client_image_task_${node.id}_${nanoid()}`;
                canvasSubmissionStatesRef.current.set(retryImageTaskId, { submitted: false, sourceId: node.id });
                const timer = window.setTimeout(() => retryController.abort(new Error("参考图片准备超时，尚未提交生成任务，请检查参考图后重试。")), 30_000);
                let submittedTaskId = "";
                const prepare = <T,>(operation: Promise<T>) => awaitCanvasImagePreparation(operation, retryController.signal);
                const assertCurrent = () => { if (!retryCurrent()) throw retryController.signal.reason || new StaleSessionError(); };
                setRunningNodeId(node.id);
                try {
                    await prepare(setNodes((previous) => previous.map((item) => item.id === node.id ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_LOADING, generationStoppedAt: undefined, imageTaskId: retryImageTaskId, imageTaskPhase: "preparing", startedAt: preparationStartedAt, errorDetails: undefined, progress: 0 } } : item)));
                    const context = hasSavedImageMetadata ? null : await prepare(hydrateNodeGenerationContext(buildNodeGenerationContext(sourceNode.id, nodesRef.current, connectionsRef.current, sourceNode.metadata?.prompt || node.metadata?.prompt || "")));
                    assertCurrent();
                    const prompt = (isPanorama ? savedImageMetadata?.panoramaFinalPrompt || "" : savedImageMetadata?.prompt || context?.prompt || "").trim();
                    if (!prompt) throw new Error("找不到提示词，尚未提交生成任务");
                    const requestPrompt = savedImageMetadata?.imagePromptCompiled || (isPanorama ? prompt : applyCameraPrompt(prompt, savedImageMetadata?.cameraControl || node.metadata?.cameraControl));
                    const useReferenceImages = savedImageMetadata?.generationType ? savedImageMetadata.generationType === "edit" : Boolean(context?.referenceImages.length);
                    const references = hasSavedImageMetadata && savedImageMetadata
                        ? await prepare(savedImageMetadata.imagePromptKind ? restoreKinemaImageReferences(savedImageMetadata) : resolveMetadataReferences(savedImageMetadata))
                        : useReferenceImages ? context?.referenceImages || [] : [];
                    if (useReferenceImages && !references) throw new Error("参考图片已丢失，尚未提交生成任务");
                    assertCurrent();
                    const retryImages = useReferenceImages ? references || [] : [];
                    const task = await createCanvasImageTask({ ...generationConfig, quality: isPanorama && generationConfig.quality === "auto" ? "medium" : generationConfig.quality }, requestPrompt, retryImages, {
                        nodeId: node.id, sourceId: projectId, clientTaskId: retryImageTaskId, signal: retryController.signal,
                        onSubmitting: async () => {
                            assertCurrent();
                            await beforeCanvasSubmission(node.id, retryImageTaskId);
                            window.clearTimeout(timer);
                            await prepare(setNodes((previous) => previous.map((item) => item.id === node.id ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_LOADING, imageTaskPhase: "submitting", imageTaskId: retryImageTaskId, imageTaskConfirmationStartedAt: undefined, startedAt: Date.now(), errorDetails: undefined } } : item)));
                            assertCurrent();
                            submittedTaskId = retryImageTaskId;
                        },
                    });
                    assertCurrent();
                    await setNodes((previous) => {
                        if (!retryCurrent() || !previous.some((item) => item.id === node.id && matchesCanvasImageTask(item, retryImageTaskId))) return previous;
                        return applyCanvasImageTaskUpdate(previous, node.id, task, preparationStartedAt, { width: node.width, height: node.height });
                    });
                } catch (error) {
                    const active = retryEpoch === editorEpochRef.current && retrySession === useUserStore.getState().sessionVersion && retryAttemptsRef.current.get(node.id) === retryController;
                    if (!active) return;
                    if (error instanceof PendingGenerationTaskError && submittedTaskId) {
                        await setNodes((previous) => previous.map((item) => item.id === node.id && matchesCanvasImageTask(item, submittedTaskId) ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_LOADING, imageTaskPhase: "confirming", imageTaskConfirmationStartedAt: Date.now(), errorDetails: "正在确认任务是否已受理，请勿重复提交。" } } : item));
                        message.warning("暂时无法确认任务是否已受理，将限时查询原任务，请勿重复提交。");
                    } else {
                        const errorDetails = submittedTaskId ? getErrorMessage(error, "图片任务提交失败") : `${getErrorMessage(error, "参考图准备失败")}；尚未提交生成任务，请检查参考图后重试。`;
                        await setNodes((previous) => previous.map((item) => item.id === node.id && (!submittedTaskId || matchesCanvasImageTask(item, submittedTaskId)) ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_ERROR, imageTaskPhase: undefined, imageTaskConfirmationStartedAt: undefined, errorDetails } } : item));
                        message.error(getErrorMessage(errorDetails, "任务未提交，请检查参考图后重试"));
                    }
                } finally {
                    window.clearTimeout(timer);
                    if (retryAttemptsRef.current.get(node.id) === retryController && retryEpoch === editorEpochRef.current && retrySession === useUserStore.getState().sessionVersion) setRunningNodeId((value) => value === node.id ? null : value);
                }
                return;
            }

            const context = hasSavedImageMetadata ? null : await hydrateNodeGenerationContext(buildNodeGenerationContext(sourceNode.id, nodesRef.current, connectionsRef.current, sourceNode.metadata?.prompt || node.metadata?.prompt || "", node.type === CanvasNodeType.Audio ? generationConfig : undefined));
            if (!retryCurrent()) return;
            const prompt = (isPanorama ? savedImageMetadata?.panoramaFinalPrompt || "" : savedImageMetadata?.prompt || context?.prompt || "").trim();
            const requestPrompt = savedImageMetadata?.imagePromptCompiled || (isPanorama ? prompt : applyCameraPrompt(prompt, savedImageMetadata?.cameraControl || node.metadata?.cameraControl));
            if (!prompt) {
                message.warning("找不到提示词，无法重试");
                return;
            }
            const generationType = savedImageMetadata?.generationType;
            const useReferenceImages = generationType ? generationType === "edit" : Boolean(context?.referenceImages.length);
            let retryReferenceImages: ReferenceImage[] | null;
            try {
                retryReferenceImages = hasSavedImageMetadata && savedImageMetadata
                    ? savedImageMetadata.imagePromptKind ? await restoreKinemaImageReferences(savedImageMetadata) : await resolveMetadataReferences(savedImageMetadata)
                    : useReferenceImages ? (context?.referenceImages.length ? context.referenceImages : sourceNodeReferenceImages(batchRoot || sourceNode)) : [];
            } catch (error) {
                message.error(getErrorMessage(error, "读取原参考图失败，未重新提交任务"));
                return;
            }
            if (useReferenceImages && !retryReferenceImages) {
                message.error("参考图片已丢失，无法继续重试");
                setNodes((prev) => prev.map((item) => (item.id === node.id ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_ERROR, errorDetails: "参考图片已丢失，无法继续重试" } } : item)));
                return;
            }
            const retryImages = retryReferenceImages || [];
            if (graphVersion === 1 && node.type === CanvasNodeType.Audio && context) {
                if (!retryCurrent()) return;
                try { await submitGraphAudio(sourceNode.id, generationConfig, prompt, context, node.id); }
                catch (error) { if (retryCurrent()) message.warning(getErrorMessage(error, "音频请求尚未确认，请查询原任务")); }
                return;
            }
            const sequenceGroupId = nodesRef.current.find((item) => item.type === CanvasNodeType.Group && item.metadata?.groupKind === "video-sequence" && (item.id === node.metadata?.sequenceGroupId || item.metadata?.sequenceOutputId === node.id))?.id;
            const sequenceOutputId = sequenceGroupId ? nodesRef.current.find((item) => item.id === sequenceGroupId)?.metadata?.sequenceOutputId : undefined;
            const retryStartedAt = Date.now();

            setRunningNodeId(node.id);
            const retryVideoTaskId = node.type === CanvasNodeType.Video ? `client_video_task_${node.id}_${nanoid()}` : "";
            if (retryVideoTaskId) canvasSubmissionStatesRef.current.set(retryVideoTaskId, { submitted: false, sourceId: node.id });
            const isSequenceComposeRetry = node.metadata?.sequenceStatus === "error" && Boolean(node.metadata?.sequenceOutputId);
            const retryAudioTaskId = node.type === CanvasNodeType.Audio ? `client_audio_task_${node.id}_${nanoid()}` : "";
            setNodes((prev) =>
                prev.map((item) =>
                    item.id === node.id
                        ? {
                              ...item,
                              metadata: {
                                  ...item.metadata,
                                  status: NODE_STATUS_LOADING,
                                  generationStoppedAt: undefined,
                                  errorDetails: undefined,
                                  ...(isSequenceComposeRetry ? {} : { content: undefined, storageKey: "" }),
                                  progress: 0,
                                  startedAt: retryStartedAt,
                                  ...(item.type === CanvasNodeType.Video ? { videoTaskId: retryVideoTaskId, videoTaskVideoId: undefined } : {}),
                                  ...(item.type === CanvasNodeType.Audio ? { audioTaskId: retryAudioTaskId, audioTaskResultId: undefined } : {}),
                              },
                          }
                        : item.id === sequenceGroupId || item.id === sequenceOutputId
                          ? {
                                ...item,
                                metadata: {
                                    ...item.metadata,
                                    status: NODE_STATUS_LOADING,
                                    sequenceStatus: isSequenceComposeRetry ? "composing" : "generating",
                                    errorDetails: undefined,
                                    progress: 0,
                                    startedAt: retryStartedAt,
                                    ...(item.id === sequenceOutputId && !isSequenceComposeRetry ? { content: undefined, storageKey: "", videoTaskId: undefined, videoTaskVideoId: undefined } : {}),
                                },
                            }
                          : item,
                ),
            );

            try {
                if (node.type === CanvasNodeType.Text) {
                    if (!context) return;
                    let streamed = "";
                    const answer = await requestImageQuestion(generationConfig, buildNodeChatMessages({ ...context, prompt }), (text) => {
                        streamed = text;
                        setNodes((prev) => prev.map((item) => (item.id === node.id ? { ...item, type: CanvasNodeType.Text, metadata: { ...item.metadata, content: text, status: NODE_STATUS_LOADING } } : item)));
                    });
                    setNodes((prev) => prev.map((item) => (item.id === node.id ? { ...item, type: CanvasNodeType.Text, metadata: { ...item.metadata, content: answer || streamed, prompt, status: NODE_STATUS_SUCCESS } } : item)));
                    return;
                }
                if (node.type === CanvasNodeType.Video) {
                    if (isSequenceComposeRetry) return;
                    const videoGenerationConfig = context ? withCanvasVideoAdvancedConfig(generationConfig, context) : generationConfig;
                    const capability = videoCapabilityForModel(videoGenerationConfig.model);
                    const frameReferencesEnabled = capability ? capability.inputs.first_frame.maxCount > 0 :
                        supportsVideoFrameReferences(videoGenerationConfig.model, channelProtocolForConfig(videoGenerationConfig));
                    const firstFrame = frameReferencesEnabled ? context?.firstFrame || null : null;
                    const lastFrame = frameReferencesEnabled ? context?.lastFrame || null : null;
                    const references = frameReferencesEnabled ? retryImages : [...retryImages, ...[context?.firstFrame, context?.lastFrame].filter((image): image is ReferenceImage => Boolean(image))];
                    await editorWriteRef.current;
                    const created = await createVideoGenerationTask(videoGenerationConfig, requestPrompt, { references, firstFrame, lastFrame, videoReferences: context?.referenceVideos || [], audioReferences: context?.referenceAudios || [] }, undefined, {
                        clientTaskId: retryVideoTaskId,
                        source: "canvas",
                        sourceId: projectId,
                        onSubmitting: () => beforeCanvasSubmission(node.id, retryVideoTaskId),
                    });
                    if (!retryCurrent()) return;
                    setNodes((prev) => applyCanvasVideoTaskUpdate(prev, node.id, created.task, videoGenerationConfig, retryStartedAt, { width: node.width, height: node.height }));
                    const uploaded = await persistCompletedCanvasVideo(node.id, created.task);
                    if (uploaded)
                        setNodes((prev) =>
                            prev.map((item) =>
                                item.id === node.id && canvasGenerationCurrent(item, retryStartedAt)
                                    ? { ...item, metadata: { ...item.metadata, content: uploaded.url, thumbnailUrl: uploaded.thumbnailUrl, storageKey: uploaded.storageKey, bytes: uploaded.bytes, mimeType: uploaded.mimeType || "video/mp4" } }
                                    : item,
                            ),
                        );
                    return;
                }
                if (node.type === CanvasNodeType.Audio) {
                    const referenceAudio = selectMiMoVoiceCloneReference(generationConfig, sourceNode?.metadata, context?.referenceAudios || []);
                    const seedAudioReferences = isSeedAudioModel(generationConfig.model) ? selectSeedAudioReferences(sourceNode.id, nodesRef.current, connectionsRef.current, generationConfig.seedAudio) : undefined;
                    await editorWriteRef.current;
                    const task = await createCanvasAudioTask(generationConfig, prompt, { nodeId: node.id, sourceId: projectId, clientTaskId: retryAudioTaskId, seedAudioReferences, graphVersion }, referenceAudio);
                    if (graphVersion === 1) return;
                    setNodes((prev) =>
                        applyCanvasAudioTaskUpdate(
                            prev.map((item) => (item.id === node.id ? { ...item, metadata: { ...item.metadata, prompt, ...buildAudioGenerationMetadata(generationConfig, sourceNode?.metadata) } } : item)),
                            node.id,
                            task,
                            retryStartedAt,
                        ),
                    );
                    return;
                }

            } catch (error) {
                if (!retryCurrent() || error instanceof CanvasGenerationStoppedError) return;
                if (error instanceof PendingGenerationTaskError) {
                    setNodes((prev) => applyCanvasTaskUncertainty(prev, error.taskId, error.message));
                    message.warning(error.message);
                    return;
                }
                const errorDetails = error instanceof Error ? error.message : "生成失败";
                message.error(getErrorMessage(errorDetails));
                setNodes((prev) => prev.map((item) => (item.id === node.id ? { ...item, metadata: { ...item.metadata, status: NODE_STATUS_ERROR, errorDetails } } : item)));
            } finally {
                if (retryAttemptsRef.current.get(node.id) === retryController) setRunningNodeId((value) => value === node.id ? null : value);
            }
            } finally {
                if (retryAttemptsRef.current.get(node.id) === retryController) retryAttemptsRef.current.delete(node.id);
            }
        },
        [effectiveConfig, handleGenerateNode, imageOperations, message, modal, openUserSettings, projectId,
            retryAdvancedImageOperation, startComposeNode, graphVersion, graphAudioSubmissions, submitGraphAudio,
            graphImageSubmissions, submitGraphImage, graphVideoSubmissions, handleGenerateNode, setNodes],
    );

    const insertAssistantImage = useCallback(
        async (image: CanvasAssistantImage, position?: Position, nodeId?: string) => {
            const storedImage = { url: image.dataUrl, storageKey: image.storageKey || "", width: image.width || 0, height: image.height || 0, bytes: image.bytes || 0, mimeType: image.mimeType || "image/png" };
            const meta = storedImage.width > 0 && storedImage.height > 0 ? storedImage : await readImageMeta(storedImage.url);
            const config = fitNodeSize(meta.width, meta.height);
            const center = position || screenToCanvas((containerRef.current?.getBoundingClientRect().left || 0) + size.width / 2, (containerRef.current?.getBoundingClientRect().top || 0) + size.height / 2);
            const id = nodeId || `image-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
            const node: CanvasNodeData = {
                id,
                type: CanvasNodeType.Image,
                title: image.prompt.slice(0, 32) || "Generated Image",
                position: { x: center.x - config.width / 2, y: center.y - config.height / 2 },
                width: config.width,
                height: config.height,
                metadata: { ...imageMetadata({ ...storedImage, width: meta.width, height: meta.height }), prompt: image.prompt },
            };

            setNodes((prev) => [...prev, node]);
            setSelectedNodeIds(new Set([id]));
            setSelectedConnectionId(null);
            setDialogNodeId(id);
        },
        [screenToCanvas, size.height, size.width],
    );

    const insertAssetAtRef = useRef(insertAssetAt);
    useLayoutEffect(() => {
        insertAssetAtRef.current = insertAssetAt;
    });

    useEffect(() => {
        if (!projectLoaded || consumedAgentRequestProjectRef.current === projectId) return;
        const request = useCanvasStore.getState().openProject(projectId)?.pendingAgentRequest;
        if (!request) return;
        consumedAgentRequestProjectRef.current = projectId;

        void (async () => {
            const center = getCanvasCenter();
            const references: CanvasAssistantReference[] = [];
            for (const [index, asset] of request.assets.entries()) {
                let payload = asset.payload;

                const position = { x: center.x + (index - (request.assets.length - 1) / 2) * 360, y: center.y };
                await insertAssetAtRef.current(payload, position, asset.nodeId);
                references.push(payload.kind === "image" ? { ...asset.reference, dataUrl: payload.dataUrl } : payload.kind === "video" || payload.kind === "audio" ? { ...asset.reference, url: payload.url } : asset.reference);
            }
            await editorWriteRef.current;
            await updateProject(projectId, { pendingAgentRequest: undefined });
            setInitialAgentRequest({ prompt: request.prompt, references, skillIds: request.skillIds });
        })().catch((error) => {
            consumedAgentRequestProjectRef.current = null;
            message.error(getErrorMessage(error, "首页素材插入失败"));
        });
    }, [getCanvasCenter, message, projectId, projectLoaded, updateProject]);
    const handleAssetInsert = useCallback((payload: InsertAssetPayload) => {
        const position = assetInsertPositionRef.current || undefined;
        assetInsertPositionRef.current = null;
        void insertAssetAtRef.current(payload, position);
        setAssetPickerOpen(false);
    }, []);

    const focusNode = useCallback(
        (nodeId: string) => {
            const node = nodesRef.current.find((item) => item.id === nodeId);
            if (!node) return;
            const rootId = node.metadata?.batchRootId;
            if (rootId && !nodesRef.current.find((item) => item.id === rootId)?.metadata?.imageBatchExpanded) {
                toggleBatchExpanded(rootId);
            }
            const worldX = node.position.x + node.width / 2;
            const worldY = node.position.y + node.height / 2;
            const k = Math.min(Math.max(Math.min((size.width * 0.6) / node.width, (size.height * 0.6) / node.height), 0.05), 1);
            const target = { x: size.width / 2 - worldX * k, y: size.height / 2 - worldY * k, k };
            setSelectedNodeIds(new Set([node.id]));
            setSelectedConnectionId(null);
            setContextMenu(null);
            if (focusAnimationRef.current) cancelAnimationFrame(focusAnimationRef.current);
            const start = { ...viewportRef.current };
            const duration = 450;
            let startTime: number | null = null;
            const step = (now: number) => {
                if (!startTime) startTime = now;
                const progress = Math.min(1, (now - startTime) / duration);
                const eased = 1 - Math.pow(1 - progress, 3);
                const next = { x: start.x + (target.x - start.x) * eased, y: start.y + (target.y - start.y) * eased, k: start.k + (target.k - start.k) * eased };
                viewportRef.current = next;
                setViewport(next);
                focusAnimationRef.current = progress < 1 ? requestAnimationFrame(step) : null;
            };
            focusAnimationRef.current = requestAnimationFrame(step);
        },
        [size.height, size.width, toggleBatchExpanded],
    );

    useEffect(
        () => () => {
            if (focusAnimationRef.current) cancelAnimationFrame(focusAnimationRef.current);
        },
        [],
    );

    if (!projectLoaded) return <CanvasRefreshShell />;
    const projectHeader = <CanvasProjectHeader
        floating={!sidePanel.open}
        title={currentProject?.title || "未命名画布"}
        titleDraft={titleDraft}
        isTitleEditing={titleEditing}
        onTitleDraftChange={setTitleDraft}
        onStartTitleEditing={startTitleEditing}
        onFinishTitleEditing={finishTitleEditing}
        onCancelTitleEditing={() => setTitleEditing(false)}
        canUndo={historyState.canUndo}
        canRedo={historyState.canRedo}
        onHome={() => router.push("/")}
        onProjects={() => window.history.pushState(null, "", "/canvas")}
        onCreateProject={createAndOpenProject}
        onDeleteProject={deleteCurrentProject}
        onImportImage={() => handleUploadRequest()}
        onUndo={undoCanvas}
        onRedo={redoCanvas}
    />;
    return (
        <main
            className="relative flex h-full min-h-0 overflow-hidden"
            aria-labelledby="canvas-editor-title"
            aria-busy={resolvingDraft}
            inert={resolvingDraft}
            style={{ background: theme.canvas.background, color: theme.node.text }}
            onPointerDownCapture={(event) => {
                const panel = document.querySelector("[data-canvas-agent-panel]");
                const selection = window.getSelection();
                if (selection?.toString() && panel?.contains(selection.anchorNode) && !panel.contains(event.target as Node)) selection.removeAllRanges();
            }}
        >
            <h1 id="canvas-editor-title" className="sr-only">{currentProject?.title || "未命名画布"}</h1>
            <CanvasSidePanel
                header={sidePanel.open ? projectHeader : null}
                onCollapse={() => setSidePanel((current) => ({ ...current, open: false }))}
                nodes={nodes}
                selectedNodeIds={selectedNodeIds}
                open={sidePanel.open}
                width={sidePanel.width}
                onWidthChange={(width) => setSidePanel((current) => ({ ...current, width }))}
                onFocusNode={focusNode}
                onAssetDragStart={(payload) => {
                    draggedAssetPayloadRef.current = payload;
                }}
                onAssetDragEnd={() => {
                    window.setTimeout(() => {
                        draggedAssetPayloadRef.current = null;
                    }, 0);
                }}
            />
            <section className="relative min-w-0 flex-1 overflow-hidden">
                <CanvasTopBar header={!sidePanel.open ? projectHeader : undefined}
                    publishAction={<PublishShowcaseButton canvas source={{ type: "canvas", projectId,
                        title: currentProject?.title }} disabled={Boolean(conflict || hasFailedDraft || hasRemoteUpdate)} />} />
                {conflict || hasRemoteUpdate || hasFailedDraft ? (
                    <div role="status" aria-live="polite" className="absolute left-3 right-3 top-16 z-[90] mx-auto flex max-w-3xl flex-wrap items-center gap-3 rounded-2xl border px-4 py-3 shadow-[var(--canvas-shadow)]" style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }}>
                        <span aria-hidden className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full border text-sm font-semibold" style={{ borderColor: theme.node.stroke }}>!</span>
                        <div className="min-w-40 flex-1">
                            <p className="text-sm font-medium">{conflict?.reason === "deleted" ? "此画布已在其他设备删除" : conflict ? "画布版本冲突，草稿已保留" : hasRemoteUpdate ? "其他设备有更新，当前输入未被覆盖" : "保存失败，当前草稿尚未同步"}</p>
                            <p className="mt-0.5 text-xs opacity-65">{conflict?.reason === "deleted" ? "已停止向原项目保存，另存后可继续编辑。" : "加载最新会放弃当前草稿；也可以将草稿保存为独立项目。"}</p>
                        </div>
                        <div className="flex shrink-0 gap-2">
                            <Button size="small" disabled={resolvingDraft} onClick={loadLatestProject}>加载最新</Button>
                            <Button size="small" type="primary" loading={resolvingDraft} onClick={() => void saveDraftAsProject()}>另存草稿</Button>
                        </div>
                    </div>
                ) : null}
                {workspaceError && !conflict ? <div role="status" aria-live="polite" className="absolute bottom-24 left-3 z-[90] flex max-w-md items-center gap-3 px-3 py-2 text-xs" style={{ background: theme.node.fill, color: theme.node.text }}>
                    <span>布局或状态尚未同步：{workspaceError}</span>
                    <Button size="small" type="text" onClick={() => { void retryWorkspaceSync(projectId).catch(() => {}); }}>重试同步</Button>
                </div> : null}
                {graphReadError && graphVersion === 1 ? <div role="status" aria-live="polite" className="absolute bottom-16 left-3 z-[90] max-w-md px-3 py-2 text-xs" style={{ background: theme.node.fill, color: theme.node.text }}>
                    任务状态尚未确认：{graphReadError}。保留已确认内容，仅重试查询。
                </div> : null}
                {graphVersion === 1 ? <div className="absolute bottom-32 left-3 z-[90] flex max-w-md flex-col gap-2">
                    {[{ label: "音频", submissions: graphAudioSubmissions },
                        { label: "图片", submissions: graphImageSubmissions },
                        { label: "视频", submissions: graphVideoSubmissions }].flatMap(({ label, submissions }) =>
                        submissions.list().filter((entry) => entry.isCurrent()).map((entry) =>
                        <div key={entry.requestId} role="status" className="flex items-center gap-2 px-3 py-2 text-xs"
                            style={{ background: theme.node.fill, color: theme.node.text }}>
                            <span>{entry.phase === "submitting" ? `正在提交${label}请求` : `${label}请求已发出，仅查询原任务`}</span>
                            <Button size="small" type="text" disabled={entry.phase === "submitting"}
                                onClick={() => void submissions.query(entry.nodeId).catch((error) => {
                                    if (entry.isCurrent()) message.warning(getErrorMessage(error, "暂未确认原任务，不会重新提交"));
                                })}>查询原任务</Button>
                        </div>))}
                </div> : null}

                <InfiniteCanvas
                    containerRef={containerRef}
                    viewport={viewport}
                    tool={canvasTool}
                    backgroundMode={backgroundMode}
                    onViewportChange={(next) => {
                        setViewport(next);
                        setContextMenu(null);
                    }}
                    onCanvasMouseDown={(event) => {
                        if (!referencePickerNodeId) handleCanvasMouseDown(event);
                    }}
                    onCanvasDeselect={referencePickerNodeId ? undefined : deselectCanvas}
                    onCanvasDoubleClick={(event) => {
                        if (referencePickerNodeId) return;
                        setContextMenu(null);
                        setNodeCreatePosition(screenToCanvas(event.clientX, event.clientY));
                    }}
                    onContextMenu={handleCanvasContextMenu}
                    onDrop={handleDrop}
                >
                    <svg className="absolute left-0 top-0 h-[10000px] w-[10000px] overflow-visible" style={{ pointerEvents: "none", transform: "translateZ(0)", zIndex: 6 }}>
                        {connections
                            .filter((connection) => {
                                const from = nodeById.get(connection.fromNodeId);
                                const to = nodeById.get(connection.toNodeId);
                                const sequenceGroup = to?.metadata?.groupId ? nodeById.get(to.metadata.groupId) : null;
                                const hiddenSequenceSourceEdge = Boolean(sequenceGroup?.metadata?.groupKind === "video-sequence" && from && from.id !== sequenceGroup.id && to?.metadata?.groupId === sequenceGroup.id);
                                return Boolean(from && to && !hiddenSequenceSourceEdge && !isHiddenBatchConnectionEndpoint(from, nodes) && !isHiddenBatchConnectionEndpoint(to, nodes));
                            })
                            .map((connection) => {
                                const from = nodeById.get(connection.fromNodeId);
                                const to = nodeById.get(connection.toNodeId);
                                if (!from || !to) return null;

                                return (
                                    <ConnectionPath
                                        key={connection.id}
                                        connection={connection}
                                        from={from}
                                        to={to}
                                        active={selectedConnectionId === connection.id || relatedHighlight.connectionIds.has(connection.id)}
                                        onSelect={() => {
                                            setSelectedConnectionId(connection.id);
                                            setSelectedNodeIds(new Set());
                                            setToolbarNodeId(null);
                                            setContextMenu(null);
                                        }}
                                        onContextMenu={(event) => {
                                            setSelectedConnectionId(connection.id);
                                            setSelectedNodeIds(new Set());
                                            setToolbarNodeId(null);
                                            setContextMenu({ type: "connection", x: event.clientX, y: event.clientY, connectionId: connection.id });
                                        }}
                                    />
                                );
                            })}
                        {connectingParams ? <ActiveConnectionPath node={nodeById.get(connectingParams.nodeId)} handle={connectingParams} mouseWorld={mouseWorld} target={connectionTargetNodeId ? nodeById.get(connectionTargetNodeId) : undefined} /> : null}
                    </svg>

                    {renderedNodes.map((node) => (
                        <CanvasNode
                            key={`${remoteSnapshotVersion}:${node.id}`}
                            data={node}
                            scale={viewport.k}
                            isSelected={selectedNodeIds.has(node.id)}
                            isRelated={relatedHighlight.nodeIds.has(node.id)}
                            isFocusRelated={activeNodeId === node.id}
                            isConnectionTarget={connectionTargetNodeId === node.id}
                            isConnecting={Boolean(connectingParams)}
                            referenceSelectionState={!referencePickerNodeId ? undefined : node.id === referencePickerNodeId ? "target" : referenceConnectedNodeIds.has(node.id) || !isCanvasReferenceNode(node) ? "disabled" : "available"}
                            textSelectionEnabled={textSelectionNodeId === node.id}
                            titleEditRequestNonce={editingTitleNodeId === node.id ? titleEditRequestNonce : 0}
                            isTextEditorOpen={editingNodeId === node.id}
                            onCloseTextEditor={() => setEditingNodeId(null)}
                            showPanel={dialogNodeId === node.id && !selectionBox}
                            batchCount={batchChildCountById.get(node.id) || 0}
                            groupChildCount={groupChildCountById.get(node.id) || 0}
                            groupPreview={node.metadata?.imageGroup || node.metadata?.groupKind === "video-sequence" ? groupPreviewById.get(node.id) : undefined}
                            isGroupDropTarget={dropTargetGroupId === node.id}
                            batchExpanded={Boolean(node.metadata?.groupKind === "video-sequence" ? node.metadata.sequenceExpanded : node.metadata?.imageBatchExpanded)}
                            batchClosing={Boolean(node.metadata?.batchRootId && collapsingBatchIds.has(node.metadata.batchRootId))}
                            batchOpening={openingBatchIds.has(node.id)}
                            batchRecovering={collapsingBatchIds.has(node.id)}
                            batchMotion={batchMotionById.get(node.id)}
                            showImageInfo={showImageInfo}
                            mentionReferences={mentionReferencesByNodeId.get(node.id) || []}
                            composeSources={composeSourcesByNodeId.get(node.id)}
                            onCompose={node.type === CanvasNodeType.VideoCompose ? () => startComposeNode(node.id) : undefined}
                            videoNumber={node.type === CanvasNodeType.Video ? videoNumbers.get(node.id) : undefined}
                            onVideoNumberChange={node.type === CanvasNodeType.Video ? (value) => changeVideoNumber(node.id, value) : undefined}
                            now={
                                node.metadata?.status === NODE_STATUS_LOADING &&
                                !node.metadata.content &&
                                (node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose || isCanvasImageNodeType(node.type) || node.type === CanvasNodeType.Audio)
                                    ? canvasNow
                                    : undefined
                            }
                            renderPanel={(panelNode) =>
                                panelNode.type === CanvasNodeType.Config ? (
                                    <CanvasConfigComposer
                                        value={panelNode.metadata?.composerContent ?? panelNode.metadata?.prompt ?? ""}
                                        inputs={configInputsById.get(panelNode.id) || []}
                                        onChange={(composerContent) => handleConfigNodeChange(panelNode.id, { composerContent })}
                                        onClose={() => setDialogNodeId(null)}
                                    />
                                ) : panelNode.type === CanvasNodeType.Director ? null : (
                                    <CanvasNodePromptPanel
                                        node={panelNode}
                                        isRunning={runningNodeId === panelNode.id}
                                        mentionReferences={mentionReferencesByNodeId.get(panelNode.id) || []}
                                        connectedNodes={connectedNodesByNodeId.get(panelNode.id) || []}
                                        videoFrameOptions={videoFrameOptionsByNodeId.get(panelNode.id) || []}
                                        videoResourceOptions={videoResourceOptionsByNodeId.get(panelNode.id) || []}
                                        onPromptChange={handleNodePromptChange}
                                        onConfigChange={handleConfigNodeChange}
                                        onGenerate={handleGenerateNode}
                                        onDisconnectReference={disconnectNodeReference}
                                        onContextMenuOpen={() => setContextMenu(null)}
                                        onContextMenuError={(content) => message.warning(content)}
                                        onStartReferenceSelection={startNodeReferenceSelection}
                                        onImageSettingsOpenChange={(open) => {
                                            setNodeImageSettingsOpen(open);
                                            if (open) setToolbarNodeId(null);
                                        }}
                                    />
                                )
                            }
                            renderNodeContent={(contentNode) =>
                                contentNode.type === CanvasNodeType.Director ? (
                                    <CanvasDirectorNodePanel onOpen={() => setOpenDirectorNodeId(contentNode.id)} />
                                ) : (
                                    <CanvasConfigNodePanel
                                        node={contentNode}
                                        isRunning={runningNodeId === contentNode.id}
                                        inputSummary={getInputSummary(configInputsById.get(contentNode.id) || [])}
                                        videoFrameOptions={videoFrameOptionsByNodeId.get(contentNode.id) || []}
                                        videoResourceOptions={videoResourceOptionsByNodeId.get(contentNode.id) || []}
                                        onConfigChange={handleConfigNodeChange}
                                        onComposerToggle={() => setDialogNodeId((current) => (current === contentNode.id ? null : contentNode.id))}
                                        onGenerate={(nodeId) => {
                                            const target = nodesRef.current.find((item) => item.id === nodeId);
                                            void handleGenerateNode(nodeId, target?.metadata?.generationMode || "image", target?.metadata?.composerContent ?? target?.metadata?.prompt ?? "", { count: Number(target?.metadata?.count) || undefined });
                                        }}
                                    />
                                )
                            }
                            onMouseDown={handleNodeMouseDown}
                            onHoverStart={(nodeId) => {
                                if (nodeDraggingRef.current) return;
                                setHoveredNodeId(nodeId);
                            }}
                            onHoverEnd={(nodeId) => {
                                setHoveredNodeId((current) => (current === nodeId ? null : current));
                            }}
                            onConnectStart={handleConnectStart}
                            onResize={handleNodeResize}
                            onResizeEnd={finishNodeResize}
                            onContentChange={handleNodeContentChange}
                            onTitleChange={handleNodeTitleChange}
                            onToggleBatch={toggleBatchExpanded}
                            onOpenTextEditor={openTextEditor}
                            onSetBatchPrimary={setBatchPrimary}
                            onRetry={(node) => void handleRetryNode(node)}
                            onStop={(node) => void handleStopNode(node)}
                            onViewImage={(node) => setPreviewNodeId(node.id)}
                            onSelectReference={selectNodeReference}
                            onContextMenu={(event, id) => {
                                event.preventDefault();
                                event.stopPropagation();
                                const nextSelection = selectedNodeIdsRef.current.has(id) ? new Set(selectedNodeIdsRef.current) : new Set([id]);
                                selectedNodeIdsRef.current = nextSelection;
                                setSelectedNodeIds(nextSelection);
                                setContextMenu({ type: "node", x: event.clientX, y: event.clientY, nodeId: id });
                            }}
                        />
                    ))}

                    {referencePickerNodeId ? (
                        <button
                            type="button"
                            className="absolute left-1/2 top-4 z-[90] -translate-x-1/2 rounded-md px-4 py-2 text-sm font-medium"
                            style={{ color: theme.node.text }}
                            onClick={exitNodeReferenceSelection}
                        >
                            从画布选择参考 · ESC 返回输入框
                        </button>
                    ) : null}

                    {selectionBox ? (
                        <svg
                            className="pointer-events-none absolute z-[100] overflow-visible"
                            style={{
                                left: Math.min(selectionBox.startWorldX, selectionBox.currentWorldX),
                                top: Math.min(selectionBox.startWorldY, selectionBox.currentWorldY),
                                width: Math.abs(selectionBox.currentWorldX - selectionBox.startWorldX),
                                height: Math.abs(selectionBox.currentWorldY - selectionBox.startWorldY),
                            }}
                        >
                            <rect width="100%" height="100%" fill={theme.canvas.selectionFill} stroke={theme.canvas.selectionStroke} strokeWidth={1.5 / viewport.k} strokeDasharray={`${10 / viewport.k} ${6 / viewport.k}`} />
                        </svg>
                    ) : null}
                    {pendingConnectionCreate ? <ConnectionCreateMenu pending={pendingConnectionCreate} onCreate={(type) => createConnectedNode(type, pendingConnectionCreate)} onClose={cancelPendingConnectionCreate} /> : null}
                    {nodeCreatePosition ? (
                        <NodeCreateMenu
                            position={nodeCreatePosition}
                            onCreate={(type) => {
                                createNode(type, nodeCreatePosition);
                                setNodeCreatePosition(null);
                            }}
                            onCreateImageGroup={() => {
                                const group = createCanvasNode(CanvasNodeType.Group, nodeCreatePosition, { imageGroup: true });
                                group.title = "图片组";
                                setNodes((prev) => [...prev, group]);
                                setSelectedNodeIds(new Set([group.id]));
                                setSelectedConnectionId(null);
                                setNodeCreatePosition(null);
                            }}
                            onUpload={() => {
                                handleUploadRequest(undefined, nodeCreatePosition);
                                setNodeCreatePosition(null);
                            }}
                            onOpenAssetLibrary={() => {
                                assetInsertPositionRef.current = nodeCreatePosition;
                                setNodeCreatePosition(null);
                                setAssetPickerTab("library");
                                setAssetPickerOpen(true);
                            }}
                            onClose={() => setNodeCreatePosition(null)}
                        />
                    ) : null}
                </InfiniteCanvas>

                {openDirectorNode?.type === CanvasNodeType.Director ? (
                    <CanvasDirector
                        nodeId={openDirectorNode.id}
                        project={openDirectorNode.metadata?.directorProject}
                        panoramas={directorPanoramasByNodeId.get(openDirectorNode.id) || []}
                        theme={colorTheme}
                        onClose={() => setOpenDirectorNodeId(null)}
                        onProjectChange={handleDirectorProjectChange}
                        onPanoramaRemoved={handleDirectorPanoramaRemoved}
                        onCapturesSent={handleDirectorCapturesSent}
                        onVideoSent={handleDirectorVideoSent}
                    />
                ) : null}

                <CanvasNodeHoverToolbar
                    node={isNodeDragging || nodeImageSettingsOpen ? null : toolbarNode}
                    canExtractAudio={Boolean(resolveCanvasVideoAudioSource(toolbarNode, nodes))}
                    viewport={viewport}
                    onKeep={keepNodeToolbar}
                    onLeave={hideNodeToolbar}
                    onInfo={(node) => setInfoNodeId(node.id)}
                    onEditText={openTextEditor}
                    textSelectionEnabled={textSelectionNodeId === toolbarNode?.id}
                    onDecreaseFont={(node) => handleFontSizeChange(node.id, Math.max(10, (node.metadata?.fontSize || 14) - 2))}
                    onIncreaseFont={(node) => handleFontSizeChange(node.id, Math.min(32, (node.metadata?.fontSize || 14) + 2))}
                    onToggleDialog={(node) => setDialogNodeId((current) => (current === node.id ? null : node.id))}
                    onUpload={(node) => handleUploadRequest(node.id)}
                    onDownload={downloadNodeImage}
                    onDownloadSubtitle={downloadNodeSubtitle}
                    onSelectText={(node) => setTextSelectionNodeId(node.id)}
                    onCopyText={(node) => {
                        const content = node.metadata?.content || "";
                        if (!content) {
                            message.warning("文本节点为空");
                            return;
                        }
                        if (!navigator.clipboard) {
                            message.warning("当前浏览器不支持复制");
                            return;
                        }
                        void navigator.clipboard
                            .writeText(content)
                            .then(() => message.success("已复制全文"))
                            .catch(() => message.error("复制失败"));
                    }}
                    onGeneratePanorama={(node) => createPanoramaFromImageGroup(node.id)}
                    onSaveAsset={(node) => void saveNodeAsset(node)}
                    onUploadMediaToCloud={(node) => void uploadNodeMediaToCloud(node)}
                    onUploadImageToCloud={(node) => void uploadNodeImageToCloud(node)}
                    onMaskEdit={(node) => setMaskEditNodeId(node.id)}
                    onCrop={(node) => setCropNodeId(node.id)}
                    onSplit={(node) => setSplitNodeId(node.id)}
                    onUpscale={(node) => setUpscaleNodeId(node.id)}
                    onEnhance={(node) => setEnhanceNodeId(node.id)}
                    onAngle={(node) => setAngleNodeId(node.id)}
                    onLighting={(node) => setLightingNodeId(node.id)}
                    onNineGrid={(node) => setNineGridNodeId(node.id)}
                    onOperations={(node) => setOperationsNodeId(node.id)}
                    onViewImage={(node) => setPreviewNodeId(node.id)}
                    onReversePrompt={createImageReversePromptNodes}
                    onRetry={(node) => void handleRetryNode(node)}
                    onToggleFreeResize={(node) => toggleNodeFreeResize(node.id)}
                    onCaptureLastFrame={(node) => void captureVideoNodeFrame(node.id, "last")}
                    onExtractAudio={(node) => void extractAudioFromVideo(node)}
                    onTrimAudio={(node) => setTrimAudioNodeId(node.id)}
                    onDelete={(node) => deleteNodes(new Set([node.id]))}
                />

                <CanvasToolbar
                    selectedCount={selectedNodeIds.size}
                    canCreateGroup={canCreateGroup}
                    canCreateImageGroup={canCreateImageGroup}
                    canvasTool={canvasTool}
                    canUndo={historyState.canUndo}
                    canRedo={historyState.canRedo}
                    backgroundMode={backgroundMode}
                    showImageInfo={showImageInfo}
                    onAddImage={() => createNode(CanvasNodeType.Image)}
                    onAddVideo={() => createNode(CanvasNodeType.Video)}
                    onAddVideoCompose={() => createNode(CanvasNodeType.VideoCompose)}
                    onAddImageGroup={() => {
                        const group = createCanvasNode(CanvasNodeType.Group, getCanvasCenter(), { imageGroup: true });
                        group.title = "图片组";
                        setNodes((prev) => [...prev, group]);
                        setSelectedNodeIds(new Set([group.id]));
                        setSelectedConnectionId(null);
                    }}
                    onAddAudio={() => createNode(CanvasNodeType.Audio)}
                    onAddText={() => createNode(CanvasNodeType.Text)}
                    onAddPanorama={() => createNode(CanvasNodeType.Panorama)}
                    onAddDirector={() => createNode(CanvasNodeType.Director)}
                    onAddConfig={() => createNode(CanvasNodeType.Config)}
                    onUndo={undoCanvas}
                    onRedo={redoCanvas}
                    onUpload={() => handleUploadRequest()}
                    onCreateGroup={() => {
                        if (!createGroupFromSelection()) message.warning("请选择两个或以上未分组的普通节点");
                    }}
                    onCreateImageGroup={() => {
                        if (!createImageGroupFromSelection()) message.warning("请选择两个或以上未分组的图片");
                    }}
                    onDelete={() => deleteNodes(new Set(selectedNodeIds))}
                    onClear={() => setClearConfirmOpen(true)}
                    onCanvasToolChange={setCanvasTool}
                    onBackgroundModeChange={setBackgroundMode}
                    onShowImageInfoChange={setShowImageInfo}
                    onOpenAssetLibrary={() => {
                        setAssetPickerTab("library");
                        setAssetPickerOpen(true);
                    }}
                    onOpenMyAssets={() => {
                        setAssetPickerTab("my-assets");
                        setAssetPickerOpen(true);
                    }}
                    assistantCollapsed={!assistantMounted}
                    onExpandAssistant={() => {
                        setAssistantMounted(true);
                        setAgentPanel((current) => ({ ...current, open: true }));
                    }}
                />

                {isMiniMapOpen ? <div className={sidePanel.open ? "hidden lg:contents" : "contents"}><Minimap nodes={nodes} viewport={viewport} viewportSize={size} onViewportChange={setViewport} /></div> : null}

                <CanvasZoomControls
                    scale={viewport.k}
                    onScaleChange={setZoomScale}
                    onReset={resetViewport}
                    isMiniMapOpen={isMiniMapOpen}
                    onToggleMiniMap={() => setIsMiniMapOpen((value) => !value)}
                    sidePanelOpen={sidePanel.open}
                    onToggleSidePanel={() => setSidePanel((current) => ({ ...current, open: !current.open }))}
                />

                {contextMenu ? (
                    <CanvasNodeContextMenu
                        menu={contextMenu}
                        isGroup={contextMenuNode?.type === CanvasNodeType.Group}
                        canCaptureVideoFrame={isCanvasVideoNode(contextMenuNode ?? undefined) && Boolean(contextMenuNode?.metadata?.content)}
                        onClose={() => setContextMenu(null)}
                        onCaptureVideoFrame={(position) => {
                            if (contextMenu.type !== "node") return;
                            void captureVideoNodeFrame(contextMenu.nodeId, position);
                        }}
                        onDuplicate={() => {
                            if (contextMenu.type !== "node") return;
                            duplicateNode(contextMenu.nodeId);
                            setContextMenu(null);
                        }}
                        onCopy={() => {
                            if (contextMenu.type !== "node") return;
                            copyNode(contextMenu.nodeId);
                            setContextMenu(null);
                        }}
                        onRename={() => {
                            if (contextMenu.type !== "node") return;
                            setEditingTitleNodeId(contextMenu.nodeId);
                            setTitleEditRequestNonce((value) => value + 1);
                            setContextMenu(null);
                        }}
                        onSaveAsset={() => {
                            if (contextMenu.type !== "node" || !contextMenuNode) return;
                            void saveNodeAsset(contextMenuNode);
                            setContextMenu(null);
                        }}
                        canCreateGroup={canCreateGroup}
                        onCreateGroup={() => {
                            if (!createGroupFromSelection()) message.warning("请选择两个或以上未分组的普通节点");
                            setContextMenu(null);
                        }}
                        onDelete={() => {
                            if (contextMenu.type === "node") deleteNodes(new Set([contextMenu.nodeId]));
                            else if (contextMenu.type === "connection") deleteConnection(contextMenu.connectionId);
                            setContextMenu(null);
                        }}
                        canUndo={historyState.canUndo}
                        canRedo={historyState.canRedo}
                        canPaste
                        onUpload={() => {
                            if (contextMenu.type !== "canvas") return;
                            handleUploadRequest(undefined, contextMenu.position);
                            setContextMenu(null);
                        }}
                        onAddNode={() => {
                            if (contextMenu.type !== "canvas") return;
                            setNodeCreatePosition(contextMenu.position);
                            setContextMenu(null);
                        }}
                        onUndo={() => {
                            undoCanvas();
                            setContextMenu(null);
                        }}
                        onRedo={() => {
                            redoCanvas();
                            setContextMenu(null);
                        }}
                        onPaste={() => {
                            if (contextMenu.type !== "canvas") return;
                            if (clipboardRef.current?.nodes.length) pasteCopiedNodes(contextMenu.position);
                            else void pasteSystemClipboard(contextMenu.position);
                            setContextMenu(null);
                        }}
                    />
                ) : null}

                {pendingPanoramaImport ? (
                    <div
                        className="fixed left-1/2 top-1/2 z-[130] w-56 -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-lg border shadow-[var(--canvas-shadow)]"
                        style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border }}
                        onMouseDown={(event) => event.stopPropagation()}
                        onPointerDown={(event) => event.stopPropagation()}
                    >
                        <button
                            type="button"
                            className="flex h-10 w-full items-center px-3 text-left text-sm transition-colors"
                            style={{ color: theme.toolbar.item }}
                            onClick={() => finishPanoramaImport(CanvasNodeType.Panorama)}
                            onMouseEnter={(event) => {
                                event.currentTarget.style.background = theme.toolbar.itemHover;
                            }}
                            onMouseLeave={(event) => {
                                event.currentTarget.style.background = "transparent";
                            }}
                        >
                            作为全景图导入
                        </button>
                        <div className="h-px" style={{ background: theme.toolbar.border }} />
                        <button
                            type="button"
                            className="flex h-10 w-full items-center px-3 text-left text-sm transition-colors"
                            style={{ color: theme.toolbar.item }}
                            onClick={() => finishPanoramaImport(CanvasNodeType.Image)}
                            onMouseEnter={(event) => {
                                event.currentTarget.style.background = theme.toolbar.itemHover;
                            }}
                            onMouseLeave={(event) => {
                                event.currentTarget.style.background = "transparent";
                            }}
                        >
                            作为普通图片导入
                        </button>
                    </div>
                ) : null}
                <input ref={imageInputRef} type="file" accept="image/*,video/*,audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav" className="hidden" onChange={handleImageInputChange} />

                <CanvasNodeInfoModal node={infoNode} open={Boolean(infoNode)} onClose={() => setInfoNodeId(null)} />

                <Modal title="节点操作记录" open={Boolean(operationsNodeId)} onCancel={() => setOperationsNodeId(null)} footer={null} width={720} destroyOnHidden>
                    <div className="thin-scrollbar max-h-[65vh] space-y-3 overflow-auto">
                        {operationsNodeId ? <CanvasNodeContentHistory projectId={projectId} nodeId={operationsNodeId} /> : null}
                        {hasOpenImageOperations ? <div className="space-y-3">
                        <h3 className="font-medium">图片处理（最近 200 项）</h3>
                        {imageOperationError ? <p role="alert" style={{ color: theme.status.danger }}>{imageOperationError}</p> : null}
                        {imageOperations.filter((operation) => operation.sourceNodeId === operationsNodeId || operation.resultNodeIds.includes(operationsNodeId || "")).map((operation) => <section key={operation.id} className="space-y-2 rounded-lg border p-3" style={{ borderColor: theme.node.stroke }}>
                            <div className="flex items-center justify-between gap-3"><strong>{{ camera_reframe: "多角度", lighting_edit: "打光", multi_camera_grid: "九宫格", enhance: "高清增强", element_edit: "元素编辑", grid_split: "宫格切分" }[operation.kind]}</strong><span>{{ queued: "排队中", processing: "处理中", completed: "已完成", failed: "失败" }[operation.status]}</span></div>
                            <p className="break-all text-xs opacity-60">{operation.id} · {operation.spec.model || "本地像素处理"} · 来源 {operation.sourceNodeId}</p>
                            <pre className="whitespace-pre-wrap break-all text-xs">{JSON.stringify(operation.spec.parameters, null, 2)}</pre>
                            {operation.errorMessage ? <p role="alert" style={{ color: theme.status.danger }}>{operation.errorMessage}</p> : null}
                            <div className="flex gap-2">
                                {operation.execution === "local-transform" && operation.status === "queued" ? <Button size="small" onClick={async () => { try { await mutateImageOperation((project) => completeLocalImageOperation(operation.id, { expectedFlowRevision: project.flowRevision ?? 0, outcome: "failed", results: [], errorMessage: "用户确认本地切分已中断，可按冻结参数重试" })); } catch (error) { message.error(getErrorMessage(error, "标记中断失败")); } }}>标记中断以便重试</Button> : null}
                                {operation.status === "failed" ? <Button size="small" onClick={() => modal.confirm({ title: "确认重新执行？", content: "新任务使用冻结输入与参数，可能再次计费。", okText: "重新执行", cancelText: "取消", onOk: () => retryAdvancedImageOperation(operation) })}>按原参数重试</Button> : null}
                                {operation.status === "failed" || operation.status === "completed" ? <Button size="small" danger onClick={() => modal.confirm({ title: "删除操作记录？", content: "仍有关联结果节点时服务端会拒绝删除。不会删除其他记录共用的文件。", okText: "删除", cancelText: "取消", onOk: async () => { await deleteImageOperation(operation.id); setImageOperations((items) => items.filter((item) => item.id !== operation.id)); } })}>删除记录</Button> : null}
                            </div>
                        </section>)}
                        {!imageOperations.some((operation) => operation.sourceNodeId === operationsNodeId || operation.resultNodeIds.includes(operationsNodeId || "")) ? <p className="py-6 text-center opacity-60">暂无操作记录</p> : null}
                        </div> : null}
                    </div>
                </Modal>

                {cropNode?.metadata?.content ? <CanvasNodeCropDialog dataUrl={cropNode.metadata.content} open={Boolean(cropNode)} onClose={() => setCropNodeId(null)} onConfirm={(crop) => cropImageNode(cropNode!, crop)} /> : null}

                {maskEditNode?.metadata?.content ? <CanvasNodeMaskEditDialog dataUrl={maskEditNode.metadata.content} storageKey={maskEditNode.metadata.storageKey} open onConfirm={(payload) => maskEditImageNode(maskEditNode, payload)} onClose={() => setMaskEditNodeId(null)} /> : null}

                {splitNode?.metadata?.content ? <CanvasNodeSplitDialog dataUrl={splitNode.metadata.content} open onClose={() => setSplitNodeId(null)} onApply={(params, options) => splitImageNode(splitNode, params, options)} /> : null}

                {upscaleNode?.metadata?.content ? (
                    <CanvasNodeUpscaleDialog dataUrl={upscaleNode.metadata.content} open={Boolean(upscaleNode)} onClose={() => setUpscaleNodeId(null)} onConfirm={(params) => void upscaleImageNode(upscaleNode!, params)} />
                ) : null}

                {enhanceNode?.metadata?.content ? <CanvasNodeImageEnhanceDialog dataUrl={enhanceNode.metadata.content} storageKey={enhanceNode.metadata.storageKey} open onClose={() => setEnhanceNodeId(null)} onConfirm={async (model) => { await submitImageOperation(enhanceNode, { kind: "enhance", parameters: {} }, model); setEnhanceNodeId(null); }} /> : null}

                {angleNode?.metadata?.content ? <CanvasNodeAngleDialog dataUrl={angleNode.metadata.content} storageKey={angleNode.metadata.storageKey} open models={imageOperationModels} onClose={() => setAngleNodeId(null)} onConfirm={(params, model) => generateAngleNode(angleNode, params, model)} /> : null}

                {lightingNode?.metadata?.content ? <CanvasNodeLightingDialog dataUrl={lightingNode.metadata.content} storageKey={lightingNode.metadata.storageKey} open models={imageOperationModels} onClose={() => setLightingNodeId(null)} onConfirm={async (payload: { parameters: ImageLighting; model: string; reference?: Blob }) => { await submitImageOperation(lightingNode, { kind: "lighting_edit", parameters: payload.parameters }, payload.model, payload.reference ? [{ role: "reference", blob: payload.reference }] : []); setLightingNodeId(null); }} /> : null}

                {nineGridNode?.metadata?.content ? <CanvasNodeNineGridDialog dataUrl={nineGridNode.metadata.content} storageKey={nineGridNode.metadata.storageKey} open models={imageOperationModels} onClose={() => setNineGridNodeId(null)} onConfirm={async (model) => { await submitImageOperation(nineGridNode, { kind: "multi_camera_grid", parameters: { presetKey: "multi-camera-9", presetVersion: 1 } }, model); setNineGridNodeId(null); }} /> : null}

                {previewNode?.metadata?.content
                    ? (() => {
                          const group = getBatchGroupNodes(previewNode);
                          const isRoot = previewNode.metadata?.isBatchRoot;
                          const activeItemNode = isRoot ? group.find((n) => n.id === previewNode.metadata?.primaryImageId) || group[0] || previewNode : previewNode;
                          const currentIndex = group.findIndex((n) => n.id === activeItemNode.id);
                          return (
                              <FullscreenPreview
                                  src={activeItemNode.metadata?.content || ""}
                                  alt={activeItemNode.title || "图片"}
                                  isVideo={isCanvasVideoNode(activeItemNode)}
                                  isPanorama={activeItemNode.type === CanvasNodeType.Panorama}
                                  proxyGeneratedPanorama={activeItemNode.type === CanvasNodeType.Panorama && Boolean(activeItemNode.metadata?.imageTaskId || activeItemNode.metadata?.imageTaskResultId) && !activeItemNode.metadata?.storageKey}
                                  onDownload={() => downloadNodeImage(activeItemNode)}
                                  onClose={() => setPreviewNodeId(null)}
                                  hasPrev={currentIndex > 0}
                                  hasNext={currentIndex < group.length - 1}
                                  onPrev={() => setPreviewNodeId(group[currentIndex - 1].id)}
                                  onNext={() => setPreviewNodeId(group[currentIndex + 1].id)}
                              />
                          );
                      })()
                    : null}

                <Modal
                    title="清空画布？"
                    open={clearConfirmOpen}
                    centered
                    onCancel={() => setClearConfirmOpen(false)}
                    footer={
                        <>
                            <Button onClick={() => setClearConfirmOpen(false)}>取消</Button>
                            <Button danger type="primary" onClick={clearCanvas}>
                                清空
                            </Button>
                        </>
                    }
                >
                    <p className="text-sm opacity-60">这会删除当前画布上的所有节点和连线。</p>
                </Modal>

                <AssetPickerModal
                    open={assetPickerOpen}
                    defaultTab={assetPickerTab}
                    onInsert={handleAssetInsert}
                    onClose={() => {
                        assetInsertPositionRef.current = null;
                        setAssetPickerOpen(false);
                    }}
                />
                {trimAudioNode?.metadata?.content ? (
                    <CanvasAudioTrimModal
                        open={Boolean(trimAudioNode)}
                        src={trimAudioNode.metadata.content}
                        title={trimAudioNode.title}
                        durationMs={trimAudioNode.metadata.durationMs}
                        submitting={trimAudioSubmitting}
                        onCancel={() => {
                            if (!trimAudioSubmitting) setTrimAudioNodeId(null);
                        }}
                        onConfirm={(start, end) => void confirmTrimAudio(start, end)}
                    />
                ) : null}
            </section>
            {assistantMounted && currentProject ? (
                <CanvasAssistantPanel
                    key={remoteSnapshotVersion}
                    onDraftChange={(draft) => { assistantDraftRef.current = draft; }}
                    nodes={nodes}
                    selectedNodeIds={selectedNodeIds}
                    referenceNodeClick={agentReferenceNodeClick}
                    sessions={chatSessions}
                    activeSessionId={activeChatId}
                    agentConfig={resolvedAgentConfig}
                    width={agentPanel.width}
                    onWidthChange={(width) => setAgentPanel((current) => ({ ...current, width }))}
                    onSessionsChange={handleAssistantSessionsChange}
                    onAgentConfigChange={handleAgentConfigChange}
                    onPasteImage={pasteAssistantImage}
                    onOpenUpload={() => handleUploadRequest()}
                    onOpenAssets={() => {
                        assetInsertPositionRef.current = null;
                        setAssetPickerTab("my-assets");
                        setAssetPickerOpen(true);
                    }}
                    project={assistantDraftRef.current ? { ...currentProject, assistantDraft: assistantDraftRef.current } : currentProject}
                    localWorkspace={false}
                    onProjectSnapshot={handleAgentProjectSnapshot}
                    onFocusNode={focusNode}
                    onCollapseStart={() => setAgentPanel((current) => ({ ...current, open: false }))}
                    onCollapse={() => setAssistantMounted(false)}
                    initialRequest={initialAgentRequest}
                    onInitialRequestConsumed={() => setInitialAgentRequest(null)}
                />
            ) : null}
        </main>
    );
}

function FullscreenPreview({
    src,
    alt,
    isVideo,
    isPanorama,
    proxyGeneratedPanorama = false,
    onDownload,
    onClose,
    hasPrev,
    hasNext,
    onPrev,
    onNext,
}: {
    src: string;
    alt: string;
    isVideo?: boolean;
    isPanorama?: boolean;
    proxyGeneratedPanorama?: boolean;
    onDownload: () => void;
    onClose: () => void;
    hasPrev?: boolean;
    hasNext?: boolean;
    onPrev?: () => void;
    onNext?: () => void;
}) {
    const [zoom, setZoom] = useState<number>(1);
    const [panOffset, setPanOffset] = useState<{ x: number; y: number }>({ x: 0, y: 0 });
    const [isDragging, setIsDragging] = useState<boolean>(false);
    const [videoDuration, setVideoDuration] = useState(0);
    const [videoTime, setVideoTime] = useState(0);
    const [isVideoPlaying, setIsVideoPlaying] = useState(false);
    const [videoVolume, setVideoVolume] = useState(1);
    const dragStartRef = useRef<{ x: number; y: number; panX: number; panY: number }>({ x: 0, y: 0, panX: 0, panY: 0 });
    const imgRef = useRef<HTMLImageElement>(null);
    const videoRef = useRef<HTMLVideoElement>(null);
    const videoPlayerRef = useRef<HTMLDivElement>(null);

    const toggleVideoPlayback = () => {
        const video = videoRef.current;
        if (!video) return;
        if (video.paused) void video.play();
        else video.pause();
    };

    useEffect(() => {
        if (!isVideo) return;
        const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        videoRef.current?.focus({ preventScroll: true });
        return () => previousFocus?.focus({ preventScroll: true });
    }, [isVideo]);

    useEffect(() => {
        const el = imgRef.current;
        if (!el) return;
        el.addEventListener("wheel", handleWheel, { passive: false });
        return () => el.removeEventListener("wheel", handleWheel);
    });

    const handleWheel = (e: WheelEvent) => {
        e.stopPropagation();
        e.preventDefault();
        setZoom((z) => {
            const next = Math.max(0.2, Math.min(8, z - e.deltaY * 0.001));
            if (next <= 1) setPanOffset({ x: 0, y: 0 });
            return next;
        });
    };

    const handlePointerDown = (e: ReactPointerEvent) => {
        e.stopPropagation();
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
        setIsDragging(true);
        dragStartRef.current = { x: e.clientX, y: e.clientY, panX: panOffset.x, panY: panOffset.y };
    };

    const handlePointerMove = (e: ReactPointerEvent) => {
        if (!isDragging) return;
        e.preventDefault();
        setPanOffset({
            x: dragStartRef.current.panX + (e.clientX - dragStartRef.current.x),
            y: dragStartRef.current.panY + (e.clientY - dragStartRef.current.y),
        });
    };

    const handlePointerUp = (e: ReactPointerEvent) => {
        setIsDragging(false);
        e.currentTarget.releasePointerCapture(e.pointerId);
    };

    return (
        <div className="fixed inset-0 z-[2000] flex items-center justify-center bg-black/80 backdrop-blur-sm" data-canvas-no-zoom={isPanorama ? "" : undefined} onClick={onClose}>
            {hasPrev || hasNext ? (
                <>
                    <button
                        type="button"
                        disabled={!hasPrev}
                        onClick={(e) => {
                            e.stopPropagation();
                            onPrev?.();
                        }}
                        onPointerDown={(e) => e.stopPropagation()}
                        className="absolute left-4 top-1/2 z-[2010] -translate-y-1/2 flex size-10 items-center justify-center rounded-full border border-white/10 bg-white/5 text-white transition-all hover:bg-white/10 hover:scale-105 active:scale-95 disabled:opacity-20 disabled:cursor-not-allowed"
                    >
                        <ChevronLeft className="size-6" />
                    </button>
                    <button
                        type="button"
                        disabled={!hasNext}
                        onClick={(e) => {
                            e.stopPropagation();
                            onNext?.();
                        }}
                        onPointerDown={(e) => e.stopPropagation()}
                        className="absolute right-4 top-1/2 z-[2010] -translate-y-1/2 flex size-10 items-center justify-center rounded-full border border-white/10 bg-white/5 text-white transition-all hover:bg-white/10 hover:scale-105 active:scale-95 disabled:opacity-20 disabled:cursor-not-allowed"
                    >
                        <ChevronRight className="size-6" />
                    </button>
                </>
            ) : null}
            {isPanorama ? (
                <div
                    className="h-[85vh] w-[85vw] supports-[height:round(1px,1px)]:h-[round(85vh,1px)] supports-[height:round(1px,1px)]:w-[round(85vw,1px)] overflow-hidden rounded-2xl shadow-[0_24px_72px_rgba(0,0,0,0.4)]"
                    onClick={(event) => event.stopPropagation()}
                >
                    <CanvasPanoramaViewer src={src} alt={alt} proxyGeneratedPanorama={proxyGeneratedPanorama} immersive />
                </div>
            ) : isVideo ? (
                <div
                    ref={videoPlayerRef}
                    className="relative flex max-h-[85vh] max-w-[85vw] items-center justify-center overflow-hidden rounded-2xl bg-black shadow-[0_24px_72px_rgba(0,0,0,0.4)] fullscreen:h-screen fullscreen:w-screen fullscreen:max-h-none fullscreen:max-w-none fullscreen:rounded-none [&:fullscreen>video]:h-screen [&:fullscreen>video]:w-screen [&:fullscreen>video]:max-h-none [&:fullscreen>video]:max-w-none"
                    onClick={(event) => event.stopPropagation()}
                    onKeyDownCapture={(event) => {
                        if (event.code !== "Space") return;
                        event.preventDefault();
                        event.stopPropagation();
                        toggleVideoPlayback();
                    }}
                    data-canvas-no-zoom
                >
                    <ControlledVideo ref={videoRef}
                    src={src}
                    aria-label={alt}
                    tabIndex={-1}
                    playsInline
                    preload="metadata"
                    onLoadStart={() => {
                        setVideoDuration(0);
                        setVideoTime(0);
                        setIsVideoPlaying(false);
                    }}
                    onDurationChange={(event) => setVideoDuration(event.currentTarget.duration)}
                    onTimeUpdate={(event) => setVideoTime(event.currentTarget.currentTime)}
                    onPlay={() => setIsVideoPlaying(true)}
                    onPause={() => setIsVideoPlaying(false)}
                    onVolumeChange={(event) => setVideoVolume(event.currentTarget.muted ? 0 : event.currentTarget.volume)}
                    onDoubleClick={(event) => {
                        event.preventDefault();
                        event.stopPropagation();
                    }}
                    className="block max-h-[85vh] max-w-[85vw] object-contain outline-none" />
                    <button type="button" aria-label="关闭预览" onClick={onClose} className="absolute right-4 top-4 z-20 flex size-9 items-center justify-center rounded-lg text-white transition-colors hover:bg-black/25">
                        <X className="size-6" />
                    </button>
                    <div className="pointer-events-none absolute inset-x-0 bottom-0 z-10 bg-gradient-to-t from-black/85 via-black/40 to-transparent px-5 pb-3 pt-24">
                        <div className="mb-2 flex justify-between text-xs font-medium tabular-nums text-white">
                            <span>{formatPreviewTime(videoTime)}</span>
                            <span>{formatPreviewTime(videoDuration)}</span>
                        </div>
                        <input
                            type="range"
                            min={0}
                            max={videoDuration || 0}
                            step="0.01"
                            value={Math.min(videoTime, videoDuration || 0)}
                            aria-label="视频进度"
                            onChange={(event) => {
                                const time = Number(event.currentTarget.value);
                                if (videoRef.current) videoRef.current.currentTime = time;
                                setVideoTime(time);
                            }}
                            onPointerUp={() => videoRef.current?.focus({ preventScroll: true })}
                            className="pointer-events-auto block h-1 w-full cursor-pointer appearance-none rounded-full focus-visible:outline-none [&::-moz-range-thumb]:size-3 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:border-0 [&::-moz-range-thumb]:bg-white [&::-webkit-slider-thumb]:size-3 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-white"
                            style={{ background: `linear-gradient(to right, #67e8f9 ${videoDuration ? Math.min(videoTime / videoDuration, 1) * 100 : 0}%, rgba(255,255,255,0.35) 0)` }}
                        />
                        <div className="pointer-events-auto mt-2 flex items-center justify-between">
                            <div className="flex items-center gap-1">
                                <button type="button" aria-label={isVideoPlaying ? "暂停" : "播放"} onPointerDown={(event) => event.preventDefault()} onClick={toggleVideoPlayback} className={VIDEO_PREVIEW_CONTROL_CLASS}>
                                    {isVideoPlaying ? <Pause className="size-5" /> : <Play className="size-5" />}
                                </button>
                                <div className="group/volume flex items-center">
                                    <button
                                        type="button"
                                        aria-label={videoVolume === 0 ? "恢复声音" : "静音"}
                                        onPointerDown={(event) => event.preventDefault()}
                                        onClick={() => {
                                            if (videoRef.current) videoRef.current.muted = !videoRef.current.muted;
                                        }}
                                        className={VIDEO_PREVIEW_CONTROL_CLASS}
                                    >
                                        {videoVolume === 0 ? <VolumeX className="size-5" /> : <Volume2 className="size-5" />}
                                    </button>
                                    <input
                                        type="range"
                                        min={0}
                                        max={1}
                                        step="0.01"
                                        value={videoVolume}
                                        aria-label="音量"
                                        onChange={(event) => {
                                            const volume = Number(event.currentTarget.value);
                                            if (!videoRef.current) return;
                                            if (volume === 0) videoRef.current.muted = true;
                                            else {
                                                videoRef.current.volume = volume;
                                                videoRef.current.muted = false;
                                            }
                                        }}
                                        onPointerUp={() => videoRef.current?.focus({ preventScroll: true })}
                                        className="h-1 w-0 pointer-events-none cursor-pointer appearance-none rounded-full opacity-0 transition-[width,opacity] duration-200 focus-visible:outline-none group-hover/volume:mx-1 group-hover/volume:w-20 group-hover/volume:pointer-events-auto group-hover/volume:opacity-100 [&::-moz-range-thumb]:size-2 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:border-0 [&::-moz-range-thumb]:bg-white [&::-webkit-slider-thumb]:size-2 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-white"
                                        style={{ background: `linear-gradient(to right, white ${videoVolume * 100}%, rgba(255,255,255,0.35) 0)` }}
                                    />
                                </div>
                            </div>
                            <div className="flex items-center gap-1">
                                <button type="button" aria-label="下载视频" onPointerDown={(event) => event.preventDefault()} onClick={onDownload} className={VIDEO_PREVIEW_CONTROL_CLASS}>
                                    <Download className="size-5" />
                                </button>
                                <button
                                    type="button"
                                    aria-label="全屏播放"
                                    onPointerDown={(event) => event.preventDefault()}
                                    onClick={() => {
                                        if (document.fullscreenElement) void document.exitFullscreen();
                                        else void videoPlayerRef.current?.requestFullscreen();
                                    }}
                                    className={VIDEO_PREVIEW_CONTROL_CLASS}
                                >
                                    <Maximize className="size-5" />
                                </button>
                            </div>
                        </div>
                    </div>
                </div>
            ) : (
                <ControlledImage ref={imgRef}
                src={src}
                alt={alt}
                draggable={false}
                onPointerDown={handlePointerDown}
                onPointerMove={handlePointerMove}
                onPointerUp={handlePointerUp}
                className={`max-h-[85vh] max-w-[85vw] object-contain rounded-2xl shadow-[0_24px_72px_rgba(0,0,0,0.4)] ${zoom > 1 ? "cursor-grab active:cursor-grabbing" : "cursor-default"}`}
                onClick={(e) => e.stopPropagation()}
                onDragStart={(e) => e.preventDefault()}
                style={{
                    transform: `translate(${panOffset.x}px, ${panOffset.y}px) scale(${zoom})`,
                    transition: isDragging ? "none" : "transform 0.12s cubic-bezier(0.25, 0.46, 0.45, 0.94)",
                }} />
            )}
        </div>
    );
}

function CanvasProjectHeader({
    floating = false,
    title, titleDraft, isTitleEditing, onTitleDraftChange, onStartTitleEditing,
    onFinishTitleEditing, onCancelTitleEditing, canUndo, canRedo,
    onHome, onProjects, onCreateProject, onDeleteProject, onImportImage, onUndo, onRedo,
}: {
    floating?: boolean;
    title: string;
    titleDraft: string;
    isTitleEditing: boolean;
    onTitleDraftChange: (value: string) => void;
    onStartTitleEditing: () => void;
    onFinishTitleEditing: () => void;
    onCancelTitleEditing: () => void;
    canUndo: boolean;
    canRedo: boolean;
    onHome: () => void;
    onProjects: () => void;
    onCreateProject: () => void;
    onDeleteProject: () => void;
    onImportImage: () => void;
    onUndo: () => void;
    onRedo: () => void;
}) {
    const titleRef = useRef<HTMLDivElement>(null);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    useEffect(() => {
        if (!isTitleEditing) return;
        const close = (event: PointerEvent) => {
            if (!titleRef.current?.contains(event.target as Node)) onFinishTitleEditing();
        };
        document.addEventListener("pointerdown", close, true);
        return () => document.removeEventListener("pointerdown", close, true);
    }, [isTitleEditing, onFinishTitleEditing]);

    return (
        <div className={floating ? "flex h-9 min-w-0 items-center gap-2 sm:gap-3" : "flex h-full min-w-0 items-center gap-2 px-3"} style={{ "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}>
            <Dropdown trigger={["click"]} menu={{ items: [
                { key: "home", icon: <Home className="size-4" />, label: "主页", onClick: onHome },
                { key: "projects", icon: <Images className="size-4" />, label: "我的画布", onClick: onProjects },
                { type: "divider" },
                { key: "new", icon: <Plus className="size-4" />, label: "新建画布", onClick: onCreateProject },
                { key: "delete", danger: true, icon: <Trash2 className="size-4" />, label: "删除当前画布", onClick: onDeleteProject },
                { type: "divider" },
                { key: "import", icon: <Upload className="size-4" />, label: "导入素材", onClick: onImportImage },
                { type: "divider" },
                { key: "undo", disabled: !canUndo, icon: <Undo2 className="size-4" />, label: <MenuLabel text="撤销" shortcut="⌘ Z" />, onClick: onUndo },
                { key: "redo", disabled: !canRedo, icon: <Redo2 className="size-4" />, label: <MenuLabel text="重做" shortcut="⌘ ⇧ Z / ⌘ Y" />, onClick: onRedo },
            ] }}>
                <button type="button" aria-label="打开画布菜单" className={floating ? "grid size-9 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]" : "grid size-7 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]"}>
                    <Menu className={floating ? "size-5" : "size-4"} aria-hidden />
                </button>
            </Dropdown>
            <div ref={titleRef} className={floating ? "flex min-w-0 max-w-[280px] flex-1 items-center" : "flex min-w-0 flex-1 items-center text-xs"}>
                {isTitleEditing ? (
                    <input
                        aria-label="画布名称"
                        autoFocus
                        value={titleDraft}
                        onChange={(event) => onTitleDraftChange(event.target.value)}
                        onBlur={onFinishTitleEditing}
                        onKeyDown={(event) => {
                            if (event.key === "Enter") onFinishTitleEditing();
                            if (event.key === "Escape") onCancelTitleEditing();
                        }}
                        className={floating ? "min-w-0 flex-1 rounded-sm bg-transparent px-1 py-1 text-base font-semibold outline-none" : "min-w-0 flex-1 rounded-sm bg-transparent px-1 py-1 text-xs outline-none"}
                    />
                ) : (
                    <button type="button" className={floating ? "min-w-0 flex-1 rounded-md px-1 py-1 text-left text-base font-semibold transition-colors hover:bg-[var(--canvas-hover)]" : "min-w-0 flex-1 rounded-sm px-1 py-1 text-left transition-colors hover:bg-[var(--canvas-hover)]"} onClick={onStartTitleEditing} title="点击修改画布名称">
                        <span className="block truncate">{title}</span>
                    </button>
                )}
            </div>
        </div>
    );
}

function CanvasTopBar({ header, publishAction }: { header?: ReactNode; publishAction?: ReactNode }) {
    const colorTheme = useThemeStore((state) => state.theme);
    const theme = canvasThemes[colorTheme];
    const accountRef = useRef<HTMLDivElement>(null);
    const [shortcutsOpen, setShortcutsOpen] = useState(false);
    const [accountOpen, setAccountOpen] = useState(false);


    useEffect(() => {
        if (!accountOpen) return;
        const close = (event: PointerEvent) => {
            if (!accountRef.current?.contains(event.target as Node)) setAccountOpen(false);
        };
        document.addEventListener("pointerdown", close, true);
        return () => document.removeEventListener("pointerdown", close, true);
    }, [accountOpen]);

    return (
        <>
            <div className={header ? "canvas-topbar pointer-events-none absolute inset-x-0 top-0 z-[100] flex h-16 items-center justify-between gap-3 px-4" : "canvas-topbar pointer-events-none absolute right-2 top-2 z-[100] flex h-9 items-center sm:right-3 sm:top-3"}>
                {header ? <div className="pointer-events-auto min-w-0 flex-1">{header}</div> : null}
                <div className="pointer-events-auto flex shrink-0 items-center gap-1.5">
                    {publishAction}
                    <UserStatusActions
                        variant="canvas"
                        accountOpen={accountOpen}
                        onAccountOpenChange={setAccountOpen}
                        accountRef={accountRef}
                        getPopupContainer={(node) => node.parentElement || document.body}
                        onOpenShortcuts={() => {
                            setShortcutsOpen(true);
                            setAccountOpen(false);
                        }}
                    />
                </div>
            </div>
            <Modal title="快捷键" open={shortcutsOpen} onCancel={() => setShortcutsOpen(false)} footer={null} centered>
                <div className="space-y-2 border-t pt-4 text-sm" style={{ borderColor: theme.node.stroke }}>
                    <Shortcut keys={["Space", "拖动"]} value="临时反转选择/移动工具" />
                    <Shortcut keys={["滚轮"]} value="移动画布" />
                    <Shortcut keys={["Ctrl / Cmd", "滚轮"]} value="缩放画布" />
                    <Shortcut keys={["拖动"]} value="使用当前工具操作画布" />
                    <Shortcut keys={["Shift / Ctrl / Cmd", "点击"]} value="追加选择节点" />
                    <Shortcut keys={["Ctrl / Cmd", "G"]} value="创建组" />
                    <Shortcut keys={["Ctrl / Cmd", "C / V"]} value="复制 / 粘贴节点，或粘贴剪切板文本/图片" />
                    <Shortcut keys={["Ctrl / Cmd", "Z"]} value="撤销" />
                    <Shortcut keys={["Ctrl / Cmd", "Shift", "Z"]} value="重做" />
                    <Shortcut keys={["Delete / Backspace"]} value="删除选中" />
                    <Shortcut keys={["Esc"]} value="取消选择并关闭浮层" />
                    <Shortcut keys={["拖入图片/视频/音频"]} value="上传到画布" />
                </div>
            </Modal>
        </>
    );
}

function MenuLabel({ text, shortcut }: { text: string; shortcut: string }) {
    return (
        <span className="flex min-w-36 items-center justify-between gap-8">
            <span>{text}</span>
            <span className="text-xs opacity-45">{shortcut}</span>
        </span>
    );
}

function Shortcut({ keys, value }: { keys: string[]; value: string }) {
    return (
        <div className="grid grid-cols-[minmax(0,1fr)_120px] items-center gap-6 rounded-lg px-1 py-1.5">
            <span className="flex min-w-0 flex-wrap items-center gap-1.5">
                {keys.map((key, index) => (
                    <span key={`${key}-${index}`} className="flex items-center gap-1.5">
                        {index ? <span className="text-xs opacity-35">+</span> : null}
                        <kbd
                            className="min-w-9 rounded-md border px-2.5 py-1.5 text-center text-xs font-medium leading-none"
                            style={{ borderColor: "var(--border)", background: "var(--canvas-panel)", color: "var(--canvas-ink)" }}
                        >
                            {key}
                        </kbd>
                    </span>
                ))}
            </span>
            <span className="text-right text-sm opacity-55">{value}</span>
        </div>
    );
}

function imageExtension(dataUrl: string) {
    return dataUrl.match(/^data:image[/]([^;]+)/)?.[1] || dataUrl.match(/image[/]([^;]+)/)?.[1] || "png";
}

function audioExtension(mimeType?: string) {
    if (mimeType?.includes("wav")) return "wav";
    if (mimeType?.includes("ogg")) return "ogg";
    if (mimeType?.includes("opus")) return "opus";
    if (mimeType?.includes("aac")) return "aac";
    if (mimeType?.includes("flac")) return "flac";
    if (mimeType?.includes("pcm")) return "pcm";
    return "mp3";
}

function imageMetadata(image: UploadedImage): CanvasNodeMetadata {
    return { content: image.url, storageKey: image.storageKey, status: "success", naturalWidth: image.width, naturalHeight: image.height, bytes: image.bytes, mimeType: image.mimeType };
}

function videoMetadata(video: UploadedFile): CanvasNodeMetadata {
    return { content: video.url, storageKey: video.storageKey, status: "success", naturalWidth: video.width, naturalHeight: video.height, bytes: video.bytes, mimeType: video.mimeType || "video/mp4", durationMs: video.durationMs };
}

function buildImportedVideoNode(video: UploadedFile, title: string, center: Position): CanvasNodeData {
    const size = fitNodeSize(video.width || 1280, video.height || 720, VIDEO_NODE_MAX_WIDTH, VIDEO_NODE_MAX_HEIGHT);
    return {
        id: `video-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        type: CanvasNodeType.Video,
        title,
        position: { x: center.x - size.width / 2, y: center.y - size.height / 2 },
        width: size.width,
        height: size.height,
        metadata: videoMetadata(video),
    };
}

function getNextDirectorOutputY(director: CanvasNodeData, nodes: CanvasNodeData[], connections: CanvasConnection[]) {
    return connections.reduce((y, connection) => {
        if (connection.fromNodeId !== director.id) return y;
        const output = nodes.find((node) => node.id === connection.toNodeId);
        return output?.type === CanvasNodeType.Image || output?.type === CanvasNodeType.Video ? Math.max(y, output.position.y + output.height + 36) : y;
    }, director.position.y);
}

function audioMetadata(audio: UploadedFile): CanvasNodeMetadata {
    return { content: audio.url, storageKey: audio.storageKey, status: "success", bytes: audio.bytes, mimeType: audio.mimeType || "audio/mpeg", durationMs: audio.durationMs };
}

function buildImageGenerationMetadata(type: CanvasImageGenerationType, config: AiConfig, count: number, references: ReferenceImage[]): CanvasNodeMetadata {
    return {
        generationType: type,
        model: config.model,
        channelId: config.imageChannelId || config.activeChannelId,
        size: config.size,
        quality: config.quality,
        count,
        references: references.map(referenceUrl).filter((url): url is string => Boolean(url)),
    };
}

function buildAudioGenerationMetadata(config: AiConfig, sourceMetadata?: CanvasNodeMetadata): CanvasNodeMetadata {
    return {
        model: config.model,
        channelId: config.audioChannelId || config.activeChannelId,
        audioVoice: config.audioVoice,
        audioFormat: config.audioFormat,
        audioSpeed: config.audioSpeed,
        audioInstructions: config.audioInstructions,
        grokTtsVoice: config.grokTtsVoice,
        grokTtsLanguage: config.grokTtsLanguage,
        grokTtsFormat: config.grokTtsFormat,
        grokTtsSpeed: config.grokTtsSpeed,
        glmTtsVoice: config.glmTtsVoice,
        glmTtsFormat: config.glmTtsFormat,
        glmTtsSpeed: config.glmTtsSpeed,
        mimoTtsVoice: config.mimoTtsVoice,
        mimoTtsFormat: config.mimoTtsFormat,
        mimoVoiceDesignPrompt: config.mimoVoiceDesignPrompt,
        geminiTtsVoice: config.geminiTtsVoice,
        mimoVoiceCloneAudioNodeId: sourceMetadata?.mimoVoiceCloneAudioNodeId,
        seedAudio: resolveSeedAudioConfig(config.seedAudio),
        seedAudioReferenceNodeIds: sourceMetadata?.seedAudioReferenceNodeIds ? [...sourceMetadata.seedAudioReferenceNodeIds] : [],
        seedAudioReferenceDrafts: sourceMetadata?.seedAudioReferenceDrafts ? { audio: [...sourceMetadata.seedAudioReferenceDrafts.audio], image: [...sourceMetadata.seedAudioReferenceDrafts.image] } : undefined,
    };
}

function selectMiMoVoiceCloneReference(config: AiConfig, metadata: CanvasNodeMetadata | undefined, references: ReferenceAudio[]) {
    if (!isMimoVoiceCloneModel(config.model || config.audioModel)) return undefined;
    const selectedId = metadata?.mimoVoiceCloneAudioNodeId || "";
    if (selectedId) {
        const selected = references.find((item) => item.id === selectedId);
        if (selected) return selected;
    }
    if (references.length === 1) return references[0];
    if (!references.length) throw new Error("请连接参考音频节点");
    throw new Error("已连接多个音频节点，请在音频设置中选择参考音频");
}

function referenceUrl(image: ReferenceImage) {
    return image.storageKey || image.url || (!image.dataUrl.startsWith("data:") ? image.dataUrl : undefined);
}

function withCanvasVideoAdvancedConfig(config: AiConfig, context: Pick<NodeGenerationContext, "videoMultiPrompt" | "videoElementList">): AiConfig {
    return {
        ...config,
        videoMultiPrompt: context.videoMultiPrompt.length ? context.videoMultiPrompt : config.videoMultiPrompt,
        videoElementList: context.videoElementList.length ? context.videoElementList : config.videoElementList,
    };
}

function generationReferenceUrls(context: {
    referenceImages: ReferenceImage[];
    firstFrame?: ReferenceImage | null;
    lastFrame?: ReferenceImage | null;
    referenceVideos: Array<{ storageKey?: string; url?: string }>;
    referenceAudios?: Array<{ storageKey?: string; url?: string }>;
}) {
    return [
        context.firstFrame ? referenceUrl(context.firstFrame) : null,
        context.lastFrame ? referenceUrl(context.lastFrame) : null,
        ...context.referenceImages.map(referenceUrl).filter((url): url is string => Boolean(url)),
        ...context.referenceVideos.map((video) => video.storageKey || video.url).filter((url): url is string => Boolean(url)),
        ...(context.referenceAudios || []).map((audio) => audio.storageKey || audio.url).filter((url): url is string => Boolean(url)),
    ].filter((url): url is string => Boolean(url));
}

async function resolveMetadataReferences(metadata: CanvasNodeMetadata) {
    if (metadata.generationType !== "edit") return [];
    if (!metadata.references?.length) return null;
    const references = await Promise.all(
        metadata.references.map(async (url, index) => {
            const storageKey = /^(server|image):/.test(url) ? url : undefined;
            const dataUrl = await resolveImageSource(storageKey, storageKey ? "" : url);
            return dataUrl ? { id: `${index}`, name: `reference-${index}.png`, type: "image/png", dataUrl, storageKey } : null;
        }),
    );
    return references.every(Boolean) ? (references as ReferenceImage[]) : null;
}

async function hydrateCanvasImages(nodes: CanvasNodeData[], config?: AiConfig) {
    return Promise.all(
        nodes.map(async (node) => {
            if (node.type === CanvasNodeType.Video) {
                const storageKey = node.metadata?.storageKey || "";
                const content = node.metadata?.content;
                // Opening a canvas only resolves saved media; it never starts video recovery.
                if (storageKey) return { ...node, metadata: { ...node.metadata, storageKey, content: await resolveMediaSource(storageKey, content) } };
                return node;
            }
            const content = node.metadata?.content;
            if (node.type === CanvasNodeType.Audio && node.metadata?.storageKey) return { ...node, metadata: { ...node.metadata, content: await resolveMediaSource(node.metadata.storageKey, content) } };
            if (!isCanvasImageNodeType(node.type)) return node;
            if (node.metadata?.storageKey) return { ...node, metadata: { ...node.metadata, content: await resolveImageSource(node.metadata.storageKey, content) } };
            if (!content || !content.startsWith("data:image/")) return node;
            if (!useUserStore.getState().token || !useCanvasStore.getState().syncEnabled) return node;
            return { ...node, metadata: { ...node.metadata, ...imageMetadata(await uploadImage(content)) } };
        }),
    );
}

function syncAssistantReferences(sessions: CanvasAssistantSession[], nodes: CanvasNodeData[], restoreInterrupted = false) {
    const nodeById = new Map(nodes.map((node) => [node.id, node]));
    return sessions.map((session) => ({
        ...session,
        messages: session.messages.map((message) => {
            const interrupted = restoreInterrupted && (message.status === "thinking" || message.status === "running");
            return {
                ...message,
                text: interrupted && !message.text ? "上次 Agent 执行因页面关闭而中断；已提交的媒体任务会继续恢复，你可以让我从当前画布继续。" : message.text,
                status: interrupted ? ("waiting" as const) : message.status,
                activity: interrupted ? undefined : message.activity,
                references: message.references?.map((reference) => {
                    const node = nodeById.get(reference.id);
                    const content = node && assistantReferenceContentFromNode(node);
                    return content ? { ...reference, ...content } : reference;
                }),
            };
        }),
    }));
}

function getGenerationCount(count: string) {
    return Math.max(1, Math.min(10, Math.floor(Math.abs(Number(count)) || 1)));
}

function applyNodeConfigPatch(node: CanvasNodeData, patch: Partial<CanvasNodeData["metadata"]>) {
    const safePatch = patch || {};
    const isPanorama = isPanoramaNodeType(node.type);
    const next = { ...node, metadata: { ...node.metadata, ...safePatch, ...(isPanorama ? { size: PANORAMA_IMAGE_SIZE } : {}) } };
    const spec = isPanorama ? NODE_DEFAULT_SIZE[CanvasNodeType.Panorama] : node.type === CanvasNodeType.Video ? NODE_DEFAULT_SIZE[CanvasNodeType.Video] : NODE_DEFAULT_SIZE[CanvasNodeType.Image];
    const size = !isPanorama && typeof safePatch.size === "string" && !node.metadata?.content ? nodeSizeFromRatio(safePatch.size, spec.width, spec.height) : null;
    return size && (isCanvasImageNodeType(node.type) || node.type === CanvasNodeType.Video) ? { ...next, ...size, position: { x: node.position.x + node.width / 2 - size.width / 2, y: node.position.y + node.height / 2 - size.height / 2 } } : next;
}

function getConnectionTargetAnchor(node: CanvasNodeData, current: ConnectionHandle) {
    return {
        x: current.handleType === "source" ? node.position.x : node.position.x + node.width,
        y: node.position.y + node.height / 2,
    };
}

function normalizeConnection(firstNodeId: string, secondNodeId: string, nodes: CanvasNodeData[], firstHandleType: "source" | "target") {
    const first = nodes.find((node) => node.id === firstNodeId);
    const second = nodes.find((node) => node.id === secondNodeId);
    if (!first || !second || first.id === second.id) return null;
    const source = firstHandleType === "source" ? first : second;
    const target = firstHandleType === "source" ? second : first;
    if (!canConnectCanvasNodes(source, target)) return null;
    if (second.type === CanvasNodeType.Group || (first.type === CanvasNodeType.Group && !first.metadata?.imageGroup)) return null;
    if (second.type === CanvasNodeType.Director) {
        if (!isCanvasImageNodeType(first.type)) return null;
        return firstHandleType === "target" ? { fromNodeId: second.id, toNodeId: first.id } : { fromNodeId: first.id, toNodeId: second.id };
    }
    if (first.type === CanvasNodeType.Director) {
        if (!isCanvasImageNodeType(second.type)) return null;
        return firstHandleType === "target" ? { fromNodeId: second.id, toNodeId: first.id } : { fromNodeId: first.id, toNodeId: second.id };
    }
    if (first.type === CanvasNodeType.Config && second.type === CanvasNodeType.Config) return null;
    if (second.type === CanvasNodeType.Config) return { fromNodeId: first.id, toNodeId: second.id };
    if (first.type === CanvasNodeType.Config && firstHandleType === "target") return { fromNodeId: second.id, toNodeId: first.id };
    if (first.type === CanvasNodeType.Config) return { fromNodeId: first.id, toNodeId: second.id };
    return { fromNodeId: first.id, toNodeId: second.id };
}

function getInputSummary(inputs: NodeGenerationInput[]) {
    return {
        textCount: inputs.filter((input) => input.type === "text").length,
        imageCount: inputs.filter((input) => input.type === "image").length,
        videoCount: inputs.filter((input) => input.type === "video").length,
        audioCount: inputs.filter((input) => input.type === "audio").length,
    };
}

function applyCanvasTaskUncertainty(nodes: CanvasNodeData[], taskId: string, errorDetails: string) {
    return nodes.map((node) =>
        node.metadata?.status === NODE_STATUS_LOADING && canvasRecoverableTaskId(node) === taskId
            ? { ...node, metadata: { ...node.metadata, errorDetails, ...(isCanvasImageNodeType(node.type) && node.metadata.imageTaskPhase !== "accepted" ? { imageTaskPhase: "confirming" as const, imageTaskConfirmationStartedAt: node.metadata.imageTaskConfirmationStartedAt ?? Date.now() } : {}) } }
            : node,
    );
}

function applyCanvasVideoTaskUnconfirmed(nodes: CanvasNodeData[], taskId: string, errorDetails: string) {
    return nodes.map((node) =>
        node.type === CanvasNodeType.Video && node.metadata?.status === NODE_STATUS_LOADING && canvasVideoTaskId(node.metadata) === taskId
            ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, videoTaskPhase: "unconfirmed" as const, errorDetails } }
            : node,
    );
}

function applyCanvasVideoTaskMissing(nodes: CanvasNodeData[], taskId: string, errorDetails: string) {
    return nodes.map((node) =>
        node.type === CanvasNodeType.Video && node.metadata?.status === NODE_STATUS_LOADING && canvasVideoTaskId(node.metadata) === taskId
            ? { ...node, metadata: { ...node.metadata, status: NODE_STATUS_ERROR, videoTaskPhase: undefined, errorDetails } }
            : node,
    );
}

function applyCanvasVideoTaskUpdate(nodes: CanvasNodeData[], nodeId: string, task: VideoResponse, config: AiConfig, startedAt: number, fallbackSize: { width: number; height: number }) {
    return nodes.map((node) => {
        if (node.id !== nodeId || !canvasGenerationCurrent(node, startedAt)) return node;
        const progress = typeof task.progress === "number" ? Math.max(0, Math.min(100, task.progress)) : node.metadata?.progress || 0;
        const storedUrl = canvasServerMediaUrl(task.storageKey);
        const url = storedUrl || task.video_url || task.url || "";
        const completed = canvasVideoTaskCompleted(task);
        const failed = canvasVideoTaskFailed(task) || (completed && !url);
        const taskStartedAt = parseCanvasVideoTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || startedAt;
        const metadata: CanvasNodeMetadata = {
            ...node.metadata,
            status: failed ? NODE_STATUS_ERROR : completed ? NODE_STATUS_SUCCESS : NODE_STATUS_LOADING,
            errorDetails: failed ? formatVideoTaskError(task) : task.status_message,
            model: task.model || config.model,
            size: task.size || node.metadata?.size || config.size,
            seconds: task.seconds || node.metadata?.seconds || config.videoSeconds,
            vquality: node.metadata?.vquality || config.vquality,
            mode: node.metadata?.mode || config.videoMode,
            negativePrompt: node.metadata?.negativePrompt || config.videoNegativePrompt,
            generateAudio: node.metadata?.generateAudio || config.videoGenerateAudio,
            characterOrientation: node.metadata?.characterOrientation || config.videoCharacterOrientation,
            watermark: node.metadata?.watermark || config.videoWatermark,
            startedAt: taskStartedAt,
            generationDurationMs: Date.now() - taskStartedAt,
            progress,
            videoTaskId: task.id || task.task_id || node.metadata?.videoTaskId,
            videoTaskVideoId: task.video_id || node.metadata?.videoTaskVideoId,
            videoTaskPhase: undefined,
        };
        if (failed || !completed || !url) return { ...node, metadata: { ...metadata, content: undefined, storageKey: "" } };
        const taskSize = parseCanvasVideoTaskSize(task.size, fallbackSize);
        const videoSize = fitNodeSize(taskSize.width, taskSize.height, VIDEO_NODE_MAX_WIDTH, VIDEO_NODE_MAX_HEIGHT);
        return {
            ...node,
            width: videoSize.width,
            height: videoSize.height,
            position: { x: node.position.x + node.width / 2 - videoSize.width / 2, y: node.position.y + node.height / 2 - videoSize.height / 2 },
            metadata: {
                ...metadata,
                content: url,
                storageKey: task.storageKey || node.metadata?.storageKey || "",
                status: NODE_STATUS_SUCCESS,
                naturalWidth: taskSize.width,
                naturalHeight: taskSize.height,
                bytes: 0,
                mimeType: "video/mp4",
                progress: 100,
            },
        };
    });
}

function canvasServerMediaUrl(storageKey?: string) {
    if (!storageKey?.startsWith("server:") || storageKey.startsWith("server:webdav:")) return "";
    return `/api/files/${encodeURIComponent(storageKey.slice("server:".length))}/content`;
}

async function persistCompletedCanvasVideo(nodeId: string, task: VideoResponse) {
    const url = task.video_url || task.url || "";
    if (!canvasVideoTaskCompleted(task) || task.storageKey?.startsWith("server:")) return null;
    if (url || task.id || task.task_id || task.video_id) {
        try {
            const recovered = await recoverVideoMedia({ url, storageKey: task.storageKey, taskId: task.task_id || task.id, videoId: task.video_id, model: task.model });
            if (recovered.storageKey.startsWith("server:")) {
                const videoUrl = canvasServerMediaUrl(recovered.storageKey) || recovered.url;
                return { url: videoUrl, thumbnailUrl: await createVideoThumbnail(videoUrl), storageKey: recovered.storageKey, bytes: 0, mimeType: "video/mp4" };
            }
        } catch {
            // fall through to browser upload
        }
    }
    if (!url) return null;
    const uploaded = await uploadRemoteMediaToServer(url, `canvas-video-${nodeId}.mp4`);
    return { ...uploaded, thumbnailUrl: await createVideoThumbnail(uploaded.url || url) };
}

async function createVideoThumbnail(url: string) {
    try {
        const image = await uploadImage(await captureVideoFrame(url, "first", 0));
        return image.url;
    } catch {
        return undefined;
    }
}

function canvasImageTaskURLs(task: CanvasImageTask) {
    return [...new Set([...(task.image_urls || []), task.image_url || task.url || ""].map((url) => url.trim()).filter(Boolean))];
}

function applyCanvasImageTaskUpdate(nodes: CanvasNodeData[], nodeId: string, task: CanvasImageTask, startedAt: number, fallbackSize: { width: number; height: number }) {
    const urls = canvasImageTaskURLs(task);
    const previous = nodes.find((node) => node.id === nodeId);
    if (!previous || previous.metadata?.generationStoppedAt || !matchesCanvasImageTask(previous, task.id)) return nodes;
    if (previous?.metadata?.imageGroup && previous.metadata.imageTaskResultId === task.id) return nodes;
    const updated = nodes.map((node) => {
        if (node.id !== nodeId) return node;
        const progress = typeof task.progress === "number" ? Math.max(0, Math.min(100, task.progress)) : node.metadata?.progress || 0;
        const url = urls[0] || "";
        const completed = canvasTaskCompleted(task.status) || Boolean(url);
        const failed = canvasTaskFailed(task.status) || (completed && !url);
        const taskStartedAt = parseCanvasTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || startedAt;
        const metadata: CanvasNodeMetadata = {
            ...node.metadata,
            status: failed ? NODE_STATUS_ERROR : completed ? NODE_STATUS_SUCCESS : NODE_STATUS_LOADING,
            errorDetails: failed ? (task.error?.comment || task.error_detail ? JSON.stringify({ error: task.error, error_detail: task.error_detail }) : task.error?.message) || "图片生成失败" : undefined,
            startedAt: taskStartedAt,
            generationDurationMs: Date.now() - taskStartedAt,
            progress,
            imageTaskId: task.id || node.metadata?.imageTaskId,
            imageTaskPhase: "accepted",
            imageTaskConfirmationStartedAt: undefined,
        };
        if (failed || !completed || !url) return { ...node, metadata };
        const isPanorama = isPanoramaNodeType(node.type);
        const requestedSize = nodeSizeFromRatio(node.metadata?.size || "", fallbackSize.width, fallbackSize.height);
        const naturalWidth = task.width || requestedSize?.width || fallbackSize.width || node.width;
        const naturalHeight = task.height || requestedSize?.height || fallbackSize.height || node.height;
        const imageSize = isPanorama ? PANORAMA_NODE_SIZE : fitNodeSize(naturalWidth, naturalHeight, NODE_DEFAULT_SIZE[CanvasNodeType.Image].width, NODE_DEFAULT_SIZE[CanvasNodeType.Image].height);
        return {
            ...node,
            width: imageSize.width,
            height: imageSize.height,
            position: { x: node.position.x + node.width / 2 - imageSize.width / 2, y: node.position.y + node.height / 2 - imageSize.height / 2 },
            metadata: {
                ...metadata,
                content: url,
                storageKey: task.storageKey || "",
                status: NODE_STATUS_SUCCESS,
                naturalWidth,
                naturalHeight,
                bytes: task.bytes || 0,
                mimeType: task.mimeType || "image/png",
                progress: 100,
                imageTaskResultId: task.id,
                panoramaProjection: isPanorama ? ("equirectangular" as const) : undefined,
            },
        };
    });
    return groupCanvasImageResults(updated, nodeId, urls, task.id);
}

function applyCanvasAudioTaskUpdate(nodes: CanvasNodeData[], nodeId: string, task: CanvasAudioTask, startedAt: number) {
    return nodes.map((node) => {
        if (node.id !== nodeId) return node;
        const progress = typeof task.progress === "number" ? Math.max(0, Math.min(100, task.progress)) : node.metadata?.progress || 0;
        const url = task.audio_url || task.url || "";
        const completed = isSeedAudioModel(node.metadata?.model || "") ? canvasTaskCompleted(task.status) : canvasTaskCompleted(task.status) || Boolean(url);
        const failed = canvasTaskFailed(task.status) || (completed && !url);
        const taskStartedAt = parseCanvasTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || startedAt;
        const metadata: CanvasNodeMetadata = {
            ...node.metadata,
            status: failed ? NODE_STATUS_ERROR : completed ? NODE_STATUS_SUCCESS : NODE_STATUS_LOADING,
            errorDetails: failed ? task.error?.message || "音频生成失败" : undefined,
            startedAt: taskStartedAt,
            generationDurationMs: Date.now() - taskStartedAt,
            progress,
            audioTaskId: task.id || node.metadata?.audioTaskId,
        };
        if (failed || !completed || !url) return { ...node, metadata };
        return {
            ...node,
            metadata: {
                ...metadata,
                content: url,
                storageKey: task.storageKey || "",
                status: NODE_STATUS_SUCCESS,
                bytes: task.bytes || 0,
                mimeType: task.mimeType || "audio/mpeg",
                durationMs: task.durationMs,
                originalDurationMs: task.originalDurationMs,
                subtitleStorageKey: task.subtitleStorageKey,
                subtitleUrl: task.subtitleUrl,
                downloadStorageKey: task.downloadStorageKey,
                downloadUrl: task.downloadUrl,
                downloadMimeType: task.downloadMimeType,
                progress: 100,
                audioTaskResultId: task.id,
            },
        };
    });
}

function canvasAgentTaskSummary(node: CanvasNodeData) {
    const content = node.metadata?.content || "";
    const status = node.metadata?.status || "idle";
    return {
        type: node.type,
        status,
        submitted: status !== "idle",
        taskId: canvasRecoverableTaskId(node) || undefined,
        progress: node.metadata?.progress,
        error: node.metadata?.errorDetails,
        mediaUrl: content && !content.startsWith("data:") ? content : undefined,
    };
}

function canvasVideoTaskFromMetadata(metadata?: CanvasNodeMetadata): VideoResponse {
    return {
        id: canvasVideoTaskId(metadata),
        task_id: metadata?.videoTaskId,
        video_id: metadata?.videoTaskVideoId,
        model: metadata?.model,
        status: metadata?.status,
        progress: metadata?.progress,
    };
}

function canvasVideoTaskId(metadata?: CanvasNodeMetadata) {
    return metadata?.videoTaskId || metadata?.videoTaskVideoId || "";
}

function canvasVideoTaskCompleted(task: VideoResponse) {
    return Boolean(task.video_url || task.url) || ["completed", "complete", "done", "succeeded", "success"].includes((task.status || "").toLowerCase());
}

function canvasVideoTaskFailed(task: VideoResponse) {
    return ["failed", "fail", "error", "cancelled", "canceled"].includes((task.status || "").toLowerCase());
}

function parseCanvasVideoTaskSize(value: unknown, fallback: { width: number; height: number }) {
    const match = typeof value === "string" ? value.match(/^(\d+)x(\d+)$/) : null;
    return { width: match ? Number(match[1]) : fallback.width, height: match ? Number(match[2]) : fallback.height };
}

function parseCanvasVideoTaskTime(value: unknown) {
    return parseCanvasTaskTime(value);
}

function parseCanvasTaskTime(value: unknown) {
    if (typeof value === "number") return value > 100000000000 ? value : value * 1000;
    if (typeof value !== "string" || !value.trim()) return 0;
    const numeric = Number(value);
    if (Number.isFinite(numeric)) return numeric > 100000000000 ? numeric : numeric * 1000;
    const parsed = Date.parse(value);
    return Number.isFinite(parsed) ? parsed : 0;
}

function canvasAgentNodeSummary(node: CanvasNodeData) {
    const content = node.metadata?.content || "";
    const isText = node.type === CanvasNodeType.Text;
    return {
        id: node.id,
        type: node.type,
        title: node.title,
        text: isText ? content.slice(0, 4000) : undefined,
        mediaUrl: !isText && content && !content.startsWith("data:") ? content : undefined,
        hasMedia: !isText ? Boolean(content) : undefined,
        status: node.metadata?.status || "idle",
        prompt: node.metadata?.prompt?.slice(0, 4000),
        model: node.metadata?.model,
        size: node.metadata?.size,
        seconds: node.metadata?.seconds,
        generateAudio: node.metadata?.generateAudio,
        taskId: canvasRecoverableTaskId(node) || undefined,
        progress: node.metadata?.progress,
        error: node.metadata?.errorDetails,
        groupId: node.metadata?.groupId,
    };
}

function canvasAgentVideoDurationHint(modelName: string) {
    const key = modelKey(modelName);
    if (isCogVideoX3Model(key)) return { values: [5, 10], range: "仅 5 或 10 秒" };
    if (isGrokVideoModel(modelName)) return { values: [1, 5, 10, 15], range: "1-15 秒" };
    if (isSeedance25Model(key)) return { values: [4, 5, 6, 8, 10, 12, 15, 20, 25, 30], range: "4-30 秒" };
    if (key.includes("seedance")) return { values: [4, 5, 6, 8, 10, 12, 15], range: "4-15 秒" };
    if (isCanvasAgentKlingV3(key)) return { values: [3, 15], range: "3-15 秒" };
    if (isCanvasAgentKlingV26(key)) return { values: [5, 10], range: "仅 5 或 10 秒" };
    return { values: [6, 10, 12, 16, 20], range: "1-30 秒" };
}

function validateCanvasAgentVideoSeconds(modelName: string, seconds: number) {
    if (!Number.isInteger(seconds)) return "视频时长必须是整数秒";
    const key = modelKey(modelName);
    if (isCogVideoX3Model(key) && seconds !== 5 && seconds !== 10) return "当前 CogVideoX-3 模型仅支持 5 或 10 秒";
    if (isSeedance25Model(key) && (seconds < 4 || seconds > 30)) return "当前 Seedance 2.5 模型仅支持 4-30 秒";
    if (key.includes("seedance") && (seconds < 4 || seconds > 15)) return "当前 Seedance 模型仅支持 4-15 秒";
    if (isCanvasAgentKlingV3(key) && (seconds < 3 || seconds > 15)) return "当前 Kling 3 模型仅支持 3-15 秒";
    if (isCanvasAgentKlingV26(key) && seconds !== 5 && seconds !== 10) return "当前 Kling 2.6 模型仅支持 5 或 10 秒";
    if (isGrokVideoModel(modelName) && (seconds < 1 || seconds > GROK_VIDEO_MAX_SECONDS)) return "Grok 视频模型仅支持 1-15 秒";
    if (!key.includes("seedance") && !key.includes("kling") && !isGrokVideoModel(modelName) && (seconds < 1 || seconds > 30)) return "当前视频模型仅支持 1-30 秒";
    return "";
}

function isSeedance25Model(key: string) {
    return key.includes("seedance-2-5") || key.includes("seedance2-5") || key.includes("seedance-25");
}

function isCanvasAgentKlingV3(key: string) {
    return key.includes("kling-v3") || key.includes("kling-3-0");
}

function isCanvasAgentKlingV26(key: string) {
    return key.includes("kling-v2-6") || key.includes("kling-2-6");
}

function buildGenerationConfig(config: AiConfig, node: CanvasNodeData | undefined, mode: CanvasNodeGenerationMode): AiConfig {
    const defaultModel = mode === "image" ? config.imageModel : mode === "video" ? config.videoModel : mode === "audio" ? config.audioModel : config.textModel;
    const model = node?.metadata?.model || defaultModel || (mode === "audio" ? defaultConfig.audioModel : config.model || defaultConfig.model);
    const channelId = node?.metadata?.channelId || "";
    const imageChannelId = mode === "image" ? channelId || config.imageChannelId : config.imageChannelId;
    const videoChannelId = mode === "video" ? channelId || config.videoChannelId : config.videoChannelId;
    const textChannelId = mode === "text" ? channelId || config.textChannelId : config.textChannelId;
    const audioChannelId = mode === "audio" ? channelId || config.audioChannelId : config.audioChannelId;
    const activeChannelId = mode === "image" ? imageChannelId : mode === "video" ? videoChannelId : mode === "text" ? textChannelId : mode === "audio" ? audioChannelId || config.activeChannelId : config.activeChannelId;
    const selected: AiConfig = {
        ...config,
        model,
        videoModel: mode === "video" ? model : config.videoModel,
        activeChannelId,
        imageChannelId,
        videoChannelId,
        textChannelId,
        audioChannelId,
        quality: node?.metadata?.quality || config.quality || defaultConfig.quality,
        size: isPanoramaNodeType(node?.type) ? PANORAMA_IMAGE_SIZE : node?.metadata?.size || (mode === "video" ? config.videoSize || defaultConfig.videoSize : config.size || defaultConfig.size),
        videoSeconds: node?.metadata?.seconds || config.videoSeconds || defaultConfig.videoSeconds,
        vquality: node?.metadata?.vquality || config.vquality || defaultConfig.vquality,
        videoMode: node?.metadata?.mode || config.videoMode || defaultConfig.videoMode,
        videoNegativePrompt: node?.metadata?.negativePrompt || config.videoNegativePrompt || defaultConfig.videoNegativePrompt,
        videoMultiShot: node?.metadata?.multiShot || config.videoMultiShot || defaultConfig.videoMultiShot,
        videoShotType: node?.metadata?.shotType || config.videoShotType || defaultConfig.videoShotType,
        videoGenerateAudio: node?.metadata?.generateAudio || config.videoGenerateAudio || defaultConfig.videoGenerateAudio,
        videoCharacterOrientation: node?.metadata?.characterOrientation || config.videoCharacterOrientation || defaultConfig.videoCharacterOrientation,
        videoWatermark: node?.metadata?.watermark || config.videoWatermark || defaultConfig.videoWatermark,
        audioVoice: node?.metadata?.audioVoice || config.audioVoice || defaultConfig.audioVoice,
        audioFormat: node?.metadata?.audioFormat || config.audioFormat || defaultConfig.audioFormat,
        audioSpeed: node?.metadata?.audioSpeed || config.audioSpeed || defaultConfig.audioSpeed,
        audioInstructions: node?.metadata?.audioInstructions ?? config.audioInstructions ?? defaultConfig.audioInstructions,
        seedAudio: resolveSeedAudioConfig({ ...config.seedAudio, ...node?.metadata?.seedAudio }),
        grokTtsVoice: node?.metadata?.grokTtsVoice || config.grokTtsVoice || defaultConfig.grokTtsVoice,
        grokTtsLanguage: node?.metadata?.grokTtsLanguage || config.grokTtsLanguage || defaultConfig.grokTtsLanguage,
        grokTtsFormat: node?.metadata?.grokTtsFormat || config.grokTtsFormat || defaultConfig.grokTtsFormat,
        grokTtsSpeed: node?.metadata?.grokTtsSpeed || config.grokTtsSpeed || defaultConfig.grokTtsSpeed,
        glmTtsVoice: node?.metadata?.glmTtsVoice || config.glmTtsVoice || defaultConfig.glmTtsVoice,
        glmTtsFormat: node?.metadata?.glmTtsFormat || config.glmTtsFormat || defaultConfig.glmTtsFormat,
        glmTtsSpeed: node?.metadata?.glmTtsSpeed || config.glmTtsSpeed || defaultConfig.glmTtsSpeed,
        mimoTtsVoice: node?.metadata?.mimoTtsVoice || config.mimoTtsVoice || defaultConfig.mimoTtsVoice,
        mimoTtsFormat: node?.metadata?.mimoTtsFormat || config.mimoTtsFormat || defaultConfig.mimoTtsFormat,
        mimoVoiceDesignPrompt: node?.metadata?.mimoVoiceDesignPrompt || config.mimoVoiceDesignPrompt || defaultConfig.mimoVoiceDesignPrompt,
        geminiTtsVoice: node?.metadata?.geminiTtsVoice || config.geminiTtsVoice || defaultConfig.geminiTtsVoice,
        count: String(node?.metadata?.count || (mode === "image" ? config.canvasImageCount || config.count : config.count) || defaultConfig.count),
    };
    return mode === "video" ? normalizeVideoCapabilityConfig(selected, videoCapabilityForModel(model)) : selected;
}

function resetInterruptedGeneration(nodes: CanvasNodeData[]) {
    return nodes.map((node) => (node.metadata?.status === "loading" && !canvasRecoverableTaskId(node) ? { ...node, metadata: { ...node.metadata, status: "error" as const, errorDetails: "页面刷新后生成已中断，请重新生成。" } } : node));
}

function canvasRecoverableTaskId(node: CanvasNodeData) {
    if (node.type === CanvasNodeType.Video) return canvasVideoTaskId(node.metadata);
    if (isCanvasImageNodeType(node.type)) return node.metadata?.imageTaskId || "";
    if (node.type === CanvasNodeType.Audio) return node.metadata?.audioTaskId || "";
    return "";
}

function canvasTaskCompleted(status?: string) {
    return ["completed", "complete", "done", "succeeded", "success"].includes((status || "").toLowerCase());
}

function canvasTaskFailed(status?: string) {
    return ["failed", "fail", "error", "cancelled", "canceled"].includes((status || "").toLowerCase());
}

function findRetrySourceNode(nodeId: string, nodes: CanvasNodeData[], connections: CanvasConnection[]) {
    const queue = connections.filter((connection) => connection.toNodeId === nodeId).map((connection) => connection.fromNodeId);
    const visited = new Set<string>();
    while (queue.length) {
        const id = queue.shift()!;
        if (visited.has(id)) continue;
        visited.add(id);
        const node = nodes.find((item) => item.id === id);
        if (node?.type === CanvasNodeType.Config) return node;
        connections.filter((connection) => connection.toNodeId === id).forEach((connection) => queue.push(connection.fromNodeId));
    }
    return null;
}

function sourceNodeReferenceImages(node: CanvasNodeData | null) {
    if (!node || !isCanvasImageNodeType(node.type) || !node.metadata?.content) return [];
    return [
        {
            id: node.id,
            name: `image-${node.id}.png`,
            type: node.metadata.mimeType || "image/png",
            dataUrl: node.metadata.content,
            storageKey: node.metadata.storageKey,
        },
    ];
}

function isAudioFile(file: File) {
    return file.type.startsWith("audio/") || /\.(mp3|wav)$/i.test(file.name);
}

function isHiddenBatchChild(node: CanvasNodeData, nodes: CanvasNodeData[], collapsingBatchIds?: Set<string>) {
    const rootId = node.metadata?.batchRootId || node.metadata?.groupId;
    if (!rootId) return false;
    const root = nodes.find((item) => item.id === rootId);
    if (root && collapsingBatchIds?.has(rootId)) return false;
    const expandableGroup = root?.metadata?.imageGroup || root?.metadata?.groupKind === "video-sequence";
    const expanded = root?.metadata?.groupKind === "video-sequence" ? root.metadata.sequenceExpanded : root?.metadata?.imageBatchExpanded;
    return Boolean(root && (!expanded || (node.metadata?.groupId && !expandableGroup)));
}

function isHiddenBatchConnectionEndpoint(node: CanvasNodeData, nodes: CanvasNodeData[]) {
    const rootId = node.metadata?.batchRootId || node.metadata?.groupId;
    if (!rootId) return false;
    const root = nodes.find((item) => item.id === rootId);
    const expanded = root?.metadata?.groupKind === "video-sequence" ? root.metadata.sequenceExpanded : root?.metadata?.imageBatchExpanded;
    return Boolean(root && !expanded);
}


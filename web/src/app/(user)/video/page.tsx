"use client";
import { ControlledAudio, ControlledImage, ControlledVideo } from "@/components/controlled-media";
import { getErrorMessage } from "@/lib/error-message";

import {
    AlertCircle,
    ArrowLeft,
    ArrowRight,
    BookOpen,
    CheckSquare,
    ChevronDown,
    ChevronUp,
    ClipboardPaste,
    CloudUpload,
    Copy,
    Download,
    FolderPlus,
    History,
    LoaderCircle,
    Music2,
    PanelBottom,
    PanelLeft,
    Plus,
    RotateCcw,
    SlidersHorizontal,
    Sparkles,
    Trash2,
    Upload,
    VideoIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { App, Button, Checkbox, Empty, Input, Modal, Switch, Tag, Typography } from "antd";
import { nanoid } from "nanoid";
import { saveAs } from "file-saver";

import { isCurrentUserSession } from "@/lib/user-scoped-storage";

import { AssetPickerModal, type InsertAssetPayload } from "@/app/(user)/canvas/components/asset-picker-modal";
import { ModelPicker } from "@/components/model-picker";
import { KlingV26WorkbenchPanel } from "@/app/(user)/video/components/kling-v26-workbench-panel";
import { PromptSelectDialog } from "@/components/prompts/prompt-select-dialog";
import { VideoSettingsPanel, normalizeVideoResolutionValue, normalizeVideoSizeValue, videoResolutionOptions, videoSizeForResolution, videoSizeOptions } from "@/components/video-settings-panel";
import { workspaceSettingsTheme } from "@/components/image-settings-panel";
import { normalizeSubmittedText } from "@/lib/submitted-text";
import { GROK_VIDEO_MAX_SECONDS, isGrokVideoModel } from "@/lib/grok-video";
import { formatBytes, formatDuration } from "@/lib/image-utils";
import { isMiniMaxH3Model } from "@/lib/minimax-video";
import { isWan3VideoModel } from "@/lib/wan3-video";
import { boolConfig, isSeedanceVideoConfig, normalizeSeedanceRatio, seedanceReferenceLabel, seedanceVideoReferenceError, seedanceVideoReferenceHint, SEEDANCE_REFERENCE_LIMITS } from "@/lib/seedance-video";
import { readClipboardBlobs } from "@/lib/clipboard";
import { COGVIDEOX3_DURATIONS, isAgnesVideoV25Model, isCogVideoX3Model, modelKey, normalizeCogVideoX3Duration, supportsVideoAudioGeneration, supportsVideoFrameReferences } from "@/lib/video-model-capabilities";
import { deleteStoredMedia, downloadRemoteMedia, resolveMediaSource, uploadMediaFile, uploadRemoteMediaToServer } from "@/services/file-storage";
import { stableStorageMedia, stableStorageMediaUrl } from "@/lib/storage-media";
import { deleteStoredImages, resolveImageSource, uploadImage } from "@/services/image-storage";
import { deleteVideoGenerationLogs, fetchVideoGenerationLogs, saveVideoGenerationLogs } from "@/services/api/generation-logs";
import { PendingGenerationTaskError } from "@/services/api/generation-task";
import { ApiRequestError, isBusinessConflict } from "@/services/api/request";
import { subscribeBusinessChanges } from "@/services/business-events";
import { createVideoGenerationTask, deleteVideoGenerationTask, formatVideoTaskError, listVideoGenerationTasks, pollVideoGenerationTaskStatus, recoverVideoMedia, VIDEO_POLL_INTERVAL_MS, VideoRequestError, type VideoResponse } from "@/services/api/video";
import { useAssetStore } from "@/stores/use-asset-store";
import { channelProtocolForConfig, useConfigStore, useEffectiveConfig, type AiConfig, type VideoElementItem, type VideoElementReference } from "@/stores/use-config-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { useUserStore } from "@/stores/use-user-store";
import type { ReferenceImage } from "@/types/image";
import type { ReferenceAudio, ReferenceVideo } from "@/types/media";

const cogVideoX3DurationOptions = COGVIDEOX3_DURATIONS.map((value) => ({ value, label: `${value}s` }));

type GeneratedVideo = {
    id: string;
    url: string;
    storageKey: string;
    durationMs: number;
    width: number;
    height: number;
    bytes: number;
    mimeType: string;
};

type GenerationResult = {
    id: string;
    status: "pending" | "success" | "failed";
    taskLogId?: string;
    createdAt: number;
    prompt: string;
    negativePrompt?: string;
    model: string;
    config: GenerationLogConfig;
    references: ReferenceImage[];
    firstFrame?: ReferenceImage | null;
    lastFrame?: ReferenceImage | null;
    videoReferences: ReferenceVideo[];
    audioReferences: ReferenceAudio[];
    taskCount?: number;
    durationMs?: number;
    progress?: number;
    task?: VideoResponse;
    video?: GeneratedVideo;
    error?: string;
    errorDetail?: string;
    lastPolledAt?: number;
    taskNotice?: string;
};

type GenerationLog = {
    id: string;
    createdAt: number;
    title: string;
    prompt: string;
    time: string;
    model: string;
    config: GenerationLogConfig;
    references: ReferenceImage[];
    firstFrame?: ReferenceImage | null;
    lastFrame?: ReferenceImage | null;
    videoReferences: ReferenceVideo[];
    audioReferences: ReferenceAudio[];
    taskCount?: number;
    durationMs: number;
    size: string;
    resolution: string;
    seconds: string;
    status: "生成中" | "成功" | "失败";
    task?: VideoResponse;
    video?: GeneratedVideo;
    error?: string;
    errorDetail?: string;
    lastPolledAt?: number;
    taskNotice?: string;
};

type GenerationLogConfig = Pick<
    AiConfig,
    | "channelMode"
    | "activeChannelId"
    | "videoChannelId"
    | "model"
    | "videoModel"
    | "size"
    | "vquality"
    | "videoSeconds"
    | "videoMode"
    | "videoNegativePrompt"
    | "videoMultiShot"
    | "videoShotType"
    | "videoMultiPrompt"
    | "videoElementList"
    | "videoGenerateAudio"
    | "videoWatermark"
    | "videoCharacterOrientation"
>;

type UpdateAiConfig = <K extends keyof AiConfig>(key: K, value: AiConfig[K]) => void;
type WorkbenchLayout = "side" | "bottom";
type AssetPickerTarget = "general" | "image" | "video" | "audio" | "firstFrame" | "lastFrame" | "element";

const WORKBENCH_LAYOUT_KEY = "infinite-canvas:video-workbench-layout";
export default function VideoPage() {
    const { message, modal } = App.useApp();
    const fileInputRef = useRef<HTMLInputElement>(null);
    const elementFileInputRef = useRef<HTMLInputElement>(null);
    const firstFrameInputRef = useRef<HTMLInputElement>(null);
    const lastFrameInputRef = useRef<HTMLInputElement>(null);
    const effectiveConfig = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const configDraftRef = useRef(false);
    const [activeVideoModel, setActiveVideoModel] = useState("");
    const setVideoModel = useCallback(
        (value: string) => {
            configDraftRef.current = true;
            setActiveVideoModel(value);
            updateConfig("videoModel", value);
        },
        [updateConfig],
    );
    const videoConfig = useMemo(
        () => ({
            ...effectiveConfig,
            model: activeVideoModel || effectiveConfig.model,
            videoModel: activeVideoModel || effectiveConfig.videoModel,
            size: effectiveConfig.videoSize,
        }),
        [activeVideoModel, effectiveConfig],
    );
    const updateVideoConfig = useCallback<UpdateAiConfig>(
        (key, value) => {
            configDraftRef.current = true;
            if (key === "size") {
                updateConfig("videoSize", String(value));
                return;
            }
            if (key === "videoModel") {
                setVideoModel(String(value));
                return;
            }
            updateConfig(key, value);
        },
        [setVideoModel, updateConfig],
    );
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const addAsset = useAssetStore((state) => state.addAsset);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const isUserReady = useUserStore((state) => state.isReady);
    const sessionId = useUserStore((state) => state.sessionId);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [prompt, setPrompt] = useState("");
    const [negativePrompt, setNegativePrompt] = useState("");
    const [references, setReferences] = useState<ReferenceImage[]>([]);
    const [firstFrame, setFirstFrame] = useState<ReferenceImage | null>(null);
    const [lastFrame, setLastFrame] = useState<ReferenceImage | null>(null);
    const [videoReferences, setVideoReferences] = useState<ReferenceVideo[]>([]);
    const [audioReferences, setAudioReferences] = useState<ReferenceAudio[]>([]);
    const [results, setResults] = useState<GenerationResult[]>([]);
    const [logs, setLogs] = useState<GenerationLog[]>([]);
    const [running, setRunning] = useState(false);
    const [workbenchLayout, setWorkbenchLayoutState] = useState<WorkbenchLayout>("side");
    const [bottomSettingsCollapsed, setBottomSettingsCollapsed] = useState(true);
    const [promptDialogOpen, setPromptDialogOpen] = useState(false);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [assetPickerTarget, setAssetPickerTarget] = useState<AssetPickerTarget>("general");
    const [elementPickerIndex, setElementPickerIndex] = useState(0);
    const [elementUploadIndex, setElementUploadIndex] = useState(0);
    const [now, setNow] = useState(Date.now());
    const [selectedLogIds, setSelectedLogIds] = useState<string[]>([]);
    const [previewLog, setPreviewLog] = useState<GenerationLog | null>(null);
    const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
    const [taskCount, setTaskCount] = useState(1);
    const [syncingVideoIds, setSyncingVideoIds] = useState<string[]>([]);
    const [historyNeedsRefresh, setHistoryNeedsRefresh] = useState(false);
    const [historyRefreshing, setHistoryRefreshing] = useState(false);
    const historyRevisionRef = useRef<number | undefined>(undefined);
    const historyNeedsRefreshRef = useRef(false);
    const historyRefreshingRef = useRef(false);
    const hasHistoryDraftRef = useRef(false);
    const historyBusyRef = useRef(false);
    const pollingLogIdsRef = useRef(new Set<string>());
    const logsRef = useRef<GenerationLog[]>([]);
    const saveLogChainRef = useRef<Promise<void>>(Promise.resolve());
    const openedQueryIdRef = useRef("");
    const effectiveConfigRef = useRef(videoConfig);

    const isHistorySessionCurrent = (currentToken = token, currentUserId = userId) => {
        const state = useUserStore.getState();
        return isCurrentUserSession(currentToken, currentUserId) && state.sessionId === sessionId && state.sessionVersion === sessionVersion;
    };
    historyBusyRef.current = running || Boolean(syncingVideoIds.length);
    hasHistoryDraftRef.current = Boolean(configDraftRef.current || prompt.trim() || negativePrompt.trim() || references.length || firstFrame || lastFrame || videoReferences.length || audioReferences.length || selectedLogIds.length || previewLog || running || syncingVideoIds.length || results.some((result) => !logs.some((log) => log.id === (result.taskLogId || result.id))));
    const model = effectiveConfig.videoModel || effectiveConfig.model;
    const canGenerate = Boolean(prompt.trim());
    const pendingCount = results.filter((item) => item.status === "pending").length;
    const klingWorkbench = resolveKlingWorkbenchConfig(videoConfig, model);
    const klingWorkbenchVariant = klingWorkbench?.variant || "";
    const isKlingWorkbench = Boolean(klingWorkbench);
    const referenceImageLimit = isKlingWorkbench ? 2 : SEEDANCE_REFERENCE_LIMITS.images;
    const videoReferenceLimit = SEEDANCE_REFERENCE_LIMITS.videos;
    const pendingLogCount = logs.filter((log) => log.status === "生成中" && log.task && !log.video).length;
    const usesBackendVideoTasks = (value: AiConfig) => value.channelMode === "remote";

    const restorePendingLogResults = (sourceLogs: GenerationLog[]) => {
        const pendingLogs = sourceLogs.filter((log) => log.status === "生成中" && log.task && !log.video);
        if (!pendingLogs.length) return;
        setResults((value) => mergePendingLogResults(value, pendingLogs));
    };

    const pollPendingLogsOnce = (sourceLogs: GenerationLog[]) => {
        if (!isHistorySessionCurrent() || historyNeedsRefreshRef.current || historyRefreshingRef.current) return;
        const pendingLogs = sourceLogs.filter((log) => log.status === "生成中" && log.task && !log.video);
        if (!pendingLogs.length) return;
        pendingLogs.forEach((log) => {
            if (pollingLogIdsRef.current.has(log.id)) return;
            const resumeConfig = buildResumeVideoConfig(effectiveConfigRef.current, log);
            const taskId = videoLogTaskId(log);
            if (!taskId || !isAiConfigReady(resumeConfig, log.model, "video")) return;
            void pollPendingLogOnce(log, resumeConfig);
        });
    };

    useEffect(() => {
        if (!pendingCount && !pendingLogCount) return;
        const timer = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [pendingCount, pendingLogCount]);

    useEffect(() => {
        if (!pendingLogCount) return;
        const timer = window.setInterval(() => {
            pollPendingLogsOnce(logsRef.current);
        }, VIDEO_POLL_INTERVAL_MS);
        return () => window.clearInterval(timer);
    }, [pendingLogCount, token, userId, sessionId, sessionVersion]);

    useEffect(() => {
        if (!isUserReady) return;
        logsRef.current = [];
        configDraftRef.current = false;
        historyBusyRef.current = false;
        historyRevisionRef.current = undefined;
        historyNeedsRefreshRef.current = false;
        historyRefreshingRef.current = false;
        hasHistoryDraftRef.current = false;
        pollingLogIdsRef.current = new Set();
        saveLogChainRef.current = Promise.resolve();
        openedQueryIdRef.current = "";
        setHistoryNeedsRefresh(false);
        setHistoryRefreshing(false);
        setSyncingVideoIds([]);
        setPrompt("");
        setNegativePrompt("");
        setDeleteConfirmOpen(false);
        setPromptDialogOpen(false);
        setAssetPickerOpen(false);
        setLogs([]);
        setResults([]);
        setReferences([]);
        setFirstFrame(null);
        setLastFrame(null);
        setVideoReferences([]);
        setAudioReferences([]);
        setSelectedLogIds([]);
        setPreviewLog(null);
        setRunning(false);
        if (!token || !userId) return;
        try {
            const storedLayout = window.localStorage?.getItem(WORKBENCH_LAYOUT_KEY);
            if (storedLayout === "side" || storedLayout === "bottom") setWorkbenchLayoutState(storedLayout);
        } catch {
            // Keep the default layout when localStorage is unavailable.
        }
    }, [isUserReady, token, userId, sessionId, sessionVersion]);


    useEffect(() => {
        effectiveConfigRef.current = videoConfig;
    }, [videoConfig]);

    useEffect(() => {
        restorePendingLogResults(logs);
    }, [logs]);

    useEffect(() => {
        if (!isUserReady || !token || !userId) return;
        void loadAccountVideoHistory(token, userId).then((items) => {
            if (items && isHistorySessionCurrent(token, userId)) void syncBackendVideoTasks(items, token, userId);
        });
        return subscribeBusinessChanges((change) => {
            if (change.userId !== userId || (change.resource !== "video-history" && change.resource !== "all") || !isHistorySessionCurrent()) return;
            void loadAccountVideoHistory(token, userId);
        });
    }, [isUserReady, token, userId, sessionId, sessionVersion]);
    useEffect(() => {
        setActiveVideoModel("");
    }, [userId, sessionId, sessionVersion]);

    const setWorkbenchLayout = (layout: WorkbenchLayout) => {
        setWorkbenchLayoutState(layout);
        try {
            window.localStorage?.setItem(WORKBENCH_LAYOUT_KEY, layout);
        } catch {
            // Keep the in-memory layout when localStorage is unavailable.
        }
    };

    const pastePromptFromClipboard = async () => {
        try {
            const text = (await navigator.clipboard.readText()).trim();
            if (!isHistorySessionCurrent()) return;
            if (!text) {
                message.error("剪切板里没有可读取的文本");
                return;
            }
            setPrompt(text);
            message.success("已读取剪切板文本");
        } catch {
            message.error("剪切板里没有可读取的文本");
        }
    };

    const openAssetPicker = (target: AssetPickerTarget = "general") => {
        setAssetPickerTarget(target);
        setAssetPickerOpen(true);
    };

    const openElementAssetPicker = (index: number) => {
        setElementPickerIndex(index);
        openAssetPicker("element");
    };

    const uploadElementReferences = (index: number) => {
        setElementUploadIndex(index);
        elementFileInputRef.current?.click();
    };

    const updateElementList = (items: VideoElementItem[]) => {
        configDraftRef.current = true;
        updateConfig("videoElementList", normalizeKlingElementList(items));
    };

    const updateElementReferences = (elementIndex: number, updater: (references: VideoElementReference[]) => VideoElementReference[]) => {
        const list = normalizeKlingElementList(effectiveConfig.videoElementList);
        updateElementList(list.map((item, index) => (index === elementIndex ? { ...item, references: updater(item.references).slice(0, 4) } : item)));
    };

    const addElementReferences = async (elementIndex: number, files?: FileList | null) => {
        const selectedFiles = Array.from(files || []);
        const list = normalizeKlingElementList(effectiveConfig.videoElementList);
        const current = list[elementIndex];
        if (!current) return;
        const usable = selectedFiles.filter((file) => file.type.startsWith("image/") || file.type.startsWith("video/") || isSupportedAudioFile(file)).slice(0, Math.max(0, 4 - current.references.length));
        const unsupported = selectedFiles.length - usable.length;
        if (unsupported > 0) message.warning("已忽略超出数量或不支持的元素资源");
        const hideLoading = usable.length ? message.loading("正在上传元素资源...", 0) : null;
        try {
            const next = await Promise.all(usable.map(uploadElementReferenceFile));
            if (!isHistorySessionCurrent()) return;
            const filtered = next.filter((item): item is VideoElementReference => Boolean(item));
            updateElementReferences(elementIndex, (value) => [...value, ...filtered]);
            if (filtered.length) message.success(`已上传 ${filtered.length} 个元素资源`);
        } catch (error) {
            console.error("元素资源上传失败", error);
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "元素资源上传失败"));
        } finally {
            hideLoading?.();
        }
    };
    const addElementReferencesFromClipboard = async (elementIndex: number) => {
        try {
            const list = normalizeKlingElementList(effectiveConfig.videoElementList);
            const current = list[elementIndex];
            if (!current) return;
            const blobs = await readClipboardBlobs("image/");
            if (!blobs.length) {
                message.error("剪贴板中没有图片，请先复制图片后重试");
                return;
            }
            const next = await Promise.all(
                blobs.slice(0, Math.max(0, 4 - current.references.length)).map(async (blob, index) => {
                    const image = await uploadImage(blob);
                    return { id: nanoid(), kind: "image" as const, name: `clipboard-element-${index + 1}.png`, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
                }),
            );
            if (!isHistorySessionCurrent()) return;
            updateElementReferences(elementIndex, (value) => [...value, ...next]);
            message.success(`已读取 ${next.length} 个元素图片`);
        } catch (error) {
            console.error("读取剪贴板图片失败", error);
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "读取剪贴板图片失败"));
        }
    };

    const removeElementReference = (elementIndex: number, id: string) => {
        updateElementReferences(elementIndex, (value) => value.filter((item) => item.id !== id));
    };

    const moveElementReference = (elementIndex: number, index: number, offset: number) => {
        updateElementReferences(elementIndex, (value) => moveListItem(value, index, offset));
    };

    const addReferences = async (files?: FileList | null) => {
        const selectedFiles = Array.from(files || []);
        const unsupported = isKlingWorkbench ? selectedFiles.filter((file) => !file.type.startsWith("image/")) : selectedFiles.filter((file) => !file.type.startsWith("image/") && !file.type.startsWith("video/") && !isSupportedAudioFile(file));
        if (unsupported.length) message.warning(isKlingWorkbench ? "当前 Kling 模型仅支持参考图" : "已忽略不支持的参考素材，请使用图片、mp4/mov 视频或 mp3/wav 音频");
        const imageFiles = selectedFiles.filter((file) => file.type.startsWith("image/") && file.size <= SEEDANCE_REFERENCE_LIMITS.imageMaxBytes).slice(0, Math.max(0, referenceImageLimit - references.length));
        const videoFiles = isKlingWorkbench ? [] : selectedFiles.filter((file) => file.type.startsWith("video/") && file.size <= SEEDANCE_REFERENCE_LIMITS.videoMaxBytes).slice(0, Math.max(0, videoReferenceLimit - videoReferences.length));
        const audioFiles = isKlingWorkbench ? [] : selectedFiles.filter((file) => isSupportedAudioFile(file) && file.size <= SEEDANCE_REFERENCE_LIMITS.audioMaxBytes).slice(0, SEEDANCE_REFERENCE_LIMITS.audios - audioReferences.length);
        if (selectedFiles.some((file) => file.type.startsWith("image/") && file.size > SEEDANCE_REFERENCE_LIMITS.imageMaxBytes)) message.warning("已忽略超过 30MB 的参考图");
        if (selectedFiles.some((file) => file.type.startsWith("video/") && file.size > SEEDANCE_REFERENCE_LIMITS.videoMaxBytes)) message.warning("已忽略超过 50MB 的参考视频");
        if (selectedFiles.some((file) => isSupportedAudioFile(file) && file.size > SEEDANCE_REFERENCE_LIMITS.audioMaxBytes)) message.warning("已忽略超过 15MB 的参考音频");
        const hideLoading = imageFiles.length ? message.loading("正在上传参考图...", 0) : null;
        try {
            const nextReferences = await Promise.all(
                imageFiles.map(async (file) => {
                    const image = await uploadImage(file);
                    return { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
                }),
            );
            const nextVideoReferences = await Promise.all(
                videoFiles.map(async (file) => {
                    const video = await uploadMediaFile(file, "video-reference");
                    return { id: nanoid(), name: file.name, type: video.mimeType, url: video.url, storageKey: video.storageKey, bytes: video.bytes, width: video.width, height: video.height, durationMs: video.durationMs };
                }),
            );
            const nextAudioReferences = filterAudioReferencesByDuration(
                audioReferences,
                await Promise.all(
                    audioFiles.map(async (file) => {
                        const audio = await uploadMediaFile(file, "audio-reference");
                        return { id: nanoid(), name: file.name, type: audio.mimeType, url: audio.url, storageKey: audio.storageKey, durationMs: audio.durationMs };
                    }),
                ),
                message.warning,
            );
            if (!isHistorySessionCurrent()) return;
            setReferences((value) => [...value, ...nextReferences].slice(0, referenceImageLimit));
            setVideoReferences((value) => [...value, ...nextVideoReferences].slice(0, videoReferenceLimit));
            setAudioReferences((value) => [...value, ...nextAudioReferences].slice(0, SEEDANCE_REFERENCE_LIMITS.audios));
            if (nextReferences.length) message.success(`已上传 ${nextReferences.length} 张参考图`);
        } catch (error) {
            console.error("参考素材上传失败", error);
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "参考素材上传失败"));
        } finally {
            hideLoading?.();
        }
    };

    const uploadFrameReference = async (slot: "first" | "last", files?: FileList | null) => {
        const file = Array.from(files || []).find((item) => item.type.startsWith("image/"));
        if (!file) {
            message.error("请选择首尾帧图片");
            return;
        }
        if (file.size > SEEDANCE_REFERENCE_LIMITS.imageMaxBytes) {
            message.warning("已忽略超过 30MB 的首尾帧图片");
            return;
        }
        const hideLoading = message.loading(slot === "first" ? "正在上传首帧..." : "正在上传尾帧...", 0);
        try {
            const image = await uploadImage(file);
            if (!isHistorySessionCurrent()) return;
            const next = { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
            slot === "first" ? setFirstFrame(next) : setLastFrame(next);
        } catch (error) {
            console.error("首尾帧上传失败", error);
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "首尾帧上传失败"));
        } finally {
            hideLoading();
        }
    };

    const uploadElementReferenceFile = async (file: File): Promise<VideoElementReference | null> => {
        if (file.type.startsWith("image/")) {
            if (file.size > SEEDANCE_REFERENCE_LIMITS.imageMaxBytes) return null;
            const image = await uploadImage(file);
            return { id: nanoid(), kind: "image", name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
        }
        if (file.type.startsWith("video/")) {
            if (file.size > SEEDANCE_REFERENCE_LIMITS.videoMaxBytes) return null;
            const video = await uploadMediaFile(file, "video-reference");
            if (video.durationMs && (video.durationMs < 3000 || video.durationMs > 8000)) {
                message.warning("已忽略不符合时长要求的元素视频：3-8 秒");
                return null;
            }
            return { id: nanoid(), kind: "video", name: file.name, type: video.mimeType, url: video.url, storageKey: video.storageKey, bytes: video.bytes, width: video.width, height: video.height, durationMs: video.durationMs };
        }
        if (isSupportedAudioFile(file)) {
            if (file.size > SEEDANCE_REFERENCE_LIMITS.audioMaxBytes) return null;
            const audio = await uploadMediaFile(file, "audio-reference");
            if (audio.durationMs && (audio.durationMs < 5000 || audio.durationMs > 30000)) {
                message.warning("已忽略不符合时长要求的元素音频：5-30 秒");
                return null;
            }
            return { id: nanoid(), kind: "audio", name: file.name, type: audio.mimeType, url: audio.url, storageKey: audio.storageKey, durationMs: audio.durationMs };
        }
        return null;
    };

    const addReferencesFromClipboard = async () => {
        if (!referenceImageLimit) {
            message.warning("当前 Kling 模型不支持参考图");
            return;
        }
        try {
            const blobs = await readClipboardBlobs("image/");
            if (!blobs.length) {
                message.error("剪贴板中没有图片，请先复制图片后重试");
                return;
            }
            const nextReferences = await Promise.all(
                blobs.slice(0, Math.max(0, referenceImageLimit - references.length)).map(async (blob, index) => {
                    const image = await uploadImage(blob);
                    return { id: nanoid(), name: `clipboard-${index + 1}.png`, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
                }),
            );
            if (!isHistorySessionCurrent()) return;
            setReferences((value) => [...value, ...nextReferences].slice(0, referenceImageLimit));
            message.success(`已读取 ${nextReferences.length} 张参考图`);
        } catch (error) {
            console.error("读取剪贴板图片失败", error);
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "读取剪贴板图片失败"));
        }
    };
    const setFrameFromClipboard = async (slot: "first" | "last") => {
        try {
            const [blob] = await readClipboardBlobs("image/");
            if (!blob) {
                message.error("剪贴板中没有图片，请先复制图片后重试");
                return;
            }
            if (blob.size > SEEDANCE_REFERENCE_LIMITS.imageMaxBytes) {
                message.warning("已忽略超过 30MB 的首尾帧图片");
                return;
            }
            const hideLoading = message.loading(slot === "first" ? "正在读取首帧..." : "正在读取尾帧...", 0);
            try {
                const image = await uploadImage(blob);
                if (!isHistorySessionCurrent()) return;
                const next = { id: nanoid(), name: slot === "first" ? "clipboard-first-frame.png" : "clipboard-last-frame.png", type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
                slot === "first" ? setFirstFrame(next) : setLastFrame(next);
                message.success(slot === "first" ? "已读取首帧" : "已读取尾帧");
            } finally {
                hideLoading();
            }
        } catch (error) {
            console.error("读取剪贴板图片失败", error);
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "读取剪贴板图片失败"));
        }
    };

    const addVideoReferencesFromClipboard = async () => {
        try {
            const items = await navigator.clipboard.read();
            const blobs = await Promise.all(items.flatMap((item) => item.types.filter((type) => type.startsWith("video/")).map((type) => item.getType(type))));
            if (!blobs.length) {
                message.error("剪切板里没有可读取的视频");
                return;
            }
            const usable = blobs.filter((blob) => blob.size <= SEEDANCE_REFERENCE_LIMITS.videoMaxBytes).slice(0, Math.max(0, videoReferenceLimit - videoReferences.length));
            if (blobs.some((blob) => blob.size > SEEDANCE_REFERENCE_LIMITS.videoMaxBytes)) message.warning("已忽略超过 50MB 的参考视频");
            const nextVideoReferences = await Promise.all(
                usable.map(async (blob, index) => {
                    const video = await uploadMediaFile(blob, "video-reference");
                    return { id: nanoid(), name: `clipboard-video-${index + 1}.mp4`, type: video.mimeType, url: video.url, storageKey: video.storageKey, bytes: video.bytes, width: video.width, height: video.height, durationMs: video.durationMs };
                }),
            );
            if (!isHistorySessionCurrent()) return;
            setVideoReferences((value) => [...value, ...nextVideoReferences].slice(0, videoReferenceLimit));
            message.success(`已读取 ${nextVideoReferences.length} 个参考视频`);
        } catch {
            if (isHistorySessionCurrent()) message.error("剪切板里没有可读取的视频");
        }
    };

    const addAudioReferencesFromClipboard = async () => {
        try {
            const items = await navigator.clipboard.read();
            const blobs = await Promise.all(items.flatMap((item) => item.types.filter((type) => type.startsWith("audio/")).map((type) => item.getType(type))));
            if (!blobs.length) {
                message.error("剪切板里没有可读取的音频");
                return;
            }
            const usable = blobs.filter((blob) => blob.size <= SEEDANCE_REFERENCE_LIMITS.audioMaxBytes).slice(0, SEEDANCE_REFERENCE_LIMITS.audios - audioReferences.length);
            if (blobs.some((blob) => blob.size > SEEDANCE_REFERENCE_LIMITS.audioMaxBytes)) message.warning("已忽略超过 15MB 的参考音频");
            const nextAudioReferences = filterAudioReferencesByDuration(
                audioReferences,
                await Promise.all(
                    usable.map(async (blob, index) => {
                        const audio = await uploadMediaFile(blob, "audio-reference");
                        return { id: nanoid(), name: `clipboard-audio-${index + 1}.mp3`, type: audio.mimeType, url: audio.url, storageKey: audio.storageKey, durationMs: audio.durationMs };
                    }),
                ),
                message.warning,
            );
            if (!isHistorySessionCurrent()) return;
            setAudioReferences((value) => [...value, ...nextAudioReferences].slice(0, SEEDANCE_REFERENCE_LIMITS.audios));
            message.success(`已读取 ${nextAudioReferences.length} 个参考音频`);
        } catch {
            if (isHistorySessionCurrent()) message.error("剪切板里没有可读取的音频");
        }
    };

    const removeReference = async (id: string) => {
        const reference = references.find((item) => item.id === id);
        try {
            assertHistorySession();
            if (reference?.storageKey && !referenceUsedByGeneration(reference, logs, results)) await deleteStoredImages([reference.storageKey]);
            if (isHistorySessionCurrent(token, userId)) setReferences((value) => value.filter((ref) => ref.id !== id));
        } catch (error) {
            if (isHistorySessionCurrent(token, userId)) message.error(getErrorMessage(error, "参考图文件删除失败"));
        }
    };

    const removeFrameReference = async (slot: "first" | "last") => {
        const reference = slot === "first" ? firstFrame : lastFrame;
        try {
            assertHistorySession();
            if (reference?.storageKey && !referenceUsedByGeneration(reference, logs, results)) await deleteStoredImages([reference.storageKey]);
            if (!isHistorySessionCurrent(token, userId)) return;
            slot === "first" ? setFirstFrame((current) => current?.id === reference?.id ? null : current) : setLastFrame((current) => current?.id === reference?.id ? null : current);
        } catch (error) {
            if (isHistorySessionCurrent(token, userId)) message.error(getErrorMessage(error, "首尾帧文件删除失败"));
        }
    };

    const removeVideoReference = async (id: string) => {
        const reference = videoReferences.find((item) => item.id === id);
        try {
            assertHistorySession();
            if (reference?.storageKey && !mediaReferenceUsedByGeneration(reference.storageKey, logs, results)) await deleteStoredMedia([reference.storageKey]);
            if (isHistorySessionCurrent(token, userId)) setVideoReferences((value) => value.filter((ref) => ref.id !== id));
        } catch (error) {
            if (isHistorySessionCurrent(token, userId)) message.error(getErrorMessage(error, "参考视频文件删除失败"));
        }
    };

    const removeAudioReference = async (id: string) => {
        const reference = audioReferences.find((item) => item.id === id);
        try {
            assertHistorySession();
            if (reference?.storageKey && !mediaReferenceUsedByGeneration(reference.storageKey, logs, results)) await deleteStoredMedia([reference.storageKey]);
            if (isHistorySessionCurrent(token, userId)) setAudioReferences((value) => value.filter((ref) => ref.id !== id));
        } catch (error) {
            if (isHistorySessionCurrent(token, userId)) message.error(getErrorMessage(error, "参考音频文件删除失败"));
        }
    };

    const generate = async () => {
        const snapshot = buildRequestSnapshot();
        if (!snapshot) return;
        console.info("[Video Workbench] submitting video", {
            selectedModel: model,
            requestModel: snapshot.config.model,
            requestVideoModel: snapshot.config.videoModel,
            channelId: snapshot.config.videoChannelId,
        });
        const saved = await submitGenerationSnapshot(snapshot);
        if (saved && isHistorySessionCurrent()) setPrompt((value) => normalizeSubmittedText(value).trim() === snapshot.text ? "" : value);
    };

    const buildRequestSnapshot = ({
        promptText = prompt,
        negativePromptText,
        referenceItems = references,
        firstFrameItem = firstFrame,
        lastFrameItem = lastFrame,
        videoReferenceItems = videoReferences,
        audioReferenceItems = audioReferences,
        taskCountValue = taskCount,
        configValue = videoConfig,
        modelValue = model,
    }: {
        promptText?: string;
        negativePromptText?: string;
        referenceItems?: ReferenceImage[];
        firstFrameItem?: ReferenceImage | null;
        lastFrameItem?: ReferenceImage | null;
        videoReferenceItems?: ReferenceVideo[];
        audioReferenceItems?: ReferenceAudio[];
        taskCountValue?: number;
        configValue?: AiConfig;
        modelValue?: string;
    } = {}) => {
        if (!token) {
            useUserStore.getState().requestLogin();
            return null;
        }
        if (historyRevisionRef.current === undefined || historyNeedsRefreshRef.current || historyRefreshingRef.current) {
            if (!historyRefreshingRef.current) markHistoryNeedsRefresh();
            message.error("请先刷新视频历史；当前草稿会保留，确认刷新后再生成");
            return null;
        }
        const text = normalizeSubmittedText(promptText).trim();
        const currentNegativePrompt = (negativePromptText ?? configValue.videoNegativePrompt ?? negativePrompt).trim();
        const klingV26 = isAPIMartKlingV26Config(configValue, modelValue);
        const klingV3 = isKlingV3Config(configValue, modelValue);
        const kling = klingV26 || klingV3;
        if (!text) {
            message.error("请输入视频提示词");
            return null;
        }
        if (!isAiConfigReady(configValue, modelValue, "video")) {
            message.warning("请先完成配置");
            openUserSettings("models", true);
            return null;
        }
        if (kling && referenceItems.length > 2) {
            message.error("Kling 参考图最多 2 张");
            return null;
        }
        if (klingV26 && boolConfig(configValue.videoGenerateAudio, false)) {
            if (configValue.videoMode !== "pro") {
                message.error("Kling v2.6 音频生成需要 pro 模式");
                return null;
            }
            if (referenceItems.length > 1) {
                message.error("Kling v2.6 开启音频时最多 1 张参考图");
                return null;
            }
        }
        if (klingV3) {
            const elementError = validateKlingElementList(configValue.videoElementList);
            if (elementError) {
                message.error(elementError);
                return null;
            }
        }
        if (!kling && !isMiniMaxH3Model(modelValue) && !isWan3VideoModel(modelValue) && !isAgnesVideoV25Model(modelValue)) {
            const videoReferenceError = seedanceVideoReferenceError(videoReferenceItems);
            if (videoReferenceError) {
                message.error(`${videoReferenceError}。${seedanceVideoReferenceHint}`);
                return null;
            }
        }
        const frameReferencesEnabled = !kling && supportsVideoFrameReferences(modelValue, channelProtocolForConfig({ ...configValue, model: modelValue }));
        const normalizedConfig = buildVideoConfig({ ...configValue, videoNegativePrompt: currentNegativePrompt }, modelValue);
        const imageReferences = [...referenceItems].slice(0, kling ? 2 : referenceItems.length);
        return {
            text,
            model: modelValue,
            config: normalizedConfig,
            references: imageReferences,
            firstFrame: frameReferencesEnabled ? firstFrameItem : null,
            lastFrame: frameReferencesEnabled ? lastFrameItem : null,
            videoReferences: kling ? [] : [...videoReferenceItems],
            audioReferences: kling ? [] : [...audioReferenceItems],
            taskCount: normalizeVideoCount(taskCountValue),
        };
    };

    const submitGenerationSnapshot = async (snapshot: {
        text: string;
        model: string;
        config: AiConfig;
        references: ReferenceImage[];
        firstFrame?: ReferenceImage | null;
        lastFrame?: ReferenceImage | null;
        videoReferences: ReferenceVideo[];
        audioReferences: ReferenceAudio[];
        taskCount: number;
    }) => {
        if (!isHistorySessionCurrent() || historyRefreshingRef.current) return false;
        historyBusyRef.current = true;
        hasHistoryDraftRef.current = true;
        setRunning(true);
        setPreviewLog(null);
        setNow(Date.now());
        const pendingLogs = Array.from({ length: snapshot.taskCount }, () => {
            const clientTaskId = `client_video_task_${nanoid()}`;
            const task: VideoResponse = { id: clientTaskId, task_id: clientTaskId, model: snapshot.model, status: "queued", progress: 0, created_at: Date.now(), size: snapshot.config.size, seconds: snapshot.config.videoSeconds };
            return buildLog({
                prompt: snapshot.text,
                model: snapshot.model,
                config: snapshot.config,
                references: snapshot.references,
                firstFrame: snapshot.firstFrame,
                lastFrame: snapshot.lastFrame,
                videoReferences: snapshot.videoReferences,
                audioReferences: snapshot.audioReferences,
                durationMs: 0,
                status: "生成中",
                task,
                taskCount: snapshot.taskCount,
                lastPolledAt: Date.now(),
            });
        });
        setResults((value) => sortVideoResults([...pendingLogs.map((log) => createResultFromLog(log, "pending")), ...value]));
        try {
            const settled = await Promise.allSettled(pendingLogs.map((log) => runVideoTask(log, snapshot)));
            if (!isHistorySessionCurrent(token, userId)) return;
            const nextLogs = settled.map((item) => item.status === "fulfilled" ? item.value : null).filter((item): item is NonNullable<typeof item> => Boolean(item));
            const createdCount = nextLogs.filter((item) => item.status === "生成中").length;
            const failedCount = nextLogs.filter((item) => item.status === "失败").length;
            const uncertain = settled.filter((item) => item.status === "rejected" && item.reason instanceof PendingGenerationTaskError);
            const saveFailed = settled.some((item) => item.status === "rejected" && !(item.reason instanceof PendingGenerationTaskError));
            if (createdCount && !saveFailed) message.success(`已创建 ${createdCount} 个视频任务`);
            else if (createdCount) message.warning(`已保存 ${createdCount} 个视频任务，部分记录未保存，请刷新历史，不要重复生成`);
            if (uncertain.length) message.warning(uncertain.map((item) => item.status === "rejected" ? item.reason.message : "").join("；"));
            if (failedCount) message.warning(`${failedCount} 个视频任务创建失败`);
            return !saveFailed;
        } finally {
            if (isHistorySessionCurrent(token, userId)) setRunning(false);
        }
    };

    const runVideoTask = async (
        pendingLog: GenerationLog,
        snapshot: {
            text: string;
            model: string;
            config: AiConfig;
            references: ReferenceImage[];
            firstFrame?: ReferenceImage | null;
            lastFrame?: ReferenceImage | null;
            videoReferences: ReferenceVideo[];
            audioReferences: ReferenceAudio[];
            taskCount: number;
        },
    ) => {
        let created: { task: VideoResponse };
        let latestTask = pendingLog.task!;
        try {
            created = await createVideoGenerationTask(snapshot.config, snapshot.text,
                { references: snapshot.references, firstFrame: snapshot.firstFrame, lastFrame: snapshot.lastFrame, videoReferences: snapshot.videoReferences, audioReferences: snapshot.audioReferences },
                (progress, task) => {
                    latestTask = { ...task, progress };
                    if (isHistorySessionCurrent(token, userId)) setResults((value) => updateResultByLogId(value, pendingLog.id, { progress, task: latestTask }));
                },
                { clientTaskId: pendingLog.task?.id, source: "video-workbench" });
        } catch (error) {
            if (error instanceof PendingGenerationTaskError) {
                const nextLog = { ...pendingLog, task: { ...latestTask, id: error.taskId, task_id: error.taskId }, taskNotice: error.message, lastPolledAt: Date.now() };
                assertHistorySession();
                setResults((value) => updateResultByLogId(value, pendingLog.id, { task: nextLog.task, taskNotice: error.message }));
                try {
                    await saveGenerationLog(nextLog);
                } catch (saveError) {
                    if (isHistorySessionCurrent()) {
                        commitVideoHistory(dedupeVideoLogs([nextLog, ...logsRef.current.filter((log) => log.id !== nextLog.id)]), historyRevisionRef.current!);
                        message.error(`待确认任务记录保存失败：${historyErrorMessage(saveError, "请刷新历史确认，不要重复生成")}`);
                    }
                }
                throw error;
            }
            const durationMs = Date.now() - pendingLog.createdAt;
            const nextLog = { ...pendingLog, status: "失败" as const, durationMs, lastPolledAt: Date.now(), error: errorMessage(error), errorDetail: errorDetail(error) };
            try {
                await saveGenerationLog(nextLog);
                assertHistorySession();
                setResults((value) => updateResultByLogId(value, pendingLog.id, { status: "failed", taskLogId: nextLog.id, error: nextLog.error, errorDetail: nextLog.errorDetail, durationMs }));
                return nextLog;
            } catch (saveError) {
                if (isHistorySessionCurrent()) message.error(historyErrorMessage(saveError, "生成记录保存失败"));
                throw saveError;
            }
        }
        const nextLog = isFailedVideoTask(created.task)
            ? { ...pendingLog, task: created.task, status: "失败" as const, error: formatVideoTaskError(created.task), errorDetail: errorDetail(new VideoRequestError(formatVideoTaskError(created.task), created.task)), lastPolledAt: Date.now() }
            : { ...pendingLog, task: created.task, lastPolledAt: Date.now() };
        try {
            await saveGenerationLog(nextLog);
            assertHistorySession();
        } catch (error) {
            if (isHistorySessionCurrent()) message.error(`视频任务已提交，记录保存失败：${historyErrorMessage(error, "请刷新历史记录，不要重复生成")}`);
            throw error;
        }
        setResults((value) => updateResultByLogId(value, pendingLog.id, { status: nextLog.status === "失败" ? "failed" : "pending", error: nextLog.error, errorDetail: nextLog.errorDetail, progress: created.task.progress, task: created.task, taskLogId: nextLog.id, lastPolledAt: nextLog.lastPolledAt }));
        return nextLog;
    };

    const retryResult = (result: GenerationResult) => {
        const retryChannelId = videoTaskChannelId(result.task);
        const snapshot = buildRequestSnapshot({
            promptText: result.prompt,
            negativePromptText: result.config.videoNegativePrompt || "",
            referenceItems: result.references,
            firstFrameItem: result.firstFrame,
            lastFrameItem: result.lastFrame,
            videoReferenceItems: result.videoReferences,
            audioReferenceItems: result.audioReferences,
            taskCountValue: 1,
            configValue: { ...videoConfig, ...result.config, ...(retryChannelId ? { videoChannelId: retryChannelId, activeChannelId: retryChannelId } : {}), model: result.model, videoModel: result.model },
            modelValue: result.model,
        });
        if (!snapshot) return;
        void submitGenerationSnapshot(snapshot);
    };

    const previewGenerationResult = (result: GenerationResult) => {
        setPreviewLog(null);
        setResults((value) => value.filter((item) => item.id !== result.id));
        setPrompt(result.prompt);
        setNegativePrompt(result.config.videoNegativePrompt || "");
        setReferences(result.references || []);
        setFirstFrame(result.firstFrame || null);
        setLastFrame(result.lastFrame || null);
        setVideoReferences(result.videoReferences || []);
        setAudioReferences(result.audioReferences || []);
        const nextModel = result.config.videoModel || result.model;
        const nextChannelId = resolveVideoChannelId(effectiveConfig, nextModel, videoTaskChannelId(result.task), result.config.videoChannelId, result.config.activeChannelId);
        if (nextModel) setVideoModel(nextModel);
        if (nextChannelId) {
            updateConfig("videoChannelId", nextChannelId);
            updateConfig("activeChannelId", nextChannelId);
        }
        if (result.config.size) updateConfig("videoSize", result.config.size);
        if (result.config.vquality) updateConfig("vquality", result.config.vquality);
        if (result.config.videoSeconds) updateConfig("videoSeconds", result.config.videoSeconds);
        if (result.config.videoMode) updateConfig("videoMode", result.config.videoMode);
        updateConfig("videoMultiShot", result.config.videoMultiShot || "false");
        updateConfig("videoShotType", result.config.videoShotType || "intelligence");
        updateConfig("videoMultiPrompt", normalizeKlingMultiPrompts(result.config.videoMultiPrompt));
        updateConfig("videoElementList", normalizeKlingElementList(result.config.videoElementList));
        updateConfig("videoNegativePrompt", result.config.videoNegativePrompt || "");
        if (result.config.videoGenerateAudio) updateConfig("videoGenerateAudio", result.config.videoGenerateAudio);
        if (result.config.videoWatermark) updateConfig("videoWatermark", result.config.videoWatermark);
        updateConfig("videoCharacterOrientation", normalizeCharacterOrientation(result.config.videoCharacterOrientation));
    };

    const downloadVideo = async (video: GeneratedVideo) => {
        const hideLoading = message.loading("正在下载视频...", 0);
        try {
            const url = await resolveMediaSource(video.storageKey, video.url);
            const blob = await downloadRemoteMedia(url);
            if (isHistorySessionCurrent()) saveAs(blob, `video-${video.id.slice(-8)}.mp4`);
        } catch (error) {
            if (isHistorySessionCurrent()) message.error(getErrorMessage(error, "视频下载失败"));
        } finally {
            hideLoading();
        }
    };

    const syncVideo = async (video: GeneratedVideo, index = 0) => {
        if (!isHistorySessionCurrent() || historyRefreshingRef.current) return null;
        if (isCloudVideo(video)) return video;
        historyBusyRef.current = true;
        setSyncingVideoIds((ids) => Array.from(new Set([...ids, video.id])));
        const hideLoading = message.loading("正在同步视频到云端存储...", 0);
        try {
            const uploaded = await uploadRemoteMediaToServer(video.url, `video-${index + 1}.mp4`);
            assertHistorySession();
            return {
                ...video,
                url: uploaded.url,
                storageKey: uploaded.storageKey,
                width: uploaded.width || video.width,
                height: uploaded.height || video.height,
                bytes: uploaded.bytes || video.bytes,
                mimeType: uploaded.mimeType || video.mimeType,
                durationMs: uploaded.durationMs || video.durationMs,
            };
        } catch (error) {
            if (isHistorySessionCurrent()) message.error(historyErrorMessage(error, "视频同步失败"));
            return null;
        } finally {
            hideLoading();
            if (isHistorySessionCurrent()) setSyncingVideoIds((ids) => ids.filter((id) => id !== video.id));
        }
    };

    const syncResultVideo = async (resultId: string, video: GeneratedVideo, index: number) => {
        const synced = await syncVideo(video, index);
        if (!synced || !isHistorySessionCurrent(token, userId)) return;
        try {
            const log = logsRef.current.find((item) => item.video?.id === video.id);
            if (!log) throw new Error("生成记录尚未保存，请刷新历史后重试；视频草稿已保留");
            await saveGenerationLog({ ...log, video: synced }, true, log);
            assertHistorySession();
            setResults((value) => updateResult(value, resultId, { video: synced }));
            message.success("视频已同步到云端存储");
        } catch (error) {
            if (isHistorySessionCurrent()) message.error(historyErrorMessage(error, "视频记录保存失败"));
        }
    };

    const syncLogVideo = async (log: GenerationLog, video: GeneratedVideo, index: number) => {
        const synced = await syncVideo(video, index);
        if (!synced || !isHistorySessionCurrent(token, userId)) return;
        try {
            await saveGenerationLog({ ...log, video: synced }, true, log);
            assertHistorySession();
            if (previewLog?.id === log.id) setPreviewLog(logsRef.current.find((item) => item.id === log.id) || null);
            message.success("视频已同步到云端存储");
        } catch (error) {
            if (isHistorySessionCurrent()) message.error(historyErrorMessage(error, "视频记录保存失败"));
        }
    };

    const saveResultToAssets = async (video: GeneratedVideo) => {
        try {
            assertHistorySession();
            await addAsset({ kind: "video", title: "生成视频", coverUrl: "", tags: [], source: "视频创作台", data: { url: video.url, storageKey: video.storageKey, width: video.width, height: video.height, bytes: video.bytes, mimeType: video.mimeType }, metadata: { source: "video-page", prompt } });
            if (isHistorySessionCurrent(token, userId)) message.success("已加入我的素材");
        } catch (error) {
            if (isHistorySessionCurrent(token, userId)) message.error(getErrorMessage(error, "加入我的素材失败"));
        }
    };

    const insertPickedAsset = async (payload: InsertAssetPayload) => {
        if (!isHistorySessionCurrent()) return;
        const insertImage = async () => {
            if (!referenceImageLimit) {
                message.warning("当前 Kling 模型不支持参考图");
                return;
            }
            if (payload.kind !== "image") {
                message.warning("请选择图片素材");
                return;
            }
            setReferences((value) => [...value, { id: nanoid(), name: payload.title, type: payload.mimeType || "image/*", dataUrl: payload.dataUrl, storageKey: payload.storageKey }].slice(0, referenceImageLimit));
        };
        const insertFrame = (slot: "first" | "last") => {
            if (payload.kind !== "image") {
                message.warning("请选择图片素材");
                return;
            }
            const next = { id: nanoid(), name: payload.title, type: payload.mimeType || "image/*", dataUrl: payload.dataUrl, storageKey: payload.storageKey };
            slot === "first" ? setFirstFrame(next) : setLastFrame(next);
        };
        const insertVideo = () => {
            if (isKlingWorkbench) {
                message.warning("当前 Kling 模型不支持参考视频");
                return;
            }
            if (payload.kind !== "video") {
                message.warning("请选择视频素材");
                return;
            }
            setVideoReferences((value) =>
                [...value, { id: nanoid(), name: payload.title, type: payload.mimeType || "video/mp4", url: payload.url, storageKey: payload.storageKey, width: payload.width, height: payload.height, bytes: payload.bytes }].slice(0, videoReferenceLimit),
            );
        };
        const insertAudio = () => {
            if (isKlingWorkbench) {
                message.warning("当前 Kling v2.6 不支持参考音频");
                return;
            }
            if (payload.kind !== "audio") {
                message.warning("请选择音频素材");
                return;
            }
            const next = filterAudioReferencesByDuration(audioReferences, [{ id: nanoid(), name: payload.title, type: payload.mimeType || "audio/mpeg", url: payload.url, storageKey: payload.storageKey, durationMs: payload.durationMs }], message.warning);
            setAudioReferences((value) => [...value, ...next].slice(0, SEEDANCE_REFERENCE_LIMITS.audios));
        };

        if (assetPickerTarget === "element") {
            const next = elementReferenceFromAsset(payload);
            if (!next) {
                message.warning("请选择图片、视频或音频素材");
            } else {
                updateElementReferences(elementPickerIndex, (value) => [...value, next]);
            }
        } else if (assetPickerTarget === "firstFrame") {
            insertFrame("first");
        } else if (assetPickerTarget === "lastFrame") {
            insertFrame("last");
        } else if (assetPickerTarget === "image") {
            await insertImage();
        } else if (assetPickerTarget === "video") {
            insertVideo();
        } else if (assetPickerTarget === "audio") {
            insertAudio();
        } else if (payload.kind === "text") {
            setPrompt(payload.content);
        } else if (payload.kind === "image") {
            await insertImage();
        } else if (payload.kind === "video") {
            insertVideo();
        } else if (payload.kind === "audio") {
            insertAudio();
        }
        if (isHistorySessionCurrent()) setAssetPickerOpen(false);
    };

    const elementReferenceFromAsset = (payload: InsertAssetPayload): VideoElementReference | null => {
        if (payload.kind === "image")
            return { id: nanoid(), kind: "image", name: payload.title, type: payload.mimeType || "image/*", dataUrl: payload.dataUrl, storageKey: payload.storageKey, bytes: payload.bytes, width: payload.width, height: payload.height };
        if (payload.kind === "video") return { id: nanoid(), kind: "video", name: payload.title, type: payload.mimeType || "video/mp4", url: payload.url, storageKey: payload.storageKey, bytes: payload.bytes, width: payload.width, height: payload.height };
        if (payload.kind === "audio") return { id: nanoid(), kind: "audio", name: payload.title, type: payload.mimeType || "audio/mpeg", url: payload.url, storageKey: payload.storageKey, durationMs: payload.durationMs };
        return null;
    };

    const createSession = () => {
        setPrompt("");
        setNegativePrompt("");
        setReferences([]);
        setFirstFrame(null);
        setLastFrame(null);
        setVideoReferences([]);
        setAudioReferences([]);
        updateConfig("videoElementList", defaultKlingElementList());
        updateConfig("videoNegativePrompt", "");
        updateConfig("videoMultiPrompt", defaultKlingMultiPrompts());
        setResults([]);
        setSelectedLogIds([]);
        setPreviewLog(null);
        configDraftRef.current = false;
        hasHistoryDraftRef.current = false;
    };

    const deleteSelectedLogs = async () => {
        try {
            await serializeHistoryMutation(async () => {
                const selectedLogs = logsRef.current.filter((log) => selectedLogIds.includes(log.id));
                const deleteKeys = new Set(selectedLogs.flatMap(videoLogDeleteKeys));
                const deletedLogs = logsRef.current.filter((log) => selectedLogIds.includes(log.id) || videoLogDeleteKeys(log).some((key) => deleteKeys.has(key)));
                const nextLogs = logsRef.current.filter((log) => !deletedLogs.some((deleted) => deleted.id === log.id));
                const keys = disposableLogStorageKeys(deletedLogs, nextLogs, [firstFrame, lastFrame, ...references].filter((item): item is ReferenceImage => Boolean(item)), [...videoReferences, ...audioReferences], results);
                assertHistoryWritable();
                const deleted = await deleteAccountVideoLogs(deletedLogs);
                if (!deleted) return;
                commitVideoHistory(nextLogs, deleted.revision);
                setResults((value) => value.filter((item) => !selectedLogIds.includes(item.id) && !selectedLogIds.includes(item.taskLogId || "") && !videoResultIdentityKeys(item).some((key) => deleteKeys.has(key))));
                if (previewLog && deletedLogs.some((log) => log.id === previewLog.id)) setPreviewLog(null);
                setSelectedLogIds([]);
                setDeleteConfirmOpen(false);
                try {
                    await deleteBackendVideoTasks(deletedLogs);
                    assertHistorySession();
                    await Promise.all([deleteStoredMedia(keys.media), deleteStoredImages(keys.images)]);
                } catch (error) {
                    if (isHistorySessionCurrent()) message.warning(`记录已删除，但关联文件或任务清理失败：${getErrorMessage(error, "请稍后重试")}`);
                }
            });
        } catch (error) {
            if (isHistorySessionCurrent()) message.error(historyErrorMessage(error, "删除视频生成记录失败"));
        }
    };

    const deleteBackendVideoTasks = async (items: GenerationLog[]) => {
        assertHistorySession();
        await Promise.all(items.filter((item) => item.task && !isLocalClientVideoTask(item.task)).map((item) => deleteVideoGenerationTask(buildResumeVideoConfig(effectiveConfigRef.current, item), item.task)));
    };

    const deleteAccountVideoLogs = async (items: GenerationLog[]) => {
        assertHistoryWritable();
        const ids = Array.from(new Set(items.flatMap(videoLogDeleteKeys)));
        if (!ids.length) return;
        return deleteVideoGenerationLogs(token, ids, historyRevisionRef.current);
    };


    const syncBackendVideoTasks = async (baseLogs?: GenerationLog[], currentToken = token, currentUserId = userId) => {
        const config = effectiveConfigRef.current;
        if (!isHistorySessionCurrent(currentToken, currentUserId) || !usesBackendVideoTasks(config)) return baseLogs || [];
        try {
            return await serializeHistoryMutation(async () => {
                assertHistoryWritable();
                const tasks = await listVideoGenerationTasks(config);
                assertHistorySession();
                const mergedLogs = mergeBackendVideoTasks(logsRef.current, tasks.filter(isRecoverableBackendVideoTask), config);
                if (!tasks.some(isRecoverableBackendVideoTask)) return logsRef.current;
                const saved = await saveVideoGenerationLogs(currentToken, mergedLogs.map(serializeLog), historyRevisionRef.current);
                const normalized = await Promise.all(saved.data.map(normalizeLog));
                commitVideoHistory(normalized, saved.revision);
                return normalized;
            });
        } catch (error) {
            if (isHistorySessionCurrent(currentToken, currentUserId)) message.error(historyErrorMessage(error, "读取视频任务失败"));
            return baseLogs || logsRef.current;
        }
    };

    const loadAccountVideoHistory = async (currentToken: string, currentUserId: string, discardDraft = false) => {
        try {
            return await serializeHistoryMutation(async () => {
                const remoteLogs = await fetchVideoGenerationLogs<GenerationLog>(currentToken);
                assertHistorySession();
                if (!discardDraft && (hasHistoryDraftRef.current || historyNeedsRefreshRef.current)) {
                    if (remoteLogs.revision !== historyRevisionRef.current) markHistoryNeedsRefresh();
                    return undefined;
                }
                const normalizedLogs = await Promise.all(remoteLogs.data.map(normalizeLog));
                assertHistorySession();
                if (!discardDraft && (hasHistoryDraftRef.current || historyNeedsRefreshRef.current)) {
                    if (remoteLogs.revision !== historyRevisionRef.current) markHistoryNeedsRefresh();
                    return undefined;
                }
                if (discardDraft) createSession();
                commitVideoHistory(normalizedLogs, remoteLogs.revision);
                setResults(normalizedLogs.filter((log) => log.status === "生成中" && log.task && !log.video).map((log) => createResultFromLog(log, "pending")));
                historyNeedsRefreshRef.current = false;
                setHistoryNeedsRefresh(false);
                setDeleteConfirmOpen(false);
                return normalizedLogs;
            });
        } catch (error) {
            if (isHistorySessionCurrent(currentToken, currentUserId)) message.error(historyErrorMessage(error, "读取视频生成记录失败"));
            return undefined;
        }
    };

    const refreshVideoHistory = () => {
        const refresh = async () => {
            if (!isHistorySessionCurrent() || historyRefreshingRef.current || historyBusyRef.current) return;
            historyRefreshingRef.current = true;
            setHistoryRefreshing(true);
            try {
                const items = await loadAccountVideoHistory(token, userId, true);
                if (items && isHistorySessionCurrent()) await syncBackendVideoTasks(items);
            } finally {
                if (isHistorySessionCurrent()) {
                    historyRefreshingRef.current = false;
                    setHistoryRefreshing(false);
                }
            }
        };
        if (hasHistoryDraftRef.current) {
            modal.confirm({
                title: "刷新视频历史并丢弃当前草稿？",
                content: "当前提示词、参考素材、未保存的生成结果和选择将被清空。只有成功读取服务器记录后才会丢弃草稿；已提交的生成任务不会取消。",
                okText: "丢弃草稿并刷新",
                cancelText: "保留草稿",
                onOk: refresh,
            });
        } else {
            void refresh();
        }
    };

    const markHistoryNeedsRefresh = () => {
        historyNeedsRefreshRef.current = true;
        setHistoryNeedsRefresh(true);
    };

    const historyErrorMessage = (error: unknown, fallback: string) => isBusinessConflict(error)
        ? "视频历史版本已变化或尚未加载（409/428），本次操作未保存，草稿已保留。请点击刷新历史并确认后重试。"
        : getErrorMessage(error, fallback);


    const assertHistorySession = () => {
        if (!isHistorySessionCurrent(token, userId)) throw new Error("登录状态已变化，请重新打开生成记录");
    };

    const assertHistoryWritable = () => {
        assertHistorySession();
        if (historyNeedsRefreshRef.current || historyRevisionRef.current === undefined) {
            throw new ApiRequestError("视频历史需要刷新，草稿已保留", historyRevisionRef.current === undefined ? 428 : 409, 409, null);
        }
    };

    const serializeHistoryMutation = <T,>(operation: () => Promise<T>): Promise<T> => {
        const result = saveLogChainRef.current.then(async () => {
            assertHistorySession();
            try {
                return await operation();
            } catch (error) {
                if (isHistorySessionCurrent() && isBusinessConflict(error)) markHistoryNeedsRefresh();
                throw error;
            }
        });
        saveLogChainRef.current = result.then(() => undefined, () => undefined);
        return result;
    };

    const commitVideoHistory = (nextLogs: GenerationLog[], revision: number) => {
        assertHistorySession();
        logsRef.current = sortVideoLogs(nextLogs);
        historyRevisionRef.current = revision;
        setLogs(logsRef.current);
    };

    const saveGenerationLog = (log: GenerationLog, existingOnly = false, sourceLog?: GenerationLog) => serializeHistoryMutation(async () => {
        assertHistoryWritable();
        const current = logsRef.current.find((item) => item.id === log.id);
        if (existingOnly && !current) throw new Error("生成记录已删除");
        if (sourceLog && current !== sourceLog) throw new ApiRequestError("生成记录已更新，请刷新后重试", 409, 409, null);
        const saved = await saveVideoGenerationLogs(token, [serializeLog(log)], historyRevisionRef.current);
        assertHistorySession();
        const savedLog = saved.data.find((item) => item.id === log.id);
        if (!savedLog) throw new Error("服务端未返回已保存的生成记录");
        const committed = await normalizeLog(savedLog);
        assertHistorySession();
        commitVideoHistory(dedupeVideoLogs([committed, ...logsRef.current.filter((item) => item.id !== log.id)]), saved.revision);
    });


    const pollPendingLogOnce = async (log: GenerationLog, resumeConfig: AiConfig) => {
        pollingLogIdsRef.current.add(log.id);
        try {
            const task = await pollVideoGenerationTaskStatus(resumeConfig, log.task!);
            assertHistorySession();
            const durationMs = Date.now() - (log.createdAt || Date.now());
            const baseLog = { ...log, task, taskNotice: undefined, durationMs, lastPolledAt: Date.now() };
            if (isFailedVideoTask(task) || (isCompletedVideoTask(task) && !task.video_url && !task.url)) {
                const error = isFailedVideoTask(task) ? formatVideoTaskError(task) : "视频生成完成但没有返回视频地址";
                const nextLog = { ...baseLog, status: "失败" as const, error, errorDetail: errorDetail(new VideoRequestError(error, task)) };
                await saveGenerationLog(nextLog, true, log);
                assertHistorySession();
                setResults((value) => updateResultByLogId(value, log.id, { status: "failed", task, error: nextLog.error, errorDetail: nextLog.errorDetail, durationMs, lastPolledAt: nextLog.lastPolledAt }));
                return;
            }
            if (isCompletedVideoTask(task)) {
                const video = videoFromTaskResponse(task, durationMs);
                let storedVideo = stableStorageMedia(video);
                if (!storedVideo.storageKey.startsWith("server:")) {
                    const recovered = await recoverVideoMedia({ url: video.url, storageKey: video.storageKey, taskId: task.task_id || task.id, videoId: task.video_id, model: task.model || log.model });
                    assertHistorySession();
                    storedVideo = { ...video, url: recovered.url || video.url, storageKey: recovered.storageKey };
                }
                await saveGenerationLog({ ...baseLog, status: "成功", video: storedVideo, error: undefined, errorDetail: undefined }, true, log);
                assertHistorySession();
                setResults((value) => value.filter((item) => item.taskLogId !== log.id && item.id !== log.id));
                return;
            }
            await saveGenerationLog(baseLog, true, log);
            assertHistorySession();
            setResults((value) => updateResultByLogId(value, log.id, { task, progress: task.progress ?? log.task?.progress, taskNotice: undefined, durationMs, lastPolledAt: baseLog.lastPolledAt }));
        } catch (error) {
            if (isHistorySessionCurrent()) setResults((value) => updateResultByLogId(value, log.id, { taskNotice: `暂时无法确认视频任务状态，已保留当前进度，将继续查询：${getErrorMessage(error, "查询失败")}` }));
        } finally {
            if (isHistorySessionCurrent()) pollingLogIdsRef.current.delete(log.id);
        }
    };

    const previewGenerationLog = (log: GenerationLog) => {
        setPreviewLog(log);
        setPrompt(log.prompt);
        setNegativePrompt(log.config.videoNegativePrompt || "");
        setReferences(log.references || []);
        setFirstFrame(log.firstFrame || null);
        setLastFrame(log.lastFrame || null);
        setVideoReferences(log.videoReferences || []);
        setAudioReferences(log.audioReferences || []);
        const nextModel = log.config.videoModel || log.model;
        const nextChannelId = resolveVideoChannelId(effectiveConfig, nextModel, videoTaskChannelId(log.task), log.config.videoChannelId, log.config.activeChannelId);
        if (nextModel) setVideoModel(nextModel);
        if (nextChannelId) {
            updateConfig("videoChannelId", nextChannelId);
            updateConfig("activeChannelId", nextChannelId);
        }
        if (log.config.size) updateConfig("videoSize", log.config.size);
        if (log.config.vquality) updateConfig("vquality", log.config.vquality);
        if (log.config.videoSeconds) updateConfig("videoSeconds", log.config.videoSeconds);
        if (log.config.videoMode) updateConfig("videoMode", log.config.videoMode);
        updateConfig("videoMultiShot", log.config.videoMultiShot || "false");
        updateConfig("videoShotType", log.config.videoShotType || "intelligence");
        updateConfig("videoMultiPrompt", normalizeKlingMultiPrompts(log.config.videoMultiPrompt));
        updateConfig("videoNegativePrompt", log.config.videoNegativePrompt || "");
        if (log.config.videoGenerateAudio) updateConfig("videoGenerateAudio", log.config.videoGenerateAudio);
        if (log.config.videoWatermark) updateConfig("videoWatermark", log.config.videoWatermark);
        updateConfig("videoCharacterOrientation", normalizeCharacterOrientation(log.config.videoCharacterOrientation));
    };

    useEffect(() => {
        const id = new URLSearchParams(window.location.search).get("id")?.trim() || "";
        if (!id || openedQueryIdRef.current === id) return;
        const log = logs.find((item) => item.id === id);
        if (!log) return;
        openedQueryIdRef.current = id;
        previewGenerationLog(log);
    }, [logs]);

    const retryGenerationLog = (log: GenerationLog) => {
        const retryChannelId = videoTaskChannelId(log.task);
        const snapshot = buildRequestSnapshot({
            promptText: log.prompt,
            negativePromptText: log.config.videoNegativePrompt || "",
            referenceItems: log.references || [],
            firstFrameItem: log.firstFrame || null,
            lastFrameItem: log.lastFrame || null,
            videoReferenceItems: log.videoReferences || [],
            audioReferenceItems: log.audioReferences || [],
            taskCountValue: 1,
            configValue: { ...videoConfig, ...log.config, ...(retryChannelId ? { videoChannelId: retryChannelId, activeChannelId: retryChannelId } : {}), model: log.model, videoModel: log.model },
            modelValue: log.model,
        });
        if (!snapshot) return;
        void submitGenerationSnapshot(snapshot);
    };

    return (
        <div className="flex h-full min-h-0 flex-col overflow-hidden bg-[var(--workspace-page)] text-[var(--workspace-ink)]">
            {token && userId ? (
                <div role={historyNeedsRefresh ? "alert" : undefined} className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--workspace-border)] px-4 py-2 text-sm">
                    <span className="text-[var(--workspace-muted)]">{historyNeedsRefresh ? "视频历史有更新或版本冲突。当前草稿已保留；请确认刷新后再保存或删除。" : "视频历史以服务器已保存的记录为准"}</span>
                    <Button size="small" icon={<RotateCcw className="size-3.5" />} loading={historyRefreshing} disabled={running || Boolean(syncingVideoIds.length)} onClick={refreshVideoHistory}>刷新历史</Button>
                </div>
            ) : null}
            <main className={`${workbenchLayout === "side" ? "grid grid-cols-1 overflow-y-auto lg:grid-cols-[420px_minmax(0,1fr)] lg:overflow-hidden" : "relative flex flex-col overflow-hidden"} min-h-0 flex-1 gap-3 p-3`}>
                {workbenchLayout === "side" ? (
                    <>
                        {isKlingWorkbench ? (
                            <KlingV26WorkbenchPanel
                                isKlingV3={klingWorkbenchVariant === "v3"}
                                currentLayout={workbenchLayout}
                                prompt={prompt}
                                negativePrompt={negativePrompt}
                                references={references}
                                config={videoConfig}
                                model={model}
                                canGenerate={canGenerate}
                                running={running}
                                pendingCount={pendingCount}
                                taskCount={taskCount}
                                onTaskCountChange={setTaskCount}
                                updateConfig={updateVideoConfig}
                                onLayoutChange={setWorkbenchLayout}
                                onPromptChange={setPrompt}
                                onNegativePromptChange={(value) => {
                                    setNegativePrompt(value);
                                    updateConfig("videoNegativePrompt", value);
                                }}
                                onOpenPromptLibrary={() => setPromptDialogOpen(true)}
                                onOpenAssetPicker={openAssetPicker}
                                onPastePrompt={() => void pastePromptFromClipboard()}
                                onClearPrompt={() => setPrompt("")}
                                onPasteReferences={() => void addReferencesFromClipboard()}
                                onUploadReferences={() => fileInputRef.current?.click()}
                                onRemoveReference={(id) => void removeReference(id)}
                                onMoveReference={(index, offset) => setReferences((value) => moveListItem(value, index, offset))}
                                onPasteElementReferences={(index) => void addElementReferencesFromClipboard(index)}
                                onUploadElementReferences={uploadElementReferences}
                                onOpenElementAssetPicker={openElementAssetPicker}
                                onRemoveElementReference={removeElementReference}
                                onMoveElementReference={moveElementReference}
                                onGenerate={() => void generate()}
                            />
                        ) : (
                            <WorkbenchPanel
                                layout="side"
                                currentLayout={workbenchLayout}
                                prompt={prompt}
                                references={references}
                                firstFrame={firstFrame}
                                lastFrame={lastFrame}
                                videoReferences={videoReferences}
                                audioReferences={audioReferences}
                                config={videoConfig}
                                model={model}
                                canGenerate={canGenerate}
                                running={running}
                                pendingCount={pendingCount}
                                taskCount={taskCount}
                                onTaskCountChange={setTaskCount}
                                updateConfig={updateVideoConfig}
                                onLayoutChange={setWorkbenchLayout}
                                onPromptChange={setPrompt}
                                onOpenPromptLibrary={() => setPromptDialogOpen(true)}
                                onOpenAssetPicker={openAssetPicker}
                                onPastePrompt={() => void pastePromptFromClipboard()}
                                onClearPrompt={() => setPrompt("")}
                                onPasteReferences={() => void addReferencesFromClipboard()}
                                onPasteFrame={(slot) => void setFrameFromClipboard(slot)}
                                onPasteVideoReferences={() => void addVideoReferencesFromClipboard()}
                                onPasteAudioReferences={() => void addAudioReferencesFromClipboard()}
                                onUploadReferences={() => fileInputRef.current?.click()}
                                onUploadFrame={(slot) => (slot === "first" ? firstFrameInputRef.current?.click() : lastFrameInputRef.current?.click())}
                                onRemoveFrame={(slot) => void removeFrameReference(slot)}
                                onRemoveReference={(id) => void removeReference(id)}
                                onMoveReference={(index, offset) => setReferences((value) => moveListItem(value, index, offset))}
                                onRemoveVideoReference={(id) => void removeVideoReference(id)}
                                onMoveVideoReference={(index, offset) => setVideoReferences((value) => moveListItem(value, index, offset))}
                                onRemoveAudioReference={(id) => void removeAudioReference(id)}
                                onMoveAudioReference={(index, offset) => setAudioReferences((value) => moveListItem(value, index, offset))}
                                onGenerate={() => void generate()}
                            />
                        )}
                        <ResultsPanel
                            results={results}
                            logs={logs}
                            pendingCount={pendingCount}
                            now={now}
                            selectedLogIds={selectedLogIds}
                            activeLogId={previewLog?.id}
                            onSelectedLogIdsChange={setSelectedLogIds}
                            onCreateSession={createSession}
                            onDeleteSelected={() => setDeleteConfirmOpen(true)}
                            onDeleteLog={(log) => {
                                setSelectedLogIds([log.id]);
                                setDeleteConfirmOpen(true);
                            }}
                            onPreviewLog={previewGenerationLog}
                            onRetryLog={retryGenerationLog}
                            onPreviewResult={previewGenerationResult}
                            onRetryResult={retryResult}
                            onCopyPrompt={(value) => void copyPrompt(value, (content) => message.success(content))}
                            onDownload={downloadVideo}
                            onSyncResult={syncResultVideo}
                            onSyncLog={syncLogVideo}
                            onSaveAsset={saveResultToAssets}
                            syncingVideoIds={syncingVideoIds}
                        />
                    </>
                ) : (
                    <>
                        <ResultsPanel
                            className="min-h-0 flex-1 overflow-y-auto"
                            results={results}
                            logs={logs}
                            pendingCount={pendingCount}
                            now={now}
                            selectedLogIds={selectedLogIds}
                            activeLogId={previewLog?.id}
                            onSelectedLogIdsChange={setSelectedLogIds}
                            onCreateSession={createSession}
                            onDeleteSelected={() => setDeleteConfirmOpen(true)}
                            onDeleteLog={(log) => {
                                setSelectedLogIds([log.id]);
                                setDeleteConfirmOpen(true);
                            }}
                            onPreviewLog={previewGenerationLog}
                            onRetryLog={retryGenerationLog}
                            onPreviewResult={previewGenerationResult}
                            onRetryResult={retryResult}
                            onCopyPrompt={(value) => void copyPrompt(value, (content) => message.success(content))}
                            onDownload={downloadVideo}
                            onSyncResult={syncResultVideo}
                            onSyncLog={syncLogVideo}
                            onSaveAsset={saveResultToAssets}
                            syncingVideoIds={syncingVideoIds}
                        />
                        <WorkbenchPanel
                            layout="bottom"
                            currentLayout={workbenchLayout}
                            prompt={prompt}
                            negativePrompt={negativePrompt}
                            references={references}
                            firstFrame={firstFrame}
                            lastFrame={lastFrame}
                            videoReferences={videoReferences}
                            audioReferences={audioReferences}
                            config={videoConfig}
                            model={model}
                            canGenerate={canGenerate}
                            running={running}
                            pendingCount={pendingCount}
                            taskCount={taskCount}
                            onTaskCountChange={setTaskCount}
                            updateConfig={updateVideoConfig}
                            onLayoutChange={setWorkbenchLayout}
                            onPromptChange={setPrompt}
                            onNegativePromptChange={(value) => {
                                setNegativePrompt(value);
                                updateConfig("videoNegativePrompt", value);
                            }}
                            onOpenPromptLibrary={() => setPromptDialogOpen(true)}
                            onOpenAssetPicker={openAssetPicker}
                            onPastePrompt={() => void pastePromptFromClipboard()}
                            onClearPrompt={() => setPrompt("")}
                            onPasteReferences={() => void addReferencesFromClipboard()}
                            onPasteFrame={(slot) => void setFrameFromClipboard(slot)}
                            onPasteVideoReferences={() => void addVideoReferencesFromClipboard()}
                            onPasteAudioReferences={() => void addAudioReferencesFromClipboard()}
                            onUploadReferences={() => fileInputRef.current?.click()}
                            onUploadFrame={(slot) => (slot === "first" ? firstFrameInputRef.current?.click() : lastFrameInputRef.current?.click())}
                            onRemoveFrame={(slot) => void removeFrameReference(slot)}
                            onRemoveReference={(id) => void removeReference(id)}
                            onMoveReference={(index, offset) => setReferences((value) => moveListItem(value, index, offset))}
                            onRemoveVideoReference={(id) => void removeVideoReference(id)}
                            onMoveVideoReference={(index, offset) => setVideoReferences((value) => moveListItem(value, index, offset))}
                            onRemoveAudioReference={(id) => void removeAudioReference(id)}
                            onMoveAudioReference={(index, offset) => setAudioReferences((value) => moveListItem(value, index, offset))}
                            onGenerate={() => void generate()}
                            bottomSettingsCollapsed={bottomSettingsCollapsed}
                            setBottomSettingsCollapsed={setBottomSettingsCollapsed}
                        />
                    </>
                )}
            </main>
            <input
                ref={fileInputRef}
                type="file"
                accept={isKlingWorkbench ? "image/*" : "image/*,video/mp4,video/quicktime,audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav"}
                multiple
                className="hidden"
                onChange={(event) => {
                    void addReferences(event.target.files);
                    event.target.value = "";
                }}
            />
            <input
                ref={elementFileInputRef}
                type="file"
                accept="image/*,video/mp4,video/quicktime,audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav"
                multiple
                className="hidden"
                onChange={(event) => {
                    void addElementReferences(elementUploadIndex, event.target.files);
                    event.target.value = "";
                }}
            />
            <input
                ref={firstFrameInputRef}
                type="file"
                accept="image/*"
                className="hidden"
                onChange={(event) => {
                    void uploadFrameReference("first", event.target.files);
                    event.target.value = "";
                }}
            />
            <input
                ref={lastFrameInputRef}
                type="file"
                accept="image/*"
                className="hidden"
                onChange={(event) => {
                    void uploadFrameReference("last", event.target.files);
                    event.target.value = "";
                }}
            />
            <PromptSelectDialog open={promptDialogOpen} onOpenChange={setPromptDialogOpen} onSelect={setPrompt} />
            <AssetPickerModal open={assetPickerOpen} defaultTab="my-assets" onInsert={(payload) => void insertPickedAsset(payload)} onClose={() => setAssetPickerOpen(false)} />
            <Modal title="删除生成记录" open={deleteConfirmOpen} onCancel={() => setDeleteConfirmOpen(false)} onOk={deleteSelectedLogs} okText="删除" okButtonProps={{ danger: true }} cancelText="取消">
                确定删除选中的 {selectedLogIds.length} 条生成记录吗？
            </Modal>
        </div>
    );
}

function WorkbenchPanel({
    layout,
    currentLayout,
    prompt,
    negativePrompt = "",
    references,
    firstFrame,
    lastFrame,
    videoReferences,
    audioReferences,
    config,
    model,
    canGenerate,
    running,
    pendingCount,
    taskCount,
    onTaskCountChange,
    updateConfig,
    onLayoutChange,
    onPromptChange,
    onNegativePromptChange,
    onOpenPromptLibrary,
    onOpenAssetPicker,
    onPastePrompt,
    onClearPrompt,
    onPasteReferences,
    onPasteFrame,
    onPasteVideoReferences,
    onPasteAudioReferences,
    onUploadReferences,
    onUploadFrame,
    onRemoveFrame,
    onRemoveReference,
    onMoveReference,
    onRemoveVideoReference,
    onMoveVideoReference,
    onRemoveAudioReference,
    onMoveAudioReference,
    onGenerate,
    bottomSettingsCollapsed = true,
    setBottomSettingsCollapsed,
}: {
    layout: WorkbenchLayout;
    currentLayout: WorkbenchLayout;
    prompt: string;
    negativePrompt?: string;
    references: ReferenceImage[];
    firstFrame: ReferenceImage | null;
    lastFrame: ReferenceImage | null;
    videoReferences: ReferenceVideo[];
    audioReferences: ReferenceAudio[];
    config: AiConfig;
    model: string;
    canGenerate: boolean;
    running: boolean;
    pendingCount: number;
    taskCount: number;
    onTaskCountChange: (value: number) => void;
    updateConfig: UpdateAiConfig;
    onLayoutChange: (layout: WorkbenchLayout) => void;
    onPromptChange: (value: string) => void;
    onNegativePromptChange?: (value: string) => void;
    onOpenPromptLibrary: () => void;
    onOpenAssetPicker: (target?: AssetPickerTarget) => void;
    onPastePrompt: () => void;
    onClearPrompt: () => void;
    onPasteReferences: () => void;
    onPasteFrame: (slot: "first" | "last") => void;
    onPasteVideoReferences: () => void;
    onPasteAudioReferences: () => void;
    onUploadReferences: () => void;
    onUploadFrame: (slot: "first" | "last") => void;
    onRemoveFrame: (slot: "first" | "last") => void;
    onRemoveReference: (id: string) => void;
    onMoveReference: (index: number, offset: number) => void;
    onRemoveVideoReference: (id: string) => void;
    onMoveVideoReference: (index: number, offset: number) => void;
    onRemoveAudioReference: (id: string) => void;
    onMoveAudioReference: (index: number, offset: number) => void;
    onGenerate: () => void;
    bottomSettingsCollapsed?: boolean;
    setBottomSettingsCollapsed?: (value: boolean) => void;
}) {
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const frameReferencesEnabled = supportsVideoFrameReferences(model, channelProtocolForConfig({ ...config, model }));
    const cogVideoX3 = isCogVideoX3Model(model);
    const audioGenerationEnabled = supportsVideoAudioGeneration(model);
    const generateAudio = boolConfig(config.videoGenerateAudio, false);
    const klingBottomConfig = resolveKlingWorkbenchConfig(config, model);
    const klingBottomVariant = klingBottomConfig?.variant || "";
    const klingBottom = Boolean(klingBottomConfig);
    const showAudioSwitch = klingBottom || audioGenerationEnabled;
    const motionControl = isAPIMartKlingMotionControlConfig(config, model);
    const bottomSettingsGridClass = motionControl
        ? showAudioSwitch
            ? "lg:grid-cols-[1.3fr_0.8fr_0.8fr_0.7fr_0.8fr_0.8fr_0.7fr_auto_auto]"
            : "lg:grid-cols-[1.3fr_0.8fr_0.8fr_0.7fr_0.8fr_0.7fr_auto_auto]"
        : showAudioSwitch
          ? "lg:grid-cols-[1.3fr_0.8fr_0.8fr_0.7fr_0.8fr_0.7fr_auto_auto]"
          : "lg:grid-cols-[1.3fr_0.8fr_0.8fr_0.7fr_0.7fr_auto_auto]";
    const initializedKlingV3BottomSecondsRef = useRef(false);

    useEffect(() => {
        if (klingBottomVariant !== "v3" || initializedKlingV3BottomSecondsRef.current) return;
        initializedKlingV3BottomSecondsRef.current = true;
        if (String(config.videoSeconds || "").trim() === "6") updateConfig("videoSeconds", "3");
    }, [config.videoSeconds, klingBottomVariant, updateConfig]);

    if (layout === "bottom") {
        return (
            <div className="z-40 flex shrink-0 justify-center">
                <div className="pointer-events-auto max-h-[calc(100dvh-7rem)] w-full max-w-5xl overflow-y-auto rounded-2xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] p-3 text-[var(--workspace-ink)]">
                    <div className="flex flex-col gap-3">
                        <div className="grid gap-2 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-start">
                            <Input.TextArea
                                value={prompt}
                                onChange={(event) => onPromptChange(event.target.value)}
                                placeholder="描述镜头运动、主体动作、场景氛围和画面风格"
                                autoSize={{ minRows: 2, maxRows: 4 }}
                                className="rounded-2xl"
                                onPressEnter={(event) => {
                                    if (!event.shiftKey && canGenerate) onGenerate();
                                }}
                            />
                            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">
                                <Button aria-label="清空输入" title="清空输入" icon={<Trash2 className="size-4" />} onClick={onClearPrompt} />
                                <Button aria-label="提示词库" title="提示词库" icon={<BookOpen className="size-4" />} onClick={onOpenPromptLibrary} />
                                <Button aria-label="我的素材" title="我的素材" icon={<FolderPlus className="size-4" />} onClick={() => onOpenAssetPicker()} />
                                <Button
                                    title="参数配置"
                                    aria-label="参数配置"
                                    aria-expanded={!bottomSettingsCollapsed}
                                    className={`lg:hidden ${!bottomSettingsCollapsed ? "!border-[var(--workspace-border)] !bg-[var(--workspace-selected)] !text-[var(--workspace-ink)]" : ""}`}
                                    icon={<SlidersHorizontal className="size-4" />}
                                    onClick={() => setBottomSettingsCollapsed?.(!bottomSettingsCollapsed)}
                                />
                                <Button aria-label="切换到侧边工作台" title="切换到侧边工作台" icon={<PanelLeft className="size-4" />} onClick={() => onLayoutChange("side")} />
                                <Button type="primary" className="h-9 rounded-xl px-4 font-medium lg:!hidden" icon={<Sparkles className="size-4" />} disabled={!canGenerate} onClick={onGenerate}>
                                    {pendingCount ? `${pendingCount} 生成中` : "开始创作"}
                                </Button>
                            </div>
                        </div>
                        {klingBottom ? <Input.TextArea value={negativePrompt} onChange={(event) => onNegativePromptChange?.(event.target.value)} placeholder="负面提示词" autoSize={{ minRows: 1, maxRows: 3 }} className="rounded-2xl" /> : null}
                        <div className={`grid grid-cols-2 gap-2 sm:grid-cols-3 ${bottomSettingsGridClass} ${bottomSettingsCollapsed ? "hidden lg:grid" : "grid"}`}>
                            <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
                                模型
                                <ModelPicker
                                    config={config}
                                    value={model}
                                    channelId={config.videoChannelId}
                                    onChange={(value, channelId) => {
                                        updateConfig("videoModel", value);
                                        if (channelId) updateConfig("videoChannelId", channelId);
                                    }}
                                    capability="video"
                                    className="canvas-compact-control !h-11 !rounded-xl"
                                    onMissingConfig={() => openUserSettings("models", false)}
                                    fullWidth
                                />
                            </label>
                            {klingBottom ? (
                                <KlingV26BottomSettings config={config} updateConfig={updateConfig} generateAudio={generateAudio} isKlingV3={klingBottomVariant === "v3"} />
                            ) : (
                                <>
                                    <QuickSelect
                                        label="清晰度"
                                        value={normalizeVideoResolutionValue(config.vquality)}
                                        options={isSeedanceVideoConfig(config) ? videoResolutionOptions.slice(0, 3) : videoResolutionOptions}
                                        onChange={(value) => {
                                            updateConfig("vquality", value);
                                            updateConfig("size", videoSizeForResolution(value, config.size));
                                        }}
                                    />
                                    <QuickSelect label="尺寸" value={videoSizeForResolution(config.vquality, config.size)} options={videoSizeOptions(config.vquality)} onChange={(value) => updateConfig("size", value)} />
                                    {cogVideoX3 ? (
                                        <QuickSelect label="秒数" value={normalizeCogVideoX3Duration(config.videoSeconds)} options={cogVideoX3DurationOptions} onChange={(value) => updateConfig("videoSeconds", value)} />
                                    ) : (
                                        <QuickNumber
                                            label="秒数"
                                            value={isGrokVideoModel(model) ? String(Math.min(GROK_VIDEO_MAX_SECONDS, Number(normalizeVideoSeconds(config.videoSeconds)))) : normalizeVideoSeconds(config.videoSeconds)}
                                            min={1}
                                            max={isGrokVideoModel(model) ? GROK_VIDEO_MAX_SECONDS : 30}
                                            onChange={(value) => updateConfig("videoSeconds", value)}
                                        />
                                    )}
                                    {audioGenerationEnabled ? <QuickSwitch label="生成音频" checked={generateAudio} onChange={(checked) => updateConfig("videoGenerateAudio", String(checked))} /> : null}
                                    {motionControl ? (
                                        <QuickSelect
                                            label="角色朝向参考"
                                            value={normalizeCharacterOrientation(config.videoCharacterOrientation)}
                                            options={characterOrientationOptions}
                                            onChange={(value) => updateConfig("videoCharacterOrientation", value)}
                                        />
                                    ) : null}
                                </>
                            )}
                            <QuickNumber label="任务" value={String(taskCount)} min={1} max={6} onChange={(value) => onTaskCountChange(normalizeVideoCount(value))} />
                            <ReferenceQuickActions imageCount={references.length} videoCount={videoReferences.length} audioCount={audioReferences.length} onPasteReferences={onPasteReferences} onUploadReferences={onUploadReferences} />
                            <Button type="primary" className="hidden h-11 min-w-28 items-center justify-center gap-1.5 rounded-xl lg:flex" icon={<Sparkles className="size-4" />} disabled={!canGenerate} onClick={onGenerate}>
                                {pendingCount ? `${pendingCount} 生成中` : "开始创作"}
                            </Button>
                        </div>
                        {firstFrame || lastFrame || references.length || videoReferences.length || audioReferences.length ? (
                            <div className="grid gap-2">
                                {firstFrame || lastFrame ? <FrameReferenceStrip firstFrame={firstFrame} lastFrame={lastFrame} compact onUploadFrame={onUploadFrame} onRemoveFrame={onRemoveFrame} /> : null}
                                {references.length ? <ReferenceImageStrip references={references} compact onRemoveReference={onRemoveReference} onMoveReference={onMoveReference} /> : null}
                                {videoReferences.length ? <ReferenceVideoStrip references={videoReferences} compact onRemoveReference={onRemoveVideoReference} onMoveReference={onMoveVideoReference} /> : null}
                                {audioReferences.length ? <ReferenceAudioStrip references={audioReferences} compact onRemoveReference={onRemoveAudioReference} onMoveReference={onMoveAudioReference} /> : null}
                            </div>
                        ) : null}
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div className="flex min-h-[420px] flex-col overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] shadow-sm  lg:min-h-0">
            <div className="shrink-0 p-4 pb-3">
                <WorkbenchHeader currentLayout={currentLayout} onLayoutChange={onLayoutChange} />
            </div>
            <div className="thin-scrollbar min-h-0 flex-1 space-y-3 overflow-y-auto px-4 pb-3">
                <WorkbenchSection title="提示词">
                    <div className="space-y-2">
                        <div className="flex flex-wrap gap-1">
                            <Button size="small" icon={<ClipboardPaste className="size-3.5" />} onClick={onPastePrompt}>
                                读取剪贴板
                            </Button>
                            <Button size="small" icon={<Trash2 className="size-3.5" />} onClick={onClearPrompt}>
                                清空
                            </Button>
                            <Button size="small" icon={<BookOpen className="size-3.5" />} onClick={onOpenPromptLibrary}>
                                提示词库
                            </Button>
                            <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onOpenAssetPicker()}>
                                我的素材
                            </Button>
                        </div>
                        <Input.TextArea value={prompt} onChange={(event) => onPromptChange(event.target.value)} rows={6} placeholder="描述镜头运动、主体动作、场景氛围和画面风格" />
                    </div>
                </WorkbenchSection>
                {frameReferencesEnabled ? (
                    <WorkbenchSection title="首尾帧" count={[firstFrame, lastFrame].filter(Boolean).length}>
                        <FrameReferenceStrip firstFrame={firstFrame} lastFrame={lastFrame} onPasteFrame={onPasteFrame} onUploadFrame={onUploadFrame} onOpenAssetPicker={onOpenAssetPicker} onRemoveFrame={onRemoveFrame} />
                    </WorkbenchSection>
                ) : null}
                <WorkbenchSection title="参考图" count={references.length}>
                    <div className="space-y-2">
                        <div className="flex flex-wrap gap-1">
                            <Button size="small" icon={<ClipboardPaste className="size-3.5" />} onClick={onPasteReferences}>
                                剪切板
                            </Button>
                            <Button size="small" icon={<Upload className="size-3.5" />} onClick={onUploadReferences}>
                                上传
                            </Button>
                            <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onOpenAssetPicker("image")}>
                                从素材库选择
                            </Button>
                        </div>
                        <ReferenceImageStrip references={references} onRemoveReference={onRemoveReference} onMoveReference={onMoveReference} />
                    </div>
                </WorkbenchSection>
                <WorkbenchSection title="参考视频" count={videoReferences.length}>
                    <div className="space-y-2">
                        <div className="flex flex-wrap gap-1">
                            <Button size="small" icon={<ClipboardPaste className="size-3.5" />} onClick={onPasteVideoReferences}>
                                剪贴板
                            </Button>
                            <Button size="small" icon={<Upload className="size-3.5" />} onClick={onUploadReferences}>
                                上传
                            </Button>
                            <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onOpenAssetPicker("video")}>
                                从素材库选择
                            </Button>
                        </div>
                        <ReferenceVideoStrip references={videoReferences} onRemoveReference={onRemoveVideoReference} onMoveReference={onMoveVideoReference} />
                    </div>
                </WorkbenchSection>
                <WorkbenchSection title="参考音频" count={audioReferences.length}>
                    <div className="space-y-2">
                        <div className="flex flex-wrap gap-1">
                            <Button size="small" icon={<ClipboardPaste className="size-3.5" />} onClick={onPasteAudioReferences}>
                                剪贴板
                            </Button>
                            <Button size="small" icon={<Upload className="size-3.5" />} onClick={onUploadReferences}>
                                上传
                            </Button>
                            <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onOpenAssetPicker("audio")}>
                                从素材库选择
                            </Button>
                        </div>
                        <ReferenceAudioStrip references={audioReferences} onRemoveReference={onRemoveAudioReference} onMoveReference={onMoveAudioReference} />
                    </div>
                </WorkbenchSection>
                {motionControl ? <CharacterOrientationSetting value={config.videoCharacterOrientation} onChange={(value) => updateConfig("videoCharacterOrientation", value)} /> : null}
                <GenerationSettings config={config} model={model} updateConfig={updateConfig} />
                <WorkbenchSection title="任务数量">
                    <TaskCountControl value={taskCount} onChange={onTaskCountChange} />
                </WorkbenchSection>
            </div>
            <div className="shrink-0 border-t border-[var(--workspace-border)] p-4 ">
                <Button type="primary" size="large" block icon={<Sparkles className="size-4" />} disabled={!canGenerate} onClick={onGenerate}>
                    {pendingCount ? `生成中（${pendingCount}）` : "开始生成"}
                </Button>
            </div>
        </div>
    );
}

function WorkbenchHeader({ currentLayout, onLayoutChange }: { currentLayout: WorkbenchLayout; onLayoutChange: (layout: WorkbenchLayout) => void }) {
    return (
        <div className="flex items-center justify-between gap-3">
            <h1 className="text-lg font-semibold text-[var(--workspace-ink)] ">视频创作台</h1>
            <div className="flex shrink-0 rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] p-1  ">
                <Button size="small" type={currentLayout === "side" ? "primary" : "text"} icon={<PanelLeft className="size-3.5" />} onClick={() => onLayoutChange("side")}>
                    侧边
                </Button>
                <Button size="small" type={currentLayout === "bottom" ? "primary" : "text"} icon={<PanelBottom className="size-3.5" />} onClick={() => onLayoutChange("bottom")}>
                    底部
                </Button>
            </div>
        </div>
    );
}

function WorkbenchSection({ title, count, children }: { title: string; count?: number; children: ReactNode }) {
    return (
        <section className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] ">
            <div className="flex items-center gap-2 px-3 py-2">
                <span className="text-sm font-medium">{title}</span>
                {typeof count === "number" ? <Tag className="m-0 text-xs">{count}</Tag> : null}
            </div>
            <div className="space-y-2 border-t border-[var(--workspace-border)] p-3 ">{children}</div>
        </section>
    );
}

function FrameReferenceStrip({
    firstFrame,
    lastFrame,
    compact = false,
    onPasteFrame,
    onUploadFrame,
    onOpenAssetPicker,
    onRemoveFrame,
}: {
    firstFrame: ReferenceImage | null;
    lastFrame: ReferenceImage | null;
    compact?: boolean;
    onPasteFrame?: (slot: "first" | "last") => void;
    onUploadFrame: (slot: "first" | "last") => void;
    onOpenAssetPicker?: (target?: AssetPickerTarget) => void;
    onRemoveFrame: (slot: "first" | "last") => void;
}) {
    if (!compact) {
        return (
            <div className="space-y-2">
                <FrameReferenceRow label="首帧" slot="first" reference={firstFrame} onPasteFrame={onPasteFrame} onUploadFrame={onUploadFrame} onOpenAssetPicker={onOpenAssetPicker} onRemoveFrame={onRemoveFrame} />
                <FrameReferenceRow label="尾帧" slot="last" reference={lastFrame} onPasteFrame={onPasteFrame} onUploadFrame={onUploadFrame} onOpenAssetPicker={onOpenAssetPicker} onRemoveFrame={onRemoveFrame} />
            </div>
        );
    }
    return (
        <div className={`grid grid-cols-2 gap-2 rounded-lg border border-dashed border-[var(--workspace-border)] p-2  ${compact ? "min-h-14" : "min-h-24"}`}>
            <FrameReferenceSlot label="首帧" reference={firstFrame} compact={compact} onUpload={() => onUploadFrame("first")} onRemove={() => onRemoveFrame("first")} />
            <FrameReferenceSlot label="尾帧" reference={lastFrame} compact={compact} onUpload={() => onUploadFrame("last")} onRemove={() => onRemoveFrame("last")} />
        </div>
    );
}

function FrameReferenceRow({
    label,
    slot,
    reference,
    onPasteFrame,
    onUploadFrame,
    onOpenAssetPicker,
    onRemoveFrame,
}: {
    label: string;
    slot: "first" | "last";
    reference: ReferenceImage | null;
    onPasteFrame?: (slot: "first" | "last") => void;
    onUploadFrame: (slot: "first" | "last") => void;
    onOpenAssetPicker?: (target?: AssetPickerTarget) => void;
    onRemoveFrame: (slot: "first" | "last") => void;
}) {
    return (
        <div className="space-y-2 rounded-lg border border-dashed border-[var(--workspace-border)] p-2 ">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-medium text-[var(--workspace-muted)] ">{label}</span>
                <div className="flex flex-wrap gap-1">
                    <Button size="small" icon={<ClipboardPaste className="size-3.5" />} onClick={() => onPasteFrame?.(slot)}>
                        读取剪贴板
                    </Button>
                    <Button size="small" icon={<Upload className="size-3.5" />} onClick={() => onUploadFrame(slot)}>
                        上传
                    </Button>
                    <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onOpenAssetPicker?.(slot === "first" ? "firstFrame" : "lastFrame")}>
                        从素材库选择
                    </Button>
                </div>
            </div>
            <FrameReferenceSlot label={label} reference={reference} compact={false} onUpload={() => onUploadFrame(slot)} onRemove={() => onRemoveFrame(slot)} />
        </div>
    );
}

function FrameReferenceSlot({ label, reference, compact, onUpload, onRemove }: { label: string; reference: ReferenceImage | null; compact: boolean; onUpload: () => void; onRemove: () => void }) {
    return (
        <div className={`group relative flex min-w-0 items-center justify-center overflow-hidden rounded-md border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] text-xs text-[var(--workspace-muted)]   ${compact ? "h-12" : "h-20"}`}>
            {reference ? (
                <>
                    <ControlledImage thumbnail={160} src={reference.url || reference.dataUrl} alt={reference.name} className="size-full object-cover" />
                    <span className="absolute left-1 top-1 rounded bg-[var(--workspace-surface)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--workspace-ink)]">{label}</span>
                    <span className="absolute inset-x-1 bottom-1 truncate rounded bg-[var(--workspace-surface)] px-1 py-0.5 text-[10px] text-[var(--workspace-ink)]">{reference.name}</span>
                    <button type="button" className="absolute right-1 top-1 flex size-6 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] bg-[var(--workspace-surface)] text-[var(--workspace-ink)]" onClick={onRemove} aria-label={`移除${label}`}>
                        <Trash2 className="size-3.5" />
                    </button>
                </>
            ) : (
                <button type="button" className="flex size-full items-center justify-center gap-1" onClick={onUpload}>
                    <Upload className="size-3.5" />
                    上传{label}
                </button>
            )}
        </div>
    );
}

function ReferenceImageStrip({ references, compact = false, onRemoveReference, onMoveReference }: { references: ReferenceImage[]; compact?: boolean; onRemoveReference: (id: string) => void; onMoveReference: (index: number, offset: number) => void }) {
    return (
        <div
            className={`hover-scrollbar hover-scrollbar-hint flex w-full min-w-0 max-w-full gap-2 overflow-x-scroll overflow-y-hidden rounded-lg border border-dashed border-[var(--workspace-border)] p-2 overscroll-x-contain  ${compact ? "min-h-14" : "min-h-24 pb-3"}`}
        >
            {references.map((item, index) => (
                <div key={item.id} className={`${compact ? "size-12" : "size-20"} group relative shrink-0 overflow-hidden rounded-md border border-[var(--workspace-border)] `}>
                    <ControlledImage thumbnail={160} src={item.url || item.dataUrl} alt={item.name} className="size-full object-cover" />
                    <span className="absolute left-1 top-1 rounded bg-[var(--workspace-surface)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--workspace-ink)]">{seedanceReferenceLabel("image", index)}</span>
                    <ReferenceOrderButtons index={index} total={references.length} onMove={(offset) => onMoveReference(index, offset)} />
                    <button type="button" className="absolute right-1 top-1 flex size-6 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] bg-[var(--workspace-surface)] text-[var(--workspace-ink)]" onClick={() => onRemoveReference(item.id)} aria-label="移除参考图">
                        <Trash2 className="size-3.5" />
                    </button>
                </div>
            ))}
            {!references.length ? <div className="flex min-w-full items-center justify-center text-sm text-[var(--workspace-muted)]">暂无参考图，最多 9 张</div> : null}
        </div>
    );
}

function ReferenceVideoStrip({
    references,
    compact = false,
    maxCount = SEEDANCE_REFERENCE_LIMITS.videos,
    onRemoveReference,
    onMoveReference,
}: {
    references: ReferenceVideo[];
    compact?: boolean;
    maxCount?: number;
    onRemoveReference: (id: string) => void;
    onMoveReference: (index: number, offset: number) => void;
}) {
    return (
        <div
            className={`hover-scrollbar hover-scrollbar-hint flex w-full min-w-0 max-w-full gap-2 overflow-x-scroll overflow-y-hidden rounded-lg border border-dashed border-[var(--workspace-border)] p-2 overscroll-x-contain  ${compact ? "min-h-14" : "min-h-24 pb-3"}`}
        >
            {references.map((item, index) => (
                <div key={item.id} className={`${compact ? "h-12 w-20" : "h-20 w-32"} group relative shrink-0 overflow-hidden rounded-md border border-[var(--workspace-border)] bg-[var(--workspace-surface)] `}>
                    <ControlledVideo src={item.url} className="size-full object-cover" muted preload="metadata" />
                    <span className="absolute left-1 top-1 rounded bg-[var(--workspace-surface)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--workspace-ink)]">{seedanceReferenceLabel("video", index)}</span>
                    <ReferenceOrderButtons index={index} total={references.length} onMove={(offset) => onMoveReference(index, offset)} />
                    <button type="button" className="absolute right-1 top-1 flex size-6 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] bg-[var(--workspace-surface)] text-[var(--workspace-ink)]" onClick={() => onRemoveReference(item.id)} aria-label="移除参考视频">
                        <Trash2 className="size-3.5" />
                    </button>
                </div>
            ))}
            {!references.length ? <div className="flex min-w-full items-center justify-center text-sm text-[var(--workspace-muted)]">暂无参考视频，最多 {maxCount} 个</div> : null}
        </div>
    );
}

function ReferenceAudioStrip({ references, compact = false, onRemoveReference, onMoveReference }: { references: ReferenceAudio[]; compact?: boolean; onRemoveReference: (id: string) => void; onMoveReference: (index: number, offset: number) => void }) {
    return (
        <div
            className={`hover-scrollbar hover-scrollbar-hint flex w-full min-w-0 max-w-full gap-2 overflow-x-scroll overflow-y-hidden rounded-lg border border-dashed border-[var(--workspace-border)] p-2 overscroll-x-contain  ${compact ? "min-h-14" : "min-h-24 pb-3"}`}
        >
            {references.map((item, index) => (
                <div key={item.id} className={`${compact ? "h-12 w-40" : "h-20 w-48"} group relative flex shrink-0 flex-col justify-center gap-2 rounded-md border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] px-2  `}>
                    <div className="flex min-w-0 items-center gap-2 text-xs text-[var(--workspace-muted)] ">
                        <Music2 className="size-4 shrink-0" />
                        <span className="shrink-0 rounded bg-[var(--workspace-surface-muted)] px-1 text-[10px] text-[var(--workspace-ink)]  ">{seedanceReferenceLabel("audio", index)}</span>
                        <span className="truncate">{item.name}</span>
                    </div>
                    {!compact ? <ControlledAudio src={item.url} controls className="h-8 w-full" preload="metadata" /> : null}
                    <ReferenceOrderButtons index={index} total={references.length} onMove={(offset) => onMoveReference(index, offset)} />
                    <button type="button" className="absolute right-1 top-1 flex size-6 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] bg-[var(--workspace-surface)] text-[var(--workspace-ink)]" onClick={() => onRemoveReference(item.id)} aria-label="移除参考音频">
                        <Trash2 className="size-3.5" />
                    </button>
                </div>
            ))}
            {!references.length ? <div className="flex min-w-full items-center justify-center text-center text-sm text-[var(--workspace-muted)]">暂无参考音频，最多 3 个，mp3/wav，单个 15MB 内</div> : null}
        </div>
    );
}

function ReferenceQuickActions({ imageCount, videoCount, audioCount, onPasteReferences, onUploadReferences }: { imageCount: number; videoCount: number; audioCount: number; onPasteReferences: () => void; onUploadReferences: () => void }) {
    return (
        <div className="flex h-11 items-center gap-1 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-2 ">
            {imageCount || videoCount || audioCount ? <span className="min-w-7 text-xs text-[var(--workspace-muted)]">{imageCount + videoCount + audioCount} 个</span> : null}
            <Button aria-label="读取剪切板" title="读取剪切板" size="small" type="text" icon={<ClipboardPaste className="size-3.5" />} onClick={onPasteReferences} />
            <Button aria-label="上传参考素材" title="上传参考素材" size="small" type="text" icon={<Upload className="size-3.5" />} onClick={onUploadReferences} />
        </div>
    );
}

function TaskCountControl({ value, onChange }: { value: number; onChange: (value: number) => void }) {
    return (
        <label className="flex h-11 items-center gap-2 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-3 text-xs text-[var(--workspace-muted)]  ">
            <span className="shrink-0">任务</span>
            <input
                className="h-7 w-16 rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-2 text-sm text-[var(--workspace-ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--workspace-ring)]  "
                type="number"
                min={1}
                max={6}
                value={value}
                onChange={(event) => onChange(normalizeVideoCount(event.target.value))}
            />
        </label>
    );
}

function CharacterOrientationSetting({ value, onChange }: { value: string; onChange: (value: string) => void }) {
    const current = normalizeCharacterOrientation(value);
    return (
        <WorkbenchSection title="角色朝向参考">
            <div className="grid grid-cols-2 gap-2.5">
                {characterOrientationOptions.map((item) => (
                    <button key={item.value} type="button" aria-pressed={current === item.value} className={optionPillClass(current === item.value)} onClick={() => onChange(item.value)}>
                        {item.label}
                    </button>
                ))}
            </div>
        </WorkbenchSection>
    );
}

function optionPillClass(active: boolean) {
    return [
        "h-9 rounded-lg border px-2 text-sm font-medium transition-colors hover:bg-[var(--workspace-hover)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)]",
        active ? "bg-[var(--workspace-selected)] border-[var(--workspace-ring)] text-[var(--workspace-ink)]  " : "border-[var(--workspace-border)] text-[var(--workspace-ink)]  ",
    ].join(" ");
}

function QuickSelect({ label, value, options, onChange }: { label: string; value: string; options: { value: string; label: string }[]; onChange: (value: string) => void }) {
    return (
        <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
            {label}
            <select className="h-11 min-w-0 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-3 text-sm text-[var(--workspace-ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--workspace-ring)]  " value={value} onChange={(event) => onChange(event.target.value)}>
                {options.map((item) => (
                    <option key={item.value} value={item.value}>
                        {item.label}
                    </option>
                ))}
            </select>
        </label>
    );
}

function QuickNumber({ label, value, min, max, onChange, clampOnChange = true }: { label: string; value: string; min: number; max: number; onChange: (value: string) => void; clampOnChange?: boolean }) {
    return (
        <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
            {label}
            <input
                className="h-11 min-w-0 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-3 text-sm text-[var(--workspace-ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--workspace-ring)]  "
                type="number"
                min={min}
                max={max}
                value={value}
                onChange={(event) => onChange(clampOnChange ? clampQuickNumberValue(event.target.value, min, max) : event.target.value)}
                onBlur={(event) => onChange(clampQuickNumberValue(event.target.value, min, max))}
                onKeyDown={(event) => {
                    if (event.key === "Enter") event.currentTarget.blur();
                }}
            />
        </label>
    );
}

function clampQuickNumberValue(value: string, min: number, max: number) {
    const number = Math.floor(Number(value) || min);
    return String(Math.max(min, Math.min(max, number)));
}

function KlingV26BottomSettings({ config, updateConfig, generateAudio, isKlingV3 }: { config: AiConfig; updateConfig: UpdateAiConfig; generateAudio: boolean; isKlingV3: boolean }) {
    const mode = isKlingV3 && config.videoMode === "4k" ? "4k" : config.videoMode === "pro" ? "pro" : "std";
    const modeOptions = isKlingV3
        ? [
              { value: "std", label: "720P" },
              { value: "pro", label: "1080P" },
              { value: "4k", label: "4K" },
          ]
        : [
              { value: "std", label: "标准(720P 无声)" },
              { value: "pro", label: "专业(1080P 音频)" },
          ];
    return (
        <>
            <QuickSelect label="模式选择" value={mode} options={modeOptions} onChange={(value) => updateConfig("videoMode", value)} />
            <QuickSelect
                label="尺寸"
                value={klingBottomSizeValue(config.size)}
                options={[
                    { value: "16:9", label: "16:9" },
                    { value: "9:16", label: "9:16" },
                    { value: "1:1", label: "1:1" },
                ]}
                onChange={(value) => updateConfig("size", value === "1:1" ? "1024x1024" : value)}
            />
            <QuickNumber
                label="秒数"
                value={isKlingV3 ? String(config.videoSeconds ?? "") : normalizeKlingV26Seconds(config.videoSeconds)}
                min={isKlingV3 ? 3 : 5}
                max={isKlingV3 ? 15 : 10}
                onChange={(value) => updateConfig("videoSeconds", isKlingV3 ? value : normalizeKlingV26Seconds(value))}
                clampOnChange={!isKlingV3}
            />
            <QuickSwitch label="生成音频" checked={generateAudio} onChange={(checked) => updateConfig("videoGenerateAudio", String(checked))} />
        </>
    );
}

function QuickSwitch({ label, checked, onChange }: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
    return (
        <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
            {label}
            <span className="flex h-11 items-center justify-center rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-3 ">
                <Switch size="small" checked={checked} onChange={onChange} />
            </span>
        </label>
    );
}

function GenerationSettings({ config, model, updateConfig }: { config: AiConfig; model: string; updateConfig: UpdateAiConfig }) {
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const theme = workspaceSettingsTheme;

    return (
        <div className="space-y-3">
            <WorkbenchSection title="模型">
                <ModelPicker
                    config={config}
                    value={model}
                    channelId={config.videoChannelId}
                    onChange={(value, channelId) => {
                        updateConfig("videoModel", value);
                        if (channelId) updateConfig("videoChannelId", channelId);
                    }}
                    capability="video"
                    fullWidth
                    onMissingConfig={() => openUserSettings("models", false)}
                />
            </WorkbenchSection>
            <VideoSettingsPanel config={config} modelName={model} onConfigChange={(key, value) => updateConfig(key, value)} theme={theme} showTitle={false} className="space-y-3" />
        </div>
    );
}

function ResultsPanel({
    className = "",
    results,
    logs,
    pendingCount,
    now,
    selectedLogIds,
    activeLogId,
    onSelectedLogIdsChange,
    onCreateSession,
    onDeleteSelected,
    onDeleteLog,
    onPreviewLog,
    onRetryLog,
    onPreviewResult,
    onRetryResult,
    onCopyPrompt,
    onDownload,
    onSyncResult,
    onSyncLog,
    onSaveAsset,
    syncingVideoIds,
}: {
    className?: string;
    results: GenerationResult[];
    logs: GenerationLog[];
    pendingCount: number;
    now: number;
    selectedLogIds: string[];
    activeLogId?: string;
    onSelectedLogIdsChange: (ids: string[]) => void;
    onCreateSession: () => void;
    onDeleteSelected: () => void;
    onDeleteLog: (log: GenerationLog) => void;
    onPreviewLog: (log: GenerationLog) => void;
    onRetryLog: (log: GenerationLog) => void;
    onPreviewResult: (result: GenerationResult) => void;
    onRetryResult: (result: GenerationResult) => void;
    onCopyPrompt: (text: string) => void | Promise<void>;
    onDownload: (video: GeneratedVideo) => void;
    onSyncResult: (resultId: string, video: GeneratedVideo, index: number) => void;
    onSyncLog: (log: GenerationLog, video: GeneratedVideo, index: number) => void;
    onSaveAsset: (video: GeneratedVideo) => void;
    syncingVideoIds: string[];
}) {
    const visibleResults = results.filter((result) => result.status !== "failed" || pendingCount > 0);
    const liveResultKeys = new Set(visibleResults.flatMap(videoResultIdentityKeys));
    const liveLogIds = new Set(visibleResults.flatMap((result) => [result.taskLogId, result.id]).filter((id): id is string => Boolean(id)));
    const visibleLogs = logs.filter((log) => !liveLogIds.has(log.id) && !videoLogIdentityKeys(log).some((key) => liveResultKeys.has(key)));
    const totalCount = visibleResults.length + visibleLogs.length;
    const allSelected = Boolean(visibleLogs.length) && visibleLogs.every((log) => selectedLogIds.includes(log.id));
    const toggleVisibleLogs = () => onSelectedLogIdsChange(allSelected ? selectedLogIds.filter((id) => !visibleLogs.some((log) => log.id === id)) : Array.from(new Set([...selectedLogIds, ...visibleLogs.map((log) => log.id)])));

    return (
        <section className={`thin-scrollbar rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] p-4 shadow-sm  lg:min-h-0 lg:overflow-y-auto lg:p-5 ${className}`}>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                <div className="flex min-w-0 items-center gap-2">
                    <HistoryIcon />
                    <h2 className="truncate text-base font-semibold">全部成果</h2>
                    <Tag className="m-0">{totalCount}</Tag>
                    {pendingCount ? <Tag className="m-0 px-2 py-1">{pendingCount} 个生成中</Tag> : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    <Button size="small" icon={<Plus className="size-3.5" />} onClick={onCreateSession}>
                        新建
                    </Button>
                    <Button size="small" icon={<CheckSquare className="size-3.5" />} disabled={!visibleLogs.length} onClick={toggleVisibleLogs}>
                        {allSelected ? "取消" : "全选"}
                    </Button>
                    <Button size="small" danger icon={<Trash2 className="size-3.5" />} disabled={!selectedLogIds.length} onClick={onDeleteSelected}>
                        删除
                    </Button>
                </div>
            </div>
            {totalCount ? (
                <div className="grid gap-3 md:grid-cols-2 2xl:grid-cols-3">
                    {visibleResults.map((result, index) =>
                        result.status === "success" && result.video ? (
                            <ResultVideoCard
                                key={result.id}
                                result={result}
                                video={result.video}
                                index={index}
                                syncing={syncingVideoIds.includes(result.video.id)}
                                onCopyPrompt={onCopyPrompt}
                                onDownload={onDownload}
                                onSync={(video) => onSyncResult(result.id, video, index)}
                                onSaveAsset={onSaveAsset}
                            />
                        ) : result.status === "failed" ? (
                            <FailedVideoCard key={result.id} result={result} error={result.error || "生成失败"} onCopyPrompt={onCopyPrompt} onPreview={() => onPreviewResult(result)} onRetry={() => onRetryResult(result)} />
                        ) : (
                            <PendingVideoCard key={result.id} result={result} now={now} onCopyPrompt={onCopyPrompt} />
                        ),
                    )}
                    {visibleLogs.map((log, index) => (
                        <HistoryLogCard
                            key={log.id}
                            log={log}
                            index={index}
                            selected={selectedLogIds.includes(log.id)}
                            active={activeLogId === log.id}
                            syncing={Boolean(log.video && syncingVideoIds.includes(log.video.id))}
                            onSelectedChange={(checked) => onSelectedLogIdsChange(checked ? [...selectedLogIds, log.id] : selectedLogIds.filter((id) => id !== log.id))}
                            onDelete={() => onDeleteLog(log)}
                            onPreview={() => onPreviewLog(log)}
                            onRetry={() => onRetryLog(log)}
                            onCopyPrompt={onCopyPrompt}
                            onDownload={onDownload}
                            onSync={(video) => onSyncLog(log, video, index)}
                            onSaveAsset={onSaveAsset}
                        />
                    ))}
                </div>
            ) : (
                <div className="flex min-h-[320px] flex-col items-center justify-center rounded-lg border border-dashed border-[var(--workspace-border)] text-center  lg:min-h-[560px]">
                    <VideoIcon className="mb-4 size-11 text-[var(--workspace-muted)]" />
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="还没有生成视频" />
                </div>
            )}
        </section>
    );
}

function HistoryIcon() {
    return <History className="size-4 shrink-0 text-[var(--workspace-muted)]" />;
}
function WorkbenchVideo({ video, className }: { video: GeneratedVideo; className: string }) {
    return <ControlledVideo storageKey={video.storageKey} src={stableStorageMediaUrl(video.storageKey, video.url)} controls preload="metadata" className={className} />;
}

function ResultVideoCard({
    result,
    video,
    index,
    syncing,
    onCopyPrompt,
    onDownload,
    onSync,
    onSaveAsset,
}: {
    result: GenerationResult;
    video: GeneratedVideo;
    index: number;
    syncing: boolean;
    onCopyPrompt: (text: string) => void | Promise<void>;
    onDownload: (video: GeneratedVideo) => void;
    onSync: (video: GeneratedVideo) => void;
    onSaveAsset: (video: GeneratedVideo) => void;
}) {
    return (
        <div className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] ">
            <div className="relative aspect-video bg-[var(--workspace-surface)]">
                <div className="absolute right-1.5 top-1.5 z-10 flex gap-1">
                    <VideoSourceTag video={video} />
                    <Tag className="m-0 text-[10px]" color="blue">
                        成功
                    </Tag>
                </div>
                <ReferenceThumbnailOverlay references={result.references} className="left-1.5 top-1.5" />
                <WorkbenchVideo video={video} className="size-full object-contain" />
            </div>
            <TaskInfo item={result} onCopyPrompt={onCopyPrompt} />
            <VideoMetaBar video={video} index={index} syncing={syncing} onDownload={onDownload} onSync={onSync} onSaveAsset={onSaveAsset} />
        </div>
    );
}

function PendingVideoCard({ result, now, onCopyPrompt }: { result: GenerationResult; now: number; onCopyPrompt: (text: string) => void | Promise<void> }) {
    const progress = typeof result.progress === "number" ? Math.max(0, Math.min(100, Math.floor(result.progress))) : null;
    const durationMs = Math.max(0, now - result.createdAt);
    return (
        <div className="overflow-hidden rounded-lg border border-dashed border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)]  ">
            <div className="relative aspect-video">
                <div className="absolute inset-0 opacity-60" style={{ backgroundImage: "radial-gradient(circle, var(--workspace-border) 1.4px, transparent 1.6px)", backgroundSize: "16px 16px" }} />
                <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 text-sm text-[var(--workspace-muted)] ">
                    <LoaderCircle className="size-6 animate-spin" />
                    {progress !== null ? <span className="font-semibold text-[var(--ant-color-info)]">正在创作 {progress}%</span> : <span>生成中</span>}
                    <span className="rounded-full bg-[var(--workspace-surface)] px-2 py-1 text-xs text-[var(--workspace-muted)] shadow-sm  ">{formatDuration(durationMs)}</span>
                    {result.taskNotice ? <span role="status" className="max-w-full px-4 text-center text-xs">{result.taskNotice}</span> : null}
                </div>
                {progress !== null ? (
                    <div className="absolute inset-x-4 bottom-4 z-10 flex flex-col gap-1">
                        <div className="flex items-center justify-between text-[10px] font-medium text-[var(--workspace-muted)] ">
                            <span>当前创作进度</span>
                            <span>{progress}%</span>
                        </div>
                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--workspace-surface-muted)] ">
                            <div className="h-full rounded-full bg-[var(--ant-color-info)] transition-[width] duration-300 motion-reduce:transition-none" style={{ width: `${progress}%` }} />
                        </div>
                    </div>
                ) : null}
            </div>
            <TaskInfo item={{ ...result, durationMs }} onCopyPrompt={onCopyPrompt} />
        </div>
    );
}

function FailedVideoCard({ result, error, onCopyPrompt, onPreview, onRetry }: { result: GenerationResult; error: string; onCopyPrompt: (text: string) => void | Promise<void>; onPreview: () => void; onRetry: () => void }) {
    const [detailOpen, setDetailOpen] = useState(false);
    const detail = result.errorDetail || error;
    return (
        <div className="overflow-hidden rounded-lg border border-[var(--ant-color-error-border)] bg-[var(--ant-color-error-bg)]  ">
            <div className="relative flex aspect-video flex-col items-center justify-center gap-3 p-5 text-center">
                <ReferenceThumbnailOverlay references={result.references} className="left-1.5 top-1.5" />
                <AlertCircle className="size-7 text-[var(--ant-color-error)]" />
                <div className="text-sm font-medium text-[var(--ant-color-error)] ">生成失败</div>
                <Typography.Paragraph ellipsis={{ rows: 4 }} className="!mb-0 !text-xs !text-[var(--ant-color-error)] ">
                    {getErrorMessage(error, "生成失败")}
                </Typography.Paragraph>
            </div>
            <TaskInfo item={result} error={error} onCopyPrompt={onCopyPrompt} />
            <div className="flex justify-between gap-2 border-t border-[var(--ant-color-error-border)] p-3 ">
                <Button size="small" onClick={onPreview}>
                    载入
                </Button>
                <div className="flex gap-2">
                    <Button size="small" onClick={() => setDetailOpen(true)}>
                        详情
                    </Button>
                    <Button size="small" danger onClick={onRetry}>
                        重试
                    </Button>
                </div>
            </div>
            <Modal title="失败详情" open={detailOpen} width={760} onCancel={() => setDetailOpen(false)} footer={null}>
                <pre className="max-h-[60vh] overflow-auto whitespace-pre-wrap rounded-md bg-[var(--workspace-surface-muted)] p-3 text-xs text-[var(--workspace-ink)]">{detail}</pre>
            </Modal>
        </div>
    );
}

function HistoryLogCard({
    log,
    index,
    selected,
    active,
    syncing,
    onSelectedChange,
    onDelete,
    onPreview,
    onRetry,
    onCopyPrompt,
    onDownload,
    onSync,
    onSaveAsset,
}: {
    log: GenerationLog;
    index: number;
    selected: boolean;
    active: boolean;
    syncing: boolean;
    onSelectedChange: (checked: boolean) => void;
    onDelete: () => void;
    onPreview: () => void;
    onRetry: () => void;
    onCopyPrompt: (text: string) => void | Promise<void>;
    onDownload: (video: GeneratedVideo) => void;
    onSync: (video: GeneratedVideo) => void;
    onSaveAsset: (video: GeneratedVideo) => void;
}) {
    const [expanded, setExpanded] = useState(false);
    const [detailOpen, setDetailOpen] = useState(false);
    return (
        <div className={`overflow-hidden rounded-lg border bg-[var(--workspace-surface)]  ${active ? "border-[var(--workspace-ring)] " : "border-[var(--workspace-border)] "}`}>
            <div className="relative aspect-video bg-[var(--workspace-surface-muted)] ">
                <div className="absolute left-1.5 top-1.5 z-10 flex items-center gap-1 rounded-md bg-[var(--workspace-surface)] px-1.5 py-1 shadow-sm ">
                    <Checkbox aria-label="选择生成记录" checked={selected} onChange={(event) => onSelectedChange(event.target.checked)} />
                    <Button aria-label="删除" size="small" type="text" danger title="删除" className="!h-6 !w-6 !p-0" icon={<Trash2 className="size-3.5" />} onClick={onDelete} />
                </div>
                <div className="absolute right-1.5 top-1.5 z-10 flex gap-1">
                    {log.video ? <VideoSourceTag video={log.video} /> : null}
                    <Tag className="m-0 text-[10px]" color={log.status === "成功" ? "blue" : log.status === "生成中" ? "processing" : "red"}>
                        {log.status}
                    </Tag>
                </div>
                {log.video ? (
                    <WorkbenchVideo video={log.video} className="size-full bg-[var(--workspace-surface)] object-contain" />
                ) : (
                    <div className="flex size-full flex-col items-center justify-center gap-2 p-5 text-center text-sm text-[var(--ant-color-error)]">
                        <AlertCircle className="size-7" />
                        <span>{log.error ? getErrorMessage(log.error, "生成失败") : "没有可显示的视频"}</span>
                    </div>
                )}
                <ReferenceThumbnailOverlay references={log.references} className="bottom-1.5 right-1.5" />
            </div>
            <div className="space-y-2 border-t border-[var(--workspace-border)] p-2.5 text-xs ">
                <div className={`${expanded ? "" : "line-clamp-2"} whitespace-pre-wrap text-[var(--workspace-ink)] `}>{log.prompt}</div>
                <div className="flex items-center justify-end gap-1">
                    <Button size="small" type="text" icon={<Copy className="size-3.5" />} onClick={() => void onCopyPrompt(log.prompt)}>
                        复制
                    </Button>
                    <Button size="small" type="text" icon={expanded ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />} onClick={() => setExpanded((value) => !value)}>
                        {expanded ? "收起" : "展开"}
                    </Button>
                </div>
                <div className="flex flex-wrap gap-1">
                    <Tag className="m-0 text-[10px]">{formatLogTime(log.createdAt)}</Tag>
                    <Tag className="m-0 text-[10px]">{log.model}</Tag>
                    <Tag className="m-0 text-[10px]">{log.size}</Tag>
                    <Tag className="m-0 text-[10px]">{log.resolution}p</Tag>
                    <Tag className="m-0 text-[10px]">{log.seconds}s</Tag>
                    <Tag className="m-0 text-[10px]">数量 {log.taskCount || 1}</Tag>
                    <Tag className="m-0 text-[10px]">{formatDuration(log.durationMs)}</Tag>
                </div>
                {log.error ? (
                    <div className="flex items-start justify-between gap-2 rounded-md bg-[var(--ant-color-error-bg)] px-2 py-1 text-[var(--ant-color-error)]  ">
                        <span className="line-clamp-2 min-w-0">{getErrorMessage(log.error, "生成失败")}</span>
                        <Button size="small" type="text" className="!h-auto !p-0 text-xs" onClick={() => setDetailOpen(true)}>
                            详情
                        </Button>
                    </div>
                ) : null}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-2 border-t border-[var(--workspace-border)] px-2.5 py-2 ">
                <div className="flex flex-wrap gap-1">
                    <Button size="small" onClick={onPreview}>
                        载入
                    </Button>
                    <Button size="small" icon={<RotateCcw className="size-3.5" />} onClick={onRetry}>
                        重试
                    </Button>
                </div>
                {log.video ? (
                    <div className="flex shrink-0 gap-1">
                        <Button aria-label="同步到云端存储" size="small" title="同步到云端存储" icon={<CloudUpload className="size-3.5" />} loading={syncing} disabled={isCloudVideo(log.video)} onClick={() => onSync(log.video!)} />
                        <Button aria-label="保存到素材库" size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onSaveAsset(log.video!)} />
                        <Button aria-label="下载媒体" size="small" icon={<Download className="size-3.5" />} onClick={() => onDownload(log.video!)} />
                    </div>
                ) : null}
            </div>
            <Modal title="失败详情" open={detailOpen} width={760} onCancel={() => setDetailOpen(false)} footer={null}>
                <pre className="max-h-[60vh] overflow-auto whitespace-pre-wrap rounded-md bg-[var(--workspace-surface-muted)] p-3 text-xs text-[var(--workspace-ink)]">{log.errorDetail || log.error || "没有详情"}</pre>
            </Modal>
        </div>
    );
}

function VideoMetaBar({
    video,
    syncing,
    onDownload,
    onSync,
    onSaveAsset,
}: {
    video: GeneratedVideo;
    index: number;
    syncing: boolean;
    onDownload: (video: GeneratedVideo) => void;
    onSync: (video: GeneratedVideo) => void;
    onSaveAsset: (video: GeneratedVideo) => void;
}) {
    return (
        <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-2 border-t border-[var(--workspace-border)] px-2.5 py-2 ">
            <div className="flex min-w-0 flex-wrap gap-x-1.5 gap-y-1 text-[10px] text-[var(--workspace-muted)] ">
                <span>
                    {video.width}x{video.height}
                </span>
                {video.bytes ? <span>{formatBytes(video.bytes)}</span> : <span>远端地址</span>}
                <span>{formatDuration(video.durationMs)}</span>
            </div>
            <div className="flex shrink-0 gap-1">
                <Button aria-label="同步到云端存储" size="small" title="同步到云端存储" icon={<CloudUpload className="size-3.5" />} loading={syncing} disabled={isCloudVideo(video)} onClick={() => onSync(video)} />
                <Button aria-label="保存到素材库" size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onSaveAsset(video)} />
                <Button aria-label="下载媒体" size="small" icon={<Download className="size-3.5" />} onClick={() => onDownload(video)} />
            </div>
        </div>
    );
}

function VideoSourceTag({ video }: { video: GeneratedVideo }) {
    return (
        <Tag className="m-0 text-[10px]" color={video.storageKey ? "default" : "gold"}>
            {video.storageKey ? "本地缓存" : "AI 临时URL"}
        </Tag>
    );
}

function TaskInfo({ item, error, onCopyPrompt }: { item: GenerationResult; error?: string; onCopyPrompt: (text: string) => void | Promise<void> }) {
    const [expanded, setExpanded] = useState(false);
    return (
        <div className="space-y-2 border-t border-[var(--workspace-border)] px-3 py-2.5 text-xs text-[var(--workspace-muted)]  ">
            <div className="rounded-md bg-[var(--workspace-surface-muted)] p-2 ">
                <div className={`${expanded ? "" : "line-clamp-2"} whitespace-pre-wrap text-[var(--workspace-ink)] `}>{item.prompt}</div>
                <div className="mt-2 flex justify-end gap-1">
                    <Button size="small" type="text" icon={<Copy className="size-3.5" />} onClick={() => void onCopyPrompt(item.prompt)}>
                        复制
                    </Button>
                    <Button size="small" type="text" icon={expanded ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />} onClick={() => setExpanded((value) => !value)}>
                        {expanded ? "收起" : "展开"}
                    </Button>
                </div>
            </div>
            <div className="flex flex-wrap gap-1.5">
                <Tag className="m-0">{formatLogTime(item.createdAt)}</Tag>
                <Tag className="m-0">{item.model}</Tag>
                <Tag className="m-0">{item.config.size || "auto"}</Tag>
                <Tag className="m-0">{item.config.vquality || "720"}p</Tag>
                <Tag className="m-0">{item.config.videoSeconds || "6"}s</Tag>
                <Tag className="m-0">数量 {item.taskCount || 1}</Tag>
                {item.durationMs ? <Tag className="m-0">{formatDuration(item.durationMs)}</Tag> : null}
            </div>
            {error ? <div className="rounded-md bg-[var(--ant-color-error-bg)] px-2 py-1.5 text-[var(--ant-color-error)]  ">{getErrorMessage(error, "生成失败")}</div> : null}
        </div>
    );
}

function ReferenceThumbnailOverlay({ references, className = "" }: { references?: ReferenceImage[]; className?: string }) {
    const visibleReferences = (references || []).filter((item) => Boolean(item.dataUrl)).slice(0, 3);
    if (!visibleReferences.length) return null;
    return (
        <div className={`absolute z-10 flex items-center gap-1 rounded-md bg-[var(--workspace-surface)] p-1 shadow-sm  ${className}`}>
            {visibleReferences.map((item) => (
                <ControlledImage thumbnail={160} key={item.id} src={item.dataUrl} alt={item.name} className="size-7 rounded border border-[var(--workspace-border)] object-cover" />
            ))}
            {(references || []).length > visibleReferences.length ? <span className="px-1 text-[10px] text-[var(--workspace-ink)]">+{(references || []).length - visibleReferences.length}</span> : null}
        </div>
    );
}

function createResultFromSnapshot(
    id: string,
    snapshot: { text: string; config: AiConfig; references: ReferenceImage[]; firstFrame?: ReferenceImage | null; lastFrame?: ReferenceImage | null; videoReferences: ReferenceVideo[]; audioReferences: ReferenceAudio[]; taskCount?: number },
    model: string,
    status: GenerationResult["status"],
    extra: Partial<GenerationResult> = {},
): GenerationResult {
    return {
        id,
        status,
        createdAt: Date.now(),
        prompt: snapshot.text,
        model,
        config: buildDisplayConfig(snapshot.config, model),
        references: snapshot.references,
        firstFrame: snapshot.firstFrame || null,
        lastFrame: snapshot.lastFrame || null,
        videoReferences: snapshot.videoReferences,
        audioReferences: snapshot.audioReferences,
        taskCount: snapshot.taskCount,
        ...extra,
    };
}

function createResultFromLog(log: GenerationLog, status: GenerationResult["status"]): GenerationResult {
    return {
        id: log.video?.id || log.id,
        status,
        taskLogId: log.id,
        createdAt: log.createdAt,
        prompt: log.prompt,
        model: log.model,
        config: log.config,
        references: log.references || [],
        firstFrame: log.firstFrame || null,
        lastFrame: log.lastFrame || null,
        videoReferences: log.videoReferences || [],
        audioReferences: log.audioReferences || [],
        taskCount: log.taskCount,
        durationMs: log.durationMs,
        progress: log.task?.progress,
        task: log.task,
        video: log.video,
        error: log.error,
        errorDetail: log.errorDetail,
        lastPolledAt: log.lastPolledAt,
        taskNotice: log.taskNotice,
    };
}

function buildDisplayConfig(config: AiConfig, model: string): GenerationLogConfig {
    return {
        channelMode: config.channelMode,
        activeChannelId: config.activeChannelId,
        videoChannelId: config.videoChannelId,
        model: config.model,
        videoModel: config.videoModel || model,
        size: config.size,
        vquality: normalizeResolution(config.vquality),
        videoSeconds: config.videoSeconds,
        videoMode: config.videoMode,
        videoNegativePrompt: config.videoNegativePrompt,
        videoMultiShot: config.videoMultiShot,
        videoShotType: config.videoShotType,
        videoMultiPrompt: normalizeKlingMultiPrompts(config.videoMultiPrompt),
        videoElementList: normalizeKlingElementList(config.videoElementList),
        videoGenerateAudio: config.videoGenerateAudio,
        videoWatermark: config.videoWatermark,
        videoCharacterOrientation: normalizeCharacterOrientation(config.videoCharacterOrientation),
    };
}

async function copyPrompt(text: string, success: (content: string) => void) {
    await navigator.clipboard.writeText(text);
    success("提示词已复制");
}

function formatLogTime(value: number) {
    return new Date(value).toLocaleString("zh-CN", { hour12: false });
}






function dedupeVideoLogs(logs: GenerationLog[]) {
    const merged: GenerationLog[] = [];
    for (const log of logs) {
        const index = merged.findIndex((item) => videoLogsShareIdentity(item, log));
        if (index < 0) {
            merged.push(log);
        } else {
            merged[index] = mergeDuplicateVideoLog(merged[index], log);
        }
    }
    return sortVideoLogs(merged);
}

function videoLogsShareIdentity(a: GenerationLog, b: GenerationLog) {
    if (a.id && b.id && a.id === b.id) return true;
    const aKeys = videoLogIdentityKeys(a);
    if (!aKeys.length) return false;
    const bKeys = new Set(videoLogIdentityKeys(b));
    return aKeys.some((key) => bKeys.has(key));
}

function mergeDuplicateVideoLog(existing: GenerationLog, incoming: GenerationLog) {
    const preferred = shouldPreferVideoLog(incoming, existing) ? incoming : existing;
    const fallback = preferred === incoming ? existing : incoming;
    return {
        ...fallback,
        ...preferred,
        prompt: preferred.prompt || fallback.prompt,
        title: preferred.title || fallback.title,
        references: preferred.references?.length ? preferred.references : fallback.references,
        firstFrame: preferred.firstFrame || fallback.firstFrame,
        lastFrame: preferred.lastFrame || fallback.lastFrame,
        videoReferences: preferred.videoReferences?.length ? preferred.videoReferences : fallback.videoReferences,
        audioReferences: preferred.audioReferences?.length ? preferred.audioReferences : fallback.audioReferences,
        task: preferred.task && !isLocalClientVideoTask(preferred.task) ? preferred.task : fallback.task,
        video: preferred.video || fallback.video,
        error: preferred.error || fallback.error,
        errorDetail: preferred.errorDetail || fallback.errorDetail,
        durationMs: Math.max(preferred.durationMs || 0, fallback.durationMs || 0),
        lastPolledAt: Math.max(preferred.lastPolledAt || 0, fallback.lastPolledAt || 0) || undefined,
    };
}

function shouldPreferVideoLog(next: GenerationLog, current: GenerationLog) {
    const nextScore = videoLogScore(next);
    const currentScore = videoLogScore(current);
    if (nextScore !== currentScore) return nextScore > currentScore;
    return (next.createdAt || 0) >= (current.createdAt || 0);
}

function mergeBackendVideoTasks(localLogs: GenerationLog[], tasks: VideoResponse[], fallbackConfig: AiConfig) {
    const byKey = new Map<string, GenerationLog>();
    for (const log of localLogs) {
        for (const key of videoLogBackendMergeKeys(log)) byKey.set(key, log);
    }
    const merged = [...localLogs];
    for (const task of tasks) {
        const incoming = backendTaskToLog(task, fallbackConfig);
        const existing = videoTaskIdentityKeys(task)
            .map((key) => byKey.get(key))
            .find(Boolean);
        const nextLog = mergeBackendTaskIntoLog(existing, incoming, task);
        if (existing) {
            const index = merged.findIndex((item) => item.id === existing.id);
            if (index >= 0) merged[index] = nextLog;
        } else {
            merged.push(nextLog);
        }
        for (const key of videoLogIdentityKeys(nextLog)) byKey.set(key, nextLog);
    }
    return sortVideoLogs(merged);
}

function videoLogBackendMergeKeys(log: GenerationLog) {
    const keys = videoLogIdentityKeys(log);
    if (isLocalClientVideoLog(log)) {
        [log.task?.id, log.task?.task_id].forEach((id) => {
            if (isClientVideoTaskId(id)) keys.push(id);
        });
    }
    return Array.from(new Set(keys.filter((key): key is string => Boolean(key))));
}

function backendTaskToLog(task: VideoResponse, fallbackConfig: AiConfig): GenerationLog {
    const request = parseBackendVideoRequest(task.request_body);
    const model = task.model || request.model || fallbackConfig.videoModel || fallbackConfig.model || "";
    const taskChannelId = videoTaskChannelId(task);
    const config = buildVideoConfig(
        {
            ...fallbackConfig,
            model,
            videoModel: model,
            activeChannelId: taskChannelId || fallbackConfig.activeChannelId,
            videoChannelId: taskChannelId || fallbackConfig.videoChannelId,
            size: request.size || fallbackConfig.size,
            vquality: request.resolution || fallbackConfig.vquality,
            videoSeconds: request.seconds || fallbackConfig.videoSeconds,
            videoMode: request.mode || fallbackConfig.videoMode,
            videoNegativePrompt: request.negativePrompt || fallbackConfig.videoNegativePrompt,
            videoCharacterOrientation: request.characterOrientation || fallbackConfig.videoCharacterOrientation,
            videoMultiShot: request.multiShot || fallbackConfig.videoMultiShot,
            videoShotType: request.shotType || fallbackConfig.videoShotType,
            videoMultiPrompt: request.multiPrompt.length ? request.multiPrompt : fallbackConfig.videoMultiPrompt,
            videoElementList: request.elementList.length ? request.elementList : fallbackConfig.videoElementList,
        },
        model,
    );
    const createdAt = parseTaskTimestamp(task.createdAt ?? task.created_at) || Date.now();
    const status = isFailedVideoTask(task) ? "失败" : isCompletedVideoTask(task) ? "成功" : "生成中";
    const durationMs = Math.max(0, Date.now() - createdAt);
    const video = status === "成功" && (task.video_url || task.url) ? videoFromTaskResponse(task, durationMs) : undefined;
    return {
        id: `backend-${videoTaskIdentityKeys(task)[0] || nanoid()}`,
        createdAt,
        title: (request.prompt || model || "视频任务").slice(0, 12) || "视频任务",
        prompt: request.prompt || "",
        time: new Date(createdAt).toLocaleString("zh-CN", { hour12: false }),
        model,
        config,
        references: [],
        firstFrame: null,
        lastFrame: null,
        videoReferences: [],
        audioReferences: [],
        durationMs,
        size: task.size || request.size || config.size,
        resolution: request.resolution || config.vquality,
        seconds: task.seconds || request.seconds || config.videoSeconds,
        status,
        task,
        video,
        error: status === "失败" ? formatVideoTaskError(task) : undefined,
        errorDetail: status === "失败" ? errorDetail(new VideoRequestError(task.error?.message || "视频生成失败", task)) : undefined,
        lastPolledAt: Date.now(),
    };
}

function mergeBackendTaskIntoLog(existing: GenerationLog | undefined, incoming: GenerationLog, task: VideoResponse): GenerationLog {
    if (!existing) return incoming;
    const durationMs = Math.max(existing.durationMs || 0, incoming.durationMs || 0);
    const baseConfig = { ...existing.config, videoChannelId: incoming.config.videoChannelId || existing.config.videoChannelId, activeChannelId: incoming.config.activeChannelId || existing.config.activeChannelId };
    const base = { ...existing, task, config: baseConfig, durationMs, lastPolledAt: Date.now() };
    if (existing.status === "成功" || existing.video) {
        return { ...base, status: "成功", video: existing.video || incoming.video, error: undefined, errorDetail: undefined };
    }
    if (incoming.status === "失败") {
        return { ...base, status: "失败", error: incoming.error, errorDetail: incoming.errorDetail };
    }
    if (incoming.status === "成功" && incoming.video) {
        return { ...base, status: "成功", video: existing.video || incoming.video, error: undefined, errorDetail: undefined };
    }
    return { ...base, status: "生成中", error: undefined, errorDetail: undefined };
}

function parseBackendVideoRequest(value?: string) {
    const parsed = parseJsonRecord(value);
    const fields = parseRecord(parsed.fields);
    const pick = (...keys: string[]) => {
        for (const key of keys) {
            const source = fields && key in fields ? fields[key] : parsed[key];
            const value = fieldString(source);
            if (value) return value;
        }
        return "";
    };
    return {
        prompt: pick("prompt"),
        model: pick("model"),
        size: pick("size", "aspect_ratio"),
        resolution: normalizeResolution(pick("resolution_name", "vquality", "quality")),
        seconds: pick("seconds", "duration", "videoSeconds"),
        mode: pick("mode", "videoMode"),
        negativePrompt: pick("negative_prompt", "videoNegativePrompt"),
        characterOrientation: pick("character_orientation", "videoCharacterOrientation"),
        multiShot: pick("multi_shot", "multi_shots", "videoMultiShot"),
        shotType: pick("shot_type", "videoShotType"),
        multiPrompt: parseRequestMultiPrompt(fields?.multi_prompt ?? parsed.multi_prompt),
        elementList: parseRequestElementList(fields?.element_list ?? fields?.kling_elements ?? parsed.element_list ?? parsed.kling_elements),
    };
}

function parseJsonRecord(value?: string): Record<string, unknown> {
    if (!value) return {};
    try {
        const parsed = JSON.parse(value);
        return parseRecord(parsed) || {};
    } catch {
        return {};
    }
}

function parseRecord(value: unknown) {
    return value && typeof value === "object" && !Array.isArray(value) ? (value as Record<string, unknown>) : null;
}

function fieldString(value: unknown) {
    if (typeof value === "string") return value.trim();
    if (typeof value === "number" || typeof value === "boolean") return String(value);
    if (Array.isArray(value)) return fieldString(value[0]);
    return "";
}

function parseTaskTimestamp(value: unknown) {
    if (typeof value === "number") return value > 1e12 ? value : value * 1000;
    if (typeof value === "string" && value.trim()) {
        const numeric = Number(value);
        if (Number.isFinite(numeric)) return numeric > 1e12 ? numeric : numeric * 1000;
        const parsed = Date.parse(value);
        if (Number.isFinite(parsed)) return parsed;
    }
    return 0;
}

function isClientVideoTaskId(id?: string | null): id is string {
    return typeof id === "string" && id.startsWith("client_video_task_");
}

function normalizeVideoIdentityKey(key?: string | null) {
    const value = typeof key === "string" ? key.trim() : "";
    return value && !isClientVideoTaskId(value) ? value : "";
}

function videoTaskIdentityKeys(task?: VideoResponse | null) {
    const allowClientTaskId = hasBackendVideoTaskBinding(task);
    const normalizeTaskKey = (key?: string | null) => {
        const value = typeof key === "string" ? key.trim() : "";
        return value && (allowClientTaskId || !isClientVideoTaskId(value)) ? value : "";
    };
    return Array.from(new Set([normalizeTaskKey(task?.id), normalizeTaskKey(task?.task_id), normalizeTaskKey(task?.video_id)].filter((key): key is string => Boolean(key))));
}

function hasBackendVideoTaskBinding(task?: VideoResponse | null) {
    if (!task) return false;
    const record = task as Record<string, unknown>;
    const taskId = typeof task.task_id === "string" ? task.task_id.trim() : "";
    const videoId = typeof task.video_id === "string" ? task.video_id.trim() : "";
    return Boolean((taskId && !isClientVideoTaskId(taskId)) || (videoId && !isClientVideoTaskId(videoId)) || task.video_url || task.url || task.request_body || record.response_body || record.responseBody || record.last_response || record.lastResponse);
}

function isLocalClientVideoTask(task?: VideoResponse | null) {
    return Boolean(task && [task.id, task.task_id].some(isClientVideoTaskId) && !hasBackendVideoTaskBinding(task));
}

function isLocalClientVideoLog(log: GenerationLog) {
    return isLocalClientVideoTask(log.task);
}

function videoLogIdentityKeys(log: GenerationLog) {
    return Array.from(new Set([...videoTaskIdentityKeys(log.task), normalizeVideoIdentityKey(log.video?.id)].filter((key): key is string => Boolean(key))));
}

function videoResultIdentityKeys(result: GenerationResult) {
    return Array.from(new Set([...videoTaskIdentityKeys(result.task), normalizeVideoIdentityKey(result.video?.id)].filter((key): key is string => Boolean(key))));
}

function videoLogDeleteKeys(log: GenerationLog) {
    return Array.from(new Set([log.id, log.task?.id, log.task?.task_id, log.task?.video_id, log.video?.id].filter((key): key is string => Boolean(typeof key === "string" && key.trim())).map((key) => key.trim())));
}

function videoLogScore(log: GenerationLog) {
    return (log.status === "成功" ? 4 : 0) + (log.video ? 4 : 0) + (log.video?.storageKey ? 2 : 0) + (log.task && !isLocalClientVideoTask(log.task) ? 2 : 0) + (log.errorDetail ? 1 : 0);
}

function referenceUsedByGeneration(reference: ReferenceImage, logs: GenerationLog[], results: GenerationResult[]) {
    if (!reference.storageKey) return false;
    return (
        logs.some((log) => [log.firstFrame, log.lastFrame, ...log.references].some((item) => item?.storageKey === reference.storageKey)) ||
        results.some((result) => [result.firstFrame, result.lastFrame, ...result.references].some((item) => item?.storageKey === reference.storageKey))
    );
}

function mediaReferenceUsedByGeneration(storageKey: string, logs: GenerationLog[], results: GenerationResult[]) {
    return (
        logs.some((log) => [...log.videoReferences, ...log.audioReferences].some((item) => item.storageKey === storageKey)) || results.some((result) => [...result.videoReferences, ...result.audioReferences].some((item) => item.storageKey === storageKey))
    );
}

function generationLogStorageKeys(log: GenerationLog) {
    return {
        media: [log.video?.storageKey, ...log.videoReferences.map((item) => item.storageKey), ...log.audioReferences.map((item) => item.storageKey)].filter((key): key is string => Boolean(key)),
        images: [log.firstFrame?.storageKey, log.lastFrame?.storageKey, ...log.references.map((image) => image.storageKey)].filter((key): key is string => Boolean(key)),
    };
}

function disposableLogStorageKeys(deletedLogs: GenerationLog[], remainingLogs: GenerationLog[], currentReferences: ReferenceImage[], currentMediaReferences: Array<ReferenceVideo | ReferenceAudio>, results: GenerationResult[]) {
    const deleted = deletedLogs.reduce(
        (keys, log) => {
            const next = generationLogStorageKeys(log);
            next.media.forEach((key) => keys.media.add(key));
            next.images.forEach((key) => keys.images.add(key));
            return keys;
        },
        { media: new Set<string>(), images: new Set<string>() },
    );
    const retained = remainingLogs.reduce(
        (keys, log) => {
            const next = generationLogStorageKeys(log);
            next.media.forEach((key) => keys.media.add(key));
            next.images.forEach((key) => keys.images.add(key));
            return keys;
        },
        { media: new Set<string>(), images: new Set<string>() },
    );
    currentReferences.forEach((reference) => {
        if (reference.storageKey) retained.images.add(reference.storageKey);
    });
    currentMediaReferences.forEach((reference) => {
        if (reference.storageKey) retained.media.add(reference.storageKey);
    });
    results.forEach((result) => {
        if (result.video?.storageKey) retained.media.add(result.video.storageKey);
        [...result.videoReferences, ...result.audioReferences].forEach((reference) => {
            if (reference.storageKey) retained.media.add(reference.storageKey);
        });
        [result.firstFrame, result.lastFrame, ...result.references].forEach((reference) => {
            if (reference?.storageKey) retained.images.add(reference.storageKey);
        });
    });
    return { media: [...deleted.media].filter((key) => !retained.media.has(key)), images: [...deleted.images].filter((key) => !retained.images.has(key)) };
}

function updateResult(results: GenerationResult[], id: string, next: Partial<GenerationResult>) {
    return results.map((item) => (item.id === id ? { ...item, ...next } : item));
}

function updateResultByLogId(results: GenerationResult[], logId: string, next: Partial<GenerationResult>) {
    return results.map((item) => (item.taskLogId === logId || item.id === logId ? { ...item, ...next } : item));
}

function mergePendingLogResults(results: GenerationResult[], logs: GenerationLog[]) {
    const updatedResults = results.map((result) => {
        const log = findMatchingPendingLogForResult(result, logs);
        if (!log) return result;
        return { ...result, taskLogId: log.id, task: log.task, taskNotice: log.taskNotice, progress: log.task?.progress ?? result.progress, durationMs: log.durationMs || result.durationMs, lastPolledAt: log.lastPolledAt || result.lastPolledAt };
    });
    const existingLogIds = new Set(updatedResults.flatMap((item) => [item.taskLogId, item.id]).filter((id): id is string => Boolean(id)));
    const existingTaskKeys = new Set(updatedResults.flatMap(videoResultIdentityKeys));
    const pendingResults = logs.filter((log) => !existingLogIds.has(log.id) && !videoLogIdentityKeys(log).some((key) => existingTaskKeys.has(key))).map((log) => createResultFromLog(log, "pending"));
    return pendingResults.length ? sortVideoResults([...pendingResults, ...updatedResults]) : sortVideoResults(updatedResults);
}

function findMatchingPendingLogForResult(result: GenerationResult, logs: GenerationLog[]) {
    const resultKeys = new Set(videoResultIdentityKeys(result));
    return logs.find((log) => log.id === result.taskLogId || log.id === result.id || videoLogIdentityKeys(log).some((key) => resultKeys.has(key)));
}

function sortVideoResults(results: GenerationResult[]) {
    return [...results].sort((a, b) => b.createdAt - a.createdAt);
}

function sortVideoLogs(logs: GenerationLog[]) {
    return [...logs].sort((a, b) => b.createdAt - a.createdAt);
}

function videoFromTaskResponse(task: VideoResponse, durationMs: number): GeneratedVideo {
    const size = parseTaskVideoSize((task as Record<string, unknown>).size);
    return {
        id: task.id || task.video_id || task.task_id || nanoid(),
        url: task.video_url || task.url || "",
        storageKey: task.storageKey || "",
        durationMs,
        width: size.width,
        height: size.height,
        bytes: 0,
        mimeType: "video/mp4",
    };
}

function parseTaskVideoSize(value: unknown) {
    const match = typeof value === "string" ? value.match(/^(\d+)x(\d+)$/) : null;
    return { width: match ? Number(match[1]) : 1280, height: match ? Number(match[2]) : 720 };
}

function isCompletedVideoTask(task: VideoResponse) {
    return Boolean(task.video_url || task.url) || ["completed", "complete", "done", "succeeded", "success"].includes((task.status || "").toLowerCase());
}

function isFailedVideoTask(task: VideoResponse) {
    return ["failed", "fail", "error", "cancelled", "canceled"].includes((task.status || "").toLowerCase());
}


function isRecoverableBackendVideoTask(task: VideoResponse) {
    return !isCompletedVideoTask(task) && !isFailedVideoTask(task);
}

function isCloudVideo(video: GeneratedVideo) {
    return Boolean(video.storageKey);
}

function errorMessage(error: unknown) {
    return error instanceof Error ? error.message : "生成失败";
}

function errorDetail(error: unknown) {
    if (error instanceof VideoRequestError && error.detail) return error.detail;
    if (error instanceof Error) return error.stack || error.message;
    try {
        return JSON.stringify(error, null, 2);
    } catch {
        return String(error || "生成失败");
    }
}





async function normalizeLog(log: Partial<GenerationLog>): Promise<GenerationLog> {
    const video = log.video?.storageKey ? { ...log.video, url: await resolveMediaSource(log.video.storageKey, log.video.url) } : log.video;
    const videoReferences = await Promise.all(
        (log.videoReferences || []).map(async (item) => ({
            ...item,
            url: item.storageKey ? await resolveMediaSource(item.storageKey, item.url) : item.url,
        })),
    );
    const audioReferences = await Promise.all(
        (log.audioReferences || []).map(async (item) => ({
            ...item,
            url: item.storageKey ? await resolveMediaSource(item.storageKey, item.url) : item.url,
        })),
    );
    const references = await Promise.all(
        (log.references || []).map(async (item) => ({
            ...item,
            dataUrl: await resolveImageSource(item.storageKey, item.url || item.dataUrl),
        })),
    );
    const firstFrame = log.firstFrame ? { ...log.firstFrame, dataUrl: await resolveImageSource(log.firstFrame.storageKey, log.firstFrame.url || log.firstFrame.dataUrl) } : null;
    const lastFrame = log.lastFrame ? { ...log.lastFrame, dataUrl: await resolveImageSource(log.lastFrame.storageKey, log.lastFrame.url || log.lastFrame.dataUrl) } : null;
    const config = normalizeLogConfig(log);
    return {
        id: log.id || nanoid(),
        createdAt: log.createdAt || Date.now(),
        title: log.title || log.model || "未命名",
        prompt: log.prompt || "",
        time: log.time || new Date().toLocaleString("zh-CN", { hour12: false }),
        model: log.model || config.videoModel || "",
        config,
        references,
        firstFrame,
        lastFrame,
        videoReferences,
        audioReferences,
        taskCount: log.taskCount,
        durationMs: log.durationMs || 0,
        size: log.size || config.size || "",
        resolution: normalizeResolution(log.resolution || config.vquality || ""),
        seconds: log.seconds || config.videoSeconds || "",
        status: log.status || "成功",
        task: log.task,
        video,
        error: log.error,
        errorDetail: log.errorDetail,
        lastPolledAt: log.lastPolledAt,
        taskNotice: log.taskNotice,
    };
}

function serializeLog(log: GenerationLog): GenerationLog {
    const persistedImage = (image: ReferenceImage) => ({
        ...image,
        dataUrl: image.dataUrl.startsWith("data:image/") ? "" : image.dataUrl,
        url: image.url || (!image.dataUrl.startsWith("data:") ? image.dataUrl : undefined),
    });
    return {
        ...log,
        references: log.references.map(persistedImage),
        firstFrame: log.firstFrame ? persistedImage(log.firstFrame) : null,
        lastFrame: log.lastFrame ? persistedImage(log.lastFrame) : null,
        videoReferences: log.videoReferences.map((item) => (item.storageKey ? { ...item, url: "" } : item)),
        audioReferences: log.audioReferences.map((item) => (item.storageKey ? { ...item, url: "" } : item)),
        config: { ...log.config, videoElementList: serializeKlingElementList(log.config.videoElementList) },
        video: log.video?.storageKey ? { ...log.video, url: "" } : log.video,
    };
}

function isSupportedAudioFile(file: File) {
    return file.type === "audio/mpeg" || file.type === "audio/mp3" || file.type === "audio/wav" || file.type === "audio/x-wav" || /\.(mp3|wav)$/i.test(file.name);
}

function filterAudioReferencesByDuration(existing: ReferenceAudio[], next: ReferenceAudio[], warn: (content: string) => void) {
    let total = existing.reduce((sum, item) => sum + (item.durationMs || 0), 0);
    const accepted: ReferenceAudio[] = [];
    let skipped = false;
    for (const item of next) {
        if (item.durationMs && (item.durationMs < 2000 || item.durationMs > 15000)) {
            skipped = true;
            continue;
        }
        if (item.durationMs && total + item.durationMs > 15000) {
            skipped = true;
            continue;
        }
        total += item.durationMs || 0;
        accepted.push(item);
    }
    if (skipped) warn("已忽略不符合时长要求的参考音频：单个 2-15 秒，总时长不超过 15 秒");
    return accepted;
}

function moveListItem<T>(items: T[], index: number, offset: number) {
    const targetIndex = index + offset;
    if (targetIndex < 0 || targetIndex >= items.length) return items;
    const next = [...items];
    [next[index], next[targetIndex]] = [next[targetIndex], next[index]];
    return next;
}

function ReferenceOrderButtons({ index, total, onMove }: { index: number; total: number; onMove: (offset: number) => void }) {
    if (total <= 1) return null;
    return (
        <div className="absolute inset-x-1 bottom-1 flex justify-between">
            <Button aria-label="前移参考素材" size="small" className="!h-6 !w-6 !min-w-6 !rounded-full !bg-[var(--workspace-surface)] !p-0 !shadow-sm" icon={<ArrowLeft className="size-3" />} disabled={index <= 0} onClick={() => onMove(-1)} />
            <Button aria-label="后移参考素材" size="small" className="!h-6 !w-6 !min-w-6 !rounded-full !bg-[var(--workspace-surface)] !p-0 !shadow-sm" icon={<ArrowRight className="size-3" />} disabled={index >= total - 1} onClick={() => onMove(1)} />
        </div>
    );
}

function normalizeLogConfig(log: Partial<GenerationLog>): GenerationLogConfig {
    const taskChannelId = videoTaskChannelId(log.task);
    return {
        channelMode: log.config?.channelMode || "local",
        activeChannelId: taskChannelId || log.config?.activeChannelId || log.config?.videoChannelId || "",
        videoChannelId: taskChannelId || log.config?.videoChannelId || log.config?.activeChannelId || "",
        model: log.config?.model || log.model || "",
        videoModel: log.config?.videoModel || log.model || "",
        size: log.config?.size || log.size || "",
        vquality: normalizeResolution(log.config?.vquality || log.resolution || ""),
        videoSeconds: log.config?.videoSeconds || log.seconds || "",
        videoMode: log.config?.videoMode || "std",
        videoNegativePrompt: log.config?.videoNegativePrompt || "",
        videoMultiShot: log.config?.videoMultiShot || "false",
        videoShotType: log.config?.videoShotType || "intelligence",
        videoMultiPrompt: normalizeKlingMultiPrompts(log.config?.videoMultiPrompt),
        videoElementList: normalizeKlingElementList(log.config?.videoElementList),
        videoGenerateAudio: log.config?.videoGenerateAudio || "false",
        videoWatermark: log.config?.videoWatermark || "false",
        videoCharacterOrientation: normalizeCharacterOrientation(log.config?.videoCharacterOrientation),
    };
}

function buildLog({
    prompt,
    model,
    config,
    references,
    firstFrame,
    lastFrame,
    videoReferences,
    audioReferences,
    taskCount,
    durationMs,
    status,
    task,
    video,
    error,
    errorDetail,
    lastPolledAt,
}: {
    prompt: string;
    model: string;
    config: AiConfig;
    references: ReferenceImage[];
    firstFrame?: ReferenceImage | null;
    lastFrame?: ReferenceImage | null;
    videoReferences: ReferenceVideo[];
    audioReferences: ReferenceAudio[];
    taskCount?: number;
    durationMs: number;
    status: GenerationLog["status"];
    task?: VideoResponse;
    video?: GeneratedVideo;
    error?: string;
    errorDetail?: string;
    lastPolledAt?: number;
}): GenerationLog {
    const logConfig = {
        channelMode: config.channelMode,
        activeChannelId: config.activeChannelId,
        videoChannelId: config.videoChannelId,
        model: config.model,
        videoModel: config.videoModel,
        size: config.size,
        vquality: normalizeResolution(config.vquality),
        videoSeconds: config.videoSeconds,
        videoMode: config.videoMode,
        videoNegativePrompt: config.videoNegativePrompt,
        videoMultiShot: config.videoMultiShot,
        videoShotType: config.videoShotType,
        videoMultiPrompt: normalizeKlingMultiPrompts(config.videoMultiPrompt),
        videoElementList: config.videoElementList,
        videoGenerateAudio: config.videoGenerateAudio,
        videoWatermark: config.videoWatermark,
        videoCharacterOrientation: normalizeCharacterOrientation(config.videoCharacterOrientation),
    };
    return {
        id: nanoid(),
        createdAt: Date.now(),
        title: prompt.slice(0, 12) || "未命名",
        prompt,
        time: new Date().toLocaleString("zh-CN", { hour12: false }),
        model,
        config: logConfig,
        references,
        firstFrame: firstFrame || null,
        lastFrame: lastFrame || null,
        videoReferences,
        audioReferences,
        taskCount,
        durationMs,
        size: logConfig.size,
        resolution: logConfig.vquality,
        seconds: logConfig.videoSeconds,
        status,
        task,
        video,
        error,
        errorDetail,
        lastPolledAt,
    };
}

function buildVideoConfig(config: AiConfig, model: string): AiConfig {
    const seedance = isSeedanceVideoConfig({ ...config, model });
    const cogVideoX3 = isCogVideoX3Model(model);
    const klingV26 = isAPIMartKlingV26Config(config, model);
    const klingV3 = isAPIMartKlingV3Config(config, model);
    const kling = klingV26 || klingV3;
    const videoChannelId = resolveVideoChannelId(config, model, config.videoChannelId, config.activeChannelId);
    const videoMode = klingV3 && config.videoMode === "4k" ? "4k" : config.videoMode === "pro" ? "pro" : "std";
    return {
        ...config,
        model,
        videoModel: model,
        videoChannelId,
        activeChannelId: videoChannelId,
        size: kling ? normalizeKlingV26Ratio(config.size) : seedance ? normalizeSeedanceRatio(config.size) : normalizeVideoSize(config.size),
        videoSeconds: cogVideoX3
            ? normalizeCogVideoX3Duration(config.videoSeconds)
            : klingV3
              ? normalizeKlingV3Seconds(config.videoSeconds)
              : klingV26
                ? normalizeKlingV26Seconds(config.videoSeconds)
                : isGrokVideoModel(model)
                  ? String(Math.min(GROK_VIDEO_MAX_SECONDS, Number(normalizeVideoSeconds(config.videoSeconds))))
                  : normalizeVideoSeconds(config.videoSeconds),
        videoMode,
        videoNegativePrompt: config.videoNegativePrompt || "",
        videoMultiShot: klingV3 ? String(boolConfig(config.videoMultiShot, false)) : "false",
        videoShotType: klingV3 ? normalizeKlingShotType(config.videoShotType) : "intelligence",
        videoMultiPrompt: klingV3 ? normalizeKlingMultiPrompts(config.videoMultiPrompt) : defaultKlingMultiPrompts(),
        videoElementList: klingV3 ? normalizeKlingElementList(config.videoElementList) : defaultKlingElementList(),
        vquality: normalizeResolution(config.vquality),
        videoGenerateAudio: String(boolConfig(config.videoGenerateAudio, false) && (!klingV26 || videoMode === "pro")),
        videoWatermark: String(boolConfig(config.videoWatermark, false)),
        videoCharacterOrientation: normalizeCharacterOrientation(config.videoCharacterOrientation),
    };
}

function videoTaskChannelId(task?: VideoResponse | null) {
    return task?.userChannelId || task?.channelId || "";
}

function resolveVideoChannelId(config: AiConfig, model: string, ...preferredIds: Array<string | undefined>) {
    const channels = config.publicChannels.map((channel) => ({ id: channel.id || "", models: channel.models || [] }));
    for (const id of preferredIds) {
        const channelId = (id || "").trim();
        if (channelId && channels.some((channel) => channel.id === channelId && channel.models.includes(model))) return channelId;
    }
    return channels.find((channel) => channel.models.includes(model))?.id || "";
}

function isAPIMartKlingV26Config(config: AiConfig, model: string) {
    return isAPIMartKlingModelConfig(config, model, "kling-v2-6");
}

function isAPIMartKlingV3Config(config: AiConfig, model: string) {
    return isAPIMartKlingModelConfig(config, model, "kling-v3");
}

function isKlingV3Config(config: AiConfig, model: string) {
    return isAPIMartKlingV3Config(config, model);
}

function isAPIMartKlingMotionControlConfig(config: AiConfig, model: string) {
    return isAPIMartKlingModelConfig(config, model, "kling-v2-6-motion-control");
}

function resolveKlingWorkbenchConfig(config: AiConfig, model: string): { variant: "v26" | "v3" } | null {
    if (isAPIMartKlingV26Config(config, model)) return { variant: "v26" };
    if (isAPIMartKlingV3Config(config, model)) return { variant: "v3" };
    return null;
}

function isAPIMartKlingModelConfig(config: AiConfig, model: string, key: string) {
    return modelKey(model) === key && videoChannelProtocol(config, model) === "apimart";
}

function videoChannelProtocol(config: AiConfig, model: string) {
    const channelId = resolveVideoChannelId(config, model, config.videoChannelId, config.activeChannelId);
    const channels = config.publicChannels;
    const channel = channels.find((item) => (item.id || "") === channelId && (item.models || []).includes(model)) || channels.find((item) => (item.models || []).includes(model)) || channels.find((item) => (item.id || "") === channelId);
    return channel?.protocol || "openai";
}

const characterOrientationOptions = [
    { value: "image", label: "图片" },
    { value: "video", label: "视频" },
];

function normalizeCharacterOrientation(value: string | undefined) {
    return value === "image" ? "image" : "video";
}

function klingBottomSizeValue(value: string) {
    const normalized = String(value || "")
        .trim()
        .toLowerCase();
    if (["9:16", "720x1280", "1080x1920"].includes(normalized)) return "9:16";
    if (["1024x1024", "1080x1080"].includes(normalized)) return "1:1";
    return "16:9";
}

function normalizeKlingV26Ratio(value: string) {
    const normalized = String(value || "")
        .trim()
        .toLowerCase();
    if (["9:16", "720x1280", "1080x1920"].includes(normalized)) return "9:16";
    if (["1:1", "1024x1024", "1080x1080"].includes(normalized)) return "1:1";
    return "16:9";
}

function defaultKlingElementList(): VideoElementItem[] {
    return [{ name: "", description: "", references: [] }];
}

function normalizeKlingElementList(value: VideoElementItem[] | undefined): VideoElementItem[] {
    if (!Array.isArray(value) || !value.length) return defaultKlingElementList();
    return value.slice(0, 3).map((item) => ({ name: item?.name || "", description: item?.description || "", references: Array.isArray(item?.references) ? item.references.slice(0, 4) : [] }));
}

function activeKlingElements(value: VideoElementItem[] | undefined) {
    return normalizeKlingElementList(value).filter((item) => item.references.length > 0);
}

function validateKlingElementList(value: VideoElementItem[] | undefined) {
    for (const item of activeKlingElements(value)) {
        if (!item.name.trim()) return "请填写元素名称";
        if (!item.description.trim()) return "请填写元素描述";
        if (item.references.length < 2 || item.references.length > 4) return "元素资源数量需要 2-4 个";
    }
    return "";
}

function parseRequestElementList(value: unknown): VideoElementItem[] {
    const source = typeof value === "string" ? safeParseArray(value) : value;
    if (!Array.isArray(source)) return [];
    return source.map((item) => {
        const record = item && typeof item === "object" ? (item as Record<string, unknown>) : {};
        const urls = Array.isArray(record.element_input_urls) ? record.element_input_urls : [];
        const audioUrls = Array.isArray(record.element_input_audio_urls) ? record.element_input_audio_urls : [];
        return {
            name: fieldString(record.name),
            description: fieldString(record.description),
            references: [
                ...urls.map((url, index) => ({ id: nanoid(), kind: elementReferenceKind(String(url)), name: `element-${index + 1}`, type: "", url: String(url) })),
                ...audioUrls.map((url, index) => ({ id: nanoid(), kind: "audio" as const, name: `element-audio-${index + 1}`, type: "", url: String(url) })),
            ],
        };
    });
}

function serializeKlingElementList(value: VideoElementItem[] | undefined): VideoElementItem[] {
    return normalizeKlingElementList(value).map((item) => ({
        ...item,
        references: item.references.map((reference) => (reference.storageKey ? { ...reference, dataUrl: "", url: reference.kind === "image" ? "" : reference.url || "" } : reference)),
    }));
}

function elementReferenceKind(value: string): VideoElementReference["kind"] {
    const lower = value.toLowerCase();
    if (/\.(mp4|mov|webm)(\?|$)/.test(lower) || lower.startsWith("data:video/")) return "video";
    if (/\.(mp3|wav|m4a)(\?|$)/.test(lower) || lower.startsWith("data:audio/")) return "audio";
    return "image";
}

function safeParseArray(value: string) {
    try {
        const parsed = JSON.parse(value);
        return Array.isArray(parsed) ? parsed : [];
    } catch {
        return [];
    }
}

function defaultKlingMultiPrompts() {
    return [{ prompt: "", duration: "1" }];
}

function normalizeKlingShotType(value: string) {
    return value === "customize" ? "customize" : "intelligence";
}

function normalizeKlingMultiPrompts(value: AiConfig["videoMultiPrompt"] | undefined) {
    if (!Array.isArray(value) || !value.length) return defaultKlingMultiPrompts();
    return value.map((item) => ({ prompt: item?.prompt || "", duration: normalizeKlingMultiPromptDuration(item?.duration) }));
}

function normalizeKlingMultiPromptDuration(value: string | undefined) {
    const duration = Math.floor(Number(value) || 1);
    return String(Math.max(1, Math.min(15, duration)));
}

function parseRequestMultiPrompt(value: unknown) {
    const source = Array.isArray(value) ? value[0] : value;
    if (!source) return [];
    if (Array.isArray(source)) return normalizeKlingMultiPrompts(source as AiConfig["videoMultiPrompt"]);
    if (typeof source === "string") {
        try {
            const parsed = JSON.parse(source);
            return Array.isArray(parsed) ? normalizeKlingMultiPrompts(parsed as AiConfig["videoMultiPrompt"]) : [];
        } catch {
            return [];
        }
    }
    return [];
}
function normalizeKlingV26Seconds(value: string) {
    return String(value).trim() === "10" ? "10" : "5";
}

function normalizeKlingV3Seconds(value: string) {
    const seconds = Math.floor(Number(value) || 3);
    return String(Math.max(3, Math.min(15, seconds)));
}

function normalizeVideoSeconds(value: string) {
    if (String(value).trim() === "-1") return "-1";
    const seconds = Math.floor(Number(value) || 6);
    return String(Math.max(1, Math.min(30, seconds)));
}

function normalizeVideoSize(value: string) {
    return normalizeVideoSizeValue(value);
}

function normalizeResolution(value: string) {
    return normalizeVideoResolutionValue(value);
}

function normalizeVideoCount(value: string | number) {
    const count = Math.floor(Number(value) || 1);
    return Math.max(1, Math.min(6, count));
}

function buildResumeVideoConfig(config: AiConfig, log: GenerationLog): AiConfig {
    return buildVideoConfig({ ...config, ...log.config, model: log.model, videoModel: log.model }, log.model);
}

function videoLogTaskId(log: GenerationLog) {
    return log.task?.id || log.task?.video_id || log.task?.task_id || "";
}

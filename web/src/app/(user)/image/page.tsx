"use client";
import { ControlledImage, ControlledPreviewImage } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import {
    AlertCircle,
    AtSign,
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
    ImagePlus,
    LoaderCircle,
    PanelBottom,
    PanelLeft,
    PenLine,
    Plus,
    RotateCcw,
    Sparkles,
    SlidersHorizontal,
    Trash2,
    Upload,
    WandSparkles,
} from "lucide-react";
import { useCallback, useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { App, Button, Checkbox, Drawer, Empty, Input, Modal, Segmented, Tag, Typography } from "antd";
import { saveAs } from "file-saver";

import { getUserLocalForage, isCurrentUserSession as matchesUserSession } from "@/lib/user-scoped-storage";

import { ImageSettingsPanel, imageFormatLabel, imageQualityLabel, imageSizeLabel, imageSizeOptions, workspaceSettingsTheme } from "@/components/image-settings-panel";
import { ModelPicker } from "@/components/model-picker";
import { PromptSelectDialog } from "@/components/prompts/prompt-select-dialog";
import { AssetPickerModal, type InsertAssetPayload } from "@/app/(user)/canvas/components/asset-picker-modal";
import { normalizeSubmittedText } from "@/lib/submitted-text";
import { CreativeWorkflowWorkspace, type WorkflowExternalTaskFailure, type WorkflowExternalTaskStart, type WorkflowExternalTaskSuccess } from "@/components/workflows/creative-workflow-workspace";
import { useConfigStore, useEffectiveConfig, type AiConfig } from "@/stores/use-config-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { nanoid } from "nanoid";
import { formatBytes, formatDuration } from "@/lib/image-utils";
import { ImageRequestError, batchCanvasImageTaskStatus, createCanvasImageTask, deleteCanvasImageTask, listCanvasImageTasks, requestEdit, requestGeneration, type CanvasImageTask } from "@/services/api/image";
import { deleteImageGenerationLogs, fetchImageGenerationLogs, saveImageGenerationLogs } from "@/services/api/generation-logs";
import { PendingGenerationTaskError } from "@/services/api/generation-task";
import { fetchUserImageHistory, syncUserImageHistory } from "@/services/api/user-config";
import { isBusinessConflict } from "@/services/api/request";
import { subscribeBusinessChanges } from "@/services/business-events";
import { deleteStoredImages, imageToDataUrl, resolveImageSource, uploadImage, uploadRemoteImageToServer } from "@/services/image-storage";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";
import { readClipboardBlobs } from "@/lib/clipboard";
import type { ReferenceImage } from "@/types/image";

type GeneratedImage = {
    id: string;
    dataUrl: string;
    storageKey?: string;
    durationMs: number;
    width: number;
    height: number;
    bytes: number;
    mimeType?: string;
};

type GenerationResult = {
    id: string;
    taskLogId?: string;
    status: "pending" | "success" | "failed";
    createdAt: number;
    prompt: string;
    model: string;
    config: GenerationLogConfig;
    references: ReferenceImage[];
    image?: GeneratedImage;
    error?: string;
    errorDetail?: string;
    durationMs?: number;
    workflowId?: string;
    workflowName?: string;
    workflowInputs?: Record<string, unknown>;
    workflowTaskId?: string;
    task?: CanvasImageTask;
    unsavedLog?: GenerationLog;
    progress?: number;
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
    durationMs: number;
    successCount: number;
    failCount: number;
    imageCount: number;
    size: string;
    quality: string;
    status: "生成中" | "成功" | "失败";
    images: GeneratedImage[];
    thumbnails: string[];
    errors: string[];
    errorDetails?: string[];
    categoryIds: string[];
    workflowId?: string;
    workflowName?: string;
    workflowInputs?: Record<string, unknown>;
    workflowTaskId?: string;
    task?: CanvasImageTask;
    lastPolledAt?: number;
    taskNotice?: string;
};

type GenerationLogConfig = Pick<AiConfig, "channelMode" | "model" | "imageModel" | "activeChannelId" | "imageChannelId" | "quality" | "size" | "count" | "apiMode">;
type RequestSnapshot = { text: string; requestConfig: AiConfig; displayConfig: GenerationLogConfig; references: ReferenceImage[] };
type GenerationCategory = { id: string; name: string; createdAt: number };
type ResultViewMode = "all" | "category";

type UpdateAiConfig = <K extends keyof AiConfig>(key: K, value: AiConfig[K]) => void;
type WorkbenchLayout = "side" | "bottom";
const LOG_STORE_KEY = "infinite-canvas:image_generation_logs";
const CATEGORY_STORE_KEY = "infinite-canvas:image_generation_categories";
const WORKBENCH_LAYOUT_KEY = "infinite-canvas:image-workbench-layout";
const RESULT_VIEW_MODE_KEY = "infinite-canvas:image-result-view-mode";
const IMAGE_TASK_POLL_INTERVAL_MS = 10000;
const WORKFLOW_BUTTON_POSITION_KEY = "infinite-canvas:workflow-button-position";
export default function ImagePage() {
    const { message, modal } = App.useApp();
    const fileInputRef = useRef<HTMLInputElement>(null);
    const config = useConfigStore((state) => state.config);
    const effectiveConfig = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const addAsset = useAssetStore((state) => state.addAsset);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const isUserReady = useUserStore((state) => state.isReady);
    const sessionId = useUserStore((state) => state.sessionId);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const isCurrentUserSession = (currentToken: string, currentUserId: string) => {
        const current = useUserStore.getState();
        return matchesUserSession(currentToken, currentUserId) && current.sessionId === sessionId && current.sessionVersion === sessionVersion;
    };
    const [prompt, setPrompt] = useState("");
    const [references, setReferences] = useState<ReferenceImage[]>([]);
    const [uploadingCount, setUploadingCount] = useState(0);
    const [results, setResults] = useState<GenerationResult[]>([]);
    const [logs, setLogs] = useState<GenerationLog[]>([]);
    const [syncingImageIds, setSyncingImageIds] = useState<string[]>([]);
    const [categories, setCategories] = useState<GenerationCategory[]>([]);
    const [resultViewMode, setResultViewModeState] = useState<ResultViewMode>("all");
    const [activeResultCategoryId, setActiveResultCategoryId] = useState<string | null>(null);
    const [workbenchLayout, setWorkbenchLayoutState] = useState<WorkbenchLayout>("side");
    const [promptDialogOpen, setPromptDialogOpen] = useState(false);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [workflowDrawerOpen, setWorkflowDrawerOpen] = useState(false);
    const [selectedLogIds, setSelectedLogIds] = useState<string[]>([]);
    const [previewLog, setPreviewLog] = useState<GenerationLog | null>(null);
    const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
    const [historyUpdateAvailable, setHistoryUpdateAvailable] = useState(false);
    const [historyRefreshing, setHistoryRefreshing] = useState(false);
    const [historyEditorVersion, setHistoryEditorVersion] = useState(0);
    const [now, setNow] = useState(Date.now());
    const [workflowButtonPosition, setWorkflowButtonPosition] = useState({ x: 0, y: 0 });
    const workflowButtonRef = useRef<HTMLButtonElement>(null);
    const workflowButtonDragRef = useRef<{ pointerId: number; startX: number; startY: number; originX: number; originY: number; moved: boolean } | null>(null);
    const saveLogChainRef = useRef<Promise<void>>(Promise.resolve());
    const pollingLogIdsRef = useRef(new Set<string>());
    const logsRef = useRef<GenerationLog[]>([]);
    const categoriesRef = useRef<GenerationCategory[]>([]);
    const historyRevisionRef = useRef<number | undefined>(undefined);
    const historyNeedsRefreshRef = useRef(false);
    const historyDraftsRef = useRef<Record<string, true>>({});
    const historyConfirmationsRef = useRef(new Set<{ destroy: () => void }>());
    const historyIntentRef = useRef(false);
    historyIntentRef.current = deleteConfirmOpen || selectedLogIds.length > 0;
    const onHistoryDraftChange = useCallback((id: string, active: boolean) => {
        if (active) historyDraftsRef.current[id] = true;
        else delete historyDraftsRef.current[id];
    }, []);
    const openedQueryIdRef = useRef("");
    const effectiveConfigRef = useRef(effectiveConfig);

    const model = effectiveConfig.imageModel || effectiveConfig.model;
    const canGenerate = Boolean(prompt.trim());
    const generationCount = Math.max(1, Math.min(10, Number(config.count) || 1));
    const pendingCount = results.filter((item) => item.status === "pending").length;
    const pendingLogCount = logs.filter((log) => log.status === "生成中" && log.task && !log.images.length).length;
    const usesBackendImageTasks = (value: AiConfig) => value.channelMode === "remote";
    const imageTaskConfig = () => effectiveConfigRef.current;

    const restorePendingLogResults = (sourceLogs: GenerationLog[]) => {
        const pendingLogs = sourceLogs.filter((log) => log.status === "生成中" && log.task && !log.images.length);
        if (!pendingLogs.length) return;
        setResults((value) => mergePendingLogResults(value, pendingLogs));
    };

    const pollPendingLogsOnce = (sourceLogs: GenerationLog[]) => {
        const pendingLogs = sourceLogs.filter((log) => log.status === "生成中" && log.task && !log.images.length && !pollingLogIdsRef.current.has(log.id));
        if (!pendingLogs.length) return;
        void pollImageTaskLogsOnce(pendingLogs);
    };

    useEffect(() => {
        try {
            const storedLayout = window.localStorage?.getItem(WORKBENCH_LAYOUT_KEY);
            if (storedLayout === "side" || storedLayout === "bottom") setWorkbenchLayoutState(storedLayout);
            const storedViewMode = window.localStorage?.getItem(RESULT_VIEW_MODE_KEY);
            if (storedViewMode === "all" || storedViewMode === "category") setResultViewModeState(storedViewMode);
            const storedButtonPosition = JSON.parse(window.localStorage?.getItem(WORKFLOW_BUTTON_POSITION_KEY) || "null") as { x?: number; y?: number } | null;
            if (typeof storedButtonPosition?.x === "number" && typeof storedButtonPosition?.y === "number") setWorkflowButtonPosition(clampWorkflowButtonPosition(storedButtonPosition));
            else setWorkflowButtonPosition(defaultWorkflowButtonPosition());
        } catch {
            // Local storage can be unavailable in restricted browser contexts.
            setWorkflowButtonPosition(defaultWorkflowButtonPosition());
        }

        const handleResize = () => {
            setWorkflowButtonPosition((current) => {
                const next = clampWorkflowButtonPosition(current);
                return next.x === current.x && next.y === current.y ? current : next;
            });
        };
        const observer = new ResizeObserver(handleResize);
        const stage = document.querySelector("[data-workspace-stage] main");
        if (stage) observer.observe(stage);
        return () => observer.disconnect();
    }, []);

    useEffect(() => {
        logsRef.current = logs;
    }, [logs]);


    useEffect(() => {
        effectiveConfigRef.current = effectiveConfig;
    }, [effectiveConfig]);

    useEffect(() => {
        restorePendingLogResults(logs);
    }, [logs]);

    useEffect(() => {
        if (!isUserReady) return;
        logsRef.current = [];
        categoriesRef.current = [];
        historyRevisionRef.current = undefined;
        historyNeedsRefreshRef.current = false;
        historyDraftsRef.current = {};
        saveLogChainRef.current = Promise.resolve();
        pollingLogIdsRef.current = new Set<string>();
        openedQueryIdRef.current = "";
        setHistoryUpdateAvailable(false);
        setHistoryRefreshing(false);
        setDeleteConfirmOpen(false);
        setActiveResultCategoryId(null);
        setPrompt("");
        setUploadingCount(0);
        setSyncingImageIds([]);
        setAssetPickerOpen(false);
        setPromptDialogOpen(false);
        setWorkflowDrawerOpen(false);
        setLogs([]);
        setCategories([]);
        setResults([]);
        setReferences([]);
        setSelectedLogIds([]);
        setPreviewLog(null);
        if (!token || !userId) return;
        void loadAccountImageHistory(token, userId).then((items) => {
            if (items && isCurrentUserSession(token, userId)) void syncBackendImageTasks(items, token, userId);
        });
    }, [isUserReady, token, userId, sessionId, sessionVersion]);

    useEffect(() => {
        if (!isUserReady || !token || !userId) return;
        return subscribeBusinessChanges((change) => {
            if (change.userId !== userId || change.resource !== "image-history" || !isCurrentUserSession(token, userId)) return;
            void loadAccountImageHistory(token, userId, "background");
        });
    }, [isUserReady, token, userId, sessionId, sessionVersion]);

    useEffect(() => () => {
        for (const confirmation of historyConfirmationsRef.current) confirmation.destroy();
        historyConfirmationsRef.current.clear();
    }, [token, userId, sessionId, sessionVersion]);

    useEffect(() => {
        if (!pendingCount && !pendingLogCount) return;
        const timer = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [pendingCount, pendingLogCount]);

    useEffect(() => {
        if (!pendingLogCount || !isCurrentUserSession(token, userId)) return;
        pollPendingLogsOnce(logsRef.current);
        const timer = window.setInterval(() => pollPendingLogsOnce(logsRef.current), IMAGE_TASK_POLL_INTERVAL_MS);
        return () => window.clearInterval(timer);
    }, [pendingLogCount, token, userId, sessionId, sessionVersion]);

    const setWorkbenchLayout = (layout: WorkbenchLayout) => {
        setWorkbenchLayoutState(layout);
        try {
            window.localStorage?.setItem(WORKBENCH_LAYOUT_KEY, layout);
        } catch {
            // Keep the in-memory layout even when persistence is unavailable.
        }
    };

    const setResultViewMode = (mode: ResultViewMode) => {
        setResultViewModeState(mode);
        try {
            window.localStorage?.setItem(RESULT_VIEW_MODE_KEY, mode);
        } catch {
            // Keep current view in memory if persistence is blocked.
        }
    };

    const persistWorkflowButtonPosition = (position: { x: number; y: number }) => {
        const nextPosition = clampWorkflowButtonPosition(position);
        setWorkflowButtonPosition(nextPosition);
        try {
            window.localStorage?.setItem(WORKFLOW_BUTTON_POSITION_KEY, JSON.stringify(nextPosition));
        } catch {
            // Keep the drag position in memory when localStorage is unavailable.
        }
    };

    const handleWorkflowButtonPointerDown = (event: ReactPointerEvent<HTMLButtonElement>) => {
        event.currentTarget.setPointerCapture(event.pointerId);
        const origin = workflowButtonPosition.x || workflowButtonPosition.y ? workflowButtonPosition : defaultWorkflowButtonPosition();
        workflowButtonDragRef.current = { pointerId: event.pointerId, startX: event.clientX, startY: event.clientY, originX: origin.x, originY: origin.y, moved: false };
    };

    const handleWorkflowButtonPointerMove = (event: ReactPointerEvent<HTMLButtonElement>) => {
        const drag = workflowButtonDragRef.current;
        if (!drag || drag.pointerId !== event.pointerId) return;
        const dx = event.clientX - drag.startX;
        const dy = event.clientY - drag.startY;
        if (Math.abs(dx) > 4 || Math.abs(dy) > 4) drag.moved = true;

        // 直接更新 DOM 样式，免去顶层 React State 的庞大整页重绘 Layout 卡顿！
        const nextPos = clampWorkflowButtonPosition({ x: drag.originX + dx, y: drag.originY + dy });
        if (workflowButtonRef.current) {
            workflowButtonRef.current.style.left = `${nextPos.x}px`;
            workflowButtonRef.current.style.top = `${nextPos.y}px`;
        }
    };

    const handleWorkflowButtonPointerUp = (event: ReactPointerEvent<HTMLButtonElement>) => {
        const drag = workflowButtonDragRef.current;
        if (!drag || drag.pointerId !== event.pointerId) return;
        event.currentTarget.releasePointerCapture(event.pointerId);
        const dx = event.clientX - drag.startX;
        const dy = event.clientY - drag.startY;
        const finalPos = clampWorkflowButtonPosition({ x: drag.originX + dx, y: drag.originY + dy });
        persistWorkflowButtonPosition(finalPos);
    };

    const addReferences = async (files?: FileList | null) => {
        const imageFiles = Array.from(files || []).filter((file) => file.type.startsWith("image/"));
        if (!imageFiles.length) return;
        setUploadingCount(imageFiles.length);
        const hideLoading = message.loading("正在上传参考图...", 0);
        try {
            const nextReferences = await Promise.all(
                imageFiles.map(async (file) => {
                    const image = await uploadImage(file);
                    return { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey, source: "upload" as const, temporary: true };
                }),
            );
            assertHistorySession();
            setReferences((value) => [...value, ...nextReferences]);
            message.success("参考图上传成功");
        } catch (error) {
            console.error("上传参考图失败", error);
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "上传参考图失败"));
        } finally {
            hideLoading();
            if (isCurrentUserSession(token, userId)) setUploadingCount(0);
        }
    };

    const addReferencesFromClipboard = async () => {
        try {
            const blobs = await readClipboardBlobs("image/");
            assertHistorySession();
            if (!blobs.length) {
                message.error("剪贴板中没有图片，请先复制图片后重试");
                return;
            }
            setUploadingCount(blobs.length);
            const hideLoading = message.loading("正在上传并读取参考图...", 0);
            try {
                const nextReferences = await Promise.all(
                    blobs.map(async (blob, index) => {
                        const image = await uploadImage(blob);
                        return { id: nanoid(), name: `clipboard-${index + 1}.png`, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey, source: "clipboard" as const, temporary: true };
                    }),
                );
                assertHistorySession();
                setReferences((value) => [...value, ...nextReferences]);
                message.success(`已成功上传并读取 ${nextReferences.length} 张参考图`);
            } finally {
                hideLoading();
                if (isCurrentUserSession(token, userId)) setUploadingCount(0);
            }
        } catch (error) {
            if (isCurrentUserSession(token, userId)) {
                message.error(getErrorMessage(error, "读取剪贴板图片失败"));
                setUploadingCount(0);
            }
        }
    };

    const removeReference = async (id: string) => {
        const reference = references.find((item) => item.id === id);
        try {
            assertHistorySession();
            if (reference?.storageKey && shouldDeleteReferenceFile(reference, logs, results)) await deleteStoredImages([reference.storageKey]);
            if (!isCurrentUserSession(token, userId)) return;
            setReferences((value) => value.filter((ref) => ref.id !== id));
            message.success("已从工作台移除参考图");
        } catch (error) {
            message.error(getErrorMessage(error, "参考图文件删除失败"));
        }
    };

    const pastePromptFromClipboard = async () => {
        try {
            const text = (await navigator.clipboard.readText()).trim();
            assertHistorySession();
            if (!text) {
                message.error("剪切板里没有可读取的文本");
                return;
            }
            setPrompt(text);
            message.success("已读取剪切板文本");
        } catch {
            if (isCurrentUserSession(token, userId)) message.error("剪切板里没有可读取的文本");
        }
    };

    const clearPrompt = () => {
        setPrompt("");
    };

    const generate = async () => {
        const snapshot = buildRequestSnapshot();
        if (!snapshot) return;
        await submitGenerationBatch(snapshot);
    };

    const retryLog = async (log: GenerationLog) => {
        const retryChannelId = imageTaskChannelId(log.task);
        const snapshot = buildRequestSnapshot({
            promptText: log.prompt,
            referenceItems: log.references,
            taskCount: Number(log.config.count) || 1,
            configOverride: { ...log.config, ...(retryChannelId ? { imageChannelId: retryChannelId, activeChannelId: retryChannelId } : {}) },
        });
        if (!snapshot) return;
        await submitGenerationBatch(snapshot);
    };

    const submitPersistentGenerationBatch = async (snapshot: RequestSnapshot) => {
        setPreviewLog(null);
        const taskCount = Math.max(1, Number(snapshot.displayConfig.count) || 1);
        const pendingLogs = Array.from({ length: taskCount }, (_, index) => {
            const id = nanoid();
            const clientTaskId = `client_image_task_${id}`;
            const task: CanvasImageTask = { id: clientTaskId, status: "queued", progress: 0, createdAt: Date.now().toString(), created_at: Date.now().toString() };
            return buildLog({
                id,
                prompt: snapshot.text,
                model: snapshot.displayConfig.imageModel || snapshot.displayConfig.model,
                config: { ...snapshot.displayConfig, count: "1" },
                references: snapshot.references,
                durationMs: 0,
                successCount: 0,
                failCount: 0,
                status: "生成中",
                images: [],
                errors: [],
                errorDetails: [],
                categoryIds: activeResultCategoryId ? [activeResultCategoryId] : [],
                task,
                lastPolledAt: Date.now(),
            });
        });
        setResults((value) => mergePendingLogResults(value, pendingLogs));
        setNow(Date.now());

        const settled = await Promise.allSettled(pendingLogs.map((log, index) => createPersistentImageTask(log, snapshot, index, taskCount)));
        if (!isCurrentUserSession(token, userId)) return;
        const createdCount = settled.filter((item) => item.status === "fulfilled" && item.value && item.value.status !== "失败").length;
        const uncertain = settled.filter((item) => item.status === "rejected" && item.reason instanceof PendingGenerationTaskError);
        const failedCount = settled.filter((item) => item.status === "rejected" ? !(item.reason instanceof PendingGenerationTaskError) : item.value?.status === "失败").length;
        if (createdCount) message.success(`已创建 ${createdCount} 个图片任务`);
        if (uncertain.length) message.warning(uncertain.map((item) => item.status === "rejected" ? item.reason.message : "").join("；"));
        if (failedCount) message.warning(`${failedCount} 个图片任务创建失败`);
    };

    const createPersistentImageTask = async (pendingLog: GenerationLog, snapshot: RequestSnapshot, index: number, taskCount: number) => {
        let task: CanvasImageTask;
        try {
            task = await createCanvasImageTask({ ...snapshot.requestConfig, seedIndex: index, seedCount: taskCount, count: "1" } as AiConfig & { seedIndex?: number; seedCount?: number }, snapshot.text, snapshot.references, {
                source: "image-workbench",
                sourceId: pendingLog.id,
                clientTaskId: imageLogTaskId(pendingLog),
            });
        } catch (error) {
            if (error instanceof PendingGenerationTaskError) {
                const nextLog = { ...pendingLog, task: { ...pendingLog.task!, id: error.taskId }, taskNotice: error.message, lastPolledAt: Date.now() };
                assertHistorySession();
                setResults((value) => updateResultByLogId(value, pendingLog.id, { task: nextLog.task, taskNotice: error.message }));
                try {
                    await saveLog(nextLog);
                } catch (saveError) {
                    if (isCurrentUserSession(token, userId)) {
                        logsRef.current = dedupeGenerationLogs([nextLog, ...logsRef.current.filter((log) => log.id !== nextLog.id)]);
                        setLogs(logsRef.current);
                        setResults((value) => updateResultByLogId(value, pendingLog.id, { unsavedLog: nextLog }));
                        message.error(`待确认任务记录保存失败：${getErrorMessage(saveError, "请刷新历史确认，不要重复生成")}`);
                    }
                }
                throw error;
            }
            const nextLog = { ...pendingLog, status: "失败" as const, durationMs: Date.now() - pendingLog.createdAt, failCount: 1, errors: [errorMessage(error)], errorDetails: [errorDetail(error)], lastPolledAt: Date.now() };
            try {
                await saveLog(nextLog);
                setResults((value) => updateResultByLogId(value, pendingLog.id, { status: "failed", error: nextLog.errors[0], errorDetail: nextLog.errorDetails?.[0], durationMs: nextLog.durationMs, lastPolledAt: nextLog.lastPolledAt }));
            } catch (saveError) {
                if (isCurrentUserSession(token, userId)) {
                    setResults((value) => updateResultByLogId(value, pendingLog.id, { status: "failed", error: getErrorMessage(saveError, "生成记录保存失败，请刷新历史后重试保存"), unsavedLog: nextLog }));
                    message.error(getErrorMessage(saveError, "生成记录保存失败"));
                }
            }
            throw error;
        }
        const nextLog = isFailedImageTask(task) ? imageLogFromTask(pendingLog, task) : { ...pendingLog, task, lastPolledAt: Date.now() };
        try {
            await saveLog(nextLog);
        } catch (error) {
            if (isCurrentUserSession(token, userId)) {
                setResults((value) => updateResultByLogId(value, pendingLog.id, { status: "failed", error: `图片任务已提交，记录保存失败：${getErrorMessage(error, "请刷新历史后重试保存，不要重复生成")}`, unsavedLog: nextLog }));
                message.error(`图片任务已提交，记录保存失败：${getErrorMessage(error, "请刷新历史后重试保存，不要重复生成")}`);
            }
            return null;
        }
        setResults((value) => updateResultByLogId(value, pendingLog.id, { status: nextLog.status === "失败" ? "failed" : "pending", error: nextLog.errors[0], errorDetail: nextLog.errorDetails?.[0], taskLogId: nextLog.id, task, progress: task.progress, lastPolledAt: nextLog.lastPolledAt }));
        return nextLog;
    };
    const submitGenerationBatch = async (snapshot: RequestSnapshot) => {
        assertHistorySession();
        const draftId = `generation:${nanoid()}`;
        onHistoryDraftChange(draftId, true);
        try {
            await runGenerationBatch(snapshot);
        } finally {
            if (isCurrentUserSession(token, userId)) onHistoryDraftChange(draftId, false);
        }
    };

    const runGenerationBatch = async (snapshot: RequestSnapshot) => {
        if (usesBackendImageTasks(snapshot.requestConfig)) {
            await submitPersistentGenerationBatch(snapshot);
            return;
        }
        setPreviewLog(null);
        const taskCount = Math.max(1, Number(snapshot.displayConfig.count) || 1);
        const taskIds = Array.from({ length: taskCount }, () => nanoid());
        const pendingTasks = taskIds.map((id) => createPendingResult(id, snapshot));
        setResults((value) => [...pendingTasks, ...value]);
        setNow(Date.now());

        const tasks = taskIds.map(async (id, index) => {
            const taskStartedAt = performance.now();
            let image: GeneratedImage | undefined;
            let generationError: unknown;
            let generatedLog: GenerationLog | undefined;
            try {
                const requestConfig = { ...snapshot.requestConfig, seedIndex: index, seedCount: taskCount };
                const generated = snapshot.references.length ? await requestEdit(requestConfig, snapshot.text, snapshot.references) : await requestGeneration(requestConfig, snapshot.text);
                assertHistorySession();
                if (!generated[0]) throw new Error("接口没有返回图片");
                image = { ...generated[0], durationMs: performance.now() - taskStartedAt, width: 0, height: 0, bytes: 0 };
            } catch (error) {
                generationError = error;
            }
            try {
                if (image) {
                    const stored = await uploadRemoteImageToServer(image.dataUrl, `generated-image-${image.id}.png`);
                    assertHistorySession();
                    image = { ...image, dataUrl: stored.url, storageKey: stored.storageKey, width: stored.width, height: stored.height, bytes: stored.bytes, mimeType: stored.mimeType };
                }
                generatedLog = buildLog({
                    id,
                    prompt: snapshot.text,
                    model: snapshot.displayConfig.imageModel || snapshot.displayConfig.model,
                    config: { ...snapshot.displayConfig, count: "1" },
                    references: snapshot.references,
                    durationMs: performance.now() - taskStartedAt,
                    successCount: image ? 1 : 0,
                    failCount: image ? 0 : 1,
                    status: image ? "成功" : "失败",
                    images: image ? [image] : [],
                    errors: image ? [] : [errorMessage(generationError)],
                    errorDetails: image ? [] : [errorDetail(generationError)],
                    categoryIds: activeResultCategoryId ? [activeResultCategoryId] : [],
                });
                await saveLog(generatedLog);
                if (isCurrentUserSession(token, userId)) setResults((value) => value.filter((item) => item.id !== id));
                if (image) message.success("图片已生成");
                else message.error(getErrorMessage(generationError, "生成失败"));
            } catch (error) {
                if (isCurrentUserSession(token, userId)) {
                    const detail = `生成记录保存失败：${getErrorMessage(error, "请刷新历史后重试保存，不要重复生成")}`;
                    setResults((value) => updateResult(value, id, { status: "failed", image, error: detail, errorDetail: errorDetail(error), unsavedLog: generatedLog }));
                    message.error(detail);
                }
            }
        });

        await Promise.allSettled(tasks);
    };

    const downloadImage = async (image: GeneratedImage, index: number) => {
        try {
            const dataUrl = await imageToDataUrl(image);
            const response = await fetch(dataUrl || image.dataUrl);
            const blob = await response.blob();
            saveAs(blob, `image-${index + 1}.${imageExtension(image.mimeType || blob.type || dataUrl || image.dataUrl)}`);
        } catch (error) {
            message.error(getErrorMessage(error, "图片下载失败"));
        }
    };

    const addResultsToReferences = async (items: Array<{ image: GeneratedImage; index: number }>) => {
        try {
            const validItems = items.filter(({ image }) => Boolean(image.dataUrl || image.storageKey));
            if (!validItems.length) return;
            const nextReferences = await Promise.all(validItems.map(async ({ image, index }) => {
                if (image.storageKey) {
                    const url = await resolveImageSource(image.storageKey, image.dataUrl);
                    return { id: nanoid(), name: `result-${index + 1}.png`, type: image.mimeType || "image/png", dataUrl: url || image.dataUrl, storageKey: image.storageKey, source: "result" as const, temporary: false };
                }
                const stored = await uploadImage((await imageToDataUrl(image)) || image.dataUrl);
                return { id: nanoid(), name: `result-${index + 1}.png`, type: stored.mimeType, dataUrl: stored.url, storageKey: stored.storageKey, source: "result" as const, temporary: false };
            }));
            assertHistorySession();
            setReferences((value) => {
                const existing = new Set(value.map((item) => item.storageKey).filter(Boolean));
                return [...value, ...nextReferences.filter((item) => !item.storageKey || !existing.has(item.storageKey))];
            });
            message.success(nextReferences.length > 1 ? `已加入 ${nextReferences.length} 张参考图` : "已加入参考图");
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "加入参考图失败"));
        }
    };

    const addResultToReferences = (image: GeneratedImage, index: number) => void addResultsToReferences([{ image, index }]);

    const addLogImagesToReferences = (log: GenerationLog, image: GeneratedImage, index: number) => {
        const selectedLogs = selectedLogIds
            .map((id) => logsRef.current.find((item) => item.id === id))
            .filter((item): item is GenerationLog => Boolean(item));
        const sourceLogs = selectedLogs.some((item) => item.id === log.id) ? selectedLogs : [log];
        // 失败的生成记录没有可用图片，不应被加入参考图；仅收集实际生成成功的图片。
        const items = sourceLogs.flatMap((item) => item.images
            .filter((entry) => Boolean(entry.dataUrl || entry.storageKey))
            .map((entry, imageIndex) => ({ image: entry, index: imageIndex })));
        if (!items.some((item) => item.image.id === image.id)) items.unshift({ image, index });
        void addResultsToReferences(items);
    };

    const saveResultToAssets = async (image: GeneratedImage, index: number) => {
        try {
            assertHistorySession();
            const stored = image.storageKey
                ? { url: await resolveImageSource(image.storageKey, image.dataUrl), storageKey: image.storageKey, width: image.width, height: image.height, bytes: image.bytes, mimeType: image.mimeType || "image/png" }
                : await uploadImage(await imageToDataUrl(image));
            if (!isCurrentUserSession(token, userId)) return;
            await addAsset({ kind: "image", title: `生成结果 ${index + 1}`, coverUrl: stored.url, tags: [], source: "生图工作台", data: { dataUrl: stored.url, storageKey: stored.storageKey, width: stored.width, height: stored.height, bytes: stored.bytes, mimeType: stored.mimeType }, metadata: { source: "image-page", prompt } });
            if (isCurrentUserSession(token, userId)) message.success("已加入我的素材");
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "加入我的素材失败"));
        }
    };

    const syncImage = async (image: GeneratedImage, index: number) => {
        if (!isCurrentUserSession(token, userId) || image.storageKey?.startsWith("server:") || syncingImageIds.includes(image.id)) return null;
        setSyncingImageIds((ids) => Array.from(new Set([...ids, image.id])));
        const hideLoading = message.loading("正在同步图片到云端存储...", 0);
        try {
            const uploaded = await uploadRemoteImageToServer(image.dataUrl, "image-" + (index + 1) + "." + imageExtension(image.mimeType || image.dataUrl));
            assertHistorySession();
            return { ...image, dataUrl: uploaded.url, storageKey: uploaded.storageKey, width: uploaded.width || image.width, height: uploaded.height || image.height, bytes: uploaded.bytes || image.bytes, mimeType: uploaded.mimeType || image.mimeType };
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "图片同步失败"));
            return null;
        } finally {
            hideLoading();
            if (isCurrentUserSession(token, userId)) setSyncingImageIds((ids) => ids.filter((id) => id !== image.id));
        }
    };

    const syncResultImage = async (resultId: string, image: GeneratedImage, index: number) => {
        const synced = await syncImage(image, index);
        if (!synced || !isCurrentUserSession(token, userId)) return;
        try {
            const log = logsRef.current.find((item) => item.images.some((entry) => entry.id === image.id));
            if (log) await saveLog({ ...log, images: log.images.map((item) => item.id === image.id ? synced : item) }, true);
            assertHistorySession();
            setResults((value) => updateResult(value, resultId, { image: synced }));
            message.success("图片已同步到云端存储");
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "图片记录保存失败"));
        }
    };

    const syncLogImage = async (log: GenerationLog, image: GeneratedImage, index: number) => {
        const synced = await syncImage(image, index);
        if (!synced || !isCurrentUserSession(token, userId)) return;
        try {
            await saveLog({ ...log, images: log.images.map((item) => item.id === image.id ? synced : item) }, true);
            if (previewLog?.id === log.id) setPreviewLog(logsRef.current.find((item) => item.id === log.id) || null);
            message.success("图片已同步到云端存储");
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "图片记录保存失败"));
        }
    };

    const insertPickedAsset = async (payload: InsertAssetPayload) => {
        assertHistorySession();
        if (payload.kind === "text") {
            setPrompt(payload.content);
        } else if (payload.kind === "image") {
            const resolvedUrl = await resolveImageSource(payload.storageKey, payload.dataUrl);
            assertHistorySession();
            const safeUrl = resolvedUrl || "";
            const reference =
                payload.storageKey || payload.source === "asset" || payload.source === "library"
                    ? {
                          id: nanoid(),
                          name: payload.title,
                          type: payload.mimeType || "image/png",
                          dataUrl: safeUrl,
                          storageKey: payload.storageKey,
                          source: payload.source === "library" ? "library" : "asset",
                          assetId: payload.assetId,
                          temporary: false,
                      }
                    : (() => null)();
            if (reference) {
                if (!reference.dataUrl) {
                    message.error("引入素材失败：图片数据为空");
                    return;
                }
                setReferences((value) => [...value, reference]);
            } else {
                const stored = await uploadImage(payload.dataUrl);
                assertHistorySession();
                setReferences((value) => [
                    ...value,
                    { id: nanoid(), name: payload.title, type: stored.mimeType, dataUrl: stored.url, storageKey: stored.storageKey, source: payload.source === "library" ? "library" : "upload", temporary: payload.source !== "library" },
                ]);
            }
        } else {
            message.warning("视频素材不能作为生图参考图");
        }
        setAssetPickerOpen(false);
    };

    const createSession = () => {
        setPrompt("");
        setReferences([]);
        setResults((value) => value.filter((item) => item.status === "pending"));
        setSelectedLogIds([]);
        setPreviewLog(null);
    };

    const deleteBackendImageTasks = async (items: GenerationLog[]) => {
        assertHistorySession();
        const tasks = Array.from(
            new Map(
                items.flatMap((item) => {
                    const taskId = item.task?.parent_task_id || item.task?.id;
                    return item.task && taskId && !isClientImageTaskId(taskId) ? [[taskId, { task: { ...item.task, id: taskId }, config: { ...imageTaskConfig(), ...item.config } }] as const] : [];
                }),
            ).values(),
        );
        await Promise.all(tasks.map(({ config, task }) => deleteCanvasImageTask(config, task)));
    };


    const deleteSelectedLogs = async () => {
        try {
            await deleteHistoryLogs(selectedLogIds);
            setSelectedLogIds([]);
            setDeleteConfirmOpen(false);
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "删除生成记录失败"));
        }
    };

    const confirmHistoryAction = async (options: Parameters<typeof modal.confirm>[0]) => {
        assertHistorySession();
        const confirmation = modal.confirm(options);
        historyConfirmationsRef.current.add(confirmation);
        onHistoryDraftChange("history-confirmation", true);
        try {
            await confirmation;
        } finally {
            historyConfirmationsRef.current.delete(confirmation);
            if (isCurrentUserSession(token, userId)) onHistoryDraftChange("history-confirmation", historyConfirmationsRef.current.size > 0);
        }
    };

    const deleteLog = async (log: GenerationLog) => {
        await confirmHistoryAction({
            title: "删除生成结果", content: "确定删除这条生成结果吗？", okText: "删除", cancelText: "取消", okButtonProps: { danger: true },
            onOk: async () => {
                try {
                    await deleteHistoryLogs([log.id]);
                } catch (error) {
                    if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "删除生成记录失败"));
                    throw error;
                }
            },
        });
    };

    const assertHistorySession = () => {
        if (!isCurrentUserSession(token, userId)) throw new Error("登录状态已变化，请重新打开生成记录");
    };

    const serializeHistoryMutation = <T,>(operation: () => Promise<T>): Promise<T> => {
        const result = saveLogChainRef.current.then(async () => {
            assertHistorySession();
            try {
                return await operation();
            } catch (error) {
                if (isBusinessConflict(error) && isCurrentUserSession(token, userId)) {
                    historyNeedsRefreshRef.current = true;
                    setHistoryUpdateAvailable(true);
                    throw new Error("生成历史已更新或缺少版本，请点击「刷新历史」后重试；当前草稿已保留。", { cause: error });
                }
                throw error;
            }
        });
        saveLogChainRef.current = result.then(() => undefined, () => undefined);
        return result;
    };

    const commitImageHistory = async (nextLogs: GenerationLog[], nextCategories = categoriesRef.current, revision = historyRevisionRef.current) => {
        assertHistorySession();
        historyRevisionRef.current = revision;
        logsRef.current = nextLogs;
        categoriesRef.current = nextCategories;
        setLogs(nextLogs);
        setCategories(nextCategories);
        setSelectedLogIds((ids) => ids.filter((id) => nextLogs.some((log) => log.id === id)));
        setPreviewLog((current) => current ? nextLogs.find((log) => log.id === current.id) || null : null);
        try {
            const cache = getUserLocalForage("image_generation_logs", userId);
            const categoryCache = getUserLocalForage("image_generation_categories", userId);
            const keepIds = new Set(nextLogs.map((log) => log.id));
            const keys = await cache.keys();
            assertHistorySession();
            await Promise.all([...nextLogs.map((log) => cache.setItem(log.id, serializeLog(log))), ...keys.filter((key) => !keepIds.has(key)).map((key) => cache.removeItem(key)), categoryCache.setItem(CATEGORY_STORE_KEY, nextCategories)]);
        } catch (error) {
            if (isCurrentUserSession(token, userId)) console.warn("生成历史本地缓存写入失败", error);
        }
        assertHistorySession();
    };

    const persistImageLogs = async (items: GenerationLog[]) => {
        const saved = await saveImageGenerationLogs(token, items.map(serializeLog), historyRevisionRef.current);
        assertHistorySession();
        if (items.some((log) => !saved.data.some((item) => item.id === log.id))) throw new Error("服务端未返回已保存的生成记录，请刷新历史确认");
        const committed = await Promise.all(saved.data.map(normalizeLog));
        assertHistorySession();
        const savedIds = new Set(committed.map((log) => log.id));
        await commitImageHistory(dedupeGenerationLogs([...committed, ...logsRef.current.filter((log) => !savedIds.has(log.id))]), categoriesRef.current, saved.revision);
    };

    const deleteHistoryLogs = (ids: string[]) => serializeHistoryMutation(async () => {
        const deletedLogs = logsRef.current.filter((log) => ids.includes(log.id));
        const nextLogs = logsRef.current.filter((log) => !ids.includes(log.id));
        const imageKeys = disposableLogStorageKeys(deletedLogs, nextLogs);
        const accountIds = Array.from(new Set(deletedLogs.flatMap((item) => [item.id, item.task?.id].filter((id): id is string => Boolean(id)))));
        if (!accountIds.length) throw new Error("生成记录已删除，请刷新历史");
        const saved = await deleteImageGenerationLogs(token, accountIds, historyRevisionRef.current);
        assertHistorySession();
        await commitImageHistory(nextLogs, categoriesRef.current, saved.revision);
        setResults((value) => value.filter((item) => !ids.includes(item.id) && !ids.includes(item.taskLogId || "")));
        try {
            await deleteBackendImageTasks(deletedLogs);
            assertHistorySession();
            await deleteStoredImages(imageKeys);
            assertHistorySession();
            setReferences((value) => value.filter((item) => !item.storageKey || !imageKeys.includes(item.storageKey)));
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.warning(`记录已删除，但文件或任务清理失败：${getErrorMessage(error, "请稍后重试")}`);
        }
        assertHistorySession();
    });

    const saveLog = (log: GenerationLog, existingOnly = false, parentId = log.id) => serializeHistoryMutation(async () => {
        const current = logsRef.current.find((item) => item.id === log.id);
        if (existingOnly && !logsRef.current.some((item) => item.id === parentId)) throw new Error("生成记录已删除");
        const nextLog = { ...log, categoryIds: current?.categoryIds || log.categoryIds };
        await persistImageLogs([nextLog]);
    });

    const loadAccountImageHistory = async (currentToken: string, currentUserId: string, mode: "initial" | "background" | "refresh" = "initial") => {
        try {
            return await serializeHistoryMutation(async () => {
                const [remoteHistory, remoteLogs] = await Promise.all([fetchUserImageHistory<{ categories?: GenerationCategory[] }>(currentToken), fetchImageGenerationLogs<GenerationLog>(currentToken)]);
                assertHistorySession();
                if (remoteHistory.revision !== remoteLogs.revision) {
                    historyNeedsRefreshRef.current = true;
                    setHistoryUpdateAvailable(true);
                    throw new Error("生成历史在读取期间发生变化，请点击「刷新历史」重新加载；当前草稿已保留。");
                }
                if (mode === "background" && remoteHistory.revision === historyRevisionRef.current) return undefined;
                if (mode !== "refresh" && (historyNeedsRefreshRef.current || historyIntentRef.current || Object.keys(historyDraftsRef.current).length > 0)) {
                    setHistoryUpdateAvailable(true);
                    return undefined;
                }
                const nextLogs = dedupeGenerationLogs(await Promise.all(remoteLogs.data.map(normalizeLog)));
                assertHistorySession();
                if (mode !== "refresh" && (historyNeedsRefreshRef.current || historyIntentRef.current || Object.keys(historyDraftsRef.current).length > 0)) {
                    setHistoryUpdateAvailable(true);
                    return undefined;
                }
                const previousLogs = logsRef.current;
                await commitImageHistory(nextLogs, remoteHistory.data?.categories || [], remoteHistory.revision);
                setResults((items) => items.filter((item) => item.unsavedLog || !previousLogs.some((log) => imageResultMatchesLog(item, log)) || nextLogs.some((log) => log.status === "生成中" && imageResultMatchesLog(item, log))));
                historyNeedsRefreshRef.current = false;
                setHistoryUpdateAvailable(false);
                if (mode === "refresh") {
                    historyDraftsRef.current = {};
                    setHistoryEditorVersion((version) => version + 1);
                    setSelectedLogIds([]);
                    setDeleteConfirmOpen(false);
                }
                return nextLogs;
            });
        } catch (error) {
            if (isCurrentUserSession(currentToken, currentUserId)) message.error(getErrorMessage(error, "读取生成记录失败"));
            return undefined;
        }
    };

    const refreshImageHistory = async () => {
        const refresh = async () => {
            assertHistorySession();
            setHistoryRefreshing(true);
            try {
                const items = await loadAccountImageHistory(token, userId, "refresh");
                if (!items) throw new Error("刷新失败，草稿仍已保留");
            } finally {
                if (isCurrentUserSession(token, userId)) setHistoryRefreshing(false);
            }
        };
        if (historyIntentRef.current || Object.keys(historyDraftsRef.current).length > 0) {
            await confirmHistoryAction({ title: "刷新生成历史", content: "刷新会丢弃尚未保存的分类编辑和历史选择，是否继续？生图提示词和参考图不会被清空。", okText: "丢弃并刷新", cancelText: "保留草稿", onOk: refresh });
        } else {
            await refresh().catch(() => undefined);
        }
    };


    const syncBackendImageTasks = async (baseLogs?: GenerationLog[], currentToken = token, currentUserId = userId) => {
        if (!isCurrentUserSession(currentToken, currentUserId)) return [];
        try {
            return await serializeHistoryMutation(async () => {
                const currentConfig = imageTaskConfig();
                const tasks = await listCanvasImageTasks(currentConfig, ["image-workbench", "workflow"]);
                assertHistorySession();
                const recoverableTasks = tasks.filter(isRecoverableImageTask);
                if (!recoverableTasks.length) return logsRef.current;
                const mergedLogs = mergeBackendImageTasks(logsRef.current, recoverableTasks, currentConfig);
                await persistImageLogs(mergedLogs);
                setResults((value) => mergePendingLogResults(value, mergedLogs));
                return mergedLogs;
            });
        } catch (error) {
            if (isCurrentUserSession(currentToken, currentUserId)) message.error(getErrorMessage(error, "读取图片任务失败"));
            return baseLogs || logsRef.current;
        }
    };

    const pollImageTaskLogsOnce = async (pendingLogs: GenerationLog[]) => {
        const ids = pendingLogs.map(imageLogTaskId).filter(Boolean);
        if (!ids.length) return;
        const pollingIds = pollingLogIdsRef.current;
        pendingLogs.forEach((log) => pollingIds.add(log.id));
        try {
            const tasks = await batchCanvasImageTaskStatus({ ...imageTaskConfig(), ...pendingLogs[0].config }, ids);
            assertHistorySession();
            const taskById = new Map(tasks.map((task) => [task.id, task]));
            await Promise.all(
                pendingLogs.map(async (log) => {
                    const task = taskById.get(imageLogTaskId(log));
                    if (!task) {
                        setResults((value) => updateResultByLogId(value, log.id, { taskNotice: "暂时未查询到图片任务，尚无法确认提交结果；已保留任务 ID，将继续查询，请勿重复提交。" }));
                        return;
                    }
                    if ((task.image_urls?.length || 0) > 1) {
                        const nextLogs = imageLogsFromTask(log, task);
                        await Promise.all(nextLogs.map((item) => saveLog(item, true, log.id)));
                        setResults((value) => value.filter((item) => !imageResultMatchesLog(item, nextLogs[0])));
                        return;
                    }

                    const nextLog = imageLogFromTask(log, task);
                    await saveLog(nextLog);
                    if (nextLog.status === "生成中") {
                        setResults((value) => updateResultByLogId(value, log.id, { task, progress: task.progress ?? log.task?.progress, taskNotice: undefined, unsavedLog: undefined, durationMs: nextLog.durationMs, lastPolledAt: nextLog.lastPolledAt }));
                    } else {
                        setResults((value) => value.filter((item) => !imageResultMatchesLog(item, nextLog)));
                    }
                }),
            );
        } catch (error) {
            if (isCurrentUserSession(token, userId)) {
                setResults((value) => pendingLogs.reduce((items, log) => updateResultByLogId(items, log.id, { taskNotice: `暂时无法确认图片任务状态，已保留当前进度，将继续查询：${getErrorMessage(error, "查询失败")}` }), value));
            }
        } finally {
            pendingLogs.forEach((log) => pollingIds.delete(log.id));
        }
    };

    const createCategory = async (name: string) => {
        const trimmedName = name.trim();
        if (!trimmedName) { message.error("请输入分类名称"); return null; }
        try {
            return await serializeHistoryMutation(async () => {
                const currentCategories = categoriesRef.current;
                const existing = currentCategories.find((item) => item.name === trimmedName);
                if (existing) return existing;
                const nextCategory = { id: nanoid(), name: trimmedName, createdAt: Date.now() };
                const nextCategories = [...currentCategories, nextCategory];
                const saved = await syncUserImageHistory(token, { logs: [], categories: nextCategories }, historyRevisionRef.current);
                assertHistorySession();
                await commitImageHistory(logsRef.current, saved.data.categories, saved.revision);
                return saved.data.categories.find((item) => item.id === nextCategory.id) || null;
            });
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "创建分类失败"));
            return null;
        }
    };

    const renameCategory = async (category: GenerationCategory, name: string) => {
        const trimmedName = name.trim();
        if (!trimmedName) { message.error("请输入分类名称"); return false; }
        try {
            await serializeHistoryMutation(async () => {
                const currentCategories = categoriesRef.current;
                if (!currentCategories.some((item) => item.id === category.id)) throw new Error("分类已删除");
                const nextCategories = currentCategories.map((item) => item.id === category.id ? { ...item, name: trimmedName } : item);
                const saved = await syncUserImageHistory(token, { logs: [], categories: nextCategories }, historyRevisionRef.current);
                assertHistorySession();
                await commitImageHistory(logsRef.current, saved.data.categories, saved.revision);
            });
            message.success("已重命名分类");
            return true;
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "重命名分类失败"));
            return false;
        }
    };

    const deleteCategory = async (category: GenerationCategory) => {
        await confirmHistoryAction({
            title: "删除分类",
            content: `确定删除分类「${category.name}」吗？分类内的生成结果会移至未分类。`,
            okText: "删除",
            cancelText: "取消",
            okButtonProps: { danger: true },
            onOk: async () => {
                try {
                    await serializeHistoryMutation(async () => {
                        const currentLogs = logsRef.current;
                        if (!categoriesRef.current.some((item) => item.id === category.id)) throw new Error("分类已删除，请刷新历史");
                        const nextCategories = categoriesRef.current.filter((item) => item.id !== category.id);
                        const changedLogs = currentLogs.filter((log) => log.categoryIds.includes(category.id)).map((log) => ({ ...log, categoryIds: log.categoryIds.filter((id) => id !== category.id) }));
                        if (changedLogs.length) await persistImageLogs(changedLogs);
                        const saved = await syncUserImageHistory(token, { logs: [], categories: nextCategories }, historyRevisionRef.current);
                        assertHistorySession();
                        await commitImageHistory(logsRef.current, saved.data.categories, saved.revision);
                    });
                    message.success("已删除分类");
                } catch (error) {
                    if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "删除分类失败"));
                    throw error;
                }
            },
        });
    };

    const updateLogCategories = async (log: GenerationLog, categoryIds: string[] | ((ids: string[]) => string[])) => {
        try {
            await serializeHistoryMutation(async () => {
                const current = logsRef.current.find((item) => item.id === log.id);
                if (!current) throw new Error("生成记录已删除");
                const nextLog = { ...current, categoryIds: typeof categoryIds === "function" ? categoryIds(current.categoryIds) : categoryIds };
                await persistImageLogs([nextLog]);
            });
            message.success("已更新分类");
            return true;
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "更新分类失败"));
            return false;
        }
    };


    const previewGenerationLog = async (log: GenerationLog) => {
        setPreviewLog(log);
        setPrompt(log.prompt);
        setReferences(log.references || []);
        const nextModel = log.config.imageModel || log.model;
        const nextChannelId = resolveImageChannelId(effectiveConfig, nextModel, imageTaskChannelId(log.task), log.config.imageChannelId, log.config.activeChannelId);
        if (nextModel) updateConfig("imageModel", nextModel);
        if (nextChannelId) {
            updateConfig("imageChannelId", nextChannelId);
            updateConfig("activeChannelId", nextChannelId);
        }
        if (log.config.quality) updateConfig("quality", log.config.quality);
        if (log.config.size) updateConfig("size", log.config.size);
        if (log.config.count) updateConfig("count", log.config.count);
        if (log.config.apiMode) updateConfig("apiMode", log.config.apiMode);
    };

    useEffect(() => {
        const id = new URLSearchParams(window.location.search).get("id")?.trim() || "";
        if (!id || openedQueryIdRef.current === id) return;
        const log = logs.find((item) => item.id === id);
        if (!log) return;
        openedQueryIdRef.current = id;
        void previewGenerationLog(log);
    }, [logs]);

    const copyPrompt = async (text: string) => {
        await navigator.clipboard.writeText(text);
        message.success("提示词已复制");
    };

    const buildRequestSnapshot = ({
        promptText = prompt,
        referenceItems = references,
        taskCount = generationCount,
        configOverride,
    }: { promptText?: string; referenceItems?: ReferenceImage[]; taskCount?: number; configOverride?: Partial<GenerationLogConfig> } = {}) => {
        if (!token) {
            useUserStore.getState().requestLogin();
            return null;
        }
        const text = normalizeSubmittedText(promptText).trim();
        if (!text) {
            message.error("请输入生图提示词");
            return null;
        }
        const baseConfig = { ...effectiveConfig, ...configOverride };
        const requestModel = configOverride?.imageModel || configOverride?.model || model;
        const requestChannelId = resolveImageChannelId(baseConfig, requestModel, configOverride?.imageChannelId, configOverride?.activeChannelId, baseConfig.imageChannelId, baseConfig.activeChannelId);
        if (!isAiConfigReady(baseConfig, requestModel, "image")) {
            message.warning("请先完成配置");
            openUserSettings("models", true);
            return null;
        }
        const requestConfig = { ...baseConfig, model: requestModel, imageModel: requestModel, activeChannelId: requestChannelId, imageChannelId: requestChannelId, count: "1" };
        return {
            text,
            requestConfig,
            displayConfig: buildGenerationLogConfig({ ...requestConfig, count: String(taskCount) }),
            references: [...referenceItems],
        };
    };


    const retryResult = (result: GenerationResult) => {
        if (!isCurrentUserSession(token, userId)) return;
        if (result.unsavedLog) {
            void saveLog(result.unsavedLog).then(() => {
                if (!isCurrentUserSession(token, userId)) return;
                setResults((value) => value.filter((item) => item.id !== result.id));
                message.success("生成记录已保存");
            }).catch((error) => {
                if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "生成记录保存失败"));
            });
            return;
        }
        const retryChannelId = imageTaskChannelId(result.task);
        const snapshot = buildRequestSnapshot({
            promptText: result.prompt,
            referenceItems: result.references,
            taskCount: 1,
            configOverride: { ...result.config, ...(retryChannelId ? { imageChannelId: retryChannelId, activeChannelId: retryChannelId } : {}) },
        });
        if (!snapshot) return;
        setResults((value) => value.filter((item) => item.id !== result.id));
        void submitGenerationBatch(snapshot);
    };

    const handleWorkflowTaskStarted = (task: WorkflowExternalTaskStart) => {
        if (!isCurrentUserSession(token, userId)) return;
        if (usesBackendImageTasks(effectiveConfig)) {
            setResultViewMode("all");
            setActiveResultCategoryId(null);
            return;
        }
        const configSnapshot = buildGenerationLogConfig({
            ...effectiveConfig,
            ...task.config,
            model: task.model,
            imageModel: task.model,
            apiMode: task.apiMode,
            count: String(task.count),
        });
        const pendingItems: GenerationResult[] = Array.from({ length: task.count }, (_, index) => ({
            id: createWorkflowResultId(task.taskId, index),
            status: "pending",
            createdAt: task.startedAt,
            prompt: task.prompt,
            model: task.model,
            config: configSnapshot,
            references: task.references || [],
            workflowId: task.workflowId,
            workflowName: task.workflowName,
            workflowInputs: task.inputs,
            workflowTaskId: task.taskId,
        }));
        setResultViewMode("all");
        setActiveResultCategoryId(null);
        setResults((value) => [...pendingItems, ...value]);
        setNow(Date.now());
    };

    const handleWorkflowTaskSuccess = (task: WorkflowExternalTaskSuccess) => {
        if (!isCurrentUserSession(token, userId)) return;
        setResultViewMode("all");
        setActiveResultCategoryId(null);
        void loadAccountImageHistory(token, userId).then((items) => {
            if (items && isCurrentUserSession(token, userId)) setResults((value) => value.filter((item) => item.workflowTaskId !== task.taskId));
        });
    };

    const handleWorkflowTaskFailure = (task: WorkflowExternalTaskFailure) => {
        if (!isCurrentUserSession(token, userId)) return;
        setResults((value) =>
            value.map((item) =>
                item.workflowTaskId === task.taskId
                    ? {
                          ...item,
                          status: "failed",
                          error: task.error,
                          durationMs: task.durationMs,
                      }
                    : item,
            ),
        );
    };

    return (
        <div className="flex h-full min-h-0 flex-col overflow-hidden bg-[var(--workspace-page)] text-[var(--workspace-ink)]">
            <div className="flex shrink-0 items-center justify-between gap-3 border-b border-[var(--workspace-border)] px-3 py-2 text-xs" role="status">
                <span>{historyUpdateAvailable ? "生成历史已更新。当前分类草稿已保留，刷新后再提交。" : "图片生成历史"}</span>
                <Button size="small" icon={<RotateCcw className="size-3.5" />} loading={historyRefreshing} disabled={!token || !userId} onClick={() => void refreshImageHistory()}>刷新历史</Button>
            </div>
            <main className={`${workbenchLayout === "side" ? "grid grid-cols-1 overflow-y-auto lg:grid-cols-[420px_minmax(0,1fr)] lg:overflow-hidden" : "relative flex flex-col overflow-hidden"} min-h-0 flex-1 gap-3 p-3`}>
                {workbenchLayout === "side" ? (
                    <>
                        <WorkbenchPanel
                            layout="side"
                            currentLayout={workbenchLayout}
                            prompt={prompt}
                            references={references}
                            config={effectiveConfig}
                            model={model}
                            canGenerate={canGenerate}
                            pendingCount={pendingCount}
                            updateConfig={updateConfig}
                            onLayoutChange={setWorkbenchLayout}
                            onPromptChange={setPrompt}
                            onOpenPromptLibrary={() => setPromptDialogOpen(true)}
                            onOpenAssetPicker={() => setAssetPickerOpen(true)}
                            onPastePrompt={() => void pastePromptFromClipboard()}
                            onClearPrompt={clearPrompt}
                            onPasteReferences={() => void addReferencesFromClipboard()}
                            onUploadReferences={() => fileInputRef.current?.click()}
                            onRemoveReference={(id) => void removeReference(id)}
                            onGenerate={() => void generate()}
                            uploadingCount={uploadingCount}
                        />
                        <ResultsPanel
                            key={`${userId}:${sessionId}:${sessionVersion}:${historyEditorVersion}`}
                            onHistoryDraftChange={onHistoryDraftChange}
                            results={results}
                            logs={logs}
                            categories={categories}
                            resultViewMode={resultViewMode}
                            activeCategoryId={activeResultCategoryId}
                            pendingCount={pendingCount}
                            now={now}
                            selectedLogIds={selectedLogIds}
                            activeLogId={previewLog?.id}
                            onSelectedLogIdsChange={setSelectedLogIds}
                            onCreateSession={createSession}
                            onResultViewModeChange={setResultViewMode}
                            onActiveCategoryChange={setActiveResultCategoryId}
                            onCreateCategory={createCategory}
                            onRenameCategory={renameCategory}
                            onDeleteCategory={deleteCategory}
                            onToggleLogCategory={(log, categoryId) => updateLogCategories(log, (ids) => ids.includes(categoryId) ? ids.filter((id) => id !== categoryId) : [...ids, categoryId])}
                            onClearLogCategories={(log) => updateLogCategories(log, [])}
                            onDeleteSelected={() => setDeleteConfirmOpen(true)}
                            onDeleteLog={deleteLog}
                            onPreviewLog={(log) => void previewGenerationLog(log)}
                            onRetryLog={(log) => void retryLog(log)}
                            onCopyPrompt={copyPrompt}
                            onEdit={addResultToReferences}
                            onMention={addLogImagesToReferences}
                            onDownload={downloadImage}
                            onSaveAsset={saveResultToAssets}
                            syncingImageIds={syncingImageIds}
                            onSyncResult={syncResultImage}
                            onSyncLog={syncLogImage}
                            onRetry={retryResult}
                        />
                    </>
                ) : (
                    <>
                        <ResultsPanel
                            key={`${userId}:${sessionId}:${sessionVersion}:${historyEditorVersion}`}
                            onHistoryDraftChange={onHistoryDraftChange}
                            className="min-h-0 flex-1 overflow-y-auto"
                            results={results}
                            logs={logs}
                            categories={categories}
                            resultViewMode={resultViewMode}
                            activeCategoryId={activeResultCategoryId}
                            pendingCount={pendingCount}
                            now={now}
                            selectedLogIds={selectedLogIds}
                            activeLogId={previewLog?.id}
                            onSelectedLogIdsChange={setSelectedLogIds}
                            onCreateSession={createSession}
                            onResultViewModeChange={setResultViewMode}
                            onActiveCategoryChange={setActiveResultCategoryId}
                            onCreateCategory={createCategory}
                            onRenameCategory={renameCategory}
                            onDeleteCategory={deleteCategory}
                            onToggleLogCategory={(log, categoryId) => updateLogCategories(log, (ids) => ids.includes(categoryId) ? ids.filter((id) => id !== categoryId) : [...ids, categoryId])}
                            onClearLogCategories={(log) => updateLogCategories(log, [])}
                            onDeleteSelected={() => setDeleteConfirmOpen(true)}
                            onDeleteLog={deleteLog}
                            onPreviewLog={(log) => void previewGenerationLog(log)}
                            onRetryLog={(log) => void retryLog(log)}
                            onCopyPrompt={copyPrompt}
                            onEdit={addResultToReferences}
                            onMention={addLogImagesToReferences}
                            onDownload={downloadImage}
                            onSaveAsset={saveResultToAssets}
                            syncingImageIds={syncingImageIds}
                            onSyncResult={syncResultImage}
                            onSyncLog={syncLogImage}
                            onRetry={retryResult}
                        />
                        <WorkbenchPanel
                            layout="bottom"
                            currentLayout={workbenchLayout}
                            prompt={prompt}
                            references={references}
                            config={effectiveConfig}
                            model={model}
                            canGenerate={canGenerate}
                            pendingCount={pendingCount}
                            updateConfig={updateConfig}
                            onLayoutChange={setWorkbenchLayout}
                            onPromptChange={setPrompt}
                            onOpenPromptLibrary={() => setPromptDialogOpen(true)}
                            onOpenAssetPicker={() => setAssetPickerOpen(true)}
                            onPastePrompt={() => void pastePromptFromClipboard()}
                            onClearPrompt={clearPrompt}
                            onPasteReferences={() => void addReferencesFromClipboard()}
                            onUploadReferences={() => fileInputRef.current?.click()}
                            onRemoveReference={(id) => void removeReference(id)}
                            onGenerate={() => void generate()}
                            uploadingCount={uploadingCount}
                        />
                    </>
                )}
            </main>
            <button
                ref={workflowButtonRef}
                type="button"
                className="fixed z-50 inline-flex touch-none select-none items-center gap-2 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-3 py-2 text-sm font-medium text-[var(--workspace-ink)] transition-colors hover:bg-[var(--workspace-hover)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)]"
                style={{
                    left: (typeof window === "undefined" ? defaultWorkflowButtonPosition() : clampWorkflowButtonPosition(workflowButtonPosition.x || workflowButtonPosition.y ? workflowButtonPosition : defaultWorkflowButtonPosition())).x,
                    top: (typeof window === "undefined" ? defaultWorkflowButtonPosition() : clampWorkflowButtonPosition(workflowButtonPosition.x || workflowButtonPosition.y ? workflowButtonPosition : defaultWorkflowButtonPosition())).y,
                }}
                onPointerDown={handleWorkflowButtonPointerDown}
                onPointerMove={handleWorkflowButtonPointerMove}
                onPointerUp={handleWorkflowButtonPointerUp}
                onClick={() => {
                    if (workflowButtonDragRef.current?.moved) {
                        workflowButtonDragRef.current = null;
                        return;
                    }
                    workflowButtonDragRef.current = null;
                    setWorkflowDrawerOpen(true);
                }}
            >
                <WandSparkles className="size-4" />
                工作流
            </button>
            <Drawer title="创作工作流" placement="right" size="min(1120px, 92vw)" open={workflowDrawerOpen} onClose={() => setWorkflowDrawerOpen(false)} styles={{ body: { padding: 0 } }} destroyOnHidden={false}>
                <CreativeWorkflowWorkspace
                    embedded
                    hideTaskList
                    onWorkflowTaskStarted={handleWorkflowTaskStarted}
                    onWorkflowTaskSuccess={handleWorkflowTaskSuccess}
                    onWorkflowTaskFailure={handleWorkflowTaskFailure}
                    onGenerationLogSaved={() => { void loadAccountImageHistory(token, userId); }}
                />
            </Drawer>
            <input
                ref={fileInputRef}
                type="file"
                accept="image/*"
                multiple
                className="hidden"
                onChange={(event) => {
                    void addReferences(event.target.files);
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

const quickQualityOptions = [
    { value: "auto", label: "自动" },
    { value: "high", label: "高" },
    { value: "medium", label: "中" },
    { value: "low", label: "低" },
];

function WorkbenchPanel({
    layout,
    currentLayout,
    prompt,
    references,
    config,
    model,
    canGenerate,
    pendingCount,
    updateConfig,
    onLayoutChange,
    onPromptChange,
    onOpenPromptLibrary,
    onOpenAssetPicker,
    onPastePrompt,
    onClearPrompt,
    onPasteReferences,
    onUploadReferences,
    onRemoveReference,
    onGenerate,
    uploadingCount,
}: {
    layout: WorkbenchLayout;
    currentLayout: WorkbenchLayout;
    prompt: string;
    references: ReferenceImage[];
    config: AiConfig;
    model: string;
    canGenerate: boolean;
    pendingCount: number;
    updateConfig: UpdateAiConfig;
    onLayoutChange: (layout: WorkbenchLayout) => void;
    onPromptChange: (value: string) => void;
    onOpenPromptLibrary: () => void;
    onOpenAssetPicker: () => void;
    onPastePrompt: () => void;
    onClearPrompt: () => void;
    onPasteReferences: () => void;
    onUploadReferences: () => void;
    onRemoveReference: (id: string) => void;
    onGenerate: () => void;
    uploadingCount: number;
}) {
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const [bottomSettingsCollapsed, setBottomSettingsCollapsed] = useState(true);

    if (layout === "bottom") {
        return (
            <div className="z-40 flex shrink-0 justify-center">
                <div className="pointer-events-auto max-h-[calc(100dvh-7rem)] w-full max-w-5xl overflow-y-auto rounded-2xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] p-3 text-[var(--workspace-ink)]">
                    <div className="flex flex-col gap-3">
                        <div className="grid gap-2 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-start">
                            <Input.TextArea
                                value={prompt}
                                onChange={(event) => onPromptChange(event.target.value)}
                                placeholder="描述你想生成的图片，可输入 @ 来指定参考图..."
                                autoSize={{ minRows: 2, maxRows: 4 }}
                                className="rounded-2xl"
                                onPressEnter={(event) => {
                                    if (!event.shiftKey && canGenerate) onGenerate();
                                }}
                            />
                            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">
                                <Button aria-label="清空输入" title="清空输入" icon={<Trash2 className="size-4" />} onClick={onClearPrompt} />
                                <Button aria-label="提示词库" title="提示词库" icon={<BookOpen className="size-4" />} onClick={onOpenPromptLibrary} />
                                <Button aria-label="我的素材" title="我的素材" icon={<FolderPlus className="size-4" />} onClick={onOpenAssetPicker} />
                                <Button
                                    title="参数配置"
                                    aria-label="参数配置"
                                    aria-expanded={!bottomSettingsCollapsed}
                                    className={`lg:hidden ${!bottomSettingsCollapsed ? "!bg-[var(--workspace-selected)] !text-[var(--workspace-ink)] !border-[var(--workspace-border)]" : ""}`}
                                    icon={<SlidersHorizontal className="size-4" />}
                                    onClick={() => setBottomSettingsCollapsed(!bottomSettingsCollapsed)}
                                />
                                <Button aria-label="切换到侧边工作台" title="切换到侧边工作台" icon={<PanelLeft className="size-4" />} onClick={() => onLayoutChange("side")} />
                                <Button type="primary" className="h-9 rounded-xl lg:!hidden font-medium px-4" icon={<Sparkles className="size-4" />} disabled={!canGenerate} onClick={onGenerate}>
                                    {pendingCount ? `${pendingCount} 生成中` : "开始创作"}
                                </Button>
                            </div>
                        </div>
                        <div className={`grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-[1.3fr_1.1fr_0.9fr_0.9fr_0.9fr_0.85fr_0.8fr_0.8fr_auto_auto] ${bottomSettingsCollapsed ? "hidden lg:grid" : "grid"}`}>
                            <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
                                模型
                                <ModelPicker
                                    config={config}
                                    value={model}
                                    capability="image"
                                    channelId={config.imageChannelId}
                                    onChange={(value, channelId) => {
                                        updateConfig("imageModel", value);
                                        if (channelId) updateConfig("imageChannelId", channelId);
                                    }}
                                    className="canvas-compact-control !h-11 !rounded-xl"
                                    onMissingConfig={() => openUserSettings("models", false)}
                                    fullWidth
                                />
                            </label>
                            <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
                                接口模式
                                <div className="flex h-11 items-center rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-2.5 ">
                                    <Segmented
                                        size="small"
                                        className="canvas-config-mode !rounded-md !p-0.5 w-full"
                                        value={config.apiMode}
                                        onChange={(value) => updateConfig("apiMode", value as "images" | "responses" | "chat")}
                                        options={[
                                            { value: "images", label: "images" },
                                            { value: "responses", label: "responses" },
                                            { value: "chat", label: "chat" },
                                        ]}
                                    />
                                </div>
                            </label>
                            <QuickSelect label="尺寸" value={config.size || "auto"} options={imageSizeOptions} onChange={(value) => updateConfig("size", value)} />
                            <QuickSelect label="质量" value={config.quality || "auto"} options={quickQualityOptions} onChange={(value) => updateConfig("quality", value)} />
                            <QuickNumber label="数量" value={config.count || "1"} min={1} max={10} onChange={(value) => updateConfig("count", value)} />
                            <ReferenceQuickActions references={references} onUploadReferences={onUploadReferences} />
                            <Button type="primary" className="h-11 min-w-28 rounded-xl hidden lg:inline-flex" icon={<Sparkles className="size-4" />} disabled={!canGenerate} onClick={onGenerate}>
                                {pendingCount ? `${pendingCount} 生成中` : "开始创作"}
                            </Button>
                        </div>
                        {references.length || uploadingCount > 0 ? <ReferenceStrip className="mt-3" references={references} compact onRemoveReference={onRemoveReference} uploadingCount={uploadingCount} /> : null}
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
                <section className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] ">
                    <div className="px-3 py-2">
                        <span className="font-medium text-sm">提示词</span>
                    </div>
                    <div className="border-t border-[var(--workspace-border)] p-3  space-y-2">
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
                            <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={onOpenAssetPicker}>
                                我的素材
                            </Button>
                        </div>
                        <Input.TextArea value={prompt} onChange={(event) => onPromptChange(event.target.value)} rows={6} placeholder="描述画面主体、风格、构图、光线和用途" />
                    </div>
                </section>

                <section className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] ">
                    <div className="flex items-center gap-2 px-3 py-2">
                        <span className="font-medium text-sm">参考图</span>
                        <Tag className="m-0 text-xs">{references.length}</Tag>
                    </div>
                    <div className="border-t border-[var(--workspace-border)] p-3  space-y-2">
                        <div className="flex flex-wrap gap-1">
                            <Button size="small" icon={<ClipboardPaste className="size-3.5" />} onClick={onPasteReferences}>
                                剪切板
                            </Button>
                            <Button size="small" icon={<Upload className="size-3.5" />} onClick={onUploadReferences}>
                                上传
                            </Button>
                            <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={onOpenAssetPicker}>
                                从素材库选择
                            </Button>
                        </div>
                        <ReferenceStrip references={references} onRemoveReference={onRemoveReference} uploadingCount={uploadingCount} />
                    </div>
                </section>

                <div className="space-y-3">
                    <GenerationSettings config={config} model={model} updateConfig={updateConfig} />
                </div>
            </div>
            <div className="shrink-0 border-t border-[var(--workspace-border)] p-4 ">
                <Button type="primary" size="large" block icon={<Sparkles className="size-4" />} disabled={!canGenerate} onClick={onGenerate}>
                    {pendingCount ? `继续提交（${pendingCount} 个生成中）` : "开始生成"}
                </Button>
            </div>
        </div>
    );
}

function WorkbenchHeader({ currentLayout, onLayoutChange, compact = false }: { currentLayout: WorkbenchLayout; onLayoutChange: (layout: WorkbenchLayout) => void; compact?: boolean }) {
    return (
        <div className="flex items-center justify-between gap-3">
            <div className="min-w-0">
                <h1 className={`${compact ? "text-base" : "text-lg"} font-semibold text-[var(--workspace-ink)] `}>生图工作台</h1>
            </div>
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

function ReferenceStrip({ references, compact = false, className = "", onRemoveReference, uploadingCount = 0 }: { references: ReferenceImage[]; compact?: boolean; className?: string; onRemoveReference: (id: string) => void; uploadingCount?: number }) {
    return (
        <div
            className={`hover-scrollbar hover-scrollbar-hint flex w-full min-w-0 max-w-full gap-2 overflow-x-scroll overflow-y-hidden rounded-lg border border-dashed border-[var(--workspace-border)] p-2 overscroll-x-contain  ${compact ? "min-h-14" : "min-h-24 pb-3"} ${className}`}
            onWheel={(event) => {
                if (event.currentTarget.scrollWidth <= event.currentTarget.clientWidth) return;
                event.preventDefault();
                event.currentTarget.scrollLeft += event.deltaY;
            }}
        >
            {references.map((item) => (
                <div key={item.id} className={`${compact ? "size-12" : "size-20"} group relative shrink-0 overflow-hidden rounded-md border border-[var(--workspace-border)] `}>
                    <ControlledPreviewImage thumbnail={160} src={item.dataUrl || undefined}
                    alt={item.name}
                    className="size-full object-cover cursor-pointer"
                    style={{ width: "100%", height: "100%", objectFit: "cover" }}
                    preview={{
                        mask: "点击预览",
                    }} />
                    <button type="button" className="absolute right-1 top-1 flex z-10 size-6 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] bg-[var(--workspace-surface)] text-[var(--workspace-ink)]" onClick={() => onRemoveReference(item.id)} aria-label="移除参考图">
                        <Trash2 className="size-3.5" />
                    </button>
                </div>
            ))}
            {Array.from({ length: uploadingCount }).map((_, i) => (
                <div key={`loading-${i}`} className={`${compact ? "size-12" : "size-20"} shrink-0 flex items-center justify-center rounded-md border border-[var(--workspace-border)]  bg-[var(--workspace-surface-muted)] `}>
                    <LoaderCircle className="size-5 animate-spin text-[var(--workspace-muted)]" />
                </div>
            ))}
            {!references.length && !uploadingCount ? <div className="flex min-w-full items-center justify-center text-sm text-[var(--workspace-muted)]">暂无参考图</div> : null}
        </div>
    );
}

function ReferenceQuickActions({ references, onUploadReferences }: { references: ReferenceImage[]; onUploadReferences: () => void }) {
    return (
        <div className="flex h-11 items-center gap-1 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-2 ">
            {references[0] ? <ControlledImage thumbnail={160} src={references[0].dataUrl || undefined} alt={references[0].name} className="size-7 rounded object-cover" /> : null}
            {references.length ? <span className="min-w-7 text-xs text-[var(--workspace-muted)]">{references.length} 张</span> : null}
            <Button aria-label="上传参考素材" size="small" type="text" icon={<Upload className="size-3.5" />} onClick={onUploadReferences} />
        </div>
    );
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

function QuickNumber({ label, value, min, max, disabled, onChange }: { label: string; value: string; min: number; max: number; disabled?: boolean; onChange: (value: string) => void }) {
    return (
        <label className="grid gap-1 text-xs text-[var(--workspace-muted)] ">
            {label}
            <input
                className="h-11 min-w-0 rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)] px-3 text-sm text-[var(--workspace-ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--workspace-ring)] disabled:opacity-50  "
                type="number"
                min={min}
                max={max}
                disabled={disabled}
                value={value}
                onChange={(event) => onChange(String(Math.max(min, Math.min(max, Number(event.target.value) || min))))}
            />
        </label>
    );
}

function settingsSummary(config: AiConfig, model: string) {
    return [model, imageSizeLabel(config.size || "auto"), imageQualityLabel(config.quality || "auto"), `${config.count || "1"} 张`].join(" · ");
}

function ResultsPanel({
    className = "",
    onHistoryDraftChange,
    results,
    logs,
    categories,
    resultViewMode,
    activeCategoryId,
    pendingCount,
    now,
    selectedLogIds,
    activeLogId,
    onSelectedLogIdsChange,
    onCreateSession,
    onResultViewModeChange,
    onActiveCategoryChange,
    onCreateCategory,
    onRenameCategory,
    onDeleteCategory,
    onToggleLogCategory,
    onClearLogCategories,
    onDeleteSelected,
    onDeleteLog,
    onPreviewLog,
    onRetryLog,
    onCopyPrompt,
    onEdit,
    onMention,
    onDownload,
    onSaveAsset,
    syncingImageIds,
    onSyncResult,
    onSyncLog,
    onRetry,
}: {
    className?: string;
    onHistoryDraftChange: (id: string, active: boolean) => void;
    results: GenerationResult[];
    logs: GenerationLog[];
    categories: GenerationCategory[];
    resultViewMode: ResultViewMode;
    activeCategoryId: string | null;
    pendingCount: number;
    now: number;
    selectedLogIds: string[];
    activeLogId?: string;
    onSelectedLogIdsChange: (ids: string[]) => void;
    onCreateSession: () => void;
    onResultViewModeChange: (mode: ResultViewMode) => void;
    onActiveCategoryChange: (id: string | null) => void;
    onCreateCategory: (name: string) => Promise<GenerationCategory | null>;
    onRenameCategory: (category: GenerationCategory, name: string) => Promise<boolean>;
    onDeleteCategory: (category: GenerationCategory) => void;
    onToggleLogCategory: (log: GenerationLog, categoryId: string) => Promise<boolean>;
    onClearLogCategories: (log: GenerationLog) => Promise<boolean>;
    onDeleteSelected: () => void;
    onDeleteLog: (log: GenerationLog) => void;
    onPreviewLog: (log: GenerationLog) => void;
    onRetryLog: (log: GenerationLog) => void;
    onCopyPrompt: (text: string) => void | Promise<void>;
    onEdit: (image: GeneratedImage, index: number) => void;
    onMention: (log: GenerationLog, image: GeneratedImage, index: number) => void;
    onDownload: (image: GeneratedImage, index: number) => void;
    onSaveAsset: (image: GeneratedImage, index: number) => void;
    syncingImageIds: string[];
    onSyncResult: (resultId: string, image: GeneratedImage, index: number) => void;
    onSyncLog: (log: GenerationLog, image: GeneratedImage, index: number) => void;
    onRetry: (result: GenerationResult) => void;
}) {
    const { message } = App.useApp();
    const [creatingCategory, setCreatingCategory] = useState(false);
    const [categoryName, setCategoryName] = useState("");
    useEffect(() => {
        onHistoryDraftChange("new-category", creatingCategory || Boolean(categoryName));
        return () => onHistoryDraftChange("new-category", false);
    }, [creatingCategory, categoryName, onHistoryDraftChange]);
    const liveImageIds = new Set(results.map((result) => result.image?.id).filter((id): id is string => Boolean(id)));
    const liveLogIds = new Set(results.flatMap(imageResultIdentityKeys));
    const baseVisibleLogs = logs.filter((log) => !imageLogIdentityKeys(log).some((key) => liveLogIds.has(key)) && !log.images.some((image) => liveImageIds.has(image.id)));
    const categoryGroups = categories.map((category) => ({ category, logs: baseVisibleLogs.filter((log) => log.categoryIds.includes(category.id)) }));
    const activeCategory = activeCategoryId ? categories.find((category) => category.id === activeCategoryId) : null;
    const visibleLogs = resultViewMode === "category" ? (activeCategoryId ? baseVisibleLogs.filter((log) => log.categoryIds.includes(activeCategoryId)) : baseVisibleLogs.filter((log) => !log.categoryIds.length)) : baseVisibleLogs;
    const totalCount = results.length + (resultViewMode === "category" ? (activeCategoryId ? visibleLogs.length : categories.length + visibleLogs.length) : visibleLogs.length);
    const shouldShowGrid = totalCount > 0;
    const allVisibleLogsSelected = Boolean(visibleLogs.length) && visibleLogs.every((log) => selectedLogIds.includes(log.id));
    const toggleVisibleLogs = () => onSelectedLogIdsChange(allVisibleLogsSelected ? selectedLogIds.filter((id) => !visibleLogs.some((log) => log.id === id)) : Array.from(new Set([...selectedLogIds, ...visibleLogs.map((log) => log.id)])));
    const createCategory = async () => {
        const name = categoryName.trim();
        if (!name) {
            message.error("请输入分类名称");
            return;
        }
        const category = await onCreateCategory(name);
        if (!category) return;
        setCategoryName("");
        setCreatingCategory(false);
    };

    useEffect(() => {
        if (activeCategoryId && !categories.some((category) => category.id === activeCategoryId)) onActiveCategoryChange(null);
    }, [activeCategoryId, categories, onActiveCategoryChange]);

    return (
        <div className={`thin-scrollbar rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] p-4 shadow-sm  lg:min-h-0 lg:overflow-y-auto lg:p-5 ${className}`}>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                <div className="flex min-w-0 items-center gap-2">
                    <History className="size-4 text-[var(--workspace-muted)]" />
                    <h2 className="truncate text-base font-semibold">{activeCategory ? activeCategory.name : "全部结果"}</h2>
                    <Tag className="m-0">{totalCount}</Tag>
                    {pendingCount ? <Tag className="m-0 px-2 py-1">{pendingCount} 个生成中</Tag> : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    {activeCategory ? (
                        <Button size="small" onClick={() => onActiveCategoryChange(null)}>
                            返回分类
                        </Button>
                    ) : null}
                    <div className="flex shrink-0 rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] p-1  ">
                        <Button
                            size="small"
                            type={resultViewMode === "all" ? "primary" : "text"}
                            onClick={() => {
                                onActiveCategoryChange(null);
                                onResultViewModeChange("all");
                            }}
                        >
                            全部展示
                        </Button>
                        <Button size="small" type={resultViewMode === "category" ? "primary" : "text"} onClick={() => onResultViewModeChange("category")}>
                            分类展示
                        </Button>
                    </div>
                    <Button size="small" icon={<Plus className="size-3.5" />} onClick={resultViewMode === "category" ? () => setCreatingCategory(true) : onCreateSession}>
                        {resultViewMode === "category" ? "新建分类" : "新建"}
                    </Button>
                    <Button size="small" icon={<CheckSquare className="size-3.5" />} disabled={!visibleLogs.length} onClick={toggleVisibleLogs}>
                        {allVisibleLogsSelected ? "取消" : "全选"}
                    </Button>
                    <Button size="small" danger icon={<Trash2 className="size-3.5" />} disabled={!selectedLogIds.length} onClick={onDeleteSelected}>
                        删除
                    </Button>
                </div>
            </div>
            {shouldShowGrid ? (
                <div className="grid gap-3 sm:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
                    {results.map((result, index) =>
                        result.status === "success" && result.image ? (
                            <ResultImageCard
                                key={result.id}
                                result={result}
                                image={result.image}
                                index={index}
                                onCopyPrompt={onCopyPrompt}
                                onEdit={onEdit}
                                onDownload={onDownload}
                                onSaveAsset={onSaveAsset}
                                syncing={syncingImageIds.includes(result.image.id)}
                                onSync={(image) => onSyncResult(result.id, image, index)}
                            />
                        ) : result.status === "failed" ? (
                            <FailedImageCard key={result.id} result={result} error={result.error || "生成失败"} onCopyPrompt={onCopyPrompt} onRetry={() => onRetry(result)} />
                        ) : (
                            <PendingImageCard key={result.id} result={result} now={now} onCopyPrompt={onCopyPrompt} />
                        ),
                    )}
                    {resultViewMode === "category" ? (
                        <>
                            {!activeCategoryId
                                ? categoryGroups.map(({ category, logs: categoryLogs }) => (
                                      <CategoryCard key={category.id} category={category} logs={categoryLogs} onRename={onRenameCategory} onDelete={onDeleteCategory} onOpen={() => onActiveCategoryChange(category.id)} onHistoryDraftChange={onHistoryDraftChange} />
                                  ))
                                : null}
                        </>
                    ) : null}
                    {visibleLogs.map((log, index) => (
                        <HistoryLogCard
                            key={log.id}
                            log={log}
                            onHistoryDraftChange={onHistoryDraftChange}
                            categories={categories}
                            index={index}
                            selected={selectedLogIds.includes(log.id)}
                            active={activeLogId === log.id}
                            onSelectedChange={(checked) => onSelectedLogIdsChange(checked ? [...selectedLogIds, log.id] : selectedLogIds.filter((id) => id !== log.id))}
                            onDelete={() => onDeleteLog(log)}
                            onToggleCategory={(categoryId) => onToggleLogCategory(log, categoryId)}
                            onClearCategories={() => onClearLogCategories(log)}
                            onCreateCategory={onCreateCategory}
                            onPreview={() => onPreviewLog(log)}
                            onRetry={() => onRetryLog(log)}
                            onCopyPrompt={onCopyPrompt}
                            onEdit={onEdit}
                            onMention={onMention}
                            onDownload={onDownload}
                            onSaveAsset={onSaveAsset}
                            syncing={syncingImageIds.includes(log.images.find((image) => Boolean(image.dataUrl))?.id || "")}
                            onSync={(image) => onSyncLog(log, image, index)}
                        />
                    ))}
                </div>
            ) : (
                <div className="flex min-h-[320px] flex-col items-center justify-center rounded-lg border border-dashed border-[var(--workspace-border)] text-center  lg:min-h-[560px]">
                    <ImagePlus className="mb-4 size-11 text-[var(--workspace-muted)]" />
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="还没有生成图片" />
                </div>
            )}
            <Modal title="新建分类" open={creatingCategory} onCancel={() => setCreatingCategory(false)} onOk={() => void createCategory()} okText="创建" cancelText="取消" destroyOnHidden>
                <Input value={categoryName} autoFocus placeholder="输入分类名称" onChange={(event) => setCategoryName(event.target.value)} onPressEnter={() => void createCategory()} />
            </Modal>
        </div>
    );
}

function CategoryCard({
    category,
    logs,
    onRename,
    onDelete,
    onOpen,
    onHistoryDraftChange,
}: {
    category: GenerationCategory;
    logs: GenerationLog[];
    onRename: (category: GenerationCategory, name: string) => Promise<boolean>;
    onDelete: (category: GenerationCategory) => void;
    onOpen: () => void;
    onHistoryDraftChange: (id: string, active: boolean) => void;
}) {
    const [editing, setEditing] = useState(false);
    const [name, setName] = useState(category.name);
    const renamingRef = useRef(false);
    const images = logs.flatMap((log) => log.images).slice(0, 6);

    useEffect(() => {
        if (!editing) setName(category.name);
    }, [category.name, editing]);

    useEffect(() => {
        const id = `rename-category:${category.id}`;
        onHistoryDraftChange(id, editing);
        return () => onHistoryDraftChange(id, false);
    }, [category.id, editing, onHistoryDraftChange]);

    const saveName = async () => {
        const value = name.trim();
        if (!value || renamingRef.current) return;
        renamingRef.current = true;
        try {
            if (await onRename(category, value)) setEditing(false);
        } finally {
            renamingRef.current = false;
        }
    };

    return (
        <div className="group relative min-h-[360px] overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)]   sm:min-h-[420px]">
            <button type="button" className="absolute inset-0 z-0 text-left" onClick={onOpen} aria-label={`打开分类 ${category.name}`} />
            <div className="pointer-events-none absolute inset-0 overflow-hidden">
                {images.length ? (
                    <>
                        {images.map((image, index) => (
                            <ControlledImage thumbnail={160} key={`${image.id}-${index}`}
                            src={image.dataUrl}
                            alt=""
                            className={`${images.length === 1 ? "inset-0 size-full rounded-none border-0" : "h-[92%] w-[86%] rounded-lg border border-[var(--workspace-border)] "} absolute object-cover shadow-sm `}
                            style={{
                                left: images.length === 1 ? 0 : `${3 + index * 4}%`,
                                top: images.length === 1 ? 0 : `${4 + index * 3}%`,
                                transform: images.length === 1 ? "none" : `rotate(${(index - 2) * 4}deg)`,
                                zIndex: index + 1,
                            }} />
                        ))}
                    </>
                ) : (
                    <div className="flex size-full items-center justify-center text-sm text-[var(--workspace-muted)]">暂无图片</div>
                )}
            </div>
            <div className="absolute inset-x-0 bottom-0 z-10 bg-[var(--workspace-surface)] p-3 pt-10 text-[var(--workspace-ink)]">
                {editing ? <div className="space-y-2"><Input value={name} autoFocus onChange={(event) => setName(event.target.value)} onPressEnter={saveName} /><div className="flex gap-2"><Button size="small" type="primary" onClick={() => void saveName()}>保存</Button><Button size="small" onClick={() => setEditing(false)}>取消</Button></div></div> : <div className="truncate text-sm font-semibold">{category.name}</div>}
            </div>
            <div className="absolute right-1.5 top-1.5 z-10 flex gap-1">
                <Tag className="m-0 text-[10px]">{logs.length} 条</Tag>
                <Tag className="m-0 text-[10px]">{images.length} 图</Tag>
            </div>
            <div className="absolute bottom-2 right-2 z-20 flex gap-1">
                <Button aria-label="改名" title="改名" size="small" icon={<PenLine className="size-3.5" />} onClick={() => setEditing(true)} />
                <Button aria-label="删除" title="删除" size="small" danger icon={<Trash2 className="size-3.5" />} onClick={() => onDelete(category)} />
            </div>
        </div>
    );
}

function GenerationSettings({ config, model, updateConfig }: { config: AiConfig; model: string; updateConfig: UpdateAiConfig }) {
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const theme = workspaceSettingsTheme;

    return (
        <div className="space-y-3">
            <section className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] ">
                <div className="px-3 py-2">
                    <span className="font-medium text-sm">模型</span>
                </div>
                <div className="border-t border-[var(--workspace-border)] p-3  space-y-2">
                    <ModelPicker
                        config={config}
                        value={model}
                        capability="image"
                        channelId={config.imageChannelId}
                        onChange={(value, channelId) => {
                            updateConfig("imageModel", value);
                            if (channelId) updateConfig("imageChannelId", channelId);
                        }}
                        fullWidth
                        onMissingConfig={() => openUserSettings("models", false)}
                    />
                    <div className="flex items-center justify-between gap-3 pt-1">
                        <div className="text-xs opacity-75">接口模式</div>
                        <Segmented
                            size="small"
                            className="canvas-config-mode !rounded-md !p-0.5"
                            value={config.apiMode}
                            onChange={(value) => updateConfig("apiMode", value as "images" | "responses" | "chat")}
                            options={[
                                { value: "images", label: "images" },
                                { value: "responses", label: "responses" },
                                { value: "chat", label: "chat" },
                            ]}
                        />
                    </div>
                </div>
            </section>
            <ImageSettingsPanel config={config} onConfigChange={(key, value) => updateConfig(key, value)} theme={theme} showTitle={false} className="space-y-3" maxCount={10} />
        </div>
    );
}

function ResultImageCard({
    result,
    image,
    index,
    onCopyPrompt,
    onEdit,
    onDownload,
    onSaveAsset,
    syncing,
    onSync,
}: {
    result: GenerationResult;
    image: GeneratedImage;
    index: number;
    onCopyPrompt: (text: string) => void | Promise<void>;
    onEdit: (image: GeneratedImage, index: number) => void;
    onDownload: (image: GeneratedImage, index: number) => void;
    onSaveAsset: (image: GeneratedImage, index: number) => void;
    syncing: boolean;
    onSync: (image: GeneratedImage) => void;
}) {
    return (
        <div className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] ">
            <div className="relative aspect-[4/3] bg-[var(--workspace-surface-muted)] ">
                <div className="absolute right-1.5 top-1.5 z-10 flex gap-1">
                    {!image.storageKey?.startsWith("server:") ? (
                        <Tag className="m-0 text-[10px]" color="gold">
                            临时URL
                        </Tag>
                    ) : null}
                    <Tag className="m-0 text-[10px]" color="blue">
                        新生成
                    </Tag>
                </div>
                <ReferenceThumbnailOverlay references={result.references} className="left-1.5 top-1.5" />
                <ControlledPreviewImage thumbnail={640} src={image.dataUrl} alt={`生成结果 ${index + 1}`} className="aspect-[4/3] object-cover" />
                <button type="button" aria-label="加入参考图" title="加入参考图" className="absolute bottom-1.5 left-1.5 z-10 flex size-8 items-center justify-center rounded-md bg-[var(--workspace-surface)] text-sm font-semibold text-[var(--workspace-ink)] shadow-sm" onClick={() => void onEdit(image, index)}>@</button>
            </div>
            <TaskInfo result={result} onCopyPrompt={onCopyPrompt} />
            <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-2 border-t border-[var(--workspace-border)] px-2.5 py-2 ">
                <div className="flex min-w-0 flex-wrap gap-x-1.5 gap-y-1 text-[10px] text-[var(--workspace-muted)] ">
                    <span>
                        {image.width}x{image.height}
                    </span>
                    <span>{formatBytes(image.bytes)}</span>
                    <span>{formatDuration(image.durationMs)}</span>
                </div>
                <div className="flex shrink-0 gap-1">
                    <Button aria-label="同步到云端存储" size="small" title="同步到云端存储" icon={<CloudUpload className="size-3.5" />} loading={syncing} disabled={image.storageKey?.startsWith("server:")} onClick={() => onSync(image)} />
                    <Button aria-label="保存到素材库" size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => void onSaveAsset(image, index)} />
                    <Button aria-label="加入参考图" size="small" icon={<AtSign className="size-3.5" />} onClick={() => void onEdit(image, index)} />
                    <Button aria-label="下载媒体" size="small" icon={<Download className="size-3.5" />} onClick={() => onDownload(image, index)} />
                </div>
            </div>
        </div>
    );
}

function PendingImageCard({ result, now, onCopyPrompt }: { result: GenerationResult; now: number; onCopyPrompt: (text: string) => void | Promise<void> }) {
    return (
        <div className="overflow-hidden rounded-lg border border-dashed border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)]  ">
            <div className="relative aspect-[4/3]">
                <div
                    className="absolute inset-0 opacity-60"
                    style={{
                        backgroundImage: "radial-gradient(circle, var(--workspace-border) 1.4px, transparent 1.6px)",
                        backgroundSize: "16px 16px",
                    }}
                />
                <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 text-sm text-[var(--workspace-muted)] ">
                    <LoaderCircle className="size-6 animate-spin" />
                    <span>生成中</span>
                    <span className="rounded-full bg-[var(--workspace-surface)] px-2 py-1 text-xs text-[var(--workspace-muted)] shadow-sm  ">{formatDuration(Math.max(0, now - result.createdAt))}</span>
                    {result.taskNotice ? <span role="status" className="max-w-full px-4 text-center text-xs">{result.taskNotice}</span> : null}
                </div>
            </div>
            <TaskInfo result={{ ...result, durationMs: Math.max(0, now - result.createdAt) }} onCopyPrompt={onCopyPrompt} />
        </div>
    );
}

function FailedImageCard({ result, error, onCopyPrompt, onRetry }: { result: GenerationResult; error: string; onCopyPrompt: (text: string) => void | Promise<void>; onRetry: () => void }) {
    const [detailOpen, setDetailOpen] = useState(false);
    const detail = result.errorDetail || error;
    return (
        <div className="overflow-hidden rounded-lg border border-[var(--ant-color-error-border)] bg-[var(--ant-color-error-bg)]  ">
            <div className="relative flex aspect-[4/3] flex-col items-center justify-center gap-3 p-5 text-center">
                <ReferenceThumbnailOverlay references={result.references} className="left-1.5 top-1.5" />
                <AlertCircle className="size-7 text-[var(--ant-color-error)]" />
                <div className="text-sm font-medium text-[var(--ant-color-error)] ">{result.unsavedLog ? "生成记录尚未保存" : "生成失败"}</div>
                <Typography.Paragraph ellipsis={{ rows: 4 }} className="!mb-0 !text-xs !text-[var(--ant-color-error)] ">
                    {getErrorMessage(error, "生成失败")}
                </Typography.Paragraph>
            </div>
            <TaskInfo result={result} error={error} onCopyPrompt={onCopyPrompt} />
            <div className="flex justify-end gap-2 border-t border-[var(--ant-color-error-border)] p-3 ">
                <Button size="small" onClick={() => setDetailOpen(true)}>
                    详情
                </Button>
                <Button size="small" danger onClick={onRetry}>
                    {result.unsavedLog ? "重试保存记录" : "重试"}
                </Button>
            </div>
            <Modal title="失败详情" open={detailOpen} width={760} onCancel={() => setDetailOpen(false)} footer={null}>
                <pre className="max-h-[60vh] overflow-auto whitespace-pre-wrap rounded-md bg-[var(--workspace-surface-muted)] p-3 text-xs text-[var(--workspace-ink)]">{detail}</pre>
            </Modal>
        </div>
    );
}

function TaskInfo({ result, error, onCopyPrompt }: { result: GenerationResult; error?: string; onCopyPrompt: (text: string) => void | Promise<void> }) {
    const [expanded, setExpanded] = useState(false);

    return (
        <div className="space-y-2 border-t border-[var(--workspace-border)] px-3 py-2.5 text-xs text-[var(--workspace-muted)]  ">
            <div className="rounded-md bg-[var(--workspace-surface-muted)] p-2 ">
                <div className={`${expanded ? "" : "line-clamp-2"} whitespace-pre-wrap text-[var(--workspace-ink)] `}>{result.prompt}</div>
                <div className="mt-2 flex justify-end gap-1">
                    <Button size="small" type="text" icon={<Copy className="size-3.5" />} onClick={() => void onCopyPrompt(result.prompt)}>
                        复制
                    </Button>
                    <Button size="small" type="text" icon={expanded ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />} onClick={() => setExpanded((value) => !value)}>
                        {expanded ? "收起" : "展开"}
                    </Button>
                </div>
            </div>
            <div className="flex flex-wrap gap-1.5">
                {result.workflowName ? (
                    <Tag className="m-0" color="cyan">
                        工作流 {result.workflowName}
                    </Tag>
                ) : null}
                <Tag className="m-0">{formatLogTime(result.createdAt)}</Tag>
                <Tag className="m-0">{result.model}</Tag>
                <Tag className="m-0">{result.config.apiMode === "chat" ? "Chat" : result.config.apiMode === "responses" ? "Responses" : "Images"}</Tag>
                <Tag className="m-0">{result.config.size || "auto"}</Tag>
                <Tag className="m-0">{result.config.quality || "auto"}</Tag>
                {result.durationMs ? <Tag className="m-0">{formatDuration(result.durationMs)}</Tag> : null}
            </div>
            {error ? <div className="rounded-md bg-[var(--ant-color-error-bg)] px-2 py-1.5 text-[var(--ant-color-error)]  ">{getErrorMessage(error, "生成失败")}</div> : null}
        </div>
    );
}

function HistoryLogCard({
    log,
    categories,
    index,
    selected,
    active,
    onSelectedChange,
    onDelete,
    onToggleCategory,
    onClearCategories,
    onCreateCategory,
    onHistoryDraftChange,
    onPreview,
    onRetry,
    onCopyPrompt,
    onEdit,
    onMention,
    onDownload,
    onSaveAsset,
    syncing,
    onSync,
}: {
    log: GenerationLog;
    categories: GenerationCategory[];
    index: number;
    selected: boolean;
    active: boolean;
    onSelectedChange: (checked: boolean) => void;
    onDelete: () => void;
    onToggleCategory: (categoryId: string) => Promise<boolean>;
    onClearCategories: () => Promise<boolean>;
    onCreateCategory: (name: string) => Promise<GenerationCategory | null>;
    onHistoryDraftChange: (id: string, active: boolean) => void;
    onPreview: () => void;
    onRetry: () => void;
    onCopyPrompt: (text: string) => void | Promise<void>;
    onEdit: (image: GeneratedImage, index: number) => void;
    onMention: (log: GenerationLog, image: GeneratedImage, index: number) => void;
    onDownload: (image: GeneratedImage, index: number) => void;
    onSaveAsset: (image: GeneratedImage, index: number) => void;
    syncing: boolean;
    onSync: (image: GeneratedImage) => void;
}) {
    const displayImages = log.images.filter((image) => Boolean(image.dataUrl));
    const firstImage = displayImages[0];
    const [expanded, setExpanded] = useState(false);
    const [categoryOpen, setCategoryOpen] = useState(false);
    const [categoryName, setCategoryName] = useState("");
    useEffect(() => {
        const id = `log-category:${log.id}`;
        onHistoryDraftChange(id, categoryOpen || Boolean(categoryName));
        return () => onHistoryDraftChange(id, false);
    }, [log.id, categoryOpen, categoryName, onHistoryDraftChange]);
    const [detailOpen, setDetailOpen] = useState(false);
    const categoryMenuRef = useRef<HTMLDivElement>(null);
    const logCategories = categories.filter((category) => log.categoryIds.includes(category.id));
    const createCategory = async () => {
        const category = await onCreateCategory(categoryName);
        if (!category || !await onToggleCategory(category.id)) return;
        setCategoryName("");
        setCategoryOpen(false);
    };
    const closeThen = (action: () => void) => {
        setCategoryOpen(false);
        action();
    };

    useEffect(() => {
        if (!categoryOpen) return;
        const closeOnOutsidePointer = (event: PointerEvent) => {
            if (!categoryMenuRef.current?.contains(event.target as Node)) setCategoryOpen(false);
        };
        document.addEventListener("pointerdown", closeOnOutsidePointer);
        return () => document.removeEventListener("pointerdown", closeOnOutsidePointer);
    }, [categoryOpen]);

    return (
        <div className={`overflow-hidden rounded-lg border bg-[var(--workspace-surface)]  ${active ? "border-[var(--workspace-ring)] " : "border-[var(--workspace-border)] "}`}>
            <div className="relative aspect-[4/3] bg-[var(--workspace-surface-muted)] ">
                <div className="absolute left-1.5 top-1.5 z-10 flex items-center gap-1 rounded-md bg-[var(--workspace-surface)] px-1.5 py-1 shadow-sm ">
                    <Checkbox aria-label="选择生成记录" checked={selected} onChange={(event) => onSelectedChange(event.target.checked)} />
                    {selected ? <Button aria-label="删除" size="small" danger type="text" icon={<Trash2 className="size-3.5" />} onClick={onDelete} /> : null}
                </div>
                <div className="absolute right-1.5 top-1.5 z-10 flex gap-1">
                    {firstImage && !firstImage.storageKey?.startsWith("server:") ? (
                        <Tag className="m-0 text-[10px]" color="gold">
                            临时URL
                        </Tag>
                    ) : null}
                    <Tag className="m-0 text-[10px]" color={log.status === "生成中" ? "processing" : log.failCount ? "red" : "blue"}>
                        {log.status === "生成中" ? "生成中" : log.failCount ? `失败 ${log.failCount}` : "成功"}
                    </Tag>
                    <Tag className="m-0 text-[10px]">{log.imageCount} 张</Tag>
                </div>
                {firstImage ? (
                    <>
                        <ControlledPreviewImage thumbnail={640} src={firstImage.dataUrl} alt={`历史结果 ${index + 1}`} className="aspect-[4/3] object-cover" />
                        <button type="button" aria-label="加入参考图" title="加入参考图" className="absolute bottom-1.5 left-1.5 z-10 flex size-8 items-center justify-center rounded-md bg-[var(--workspace-surface)] text-sm font-semibold text-[var(--workspace-ink)] shadow-sm" onClick={() => onMention(log, firstImage, 0)}>@</button>
                    </>
                ) : (
                    <div className="flex size-full flex-col items-center justify-center gap-2 p-5 text-center text-sm text-[var(--ant-color-error)]">
                        <AlertCircle className="size-7" />
                        <span>{log.errors[0] ? getErrorMessage(log.errors[0], "生成失败") : "没有可显示的图片"}</span>
                    </div>
                )}
                {displayImages.length > 1 ? (
                    <div className="absolute bottom-1.5 left-1.5 right-1.5 flex gap-1 overflow-hidden">
                        {displayImages.slice(0, 4).map((image) => (
                            <ControlledImage thumbnail={160} key={image.id} src={image.dataUrl} alt="" className="size-8 shrink-0 rounded border border-[var(--workspace-border)] object-cover shadow-sm " />
                        ))}
                    </div>
                ) : null}
                <ReferenceThumbnailOverlay references={log.references} className="bottom-1.5 right-1.5" />
            </div>
            <div className="space-y-2 border-t border-[var(--workspace-border)] p-2.5 text-xs ">
                <div className={`${expanded ? "" : "line-clamp-2"} whitespace-pre-wrap text-[var(--workspace-ink)] `}>{log.prompt}</div>
                <div className="flex items-center justify-end gap-1">
                    <Button size="small" type="text" icon={<Copy className="size-3.5" />} onClick={() => closeThen(() => void onCopyPrompt(log.prompt))}>
                        复制
                    </Button>
                    <Button size="small" type="text" icon={expanded ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />} onClick={() => closeThen(() => setExpanded((value) => !value))}>
                        {expanded ? "收起" : "展开"}
                    </Button>
                </div>
                <div className="flex flex-wrap gap-1">
                    {logCategories.length ? (
                        logCategories.map((category) => (
                            <Tag key={category.id} className="m-0 text-[10px]" color="purple">
                                {category.name}
                            </Tag>
                        ))
                    ) : (
                        <Tag className="m-0 text-[10px]">未分类</Tag>
                    )}
                    {log.workflowName ? (
                        <Tag className="m-0 text-[10px]" color="cyan">
                            工作流 {log.workflowName}
                        </Tag>
                    ) : null}
                    <Tag className="m-0 text-[10px]">{formatLogTime(log.createdAt)}</Tag>
                    <Tag className="m-0 text-[10px]">{log.model}</Tag>
                    <Tag className="m-0 text-[10px]">{log.config.apiMode === "chat" ? "Chat" : log.config.apiMode === "responses" ? "Responses" : "Images"}</Tag>
                    <Tag className="m-0 text-[10px]">{log.config.size || "auto"}</Tag>
                    <Tag className="m-0 text-[10px]">{log.config.quality || "auto"}</Tag>
                    <Tag className="m-0 text-[10px]">{formatDuration(log.durationMs)}</Tag>
                </div>
                {log.errors[0] ? (
                    <div className="flex items-start justify-between gap-2 rounded-md bg-[var(--ant-color-error-bg)] px-2 py-1 text-[var(--ant-color-error)]  ">
                        <span className="line-clamp-2 min-w-0">{getErrorMessage(log.errors[0], "生成失败")}</span>
                        <Button size="small" type="text" className="!h-auto !p-0 text-xs" onClick={() => setDetailOpen(true)}>
                            详情
                        </Button>
                    </div>
                ) : null}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-2 border-t border-[var(--workspace-border)] px-2.5 py-2 ">
                <div ref={categoryMenuRef} className="relative flex flex-wrap gap-1">
                    <Button size="small" onClick={() => closeThen(onPreview)}>
                        载入
                    </Button>
                    <Button size="small" icon={<RotateCcw className="size-3.5" />} onClick={() => closeThen(onRetry)}>
                        重试
                    </Button>
                    <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => setCategoryOpen((value) => !value)}>
                        分类
                    </Button>
                    {categoryOpen ? (
                        <div className="absolute bottom-full left-0 z-20 mb-2 w-56 rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] p-2 shadow-sm  ">
                            <div className="max-h-44 space-y-1 overflow-y-auto">
                                {categories.map((category) => (
                                    <label key={category.id} className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-xs hover:bg-[var(--workspace-hover)] ">
                                        <Checkbox checked={log.categoryIds.includes(category.id)} onChange={async () => { if (await onToggleCategory(category.id)) setCategoryOpen(false); }} />
                                        <span className="truncate">{category.name}</span>
                                    </label>
                                ))}
                                {!categories.length ? <div className="px-2 py-3 text-center text-xs text-[var(--workspace-muted)]">暂无分类</div> : null}
                            </div>
                            <div className="mt-2 flex gap-1 border-t border-[var(--workspace-border)] pt-2 ">
                                <Input size="small" value={categoryName} placeholder="新分类" onChange={(event) => setCategoryName(event.target.value)} onPressEnter={() => void createCategory()} />
                                <Button aria-label="新建分类" size="small" icon={<Plus className="size-3.5" />} onClick={() => void createCategory()} />
                            </div>
                            <Button size="small" type="link" className="!mt-1 !h-auto !p-0 text-xs" onClick={async () => { if (await onClearCategories()) setCategoryOpen(false); }}>
                                移至未分类
                            </Button>
                        </div>
                    ) : null}
                </div>
                {firstImage ? (
                    <div className="flex shrink-0 gap-1">
                        <Button aria-label="同步到云端存储" size="small" title="同步到云端存储" icon={<CloudUpload className="size-3.5" />} loading={syncing} disabled={firstImage.storageKey?.startsWith("server:")} onClick={() => closeThen(() => onSync(firstImage))} />
                        <Button aria-label="保存到素材库" size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => closeThen(() => void onSaveAsset(firstImage, index))} />
                        <Button aria-label="加入参考图" size="small" icon={<AtSign className="size-3.5" />} onClick={() => closeThen(() => onMention(log, firstImage, 0))} />
                        <Button aria-label="下载媒体" size="small" icon={<Download className="size-3.5" />} onClick={() => closeThen(() => onDownload(firstImage, index))} />
                    </div>
                ) : null}
            </div>
            <Modal title="失败详情" open={detailOpen} width={760} onCancel={() => setDetailOpen(false)} footer={null}>
                <pre className="max-h-[60vh] overflow-auto whitespace-pre-wrap rounded-md bg-[var(--workspace-surface-muted)] p-3 text-xs text-[var(--workspace-ink)]">{log.errorDetails?.[0] || log.errors[0] || "没有详情"}</pre>
            </Modal>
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

function createPendingResult(id: string, snapshot: RequestSnapshot): GenerationResult {
    return {
        id,
        status: "pending",
        createdAt: Date.now(),
        prompt: snapshot.text,
        model: snapshot.displayConfig.imageModel || snapshot.displayConfig.model,
        config: snapshot.displayConfig,
        references: snapshot.references,
    };
}

function generationLogStorageKeys(log: GenerationLog) {
    return [...log.images.map((image) => image.storageKey), ...log.references.filter(isDisposableReferenceFile).map((image) => image.storageKey)].filter((key): key is string => Boolean(key));
}

function referenceUsedByGeneration(reference: ReferenceImage, logs: GenerationLog[], results: GenerationResult[]) {
    if (!reference.storageKey) return false;
    return logs.some((log) => log.references.some((item) => item.storageKey === reference.storageKey)) || results.some((result) => result.references.some((item) => item.storageKey === reference.storageKey));
}

function shouldDeleteReferenceFile(reference: ReferenceImage, logs: GenerationLog[], results: GenerationResult[]) {
    if (!reference.storageKey) return false;
    if (!isDisposableReferenceFile(reference)) return false;
    return !referenceUsedByGeneration(reference, logs, results);
}

function isDisposableReferenceFile(reference: ReferenceImage) {
    const item = reference as ReferenceImage & { temporary?: boolean; source?: string };
    return item.temporary === true || item.source === "upload" || item.source === "clipboard";
}

function disposableLogStorageKeys(deletedLogs: GenerationLog[], remainingLogs: GenerationLog[]) {
    const deletedKeys = new Set(deletedLogs.flatMap(generationLogStorageKeys));
    const retainedKeys = new Set(remainingLogs.flatMap(generationLogStorageKeys));
    return [...deletedKeys].filter((key) => !retainedKeys.has(key));
}

function createWorkflowResultId(taskId: string, index: number) {
    return `${taskId}:${index}`;
}

function updateResult(results: GenerationResult[], id: string, next: Partial<GenerationResult>) {
    return results.map((item) => (item.id === id ? { ...item, ...next } : item));
}

function updateResultByLogId(results: GenerationResult[], logId: string, next: Partial<GenerationResult>) {
    const keys = new Set(uniqueStrings([logId, ...imageTaskIdentityKeys(next.task)]));
    return results.map((item) => (imageResultIdentityKeys(item).some((key) => keys.has(key)) ? { ...item, ...next } : item));
}

function mergePendingLogResults(results: GenerationResult[], logs: GenerationLog[]) {
    const updatedResults = results.map((result) => {
        const resultKeys = new Set(imageResultIdentityKeys(result));
        const log = logs.find((item) => imageLogIdentityKeys(item).some((key) => resultKeys.has(key)));
        return log ? { ...result, id: log.id, taskLogId: log.id, task: log.task, taskNotice: log.taskNotice, progress: log.task?.progress ?? result.progress, durationMs: log.durationMs || result.durationMs, lastPolledAt: log.lastPolledAt || result.lastPolledAt } : result;
    });
    const existingIds = new Set(updatedResults.flatMap(imageResultIdentityKeys));
    const pendingResults = logs.filter((log) => !imageLogIdentityKeys(log).some((key) => existingIds.has(key))).map((log) => createResultFromImageLog(log, "pending"));
    return dedupeGenerationResults([...pendingResults, ...updatedResults]).sort((a, b) => b.createdAt - a.createdAt);
}

function stringRecordValue(record: unknown, key: string) {
    if (!record || typeof record !== "object") return "";
    const value = (record as Record<string, unknown>)[key];
    return typeof value === "string" ? value.trim() : "";
}

function uniqueStrings(values: Array<string | undefined>) {
    return Array.from(new Set(values.map((value) => value?.trim()).filter((value): value is string => Boolean(value))));
}

function imageTaskSourceId(task?: CanvasImageTask) {
    return stringRecordValue(task, "source_id") || stringRecordValue(task, "sourceId");
}

function imageTaskIdentityKeys(task?: CanvasImageTask) {
    return uniqueStrings([
        task?.id,
        imageTaskSourceId(task),
        stringRecordValue(task, "task_id"),
        stringRecordValue(task, "taskId"),
        stringRecordValue(task, "image_id"),
        stringRecordValue(task, "imageId"),
        stringRecordValue(task, "result_id"),
        stringRecordValue(task, "resultId"),
    ]);
}

function imageLogIdentityKeys(log: GenerationLog) {
    const taskKeys = (log.task?.image_urls?.length || 0) > 1 ? [] : imageTaskIdentityKeys(log.task);
    return uniqueStrings([log.id, ...taskKeys, ...log.images.flatMap((image) => [image.id, image.storageKey])]);
}

function imageResultIdentityKeys(result: GenerationResult) {
    return uniqueStrings([result.id, result.taskLogId, ...imageTaskIdentityKeys(result.task), result.image?.id, result.image?.storageKey]);
}

function imageResultMatchesLog(result: GenerationResult, log: GenerationLog) {
    const keys = new Set(imageLogIdentityKeys(log));
    return imageResultIdentityKeys(result).some((key) => keys.has(key));
}

function generationLogRank(log: GenerationLog) {
    return (log.status === "成功" ? 1000 : log.status === "失败" ? 700 : 0) + log.images.length * 100 + log.successCount * 20 + log.failCount * 10 + (log.task ? 5 : 0) + (imageTaskSourceId(log.task) === log.id ? 8 : 0);
}

function preferGenerationLog(next: GenerationLog, current: GenerationLog) {
    const nextSourceId = imageTaskSourceId(next.task);
    const currentSourceId = imageTaskSourceId(current.task);
    if (current.id && nextSourceId === current.id) return false;
    if (next.id && currentSourceId === next.id) return true;
    const nextRank = generationLogRank(next);
    const currentRank = generationLogRank(current);
    if (nextRank !== currentRank) return nextRank > currentRank;
    return next.createdAt >= current.createdAt;
}

function mergeLogIdentityData(primary: GenerationLog, duplicate: GenerationLog) {
    return {
        ...primary,
        task: primary.task || duplicate.task,
        lastPolledAt: primary.lastPolledAt || duplicate.lastPolledAt,
        images: primary.images.length ? primary.images : duplicate.images,
        thumbnails: primary.thumbnails.length ? primary.thumbnails : duplicate.thumbnails,
        successCount: primary.successCount || duplicate.successCount,
        imageCount: primary.imageCount || duplicate.imageCount,
        failCount: primary.failCount || duplicate.failCount,
        errors: primary.errors.length ? primary.errors : duplicate.errors,
        errorDetails: primary.errorDetails?.length ? primary.errorDetails : duplicate.errorDetails,
    };
}

function dedupeGenerationLogs(logs: GenerationLog[]) {
    const merged: GenerationLog[] = [];
    const byKey = new Map<string, number>();
    logs.forEach((log) => {
        const keys = imageLogIdentityKeys(log);
        const index = keys.map((key) => byKey.get(key)).find((value): value is number => value !== undefined);
        if (index === undefined) {
            merged.push(log);
            keys.forEach((key) => byKey.set(key, merged.length - 1));
            return;
        }
        const current = merged[index];
        const primary = preferGenerationLog(log, current) ? log : current;
        const duplicate = primary === log ? current : log;
        const nextLog = mergeLogIdentityData(primary, duplicate);
        merged[index] = nextLog;
        uniqueStrings([...imageLogIdentityKeys(current), ...imageLogIdentityKeys(log), ...imageLogIdentityKeys(nextLog)]).forEach((key) => byKey.set(key, index));
    });
    return merged.sort((a, b) => b.createdAt - a.createdAt);
}

function generationResultRank(result: GenerationResult) {
    return (result.status === "success" ? 1000 : result.status === "failed" ? 700 : 0) + (result.image ? 100 : 0) + (result.task ? 5 : 0) + (imageTaskSourceId(result.task) === result.id ? 8 : 0);
}

function dedupeGenerationResults(results: GenerationResult[]) {
    const merged: GenerationResult[] = [];
    const byKey = new Map<string, number>();
    results.forEach((result) => {
        const keys = imageResultIdentityKeys(result);
        const index = keys.map((key) => byKey.get(key)).find((value): value is number => value !== undefined);
        if (index === undefined) {
            merged.push(result);
            keys.forEach((key) => byKey.set(key, merged.length - 1));
            return;
        }
        const current = merged[index];
        const resultSourceId = imageTaskSourceId(result.task);
        const currentSourceId = imageTaskSourceId(current.task);
        const next = current.id && resultSourceId === current.id ? current : result.id && currentSourceId === result.id ? result : generationResultRank(result) >= generationResultRank(current) ? result : current;
        merged[index] = next;
        uniqueStrings([...imageResultIdentityKeys(current), ...imageResultIdentityKeys(result), ...imageResultIdentityKeys(next)]).forEach((key) => byKey.set(key, index));
    });
    return merged;
}

function createResultFromImageLog(log: GenerationLog, status: GenerationResult["status"]): GenerationResult {
    return {
        id: log.id,
        taskLogId: log.id,
        status,
        createdAt: log.createdAt,
        prompt: log.prompt,
        model: log.model,
        config: log.config,
        references: log.references,
        workflowId: log.workflowId,
        workflowName: log.workflowName,
        workflowInputs: log.workflowInputs,
        workflowTaskId: log.workflowTaskId || log.workflowId,
        task: log.task,
        progress: log.task?.progress,
        lastPolledAt: log.lastPolledAt,
        taskNotice: log.taskNotice,
    };
}

function imageLogTaskId(log: GenerationLog) {
    return log.task?.id || "";
}

function isRecoverableImageTask(task: CanvasImageTask) {
    return !isCompletedImageTask(task) && !isFailedImageTask(task);
}

function isCompletedImageTask(task: CanvasImageTask) {
    return Boolean(task.image_url || task.url) || ["completed", "complete", "done", "succeeded", "success"].includes((task.status || "").toLowerCase());
}

function isFailedImageTask(task: CanvasImageTask) {
    return ["failed", "fail", "error", "cancelled", "canceled"].includes((task.status || "").toLowerCase());
}

function mergeBackendImageTasks(logs: GenerationLog[], tasks: CanvasImageTask[], config: AiConfig) {
    const nextLogs = [...logs];
    const byKey = new Map<string, GenerationLog>();
    nextLogs.forEach((log) => imageLogIdentityKeys(log).forEach((key) => byKey.set(key, log)));
    tasks.forEach((task) => {
        const existing = imageTaskIdentityKeys(task)
            .map((key) => byKey.get(key))
            .find(Boolean);
        if (existing) {
            const index = nextLogs.findIndex((log) => log.id === existing.id);
            if (index >= 0) {
                const nextLog = { ...existing, task, lastPolledAt: existing.lastPolledAt || Date.now() };
                nextLogs[index] = nextLog;
                imageLogIdentityKeys(nextLog).forEach((key) => byKey.set(key, nextLog));
            }
            return;
        }
        const sourceId = imageTaskSourceId(task);
        const startedAt = parseImageTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || Date.now();
        const nextLog = buildLog({
            id: sourceId || task.id,
            prompt: task.prompt || "",
            model: task.model || config.imageModel || config.model,
            config: buildGenerationLogConfig({ ...config, model: task.model || config.imageModel || config.model, count: "1" }),
            references: [],
            durationMs: 0,
            successCount: 0,
            failCount: 0,
            status: "生成中",
            images: [],
            errors: [],
            errorDetails: [],
            categoryIds: [],
            task,
            lastPolledAt: Date.now(),
            createdAt: startedAt,
            time: formatLogTime(startedAt),
        });
        nextLogs.unshift(nextLog);
        imageLogIdentityKeys(nextLog).forEach((key) => byKey.set(key, nextLog));
    });
    return dedupeGenerationLogs(nextLogs);
}

function imageLogsFromTask(log: GenerationLog, task: CanvasImageTask): GenerationLog[] {
    const urls = uniqueStrings(task.image_urls || []);
    if (urls.length <= 1) return [imageLogFromTask(log, task)];
    const parentTaskId = task.parent_task_id || task.id;

    return urls.map((url, index) => {
        const nextLog = imageLogFromTask(
            {
                ...log,
                id: index === 0 ? log.id : `${log.id}:${index}`,
            },
            {
                ...task,
                id: index === 0 ? task.id : `${parentTaskId}:${index}`,
                parent_task_id: parentTaskId,
                url,
                image_url: url,
                storageKey: undefined,
                bytes: 0,
            },
        );

        return {
            ...nextLog,
            images: nextLog.images.map((image) => ({
                ...image,
                id: index === 0 ? task.id : `${parentTaskId}:${index}`,
            })),
        };
    });
}

function imageLogFromTask(log: GenerationLog, task: CanvasImageTask): GenerationLog {
    log = { ...log, taskNotice: undefined };
    const startedAt = parseImageTaskTime(task.started_at ?? task.startedAt ?? task.created_at ?? task.createdAt) || log.createdAt;
    const durationMs = Date.now() - startedAt;
    if (isFailedImageTask(task)) {
        const message = task.error?.message || task.error_detail || "图片生成失败";
        return { ...log, task, status: "失败", durationMs, failCount: 1, errors: [message], errorDetails: [task.error_detail || message], lastPolledAt: Date.now() };
    }
    if (isCompletedImageTask(task)) {
        const url = task.image_url || task.url || "";
        if (!url) {
            return { ...log, task, status: "失败", durationMs, failCount: 1, errors: ["图片生成完成但没有返回图片地址"], errorDetails: [JSON.stringify(task, null, 2)], lastPolledAt: Date.now() };
        }
        const image: GeneratedImage = { id: task.id, dataUrl: url, storageKey: task.storageKey, durationMs, width: task.width || 0, height: task.height || 0, bytes: task.bytes || 0, mimeType: task.mimeType || "image/png" };
        return { ...log, task, status: "成功", durationMs, successCount: 1, failCount: 0, imageCount: 1, images: [image], thumbnails: [url], errors: [], errorDetails: [], lastPolledAt: Date.now() };
    }
    return { ...log, task, durationMs, lastPolledAt: Date.now() };
}

function parseImageTaskTime(value: unknown) {
    if (typeof value === "number") return value > 100000000000 ? value : value * 1000;
    if (typeof value !== "string" || !value.trim()) return 0;
    const numeric = Number(value);
    if (Number.isFinite(numeric)) return numeric > 100000000000 ? numeric : numeric * 1000;
    const parsed = Date.parse(value);
    return Number.isFinite(parsed) ? parsed : 0;
}

function errorMessage(error: unknown) {
    return error instanceof Error ? error.message : "生成失败";
}

function errorDetail(error: unknown) {
    if (error instanceof ImageRequestError && error.detail) return error.detail;
    if (error instanceof Error) return error.stack || error.message;
    try {
        return JSON.stringify(error, null, 2);
    } catch {
        return String(error || "生成失败");
    }
}






function isClientImageTaskId(value?: string) {
    return typeof value === "string" && value.startsWith("client_image_task_");
}






async function normalizeLog(log: Partial<GenerationLog>): Promise<GenerationLog> {
    const references = await Promise.all(
        (log.references || []).map(async (item) => ({
            ...item,
            dataUrl: await resolveImageSource(item.storageKey, item.dataUrl),
        })),
    );
    const images = await Promise.all(
        (log.images || []).map(async (item) => {
            const dataUrl = await resolveImageSource(item.storageKey, item.dataUrl);
            return { ...item, dataUrl };
        }),
    );
    const visibleImages = images.filter((image) => Boolean(image.dataUrl));
    if (!visibleImages.length && log.status === "成功") {
        const taskImageUrl = log.task?.image_url || log.task?.url || "";
        const dataUrl = await resolveImageSource(log.task?.storageKey, taskImageUrl);
        if (dataUrl) {
            visibleImages.push({
                id: log.task?.id || log.id || nanoid(),
                dataUrl,
                storageKey: log.task?.storageKey,
                durationMs: log.durationMs || 0,
                width: log.task?.width || 0,
                height: log.task?.height || 0,
                bytes: log.task?.bytes || 0,
                mimeType: log.task?.mimeType || "image/png",
            });
        }
    }
    const config = normalizeLogConfig(log);
    return {
        id: log.id || nanoid(),
        createdAt: log.createdAt || Date.now(),
        title: log.title || log.model || "未命名",
        prompt: log.prompt || log.title || "",
        time: log.time || new Date().toLocaleString("zh-CN", { hour12: false }),
        model: log.model || config.imageModel || "",
        config,
        references,
        durationMs: log.durationMs || 0,
        successCount: log.successCount ?? log.imageCount ?? 0,
        failCount: log.failCount || 0,
        imageCount: log.imageCount || log.successCount || 0,
        size: log.size || config.size || "",
        quality: log.quality || config.quality || "",
        status: log.status || "成功",
        images: visibleImages,
        thumbnails: visibleImages.map((image) => image.dataUrl),
        errors: log.errors || [],
        errorDetails: log.errorDetails || [],
        categoryIds: Array.isArray(log.categoryIds) ? log.categoryIds : [],
        workflowId: log.workflowId,
        workflowName: log.workflowName,
        workflowInputs: log.workflowInputs,
        workflowTaskId: log.workflowTaskId,
        task: log.task,
        lastPolledAt: log.lastPolledAt,
        taskNotice: log.taskNotice,
    };
}

function serializeLog(log: GenerationLog): GenerationLog {
    return {
        ...log,
        references: log.references.map((item) => ({ ...item, dataUrl: persistableImageUrl(item.dataUrl, item.storageKey) })),
        images: log.images.map((image) => ({ ...image, dataUrl: persistableImageUrl(image.dataUrl, image.storageKey) })),
        thumbnails: log.images.map((image) => persistableImageUrl(image.dataUrl, image.storageKey)),
    };
}

function persistableImageUrl(dataUrl?: string, storageKey?: string) {
    if (storageKey) return "";
    if (!dataUrl?.startsWith("data:image/")) return dataUrl || "";
    return "";
}

function normalizeLogConfig(log: Partial<GenerationLog>): GenerationLogConfig {
    const taskChannelId = imageTaskChannelId(log.task);
    return {
        channelMode: log.config?.channelMode || "local",
        model: log.config?.model || log.model || "",
        imageModel: log.config?.imageModel || log.model || "",
        activeChannelId: taskChannelId || log.config?.activeChannelId || log.config?.imageChannelId || "",
        imageChannelId: taskChannelId || log.config?.imageChannelId || log.config?.activeChannelId || "",
        quality: log.config?.quality || log.quality || "",
        size: log.config?.size || log.size || "",
        count: log.config?.count || String(log.imageCount || log.successCount || 1),
        apiMode: log.config?.apiMode || "images",
    };
}

function imageTaskChannelId(task?: CanvasImageTask | null) {
    return task?.userChannelId || task?.channelId || "";
}

function resolveImageChannelId(config: AiConfig, model: string, ...preferredIds: Array<string | undefined>) {
    const channels = config.publicChannels.map((channel) => ({ id: channel.id || "", models: channel.models || [] }));
    for (const id of preferredIds) {
        const channelId = (id || "").trim();
        if (channelId && channels.some((channel) => channel.id === channelId && channel.models.includes(model))) return channelId;
    }
    return channels.find((channel) => channel.models.includes(model))?.id || "";
}

function buildGenerationLogConfig(config: AiConfig): GenerationLogConfig {
    return {
        channelMode: config.channelMode,
        model: config.model,
        imageModel: config.imageModel,
        activeChannelId: config.imageChannelId || config.activeChannelId,
        imageChannelId: config.imageChannelId,
        quality: config.quality,
        size: config.size,
        count: config.count,
        apiMode: config.apiMode,
    };
}

function imageExtension(value: string) {
    const lower = value.toLowerCase();
    if (lower.includes("jpeg") || lower.includes("jpg")) return "jpg";
    if (lower.includes("webp")) return "webp";
    return "png";
}

function defaultWorkflowButtonPosition() {
    if (typeof window === "undefined") return { x: 24, y: 320 };
    return { x: Math.max(16, window.innerWidth - 132), y: Math.max(96, Math.round(window.innerHeight / 2)) };
}

function clampWorkflowButtonPosition(position: { x?: number; y?: number }) {
    if (typeof window === "undefined") return { x: Number(position.x) || 24, y: Number(position.y) || 320 };
    const stage = document.querySelector<HTMLElement>("[data-workspace-stage] main")?.getBoundingClientRect();
    const minX = (stage?.left ?? 0) + 12;
    const minY = (stage?.top ?? 0) + 12;
    return {
        x: Math.min(Math.max(minX, Number(position.x) || minX), Math.max(minX, (stage?.right ?? window.innerWidth) - 120)),
        y: Math.min(Math.max(minY, Number(position.y) || minY), Math.max(minY, (stage?.bottom ?? window.innerHeight) - 64)),
    };
}

function buildLog({
    id,
    prompt,
    model,
    config,
    references,
    durationMs,
    successCount,
    failCount,
    status,
    images,
    errors,
    errorDetails,
    categoryIds,
    workflowId,
    workflowName,
    workflowInputs,
    task,
    lastPolledAt,
    createdAt,
    time,
}: {
    id?: string;
    prompt: string;
    model: string;
    config: GenerationLogConfig;
    references: ReferenceImage[];
    durationMs: number;
    successCount: number;
    failCount: number;
    status: GenerationLog["status"];
    images: GeneratedImage[];
    errors: string[];
    errorDetails?: string[];
    categoryIds?: string[];
    workflowId?: string;
    workflowName?: string;
    workflowInputs?: Record<string, unknown>;
    task?: CanvasImageTask;
    lastPolledAt?: number;
    createdAt?: number;
    time?: string;
}): GenerationLog {
    const logConfig = config;
    const logCreatedAt = createdAt || Date.now();
    return {
        id: id || nanoid(),
        createdAt: logCreatedAt,
        title: prompt.slice(0, 12) || "未命名",
        prompt,
        time: time || formatLogTime(logCreatedAt),
        model,
        config: logConfig,
        references,
        durationMs,
        successCount,
        failCount,
        imageCount: status === "生成中" ? 0 : Number(logConfig.count) || successCount,
        size: logConfig.size,
        quality: logConfig.quality,
        status,
        images,
        thumbnails: images.map((image) => image.dataUrl),
        errors,
        errorDetails,
        categoryIds: categoryIds || [],
        workflowId,
        workflowName,
        workflowInputs,
        task,
        lastPolledAt,
    };
}

function formatLogTime(value: number) {
    return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

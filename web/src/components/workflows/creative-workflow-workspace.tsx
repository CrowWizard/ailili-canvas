"use client";
import { ControlledImage, ControlledPreviewImage } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { Alert, App, Button, Checkbox, Empty, Input, Modal, Select, Space, Switch, Tag, Typography } from "antd";
import { AlertCircle, ArrowDown, ArrowUp, Bot, CheckCircle2, Copy, Download, Edit3, FilePlus2, Globe2, Layers3, LockKeyhole, Play, Plus, Sparkles, Trash2, WandSparkles } from "lucide-react";
import { nanoid } from "nanoid";
import { saveAs } from "file-saver";
import { downloadRemoteMedia } from "@/services/file-storage";
import { stableStorageMedia, stableStorageMediaUrl } from "@/lib/storage-media";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { getUserLocalForage, isCurrentUserSession } from "@/lib/user-scoped-storage";

import { ImageSettingsPanel, workspaceSettingsTheme, type SettingsPanelTheme } from "@/components/image-settings-panel";
import { LogoLoader } from "@/components/logo-loader";
import { ModelPicker } from "@/components/model-picker";
import { AssetPickerModal, type InsertAssetPayload } from "@/app/(user)/canvas/components/asset-picker-modal";
import { formatBytes, formatDuration } from "@/lib/image-utils";
import { batchCanvasImageTaskStatus, createCanvasImageTask, requestEdit, requestGeneration, requestImageQuestion, type CanvasImageTask } from "@/services/api/image";
import { saveImageGenerationLogs } from "@/services/api/generation-logs";
import { PendingGenerationTaskError } from "@/services/api/generation-task";
import { deleteUserWorkflow, draftUserWorkflow, fetchUserImageHistory, fetchUserWorkflows, saveUserWorkflow, syncUserImageHistory, type CreativeWorkflowRecord } from "@/services/api/user-config";
import { isBusinessConflict } from "@/services/api/request";
import { subscribeBusinessChanges } from "@/services/business-events";
import { deleteStoredImages, imageToDataUrl, uploadImage } from "@/services/image-storage";
import { channelProtocolForConfig, defaultConfig, useConfigStore, useEffectiveConfig, type AiConfig } from "@/stores/use-config-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { useUserStore } from "@/stores/use-user-store";
import type { ReferenceImage } from "@/types/image";

type WorkflowVariableType = "text" | "textarea" | "number" | "select" | "boolean";
type WorkflowMode = "single_image" | "multi_image_series";

type WorkflowVariable = {
    id: string;
    key: string;
    label: string;
    type: WorkflowVariableType;
    required: boolean;
    defaultValue: string;
    options: string[];
    placeholder?: string;
};

export type WorkflowGenerationConfig = Pick<AiConfig, "model" | "imageModel" | "imageChannelId" | "quality" | "size" | "count" | "apiMode" | "timeout"> & {
    systemPrompt: string;
    promptTemplate: string;
    negativePrompt: string;
};

type WorkflowSeriesConfig = {
    targetCount: string;
    promptModel: string;
    promptChannelId: string;
    promptInstruction: string;
    reviewRequired: boolean;
    concurrency: string;
};

type CreativeWorkflow = {
    id: string;
    ownerUserId?: string;
    scope: "private" | "public";
    editable?: boolean;
    mode: WorkflowMode;
    name: string;
    category: string;
    description: string;
    variables: WorkflowVariable[];
    config: WorkflowGenerationConfig;
    seriesConfig: WorkflowSeriesConfig;
    createdAt: number;
    updatedAt: number;
    lastRunAt?: number;
};

type SeriesPromptDraft = {
    id: string;
    title: string;
    prompt: string;
    status: "draft" | "running" | "success" | "failed";
    error?: string;
    resultIds?: string[];
};

export type WorkflowRunResult = {
    id: string;
    workflowId: string;
    workflowName: string;
    prompt: string;
    imageUrl: string;
    storageKey: string;
    width: number;
    height: number;
    bytes: number;
    mimeType: string;
    durationMs: number;
    createdAt: number;
};

export type WorkflowExternalTaskStart = {
    taskId: string;
    workflowId: string;
    workflowName: string;
    prompt: string;
    inputs: Record<string, string>;
    references: ReferenceImage[];
    model: string;
    apiMode: AiConfig["apiMode"];
    config: WorkflowGenerationConfig;
    count: number;
    startedAt: number;
};

export type WorkflowExternalTaskSuccess = {
    taskId: string;
    images: WorkflowRunResult[];
    durationMs: number;
    endedAt: number;
};

export type WorkflowExternalTaskFailure = {
    taskId: string;
    error: string;
    durationMs: number;
    endedAt: number;
};

type WorkflowTask = {
    id: string;
    status: "running" | "success" | "failed";
    workflowId: string;
    workflowName: string;
    prompt: string;
    inputs: Record<string, string>;
    references: ReferenceImage[];
    model: string;
    apiMode: AiConfig["apiMode"];
    config: WorkflowGenerationConfig;
    count: number;
    startedAt: number;
    endedAt?: number;
    durationMs?: number;
    images: WorkflowRunResult[];
    error?: string;
    seriesTitle?: string;
    seriesIndex?: number;
    taskLogs?: ImageHistoryLog[];
    taskNotice?: string;
    seriesDraftId?: string;
};

type ImageHistoryLog = {
    id: string;
    createdAt: number;
    title: string;
    prompt: string;
    time: string;
    model: string;
    config: WorkflowGenerationConfig & Partial<Pick<AiConfig, "channelMode" | "activeChannelId">>;
    references: ReferenceImage[];
    durationMs: number;
    successCount: number;
    failCount: number;
    imageCount: number;
    size: string;
    quality: string;
    status: "生成中" | "成功" | "失败";
    images: Array<{
        id: string;
        dataUrl: string;
        storageKey: string;
        durationMs: number;
        width: number;
        height: number;
        bytes: number;
        mimeType: string;
    }>;
    thumbnails: string[];
    errors: string[];
    categoryIds: string[];
    workflowId: string;
    workflowName: string;
    workflowInputs: Record<string, unknown>;
    task?: CanvasImageTask;
    lastPolledAt?: number;
    taskNotice?: string;
};

type GenerationCategory = { id: string; name: string; createdAt: number };
type ImageHistorySnapshot = { categories?: GenerationCategory[]; [key: string]: unknown };

const WORKFLOW_STORE_KEY = "infinite-canvas:creative-workflows";
const SERIES_DRAFT_STORE_PREFIX = "infinite-canvas:series-drafts:";
const CATEGORY_STORE_KEY = "infinite-canvas:image_generation_categories";

const variableTypeOptions: Array<{ value: WorkflowVariableType; label: string }> = [
    { value: "text", label: "短文本" },
    { value: "textarea", label: "长文本" },
    { value: "number", label: "数字" },
    { value: "select", label: "选项" },
    { value: "boolean", label: "开关" },
];

const workflowModeOptions: Array<{ value: WorkflowMode; label: string }> = [
    { value: "single_image", label: "单图生成" },
    { value: "multi_image_series", label: "多图生成" },
];

export function CreativeWorkflowWorkspace({
    embedded = false,
    hideTaskList = false,
    onGenerationLogSaved,
    onWorkflowTaskStarted,
    onWorkflowTaskSuccess,
    onWorkflowTaskFailure,
}: {
    embedded?: boolean;
    hideTaskList?: boolean;
    onGenerationLogSaved?: () => void;
    onWorkflowTaskStarted?: (task: WorkflowExternalTaskStart) => void;
    onWorkflowTaskSuccess?: (task: WorkflowExternalTaskSuccess) => void;
    onWorkflowTaskFailure?: (task: WorkflowExternalTaskFailure) => void;
} = {}) {
    const { message, modal } = App.useApp();
    const downloadWorkflowImage = async (url: string, filename: string) => {
        try {
            saveAs(await downloadRemoteMedia(url), filename);
        } catch (error) {
            message.error(getErrorMessage(error, "图片下载失败"));
        }
    };
    const theme = workspaceSettingsTheme;
    const effectiveConfig = useEffectiveConfig();
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const isUserReady = useUserStore((state) => state.isReady);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [workflows, setWorkflows] = useState<CreativeWorkflow[]>([]);
    const [editingWorkflow, setEditingWorkflow] = useState<CreativeWorkflow | null>(null);
    const [runningWorkflow, setRunningWorkflow] = useState<CreativeWorkflow | null>(null);
    const [inputValues, setInputValues] = useState<Record<string, string>>({});
    const [workflowReferences, setWorkflowReferences] = useState<ReferenceImage[]>([]);
    const workflowReferenceInputRef = useRef<HTMLInputElement>(null);
    const [workflowAssetPickerOpen, setWorkflowAssetPickerOpen] = useState(false);
    const [runResults, setRunResults] = useState<WorkflowRunResult[]>([]);
    const [workflowTasks, setWorkflowTasks] = useState<WorkflowTask[]>([]);
    const workflowTasksRef = useRef(workflowTasks);
    workflowTasksRef.current = workflowTasks;
    const pollingWorkflowTaskIdsRef = useRef(new Set<string>());
    const [seriesDrafts, setSeriesDrafts] = useState<SeriesPromptDraft[]>([]);
    const [seriesDraftLoading, setSeriesDraftLoading] = useState(false);
    const [seriesBatchAppend, setSeriesBatchAppend] = useState("");
    const [now, setNow] = useState(Date.now());
    const [query, setQuery] = useState("");
    const [workflowCategory, setWorkflowCategory] = useState("all");
    const [agentOpen, setAgentOpen] = useState(false);
    const [agentPrompt, setAgentPrompt] = useState("");
    const [agentScope, setAgentScope] = useState<"private" | "public">("private");
    const [agentTextModel, setAgentTextModel] = useState("");
    const [agentTextChannelId, setAgentTextChannelId] = useState("");
    const [agentLoading, setAgentLoading] = useState(false);
    const [agentDraft, setAgentDraft] = useState<CreativeWorkflow | null>(null);
    const [agentWarnings, setAgentWarnings] = useState<string[]>([]);
    const [agentReferences, setAgentReferences] = useState<ReferenceImage[]>([]);
    const agentReferenceInputRef = useRef<HTMLInputElement>(null);
    const [agentAssetPickerOpen, setAgentAssetPickerOpen] = useState(false);
    const committedWorkflowsRef = useRef<CreativeWorkflow[]>([]);
    const workflowMutationRef = useRef<Promise<unknown>>(Promise.resolve());
    const workflowSavePendingRef = useRef(false);
    const workspaceWritePendingRef = useRef(0);
    const workflowRevisionRef = useRef<number | undefined>(undefined);
    const imageHistorySnapshotRef = useRef<{ data: ImageHistorySnapshot } | null>(null);
    const hasWorkspaceDraftRef = useRef(false);
    const runnerLoadRef = useRef(0);
    const workflowSessionRef = useRef({ token, userId, sessionVersion });
    const runnerSessionRef = useRef<typeof workflowSessionRef.current | null>(null);
    if (workflowSessionRef.current.token !== token || workflowSessionRef.current.userId !== userId || workflowSessionRef.current.sessionVersion !== sessionVersion) {
        workflowSessionRef.current = { token, userId, sessionVersion };
        workflowMutationRef.current = Promise.resolve();
        committedWorkflowsRef.current = [];
        workflowSavePendingRef.current = false;
        workspaceWritePendingRef.current = 0;
        hasWorkspaceDraftRef.current = false;
        workflowRevisionRef.current = undefined;
        imageHistorySnapshotRef.current = null;
        pollingWorkflowTaskIdsRef.current = new Set();
        runnerSessionRef.current = null;
        runnerLoadRef.current += 1;
    }
    const workflowSession = workflowSessionRef.current;
    const isWorkflowSessionCurrent = () => workflowSessionRef.current === workflowSession && useUserStore.getState().sessionVersion === sessionVersion && isCurrentUserSession(token, userId);
    const [workflowSaving, setWorkflowSaving] = useState(false);
    const [workflowLoading, setWorkflowLoading] = useState(false);
    const [workflowLoadError, setWorkflowLoadError] = useState("");
    const [snapshotNotice, setSnapshotNotice] = useState("");
    const seriesDraftsLoadedRef = useRef(false);

    const filteredWorkflows = useMemo(() => {
        const text = query.trim().toLowerCase();
        return workflows.filter((workflow) => {
            if (workflowCategory !== "all" && (workflow.category || "未分类") !== workflowCategory) return false;
            if (!text) return true;
            return [workflow.name, workflow.category, workflow.description].some((value) => value.toLowerCase().includes(text));
        });
    }, [query, workflowCategory, workflows]);

    const workflowCategories = useMemo(() => Array.from(new Set(workflows.map((workflow) => workflow.category || "未分类"))).sort((a, b) => a.localeCompare(b, "zh-CN")), [workflows]);

    const renderedPrompt = useMemo(() => (runningWorkflow ? renderWorkflowPrompt(runningWorkflow, inputValues) : ""), [inputValues, runningWorkflow]);
    const runningTaskCount = workflowTasks.filter((task) => task.status === "running").length;
    const pendingRemoteTaskCount = workflowTasks.filter((task) => task.status === "running" && task.taskLogs).length;
    const activeSeriesDrafts = seriesDrafts.filter((item) => item.status !== "success");
    const agentModel = agentTextModel || effectiveConfig.textModel || "";
    const agentChannelId = agentTextChannelId || effectiveConfig.textChannelId;
    hasWorkspaceDraftRef.current = Boolean(editingWorkflow || runningWorkflow || agentDraft || agentPrompt.trim() || agentReferences.length || agentLoading || workflowSaving || runningTaskCount);
    const agentModelInfo = useMemo(() => describeModelSelection(effectiveConfig, agentModel, agentChannelId), [agentChannelId, agentModel, effectiveConfig]);

    useEffect(() => {
        setWorkflows([]);
        setEditingWorkflow(null);
        setRunningWorkflow(null);
        setWorkflowTasks([]);
        setRunResults([]);
        setSeriesDrafts([]);
        setAgentDraft(null);
        setAgentOpen(false);
        setAgentPrompt("");
        setAgentWarnings([]);
        setWorkflowReferences([]);
        setAgentReferences([]);
        setAgentLoading(false);
        setSeriesDraftLoading(false);
        setInputValues({});
        setSeriesBatchAppend("");
        setWorkflowSaving(false);
        setWorkflowLoading(false);
        setWorkflowLoadError("");
        setSnapshotNotice("");
        hasWorkspaceDraftRef.current = false;
        seriesDraftsLoadedRef.current = false;
        runnerSessionRef.current = null;
        runnerLoadRef.current += 1;
        if (!isUserReady || !token || !userId) return;
        setWorkflowLoading(true);
        void runWorkflowMutation(async () => {
            await loadWorkspaceSnapshots(true, true);
            if (!isWorkflowSessionCurrent() || workflowRevisionRef.current === undefined || committedWorkflowsRef.current.length) return;
            for (const workflow of [createStarterWorkflow(effectiveConfig), createStarterSeriesWorkflow(effectiveConfig)]) {
                const saved = await saveUserWorkflow(token, workflowToRecord(workflow), workflowRevisionRef.current);
                if (!isWorkflowSessionCurrent()) return;
                workflowRevisionRef.current = saved.revision;
                await commitWorkflows([recordToWorkflow(saved.data), ...committedWorkflowsRef.current]);
            }
        }).catch((error) => {
            if (!isWorkflowSessionCurrent()) return;
            const errorMessage = workspaceErrorMessage(error, "工作区加载失败");
            setWorkflowLoadError(errorMessage);
            message.error(errorMessage);
        }).finally(() => {
            if (isWorkflowSessionCurrent()) setWorkflowLoading(false);
        });
    }, [isUserReady, token, userId, sessionVersion]);

    useEffect(() => {
        if (!isUserReady || !token || !userId) return;
        return subscribeBusinessChanges((change) => {
            if (change.userId !== userId || !isWorkflowSessionCurrent()) return;
            if (change.resource !== "workflows" && change.resource !== "image-history") return;
            void runWorkflowMutation(() => loadWorkspaceSnapshots(change.resource !== "image-history", change.resource !== "workflows")).catch((error) => {
                if (!isWorkflowSessionCurrent()) return;
                setSnapshotNotice(workspaceErrorMessage(error, "工作区更新复核失败，请刷新后重试"));
            });
        });
    }, [isUserReady, token, userId, sessionVersion]);

    useEffect(() => {
        if (!agentTextModel && effectiveConfig.textModel) setAgentTextModel(effectiveConfig.textModel);
        if (!agentTextChannelId && effectiveConfig.textChannelId) setAgentTextChannelId(effectiveConfig.textChannelId);
    }, [agentTextChannelId, agentTextModel, effectiveConfig.model, effectiveConfig.textChannelId, effectiveConfig.textModel]);

    useEffect(() => {
        if (!runningTaskCount) return;
        const timer = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [runningTaskCount]);

    useEffect(() => {
        if (!pendingRemoteTaskCount) return;
        const poll = () => {
            workflowTasksRef.current.forEach((task) => {
                if (task.status === "running" && task.taskLogs && !pollingWorkflowTaskIdsRef.current.has(task.id)) void pollWorkflowImageTask(task);
            });
        };
        poll();
        const timer = window.setInterval(poll, 5000);
        return () => window.clearInterval(timer);
    }, [pendingRemoteTaskCount, token, userId, sessionVersion]);

    useEffect(() => {
        if (!runningWorkflow || runningWorkflow.mode !== "multi_image_series" || !seriesDraftsLoadedRef.current || runnerSessionRef.current !== workflowSession || !isWorkflowSessionCurrent()) return;
        void getUserLocalForage("creative_workflows", userId).setItem(seriesDraftStorageKey(runningWorkflow.id), seriesDrafts).catch((error) => {
            if (isWorkflowSessionCurrent()) message.error(getErrorMessage(error, "多图草稿缓存失败"));
        });
    }, [runningWorkflow?.id, runningWorkflow?.mode, seriesDrafts]);

    const runWorkflowMutation = <T,>(operation: () => Promise<T>, write = false): Promise<T> => {
        if (!isWorkflowSessionCurrent()) return Promise.reject(new Error("登录状态已变化，请重新操作"));
        if (write) workspaceWritePendingRef.current += 1;
        const pending = workflowMutationRef.current.then(() => {
            if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
            return operation();
        });
        workflowMutationRef.current = pending.then(() => undefined, () => undefined);
        return pending.finally(() => {
            if (write && isWorkflowSessionCurrent()) workspaceWritePendingRef.current -= 1;
        });
    };

    const commitWorkflows = async (items: CreativeWorkflow[]) => {
        if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
        const sorted = [...items].sort((a, b) => b.updatedAt - a.updatedAt);
        committedWorkflowsRef.current = sorted;
        setWorkflows(sorted);
        await getUserLocalForage("creative_workflows", userId).setItem(WORKFLOW_STORE_KEY, sorted);
        if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
    };

    const workspaceErrorMessage = (error: unknown, fallback: string) => {
        if (!isBusinessConflict(error)) return getErrorMessage(error, fallback);
        const text = "工作流或图片历史的版本已变化或缺失，本地草稿已保留。请刷新并确认丢弃草稿后重试。";
        setSnapshotNotice(text);
        return text;
    };

    const loadWorkspaceSnapshots = async (loadWorkflows: boolean, loadHistory: boolean, discardDrafts = false) => {
        const [remoteWorkflows, remoteHistory] = await Promise.all([
            loadWorkflows ? fetchUserWorkflows<CreativeWorkflow>(token) : null,
            loadHistory ? fetchUserImageHistory<ImageHistorySnapshot | null>(token) : null,
        ]);
        if (!isWorkflowSessionCurrent()) return false;
        if (!discardDrafts && (hasWorkspaceDraftRef.current || workspaceWritePendingRef.current)) {
            if ((remoteWorkflows && remoteWorkflows.revision !== workflowRevisionRef.current)) {
                setSnapshotNotice("工作流或图片历史已在其他页面更新，本地草稿未被替换。请确认丢弃草稿后刷新。");
            }
            return false;
        }
        if (discardDrafts) {
            if (runningWorkflow) await getUserLocalForage("creative_workflows", userId).removeItem(seriesDraftStorageKey(runningWorkflow.id));
            if (!isWorkflowSessionCurrent()) return false;
            closeRunner();
            setEditingWorkflow(null);
            setAgentDraft(null);
            setAgentPrompt("");
            setAgentWarnings([]);
            setAgentReferences([]);
            setAgentOpen(false);
        }
        if (remoteHistory) imageHistorySnapshotRef.current = { data: remoteHistory.data || {} };
        if (remoteWorkflows) {
            workflowRevisionRef.current = remoteWorkflows.revision;
            await commitWorkflows(remoteWorkflows.data.map(recordToWorkflow));
        }
        if (!isWorkflowSessionCurrent()) return false;
        setWorkflowLoadError("");
        if (loadWorkflows && loadHistory) setSnapshotNotice("");
        return true;
    };

    const refreshWorkspace = () => {
        if (!isWorkflowSessionCurrent() || workflowLoading || workflowSaving || agentLoading || runningTaskCount || workspaceWritePendingRef.current) return;
        const refresh = async () => {
            if (!isWorkflowSessionCurrent()) return;
            setWorkflowLoading(true);
            try {
                await runWorkflowMutation(() => loadWorkspaceSnapshots(true, true, true));
            } catch (error) {
                if (isWorkflowSessionCurrent()) {
                    const text = workspaceErrorMessage(error, "工作区刷新失败，请重试");
                    setSnapshotNotice(text);
                    message.error(text);
                }
                throw error;
            } finally {
                if (isWorkflowSessionCurrent()) setWorkflowLoading(false);
            }
        };
        if (hasWorkspaceDraftRef.current) {
            void modal.confirm({
                title: "刷新工作区并丢弃草稿？",
                content: "当前工作流编辑、Agent 草稿及运行输入/多图草稿会在加载成功后丢弃；已生成结果会保留。",
                okText: "丢弃草稿并刷新",
                cancelText: "保留草稿",
                onOk: refresh,
            });
        } else {
            void refresh().catch(() => undefined);
        }
    };

    const openRunner = (workflow: CreativeWorkflow) => {
        if (!token || !userId || workflowLoading || !isWorkflowSessionCurrent()) return;
        seriesDraftsLoadedRef.current = false;
        const runnerLoad = ++runnerLoadRef.current;
        runnerSessionRef.current = workflowSession;
        setRunningWorkflow(workflow);
        setInputValues(createDefaultInputValues(workflow));
        setWorkflowReferences([]);
        setSeriesDrafts([]);
        if (workflow.mode === "multi_image_series") {
            void getUserLocalForage("creative_workflows", userId).getItem<SeriesPromptDraft[]>(seriesDraftStorageKey(workflow.id)).then((drafts) => {
                if (!isWorkflowSessionCurrent() || runnerLoadRef.current !== runnerLoad) return;
                setSeriesDrafts((drafts || []).map(normalizeSeriesDraft));
                seriesDraftsLoadedRef.current = true;
            }).catch((error) => {
                if (!isWorkflowSessionCurrent() || runnerLoadRef.current !== runnerLoad) return;
                seriesDraftsLoadedRef.current = true;
                message.error(getErrorMessage(error, "多图草稿加载失败"));
            });
        } else {
            seriesDraftsLoadedRef.current = true;
        }
    };

    const closeRunner = () => {
        runnerLoadRef.current += 1;
        runnerSessionRef.current = null;
        setRunningWorkflow(null);
        setSeriesDrafts([]);
        setSeriesBatchAppend("");
        seriesDraftsLoadedRef.current = false;
    };

    const addWorkflowReferences = async (files?: FileList | null) => {
        if (!isWorkflowSessionCurrent()) return;
        const runnerLoad = runnerLoadRef.current;
        try {
            const imageFiles = Array.from(files || []).filter((file) => file.type.startsWith("image/"));
            const next = await Promise.all(
                imageFiles.map(async (file) => {
                    const image = await uploadImage(file);
                    return { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey, source: "upload" as const, temporary: true };
                }),
            );
            if (!isWorkflowSessionCurrent() || runnerLoadRef.current !== runnerLoad) return;
            setWorkflowReferences((value) => [...value, ...next]);
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(getErrorMessage(error, "参考图上传失败"));
        }
    };

    const removeWorkflowReference = async (id: string) => {
        const reference = workflowReferences.find((item) => item.id === id);
        try {
            if (reference?.storageKey && isDisposableReferenceFile(reference) && !referenceUsedByWorkflowTask(reference, workflowTasks)) await deleteStoredImages([reference.storageKey]);
            if (isWorkflowSessionCurrent()) setWorkflowReferences((value) => value.filter((item) => item.id !== id));
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(getErrorMessage(error, "参考图文件删除失败"));
        }
    };

    const addAgentReferences = async (files?: FileList | null) => {
        if (!isWorkflowSessionCurrent()) return;
        try {
            const imageFiles = Array.from(files || []).filter((file) => file.type.startsWith("image/"));
            const next = await Promise.all(
                imageFiles.map(async (file) => {
                    const image = await uploadImage(file);
                    return { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey, source: "upload" as const, temporary: true };
                }),
            );
            if (!isWorkflowSessionCurrent()) return;
            setAgentReferences((value) => [...value, ...next]);
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(getErrorMessage(error, "参考图上传失败"));
        }
    };

    const removeAgentReference = async (id: string) => {
        const reference = agentReferences.find((item) => item.id === id);
        try {
            if (reference?.storageKey && isDisposableReferenceFile(reference)) await deleteStoredImages([reference.storageKey]);
            if (isWorkflowSessionCurrent()) setAgentReferences((value) => value.filter((item) => item.id !== id));
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(getErrorMessage(error, "参考图文件删除失败"));
        }
    };

    const cleanupAgentReferences = async () => {
        const keys = agentReferences
            .filter(isDisposableReferenceFile)
            .map((item) => item.storageKey)
            .filter((key): key is string => Boolean(key));
        if (keys.length) await deleteStoredImages(keys);
        if (isWorkflowSessionCurrent()) setAgentReferences((value) => value.filter((reference) => !agentReferences.includes(reference)));
    };

    const insertWorkflowAsset = (payload: InsertAssetPayload) => {
        if (payload.kind === "text") {
            const text = payload.content.trim();
            if (text) setInputValues((value) => ({ ...value, [runningWorkflow?.variables[0]?.key || "asset_text"]: text }));
            setWorkflowAssetPickerOpen(false);
            return;
        }
        if (payload.kind !== "image") {
            message.warning("视频素材不能作为工作流参考图");
            return;
        }
        setWorkflowReferences((value) => [
            ...value,
            {
                id: nanoid(),
                name: payload.title,
                type: payload.mimeType || "image/png",
                dataUrl: payload.dataUrl,
                storageKey: payload.storageKey,
                source: payload.source === "asset" ? "asset" : "library",
                assetId: payload.assetId,
                temporary: false,
            },
        ]);
        setWorkflowAssetPickerOpen(false);
    };

    const insertAgentAsset = (payload: InsertAssetPayload) => {
        if (payload.kind === "text") {
            const text = payload.content.trim();
            if (text) setAgentPrompt((value) => (value.trim() ? `${value.trim()}\n\n${text}` : text));
            setAgentAssetPickerOpen(false);
            return;
        }
        if (payload.kind !== "image") {
            message.warning("视频素材不能作为工作流 Agent 参考图");
            return;
        }
        setAgentReferences((value) => [
            ...value,
            {
                id: nanoid(),
                name: payload.title,
                type: payload.mimeType || "image/png",
                dataUrl: payload.dataUrl,
                storageKey: payload.storageKey,
                source: payload.source === "asset" ? "asset" : "library",
                assetId: payload.assetId,
                temporary: false,
            },
        ]);
        setAgentAssetPickerOpen(false);
    };

    const saveWorkflow = async (workflow: CreativeWorkflow) => {
        if (!isWorkflowSessionCurrent()) return;
        if (!workflow.name.trim()) {
            message.error("请输入工作流名称");
            return;
        }
        if (!workflow.config.promptTemplate.trim()) {
            message.error("请输入提示词模板");
            return;
        }
        if (!token || !userId) {
            useUserStore.getState().requestLogin();
            return;
        }
        if (workflowSavePendingRef.current || workflowLoading) return;
        workflowSavePendingRef.current = true;
        setWorkflowSaving(true);
        try {
            await runWorkflowMutation(async () => {
                const now = Date.now();
                const normalized = normalizeWorkflow({ ...workflow, name: workflow.name.trim(), category: workflow.category.trim(), updatedAt: now, createdAt: workflow.createdAt || now });
                const response = await saveUserWorkflow(token, workflowToRecord(normalized), workflowRevisionRef.current);
                if (!isWorkflowSessionCurrent()) return;
                workflowRevisionRef.current = response.revision;
                const saved = recordToWorkflow(response.data);
                await commitWorkflows([saved, ...committedWorkflowsRef.current.filter((item) => item.id !== saved.id)]);
                setRunningWorkflow((value) => value?.id === saved.id ? saved : value);
            }, true);
            if (!isWorkflowSessionCurrent()) return;
            if (agentDraft?.id === workflow.id) {
                await cleanupAgentReferences();
                if (!isWorkflowSessionCurrent()) return;
                setAgentDraft((value) => value?.id === workflow.id ? null : value);
            }
            setEditingWorkflow((value) => value === workflow ? null : value);
            message.success("工作流已保存");
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(workspaceErrorMessage(error, "工作流保存失败"));
        } finally {
            if (isWorkflowSessionCurrent()) {
                workflowSavePendingRef.current = false;
                setWorkflowSaving(false);
            }
        }
    };

    const duplicateWorkflow = async (workflow: CreativeWorkflow) => {
        if (workflowLoading || !isWorkflowSessionCurrent()) return;
        if (!token || !userId) {
            useUserStore.getState().requestLogin();
            return;
        }
        try {
            await runWorkflowMutation(async () => {
                const now = Date.now();
                const copy = normalizeWorkflow({ ...workflow, id: nanoid(), ownerUserId: undefined, editable: true, scope: "private", name: `${workflow.name} 副本`, createdAt: now, updatedAt: now, lastRunAt: undefined });
                const response = await saveUserWorkflow(token, workflowToRecord(copy), workflowRevisionRef.current);
                if (!isWorkflowSessionCurrent()) return;
                workflowRevisionRef.current = response.revision;
                const saved = recordToWorkflow(response.data);
                await commitWorkflows([saved, ...committedWorkflowsRef.current.filter((item) => item.id !== saved.id)]);
            }, true);
            if (isWorkflowSessionCurrent()) message.success("工作流已复制");
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(workspaceErrorMessage(error, "工作流复制失败"));
        }
    };

    const deleteWorkflow = async (workflow: CreativeWorkflow) => {
        if (workflowLoading || !isWorkflowSessionCurrent()) return;
        const revision = workflowRevisionRef.current;
        await modal.confirm({
            title: "删除工作流",
            content: `确定删除「${workflow.name}」吗？工作流模板会被移除，已生成的图片历史不受影响。`,
            okText: "删除",
            cancelText: "取消",
            okButtonProps: { danger: true },
            onOk: async () => {
                try {
                    await runWorkflowMutation(async () => {
                        const saved = await deleteUserWorkflow(token, workflow.id, revision);
                        if (!isWorkflowSessionCurrent()) return;
                        workflowRevisionRef.current = saved.revision;
                        await commitWorkflows(committedWorkflowsRef.current.filter((item) => item.id !== workflow.id));
                    }, true);
                    if (!isWorkflowSessionCurrent()) return;
                    setRunningWorkflow((value) => value?.id === workflow.id ? null : value);
                    setEditingWorkflow((value) => value?.id === workflow.id ? null : value);
                    message.success("工作流已删除");
                } catch (error) {
                    if (isWorkflowSessionCurrent()) message.error(workspaceErrorMessage(error, "工作流删除失败"));
                    throw error;
                }
            },
        });
    };

    const runWorkflowAgent = async () => {
        const text = agentPrompt.trim();
        if (!text) {
            message.error("请输入工作流需求");
            return;
        }
        if (!token) {
            useUserStore.getState().requestLogin();
            return;
        }
        setAgentLoading(true);
        try {
            const textModel = agentTextModel || effectiveConfig.textModel || effectiveConfig.model;
            const textChannelId = agentTextChannelId || effectiveConfig.textChannelId;
            const textConfig = { ...effectiveConfig, model: textModel, textModel, textChannelId, activeChannelId: textChannelId };
            if (!isAiConfigReady(textConfig, textModel)) {
                openUserSettings("models", true);
                return;
            }
            const localChannel = null;
            const referenceDataUrls = await Promise.all(agentReferences.map((image) => imageToDataUrl(image)));
            if (!isWorkflowSessionCurrent()) return;
            const result = await draftUserWorkflow<Partial<CreativeWorkflow>>(token, {
                prompt: text,
                scope: agentScope,
                model: textModel,
                channelId: textChannelId,
                channelMode: effectiveConfig.channelMode,
                protocol: channelProtocolForConfig(textConfig),
                baseUrl: localChannel?.baseUrl,
                apiKey: localChannel?.apiKey,
                references: referenceDataUrls.filter(Boolean),
            });
            if (!isWorkflowSessionCurrent()) return;
            setAgentDraft(normalizeAgentDraft(result.draft, effectiveConfig, agentScope));
            setAgentWarnings(result.warnings || []);
        } catch (error) {
            if (isWorkflowSessionCurrent()) message.error(getErrorMessage(error, "工作流 Agent 生成失败"));
        } finally {
            if (isWorkflowSessionCurrent()) setAgentLoading(false);
        }
    };

    const applyAgentDraft = () => {
        if (!agentDraft) return;
        setEditingWorkflow(agentDraft);
        setAgentOpen(false);
    };

    const runWorkflow = async () => {
        if (!runningWorkflow) return;
        const missing = runningWorkflow.variables.find((item) => item.required && !String(inputValues[item.key] || "").trim());
        if (missing) {
            message.error(`请填写 ${missing.label}`);
            return;
        }
        if (runningWorkflow.mode === "multi_image_series") {
            await generateSeriesPromptDrafts();
            return;
        }
        void startWorkflowImageTask(runningWorkflow, renderedPrompt, { ...inputValues }, [...workflowReferences]);
    };

    const generateSeriesPromptDrafts = async () => {
        if (!runningWorkflow) return;
        const promptModel = runningWorkflow.seriesConfig.promptModel || effectiveConfig.textModel || effectiveConfig.model;
        const promptChannelId = runningWorkflow.seriesConfig.promptChannelId || effectiveConfig.textChannelId;
        const textConfig = { ...effectiveConfig, model: promptModel, textModel: promptModel, textChannelId: promptChannelId, activeChannelId: promptChannelId, systemPrompt: effectiveConfig.systemPrompts.workflow || effectiveConfig.systemPrompt };
        if (!isAiConfigReady(textConfig, promptModel)) {
            message.warning("请先完成文本模型配置");
            openUserSettings("models", true);
            return;
        }
        setSeriesDraftLoading(true);
        const runnerLoad = runnerLoadRef.current;
        try {
            const count = Math.max(1, Math.min(20, Number(runningWorkflow.seriesConfig.targetCount) || Number(runningWorkflow.config.count) || 4));
            const answer = await requestImageQuestion(textConfig, [{ role: "user", content: buildSeriesPromptDraftRequest(runningWorkflow, renderedPrompt, count, inputValues) }], () => {});
            if (!isWorkflowSessionCurrent() || runnerLoadRef.current !== runnerLoad) return;
            const drafts = parseSeriesPromptDrafts(answer, count, renderedPrompt);
            setSeriesDrafts(drafts);
            message.success("多图提示词已生成，请审核后生成图片");
            if (runningWorkflow.seriesConfig.reviewRequired === false) {
                window.setTimeout(() => {
                    if (!isWorkflowSessionCurrent() || runnerLoadRef.current !== runnerLoad) return;
                    drafts.forEach((draft, index) => void runSeriesDraft(draft, index));
                }, 0);
            }
        } catch (error) {
            if (isWorkflowSessionCurrent() && runnerLoadRef.current === runnerLoad) message.error(getErrorMessage(error, "多图提示词生成失败"));
        } finally {
            if (isWorkflowSessionCurrent() && runnerLoadRef.current === runnerLoad) setSeriesDraftLoading(false);
        }
    };

    const updateSeriesDraft = (id: string, patch: Partial<SeriesPromptDraft>) => {
        setSeriesDrafts((value) => value.map((item) => (item.id === id ? { ...item, ...patch } : item)));
    };

    const moveSeriesDraft = (id: string, direction: -1 | 1) => {
        setSeriesDrafts((value) => {
            const index = value.findIndex((item) => item.id === id);
            const target = index + direction;
            if (index < 0 || target < 0 || target >= value.length) return value;
            const next = [...value];
            [next[index], next[target]] = [next[target], next[index]];
            return next;
        });
    };

    const deleteSeriesDraft = (id: string) => {
        setSeriesDrafts((value) => value.filter((item) => item.id !== id));
    };

    const applySeriesBatchAppend = () => {
        const text = seriesBatchAppend.trim();
        if (!text) {
            message.warning("请输入要追加的批量要求");
            return;
        }
        setSeriesDrafts((value) => value.map((item) => ({ ...item, prompt: `${item.prompt.trim()}\n${text}`.trim(), status: item.status === "success" ? "draft" : item.status })));
        setSeriesBatchAppend("");
    };

    const runSeriesDraft = (draft: SeriesPromptDraft, index: number) => {
        if (!runningWorkflow || draft.status === "running" || !draft.prompt.trim()) return Promise.resolve();
        updateSeriesDraft(draft.id, { status: "running", error: undefined });
        return startWorkflowImageTask(runningWorkflow, draft.prompt.trim(), { ...inputValues }, [...workflowReferences], 1, draft.id, draft.title || `第 ${index + 1} 张`, index + 1);
    };

    const runAllSeriesDrafts = async () => {
        if (!runningWorkflow) return;
        const drafts = activeSeriesDrafts.filter((item) => item.prompt.trim() && item.status !== "running");
        if (!drafts.length) {
            message.warning("没有可生成的提示词");
            return;
        }
        const concurrency = Math.max(1, Math.min(6, Number(runningWorkflow.seriesConfig.concurrency) || 3));
        for (let index = 0; index < drafts.length; index += concurrency) {
            const batch = drafts.slice(index, index + concurrency);
            await Promise.all(
                batch.map((draft) =>
                    runSeriesDraft(
                        draft,
                        Math.max(
                            0,
                            seriesDrafts.findIndex((item) => item.id === draft.id),
                        ),
                    ),
                ),
            );
        }
    };

    const startWorkflowImageTask = (
        workflow: CreativeWorkflow,
        promptSnapshot: string,
        inputSnapshot: Record<string, string>,
        referencesSnapshot: ReferenceImage[],
        countOverride?: number,
        seriesDraftId?: string,
        seriesTitle?: string,
        seriesIndex?: number,
    ) => {
        if (!isWorkflowSessionCurrent()) return;
        if (workflowLoading || workflowRevisionRef.current === undefined || !imageHistorySnapshotRef.current) {
            setSnapshotNotice("请先刷新并加载工作流及图片历史快照，再启动生成。");
            return;
        }
        const runtime = resolveWorkflowRuntime(workflow, effectiveConfig);
        const model = runtime.model;
        const runConfig = buildRunConfig(effectiveConfig, workflow.config, runtime);
        if (!isAiConfigReady(runConfig, model)) {
            message.warning("请先完成 API 配置");
            openUserSettings("models", true);
            return;
        }

        const startedAt = Date.now();
        const performanceStartedAt = performance.now();
        const count = Math.max(1, Math.min(10, countOverride || Number(runConfig.count) || 1));
        const taskId = nanoid();
        const taskConfig = { ...workflow.config, model, imageModel: model, imageChannelId: runtime.channelId, apiMode: runtime.apiMode, count: String(count) };
        onWorkflowTaskStarted?.({
            taskId,
            workflowId: workflow.id,
            workflowName: workflow.name,
            prompt: promptSnapshot,
            inputs: inputSnapshot,
            references: referencesSnapshot,
            model,
            apiMode: runtime.apiMode,
            config: taskConfig,
            count,
            startedAt,
        });
        setWorkflowTasks((value) => [
            {
                id: taskId,
                status: "running",
                workflowId: workflow.id,
                workflowName: workflow.name,
                prompt: promptSnapshot,
                inputs: inputSnapshot,
                references: referencesSnapshot,
                model,
                apiMode: runtime.apiMode,
                config: taskConfig,
                count,
                startedAt,
                images: [],
                seriesTitle,
                seriesIndex,
            },
            ...value,
        ]);
        if (runConfig.channelMode === "remote") {
            return createWorkflowImageTasks({ taskId, workflow, prompt: promptSnapshot, inputSnapshot, references: referencesSnapshot, runConfig, taskConfig, model, count, startedAt, seriesDraftId, seriesTitle, seriesIndex });
        }
        return executeWorkflowTask({ taskId, workflow, prompt: promptSnapshot, inputSnapshot, references: referencesSnapshot, runConfig, taskConfig, model, count, startedAt, performanceStartedAt, seriesDraftId, seriesTitle, seriesIndex });
    };

    const saveWorkflowTaskLogs = async (logs: ImageHistoryLog[]) => {
        if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
        const history = imageHistorySnapshotRef.current;
        let categories = history?.data.categories || [];
        let categoriesChanged = false;
        const categorized = logs.map((log) => {
            const name = log.workflowName.trim();
            if (!name) return log;
            let category = categories.find((item) => item.name === name);
            if (!category) {
                category = { id: nanoid(), name, createdAt: Date.now() };
                categories = [...categories, category];
                categoriesChanged = true;
            }
            return { ...log, categoryIds: [...new Set([...log.categoryIds, category.id])] };
        });
        if (categoriesChanged) {
            const saved = await syncUserImageHistory(token, { ...history?.data, categories });
            if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
            imageHistorySnapshotRef.current = saved;
            categories = saved.data.categories || [];
        }
        const remoteLogs = await saveImageGenerationLogs(token, categorized.map(serializeHistoryLog));
        if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
        const requestedIds = new Set(logs.map((log) => log.id));
        const savedLogs = remoteLogs.data.filter((log) => requestedIds.has(log.id));
        if (savedLogs.length !== requestedIds.size) throw new Error("服务端未返回完整的图片历史记录");
        const logCache = getUserLocalForage("image_generation_logs", userId);
        await Promise.all(savedLogs.map((log) => logCache.setItem(log.id, serializeHistoryLog(log))));
        if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
        await getUserLocalForage("image_generation_categories", userId).setItem(CATEGORY_STORE_KEY, categories);
        if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
        return savedLogs;
    };

    const createWorkflowImageTasks = async ({
        taskId,
        workflow,
        prompt,
        inputSnapshot,
        references,
        runConfig,
        taskConfig,
        model,
        count,
        startedAt,
        seriesDraftId,
        seriesTitle,
        seriesIndex,
    }: {
        taskId: string;
        workflow: CreativeWorkflow;
        prompt: string;
        inputSnapshot: Record<string, string>;
        references: ReferenceImage[];
        runConfig: AiConfig;
        taskConfig: WorkflowGenerationConfig;
        model: string;
        count: number;
        startedAt: number;
        seriesDraftId?: string;
        seriesTitle?: string;
        seriesIndex?: number;
    }) => {
        try {
            const taskLogs = Array.from({ length: count }, (_, index) => {
                const id = nanoid();
                const clientTaskId = `client_workflow_image_task_${taskId}_${index}`;
                return buildImageHistoryLog({
                    id,
                    workflow,
                    prompt,
                    config: { ...taskConfig, channelMode: runConfig.channelMode, activeChannelId: runConfig.activeChannelId },
                    model,
                    images: [],
                    durationMs: 0,
                    inputs: inputSnapshot,
                    references,
                    categoryIds: [],
                    seriesTitle,
                    seriesIndex,
                    status: "生成中",
                    task: { id: clientTaskId, status: "queued", progress: 0, source: "workflow", source_id: id, createdAt: startedAt.toString(), created_at: startedAt.toString() },
                });
            });
            const settled = await Promise.allSettled(taskLogs.map((log, index) => createCanvasImageTask({ ...runConfig, seedIndex: index, seedCount: count, count: "1" }, prompt, references, { source: "workflow", sourceId: log.id, clientTaskId: log.task!.id })));
            if (!isWorkflowSessionCurrent()) return;
            const logs = settled.map((result, index): ImageHistoryLog => {
                if (result.status === "fulfilled") return workflowHistoryLogFromTask(taskLogs[index], result.value);
                if (result.reason instanceof PendingGenerationTaskError) return { ...taskLogs[index], task: { ...taskLogs[index].task!, id: result.reason.taskId }, taskNotice: result.reason.message, lastPolledAt: Date.now() };
                return { ...taskLogs[index], status: "失败", durationMs: Date.now() - startedAt, failCount: 1, errors: [getErrorMessage(result.reason, "工作流图片任务创建失败")], lastPolledAt: Date.now() };
            });
            const uncertainty = logs.flatMap((log) => log.taskNotice ? [log.taskNotice] : []).join("；");
            const hasPendingTasks = logs.some((log) => log.status === "生成中");
            if (settled.some((result) => result.status === "fulfilled") || hasPendingTasks) setWorkflowTasks((value) => value.map((task) => task.id === taskId ? { ...task, taskLogs: logs, taskNotice: uncertainty || undefined, seriesDraftId } : task));
            try {
                await runWorkflowMutation(() => saveWorkflowTaskLogs(logs), true);
            } catch (error) {
                if (!hasPendingTasks) throw error;
                if (isWorkflowSessionCurrent()) {
                    const notice = `${uncertainty ? `${uncertainty} ` : ""}任务记录保存失败，已保留任务 ID 并继续查询，请勿重复生成：${workspaceErrorMessage(error, "请刷新历史确认")}`;
                    setWorkflowTasks((value) => value.map((task) => task.id === taskId ? { ...task, taskNotice: notice } : task));
                    message.warning(notice);
                }
                return;
            }
            if (!isWorkflowSessionCurrent()) return;
            onGenerationLogSaved?.();
            const createdCount = settled.filter((item, index) => item.status === "fulfilled" && logs[index].status !== "失败").length;
            const pendingCount = settled.filter((item) => item.status === "rejected" && item.reason instanceof PendingGenerationTaskError).length;
            const failures = logs.flatMap((log) => log.status === "失败" ? log.errors : []);
            if (!createdCount && !pendingCount) throw new Error(failures.join("；"));
            if (uncertainty) message.warning(uncertainty);
            if (failures.length) message.warning(`${createdCount ? `已创建 ${createdCount} 个工作流图片任务；` : ""}部分任务失败：${logs.filter((log) => log.status === "失败").map((log) => getErrorMessage({ message: log.errors.join("；"), error: log.task }, "工作流图片生成失败")).join("；")}`);
            else if (createdCount) message.success(`已创建 ${createdCount} 个工作流图片任务`);
        } catch (error) {
            if (!isWorkflowSessionCurrent()) return;
            const messageText = workspaceErrorMessage(error, "工作流图片任务创建失败");
            const endedAt = Date.now();
            if (seriesDraftId) updateSeriesDraft(seriesDraftId, { status: "failed", error: messageText });
            setWorkflowTasks((value) => value.map((task) => task.id === taskId ? { ...task, status: "failed", endedAt, durationMs: endedAt - startedAt, error: messageText } : task));
            onWorkflowTaskFailure?.({ taskId, error: messageText, durationMs: endedAt - startedAt, endedAt });
            message.error(messageText);
        }
    };

    const pollWorkflowImageTask = async (workflowTask: WorkflowTask) => {
        const pollingIds = pollingWorkflowTaskIdsRef.current;
        pollingIds.add(workflowTask.id);
        try {
            const pendingLogs = workflowTask.taskLogs!.filter((log) => log.status === "生成中");
            const tasks = await batchCanvasImageTaskStatus({ ...effectiveConfig, channelMode: "remote", ...workflowTask.config }, pendingLogs.map((log) => log.task!.id));
            if (!isWorkflowSessionCurrent()) return;
            const byId = new Map(tasks.map((task) => [task.id, task]));
            const logs = workflowTask.taskLogs!.map((log) => {
                if (log.status !== "生成中") return log;
                const task = byId.get(log.task!.id);
                return task ? workflowHistoryLogFromTask(log, { ...task, progress: task.progress ?? log.task?.progress }) : { ...log, taskNotice: log.taskNotice || `暂时未查询到任务 ${log.task!.id}，尚无法确认提交结果，将继续查询，请勿重复提交。` };
            });
            const taskNotice = logs.flatMap((log) => log.taskNotice ? [log.taskNotice] : []).join("；") || undefined;
            if (logs.some((log) => log.status === "生成中")) {
                setWorkflowTasks((value) => value.map((task) => task.id === workflowTask.id ? { ...task, taskLogs: logs, taskNotice } : task));
                return;
            }
            const endedAt = Date.now();
            const durationMs = endedAt - workflowTask.startedAt;
            const images: WorkflowRunResult[] = logs.flatMap((log) => log.images.map((image) => ({ ...image, imageUrl: image.dataUrl, workflowId: workflowTask.workflowId, workflowName: workflowTask.workflowName, prompt: workflowTask.prompt, createdAt: endedAt })));
            const error = logs.flatMap((log) => log.errors).join("；") || undefined;
            const status = logs.some((log) => log.status === "失败") ? "failed" as const : "success" as const;
            setWorkflowTasks((value) => value.map((task) => task.id === workflowTask.id ? { ...task, status, taskLogs: logs, taskNotice: undefined, images, error, durationMs, endedAt } : task));
            if (workflowTask.seriesDraftId) updateSeriesDraft(workflowTask.seriesDraftId, { status, error, resultIds: images.map((image) => image.id) });
            if (images.length) setRunResults((value) => [...images, ...value]);
            if (status === "failed") onWorkflowTaskFailure?.({ taskId: workflowTask.id, error: error || "工作流图片生成失败", durationMs, endedAt });
            else onWorkflowTaskSuccess?.({ taskId: workflowTask.id, images, durationMs, endedAt });
            onGenerationLogSaved?.();
        } catch (error) {
            if (isWorkflowSessionCurrent()) setWorkflowTasks((value) => value.map((task) => task.id === workflowTask.id ? { ...task, taskNotice: `暂时无法确认工作流图片任务状态，已保留任务 ID 和当前进度，将继续查询：${getErrorMessage(error, "查询失败")}` } : task));
        } finally {
            pollingIds.delete(workflowTask.id);
        }
    };

    const executeWorkflowTask = async ({
        taskId,
        workflow,
        prompt,
        inputSnapshot,
        references,
        runConfig,
        taskConfig,
        model,
        count,
        startedAt,
        performanceStartedAt,
        seriesDraftId,
        seriesTitle,
        seriesIndex,
    }: {
        taskId: string;
        workflow: CreativeWorkflow;
        prompt: string;
        inputSnapshot: Record<string, string>;
        references: ReferenceImage[];
        runConfig: AiConfig;
        taskConfig: WorkflowGenerationConfig;
        model: string;
        count: number;
        startedAt: number;
        performanceStartedAt: number;
        seriesDraftId?: string;
        seriesTitle?: string;
        seriesIndex?: number;
    }) => {
        try {
            const images = await Promise.all(Array.from({ length: count }, () => (references.length ? requestEdit({ ...runConfig, count: "1" }, prompt, references) : requestGeneration({ ...runConfig, count: "1" }, prompt))));
            if (!isWorkflowSessionCurrent()) return;
            const flattened = images.flat();
            if (!flattened.length) throw new Error("接口没有返回图片");
            const durationMs = performance.now() - performanceStartedAt;
            const storedImages = await Promise.all(
                flattened.map(async (image) => {
                    if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
                    const uploaded = await uploadImage(image.dataUrl);
                    return {
                        id: image.id,
                        dataUrl: uploaded.url,
                        storageKey: uploaded.storageKey,
                        durationMs,
                        width: uploaded.width,
                        height: uploaded.height,
                        bytes: uploaded.bytes,
                        mimeType: uploaded.mimeType,
                    };
                }),
            );
            if (!isWorkflowSessionCurrent()) return;
            const log = buildImageHistoryLog({
                workflow,
                prompt,
                config: taskConfig,
                model,
                images: storedImages,
                durationMs,
                inputs: inputSnapshot,
                references,
                categoryIds: [],
                seriesTitle,
                seriesIndex,
            });
            const finishedAt = Date.now();
            setWorkflowTasks((value) => value.map((task) => task.id === taskId ? {
                ...task,
                images: storedImages.map((image) => ({
                    ...image,
                    imageUrl: image.dataUrl,
                    workflowId: workflow.id,
                    workflowName: workflow.name,
                    prompt,
                    createdAt: finishedAt,
                })),
            } : task));
            const savedLogs = await runWorkflowMutation(async () => {
                const current = committedWorkflowsRef.current.find((item) => item.id === workflow.id);
                if (current && current.editable !== false) {
                    const response = await saveUserWorkflow(token, workflowToRecord({ ...current, lastRunAt: finishedAt, updatedAt: finishedAt }), workflowRevisionRef.current);
                    if (!isWorkflowSessionCurrent()) throw new Error("登录状态已变化，请重新操作");
                    workflowRevisionRef.current = response.revision;
                    const savedWorkflow = recordToWorkflow(response.data);
                    await commitWorkflows([savedWorkflow, ...committedWorkflowsRef.current.filter((item) => item.id !== savedWorkflow.id)]);
                    setRunningWorkflow((value) => value?.id === savedWorkflow.id ? savedWorkflow : value);
                }
                const saved = await saveWorkflowTaskLogs([log]);
                return saved;
            }, true);
            if (!isWorkflowSessionCurrent()) return;
            onGenerationLogSaved?.();
            const nextResults = savedLogs.flatMap((saved) => saved.images).map((image) => ({
                id: image.id,
                workflowId: workflow.id,
                workflowName: workflow.name,
                prompt,
                imageUrl: image.dataUrl,
                storageKey: image.storageKey,
                width: image.width,
                height: image.height,
                bytes: image.bytes,
                mimeType: image.mimeType,
                durationMs,
                createdAt: finishedAt,
            }));
            if (seriesDraftId) {
                updateSeriesDraft(seriesDraftId, { status: "success", resultIds: nextResults.map((image) => image.id) });
            }
            setWorkflowTasks((value) =>
                value.map((task) =>
                    task.id === taskId
                        ? {
                              ...task,
                              status: "success",
                              endedAt: finishedAt,
                              durationMs,
                              images: nextResults,
                          }
                        : task,
                ),
            );
            setRunResults((value) => [...nextResults, ...value]);
            onWorkflowTaskSuccess?.({ taskId, images: nextResults, durationMs, endedAt: finishedAt });
            message.success("工作流运行完成，结果已写入生图历史");
        } catch (error) {
            if (!isWorkflowSessionCurrent()) return;
            const finishedAt = Date.now();
            const messageText = workspaceErrorMessage(error, "工作流运行失败");
            if (seriesDraftId) {
                updateSeriesDraft(seriesDraftId, { status: "failed", error: messageText });
            }
            setWorkflowTasks((value) =>
                value.map((task) =>
                    task.id === taskId
                        ? {
                              ...task,
                              status: "failed",
                              endedAt: finishedAt,
                              durationMs: finishedAt - startedAt,
                              error: messageText,
                          }
                        : task,
                ),
            );
            onWorkflowTaskFailure?.({ taskId, error: messageText, durationMs: finishedAt - startedAt, endedAt: finishedAt });
            message.error(getErrorMessage(messageText));
        }
    };

    const WorkspaceRoot = embedded ? "section" : "main";
    const WorkspaceHeading = embedded ? "h2" : "h1";
    const workspaceUnavailable = workflowLoading || workflowRevisionRef.current === undefined || !imageHistorySnapshotRef.current;
    const refreshDisabled = workflowLoading || workflowSaving || agentLoading || runningTaskCount > 0;
    const refreshNotice = snapshotNotice ? <Alert type="warning" showIcon className="mb-3" title={snapshotNotice} action={<Button size="small" disabled={refreshDisabled} onClick={refreshWorkspace}>刷新</Button>} /> : null;

    return (
        <WorkspaceRoot aria-label="创作工作流" className="h-full min-h-0 overflow-hidden text-[var(--workspace-ink)]">
            <div className={`thin-scrollbar h-full min-h-0 overflow-y-auto ${embedded ? "p-4" : "mx-auto max-w-7xl px-4 pb-4"} flex flex-col gap-4`}>
                <section
                    className={`${embedded ? "justify-between gap-3 border-b border-[var(--workspace-border)] pb-4" : "z-10 min-h-14 shrink-0 content-center gap-x-4 gap-y-2 py-2 pr-[var(--account-reserve,0px)] [background:var(--workspace-backdrop)] lg:sticky lg:top-0"} flex flex-wrap items-center`}
                >
                    <div className="min-w-0">
                        <WorkspaceHeading className="!m-0 flex items-center gap-2 text-lg font-semibold">
                            <WandSparkles className="size-5" />
                            创作工作流
                        </WorkspaceHeading>
                        {embedded ? <p className="mt-1 text-sm text-[var(--workspace-muted)] ">选择模板并启动任务，结果会写入生图历史。</p> : null}
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        <Select className={embedded ? "w-36" : "w-28"} value={workflowCategory} options={[{ value: "all", label: "全部分类" }, ...workflowCategories.map((category) => ({ value: category, label: category }))]} onChange={setWorkflowCategory} />
                        <Input.Search allowClear placeholder="搜索名称、分类、描述" className={embedded ? "w-72 max-w-full" : undefined} style={embedded ? undefined : { width: 160, maxWidth: "100%" }} value={query} onChange={(event) => setQuery(event.target.value)} />
                        <Button loading={workflowLoading} disabled={refreshDisabled || !token || !userId} onClick={refreshWorkspace}>刷新</Button>
                        <Button disabled={workspaceUnavailable} icon={<Bot className="size-4" />} onClick={() => setAgentOpen(true)}>
                            AI 创建
                        </Button>
                        <Button disabled={workspaceUnavailable} icon={<Layers3 className="size-4" />} onClick={() => setEditingWorkflow(createBlankWorkflow(effectiveConfig, "multi_image_series"))}>
                            新建多图
                        </Button>
                        <Button disabled={workspaceUnavailable} type="primary" icon={<Plus className="size-4" />} onClick={() => setEditingWorkflow(createBlankWorkflow(effectiveConfig))}>
                            新建工作流
                        </Button>
                    </div>
                </section>
                {refreshNotice}

                <section className={`${embedded ? "grid-cols-1 md:grid-cols-2 xl:grid-cols-3" : "grid-cols-1 sm:grid-cols-2 xl:grid-cols-3"} grid gap-3`}>
                    {filteredWorkflows.map((workflow) => (
                        <WorkflowCard key={workflow.id} workflow={workflow} disabled={workspaceUnavailable} onRun={() => openRunner(workflow)} onEdit={() => setEditingWorkflow(workflow)} onCopy={() => void duplicateWorkflow(workflow)} onDelete={() => deleteWorkflow(workflow)} />
                    ))}
                    {!filteredWorkflows.length ? (
                        <div className="col-span-full rounded-lg border border-dashed border-[var(--workspace-border)] bg-[var(--workspace-surface)] py-14  ">
                            {workflowLoading ? <div className="flex items-center justify-center gap-2 text-sm text-[var(--workspace-muted)]"><LogoLoader size={16} />正在加载工作流</div> : workflowLoadError ? <div role="alert" className="flex items-center justify-center gap-2 px-4 text-sm text-[var(--ant-color-error)]"><AlertCircle className="size-4 shrink-0" style={{ color: "var(--ant-color-error)" }} />工作流加载失败：{workflowLoadError}</div> : <Empty description="暂无工作流" />}
                        </div>
                    ) : null}
                </section>

                {!hideTaskList && workflowTasks.length ? (
                    <section className="space-y-3">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2 text-base font-semibold">
                                <LogoLoader size={16} />
                                工作流任务
                                <Tag className="m-0">{workflowTasks.length} 个</Tag>
                                {runningTaskCount ? (
                                    <Tag className="m-0" color="processing">
                                        {runningTaskCount} 运行中
                                    </Tag>
                                ) : null}
                            </div>
                            <Button size="small" onClick={() => setWorkflowTasks((value) => value.filter((task) => task.status === "running"))}>
                                清理已完成
                            </Button>
                        </div>
                        <div className="grid grid-cols-1 gap-3 lg:grid-cols-2 2xl:grid-cols-3">
                            {workflowTasks.map((task) => (
                                <WorkflowTaskCard key={task.id} task={task} now={now} onCopyPrompt={() => void navigator.clipboard.writeText(task.prompt)} onDownload={(image, index) => void downloadWorkflowImage(image.imageUrl, `workflow-task-${index + 1}.png`)} />
                            ))}
                        </div>
                    </section>
                ) : null}

                {!hideTaskList && runResults.length ? (
                    <section className="space-y-3">
                        <div className="flex items-center gap-2 text-base font-semibold">
                            <Sparkles className="size-4" />
                            最近运行结果
                            <Tag className="m-0">{runResults.length} 张</Tag>
                        </div>
                        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
                            {runResults.map((result, index) => (
                                <div key={result.id} className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)]  ">
                                    <ControlledPreviewImage thumbnail={640} src={result.imageUrl} alt={result.workflowName} className="aspect-[4/3] object-cover" />
                                    <div className="space-y-1 p-2 text-xs">
                                        <div className="line-clamp-1 font-medium">{result.workflowName}</div>
                                        <div className="flex flex-wrap gap-1 text-[var(--workspace-muted)]">
                                            <Tag className="m-0 text-[10px]">
                                                {result.width}x{result.height}
                                            </Tag>
                                            <Tag className="m-0 text-[10px]">{formatBytes(result.bytes)}</Tag>
                                            <Tag className="m-0 text-[10px]">{formatDuration(result.durationMs)}</Tag>
                                        </div>
                                        <div className="flex justify-end gap-1">
                                            <Button aria-label="复制提示词" size="small" icon={<Copy className="size-3.5" />} onClick={() => void navigator.clipboard.writeText(result.prompt)} />
                                            <Button aria-label="下载媒体" size="small" icon={<Download className="size-3.5" />} onClick={() => void downloadWorkflowImage(result.imageUrl, `workflow-${index + 1}.png`)} />
                                        </div>
                                    </div>
                                </div>
                            ))}
                        </div>
                    </section>
                ) : null}
            </div>

            <WorkflowEditorModal
                open={Boolean(editingWorkflow)}
                workflow={editingWorkflow}
                saving={workflowSaving || workflowLoading}
                syncNotice={refreshNotice}
                modelConfig={effectiveConfig}
                theme={theme}
                onChange={setEditingWorkflow}
                onCancel={() => setEditingWorkflow(null)}
                onSave={(workflow) => void saveWorkflow(workflow)}
            />
            <Modal title="AI 创建工作流" open={agentOpen} width={980} onCancel={() => setAgentOpen(false)} footer={null} destroyOnHidden>
                {refreshNotice}
                <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
                    <div className="space-y-3">
                        <div className="flex items-center justify-between gap-3">
                            <div className="text-sm font-medium">描述你要沉淀的创作流程</div>
                            <div className="flex min-w-0 items-center gap-2">
                                <div className="hidden min-w-[220px] max-w-[360px] sm:block">
                                    <ModelPicker
                                        config={effectiveConfig}
                                        fullWidth
                                        capability="text"
                                        value={agentModel}
                                        channelId={agentChannelId}
                                        placeholder="选择 Agent 文本模型"
                                        onChange={(model, channelId) => {
                                            setAgentTextModel(model);
                                            setAgentTextChannelId(channelId || "");
                                        }}
                                        onMissingConfig={() => openUserSettings("models", true)}
                                    />
                                </div>
                                <div
                                    className="hidden min-w-0 max-w-[220px] truncate rounded-md border border-[var(--workspace-border)] px-2 py-1 text-xs text-[var(--workspace-muted)]   lg:block"
                                    title={`${agentModelInfo.channelName} · ${agentModelInfo.modelName}`}
                                >
                                    {agentModelInfo.channelName}
                                </div>
                                <div className="inline-flex rounded-md border border-[var(--workspace-border)] p-0.5 ">
                                    <button
                                        type="button"
                                        title="个人工作流"
                                        aria-label="个人工作流"
                                        aria-pressed={agentScope === "private"}
                                        className={`inline-flex size-8 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] ${agentScope === "private" ? "bg-[var(--workspace-selected)] text-[var(--workspace-ink)]  " : "text-[var(--workspace-muted)]"}`}
                                        onClick={() => setAgentScope("private")}
                                    >
                                        <LockKeyhole className="size-4" />
                                    </button>
                                    <button
                                        type="button"
                                        title="公开工作流"
                                        aria-label="公开工作流"
                                        aria-pressed={agentScope === "public"}
                                        className={`inline-flex size-8 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] ${agentScope === "public" ? "bg-[var(--workspace-selected)] text-[var(--workspace-ink)]  " : "text-[var(--workspace-muted)]"}`}
                                        onClick={() => setAgentScope("public")}
                                    >
                                        <Globe2 className="size-4" />
                                    </button>
                                </div>
                            </div>
                        </div>
                        <div className="sm:hidden">
                            <ModelPicker
                                config={effectiveConfig}
                                fullWidth
                                capability="text"
                                value={agentModel}
                                channelId={agentChannelId}
                                placeholder="选择 Agent 文本模型"
                                onChange={(model, channelId) => {
                                    setAgentTextModel(model);
                                    setAgentTextChannelId(channelId || "");
                                }}
                                onMissingConfig={() => openUserSettings("models", true)}
                            />
                        </div>
                        <Input.TextArea
                            value={agentPrompt}
                            autoSize={{ minRows: 14, maxRows: 22 }}
                            placeholder="例如：创建一个电商海报工作流，只需要输入产品名称、核心卖点、活动信息，固定商业摄影质感和营销文案结构。"
                            onChange={(event) => setAgentPrompt(event.target.value)}
                        />
                        <div className="rounded-lg border border-[var(--workspace-border)] p-3 ">
                            <div className="flex items-center justify-between gap-3">
                                <div>
                                    <div className="text-sm font-medium">参考图</div>
                                    <div className="mt-1 text-xs text-[var(--workspace-muted)]">可上传样例图，作为创建工作流的视觉参考。</div>
                                </div>
                                <div className="flex gap-2">
                                    <Button size="small" onClick={() => setAgentAssetPickerOpen(true)}>
                                        我的素材
                                    </Button>
                                    <Button size="small" onClick={() => agentReferenceInputRef.current?.click()}>
                                        上传
                                    </Button>
                                </div>
                            </div>
                            <input
                                ref={agentReferenceInputRef}
                                type="file"
                                accept="image/*"
                                multiple
                                className="hidden"
                                onChange={(event) => {
                                    const input = event.currentTarget;
                                    void addAgentReferences(input.files).finally(() => {
                                        input.value = "";
                                    });
                                }}
                            />
                            {agentReferences.length ? (
                                <div className="mt-3 grid grid-cols-5 gap-2">
                                    {agentReferences.map((image) => (
                                        <div key={image.id} className="group relative overflow-hidden rounded-md border border-[var(--workspace-border)] ">
                                            <ControlledImage thumbnail={640} src={image.dataUrl} alt={image.name} className="aspect-square w-full object-cover" />
                                            <button
                                                type="button"
                                                className="absolute right-1 top-1 grid size-6 place-items-center rounded bg-[var(--workspace-surface)] text-[var(--workspace-ink)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)]"
                                                onClick={() => void removeAgentReference(image.id)}
                                                aria-label="删除参考图"
                                            >
                                                <Trash2 className="size-3.5" />
                                            </button>
                                        </div>
                                    ))}
                                </div>
                            ) : null}
                        </div>
                        <Button block type="primary" loading={agentLoading} icon={<Sparkles className="size-4" />} onClick={() => void runWorkflowAgent()}>
                            生成工作流草稿
                        </Button>
                    </div>
                    <aside className="space-y-3 rounded-lg border border-[var(--workspace-border)] p-3 ">
                        <div className="text-sm font-medium">草稿预览</div>
                        {agentDraft ? (
                            <>
                                <div>
                                    <div className="text-base font-semibold">{agentDraft.name}</div>
                                    <div className="mt-1 flex flex-wrap gap-1">
                                        <Tag className="m-0">{agentDraft.category || "未分类"}</Tag>
                                        <Tag className="m-0">{agentDraft.variables.length} 个变量</Tag>
                                        <Tag className="m-0">{agentDraft.scope === "public" ? "公开" : "个人"}</Tag>
                                    </div>
                                </div>
                                <p className="text-sm text-[var(--workspace-muted)] ">{agentDraft.description || "暂无描述"}</p>
                                <div className="max-h-60 overflow-y-auto rounded-md bg-[var(--workspace-surface-muted)] p-3 text-xs ">
                                    <div className="whitespace-pre-wrap">{agentDraft.config.promptTemplate}</div>
                                </div>
                                {agentWarnings.length ? (
                                    <div className="space-y-1 text-xs text-[var(--ant-color-warning)] ">
                                        {agentWarnings.map((item) => (
                                            <div key={item}>{item}</div>
                                        ))}
                                    </div>
                                ) : null}
                                <Button block type="primary" onClick={applyAgentDraft}>
                                    应用到编辑器
                                </Button>
                            </>
                        ) : (
                            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="生成后在这里预览草稿" />
                        )}
                    </aside>
                </div>
            </Modal>
            <Modal title={runningWorkflow?.name || "运行工作流"} open={Boolean(runningWorkflow)} width={980} onCancel={closeRunner} footer={null} destroyOnHidden>
                {refreshNotice}
                {runningWorkflow ? (
                    <div className="grid gap-4 lg:grid-cols-[360px_minmax(0,1fr)]">
                        <div className="space-y-3">
                            <div className="rounded-lg border border-[var(--workspace-border)] p-3 ">
                                <div className="text-sm font-medium">变量输入</div>
                                <div className="mt-3 space-y-3">
                                    {runningWorkflow.variables.map((variable) => (
                                        <WorkflowVariableInput key={variable.id} variable={variable} value={inputValues[variable.key] || ""} onChange={(value) => setInputValues((current) => ({ ...current, [variable.key]: value }))} />
                                    ))}
                                    {!runningWorkflow.variables.length ? <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="此工作流没有变量" /> : null}
                                </div>
                            </div>
                            <div className="rounded-lg border border-[var(--workspace-border)] p-3 ">
                                <div className="flex items-center justify-between gap-3">
                                    <div className="text-sm font-medium">参考图</div>
                                    <div className="flex gap-2">
                                        <Button size="small" onClick={() => setWorkflowAssetPickerOpen(true)}>
                                            我的素材
                                        </Button>
                                        <Button size="small" onClick={() => workflowReferenceInputRef.current?.click()}>
                                            上传
                                        </Button>
                                    </div>
                                </div>
                                <input
                                    ref={workflowReferenceInputRef}
                                    type="file"
                                    accept="image/*"
                                    multiple
                                    className="hidden"
                                    onChange={(event) => {
                                        const input = event.currentTarget;
                                        void addWorkflowReferences(input.files).finally(() => {
                                            input.value = "";
                                        });
                                    }}
                                />
                                {workflowReferences.length ? (
                                    <div className="mt-3 grid grid-cols-4 gap-2">
                                        {workflowReferences.map((image) => (
                                            <div key={image.id} className="group relative overflow-hidden rounded-md border border-[var(--workspace-border)] ">
                                                <ControlledImage thumbnail={640} src={image.dataUrl} alt={image.name} className="aspect-square w-full object-cover" />
                                                <button
                                                    type="button"
                                                    className="absolute right-1 top-1 grid size-6 place-items-center rounded bg-[var(--workspace-surface)] text-[var(--workspace-ink)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)]"
                                                    onClick={() => void removeWorkflowReference(image.id)}
                                                    aria-label="删除参考图"
                                                >
                                                    <Trash2 className="size-3.5" />
                                                </button>
                                            </div>
                                        ))}
                                    </div>
                                ) : (
                                    <div className="mt-3 rounded-md border border-dashed border-[var(--workspace-border)] py-5 text-center text-xs text-[var(--workspace-muted)] ">未添加参考图</div>
                                )}
                            </div>
                            <Button block type="primary" size="large" loading={seriesDraftLoading} icon={runningWorkflow.mode === "multi_image_series" ? <Layers3 className="size-4" /> : <Play className="size-4" />} onClick={() => void runWorkflow()}>
                                {runningWorkflow.mode === "multi_image_series" ? "生成提示词" : "启动任务"}
                            </Button>
                        </div>
                        <div className="space-y-3">
                            <div className="rounded-lg border border-[var(--workspace-border)] p-3 ">
                                <div className="mb-2 flex items-center justify-between">
                                    <span className="text-sm font-medium">生成提示词预览</span>
                                    <Button size="small" icon={<Copy className="size-3.5" />} onClick={() => void navigator.clipboard.writeText(renderedPrompt)}>
                                        复制
                                    </Button>
                                </div>
                                <Typography.Paragraph className="!mb-0 max-h-72 overflow-y-auto whitespace-pre-wrap rounded-md bg-[var(--workspace-surface-muted)] p-3 text-sm ">{renderedPrompt || "填写变量后会在这里预览最终提示词"}</Typography.Paragraph>
                            </div>
                            <div className="grid grid-cols-2 gap-2 text-xs text-[var(--workspace-muted)] ">
                                <InfoPill label="模型" value={resolveWorkflowRuntime(runningWorkflow, effectiveConfig).model} />
                                <InfoPill
                                    label="接口"
                                    value={resolveWorkflowRuntime(runningWorkflow, effectiveConfig).apiMode === "chat" ? "Chat" : resolveWorkflowRuntime(runningWorkflow, effectiveConfig).apiMode === "responses" ? "Responses" : "Images"}
                                />
                                <InfoPill label="尺寸" value={runningWorkflow.config.size || effectiveConfig.size} />
                                <InfoPill
                                    label={runningWorkflow.mode === "multi_image_series" ? "草稿数量" : "数量"}
                                    value={`${runningWorkflow.mode === "multi_image_series" ? runningWorkflow.seriesConfig.targetCount || "4" : runningWorkflow.config.count || "1"} 张`}
                                />
                            </div>
                            {runningWorkflow.mode === "multi_image_series" ? (
                                <div className="rounded-lg border border-[var(--workspace-border)] p-3 ">
                                    <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                                        <div className="flex items-center gap-2 text-sm font-medium">
                                            <Layers3 className="size-4" />
                                            多图提示词
                                            <Tag className="m-0">{seriesDrafts.length} 条</Tag>
                                        </div>
                                        <div className="flex gap-2">
                                            <Button size="small" loading={seriesDraftLoading} onClick={() => void generateSeriesPromptDrafts()}>
                                                重新生成
                                            </Button>
                                            <Button size="small" type="primary" disabled={!activeSeriesDrafts.length} onClick={() => void runAllSeriesDrafts()}>
                                                全部生成
                                            </Button>
                                        </div>
                                    </div>
                                    {seriesDrafts.length ? (
                                        <>
                                            <div className="mb-3 flex gap-2">
                                                <Input value={seriesBatchAppend} placeholder="批量追加要求，例如：统一使用同一套品牌色和字体风格" onChange={(event) => setSeriesBatchAppend(event.target.value)} />
                                                <Button onClick={applySeriesBatchAppend}>批量追加</Button>
                                            </div>
                                            <div className="max-h-[420px] space-y-2 overflow-y-auto pr-1">
                                                {seriesDrafts.map((draft, index) => (
                                                    <SeriesPromptDraftCard
                                                        key={draft.id}
                                                        draft={draft}
                                                        task={workflowTasks.find((task) => task.seriesDraftId === draft.id)?.taskLogs?.find((log) => log.status === "失败")?.task}
                                                        index={index}
                                                        isFirst={index === 0}
                                                        isLast={index === seriesDrafts.length - 1}
                                                        onChange={(patch) => updateSeriesDraft(draft.id, patch)}
                                                        onGenerate={() => void runSeriesDraft(draft, index)}
                                                        onCopy={() => void navigator.clipboard.writeText(draft.prompt)}
                                                        onMoveUp={() => moveSeriesDraft(draft.id, -1)}
                                                        onMoveDown={() => moveSeriesDraft(draft.id, 1)}
                                                        onDelete={() => deleteSeriesDraft(draft.id)}
                                                    />
                                                ))}
                                            </div>
                                        </>
                                    ) : (
                                        <div className="rounded-md border border-dashed border-[var(--workspace-border)] py-10 text-center text-sm text-[var(--workspace-muted)] ">点击“生成提示词”后在这里审核每张图的提示词</div>
                                    )}
                                </div>
                            ) : null}
                        </div>
                    </div>
                ) : null}
            </Modal>
            <AssetPickerModal open={agentAssetPickerOpen} defaultTab="my-assets" onInsert={insertAgentAsset} onClose={() => setAgentAssetPickerOpen(false)} />
            <AssetPickerModal open={workflowAssetPickerOpen} defaultTab="my-assets" onInsert={insertWorkflowAsset} onClose={() => setWorkflowAssetPickerOpen(false)} />
        </WorkspaceRoot>
    );
}

function WorkflowCard({ workflow, disabled, onRun, onEdit, onCopy, onDelete }: { workflow: CreativeWorkflow; disabled: boolean; onRun: () => void; onEdit: () => void; onCopy: () => void; onDelete: () => void }) {
    const editable = workflow.editable !== false;
    return (
        <article className="group flex min-h-[220px] flex-col overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] shadow-sm transition  hover:border-[var(--workspace-border)]    ">
            <div className="h-px bg-[var(--workspace-border)]   " />
            <div className="flex flex-1 flex-col p-3.5">
                <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                        <div className="line-clamp-1 text-base font-semibold">{workflow.name}</div>
                        <div className="mt-1 flex flex-wrap gap-1">
                            <Tag className="m-0">{workflow.category || "未分类"}</Tag>
                            <Tag className="m-0" color={workflow.mode === "multi_image_series" ? "purple" : undefined}>
                                {workflow.mode === "multi_image_series" ? "多图" : "单图"}
                            </Tag>
                            <Tag className="m-0">{workflow.variables.length} 个变量</Tag>
                            <Tag className="m-0" color={workflow.scope === "public" ? "blue" : undefined}>
                                {workflow.scope === "public" ? "公开" : "个人"}
                            </Tag>
                        </div>
                    </div>
                    <Button type="primary" size="small" disabled={disabled} icon={<Play className="size-3.5" />} onClick={onRun}>
                        运行
                    </Button>
                </div>
                <p className="mt-3 line-clamp-2 min-h-10 text-sm text-[var(--workspace-muted)] ">{workflow.description || "暂无描述"}</p>
                <div className="mt-3 rounded-md bg-[var(--workspace-surface-muted)] p-3 text-xs text-[var(--workspace-muted)]  ">
                    <div className="line-clamp-5 whitespace-pre-wrap">{workflow.config.promptTemplate}</div>
                </div>
                <div className="mt-auto flex items-center justify-between gap-2 pt-4 text-xs text-[var(--workspace-muted)]">
                    <span>{workflow.lastRunAt ? `最近运行 ${formatDate(workflow.lastRunAt)}` : `创建于 ${formatDate(workflow.createdAt)}`}</span>
                    <div className="flex gap-1">
                        <Button aria-label="编辑工作流" size="small" disabled={disabled || !editable} icon={<Edit3 className="size-3.5" />} onClick={onEdit} />
                        <Button aria-label="复制工作流" size="small" disabled={disabled} icon={<FilePlus2 className="size-3.5" />} onClick={onCopy} />
                        <Button aria-label="删除" size="small" disabled={disabled || !editable} danger icon={<Trash2 className="size-3.5" />} onClick={onDelete} />
                    </div>
                </div>
            </div>
        </article>
    );
}

function WorkflowTaskCard({ task, now, onCopyPrompt, onDownload }: { task: WorkflowTask; now: number; onCopyPrompt: () => void; onDownload: (image: WorkflowRunResult, index: number) => void }) {
    const elapsedMs = task.status === "running" ? now - task.startedAt : task.durationMs || (task.endedAt || task.startedAt) - task.startedAt;
    const statusView = {
        running: { label: "运行中", color: "processing", icon: <LogoLoader size={16} /> },
        success: { label: "成功", color: "success", icon: <CheckCircle2 className="size-4" /> },
        failed: { label: "失败", color: "error", icon: <AlertCircle className="size-4" /> },
    }[task.status];

    return (
        <article className="overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)]  ">
            <div className="flex items-start justify-between gap-3 border-b border-[var(--workspace-border)] p-3 ">
                <div className="min-w-0">
                    <div className="flex items-center gap-2">
                        <span className="shrink-0 text-[var(--workspace-muted)] ">{statusView.icon}</span>
                        <div className="truncate font-medium">{task.workflowName}</div>
                    </div>
                    <div className="mt-1 flex flex-wrap gap-1">
                        <Tag className="m-0" color={statusView.color}>
                            {statusView.label}
                        </Tag>
                        <Tag className="m-0">{formatDuration(elapsedMs)}</Tag>
                        <Tag className="m-0">{formatDate(task.startedAt)}</Tag>
                    </div>
                </div>
                <Button size="small" icon={<Copy className="size-3.5" />} onClick={onCopyPrompt}>
                    复制提示词
                </Button>
            </div>
            <div className="space-y-3 p-3">
                <div className="line-clamp-2 whitespace-pre-wrap text-sm text-[var(--workspace-muted)] ">{task.prompt}</div>
                <div className="flex flex-wrap gap-1">
                    <Tag className="m-0 text-[10px]">{task.model}</Tag>
                    <Tag className="m-0 text-[10px]">{task.apiMode === "chat" ? "Chat" : task.apiMode === "responses" ? "Responses" : "Images"}</Tag>
                    <Tag className="m-0 text-[10px]">{task.config.size || "auto"}</Tag>
                    <Tag className="m-0 text-[10px]">{task.config.quality || "auto"}</Tag>
                    <Tag className="m-0 text-[10px]">{task.count} 张</Tag>
                </div>
                {Object.keys(task.inputs).length ? (
                    <div className="flex flex-wrap gap-1">
                        {Object.entries(task.inputs)
                            .filter(([, value]) => String(value).trim())
                            .slice(0, 6)
                            .map(([key, value]) => (
                                <Tag key={key} className="m-0 max-w-full text-[10px]">
                                    <span className="font-medium">{key}</span>: <span className="inline-block max-w-48 truncate align-bottom">{String(value)}</span>
                                </Tag>
                            ))}
                    </div>
                ) : null}
                {task.taskNotice ? <div role="status" className="rounded-md bg-[var(--workspace-surface-muted)] px-2.5 py-2 text-xs text-[var(--workspace-muted)]">{task.taskNotice}</div> : null}
                {task.error ? <div className="rounded-md bg-[var(--ant-color-error-bg)] px-2.5 py-2 text-xs text-[var(--ant-color-error)]  ">{getErrorMessage({ message: task.error, error: task.taskLogs?.find((log) => log.status === "失败")?.task }, "工作流执行失败")}<details className="mt-1"><summary className="cursor-pointer">查看错误详情</summary><pre className="max-h-48 overflow-auto whitespace-pre-wrap break-words">{task.error}</pre></details></div> : null}
                {task.images.length ? (
                    <div className="grid grid-cols-2 gap-2 md:grid-cols-3">
                        {task.images.map((image, index) => (
                            <div key={image.id} className="overflow-hidden rounded-md border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)]  ">
                                <ControlledPreviewImage thumbnail={640} src={image.imageUrl} alt={`${task.workflowName} ${index + 1}`} className="aspect-[4/3] object-cover" />
                                <div className="flex items-center justify-between gap-2 px-2 py-1.5 text-[10px] text-[var(--workspace-muted)]">
                                    <span className="truncate">
                                        {image.width}x{image.height} · {formatBytes(image.bytes)}
                                    </span>
                                    <Button aria-label="下载媒体" size="small" icon={<Download className="size-3.5" />} onClick={() => onDownload(image, index)} />
                                </div>
                            </div>
                        ))}
                    </div>
                ) : task.status === "running" ? (
                    <div className="flex h-28 items-center justify-center rounded-md border border-dashed border-[var(--workspace-border)] text-sm text-[var(--workspace-muted)] ">生成中 {formatDuration(elapsedMs)}</div>
                ) : null}
            </div>
        </article>
    );
}

function SeriesPromptDraftCard({
    draft,
    task,
    index,
    isFirst,
    isLast,
    onChange,
    onGenerate,
    onCopy,
    onMoveUp,
    onMoveDown,
    onDelete,
}: {
    draft: SeriesPromptDraft;
    task?: CanvasImageTask;
    index: number;
    isFirst: boolean;
    isLast: boolean;
    onChange: (patch: Partial<SeriesPromptDraft>) => void;
    onGenerate: () => void;
    onCopy: () => void;
    onMoveUp: () => void;
    onMoveDown: () => void;
    onDelete: () => void;
}) {
    const statusView = {
        draft: { label: "待生成", color: undefined },
        running: { label: "生成中", color: "processing" },
        success: { label: "已完成", color: "success" },
        failed: { label: "失败", color: "error" },
    }[draft.status];
    return (
        <article className="rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] p-3  ">
            <div className="mb-2 flex items-center justify-between gap-2">
                <Input value={draft.title} className="max-w-[280px]" placeholder={`第 ${index + 1} 张标题`} onChange={(event) => onChange({ title: event.target.value })} />
                <div className="flex shrink-0 items-center gap-1">
                    <Tag className="m-0" color={statusView.color}>
                        {statusView.label}
                    </Tag>
                    <Button aria-label="复制提示词" size="small" icon={<Copy className="size-3.5" />} onClick={onCopy} />
                    <Button aria-label="上移提示词" size="small" disabled={isFirst} icon={<ArrowUp className="size-3.5" />} onClick={onMoveUp} />
                    <Button aria-label="下移提示词" size="small" disabled={isLast} icon={<ArrowDown className="size-3.5" />} onClick={onMoveDown} />
                    <Button aria-label="删除" size="small" danger icon={<Trash2 className="size-3.5" />} onClick={onDelete} />
                    <Button size="small" type="primary" loading={draft.status === "running"} disabled={draft.status === "success"} icon={<Play className="size-3.5" />} onClick={onGenerate}>
                        生成
                    </Button>
                </div>
            </div>
            <Input.TextArea value={draft.prompt} autoSize={{ minRows: 3, maxRows: 7 }} onChange={(event) => onChange({ prompt: event.target.value, status: draft.status === "success" ? "draft" : draft.status })} />
            {draft.error ? <div className="mt-2 rounded-md bg-[var(--ant-color-error-bg)] px-2.5 py-1.5 text-xs text-[var(--ant-color-error)]  ">{getErrorMessage({ message: draft.error, error: task }, "生成失败")}<details className="mt-1"><summary className="cursor-pointer">查看错误详情</summary><pre className="max-h-48 overflow-auto whitespace-pre-wrap break-words">{draft.error}</pre></details></div> : null}
        </article>
    );
}

function WorkflowEditorModal({
    open,
    workflow,
    saving,
    syncNotice,
    modelConfig,
    theme,
    onChange,
    onCancel,
    onSave,
}: {
    open: boolean;
    workflow: CreativeWorkflow | null;
    saving: boolean;
    syncNotice: ReactNode;
    modelConfig: AiConfig;
    theme: SettingsPanelTheme;
    onChange: (workflow: CreativeWorkflow | null) => void;
    onCancel: () => void;
    onSave: (workflow: CreativeWorkflow) => void;
}) {
    if (!workflow) return null;
    const patch = (next: Partial<CreativeWorkflow>) => onChange({ ...workflow, ...next });
    const patchConfig = (next: Partial<WorkflowGenerationConfig>) => patch({ config: { ...workflow.config, ...next } });
    const patchSeriesConfig = (next: Partial<WorkflowSeriesConfig>) => patch({ seriesConfig: { ...workflow.seriesConfig, ...next } });
    const patchVariable = (id: string, next: Partial<WorkflowVariable>) => patch({ variables: workflow.variables.map((item) => (item.id === id ? normalizeVariable({ ...item, ...next }) : item)) });
    const removeVariable = (id: string) => patch({ variables: workflow.variables.filter((item) => item.id !== id) });

    return (
        <Modal title={workflow.createdAt ? "编辑工作流" : "新建工作流"} open={open} width={1080} onCancel={onCancel} onOk={() => onSave(workflow)} confirmLoading={saving} okText="保存" cancelText="取消" destroyOnHidden>
            {syncNotice}
            <div className="grid max-h-[72vh] gap-4 overflow-y-auto pr-1 lg:grid-cols-[minmax(0,1fr)_360px]">
                <div className="space-y-4">
                    <section className="space-y-3 rounded-lg border border-[var(--workspace-border)] p-3 ">
                        <div className="flex items-center justify-between gap-3">
                            <div className="text-sm font-medium">基础信息</div>
                            <div className="inline-flex rounded-md border border-[var(--workspace-border)] bg-transparent p-0.5 ">
                                <button
                                    type="button"
                                    title="个人工作流"
                                    aria-label="个人工作流"
                                    aria-pressed={workflow.scope !== "public"}
                                    className={`inline-flex size-8 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] transition ${workflow.scope !== "public" ? "bg-[var(--workspace-selected)] text-[var(--workspace-ink)]  " : "text-[var(--workspace-muted)] hover:text-[var(--workspace-ink)]  "}`}
                                    onClick={() => patch({ scope: "private" })}
                                >
                                    <LockKeyhole className="size-4" />
                                </button>
                                <button
                                    type="button"
                                    title="公开工作流"
                                    aria-label="公开工作流"
                                    aria-pressed={workflow.scope === "public"}
                                    className={`inline-flex size-8 items-center justify-center rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--workspace-ring)] transition ${workflow.scope === "public" ? "bg-[var(--workspace-selected)] text-[var(--workspace-ink)]  " : "text-[var(--workspace-muted)] hover:text-[var(--workspace-ink)]  "}`}
                                    onClick={() => patch({ scope: "public" })}
                                >
                                    <Globe2 className="size-4" />
                                </button>
                            </div>
                        </div>
                        <Input value={workflow.name} placeholder="工作流名称" onChange={(event) => patch({ name: event.target.value })} />
                        <Input value={workflow.category} placeholder="分类，例如 电商海报" onChange={(event) => patch({ category: event.target.value })} />
                        <Select value={workflow.mode} options={workflowModeOptions} onChange={(mode) => patch({ mode })} />
                        <Input.TextArea autoSize={{ minRows: 2, maxRows: 4 }} value={workflow.description} placeholder="适用场景说明" onChange={(event) => patch({ description: event.target.value })} />
                    </section>
                    <section className="space-y-3 rounded-lg border border-[var(--workspace-border)] p-3 ">
                        <div className="flex items-center justify-between">
                            <span className="text-sm font-medium">输入变量</span>
                            <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => patch({ variables: [...workflow.variables, createVariable()] })}>
                                添加变量
                            </Button>
                        </div>
                        <div className="space-y-2">
                            {workflow.variables.map((variable) => (
                                <div key={variable.id} className="grid gap-2 rounded-md bg-[var(--workspace-surface-muted)] p-2  lg:grid-cols-[1fr_1fr_120px_auto]">
                                    <Input value={variable.key} placeholder="变量名 product_name" onChange={(event) => patchVariable(variable.id, { key: event.target.value })} />
                                    <Input value={variable.label} placeholder="显示名称" onChange={(event) => patchVariable(variable.id, { label: event.target.value })} />
                                    <Select
                                        value={variable.type}
                                        options={variableTypeOptions}
                                        onChange={(value) => {
                                            const inferredOptions = inferVariableOptions(variable);
                                            patchVariable(variable.id, { type: value, options: value === "select" && !variable.options.length ? inferredOptions : variable.options });
                                        }}
                                    />
                                    <div className="flex items-center gap-2">
                                        <Checkbox checked={variable.required} onChange={(event) => patchVariable(variable.id, { required: event.target.checked })}>
                                            必填
                                        </Checkbox>
                                        <Button aria-label="删除变量" danger size="small" icon={<Trash2 className="size-3.5" />} onClick={() => removeVariable(variable.id)} />
                                    </div>
                                    <div className="lg:col-span-4">
                                        <VariableEditorValueControls variable={variable} onChange={(next) => patchVariable(variable.id, next)} />
                                    </div>
                                </div>
                            ))}
                        </div>
                    </section>
                    <section className="space-y-3 rounded-lg border border-[var(--workspace-border)] p-3 ">
                        <div className="text-sm font-medium">提示词模板</div>
                        <Input.TextArea autoSize={{ minRows: 2, maxRows: 5 }} value={workflow.config.systemPrompt} placeholder="系统提示词，可选" onChange={(event) => patchConfig({ systemPrompt: event.target.value })} />
                        <Input.TextArea autoSize={{ minRows: 7, maxRows: 14 }} value={workflow.config.promptTemplate} placeholder="用户提示词模板，使用 {{变量名}} 插入变量" onChange={(event) => patchConfig({ promptTemplate: event.target.value })} />
                        <Input.TextArea autoSize={{ minRows: 2, maxRows: 4 }} value={workflow.config.negativePrompt} placeholder="负面约束，可选" onChange={(event) => patchConfig({ negativePrompt: event.target.value })} />
                    </section>
                </div>
                <aside className="space-y-3 rounded-lg border border-[var(--workspace-border)] p-3 ">
                    <div className="text-sm font-medium">生成配置</div>
                    <ModelPicker
                        config={modelConfig}
                        fullWidth
                        capability="image"
                        value={workflow.config.imageModel || workflow.config.model}
                        channelId={workflow.config.imageChannelId || modelConfig.imageChannelId}
                        onChange={(value, channelId) => patchConfig({ imageModel: value, model: value, ...(channelId ? { imageChannelId: channelId } : {}) })}
                    />
                    {workflow.mode === "multi_image_series" ? (
                        <div className="space-y-3 rounded-md bg-[var(--workspace-surface-muted)] p-3 text-sm ">
                            <div className="flex items-center gap-2 font-medium">
                                <Layers3 className="size-4" />
                                多图提示词规划
                            </div>
                            <ModelPicker
                                config={modelConfig}
                                fullWidth
                                capability="text"
                                value={workflow.seriesConfig.promptModel || modelConfig.textModel || ""}
                                channelId={workflow.seriesConfig.promptChannelId || modelConfig.textChannelId}
                                placeholder="选择提示词文本模型"
                                onChange={(model, channelId) => patchSeriesConfig({ promptModel: model, promptChannelId: channelId || "" })}
                            />
                            <div className="grid grid-cols-2 gap-2">
                                <Space.Compact className="w-full">
                                    <span className="inline-flex h-8 shrink-0 items-center rounded-l-md border border-r-0 border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] px-2 text-xs text-[var(--workspace-muted)]   ">张数</span>
                                    <Input value={workflow.seriesConfig.targetCount} onChange={(event) => patchSeriesConfig({ targetCount: event.target.value })} />
                                </Space.Compact>
                                <Space.Compact className="w-full">
                                    <span className="inline-flex h-8 shrink-0 items-center rounded-l-md border border-r-0 border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] px-2 text-xs text-[var(--workspace-muted)]   ">并发</span>
                                    <Input value={workflow.seriesConfig.concurrency} onChange={(event) => patchSeriesConfig({ concurrency: event.target.value })} />
                                </Space.Compact>
                            </div>
                            <Input.TextArea
                                autoSize={{ minRows: 3, maxRows: 6 }}
                                value={workflow.seriesConfig.promptInstruction}
                                placeholder="系列拆分说明，例如：按封面、痛点、功能、场景、对比、总结拆成 6 张图。"
                                onChange={(event) => patchSeriesConfig({ promptInstruction: event.target.value })}
                            />
                            <ToggleRow label="先审核提示词" checked={workflow.seriesConfig.reviewRequired !== false} onChange={(checked) => patchSeriesConfig({ reviewRequired: checked })} />
                        </div>
                    ) : null}
                    <Select
                        className="w-full"
                        value={workflow.config.apiMode}
                        options={[
                            { value: "images", label: "Images API" },
                            { value: "responses", label: "Responses API" },
                            { value: "chat", label: "Chat Completions" },
                        ]}
                        onChange={(value) => patchConfig({ apiMode: value })}
                    />
                    <ImageSettingsPanel
                        config={{ ...defaultConfig, ...workflow.config, model: workflow.config.model || defaultConfig.model, imageModel: workflow.config.imageModel || workflow.config.model || defaultConfig.imageModel }}
                        onConfigChange={(key, value) => patchConfig({ [key]: value } as Partial<WorkflowGenerationConfig>)}
                        theme={theme}
                        showTitle={false}
                        className="space-y-4"
                        maxCount={10}
                        quickCount={6}
                    />
                    <div className="space-y-2 rounded-md bg-[var(--workspace-surface-muted)] p-3 text-sm ">
                        <Space.Compact className="w-full">
                            <span className="inline-flex h-8 shrink-0 items-center rounded-l-md border border-r-0 border-[var(--workspace-border)] bg-[var(--workspace-surface-muted)] px-3 text-xs text-[var(--workspace-muted)]   ">超时(秒)</span>
                            <Input value={workflow.config.timeout} onChange={(event) => patchConfig({ timeout: event.target.value })} />
                        </Space.Compact>
                    </div>
                </aside>
            </div>
        </Modal>
    );
}

function WorkflowVariableInput({ variable, value, onChange }: { variable: WorkflowVariable; value: string; onChange: (value: string) => void }) {
    return (
        <label className="block space-y-1.5 text-sm">
            <span className="flex items-center gap-1 font-medium">
                {variable.label || variable.key}
                {variable.required ? <span className="text-[var(--ant-color-error)]">*</span> : null}
            </span>
            {variable.type === "textarea" ? (
                <Input.TextArea autoSize={{ minRows: 3, maxRows: 6 }} value={value} placeholder={variable.placeholder || variable.defaultValue} onChange={(event) => onChange(event.target.value)} />
            ) : variable.type === "select" ? (
                <Select className="w-full" value={value || undefined} placeholder={variable.placeholder || "请选择"} options={variable.options.map((item) => ({ value: item, label: item }))} onChange={onChange} />
            ) : variable.type === "boolean" ? (
                <Switch checked={value === "true"} onChange={(checked) => onChange(String(checked))} />
            ) : (
                <Input type={variable.type === "number" ? "number" : "text"} value={value} placeholder={variable.placeholder || variable.defaultValue} onChange={(event) => onChange(event.target.value)} />
            )}
        </label>
    );
}

function VariableEditorValueControls({ variable, onChange }: { variable: WorkflowVariable; onChange: (next: Partial<WorkflowVariable>) => void }) {
    const [optionDraft, setOptionDraft] = useState(variable.options.join(" / "));
    useEffect(() => {
        if (variable.type === "select") setOptionDraft(variable.options.join(" / "));
    }, [variable.id, variable.type]);

    if (variable.type === "boolean") {
        return (
            <div className="flex items-center gap-3 rounded-md border border-[var(--workspace-border)] px-3 py-2 ">
                <span className="text-xs text-[var(--workspace-muted)]">默认开关</span>
                <Switch size="small" checked={variable.defaultValue === "true"} onChange={(checked) => onChange({ defaultValue: String(checked) })} />
            </div>
        );
    }
    if (variable.type === "select") {
        return (
            <div className="grid gap-2 lg:grid-cols-[minmax(0,1fr)_220px]">
                <Input
                    value={optionDraft}
                    placeholder="选项，例如 自动 / 清冷私房 / 极简韩系"
                    onChange={(event) => {
                        const text = event.target.value;
                        setOptionDraft(text);
                        const options = parseVariableOptions(text);
                        onChange({ options, defaultValue: options.includes(variable.defaultValue) ? variable.defaultValue : options[0] || "" });
                    }}
                />
                <Select className="w-full" value={variable.defaultValue || undefined} placeholder="默认选项" options={variable.options.map((item) => ({ value: item, label: item }))} onChange={(value) => onChange({ defaultValue: value })} />
            </div>
        );
    }
    if (variable.type === "textarea") {
        return <Input.TextArea autoSize={{ minRows: 2, maxRows: 4 }} value={variable.defaultValue} placeholder="默认长文本" onChange={(event) => onChange({ defaultValue: event.target.value })} />;
    }
    return <Input type={variable.type === "number" ? "number" : "text"} value={variable.defaultValue} placeholder={variable.type === "number" ? "默认数字" : "默认值"} onChange={(event) => onChange({ defaultValue: event.target.value })} />;
}

function ToggleRow({ label, checked, onChange }: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
    return (
        <div className="flex items-center justify-between gap-2">
            <span>{label}</span>
            <Switch size="small" checked={checked} onChange={onChange} />
        </div>
    );
}

function InfoPill({ label, value }: { label: string; value: string }) {
    return (
        <div className="rounded-md bg-[var(--workspace-surface-muted)] px-3 py-2 ">
            <div>{label}</div>
            <div className="mt-1 truncate text-[var(--workspace-ink)] ">{value}</div>
        </div>
    );
}

function createBlankWorkflow(config: AiConfig, mode: WorkflowMode = "single_image"): CreativeWorkflow {
    const now = Date.now();
    const series = mode === "multi_image_series";
    return normalizeWorkflow({
        id: nanoid(),
        scope: "private",
        editable: true,
        name: series ? "多图系列生成" : "",
        category: series ? "多图创作" : "",
        description: series ? "根据主题生成一组连贯图片提示词，审核后批量生成图片。" : "",
        mode,
        variables: series
            ? [createVariable("topic", "主题", "textarea"), createVariable("style", "统一风格"), createVariable("platform", "发布平台")]
            : [createVariable("product_name", "产品名称"), createVariable("selling_points", "产品卖点", "textarea")],
        config: { ...createWorkflowConfig(config), ...(series ? { count: "1", promptTemplate: "围绕 {{topic}} 生成一组适合 {{platform}} 发布的连贯配图。\n统一风格：{{style}}\n要求：主题一致、画面重点各不相同、适合连续发布。" } : {}) },
        seriesConfig: createWorkflowSeriesConfig(config),
        createdAt: now,
        updatedAt: now,
    });
}

function createStarterWorkflow(config: AiConfig): CreativeWorkflow {
    const now = Date.now();
    return normalizeWorkflow({
        id: nanoid(),
        scope: "public",
        editable: true,
        name: "电商海报生成",
        category: "电商海报",
        description: "固定海报构图、商业摄影质感和营销文案结构，只替换产品与卖点。",
        mode: "single_image",
        variables: [createVariable("product_name", "产品名称"), createVariable("selling_points", "核心卖点", "textarea"), createVariable("campaign", "活动信息")],
        config: {
            ...createWorkflowConfig(config),
            promptTemplate: "为 {{product_name}} 生成一张高端电商海报。\n核心卖点：{{selling_points}}\n活动信息：{{campaign}}\n要求：主体清晰、构图高级、商品有强烈质感，画面适合社交媒体和电商首图。",
        },
        seriesConfig: createWorkflowSeriesConfig(config),
        createdAt: now,
        updatedAt: now,
    });
}

function createStarterSeriesWorkflow(config: AiConfig): CreativeWorkflow {
    const now = Date.now();
    return normalizeWorkflow({
        id: nanoid(),
        scope: "public",
        editable: true,
        name: "小红书文章配图组",
        category: "多图创作",
        description: "根据文章主题和内容生成多张风格统一的封面、步骤、要点和总结配图。",
        mode: "multi_image_series",
        variables: [createVariable("article_topic", "文章主题"), createVariable("article_content", "文章内容", "textarea"), createVariable("visual_style", "视觉风格")],
        config: {
            ...createWorkflowConfig(config),
            count: "1",
            promptTemplate: "为小红书/公众号文章《{{article_topic}}》生成系列配图。\n文章内容：{{article_content}}\n视觉风格：{{visual_style}}\n要求：画面适合移动端阅读，主题连贯，每张图表达一个清晰信息点。",
        },
        seriesConfig: {
            ...createWorkflowSeriesConfig(config),
            targetCount: "6",
            promptInstruction: "拆成封面图、问题/痛点图、核心步骤图、细节说明图、对比/案例图和总结图；每张图都需要独立完整的图片提示词。",
            concurrency: "3",
        },
        createdAt: now,
        updatedAt: now,
    });
}

function createWorkflowConfig(config: AiConfig): WorkflowGenerationConfig {
    return {
        model: config.model || defaultConfig.model,
        imageModel: config.imageModel || config.model || defaultConfig.imageModel,
        imageChannelId: config.imageChannelId || "",
        quality: config.quality || defaultConfig.quality,
        size: config.size || defaultConfig.size,
        count: config.count || "1",
        apiMode: config.apiMode || "images",
        timeout: config.timeout || "600",
        systemPrompt: config.systemPrompts.workflow || config.systemPrompt || "",
        promptTemplate: "",
        negativePrompt: "",
    };
}

function createWorkflowSeriesConfig(config: AiConfig): WorkflowSeriesConfig {
    return {
        targetCount: "4",
        promptModel: config.textModel || config.model || defaultConfig.textModel,
        promptChannelId: config.textChannelId || "",
        promptInstruction: "围绕同一主题拆分成封面图、核心信息图、场景图和总结图；每张图需要画面重点不同但视觉风格一致。",
        reviewRequired: true,
        concurrency: "3",
    };
}

function describeModelSelection(config: AiConfig, modelName: string, channelId: string) {
    const selectedModel = modelName || "未选择模型";
    const channel =
        config.publicChannels.find((item) => item.id === channelId && item.models?.includes(selectedModel)) ||
        config.publicChannels.find((item) => item.models?.includes(selectedModel)) ||
        config.publicChannels.find((item) => item.id === channelId) ||
        config.publicChannels[0];
    return { channelName: channel?.name || "云端渠道", modelName: selectedModel };
}

function createVariable(key = "", label = "", type: WorkflowVariableType = "text"): WorkflowVariable {
    return normalizeVariable({ id: nanoid(), key, label, type, required: true, defaultValue: "", options: [] });
}

function normalizeAgentDraft(draft: Partial<CreativeWorkflow>, config: AiConfig, scope: "private" | "public"): CreativeWorkflow {
    const now = Date.now();
    return normalizeWorkflow({
        id: nanoid(),
        scope: draft.scope === "public" ? "public" : scope,
        editable: true,
        name: draft.name || "AI 创建工作流",
        category: draft.category || "",
        description: draft.description || "",
        mode: draft.mode === "multi_image_series" ? "multi_image_series" : "single_image",
        variables: (draft.variables || []).map((variable) => ({ ...createVariable(), ...variable, id: variable.id || nanoid() })),
        config: { ...createWorkflowConfig(config), ...(draft.config || {}) },
        seriesConfig: { ...createWorkflowSeriesConfig(config), ...(draft.seriesConfig || {}) },
        createdAt: now,
        updatedAt: now,
    });
}

function normalizeVariable(variable: WorkflowVariable): WorkflowVariable {
    const key = variable.key.replace(/[^\w.-]/g, "_");
    return {
        ...variable,
        key,
        label: variable.label || key,
        defaultValue: variable.defaultValue == null ? "" : String(variable.defaultValue),
        options: Array.isArray(variable.options) ? variable.options : parseVariableOptions(String(variable.options || "")),
    };
}

function normalizeWorkflow(workflow: CreativeWorkflow): CreativeWorkflow {
    return {
        ...workflow,
        scope: workflow.scope === "public" ? "public" : "private",
        editable: workflow.editable !== false,
        mode: workflow.mode === "multi_image_series" ? "multi_image_series" : "single_image",
        variables: (workflow.variables || []).map(normalizeVariable),
        config: { ...createWorkflowConfig(defaultConfig), ...(workflow.config || {}) },
        seriesConfig: { ...createWorkflowSeriesConfig(defaultConfig), ...(workflow.seriesConfig || {}) },
        createdAt: workflow.createdAt || Date.now(),
        updatedAt: workflow.updatedAt || Date.now(),
    };
}

function createDefaultInputValues(workflow: CreativeWorkflow) {
    return Object.fromEntries(workflow.variables.map((variable) => [variable.key, variable.defaultValue || (variable.type === "boolean" ? "false" : "")]));
}

function renderPromptTemplate(template: string, values: Record<string, string>) {
    return template.replace(/{{\s*([\w.-]+)\s*}}/g, (_match, key: string) => values[key] || "");
}

function renderWorkflowPrompt(workflow: CreativeWorkflow, values: Record<string, string>) {
    const formattedValues = Object.fromEntries(workflow.variables.map((variable) => [variable.key, formatWorkflowVariableValue(variable, values[variable.key])]));
    const prompt = renderPromptTemplate(workflow.config.promptTemplate, formattedValues).trim();
    const negativePrompt = workflow.config.negativePrompt.trim();
    return negativePrompt ? `${prompt}\n\n避免：${negativePrompt}` : prompt;
}

function formatWorkflowVariableValue(variable: WorkflowVariable, value: string | undefined) {
    const raw = value ?? variable.defaultValue ?? "";
    if (variable.type !== "boolean") return raw;
    return raw === "true" ? "开启" : "关闭";
}

function parseVariableOptions(text: string) {
    return text
        .split(/[\/\n]/)
        .map((item) => item.trim())
        .filter(Boolean);
}

function buildSeriesPromptDraftRequest(workflow: CreativeWorkflow, basePrompt: string, count: number, values: Record<string, string>) {
    const variables = Object.entries(values)
        .filter(([, value]) => String(value).trim())
        .map(([key, value]) => `- ${key}: ${value}`)
        .join("\n");
    return [
        "你是多图创作策划助手。请基于工作流信息，为同一主题生成一组互相连贯但画面重点不同的图片生成提示词。",
        '必须只返回 JSON，不要 Markdown。JSON 结构为：{"items":[{"title":"第1张标题","prompt":"完整图片提示词"}]}。',
        `目标张数：${count}`,
        `工作流名称：${workflow.name}`,
        `工作流分类：${workflow.category || "未分类"}`,
        `工作流描述：${workflow.description || "无"}`,
        workflow.seriesConfig.promptInstruction ? `系列拆分规则：${workflow.seriesConfig.promptInstruction}` : "",
        variables ? `用户输入变量：\n${variables}` : "",
        `基础提示词：\n${basePrompt}`,
        "要求：每条 prompt 必须可以独立用于图片生成；保持统一主题、统一风格和连续叙事；避免重复构图；不要包含解释文字。",
    ]
        .filter(Boolean)
        .join("\n\n");
}

function parseSeriesPromptDrafts(content: string, count: number, fallbackPrompt: string): SeriesPromptDraft[] {
    const jsonText = extractJSONText(content);
    if (jsonText) {
        try {
            const payload = JSON.parse(jsonText) as { items?: Array<{ title?: string; prompt?: string }> } | Array<{ title?: string; prompt?: string }>;
            const items = Array.isArray(payload) ? payload : payload.items || [];
            const drafts = items.map((item, index) => ({ id: nanoid(), title: item.title?.trim() || `第 ${index + 1} 张`, prompt: item.prompt?.trim() || "", status: "draft" as const })).filter((item) => item.prompt);
            if (drafts.length) return drafts.slice(0, count);
        } catch {
            // Fall back to line parsing below.
        }
    }
    const lines = content
        .split(/\n+/)
        .map((line) => line.replace(/^[-*\d.、\s]+/, "").trim())
        .filter(Boolean)
        .slice(0, count);
    if (lines.length) {
        return lines.map((line, index) => ({ id: nanoid(), title: `第 ${index + 1} 张`, prompt: line, status: "draft" as const }));
    }
    return Array.from({ length: count }, (_, index) => ({ id: nanoid(), title: `第 ${index + 1} 张`, prompt: `${fallbackPrompt}\n\n系列图片：第 ${index + 1} 张，画面重点与其他图片保持差异。`, status: "draft" as const }));
}

function extractJSONText(content: string) {
    const trimmed = content
        .trim()
        .replace(/^```json/i, "")
        .replace(/^```/, "")
        .replace(/```$/, "")
        .trim();
    const objectStart = trimmed.indexOf("{");
    const objectEnd = trimmed.lastIndexOf("}");
    if (objectStart >= 0 && objectEnd > objectStart) return trimmed.slice(objectStart, objectEnd + 1);
    const arrayStart = trimmed.indexOf("[");
    const arrayEnd = trimmed.lastIndexOf("]");
    if (arrayStart >= 0 && arrayEnd > arrayStart) return trimmed.slice(arrayStart, arrayEnd + 1);
    return "";
}

function seriesDraftStorageKey(workflowId: string) {
    return `${SERIES_DRAFT_STORE_PREFIX}${workflowId}`;
}

function normalizeSeriesDraft(draft: SeriesPromptDraft): SeriesPromptDraft {
    return {
        id: draft.id || nanoid(),
        title: draft.title || "未命名",
        prompt: draft.prompt || "",
        status: draft.status === "running" ? "draft" : draft.status || "draft",
        error: draft.error,
        resultIds: Array.isArray(draft.resultIds) ? draft.resultIds : [],
    };
}

function inferVariableOptions(variable: WorkflowVariable) {
    return parseVariableOptions([variable.defaultValue, variable.placeholder, variable.options.join("/")].filter(Boolean).join("/"));
}

function workflowToRecord(workflow: CreativeWorkflow): CreativeWorkflowRecord<CreativeWorkflow> {
    return {
        id: workflow.id,
        ownerUserId: workflow.ownerUserId,
        scope: workflow.scope === "public" ? "public" : "private",
        name: workflow.name,
        category: workflow.category,
        description: workflow.description,
        data: workflow,
        createdAt: new Date(workflow.createdAt).toISOString(),
        updatedAt: new Date(workflow.updatedAt).toISOString(),
        lastRunAt: workflow.lastRunAt ? new Date(workflow.lastRunAt).toISOString() : undefined,
        editable: workflow.editable !== false,
    };
}

function recordToWorkflow(record: CreativeWorkflowRecord<CreativeWorkflow>): CreativeWorkflow {
    const data = record.data || ({} as CreativeWorkflow);
    return normalizeWorkflow({
        ...data,
        id: record.id || data.id,
        ownerUserId: record.ownerUserId,
        scope: record.scope === "public" ? "public" : "private",
        editable: record.editable,
        name: record.name || data.name || "",
        category: record.category || data.category || "",
        description: record.description || data.description || "",
        createdAt: record.createdAt ? Date.parse(record.createdAt) : data.createdAt,
        updatedAt: record.updatedAt ? Date.parse(record.updatedAt) : data.updatedAt,
        lastRunAt: record.lastRunAt ? Date.parse(record.lastRunAt) : data.lastRunAt,
    });
}

function resolveWorkflowRuntime(workflow: CreativeWorkflow, baseConfig: AiConfig) {
    const workflowModel = workflow.config.imageModel || workflow.config.model;
    const fallbackModel = baseConfig.imageModel || baseConfig.model;
    const fallbackChannelId = resolveWorkflowImageChannelId(baseConfig, fallbackModel, baseConfig.imageChannelId, baseConfig.activeChannelId);
    if (!workflowModel) return { model: fallbackModel, apiMode: baseConfig.apiMode, channelId: fallbackChannelId };
    if (baseConfig.channelMode === "remote" && workflowModel !== fallbackModel && (!baseConfig.models.length || !baseConfig.models.includes(workflowModel))) {
        return { model: fallbackModel, apiMode: baseConfig.apiMode, channelId: fallbackChannelId };
    }
    return { model: workflowModel, apiMode: workflow.config.apiMode || baseConfig.apiMode, channelId: resolveWorkflowImageChannelId(baseConfig, workflowModel, workflow.config.imageChannelId, baseConfig.imageChannelId, baseConfig.activeChannelId) };
}

function resolveWorkflowImageChannelId(config: AiConfig, model: string, ...preferredIds: Array<string | undefined>) {
    const channels = config.publicChannels.map((channel) => ({ id: channel.id || "", models: channel.models || [] }));
    for (const id of preferredIds) {
        const channelId = (id || "").trim();
        if (channelId && channels.some((channel) => channel.id === channelId && channel.models.includes(model))) return channelId;
    }
    return channels.find((channel) => channel.models.includes(model))?.id || "";
}

function buildRunConfig(baseConfig: AiConfig, workflowConfig: WorkflowGenerationConfig, runtime: { model: string; apiMode: AiConfig["apiMode"]; channelId: string }): AiConfig {
    return {
        ...baseConfig,
        ...workflowConfig,
        model: runtime.model,
        imageModel: runtime.model,
        imageChannelId: runtime.channelId,
        activeChannelId: runtime.channelId,
        apiMode: runtime.apiMode,
        systemPrompt: workflowConfig.systemPrompt || baseConfig.systemPrompts.workflow || baseConfig.systemPrompt,
        count: workflowConfig.count || "1",
    };
}

function buildImageHistoryLog({
    id,
    workflow,
    prompt,
    config,
    model,
    images,
    durationMs,
    inputs,
    references,
    categoryIds,
    seriesTitle,
    seriesIndex,
    status = "成功",
    task,
    lastPolledAt,
}: {
    id?: string;
    workflow: CreativeWorkflow;
    prompt: string;
    config: ImageHistoryLog["config"];
    model: string;
    images: ImageHistoryLog["images"];
    durationMs: number;
    inputs: Record<string, unknown>;
    references: ReferenceImage[];
    categoryIds: string[];
    seriesTitle?: string;
    seriesIndex?: number;
    status?: ImageHistoryLog["status"];
    task?: CanvasImageTask;
    lastPolledAt?: number;
}): ImageHistoryLog {
    return {
        id: id || nanoid(),
        createdAt: Date.now(),
        title: seriesTitle ? `${workflow.name} · ${seriesTitle}` : workflow.name,
        prompt,
        time: new Date().toLocaleString("zh-CN", { hour12: false }),
        model,
        config,
        references,
        durationMs,
        successCount: status === "成功" ? images.length : 0,
        failCount: status === "失败" ? 1 : 0,
        imageCount: status === "生成中" ? 0 : images.length,
        size: config.size,
        quality: config.quality,
        status,
        images,
        thumbnails: images.map((image) => image.dataUrl),
        errors: [],
        categoryIds,
        workflowId: workflow.id,
        workflowName: workflow.name,
        workflowInputs: { ...inputs, ...(seriesTitle ? { seriesTitle, seriesIndex } : {}) },
        task,
        lastPolledAt,
    };
}

function workflowHistoryLogFromTask(log: ImageHistoryLog, task: CanvasImageTask): ImageHistoryLog {
    const durationMs = Date.now() - log.createdAt;
    const nextLog = { ...log, task, taskNotice: undefined, durationMs, lastPolledAt: Date.now() };
    if (["failed", "fail", "error", "cancelled", "canceled"].includes(task.status.toLowerCase())) {
        return { ...nextLog, status: "失败", failCount: 1, errors: [task.error?.message || task.error_detail || "工作流图片生成失败"] };
    }
    const urls = Array.from(new Set([...(task.image_urls || []), task.image_url || task.url || ""].filter(Boolean)));
    if (!urls.length && !["completed", "complete", "done", "succeeded", "success"].includes(task.status.toLowerCase())) return nextLog;
    if (!urls.length) return { ...nextLog, status: "失败", failCount: 1, errors: ["图片生成完成但没有返回图片地址"] };
    const images = urls.map((dataUrl, index) => ({ id: index ? `${task.id}:${index}` : task.id, dataUrl, storageKey: urls.length === 1 ? task.storageKey || "" : "", durationMs, width: task.width || 0, height: task.height || 0, bytes: task.bytes || 0, mimeType: task.mimeType || "image/png" }));
    return { ...nextLog, status: "成功", images, thumbnails: urls, successCount: images.length, imageCount: images.length, failCount: 0, errors: [] };
}


function serializeHistoryLog(log: ImageHistoryLog): ImageHistoryLog {
    const images = log.images.map((image) => ({ ...image, dataUrl: image.storageKey ? stableStorageMediaUrl(image.storageKey, image.dataUrl) : /^(https?:|\/(?:api|media)\/files\/)/.test(image.dataUrl) ? image.dataUrl : "" }));
    return stableStorageMedia({ ...log, images, thumbnails: images.map((image) => image.dataUrl) });
}

function isDisposableReferenceFile(reference: ReferenceImage) {
    const item = reference as ReferenceImage & { temporary?: boolean; source?: string };
    return item.temporary === true || item.source === "upload" || item.source === "clipboard";
}

function referenceUsedByWorkflowTask(reference: ReferenceImage, tasks: WorkflowTask[]) {
    if (!reference.storageKey) return false;
    return tasks.some((task) => task.references.some((item) => item.storageKey === reference.storageKey));
}

function formatDate(value: number) {
    return new Date(value).toLocaleDateString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

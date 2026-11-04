"use client";

import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { PointerEvent as ReactPointerEvent } from "react";
import { ArrowDown, CirclePlus, History, Minus, PanelRight, PanelsTopLeft, Pencil, Sparkles, Trash2, X } from "lucide-react";
import { App, Button, Input, Modal, Tooltip, theme as antdTheme } from "antd";
import { motion, useDragControls, useMotionValue, useReducedMotion } from "motion/react";
import { nanoid } from "nanoid";
import { canvasThemes } from "@/lib/canvas-theme";
import { getErrorMessage } from "@/lib/error-message";
import { normalizeSubmittedText } from "@/lib/submitted-text";
import { useAssetStore } from "@/stores/use-asset-store";
import { type AgentSkill } from "@/services/api/agent-skills";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";
import { useUserStore } from "@/stores/use-user-store";
import { useThemeStore } from "@/stores/use-theme-store";
import {
    approveCanvasAgentRun,
    cancelCanvasAgentRun,
    createCanvasAgentSession,
    deleteCanvasAgentSession,
    getCanvasAgentRun,
    isTerminalAgentRunStatus,
    listCanvasAgentSessions,
    renameCanvasAgentSession,
    startCanvasAgentRun,
    subscribeCanvasAgentRunEvents,
    type AgentEvent,
    type AgentRunSnapshot,
} from "@/services/api/canvas-agent";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useCanvasStore, type CanvasProject } from "../stores/use-canvas-store";
import { type CanvasAgentConfig, type CanvasAssistantMessage, type CanvasAssistantReference, type CanvasAssistantSession, type CanvasNodeData } from "../types";
import { assistantReferenceContentFromNode, buildAllCanvasResourceReferences, type CanvasResourceReference } from "../utils/canvas-resource-references";
import { assistantToPromptReference, CanvasAssistantComposer } from "./canvas-assistant-composer";
import { CanvasPromptChipInput } from "./canvas-prompt-chip-input";
import { appendRequestError, projectRunSnapshot, runHasPendingMedia, upsertRunBlock } from "./canvas-agent-progress";
import { CanvasAssistantProcess } from "./canvas-assistant-process";

const PANEL_MOTION_MS = 500;
const PANEL_MOTION_SECONDS = PANEL_MOTION_MS / 1000;
const PANEL_DOCKED_STORAGE_KEY = "canvas:assistant:docked:v1";

type CanvasAssistantPanelProps = {
    nodes: CanvasNodeData[];
    selectedNodeIds: Set<string>;
    referenceNodeClick: { nodeId: string | null; version: number };
    sessions: CanvasAssistantSession[];
    activeSessionId: string | null;
    agentConfig: CanvasAgentConfig;
    width: number;
    onWidthChange: (width: number) => void;
    onSessionsChange: (sessions: CanvasAssistantSession[], activeSessionId: string | null) => void;
    onAgentConfigChange: (patch: Partial<CanvasAgentConfig>) => void;
    onPasteImage: (file: File) => void;
    onOpenUpload: () => void;
    onOpenAssets: () => void;
    onFocusNode?: (nodeId: string) => void;
    project: CanvasProject;
    localWorkspace: boolean;
    onProjectSnapshot: (project: CanvasProject) => void;
    onDraftChange: (draft: NonNullable<CanvasProject["assistantDraft"]>) => void;
    onCollapseStart: () => void;
    onCollapse: () => void;
    initialRequest?: { prompt: string; references: CanvasAssistantReference[]; skillIds?: string[] } | null;
    onInitialRequestConsumed?: () => void;
};

type PendingDeleteConfirmation = {
    title: string;
};

export function CanvasAssistantPanel({
    nodes,
    selectedNodeIds,
    referenceNodeClick,
    sessions,
    activeSessionId,
    agentConfig,
    width,
    onWidthChange,
    onSessionsChange,
    onAgentConfigChange,
    onPasteImage,
    onOpenUpload,
    onOpenAssets,
    onFocusNode,
    project,
    localWorkspace,
    onProjectSnapshot,
    onDraftChange,
    onCollapseStart,
    onCollapse,
    initialRequest,
    onInitialRequestConsumed,
}: CanvasAssistantPanelProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const reducedMotion = useReducedMotion();
    const { message: antdMessage } = App.useApp();
    const { token: uiToken } = antdTheme.useToken();
    const effectiveConfig = useEffectiveConfig();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const directoryReady = useConfigStore((state) => state.isModelDirectoryReady);
    const flushProjectSave = useCanvasStore((state) => state.flushProjectSave);
    const skills = useAgentSkillStore((state) => (Array.isArray(state.skills) ? state.skills : []));
    const skillsLoading = useAgentSkillStore((state) => state.isLoading);
    const loadSkills = useAgentSkillStore((state) => state.loadSkills);
    const cleanupImages = useAssetStore((state) => state.cleanupImages);
    const controllersRef = useRef(new Set<AbortController>());
    const liveRunIdsRef = useRef(new Set<string>());
    const requestsRef = useRef(new Map<string, { sessionId: string; assistantId: string; runId?: string; stopRequested: boolean }>());
    const sendMessageRef = useRef<((text: string, references?: CanvasAssistantReference[], skillIds?: string[], resumeRunId?: string) => Promise<void>) | null>(null);
    const onSessionsChangeRef = useRef(onSessionsChange);
    const onProjectSnapshotRef = useRef(onProjectSnapshot);
    const onFocusNodeRef = useRef(onFocusNode);
    onSessionsChangeRef.current = onSessionsChange;
    onProjectSnapshotRef.current = onProjectSnapshot;
    onFocusNodeRef.current = onFocusNode;
    const consumedInitialRequestRef = useRef<typeof initialRequest>(null);
    const pendingApprovalRef = useRef<{ runId: string; token: string } | null>(null);
    const messageListRef = useRef<HTMLDivElement>(null);
    const panelRef = useRef<HTMLElement>(null);
    const dragBoundsRef = useRef<HTMLElement>(null);
    const dragControls = useDragControls();
    const floatingX = useMotionValue(0);
    const floatingY = useMotionValue(0);
    const setPanelRef = useCallback((element: HTMLElement | null) => {
        panelRef.current = element;
        dragBoundsRef.current = element?.parentElement?.parentElement || null;
    }, []);
    const nearBottomRef = useRef(true);
    const [showLatest, setShowLatest] = useState(false);
    const consumedReferenceNodeClickVersionRef = useRef(0);
    const [view, setView] = useState<"chat" | "history">("chat");
    const [prompt, setPrompt] = useState(project.assistantDraft?.prompt || "");
    const [checkedChatIds, setCheckedChatIds] = useState<string[]>([]);
    const [deleteChatIds, setDeleteChatIds] = useState<string[]>([]);
    const [closing, setClosing] = useState(false);
    const [docked, setDocked] = useState(() => {
        try { return typeof window !== "undefined" && window.localStorage.getItem(PANEL_DOCKED_STORAGE_KEY) === "true"; }
        catch { return false; }
    });
    const [resizing, setResizing] = useState(false);
    const [floatingHeight, setFloatingHeight] = useState(() => {
        if (typeof window === "undefined") return 800;
        const safetySpace = window.innerWidth >= 1024 ? 120 : 172;
        return Math.min(800, Math.max(360, window.innerHeight - safetySpace));
    });
    const [composerReferenceIds, setComposerReferenceIds] = useState<string[]>(project.assistantDraft?.referenceIds || []);
    const [removedReferenceIds, setRemovedReferenceIds] = useState<Set<string>>(new Set());
    const [pendingDelete, setPendingDelete] = useState<PendingDeleteConfirmation | null>(null);
    const [initialSession] = useState(createSession);
    const safeSessions = sessions.length ? sessions : [initialSession];
    const resolvedActiveSessionId = activeSessionId && safeSessions.some((session) => session.id === activeSessionId) ? activeSessionId : safeSessions[0]?.id || null;
    const sessionsRef = useRef<CanvasAssistantSession[]>(safeSessions);
    const activeSessionIdRef = useRef<string | null>(resolvedActiveSessionId);
    const onDraftChangeRef = useRef(onDraftChange);
    onDraftChangeRef.current = onDraftChange;
    useEffect(() => {
        onDraftChangeRef.current({ prompt, referenceIds: composerReferenceIds });
    }, [composerReferenceIds, prompt]);

    useEffect(() => {
        sessionsRef.current = safeSessions;
        activeSessionIdRef.current = resolvedActiveSessionId;
    }, [resolvedActiveSessionId, sessions]);

    const [skillsReady, setSkillsReady] = useState(false);
    useEffect(() => {
        if (!token || !userId) { setSkillsReady(true); return; }
        void loadSkills(token || undefined)
            .catch(() => undefined)
            .finally(() => setSkillsReady(true));
    }, [loadSkills, token, userId]);
    useEffect(() => {
        if (!token || !userId) return;
        let cancelled = false;
        void (async () => {
            try {
                const auth = { token };
                const serverSessions = await listCanvasAgentSessions(project.id, localWorkspace, auth);
                if (cancelled || controllersRef.current.size) return;
                if (serverSessions.length) {
                    const active = serverSessions.find((session) => session.id === activeSessionId) || serverSessions[0];
                    commitSessions(serverSessions, active.id);
                } else {
                    const created = await createCanvasAgentSession(project.id, localWorkspace, undefined, auth);
                    if (!cancelled && !controllersRef.current.size) commitSessions([created], created.id);
                }
            } catch {
                // Keep the local projection available while the server session is unavailable.
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [localWorkspace, project.id, token, userId]);
    const recoverableRunKey = useMemo(() => sessions.map((session) => `${session.id}:${session.activeRunId || ""}:${session.lastRunId || ""}:${session.messages.filter((message) => message.runId).map((message) => `${message.runId}:${message.recovery?.canResume ? "1" : "0"}:${message.recovery?.currentStep ?? ""}`).join(",")}`).join("|"), [sessions]);

    useEffect(
        () => () => {
            for (const controller of controllersRef.current) controller.abort();
        },
        [token, userId],
    );

    const activeSession = safeSessions.find((session) => session.id === resolvedActiveSessionId) || safeSessions[0] || null;
    const isRunning = Boolean(activeSession?.messages.some((message) => message.role === "assistant" && (message.status === "thinking" || message.status === "running" || message.status === "waiting")));


    const historySessions = safeSessions.filter((session) => session.messages.length > 0);
    const messages = activeSession?.messages || [];
    const hasMessages = messages.length > 0;
    const selectedNodeKey = useMemo(() => Array.from(selectedNodeIds).sort().join(","), [selectedNodeIds]);

    useEffect(() => {
        nearBottomRef.current = true;
        setShowLatest(false);
    }, [resolvedActiveSessionId, view]);

    useEffect(() => {
        pendingApprovalRef.current = null;
        setPendingDelete(null);
    }, [resolvedActiveSessionId]);

    useEffect(() => {
        if (view !== "chat" || !nearBottomRef.current) return;
        const frame = window.requestAnimationFrame(() => {
            const element = messageListRef.current;
            if (element && nearBottomRef.current) element.scrollTop = element.scrollHeight;
        });
        return () => window.cancelAnimationFrame(frame);
    }, [messages, resolvedActiveSessionId, view]);

    const focusNode = useCallback((nodeId: string) => onFocusNodeRef.current?.(nodeId), []);
    const resourceReferences = useMemo(() => buildAllCanvasResourceReferences(nodes), [nodes]);
    const resourceReferenceById = useMemo(() => new Map(resourceReferences.map((reference) => [reference.nodeId, reference])), [resourceReferences]);
    const nodeById = useMemo(() => new Map(nodes.map((node) => [node.id, node])), [nodes]);
    const resolveReferences = useCallback(
        (ids: string[]) =>
            ids.flatMap((id) => {
                const node = nodeById.get(id);
                const resource = resourceReferenceById.get(id);
                const reference = node && resource ? nodeToReference(node, resource) : null;
                return reference ? [reference] : [];
            }),
        [nodeById, resourceReferenceById],
    );
    const composerReferences = useMemo(() => resolveReferences(composerReferenceIds), [composerReferenceIds, resolveReferences]);
    const pendingReferences = useMemo(() => {
        const pendingClickNodeId = referenceNodeClick.version > consumedReferenceNodeClickVersionRef.current ? referenceNodeClick.nodeId : null;
        return resourceReferences.filter((reference) => selectedNodeIds.has(reference.nodeId) && ((!composerReferenceIds.includes(reference.nodeId) && !removedReferenceIds.has(reference.nodeId)) || reference.nodeId === pendingClickNodeId));
    }, [composerReferenceIds, referenceNodeClick, removedReferenceIds, resourceReferences, selectedNodeIds]);
    const iconButtonStyle = { color: theme.node.muted };

    useEffect(() => {
        setRemovedReferenceIds(new Set());
    }, [selectedNodeKey]);

    const commitSessions = useCallback((nextSessions: CanvasAssistantSession[], nextActiveSessionId = activeSessionIdRef.current) => {
        sessionsRef.current = nextSessions;
        activeSessionIdRef.current = nextActiveSessionId;
        onSessionsChangeRef.current(nextSessions, nextActiveSessionId);
    }, []);

    const updateSession = useCallback((sessionId: string, updater: (session: CanvasAssistantSession) => CanvasAssistantSession) => {
        commitSessions(sessionsRef.current.map((session) => (session.id === sessionId ? updater(session) : session)));
    }, [commitSessions]);

    const appendMessage = useCallback((sessionId: string, message: CanvasAssistantMessage) => {
        updateSession(sessionId, (session) => ({
            ...session,
            title: session.messages.length ? session.title : message.text.slice(0, 18) || "新对话",
            messages: [...session.messages, message],
            updatedAt: new Date().toISOString(),
        }));
    }, [updateSession]);

    const updateMessage = useCallback((sessionId: string, messageId: string, patch: Partial<CanvasAssistantMessage>) => {
        updateSession(sessionId, (session) => ({
            ...session,
            messages: session.messages.map((message) => (message.id === messageId ? { ...message, ...patch } : message)),
            updatedAt: new Date().toISOString(),
        }));
    }, [updateSession]);

    const startChatSession = () => {
        if (activeSession && activeSession.messages.length === 0) {
            commitSessions(sessionsRef.current, activeSession.id);
            return;
        }
        const session = createSession();
        commitSessions([session, ...sessionsRef.current], session.id);
    };

    const removeSessions = (ids: string[]) => {
        const next = safeSessions.filter((session) => !ids.includes(session.id));
        if (!next.length) {
            const session = createSession();
            commitSessions([session], session.id);
        } else {
            const currentActiveSessionId = activeSessionIdRef.current;
            commitSessions(next, currentActiveSessionId && ids.includes(currentActiveSessionId) ? next[0].id : currentActiveSessionId);
        }
        void (async () => {
            if (!token || !userId) return;
            const auth = { token };
            const results = await Promise.all(ids.filter((id) => !id.startsWith("local-")).map(async (id) => ({ id, ok: await deleteCanvasAgentSession(id, auth).then(() => true).catch(() => false) })));
            if (results.some((item) => !item.ok)) {
                const restored = await listCanvasAgentSessions(project.id, localWorkspace, auth).catch(() => null);
                if (restored) commitSessions(restored, restored.find((item) => item.id === activeSessionIdRef.current)?.id || restored[0]?.id || null);
            }
        })();
        cleanupImages({ sessions: next });
        setCheckedChatIds((previous) => previous.filter((id) => !ids.includes(id)));
    };

    const clearSessions = () => {
        removeSessions(historySessions.map((session) => session.id));
        setCheckedChatIds([]);
    };

    const applyRunSnapshot = useCallback((sessionId: string, assistantId: string, snapshot: AgentRunSnapshot) => {
        if (useUserStore.getState().token !== token || useUserStore.getState().user?.id !== userId) return false;
        if (snapshot.sessionId !== sessionId) return false;
        const session = sessionsRef.current.find((item) => item.id === sessionId);
        const message = session?.messages.find((item) => item.id === assistantId && item.role === "assistant");
        if (!session || !message) return false;
        const projected = projectRunSnapshot(message, snapshot);
        if (projected === message) return false;
        const latestRequest = session.messages.filter((item) => item.role === "assistant" && (item.runId || item.status === "thinking" || item.status === "running" || item.status === "waiting")).at(-1)?.id === assistantId;
        updateSession(sessionId, (current) => ({
            ...current,
            ...(latestRequest && snapshot.state ? { agentState: snapshot.state } : {}),
            ...(latestRequest ? (isTerminalAgentRunStatus(snapshot.status) ? { activeRunId: undefined, lastRunId: snapshot.id } : { activeRunId: snapshot.id }) : {}),
            messages: current.messages.map((item) => item.id === assistantId ? projected : item),
            updatedAt: new Date().toISOString(),
        }));
        if (snapshot.project) onProjectSnapshotRef.current(snapshot.project);
        if (latestRequest && sessionId === activeSessionIdRef.current && snapshot.approval) {
            pendingApprovalRef.current = { runId: snapshot.id, token: snapshot.approval.token };
            setPendingDelete({ title: snapshot.approval.title || "确认操作" });
        } else if (pendingApprovalRef.current?.runId === snapshot.id && !snapshot.approval) {
            pendingApprovalRef.current = null;
            setPendingDelete(null);
        }
        return true;
    }, [token, userId, updateSession]);

    const applyRunEvent = useCallback((sessionId: string, assistantId: string, runId: string, event: AgentEvent) => {
        if (useUserStore.getState().token !== token || useUserStore.getState().user?.id !== userId) return;
        if (event.kind === "snapshot" || event.kind === "done") {
            if (event.data.id === runId) applyRunSnapshot(sessionId, assistantId, event.data);
            return;
        }
        const message = sessionsRef.current.find((item) => item.id === sessionId)?.messages.find((item) => item.id === assistantId && item.runId === runId);
        if (!message || event.id <= (message.eventId ?? 0)) return;
        if ((event.kind === "block" || event.kind === "plan") && event.data.runId !== runId) return;
        if (event.kind === "block" && event.data.block.runId !== runId) return;
        const patch: Partial<CanvasAssistantMessage> = { eventId: event.id };
        if (event.kind === "block") {
            patch.blocks = upsertRunBlock(message.blocks, event.data.block);
            if (event.data.block.kind === "final" && event.data.block.status === "success") patch.text = event.data.block.text || "";
        } else if (event.kind === "plan") patch.plan = event.data.plan;
        else if (event.kind === "status") { patch.status = event.data.status; patch.activity = event.data.activity; if (event.data.recovery) patch.recovery = event.data.recovery; }
        updateMessage(sessionId, assistantId, patch);
        if (event.kind === "approval" && sessionId === activeSessionIdRef.current) {
            pendingApprovalRef.current = { runId, token: event.data.token };
            setPendingDelete({ title: event.data.title || "确认操作" });
        } else if (event.kind === "canvas") {
            if (event.data.project) onProjectSnapshotRef.current(event.data.project);
            if (event.data.state) updateSession(sessionId, (current) => current.activeRunId === runId ? { ...current, agentState: event.data.state! } : current);
        }
    }, [applyRunSnapshot, token, userId, updateMessage, updateSession]);

    useEffect(() => {
        if (!token || !userId) return;
        let cancelled = false;
        void (async () => {
            const auth = { token };
            const runs = sessionsRef.current.flatMap((session) => session.messages.flatMap((message) => {
                if (message.role !== "assistant" || !message.runId) return [];
                const pending = message.status === "thinking" || message.status === "running" || message.status === "waiting" || runHasPendingMedia({ blocks: message.blocks || [], plan: message.plan || [] });
                return pending || session.activeRunId === message.runId || session.lastRunId === message.runId ? [{ sessionId: session.id, assistantId: message.id, runId: message.runId }] : [];
            }));
            await Promise.all(runs.map(async ({ sessionId, assistantId, runId }) => {
                while (!cancelled && !liveRunIdsRef.current.has(runId)) {
                    const snapshot = await getCanvasAgentRun(runId, auth).catch(() => null);
                    if (cancelled || liveRunIdsRef.current.has(runId)) return;
                    if (snapshot) {
                        applyRunSnapshot(sessionId, assistantId, snapshot);
                        if (isTerminalAgentRunStatus(snapshot.status) && !runHasPendingMedia(snapshot)) return;
                    }
                    await new Promise<void>((resolve) => window.setTimeout(resolve, 2000));
                }
            }));
        })().catch(() => undefined);
        return () => { cancelled = true; };
    }, [applyRunSnapshot, localWorkspace, project.id, recoverableRunKey, token, userId]);


    const sendMessage = async (rawText: string, savedReferences?: CanvasAssistantReference[], savedSkillIds?: string[], resumeRunId?: string) => {
        const text = normalizeSubmittedText(rawText);
        const session = sessionsRef.current.find((item) => item.id === activeSessionIdRef.current) || createSession();
        if (!text.trim() || session.messages.some((item) => item.role === "assistant" && (item.status === "thinking" || item.status === "running" || item.status === "waiting"))) return;
        if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
        const textModel = (agentConfig.textModel || effectiveConfig.textModel || effectiveConfig.model).trim();
        if (!textModel || (directoryReady && !effectiveConfig.textModels.includes(textModel))) {
            antdMessage.error(textModel ? "当前文本模型已停用或移除，请重新选择" : "请先选择文本模型");
            return;
        }
        if (!sessionsRef.current.some((item) => item.id === session.id)) commitSessions([session, ...sessionsRef.current], session.id);
        const references = savedReferences || composerReferences;
        const skillIds = [...(savedSkillIds || [])];
        const userMessage: CanvasAssistantMessage = { id: nanoid(), role: "user", text, references, skillIds, status: "success" };
        const assistantId = nanoid();
        appendMessage(session.id, userMessage);
        appendMessage(session.id, { id: assistantId, role: "assistant", text: "", blocks: [], plan: [], skillIds, status: "thinking", activity: "正在连接 Agent 服务" });
        nearBottomRef.current = true;
        setShowLatest(false);
        setPrompt("");
        setComposerReferenceIds([]);
        setRemovedReferenceIds(new Set(selectedNodeIds));
        const textChannelId = agentConfig.textModel ? agentConfig.textChannelId || "" : effectiveConfig.textChannelId || effectiveConfig.activeChannelId;
        const requestConfig = { ...effectiveConfig, ...agentConfig, model: textModel, textModel, activeChannelId: textChannelId, textChannelId };
        const controller = new AbortController();
        controllersRef.current.add(controller);
        const request = { sessionId: session.id, assistantId, runId: undefined as string | undefined, stopRequested: false };
        requestsRef.current.set(assistantId, request);
        let targetSessionId = session.id;
        try {
            const auth = { token };
            const flushedProject = await flushProjectSave(project.id);
            const latestProject = flushedProject || useCanvasStore.getState().projects.find((item) => item.id === project.id) || project;
            let serverSession = session;
            if (!sessions.some((item) => item.id === session.id) || session.id.startsWith("local-")) {
                const createdSession = await createCanvasAgentSession(latestProject.id, localWorkspace, session.title, auth);
                serverSession = { ...createdSession, messages: [...(sessionsRef.current.find((item) => item.id === session.id)?.messages || [])], agentState: session.agentState };
                commitSessions([serverSession, ...sessionsRef.current.filter((item) => item.id !== session.id)], serverSession.id);
            }
            targetSessionId = serverSession.id;
            request.sessionId = serverSession.id;
            const snapshot = await startCanvasAgentRun(
                serverSession.id,
                {
                    prompt: text,
                    local: localWorkspace,
                    ...(resumeRunId ? { resumeRunId } : {}),
                    references,
                    skillIds,
                    selectedNodeIds: Array.from(selectedNodeIds),
                    project: latestProject,
                    revision: latestProject.flowRevision,
                    state: serverSession.agentState,
                    config: requestConfig,
                },
                auth,
            );
            request.runId = snapshot.id;
            liveRunIdsRef.current.add(snapshot.id);
            if (controller.signal.aborted) return;
            applyRunSnapshot(serverSession.id, assistantId, snapshot);
            if (request.stopRequested) {
                const stopped = await cancelCanvasAgentRun(snapshot.id, auth).catch(() => null);
                if (stopped) applyRunSnapshot(serverSession.id, assistantId, stopped);
            }
            try {
                await subscribeCanvasAgentRunEvents(snapshot.id, {
                    after: sessionsRef.current.find((item) => item.id === serverSession.id)?.messages.find((item) => item.runId === snapshot.id)?.eventId,
                    signal: controller.signal,
                    auth,
                    onEvent: (event) => applyRunEvent(serverSession.id, assistantId, snapshot.id, event),
                });
            } catch {
                if (controller.signal.aborted) return;
                // Observe the existing run after a disconnect; never submit the tools again.
            }
            while (!controller.signal.aborted) {
                const latest = await getCanvasAgentRun(snapshot.id, auth).catch(() => null);
                if (controller.signal.aborted) return;
                if (latest) {
                    applyRunSnapshot(serverSession.id, assistantId, latest);
                    if (isTerminalAgentRunStatus(latest.status) && !runHasPendingMedia(latest)) break;
                }
                await new Promise<void>((resolve) => window.setTimeout(resolve, 2000));
            }
        } catch (error) {
            if (!controller.signal.aborted) {
                console.error("Canvas agent run request failed", error);
                updateSession(targetSessionId, (current) => ({ ...current, messages: current.messages.map((message) => message.id === assistantId ? appendRequestError(message, getErrorMessage(error, "Agent 执行失败，请稍后重试")) : message) }));
            }
        } finally {
            if (request.runId) liveRunIdsRef.current.delete(request.runId);
            requestsRef.current.delete(assistantId);
            controllersRef.current.delete(controller);
        }
    };
    sendMessageRef.current = sendMessage;

    useEffect(() => {
        if (!initialRequest || consumedInitialRequestRef.current === initialRequest) return;
        const skillIds = initialRequest.skillIds || [];
        if (skillIds.length && (!skillsReady || skillsLoading)) return;
        consumedInitialRequestRef.current = initialRequest;
        onInitialRequestConsumed?.();
        if (skillIds.length) {
            const missing = skillIds.filter((id) => !skills.some((skill) => skill.id === id && skill.enabled));
            if (missing.length) {
                const session = activeSession || createSession();
                if (!activeSession) commitSessions([session], session.id);
                const names = missing.map((id) => skills.find((skill) => skill.id === id)?.name || id).join("、");
                appendMessage(session.id, { id: nanoid(), role: "user", text: initialRequest.prompt, references: initialRequest.references, skillIds, status: "success" });
                appendMessage(session.id, appendRequestError({ id: nanoid(), role: "assistant", text: "", skillIds }, `首页选择的 Skill 不可用：${names}。请重新选择后发送，不会静默去掉 Skill 后继续。`));
                return;
            }
        }
        void sendMessage(initialRequest.prompt, initialRequest.references, skillIds);
    }, [initialRequest, onInitialRequestConsumed, skills, skillsLoading, skillsReady]);

    const submit = async (nextPrompt = prompt, referenceIds = composerReferenceIds) => {
        const text = normalizeSubmittedText(nextPrompt).trim();
        if (!text || isRunning) return;
        await sendMessage(text, resolveReferences(referenceIds));
    };

    const retryMessage = useCallback((messageId: string, resume = false) => {
        const current = sessionsRef.current.find((session) => session.id === activeSessionIdRef.current);
        const assistant = current?.messages.find((item) => item.id === messageId && item.role === "assistant");
        const index = current?.messages.findIndex((item) => item.id === messageId) ?? -1;
        const user = current?.messages.slice(0, index).filter((item) => item.role === "user").at(-1);
        if (index >= 0 && assistant && user && (!resume || (assistant.status === "error" || assistant.status === "interrupted") && assistant.recovery?.canResume && !assistant.recovery.blockedReason && assistant.runId)) {
            void sendMessageRef.current?.(user.text, user.references, user.skillIds, resume ? assistant.runId : undefined);
        }
    }, []);

    const stopRun = useCallback(() => {
        const session = sessionsRef.current.find((item) => item.id === activeSessionIdRef.current);
        const request = Array.from(requestsRef.current.values()).find((item) => item.sessionId === session?.id && (!item.runId || item.runId === session?.activeRunId));
        if (request && session && request.sessionId === session.id) request.stopRequested = true;
        const runId = session?.activeRunId || (request?.sessionId === session?.id ? request?.runId : undefined);
        if (!session || !runId) return;
        const assistant = session.messages.find((message) => message.role === "assistant" && message.runId === runId);
        if (!assistant) return;
        updateMessage(session.id, assistant.id, { activity: "正在停止执行" });
        void (async () => {
            try {
                const snapshot = await cancelCanvasAgentRun(runId, { token });
                applyRunSnapshot(session.id, assistant.id, snapshot);
            } catch {
                updateMessage(session.id, assistant.id, { activity: "停止请求未送达，仍在同步执行进度" });
            }
        })();
    }, [applyRunSnapshot, localWorkspace, token, updateMessage]);

    const answerApproval = useCallback((approved: boolean) => {
        const approval = pendingApprovalRef.current;
        if (!approval) return;
        pendingApprovalRef.current = null;
        setPendingDelete(null);
        void (async () => {
            const snapshot = await approveCanvasAgentRun(approval.runId, approval.token, approved, { token });
            const session = sessionsRef.current.find((item) => item.messages.some((message) => message.role === "assistant" && message.runId === approval.runId));
            const assistant = session?.messages.find((message) => message.role === "assistant" && message.runId === approval.runId);
            if (session && assistant) applyRunSnapshot(session.id, assistant.id, snapshot);
        })().catch(() => undefined);
    }, [applyRunSnapshot, localWorkspace, token]);

    const startResize = () => {
        const right = panelRef.current?.getBoundingClientRect().right ?? window.innerWidth - 12;
        const move = (event: MouseEvent) => onWidthChange(Math.min(760, Math.max(320, right - event.clientX)));
        const stop = () => {
            setResizing(false);
            document.body.style.cursor = "";
            document.body.style.userSelect = "";
            document.removeEventListener("mousemove", move);
            document.removeEventListener("mouseup", stop);
        };
        setResizing(true);
        document.body.style.cursor = "col-resize";
        document.body.style.userSelect = "none";
        document.addEventListener("mousemove", move);
        document.addEventListener("mouseup", stop);
    };
    const startHeightResize = (event: ReactPointerEvent<HTMLDivElement>) => {
        if (docked || event.button !== 0) return;
        const panel = panelRef.current;
        const bounds = dragBoundsRef.current;
        if (!panel || !bounds) return;
        event.preventDefault();
        event.stopPropagation();
        const startY = event.clientY;
        const startHeight = panel.getBoundingClientRect().height;
        const bottom = panel.getBoundingClientRect().bottom;
        const move = (moveEvent: PointerEvent) => {
            const boundsRect = bounds.getBoundingClientRect();
            const maxHeight = Math.max(360, bottom - boundsRect.top - 12);
            setFloatingHeight(Math.min(maxHeight, Math.max(360, startHeight + startY - moveEvent.clientY)));
        };
        const stop = () => {
            setResizing(false);
            document.body.style.cursor = "";
            document.body.style.userSelect = "";
            document.removeEventListener("pointermove", move);
            document.removeEventListener("pointerup", stop);
            document.removeEventListener("pointercancel", stop);
        };
        setResizing(true);
        document.body.style.cursor = "ns-resize";
        document.body.style.userSelect = "none";
        document.addEventListener("pointermove", move);
        document.addEventListener("pointerup", stop);
        document.addEventListener("pointercancel", stop);
    };

    const collapse = () => {
        setClosing(true);
        onCollapseStart();
        window.setTimeout(onCollapse, PANEL_MOTION_MS);
    };

    const toggleDocked = () => {
        const next = !docked;
        floatingX.set(0);
        floatingY.set(0);
        setDocked(next);
        try { window.localStorage.setItem(PANEL_DOCKED_STORAGE_KEY, String(next)); }
        catch { antdMessage.warning("无法保存助手停靠偏好"); }
    };

    return (
        <motion.div
            className={docked ? "flex max-w-full shrink-0 p-3" : "absolute bottom-40 right-0 z-[60] flex max-w-full p-3 lg:bottom-24"}
            drag={!docked}
            dragControls={dragControls}
            dragListener={false}
            dragConstraints={dragBoundsRef}
            dragMomentum={false}
            dragElastic={0}
            initial={{ width: 0, opacity: reducedMotion ? 1 : 0 }}
            animate={{ width: closing ? 0 : width + 24, opacity: closing ? 0 : 1 }}
            transition={{ duration: resizing || reducedMotion ? 0 : PANEL_MOTION_SECONDS, ease: [0.22, 1, 0.36, 1] }}
            style={{ x: floatingX, y: floatingY, height: docked ? undefined : floatingHeight, overflow: "clip", pointerEvents: closing ? "none" : undefined }}
        >
            {!docked ? <div role="separator" aria-orientation="horizontal" aria-label="向上拉伸助手面板" className="absolute inset-x-3 top-0 z-50 h-3 cursor-ns-resize touch-none" onPointerDown={startHeightResize} /> : null}
            <motion.aside
                ref={setPanelRef}
                aria-label="画布助手"
                data-docked={docked}
                data-canvas-agent-panel
                className="relative flex min-h-0 max-w-[calc(100vw-24px)] shrink-0 flex-col overflow-hidden rounded-[28px] border"
                initial={{ x: reducedMotion ? 0 : 48 }}
                animate={{ x: closing ? 28 : 0 }}
                transition={{ duration: resizing || reducedMotion ? 0 : PANEL_MOTION_SECONDS, ease: [0.22, 1, 0.36, 1] }}
                style={{ width, background: theme.node.panel, borderColor: theme.node.stroke, color: theme.node.text }}
            >
                <button type="button" className="absolute inset-y-3 left-0 z-40 w-2 cursor-col-resize" onMouseDown={startResize} aria-label="调整助手面板宽度" />
                <header className={`flex h-12 shrink-0 items-center gap-3 px-4 ${docked ? "" : "cursor-grab touch-none select-none active:cursor-grabbing"}`} onPointerDown={(event) => {
                    if (docked || event.button !== 0 || (event.target as HTMLElement).closest("button")) return;
                    event.preventDefault();
                    event.stopPropagation();
                    dragControls.start(event);
                }}>
                    <div className="min-w-0 flex-1 truncate text-sm font-medium" title={view === "history" ? "历史记录" : activeSession?.title || "新对话"}>
                        {view === "history" ? "历史记录" : activeSession?.title || "新对话"}
                    </div>
                    <div className="flex shrink-0 items-center gap-0.5">
                        <Tooltip title="新会话">
                            <Button
                                type="text"
                                aria-label="新会话"
                                shape="circle"
                                className="!h-7 !w-7 !min-w-7"
                                style={iconButtonStyle}
                                icon={<CirclePlus className="size-3.5" strokeWidth={1.5} />}
                                disabled={!hasMessages && view !== "history"}
                                onClick={() => {
                                    startChatSession();
                                    setView("chat");
                                }}
                            />
                        </Tooltip>
                        <Tooltip title={view === "history" ? "返回对话" : "历史"}>
                            <Button type="text" shape="circle" aria-label="历史" aria-pressed={view === "history"} className="!h-7 !w-7 !min-w-7" style={iconButtonStyle} icon={<History className="size-3.5" strokeWidth={1.5} />} onClick={() => setView(view === "history" ? "chat" : "history")} />
                        </Tooltip>
                        <Tooltip title={docked ? "浮动显示" : "停靠在右侧"}>
                            <Button type="text" shape="circle" aria-label={docked ? "浮动显示" : "停靠在右侧"} aria-pressed={docked} className="!h-7 !w-7 !min-w-7" style={iconButtonStyle} icon={docked ? <PanelsTopLeft className="size-3.5" strokeWidth={1.5} /> : <PanelRight className="size-3.5" strokeWidth={1.5} />} onClick={toggleDocked} />
                        </Tooltip>
                        <Tooltip title="最小化">
                            <Button type="text" shape="circle" aria-label="最小化" className="!h-7 !w-7 !min-w-7" style={iconButtonStyle} icon={<Minus className="size-3.5" strokeWidth={1.5} />} onClick={collapse} />
                        </Tooltip>
                    </div>
                </header>

                <div ref={messageListRef} className="thin-scrollbar min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-3 [overflow-anchor:none]" onScroll={(event) => {
                    const element = event.currentTarget;
                    const nearBottom = element.scrollHeight - element.scrollTop - element.clientHeight < 80;
                    nearBottomRef.current = nearBottom;
                    setShowLatest(!nearBottom);
                }}>
                    {view === "history" ? (
                        <>
                            <div className="mb-3 flex items-center justify-between gap-2 text-xs" style={{ color: theme.node.muted }}>
                                <span>{checkedChatIds.length ? `已选 ${checkedChatIds.length} 条` : `共 ${historySessions.length} 条对话`}</span>
                                <div className="flex items-center gap-1">
                                    <Button type="text" size="small" style={iconButtonStyle} icon={<Trash2 className="size-3.5" />} disabled={!checkedChatIds.length} onClick={() => setDeleteChatIds(checkedChatIds)}>删除选中</Button>
                                    <Button type="text" size="small" style={iconButtonStyle} icon={<X className="size-3.5" />} disabled={!historySessions.length} onClick={() => setDeleteChatIds(historySessions.map((session) => session.id))}>清空历史</Button>
                                </div>
                            </div>
                            <AssistantHistory
                                sessions={historySessions}
                                activeSession={activeSession}
                                checkedIds={checkedChatIds.filter((id) => historySessions.some((session) => session.id === id))}
                                onToggleChecked={(id, checked) => setCheckedChatIds((previous) => (checked ? [...new Set([...previous, id])] : previous.filter((item) => item !== id)))}
                                onOpen={(id) => {
                                    commitSessions(sessionsRef.current, id);
                                    setView("chat");
                                }}
                                onRename={(id, title) => {
                                    const nextTitle = title.trim();
                                    if (!nextTitle) return;
                                    updateSession(id, (session) => ({ ...session, title: nextTitle, updatedAt: new Date().toISOString() }));
                                    void (async () => {
                                        if (token && userId) await renameCanvasAgentSession(id, nextTitle, { token }).catch(() => undefined);
                                    })();
                                }}
                                onDelete={(id) => setDeleteChatIds([id])}
                            />
                        </>
                    ) : messages.length ? (
                        <AssistantMessages messages={messages} skills={skills} nodes={nodes} onFocusNode={focusNode} onRetry={retryMessage} retryDisabled={isRunning} />
                    ) : (
                        <div className="flex h-full flex-col items-center justify-center px-8 text-center">
                            <div className="grid size-12 place-items-center rounded-2xl" style={{ background: theme.node.fill }}>
                                <Sparkles className="size-5" />
                            </div>
                            <div className="mt-4 text-base font-medium">从一个想法开始</div>
                            <div className="mt-2 max-w-[260px] text-sm leading-6 opacity-55">描述故事、宣传片或现有素材，Agent 会与你沟通并直接操作当前画布</div>
                        </div>
                    )}
                </div>
                {view === "chat" && showLatest ? <div className="flex justify-center pb-2"><Button type="text" size="small" icon={<ArrowDown className="size-3.5" />} style={{ color: theme.node.muted }} onClick={() => {
                    nearBottomRef.current = true;
                    setShowLatest(false);
                    const element = messageListRef.current;
                    if (element) element.scrollTo({ top: element.scrollHeight, behavior: "smooth" });
                }}>回到最新</Button></div> : null}

                {view === "chat" ? (
                    <>
                        {pendingDelete ? (
                            <div className="mx-2 mb-2 overflow-hidden rounded-xl border" style={{ background: theme.node.fill, borderColor: theme.node.stroke }}>
                                <div className="min-w-0 px-3 py-2.5">
                                    <div className="truncate text-sm font-medium">删除「{pendingDelete.title}」？</div>
                                    <div className="mt-0.5 text-xs opacity-55">相关连线和任务记录将按现有逻辑清理</div>
                                </div>
                                <div className="grid grid-cols-2 border-t" style={{ borderColor: theme.node.stroke }}>
                                    <button type="button" className="h-9 cursor-pointer border-0 bg-transparent text-sm" style={{ color: theme.node.text }} onClick={() => answerApproval(false)}>取消</button>
                                    <button type="button" className="h-9 cursor-pointer border-0 border-l bg-transparent text-sm font-medium" style={{ borderColor: theme.node.stroke, color: uiToken.colorError }} onClick={() => answerApproval(true)}>确认执行</button>
                                </div>
                            </div>
                        ) : null}
                        <CanvasAssistantComposer
                            prompt={prompt}
                            isRunning={isRunning}
                            references={composerReferences}
                            availableReferences={resourceReferences}
                            pendingReferences={pendingReferences}
                            agentConfig={agentConfig}
                            onAgentConfigChange={onAgentConfigChange}
                            onPromptChange={setPrompt}
                            onReferenceIdsChange={(ids) => {
                                consumedReferenceNodeClickVersionRef.current = referenceNodeClick.version;
                                const removedSelectedIds = composerReferenceIds.filter((id) => selectedNodeIds.has(id) && !ids.includes(id));
                                if (removedSelectedIds.length) setRemovedReferenceIds((previous) => new Set([...previous, ...removedSelectedIds]));
                                setComposerReferenceIds(ids);
                            }}
                            onSubmit={submit}
                            onStop={stopRun}
                            onOpenUpload={onOpenUpload}
                            onOpenAssets={onOpenAssets}
                            onPasteImage={onPasteImage}
                        />
                    </>
                ) : null}


                <Modal
                    title="删除对话记录？"
                    open={deleteChatIds.length > 0}
                    centered
                    onCancel={() => setDeleteChatIds([])}
                    footer={
                        <>
                            <Button onClick={() => setDeleteChatIds([])}>取消</Button>
                            <Button
                                danger
                                type="primary"
                                onClick={() => {
                                    deleteChatIds.length === historySessions.length ? clearSessions() : removeSessions(deleteChatIds);
                                    setDeleteChatIds([]);
                                }}
                            >
                                删除
                            </Button>
                        </>
                    }
                >
                    <p className="text-sm opacity-60">将删除 {deleteChatIds.length} 条对话记录，此操作不可撤销</p>
                </Modal>
            </motion.aside>
        </motion.div>
    );
}


const AssistantMessages = memo(function AssistantMessages({ messages, skills, nodes, onFocusNode, onRetry, retryDisabled }: {
    messages: CanvasAssistantMessage[];
    skills: AgentSkill[];
    nodes: CanvasNodeData[];
    onFocusNode?: (nodeId: string) => void;
    onRetry: (messageId: string, resume?: boolean) => void;
    retryDisabled: boolean;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    return <>{messages.map((message) => message.role === "assistant" ? (
        <CanvasAssistantProcess key={message.id} message={message} nodes={nodes} onFocusNode={onFocusNode} onRetry={onRetry} retryDisabled={retryDisabled} />
    ) : (
        <div key={message.id} className="flex justify-end">
            <div className="max-w-[88%] whitespace-pre-wrap rounded-xl px-3 py-2 text-sm leading-6" style={{ background: theme.toolbar.activeBg, color: theme.toolbar.activeText }}>
                <UserMessageContent message={message} />
                {message.skillIds?.length ? <div className="mt-3 flex flex-wrap items-center gap-1.5 text-[11px]" style={{ color: theme.node.muted }}><span>本轮 Skill</span>{message.skillIds.map((id) => {
                    const skill = skills.find((item) => item.id === id);
                    return <Tooltip key={id} title={skill?.description || id}><span className="rounded-md border px-1.5 py-0.5" style={{ borderColor: theme.node.stroke, background: theme.toolbar.itemHover, color: theme.node.text }}>{skill?.name || id}</span></Tooltip>;
                })}</div> : null}
            </div>
        </div>
    ))}</>;
});

function AssistantHistory({
    sessions,
    activeSession,
    checkedIds,
    onToggleChecked,
    onOpen,
    onRename,
    onDelete,
}: {
    sessions: CanvasAssistantSession[];
    activeSession: CanvasAssistantSession | null;
    checkedIds: string[];
    onToggleChecked: (id: string, checked: boolean) => void;
    onOpen: (id: string) => void;
    onRename: (id: string, title: string) => void;
    onDelete: (id: string) => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [editingId, setEditingId] = useState<string | null>(null);
    const [draft, setDraft] = useState("");

    return (
        <div className="space-y-1">
            {sessions.map((session) => (
                <div key={session.id} className="group flex items-center gap-2 rounded-lg px-2 py-1.5 transition" style={session.id === activeSession?.id ? { background: theme.node.fill } : undefined}>
                    <input type="checkbox" className="size-4" style={{ accentColor: theme.node.text }} checked={checkedIds.includes(session.id)} onChange={(event) => onToggleChecked(session.id, event.target.checked)} />
                    {editingId === session.id ? (
                        <input
                            autoFocus
                            className="min-w-0 flex-1 rounded-md border bg-transparent px-2 py-1 text-sm outline-none"
                            style={{ borderColor: theme.node.stroke, color: theme.node.text }}
                            value={draft}
                            onChange={(event) => setDraft(event.target.value)}
                            onBlur={() => {
                                onRename(session.id, draft);
                                setEditingId(null);
                            }}
                            onKeyDown={(event) => {
                                if (event.key === "Enter") {
                                    event.preventDefault();
                                    onRename(session.id, draft);
                                    setEditingId(null);
                                }
                                if (event.key === "Escape") setEditingId(null);
                            }}
                        />
                    ) : (
                        <button type="button" className="min-w-0 flex-1 text-left text-sm" onClick={() => onOpen(session.id)}>
                            <span className="block truncate">{session.title}</span>
                            <span className="text-xs opacity-50">{session.messages.length} 条消息</span>
                        </button>
                    )}
                    <Button
                        type="text"
                        shape="circle"
                        size="small"
                        className="opacity-0 transition hover:!bg-[var(--surface-hover)] focus-visible:!opacity-100 group-hover:opacity-100"
                        icon={<Pencil className="size-3.5" />}
                        onClick={() => {
                            setEditingId(session.id);
                            setDraft(session.title);
                        }}
                        title="重命名"
                    />
                    <Button
                        type="text"
                        shape="circle"
                        size="small"
                        className="opacity-0 transition hover:!bg-[var(--surface-hover)] focus-visible:!opacity-100 group-hover:opacity-100"
                        icon={<Trash2 className="size-3.5" />}
                        onClick={() => onDelete(session.id)}
                        title="删除"
                    />
                </div>
            ))}
        </div>
    );
}

function UserMessageContent({ message }: { message: CanvasAssistantMessage }) {
    const references = useMemo(() => message.references?.map(assistantToPromptReference) || [], [message.references]);
    return <CanvasPromptChipInput value={message.text} references={references} onChange={ignorePromptChange} readOnly />;
}

function ignorePromptChange() {}

function nodeToReference(node: CanvasNodeData, resource: CanvasResourceReference): CanvasAssistantReference | null {
    const content = assistantReferenceContentFromNode(node);
    return content ? { id: node.id, type: node.type, title: node.title, label: resource.label, ...content } : null;
}

function createSession(): CanvasAssistantSession {
    const now = new Date().toISOString();
    return {
        id: `local-${nanoid()}`,
        title: "新对话",
        messages: [],
        agentState: {
            phase: "intake",
            approvedNodeIds: [],
            referenceNodeIds: [],
            pendingTaskIds: [],
            completedTaskIds: [],
        },
        createdAt: now,
        updatedAt: now,
    };
}

"use client";

import { type CSSProperties, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { History, Bot, Copy, FileText, ImageIcon, Layers3, Music2, PanelRightClose, Pencil, Plus, RotateCcw, Sparkles, Trash2, Type, Video, X } from "lucide-react";
import { Button, Modal, Tooltip } from "antd";
import { motion } from "motion/react";
import { nanoid } from "nanoid";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";

import { ImageGenerationPending } from "@/components/image-generation-pending";
import { canvasThemes } from "@/lib/canvas-theme";
import { cn } from "@/lib/utils";
import { normalizeSubmittedText } from "@/lib/submitted-text";
import { imageToDataUrl } from "@/services/image-storage";
import { fetchSystemAgentSkillFile, fetchUserAgentSkillFile, type AgentSkill } from "@/services/api/agent-skills";
import { useAssetStore } from "@/stores/use-asset-store";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";
import { useUserStore } from "@/stores/use-user-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { createCanvasAgentState, runCanvasAgent } from "../agent/canvas-agent-runtime";
import type { CanvasAgentContext } from "../agent/canvas-agent-context";
import type { CanvasAgentAction, CanvasAgentToolResult } from "../agent/canvas-agent-tools";
import { CanvasNodeType, type CanvasAgentConfig, type CanvasAgentState, type CanvasAssistantMessage, type CanvasAssistantReference, type CanvasAssistantSession, type CanvasNodeData } from "../types";
import { assistantReferenceContentFromNode, buildAllCanvasResourceReferences, type CanvasResourceReference } from "../utils/canvas-resource-references";
import { assistantToPromptReference, CanvasAssistantComposer } from "./canvas-assistant-composer";
import { CanvasPromptChipInput } from "./canvas-prompt-chip-input";

const PANEL_MOTION_MS = 500;
const PANEL_MOTION_SECONDS = PANEL_MOTION_MS / 1000;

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
    getAgentContext: (state: CanvasAgentState) => CanvasAgentContext;
    onExecuteAction: (action: CanvasAgentAction, messageReferenceNodeIds: string[]) => Promise<CanvasAgentToolResult>;
    onCollapseStart: () => void;
    onCollapse: () => void;
    initialRequest?: { prompt: string; references: CanvasAssistantReference[]; skillIds?: string[] } | null;
    onInitialRequestConsumed?: () => void;
};

type PendingDeleteConfirmation = {
    title: string;
    resolve: (confirmed: boolean) => void;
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
    getAgentContext,
    onExecuteAction,
    onCollapseStart,
    onCollapse,
    initialRequest,
    onInitialRequestConsumed,
}: CanvasAssistantPanelProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const effectiveConfig = useEffectiveConfig();
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const token = useUserStore((state) => state.token);
    const skills = useAgentSkillStore((state) => (Array.isArray(state.skills) ? state.skills : []));
    const selectedSkillIds = useAgentSkillStore((state) => (Array.isArray(state.selectedIds) ? state.selectedIds : []));
    const skillsLoading = useAgentSkillStore((state) => state.isLoading);
    const loadSkills = useAgentSkillStore((state) => state.loadSkills);
    const toggleSkill = useAgentSkillStore((state) => state.toggleSkill);
    const setSelectedSkillIds = useAgentSkillStore((state) => state.setSelectedIds);
    const cleanupImages = useAssetStore((state) => state.cleanupImages);
    const abortRef = useRef<AbortController | null>(null);
    const consumedInitialRequestRef = useRef<typeof initialRequest>(null);
    const pendingDeleteRef = useRef<PendingDeleteConfirmation | null>(null);
    const messageListRef = useRef<HTMLDivElement>(null);
    const consumedReferenceNodeClickVersionRef = useRef(0);
    const [view, setView] = useState<"chat" | "history">("chat");
    const [prompt, setPrompt] = useState("");
    const [isRunning, setIsRunning] = useState(false);
    const [checkedChatIds, setCheckedChatIds] = useState<string[]>([]);
    const [deleteChatIds, setDeleteChatIds] = useState<string[]>([]);
    const [closing, setClosing] = useState(false);
    const [resizing, setResizing] = useState(false);
    const [composerReferenceIds, setComposerReferenceIds] = useState<string[]>([]);
    const [removedReferenceIds, setRemovedReferenceIds] = useState<Set<string>>(new Set());
    const [pendingDelete, setPendingDelete] = useState<PendingDeleteConfirmation | null>(null);
    const [initialSession] = useState(createSession);
    const safeSessions = sessions.length ? sessions : [initialSession];
    const resolvedActiveSessionId = activeSessionId && safeSessions.some((session) => session.id === activeSessionId) ? activeSessionId : safeSessions[0]?.id || null;
    const sessionsRef = useRef<CanvasAssistantSession[]>(safeSessions);
    const activeSessionIdRef = useRef<string | null>(resolvedActiveSessionId);

    useEffect(() => {
        sessionsRef.current = safeSessions;
        activeSessionIdRef.current = resolvedActiveSessionId;
    }, [resolvedActiveSessionId, sessions]);

    const [skillsReady, setSkillsReady] = useState(false);
    useEffect(() => {
        void loadSkills(token || undefined)
            .catch(() => undefined)
            .finally(() => setSkillsReady(true));
    }, [loadSkills, token]);

    useEffect(
        () => () => {
            abortRef.current?.abort();
            pendingDeleteRef.current?.resolve(false);
            pendingDeleteRef.current = null;
        },
        [],
    );

    const activeSession = safeSessions.find((session) => session.id === resolvedActiveSessionId) || safeSessions[0] || null;

    const activeSkills = useMemo(() => skills.filter((skill) => skill.enabled && selectedSkillIds.includes(skill.id)), [selectedSkillIds, skills]);
    const activeSkillIds = useMemo(() => activeSkills.map((skill) => skill.id), [activeSkills]);

    const historySessions = safeSessions.filter((session) => session.messages.length > 0);
    const messages = activeSession?.messages || [];
    const hasMessages = messages.length > 0;
    const selectedNodeKey = useMemo(() => Array.from(selectedNodeIds).sort().join(","), [selectedNodeIds]);

    useEffect(() => {
        if (view !== "chat") return;
        const frame = window.requestAnimationFrame(() => {
            const element = messageListRef.current;
            if (element) element.scrollTop = element.scrollHeight;
        });
        return () => window.cancelAnimationFrame(frame);
    }, [messages, view]);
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
    const settleDeleteConfirmation = (confirmed: boolean) => {
        const pending = pendingDeleteRef.current;
        if (!pending) return;
        pendingDeleteRef.current = null;
        setPendingDelete(null);
        pending.resolve(confirmed);
    };

    useEffect(() => {
        setRemovedReferenceIds(new Set());
    }, [selectedNodeKey]);

    const commitSessions = (nextSessions: CanvasAssistantSession[], nextActiveSessionId = activeSessionIdRef.current) => {
        sessionsRef.current = nextSessions;
        activeSessionIdRef.current = nextActiveSessionId;
        onSessionsChange(nextSessions, nextActiveSessionId);
    };

    const updateSession = (sessionId: string, updater: (session: CanvasAssistantSession) => CanvasAssistantSession) => {
        commitSessions(sessionsRef.current.map((session) => (session.id === sessionId ? updater(session) : session)));
    };

    const appendMessage = (sessionId: string, message: CanvasAssistantMessage) => {
        updateSession(sessionId, (session) => ({
            ...session,
            title: session.messages.length ? session.title : message.text.slice(0, 18) || "新对话",
            messages: [...session.messages, message],
            updatedAt: new Date().toISOString(),
        }));
    };

    const updateMessage = (sessionId: string, messageId: string, patch: Partial<CanvasAssistantMessage>) => {
        updateSession(sessionId, (session) => ({
            ...session,
            messages: session.messages.map((message) => (message.id === messageId ? { ...message, ...patch } : message)),
            updatedAt: new Date().toISOString(),
        }));
    };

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
        cleanupImages({ sessions: next });
        setCheckedChatIds((previous) => previous.filter((id) => !ids.includes(id)));
    };

    const clearSessions = () => {
        const session = createSession();
        commitSessions([session], session.id);
        setCheckedChatIds([]);
        cleanupImages({ sessions: [session] });
    };

    const sendMessage = async (text: string, savedReferences?: CanvasAssistantReference[], savedSkillIds?: string[]) => {
        text = normalizeSubmittedText(text);
        const session = activeSession || createSession();
        if (!activeSession) {
            commitSessions([session], session.id);
        }

        const references = savedReferences || composerReferences;
        const messageReferenceNodeIds = references.map((reference) => reference.id);
        const skillIds = [...(savedSkillIds || activeSkillIds)];
        setSelectedSkillIds([]);
        const selectedSkills = skills.filter((skill) => skill.enabled && skillIds.includes(skill.id));
        const skillPrompt = selectedSkills.length
            ? [
                  "【本轮用户主动启用的 Skill】",
                  "以下是用户本轮主动选择的 Skill 完整定义。按这些 Skill 的创作规则、Prompt 结构和确认门执行；不得声称读取了未出现在本段或工具结果中的内容。需要附属文件时调用 read_skill_file。",
                  ...selectedSkills.map((skill) => `【${skill.name}】\nID: ${skill.id}\ndescription: ${skill.description || "未提供描述"}\n完整定义:\n${skill.content || "未提供定义"}`),
                  "【本轮用户主动启用的 Skill 结束】",
              ].join("\n\n")
            : "";

        const userMessage: CanvasAssistantMessage = { id: nanoid(), role: "user", text, references, skillIds, status: "success" };
        const assistantId = nanoid();
        appendMessage(session.id, userMessage);
        appendMessage(session.id, { id: assistantId, role: "assistant", text: "", skillIds, status: "thinking", activity: "正在理解画布和创作目标" });
        setPrompt("");
        setComposerReferenceIds([]);
        setRemovedReferenceIds(new Set(selectedNodeIds));

        const requestConfig = {
            ...effectiveConfig,
            model: effectiveConfig.textModel || effectiveConfig.model,
            activeChannelId: effectiveConfig.textChannelId || effectiveConfig.activeChannelId,
            textChannelId: effectiveConfig.textChannelId,
        };
        if (!isAiConfigReady(requestConfig, requestConfig.model)) {
            updateMessage(session.id, assistantId, {
                text: "全局文本模型尚未配置完成。请先从应用原有的全局配置入口选择文本模型和渠道，然后再继续。",
                status: "error",
                activity: undefined,
            });
            return;
        }

        const controller = new AbortController();
        abortRef.current = controller;
        setIsRunning(true);
        try {
            const modelReferences = await Promise.all(
                references.map(async (reference) => {
                    if (!reference.dataUrl) return reference;
                    try {
                        return { ...reference, dataUrl: await imageToDataUrl(reference) };
                    } catch {
                        return reference;
                    }
                }),
            );
            let streamedText = "";
            let streamedReasoning = "";
            const result = await runCanvasAgent({
                config: requestConfig,
                initialState: session.agentState,
                protocolMessages: session.protocolMessages,
                userText: text,
                references: modelReferences,
                skillPrompt,
                reasoningEnabled: agentConfig.reasoningEnabled,
                getContext: getAgentContext,
                getInitialContext: (state) => {
                    const context = getAgentContext(state);
                    return { ...context, nodes: [], connections: [] };
                },
                executeAction: async (action) => {
                    if (action.name === "read_skill") {
                        const skillId = typeof action.arguments.skillId === "string" ? action.arguments.skillId : "";
                        const skill = selectedSkills.find((item) => item.id === skillId);
                        return skill ? { ok: true, skillId, name: skill.name, description: skill.description, content: skill.content } : { ok: false, code: "skill_unavailable", message: "Skill 未启用或未选择" };
                    }
                    if (action.name === "read_skill_file") {
                        const skillId = typeof action.arguments.skillId === "string" ? action.arguments.skillId : "";
                        const path = typeof action.arguments.path === "string" ? action.arguments.path : "";
                        const skill = selectedSkills.find((item) => item.id === skillId);
                        if (!skill) return { ok: false, code: "skill_unavailable", message: "Skill 未启用或未选择" };
                        try {
                            const file = skill.source === "user" && token ? await fetchUserAgentSkillFile(token, skill.id, path) : skill.source === "system" ? await fetchSystemAgentSkillFile(skill.id, path) : null;
                            return file ? { ok: true, path: file.path, content: file.content, kind: file.kind } : { ok: false, code: "skill_unavailable", message: "Skill 文件不可用" };
                        } catch {
                            return { ok: false, code: "skill_file_unavailable", message: "Skill 文件不可用" };
                        }
                    }
                    if (action.name !== "delete_node") return onExecuteAction(action, messageReferenceNodeIds);
                    const nodeId = typeof action.arguments.nodeId === "string" ? action.arguments.nodeId : "";
                    const node = nodes.find((item) => item.id === nodeId);
                    const confirmed = await new Promise<boolean>((resolve) => {
                        const pending = { title: node?.title || "未命名节点", resolve };
                        pendingDeleteRef.current = pending;
                        setPendingDelete(pending);
                    });
                    return confirmed ? onExecuteAction(action, messageReferenceNodeIds) : { ok: false, code: "delete_cancelled", message: "用户取消删除，原节点已保留" };
                },
                signal: controller.signal,
                onEvent: (event) => updateMessage(session.id, assistantId, { status: event.status, activity: event.label }),
                onTextDelta: (delta) => {
                    if (delta.content) streamedText += delta.content;
                    if (delta.reasoningContent) streamedReasoning += delta.reasoningContent;
                    updateMessage(session.id, assistantId, {
                        ...(streamedText ? { text: streamedText } : {}),
                        ...(streamedReasoning ? { activity: "正在推理：" + streamedReasoning.slice(-120) } : {}),
                    });
                },
                onCheckpoint: (checkpoint) =>
                    updateSession(session.id, (current) => ({
                        ...current,
                        agentState: checkpoint.state,
                        protocolMessages: checkpoint.protocolMessages,
                        contextCheckpoint: checkpoint.contextCheckpoint,
                        updatedAt: new Date().toISOString(),
                    })),
            });
            updateSession(session.id, (current) => ({
                ...current,
                agentState: result.state,
                protocolMessages: result.protocolMessages,
                contextCheckpoint: result.contextCheckpoint,
                messages: current.messages.map((message) => (message.id === assistantId ? { ...message, text: result.reply, status: "success", activity: undefined } : message)),
                updatedAt: new Date().toISOString(),
            }));
        } catch (error) {
            const stopped = error instanceof Error && error.name === "AbortError";
            updateMessage(session.id, assistantId, {
                text: stopped ? "已停止继续执行。已经创建的节点和已经提交的媒体任务会保留。" : error instanceof Error ? error.message : "Agent 执行失败",
                status: stopped ? "waiting" : "error",
                activity: undefined,
            });
            updateSession(session.id, (current) => ({
                ...current,
                contextCheckpoint: JSON.stringify({ version: 1, state: current.agentState, protocolMessages: current.protocolMessages, interrupted: stopped, savedAt: new Date().toISOString() }),
                updatedAt: new Date().toISOString(),
            }));
        } finally {
            if (abortRef.current === controller) abortRef.current = null;
            setIsRunning(false);
        }
    };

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
                appendMessage(session.id, { id: nanoid(), role: "assistant", text: `首页选择的 Skill 不可用：${names}。请重新选择后发送，不会静默去掉 Skill 后继续。`, skillIds, status: "error" });
                setSelectedSkillIds(skillIds.filter((id) => skills.some((skill) => skill.id === id && skill.enabled)));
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

    const retryMessage = (message: CanvasAssistantMessage) => {
        const index = messages.findIndex((item) => item.id === message.id);
        const user = messages.slice(0, index).findLast((item) => item.role === "user");
        if (user) void sendMessage(user.text, user.references, user.skillIds);
    };

    const startResize = () => {
        const move = (event: MouseEvent) => onWidthChange(Math.min(760, Math.max(320, window.innerWidth - event.clientX)));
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

    const collapse = () => {
        setClosing(true);
        onCollapseStart();
        window.setTimeout(onCollapse, PANEL_MOTION_MS);
    };

    return (
        <motion.div
            className="flex shrink-0"
            initial={{ width: 0, opacity: 0 }}
            animate={{ width: closing ? 0 : width + 1, opacity: closing ? 0 : 1 }}
            transition={{ duration: resizing ? 0 : PANEL_MOTION_SECONDS, ease: [0.22, 1, 0.36, 1] }}
            style={{ overflow: "clip", pointerEvents: closing ? "none" : undefined }}
        >
            <motion.aside
                data-canvas-agent-panel
                className="relative flex shrink-0 flex-col border-l"
                initial={{ x: 48 }}
                animate={{ x: closing ? 28 : 0 }}
                transition={{ duration: resizing ? 0 : PANEL_MOTION_SECONDS, ease: [0.22, 1, 0.36, 1] }}
                style={{ width, background: theme.node.panel, borderColor: theme.node.stroke, color: theme.node.text }}
            >
                <button type="button" className="absolute inset-y-0 left-0 z-40 w-4 -translate-x-1/2 cursor-col-resize" onMouseDown={startResize} aria-label="调整右侧面板宽度" />
                <div className="flex items-center justify-between border-b p-3" style={{ borderColor: theme.node.stroke }}>
                    <div className="flex items-center gap-2 text-sm font-medium">
                        <Bot className="size-4" />
                        {view === "history" ? "历史记录" : "创作 Agent"}
                    </div>
                    <div className="flex items-center gap-1">
                        {view === "history" ? (
                            <>
                                <Tooltip title="删除选中">
                                    <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8" style={iconButtonStyle} icon={<Trash2 className="size-4" />} disabled={!checkedChatIds.length} onClick={() => setDeleteChatIds(checkedChatIds)} />
                                </Tooltip>
                                <Tooltip title="删除全部">
                                    <Button
                                        type="text"
                                        shape="circle"
                                        className="!h-8 !w-8 !min-w-8"
                                        style={iconButtonStyle}
                                        icon={<X className="size-4" />}
                                        disabled={!historySessions.length}
                                        onClick={() => setDeleteChatIds(historySessions.map((session) => session.id))}
                                    />
                                </Tooltip>
                            </>
                        ) : null}
                        <Tooltip title={view === "history" ? "返回对话" : "历史记录"}>
                            <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8" style={iconButtonStyle} icon={<History className="size-4" />} onClick={() => setView(view === "history" ? "chat" : "history")} />
                        </Tooltip>
                        <Tooltip title="新对话">
                            <Button
                                type="text"
                                shape="circle"
                                className="!h-8 !w-8 !min-w-8"
                                style={iconButtonStyle}
                                icon={<Plus className="size-4" />}
                                disabled={!hasMessages}
                                onClick={() => {
                                    startChatSession();
                                    setView("chat");
                                }}
                            />
                        </Tooltip>
                        <Tooltip title="收起对话">
                            <Button type="text" shape="circle" className="!h-8 !w-8 !min-w-8" style={iconButtonStyle} icon={<PanelRightClose className="size-4" />} onClick={collapse} />
                        </Tooltip>
                    </div>
                </div>

                <div ref={messageListRef} className="thin-scrollbar min-h-0 flex-1 space-y-3 overflow-y-auto p-3">
                    {view === "history" ? (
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
                            }}
                            onDelete={(id) => setDeleteChatIds([id])}
                        />
                    ) : messages.length ? (
                        <AssistantMessages messages={messages} skills={skills} nodes={nodes} onFocusNode={onFocusNode} onRetry={retryMessage} />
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

                {view === "chat" ? (
                    <>
                        {pendingDelete ? (
                            <div className="mx-2 mb-2 overflow-hidden rounded-xl border" style={{ background: theme.node.fill, borderColor: theme.node.stroke }}>
                                <div className="min-w-0 px-3 py-2.5">
                                    <div className="truncate text-sm font-medium">删除「{pendingDelete.title}」？</div>
                                    <div className="mt-0.5 text-xs opacity-55">相关连线和任务记录将按现有逻辑清理</div>
                                </div>
                                <div className="grid grid-cols-2 border-t" style={{ borderColor: theme.node.stroke }}>
                                    <button type="button" className="h-9 cursor-pointer border-0 bg-transparent text-sm" style={{ color: theme.node.text }} onClick={() => settleDeleteConfirmation(false)}>
                                        取消
                                    </button>
                                    <button type="button" className="h-9 cursor-pointer border-0 border-l bg-transparent text-sm font-medium" style={{ borderColor: theme.node.stroke, color: "#ef4444" }} onClick={() => settleDeleteConfirmation(true)}>
                                        确认删除
                                    </button>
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
                            skills={skills}
                            selectedSkillIds={selectedSkillIds}
                            onSkillToggle={toggleSkill}
                            onAgentConfigChange={onAgentConfigChange}
                            onPromptChange={setPrompt}
                            onReferenceIdsChange={(ids) => {
                                consumedReferenceNodeClickVersionRef.current = referenceNodeClick.version;
                                const removedSelectedIds = composerReferenceIds.filter((id) => selectedNodeIds.has(id) && !ids.includes(id));
                                if (removedSelectedIds.length) setRemovedReferenceIds((previous) => new Set([...previous, ...removedSelectedIds]));
                                setComposerReferenceIds(ids);
                            }}
                            onSubmit={submit}
                            onStop={() => {
                                settleDeleteConfirmation(false);
                                abortRef.current?.abort();
                            }}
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

const NODE_TYPE_LABEL: Record<string, string> = {
    image: "图片",
    panorama: "全景图",
    text: "文本",
    config: "生成配置",
    video: "视频",
    audio: "音频",
    director: "导演台",
    group: "组",
};

function markdownChildText(children: unknown): string {
    if (typeof children === "string" || typeof children === "number") return String(children);
    if (Array.isArray(children)) return children.map(markdownChildText).join("");
    if (children && typeof children === "object" && "props" in children) {
        const props = children.props;
        if (props && typeof props === "object" && "children" in props) return markdownChildText(props.children);
    }
    return "";
}

function AssistantMarkdown({ children, nodes, onFocusNode }: { children: string; nodes: CanvasNodeData[]; onFocusNode?: (nodeId: string) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const nodeById = useMemo(() => new Map(nodes.map((node) => [node.id, node])), [nodes]);
    const renderBlock = (tag: "p" | "li") => {
        const Tag = tag;
        return ({ children: blockChildren }: { children?: unknown }) => {
            const text = markdownChildText(blockChildren).trim();
            const node = text ? nodeById.get(text) : undefined;
            if (node) return <NodeSummaryCard node={node} onFocus={onFocusNode} />;
            return <Tag>{blockChildren as never}</Tag>;
        };
    };

    return (
        <div
            className={cn(
                "min-w-0 whitespace-normal break-words",
                "[&_p]:my-2 [&_p:first-child]:mt-0 [&_p:last-child]:mb-0",
                "[&_h1]:mb-2 [&_h1]:mt-4 [&_h1]:text-lg [&_h1]:font-semibold [&_h1:first-child]:mt-0",
                "[&_h2]:mb-2 [&_h2]:mt-4 [&_h2]:text-base [&_h2]:font-semibold [&_h2:first-child]:mt-0",
                "[&_h3]:mb-1.5 [&_h3]:mt-3 [&_h3]:font-semibold [&_h3:first-child]:mt-0",
                "[&_h4]:my-2 [&_h4]:font-semibold",
                "[&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-5 [&_ol]:my-2 [&_ol]:list-decimal [&_ol]:pl-5 [&_li]:my-1",
                "[&_blockquote]:my-2 [&_blockquote]:border-l-2 [&_blockquote]:border-[color:var(--agent-markdown-border)] [&_blockquote]:pl-3 [&_blockquote]:opacity-80",
                "[&_hr]:my-3 [&_hr]:border-0 [&_hr]:border-t [&_hr]:border-[color:var(--agent-markdown-border)]",
                "[&_code]:rounded [&_code]:bg-[var(--agent-markdown-surface)] [&_code]:px-1.5 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-[0.85em]",
                "[&_pre]:my-2 [&_pre]:overflow-x-auto [&_pre]:rounded-lg [&_pre]:bg-[var(--agent-markdown-surface)] [&_pre]:p-3",
                "[&_pre_code]:bg-transparent [&_pre_code]:p-0",
                "[&_table]:my-2 [&_table]:w-full [&_table]:border-collapse [&_th]:border-b [&_th]:border-[color:var(--agent-markdown-border)] [&_th]:px-2 [&_th]:py-1.5 [&_th]:text-left [&_td]:border-b [&_td]:border-[color:var(--agent-markdown-border)] [&_td]:px-2 [&_td]:py-1.5",
            )}
            style={
                {
                    "--agent-markdown-surface": theme.toolbar.itemHover,
                    "--agent-markdown-border": theme.node.stroke,
                } as CSSProperties
            }
        >
            <ReactMarkdown remarkPlugins={[remarkGfm]} components={{ a: ASSISTANT_MARKDOWN_LINK, p: renderBlock("p"), li: renderBlock("li") }} skipHtml>
                {children}
            </ReactMarkdown>
        </div>
    );
}

const ASSISTANT_MARKDOWN_LINK: Components["a"] = ({ node: _node, ...props }) => <a {...props} target="_blank" rel="noreferrer" className="font-medium underline underline-offset-4" />;

function NodeSummaryCard({ node, onFocus }: { node: CanvasNodeData; onFocus?: (nodeId: string) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const status = node.metadata?.status || "idle";
    const statusColor = status === "success" ? "#16a34a" : status === "loading" ? "#2563eb" : status === "error" ? "#dc2626" : theme.node.muted;
    const icon =
        node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose ? (
            <Video className="size-3.5" />
        ) : node.type === CanvasNodeType.Audio ? (
            <Music2 className="size-3.5" />
        ) : node.type === CanvasNodeType.Text ? (
            <Type className="size-3.5" />
        ) : node.type === CanvasNodeType.Group ? (
            <Layers3 className="size-3.5" />
        ) : isCanvasImageType(node.type) ? (
            <ImageIcon className="size-3.5" />
        ) : (
            <FileText className="size-3.5" />
        );
    const preview = isCanvasImageType(node.type) && node.metadata?.content && !node.metadata.content.startsWith("data:") ? node.metadata.content : "";
    const excerpt = node.type === CanvasNodeType.Text ? (node.metadata?.content || node.metadata?.prompt || "").slice(0, 80) : (node.metadata?.prompt || "").slice(0, 80);
    return (
        <button
            type="button"
            className="my-2 flex w-full max-w-[260px] items-center gap-2 rounded-xl border px-2.5 py-2 text-left"
            style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }}
            onClick={() => onFocus?.(node.id)}
        >
            <span className="grid size-8 shrink-0 place-items-center overflow-hidden rounded-lg border" style={{ borderColor: theme.node.stroke, background: theme.toolbar.itemHover, color: statusColor }}>
                {preview ? <img src={preview} alt="" className="size-full object-cover" /> : icon}
            </span>
            <span className="min-w-0 flex-1">
                <span className="flex items-center gap-1.5 text-[11px] opacity-60">
                    {icon}
                    {NODE_TYPE_LABEL[node.type] || node.type}
                    <span className="size-1.5 rounded-full" style={{ background: statusColor }} />
                </span>
                <span className="mt-0.5 block truncate text-sm">{node.title || "未命名节点"}</span>
                {excerpt ? <span className="mt-0.5 block truncate text-[11px] opacity-55">{excerpt}</span> : null}
            </span>
        </button>
    );
}

function isCanvasImageType(type: CanvasNodeType) {
    return type === CanvasNodeType.Image || type === CanvasNodeType.Panorama;
}

function AssistantMessages({
    messages,
    skills,
    nodes,
    onFocusNode,
    onRetry,
}: {
    messages: CanvasAssistantMessage[];
    skills: AgentSkill[];
    nodes: CanvasNodeData[];
    onFocusNode?: (nodeId: string) => void;
    onRetry: (message: CanvasAssistantMessage) => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];

    return (
        <>
            {messages.map((message) => {
                const running = message.status === "thinking" || message.status === "running";
                const messageSkills = (message.skillIds || []).map((id) => ({ id, name: skills.find((skill) => skill.id === id)?.name || id }));
                return (
                    <div key={message.id} className={cn("flex flex-col gap-2", message.role === "user" ? "items-end" : "items-start")}>
                        {message.text ? (
                            <div
                                className="max-w-[88%] whitespace-pre-wrap rounded-2xl border px-3 py-2 text-sm leading-6"
                                style={
                                    message.role === "user" ? { background: theme.toolbar.activeBg, borderColor: theme.node.stroke, color: theme.toolbar.activeText } : { background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }
                                }
                            >
                                {message.role === "assistant" ? (
                                    <div className="mb-1 flex items-center gap-1.5 text-xs opacity-60">
                                        <Bot className="size-3.5" />
                                        Agent
                                    </div>
                                ) : null}
                                {message.role === "assistant" ? (
                                    <AssistantMarkdown nodes={nodes} onFocusNode={onFocusNode}>
                                        {message.text}
                                    </AssistantMarkdown>
                                ) : (
                                    <UserMessageContent message={message} />
                                )}
                                {messageSkills.length ? (
                                    <div className="mt-3 flex flex-wrap items-center gap-1.5 text-[11px]" style={{ color: theme.node.muted }}>
                                        <span>本轮 Skill</span>
                                        {messageSkills.map(({ id, name }) => {
                                            const skill = skills.find((item) => item.id === id);
                                            return (
                                                <Tooltip key={id} title={skill?.description || name}>
                                                    <span
                                                        className="cursor-default rounded-md border px-1.5 py-0.5 transition-all duration-150 hover:-translate-y-px hover:shadow-sm"
                                                        style={{ borderColor: theme.node.stroke, background: theme.toolbar.itemHover, color: theme.node.text }}
                                                    >
                                                        {name}
                                                    </span>
                                                </Tooltip>
                                            );
                                        })}
                                    </div>
                                ) : null}
                            </div>
                        ) : null}
                        {running ? <ImageGenerationPending compact label={message.activity || "正在执行"} className="w-[250px] rounded-2xl border" /> : null}
                        {message.role === "assistant" && !running && message.text ? (
                            <div className="flex items-center gap-1">
                                <Button shape="circle" size="small" style={{ borderColor: theme.node.stroke }} icon={<Copy className="size-3.5" />} onClick={() => void navigator.clipboard?.writeText(message.text)} title="复制" />
                                <Button shape="circle" size="small" style={{ borderColor: theme.node.stroke }} icon={<RotateCcw className="size-3.5" />} onClick={() => onRetry(message)} title="重试" />
                            </div>
                        ) : null}
                    </div>
                );
            })}
        </>
    );
}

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
        id: nanoid(),
        title: "新对话",
        messages: [],
        agentState: createCanvasAgentState(),
        protocolMessages: [],
        createdAt: now,
        updatedAt: now,
    };
}

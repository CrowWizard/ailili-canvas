import { requestCanvasAgentTurn } from "@/services/api/canvas-agent";
import type { AiConfig } from "@/stores/use-config-store";
import type {
    CanvasAgentContent,
    CanvasAgentProtocolMessage,
    CanvasAgentState,
    CanvasAssistantMessageStatus,
    CanvasAssistantReference,
} from "../types";
import type { CanvasAgentContext } from "./canvas-agent-context";
import { buildCanvasAgentSkillPrompt } from "./canvas-agent-skills";
import {
    CANVAS_AGENT_TOOLS,
    CanvasAgentProtocolError,
    canvasAgentActionLabel,
    isCanvasAgentMediaAction,
    parseCanvasAgentActions,
    parseCanvasAgentJson,
    userLikelyRequestedCanvasAction,
    type CanvasAgentAction,
    type CanvasAgentToolResult,
} from "./canvas-agent-tools";

const MAX_AGENT_STEPS = 12;
const MAX_PROTOCOL_MESSAGES = 40;
const MAX_PROTOCOL_CHARS = 30000;

function protocolMessageChars(message: CanvasAgentProtocolMessage) {
    return JSON.stringify(message).length;
}

function trimProtocolMessages(messages: CanvasAgentProtocolMessage[]) {
    const deduped = messages.filter((message, index) => {
        if (message.role !== "user" || index === 0) return true;
        const previous = messages[index - 1];
        return !(previous?.role === "user" && JSON.stringify(previous.content) === JSON.stringify(message.content));
    });
    const trimmed = deduped.slice(-MAX_PROTOCOL_MESSAGES);
    const assistantToolCallIds = new Set(
        trimmed.flatMap((message) => (message.role === "assistant" ? (message.toolCalls || []).map((call) => call.id) : [])),
    );
    const validMessages = trimmed.filter((message) => message.role !== "tool" || assistantToolCallIds.has(message.toolCallId));
    let total = 0;
    return validMessages.filter((message) => {
        const size = protocolMessageChars(message);
        if (total + size > MAX_PROTOCOL_CHARS && total > 0) return false;
        total += size;
        return true;
    });
}

export type CanvasAgentRuntimeEvent = {
    status: CanvasAssistantMessageStatus;
    label: string;
};

export type RunCanvasAgentInput = {
    config: AiConfig;
    initialState: CanvasAgentState;
    protocolMessages: CanvasAgentProtocolMessage[];
    userText: string;
    references: CanvasAssistantReference[];
    skillPrompt?: string;
    reasoningEnabled?: boolean;
    getContext: (state: CanvasAgentState) => CanvasAgentContext;
    getInitialContext?: (state: CanvasAgentState) => CanvasAgentContext;
    executeAction: (action: CanvasAgentAction) => Promise<CanvasAgentToolResult>;
    onEvent?: (event: CanvasAgentRuntimeEvent) => void;
    onTextDelta?: (delta: { content?: string; reasoningContent?: string }) => void;
    onCheckpoint?: (checkpoint: { state: CanvasAgentState; protocolMessages: CanvasAgentProtocolMessage[]; contextCheckpoint: string }) => void;
    signal?: AbortSignal;
};

export type RunCanvasAgentResult = {
    reply: string;
    state: CanvasAgentState;
    protocolMessages: CanvasAgentProtocolMessage[];
    contextCheckpoint: string;
};

export function createCanvasAgentState(): CanvasAgentState {
    return {
        phase: "intake",
        approvedNodeIds: [],
        referenceNodeIds: [],
        pendingTaskIds: [],
        completedTaskIds: [],
    };
}

export async function runCanvasAgent(input: RunCanvasAgentInput): Promise<RunCanvasAgentResult> {
    let state = input.initialState;
    let allowTools = true;
    let hasExecutedActions = false;
    let protocolCorrectionUsed = false;
    let protocolMessages: CanvasAgentProtocolMessage[] = trimProtocolMessages([
        ...input.protocolMessages,
        { role: "user" as const, content: buildUserContent(input.userText, input.references, input.config.textModel || input.config.model) },
    ]);
    const createCheckpoint = () => ({
        state,
        protocolMessages: persistCanvasAgentProtocolMessages(protocolMessages),
        contextCheckpoint: JSON.stringify({ version: 1, state, protocolMessages: persistCanvasAgentProtocolMessages(protocolMessages), savedAt: new Date().toISOString() }),
    });
    const hasActiveSkills = Boolean(input.skillPrompt);

    for (let step = 0; step < MAX_AGENT_STEPS; ) {
        throwIfAborted(input.signal);
        input.onEvent?.({ status: "thinking", label: step ? "正在根据画布结果继续" : "正在理解画布和创作目标" });
        const context = step === 0 && input.getInitialContext ? input.getInitialContext(state) : input.getContext(state);
        state = context.agentState;
        const turn = await requestCanvasAgentTurn({
            config: input.config,
            systemPrompt: [buildCanvasAgentSkillPrompt(state.phase, input.userText, context, hasActiveSkills), input.skillPrompt].filter(Boolean).join("\n\n"),
            messages: protocolMessages,
            tools: CANVAS_AGENT_TOOLS,
            allowTools,
            reasoningEnabled: input.reasoningEnabled,
            signal: input.signal,
            onDelta: input.onTextDelta,
        });
        if (turn.usedJsonFallback) allowTools = false;

        const parsedJson = parseCanvasAgentJson(turn.content);
        let actions: CanvasAgentAction[] = [];
        let protocolError: { code: string; message: string } | undefined;
        if (turn.toolCalls.length) {
            try {
                actions = parseCanvasAgentActions(turn.toolCalls.map((toolCall) => ({ id: toolCall.id, name: toolCall.name, arguments: toolCall.arguments })));
            } catch (error) {
                const next = error instanceof CanvasAgentProtocolError ? error : new CanvasAgentProtocolError("invalid_args", error instanceof Error ? error.message : "工具参数无效");
                protocolError = { code: next.code, message: next.message };
            }
        } else {
            protocolError = parsedJson.error;
            actions = parsedJson.actions;
        }

        if (protocolError) {
            const errorResult = {
                ok: false,
                code: protocolError.code,
                message: protocolError.message,
                executed: false,
                maxActions: protocolError.code === "too_many_actions" ? 12 : undefined,
            };
            const correction = [
                "工具协议错误，本批没有执行任何画布操作或媒体任务。",
                `code: ${protocolError.code}`,
                `message: ${protocolError.message}`,
                "请只修复工具名、字段位置和参数类型。保留用户确认的完整 Prompt、来源节点引用和已确认参数，不要改用默认时长，不要声称已提交生成。",
            ].join("\n");
            if (!protocolCorrectionUsed) {
                protocolCorrectionUsed = true;
                protocolMessages = trimProtocolMessages([
                    ...protocolMessages,
                    { role: "assistant", content: turn.content || correction, ...(turn.reasoningContent !== undefined ? { reasoningContent: turn.reasoningContent } : {}), ...(turn.responseItems ? { responseItems: turn.responseItems } : {}), ...(turn.toolCalls.length ? { toolCalls: turn.toolCalls } : {}) },
                    ...(turn.toolCalls.length && allowTools
                        ? turn.toolCalls.map((call) => ({ role: "tool" as const, toolCallId: call.id, name: call.name, content: JSON.stringify(errorResult) }))
                        : [{ role: "user" as const, content: correction + "\n" + JSON.stringify(errorResult) }]),
                ]);
                input.onCheckpoint?.(createCheckpoint());
                continue;
            }
            protocolMessages = trimProtocolMessages([...protocolMessages, { role: "assistant" as const, content: correction, ...(turn.responseItems ? { responseItems: turn.responseItems } : {}) }]);
            const checkpoint = createCheckpoint();
            input.onCheckpoint?.(checkpoint);
            return { reply: correction, ...checkpoint };
        }

        const arrangeRequested = /整理|排列|排序|对齐|布局|排版|重新摆放/.test(input.userText) && !/(不要|别|无需|不用).{0,8}(整理|排列|排序|对齐|布局|排版|重新摆放)/.test(input.userText);
        actions = actions.filter((action) => action.name !== "arrange_nodes" || arrangeRequested);

        if (!actions.length) {
            const reply = (parsedJson.parsed ? parsedJson.reply : turn.content).trim();
            if (!hasExecutedActions && userLikelyRequestedCanvasAction(input.userText) && !looksLikeClarifyingQuestion(reply)) {
                const unsupported = "当前文本模型没有返回可执行的画布工具指令。可以继续讨论文本内容，但无法可靠地自动创建节点或执行生成；请在全局配置中更换支持 Tool Calling 或稳定 JSON 输出的文本模型。";
                protocolMessages = trimProtocolMessages([...protocolMessages, { role: "assistant" as const, content: unsupported, ...(turn.responseItems ? { responseItems: turn.responseItems } : {}) }]);
                const checkpoint = createCheckpoint();
                input.onCheckpoint?.(checkpoint);
                return { reply: unsupported, ...checkpoint };
            }
            const finalReply = reply || "我已经读取当前画布。请告诉我下一步要继续完善哪一部分。";
            protocolMessages = trimProtocolMessages([...protocolMessages, { role: "assistant" as const, content: finalReply, ...(turn.reasoningContent !== undefined ? { reasoningContent: turn.reasoningContent } : {}), ...(turn.responseItems ? { responseItems: turn.responseItems } : {}) }]);
            const checkpoint = createCheckpoint();
            input.onCheckpoint?.(checkpoint);
            return { reply: finalReply, ...checkpoint };
        }

        input.onEvent?.({ status: "running", label: actions.length === 1 ? canvasAgentActionLabel(actions[0]) : "正在执行 " + actions.length + " 个画布操作" });
        const assistantToolMessage: CanvasAgentProtocolMessage = turn.toolCalls.length
            ? { role: "assistant", content: turn.content || undefined, ...(turn.reasoningContent !== undefined ? { reasoningContent: turn.reasoningContent } : {}), ...(turn.responseItems ? { responseItems: turn.responseItems } : {}), toolCalls: actions.map((action) => ({ id: action.id, name: action.name, arguments: action.arguments })) }
            : { role: "assistant", content: turn.content, ...(turn.reasoningContent !== undefined ? { reasoningContent: turn.reasoningContent } : {}), ...(turn.responseItems ? { responseItems: turn.responseItems } : {}) };

        const results = await executeActions(actions, state, input.executeAction, input.signal, input.onEvent);
        hasExecutedActions = true;
        state = results.state;
        step += 1;

        if (turn.toolCalls.length && allowTools) {
            protocolMessages = trimProtocolMessages([
                ...protocolMessages,
                assistantToolMessage,
                ...results.items.map(({ action, result }) => ({
                    role: "tool" as const,
                    toolCallId: action.id,
                    name: action.name,
                    content: JSON.stringify(result),
                })),
            ]);
        } else {
            protocolMessages = trimProtocolMessages([
                ...protocolMessages,
                assistantToolMessage,
                {
                    role: "user" as const,
                    content: "工具执行结果（只可依据这些真实结果继续）：\n" + JSON.stringify(results.items.map(({ action, result }) => ({ tool: action.name, id: action.id, result }))),
                },
            ]);
        }
        input.onCheckpoint?.(createCheckpoint());
    }

    const reply = "本轮已达到安全操作步数上限，当前已完成的节点和任务都已保存。你可以让我继续下一步。";
    protocolMessages = trimProtocolMessages([...protocolMessages, { role: "assistant" as const, content: reply }]);
    const checkpoint = createCheckpoint();
    input.onCheckpoint?.(checkpoint);
    return { reply, ...checkpoint };
}

async function executeActions(
    actions: CanvasAgentAction[],
    initialState: CanvasAgentState,
    executeAction: (action: CanvasAgentAction) => Promise<CanvasAgentToolResult>,
    signal?: AbortSignal,
    onEvent?: (event: CanvasAgentRuntimeEvent) => void,
) {
    let state = initialState;
    const executeOne = async (action: CanvasAgentAction) => {
        throwIfAborted(signal);
        onEvent?.({ status: "running", label: canvasAgentActionLabel(action) });
        try {
            const result = await executeAction(action);
            if (action.name === "set_agent_state" && result.ok) state = applyAgentState(state, action.arguments);
            else state = applyTaskResult(state, result);
            return { action, result };
        } catch (error) {
            return {
                action,
                result: {
                    ok: false,
                    code: "tool_execution_failed",
                    message: error instanceof Error ? error.message : "工具执行失败",
                } satisfies CanvasAgentToolResult,
            };
        }
    };

    const items = actions.every(isCanvasAgentMediaAction)
        ? await Promise.all(actions.map(executeOne))
        : await actions.reduce<Promise<Array<{ action: CanvasAgentAction; result: CanvasAgentToolResult }>>>(
            async (pending, action) => [...(await pending), await executeOne(action)],
            Promise.resolve([]),
        );
    return { items, state };
}

function buildUserContent(text: string, references: CanvasAssistantReference[], modelName: string): CanvasAgentContent {
    const referenceText = references.length
        ? "\n\n本次输入中的节点占位与真实节点一一对应，请按占位分别理解和操作：" + references.map((item) => `${item.label || item.title} → 节点 ${item.id}（${item.title}）`).join("；")
        : "";
    const imageReferences = references.filter((item) => item.dataUrl && (/^data:image\//.test(item.dataUrl) || /^https?:\/\//.test(item.dataUrl)));
    const imageOrderText = imageReferences.length ? "\n随消息附带的图片顺序：" + imageReferences.map((item, index) => `第 ${index + 1} 张 = ${item.label || item.title}`).join("；") : "";
    const images = supportsCanvasAgentImageInput(modelName)
        ? imageReferences.map((item) => ({ type: "image_url" as const, image_url: { url: item.dataUrl as string } }))
        : [];
    if (!images.length) return text + referenceText;
    return [{ type: "text", text: text + referenceText + imageOrderText }, ...images];
}

function supportsCanvasAgentImageInput(modelName: string) {
    const model = modelName.trim().toLowerCase();
    return model === "mimo-v2.5" || /gpt-(?:4o|4\.1|5)|(?:^|[\\/_-])o[134](?:[\\/_-]|$)|gemini|claude|qwen.*(?:vl|vision)|glm-4v|pixtral|llava|internvl|deepseek.*vl|vision/.test(model);
}

function looksLikeClarifyingQuestion(text: string) {
    return /[?？]|请(?:告诉|选择|确认|提供)|需要.{0,12}(?:吗|呢)|希望.{0,12}(?:吗|呢)/.test(text);
}

function persistCanvasAgentProtocolMessages(messages: CanvasAgentProtocolMessage[]) {
    return messages.map((message): CanvasAgentProtocolMessage => {
        if ((message.role === "user" || message.role === "system") && Array.isArray(message.content)) {
            const text = message.content
                .filter((item) => item.type === "text")
                .map((item) => item.text)
                .join("\n")
                .trim();
            return { role: message.role, content: text || "本轮包含图片引用；媒体内容未写入会话记录。" };
        }
        return message;
    });
}

const CANVAS_AGENT_PHASES: CanvasAgentState["phase"][] = ["intake", "concept", "script", "breakdown", "references", "storyboard", "video", "audio", "review", "complete"];

function applyAgentState(state: CanvasAgentState, patch: Record<string, unknown>): CanvasAgentState {
    const phase = typeof patch.phase === "string" ? patch.phase as CanvasAgentState["phase"] : state.phase;
    if (!CANVAS_AGENT_PHASES.includes(phase) || CANVAS_AGENT_PHASES.indexOf(phase) < CANVAS_AGENT_PHASES.indexOf(state.phase)) return state;
    return {
        ...state,
        phase,
        brief: typeof patch.brief === "string" ? patch.brief : state.brief,
        targetDurationSeconds: typeof patch.targetDurationSeconds === "number" ? patch.targetDurationSeconds : state.targetDurationSeconds,
        approvedPlan: typeof patch.approvedPlan === "string" ? patch.approvedPlan : state.approvedPlan,
        approvedNodeIds: Array.isArray(patch.approvedNodeIds) ? [...new Set(patch.approvedNodeIds.filter((id): id is string => typeof id === "string"))] : state.approvedNodeIds,
        referenceNodeIds: Array.isArray(patch.referenceNodeIds) ? [...new Set(patch.referenceNodeIds.filter((id): id is string => typeof id === "string"))] : state.referenceNodeIds,
    };
}

function applyTaskResult(state: CanvasAgentState, result: CanvasAgentToolResult): CanvasAgentState {
    const taskId = typeof result.taskId === "string" ? result.taskId : "";
    if (!taskId) return state;
    const completed = result.status === "success" || result.status === "completed";
    const terminal = completed || result.status === "error" || result.status === "failed";
    return {
        ...state,
        pendingTaskIds: terminal ? state.pendingTaskIds.filter((id) => id !== taskId) : [...new Set([...state.pendingTaskIds, taskId])],
        completedTaskIds: completed ? [...new Set([...state.completedTaskIds, taskId])] : state.completedTaskIds,
    };
}

function throwIfAborted(signal?: AbortSignal) {
    if (!signal?.aborted) return;
    const error = new Error("Agent 已停止");
    error.name = "AbortError";
    throw error;
}

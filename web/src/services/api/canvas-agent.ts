import { mimoTextModels } from "@/lib/mimo-tts";
import { dataUrlToGeminiInlineData, geminiActionUrl, geminiDirectHeaders, geminiErrorMessage, isGeminiConfig } from "@/lib/gemini";
import { aiApiUrl, aiHeaders, refreshRemoteUser } from "@/services/api/image";
import { imageToDataUrl } from "@/services/image-storage";
import { publicChannelForActiveModel, type AiConfig } from "@/stores/use-config-store";
import type { CanvasAgentProtocolMessage, CanvasAgentToolCall } from "@/app/(user)/canvas/types";
import type { CanvasAgentToolDefinition } from "@/app/(user)/canvas/agent/canvas-agent-tools";
import { parseToolArguments, readResponsesOutput, toChatCompletionMessage, toResponsesInputItems } from "@/services/api/canvas-agent-protocol";

export type CanvasAgentModelTurn = {
    content: string;
    reasoningContent?: string;
    responseItems?: Record<string, unknown>[];
    toolCalls: CanvasAgentToolCall[];
    usedJsonFallback: boolean;
};

type RequestCanvasAgentTurnInput = {
    config: AiConfig;
    systemPrompt: string;
    messages: CanvasAgentProtocolMessage[];
    tools: CanvasAgentToolDefinition[];
    allowTools: boolean;
    reasoningEnabled?: boolean;
    signal?: AbortSignal;
    onDelta?: (delta: { content?: string; reasoningContent?: string }) => void;
};

type ChatCompletionPayload = {
    code?: number;
    msg?: string;
    error?: { message?: string };
    choices?: Array<{
        message?: {
            content?: string | null;
            reasoning_content?: string | null;
            tool_calls?: Array<{
                id?: string;
                function?: { name?: string; arguments?: string | Record<string, unknown> };
            }>;
        };
    }>;
    data?: {
        choices?: Array<{
            message?: {
                content?: string | null;
                reasoning_content?: string | null;
                tool_calls?: Array<{
                    id?: string;
                    function?: { name?: string; arguments?: string | Record<string, unknown> };
                }>;
            };
        }>;
    };
};

class CanvasAgentRequestError extends Error {
    status: number;

    constructor(message: string, status: number) {
        super(message);
        this.name = "CanvasAgentRequestError";
        this.status = status;
    }
}

function logCanvasAgentRequest(config: { model: string }, systemPrompt: string, messages: CanvasAgentProtocolMessage[], tools: CanvasAgentToolDefinition[], attempt: number) {
    if (process.env.NODE_ENV === "production") return;
    console.groupCollapsed(`[Canvas Agent] LLM 请求 attempt=${attempt + 1}`);
    console.log("request summary", {
        model: config.model,
        historyMessageCount: messages.length,
        systemPromptChars: systemPrompt.length,
        messageChars: messages.reduce((total, message) => total + JSON.stringify(message).length, 0),
        toolCount: tools.length,
        roles: messages.map((message) => message.role),
    });
    console.groupEnd();
}

export async function requestCanvasAgentTurn(input: RequestCanvasAgentTurnInput): Promise<CanvasAgentModelTurn> {
    const requestConfig = {
        ...input.config,
        model: input.config.textModel || input.config.model,
        activeChannelId: input.config.textChannelId || input.config.activeChannelId,
        textChannelId: input.config.textChannelId,
    };
    const configuredSystemPrompt = (requestConfig.systemPrompts.text || requestConfig.systemPrompt).trim();
    const systemPrompt = configuredSystemPrompt ? configuredSystemPrompt + "\n\n" + input.systemPrompt : input.systemPrompt;
    let messages = input.messages;
    let tools = input.allowTools ? input.tools : [];
    let usedJsonFallback = !input.allowTools;
    let requestError: unknown;

    for (let attempt = 0; attempt < 3; attempt++) {
        try {
            logCanvasAgentRequest(requestConfig, systemPrompt, messages, tools, attempt);
            const message = await requestCompletion(requestConfig, systemPrompt, messages, tools, input.signal, input.onDelta, input.reasoningEnabled);
            return { ...message, usedJsonFallback };
        } catch (error) {
            requestError = error;
            if (hasImageContent(messages) && isImageCompatibilityError(error)) {
                messages = stripImageContent(messages);
                continue;
            }
            if (tools.length && isToolCompatibilityError(error)) {
                tools = [];
                usedJsonFallback = true;
                continue;
            }
            throw error;
        }
    }
    throw requestError;
}

async function requestCompletion(config: AiConfig, systemPrompt: string, messages: CanvasAgentProtocolMessage[], tools: CanvasAgentToolDefinition[], signal?: AbortSignal, onDelta?: RequestCanvasAgentTurnInput["onDelta"], reasoningEnabled?: boolean) {
    const textApiMode = publicChannelForActiveModel(config)?.textApiMode;
    if (isGeminiConfig(config)) return requestGeminiCompletion(config, systemPrompt, messages, tools, signal, reasoningEnabled);
    if (textApiMode === "responses") return requestResponsesCompletion(config, systemPrompt, messages, tools, signal, onDelta, reasoningEnabled);
    const body: Record<string, unknown> = {
        model: config.model,
        messages: [{ role: "system", content: systemPrompt }, ...messages.map(toChatCompletionMessage)],
        stream: Boolean(onDelta),
    };
    if (tools.length) {
        body.tools = tools;
        body.tool_choice = "auto";
    }
    applyChatReasoning(body, config.model, reasoningEnabled);
    const response = await fetch(aiApiUrl(config, "/chat/completions"), {
        method: "POST",
        headers: aiHeaders(config, "application/json"),
        body: JSON.stringify(body),
        signal,
    });
    if (onDelta && response.ok && response.body) return requestStreamingChatCompletion(response, config, onDelta);
    const payload = (await response.json().catch(() => ({}))) as ChatCompletionPayload;
    if (!response.ok || (typeof payload.code === "number" && payload.code !== 0)) {
        throw new CanvasAgentRequestError(readError(payload, response.status), response.status);
    }
    const message = payload.choices?.[0]?.message || payload.data?.choices?.[0]?.message;
    if (!message) throw new CanvasAgentRequestError(readError(payload, response.status) || "文本模型没有返回内容", response.status);
    const normalizedModel = config.model.trim().toLowerCase();
    const preservesReasoningContent = normalizedModel.startsWith("glm-") || mimoTextModels.some((model) => model === normalizedModel);
    const reasoningContent = preservesReasoningContent && typeof message.reasoning_content === "string" ? message.reasoning_content : undefined;

    refreshRemoteUser(config);
    return {
        content: typeof message.content === "string" ? message.content : "",
        ...(reasoningContent !== undefined ? { reasoningContent } : {}),
        toolCalls: (message.tool_calls || []).flatMap((toolCall, index) => {
            const name = toolCall.function?.name?.trim();
            if (!name) return [];
            return [
                {
                    id: toolCall.id || "tool-call-" + index,
                    name,
                    arguments: parseToolArguments(toolCall.function?.arguments),
                },
            ];
        }),
    };
}

async function requestResponsesCompletion(
    config: AiConfig,
    systemPrompt: string,
    messages: CanvasAgentProtocolMessage[],
    tools: CanvasAgentToolDefinition[],
    signal?: AbortSignal,
    onDelta?: RequestCanvasAgentTurnInput["onDelta"],
    reasoningEnabled?: boolean,
) {
    const body: Record<string, unknown> = { model: config.model, instructions: systemPrompt, input: messages.flatMap(toResponsesInputItems), stream: Boolean(onDelta), store: false, include: ["reasoning.encrypted_content"] };
    if (tools.length) body.tools = tools.map((tool) => ({ type: "function", ...tool.function }));
    if (reasoningEnabled) body.reasoning = { effort: "high" };
    const response = await fetch(aiApiUrl(config, "/responses"), { method: "POST", headers: aiHeaders(config, "application/json"), body: JSON.stringify(body), signal });
    if (onDelta && response.ok && response.body) return requestStreamingResponses(response, config, onDelta);
    const payload = (await response.json().catch(() => ({}))) as Record<string, unknown>;
    if (!response.ok) throw new CanvasAgentRequestError(readError(payload, response.status), response.status);
    const output = Array.isArray(payload.output) ? (payload.output as Array<Record<string, unknown>>) : [];
    const { content, reasoningContent, toolCalls } = readResponsesOutput(output);
    if (!content && !toolCalls.length) throw new CanvasAgentRequestError("文本模型没有返回内容", response.status);
    refreshRemoteUser(config);
    return { content, ...(reasoningContent ? { reasoningContent } : {}), responseItems: output, toolCalls };
}

async function requestStreamingResponses(response: Response, config: AiConfig, onDelta: NonNullable<RequestCanvasAgentTurnInput["onDelta"]>) {
    const reader = response.body!.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let content = "";
    let reasoningContent = "";
    let responseItems: Record<string, unknown>[] | undefined;
    let terminalEvent = false;
    const toolCalls = new Map<string, { id: string; name: string; args: string }>();
    const consume = (line: string) => {
        const data = line.startsWith("data:") ? line.slice(5).trim() : "";
        if (!data || data === "[DONE]") return;
        const event = JSON.parse(data) as Record<string, unknown>;
        if (event.type === "error" || event.type === "response.failed" || event.type === "response.incomplete") {
            throw new CanvasAgentRequestError(readResponsesStreamError(event), response.status || 502);
        }
        if (event.type === "response.output_text.delta") {
            const delta = String(event.delta || "");
            content += delta;
            onDelta({ content: delta });
            return;
        }
        if (event.type === "response.reasoning_summary_text.delta" || event.type === "response.reasoning_text.delta") {
            const delta = String(event.delta || "");
            reasoningContent += delta;
            onDelta({ reasoningContent: delta });
            return;
        }
        if (event.type === "response.output_item.added") {
            const item = event.item as Record<string, unknown> | undefined;
            if (item?.type === "function_call") {
                const id = String(item.call_id || item.id || "");
                toolCalls.set(id, { id, name: String(item.name || ""), args: "" });
            }
            return;
        }
        if (event.type === "response.function_call_arguments.delta") {
            const id = String(event.call_id || event.item_id || "");
            const call = toolCalls.get(id) || { id, name: "", args: "" };
            call.args += String(event.delta || "");
            toolCalls.set(id, call);
        }
        if (event.type === "response.completed") {
            terminalEvent = true;
            const response = event.response as Record<string, unknown> | undefined;
            if (!Array.isArray(response?.output)) return;
            responseItems = response.output as Record<string, unknown>[];
            const completed = readResponsesOutput(responseItems);
            if (!content) content = completed.content;
            if (!reasoningContent) reasoningContent = completed.reasoningContent;
        }
        if (event.type === "response.done") terminalEvent = true;
    };
    while (true) {
        const { value, done } = await reader.read();
        buffer += decoder.decode(value || new Uint8Array(), { stream: !done });
        const lines = buffer.split(/\r?\n/);
        buffer = lines.pop() || "";
        for (const line of lines) if (line.trim()) consume(line);
        if (done) {
            if (buffer.trim()) consume(buffer);
            break;
        }
    }
    const streamedToolCalls = [...toolCalls.values()].filter((call) => call.name).map((call) => ({ id: call.id, name: call.name, arguments: parseToolArguments(call.args) }));
    const completedToolCalls = responseItems ? readResponsesOutput(responseItems).toolCalls : [];
    const finalToolCalls = streamedToolCalls.length ? streamedToolCalls : completedToolCalls;
    if (!content && !finalToolCalls.length) {
        throw new CanvasAgentRequestError(terminalEvent ? "文本模型没有返回内容" : "文本模型流式响应未正常结束", response.status || 502);
    }
    refreshRemoteUser(config);
    return { content, ...(reasoningContent ? { reasoningContent } : {}), ...(responseItems ? { responseItems } : {}), toolCalls: finalToolCalls };
}

async function requestStreamingChatCompletion(response: Response, config: AiConfig, onDelta: NonNullable<RequestCanvasAgentTurnInput["onDelta"]>) {
    const reader = response.body!.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let content = "";
    let reasoningContent = "";
    const toolCalls = new Map<number, { id: string; name: string; rawArguments: string }>();
    const consume = (line: string) => {
        const data = line.startsWith("data:") ? line.slice(5).trim() : "";
        if (!data || data === "[DONE]") return;
        const payload = JSON.parse(data) as { choices?: Array<{ delta?: { content?: string | null; reasoning_content?: string | null; tool_calls?: Array<{ index?: number; id?: string; function?: { name?: string; arguments?: string } }> } }> };
        const delta = payload.choices?.[0]?.delta;
        if (!delta) return;
        if (delta.content) {
            content += delta.content;
            onDelta({ content: delta.content });
        }
        if (delta.reasoning_content) {
            reasoningContent += delta.reasoning_content;
            onDelta({ reasoningContent: delta.reasoning_content });
        }
        for (const call of delta.tool_calls || []) {
            const index = call.index ?? toolCalls.size;
            const current = toolCalls.get(index) || { id: call.id || "tool-call-" + index, name: "", rawArguments: "" };
            if (call.id) current.id = call.id;
            if (call.function?.name) current.name = call.function.name;
            current.rawArguments += call.function?.arguments || "";
            toolCalls.set(index, current);
        }
    };
    while (true) {
        const { value, done } = await reader.read();
        buffer += decoder.decode(value || new Uint8Array(), { stream: !done });
        const lines = buffer.split(/\r?\n/);
        buffer = lines.pop() || "";
        for (const line of lines) if (line.trim()) consume(line);
        if (done) {
            if (buffer.trim()) consume(buffer);
            break;
        }
    }
    refreshRemoteUser(config);
    return {
        content,
        ...(reasoningContent ? { reasoningContent } : {}),
        toolCalls: [...toolCalls.values()].filter((call) => call.name).map((call) => ({ id: call.id, name: call.name, arguments: parseToolArguments(call.rawArguments) })),
    };
}

async function requestGeminiCompletion(config: AiConfig, systemPrompt: string, messages: CanvasAgentProtocolMessage[], tools: CanvasAgentToolDefinition[], signal?: AbortSignal, reasoningEnabled?: boolean) {
    const contents = await Promise.all(
        messages
            .filter((message) => message.role !== "system")
            .map(async (message) => {
                if (message.role === "assistant") {
                    return {
                        role: "model",
                        parts: [...(message.content ? [{ text: message.content }] : []), ...(message.toolCalls || []).map((call) => ({ functionCall: { name: call.name, args: call.arguments } }))],
                    };
                }
                if (message.role === "tool") {
                    return { role: "user", parts: [{ functionResponse: { name: message.name, response: parseGeminiToolResponse(message.content) } }] };
                }
                const parts = await Promise.all(
                    (typeof message.content === "string" ? [{ type: "text" as const, text: message.content }] : message.content).map(async (part) => {
                        if (part.type === "text") return { text: part.text };
                        return dataUrlToGeminiInlineData(await imageToDataUrl({ dataUrl: part.image_url.url, url: part.image_url.url }));
                    }),
                );
                return { role: "user", parts };
            }),
    );
    const extraSystemParts = messages
        .filter((message) => message.role === "system")
        .flatMap((message) => (typeof message.content === "string" ? [{ text: message.content }] : message.content.flatMap((part) => (part.type === "text" ? [{ text: part.text }] : []))));
    const body: Record<string, unknown> = {
        model: config.model,
        stream: false,
        systemInstruction: { parts: [{ text: systemPrompt }, ...extraSystemParts] },
        contents,
        ...(tools.length ? { tools: [{ functionDeclarations: tools.map((tool) => tool.function) }] } : {}),
        ...(reasoningEnabled ? { generationConfig: { thinkingConfig: { includeThoughts: true } } } : {}),
    };
    const proxy = Boolean(aiApiUrl(config, "/chat/completions").startsWith("/api/"));
    const channel = publicChannelForActiveModel(config);
    const { model: _model, stream: _stream, ...nativeBody } = body;
    const response = await fetch(proxy ? aiApiUrl(config, "/chat/completions") : geminiActionUrl(channel?.baseUrl || config.baseUrl, config.model, "generateContent"), {
        method: "POST",
        headers: proxy ? aiHeaders(config, "application/json") : geminiDirectHeaders(config),
        body: JSON.stringify(proxy ? body : nativeBody),
        signal,
    });
    const payload = (await response.json().catch(() => ({}))) as Record<string, unknown>;
    if (!response.ok) throw new CanvasAgentRequestError(geminiErrorMessage(payload, "文本模型请求失败"), response.status);
    const candidates = Array.isArray(payload.candidates) ? (payload.candidates as Array<Record<string, unknown>>) : [];
    const parts = candidates.flatMap((candidate) => {
        const content = candidate.content && typeof candidate.content === "object" ? (candidate.content as Record<string, unknown>) : {};
        return Array.isArray(content.parts) ? (content.parts as Array<Record<string, unknown>>) : [];
    });
    if (!parts.length) throw new CanvasAgentRequestError(geminiErrorMessage(payload, "文本模型没有返回内容"), response.status);
    refreshRemoteUser(config);
    return {
        content: parts.map((part) => (typeof part.text === "string" ? part.text : "")).join(""),
        toolCalls: parts.flatMap((part, index) => {
            const call = part.functionCall && typeof part.functionCall === "object" ? (part.functionCall as Record<string, unknown>) : null;
            const name = typeof call?.name === "string" ? call.name.trim() : "";
            return name ? [{ id: `gemini-tool-${index}`, name, arguments: call?.args && typeof call.args === "object" ? (call.args as Record<string, unknown>) : {} }] : [];
        }),
    };
}

function parseGeminiToolResponse(value: string) {
    try {
        const parsed = JSON.parse(value);
        return parsed && typeof parsed === "object" ? parsed : { result: parsed };
    } catch {
        return { result: value };
    }
}

function readError(payload: ChatCompletionPayload, status: number) {
    const message = payload.error?.message || payload.msg;
    if (message) return message;
    if (status === 504) return "文本模型网关超时（504）：请求未在代理等待时间内完成，请检查上游渠道状态或缩短 Agent 上下文后重试";
    return status ? "文本模型请求失败：" + status : "文本模型请求失败";
}

function readResponsesStreamError(event: Record<string, unknown>) {
    const response = event.response && typeof event.response === "object" ? (event.response as Record<string, unknown>) : undefined;
    const error = event.error && typeof event.error === "object" ? (event.error as Record<string, unknown>) : undefined;
    const details = response?.error && typeof response.error === "object" ? (response.error as Record<string, unknown>) : undefined;
    return String(error?.message || details?.message || response?.status_details || event.message || "文本模型流式响应失败");
}

function hasImageContent(messages: CanvasAgentProtocolMessage[]) {
    return messages.some((message) => (message.role === "user" || message.role === "system") && Array.isArray(message.content) && message.content.some((item) => item.type === "image_url"));
}

function stripImageContent(messages: CanvasAgentProtocolMessage[]) {
    return messages.map((message): CanvasAgentProtocolMessage => {
        if ((message.role === "user" || message.role === "system") && Array.isArray(message.content)) {
            return { role: message.role, content: message.content.filter((item) => item.type === "text") };
        }
        return message;
    });
}

function isImageCompatibilityError(error: unknown) {
    return error instanceof CanvasAgentRequestError && /image_url|image input|vision|multimodal|content.*array|unsupported.*image|不支持.*图片|图像输入/i.test(error.message);
}

function isToolCompatibilityError(error: unknown) {
    if (!(error instanceof CanvasAgentRequestError)) return false;
    return error.status === 400 || error.status === 422 || /tools?|tool_choice|function.?call|unknown field|unsupported|not support|不支持|未知字段/i.test(error.message);
}

function applyChatReasoning(body: Record<string, unknown>, modelName: string, reasoningEnabled?: boolean) {
    if (!reasoningEnabled) return;
    const model = modelName.trim().toLowerCase();
    if (mimoTextModels.some((item) => item === model)) body.thinking = { type: "enabled" };
    else body.reasoning_effort = "high";
}

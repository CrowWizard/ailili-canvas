import axios from "axios";
import { LoginRequiredError, StaleSessionError } from "@/lib/auth-required";
import { ApiRequestError, authenticatedFetch } from "@/services/api/request";
import { REQUEST_TIMEOUT_MS, isRequestTimeout } from "@/lib/request-timeout";
import { PendingGenerationTaskError, assertGenerationSession, isGenerationRequestInterrupted } from "@/services/api/generation-task";

import { isMiniMaxChannel, miniMaxModels } from "@/lib/minimax-video";
import { dataUrlToFile } from "@/lib/image-utils";
import { isMimoChannel, mimoModels } from "@/lib/mimo-tts";
import { dataUrlToGeminiInlineData, geminiActionUrl, geminiDirectHeaders, geminiErrorMessage, isGeminiConfig, normalizeGeminiBaseUrl } from "@/lib/gemini";
import { imageToDataUrl, resolveImageReferenceInput } from "@/services/image-storage";
import { stableStorageMedia } from "@/lib/storage-media";
import { buildApiUrl, channelIdForActiveModel, channelProtocolForConfig, directAIProviderForConfig, publicChannelForActiveModel, type AiConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { refreshUserCredits } from "@/services/refresh-user-credits";
import { startCanvasGraphImage } from "@/services/api/canvas-graph-audio";
import type { ReferenceImage } from "@/types/image";
import { nanoid } from "nanoid";

export type ChatCompletionMessage = {
    role: "system" | "user" | "assistant";
    content: string | Array<{ type: "text"; text: string } | { type: "image_url"; image_url: { url: string } }>;
};

export type StructuredTextSchema = {
    name: string;
    schema: Record<string, unknown>;
};

type ImageApiResponse = {
    data?: Array<Record<string, unknown>>;
    error?: { message?: string };
    code?: number;
    msg?: string;
};

type ResponsesApiResponse = {
    output?: Array<Record<string, unknown>>;
    error?: { message?: string };
    code?: number;
    msg?: string;
};

type ChatImagesApiResponse = {
    choices?: Array<{ message?: { images?: Array<{ image_url?: { url?: string } }> } }>;
    error?: { message?: string };
    code?: number;
    msg?: string;
};

type GeneratedImage = { id: string; dataUrl: string; seed?: number };
export type CanvasImageTask = {
    id: string;
    parent_task_id?: string;
    object?: string;
    source?: string;
    source_id?: string;
    node_id?: string;
    channelId?: string;
    userChannelId?: string;
    channelName?: string;
    model?: string;
    prompt?: string;
    status: "queued" | "processing" | "completed" | "failed" | string;
    progress?: number;
    url?: string;
    image_url?: string;
    image_urls?: string[];
    storageKey?: string;
    width?: number;
    height?: number;
    mimeType?: string;
    bytes?: number;
    started_at?: string;
    startedAt?: string;
    created_at?: string;
    createdAt?: string;
    completed_at?: string;
    error?: { message?: string; comment?: string };
    error_detail?: string;
};
export type CanvasImageTaskOptions = { nodeId?: string; source?: "canvas" | "image-workbench" | "workflow"; sourceId?: string; clientTaskId?: string; signal?: AbortSignal; onSubmitting?: () => void | Promise<void>; graphVersion?: number; isCurrent?: () => boolean };

type ParsedImageResponse = {
    images: GeneratedImage[];
    responseBody: string;
};

export class ImageRequestError extends Error {
    detail?: string;

    constructor(message: string, detail?: unknown) {
        super(message);
        this.name = "ImageRequestError";
        this.detail = formatErrorDetail(detail);
    }
}

export type ImageSubmissionOptions = { onSubmitting?: () => void | Promise<void> };

type ImageRequestParams = ImageSubmissionOptions & {
    n: number;
    quality: string;
    size?: string;
    timeoutSeconds: number;
};

const QUALITY_BASE: Record<string, number> = {
    low: 1024,
    medium: 2048,
    high: 2880,
    standard: 1024,
    hd: 2048,
};
const QUALITY_ALIASES: Record<string, string> = {
    "1k": "low",
    "2k": "medium",
    "4k": "high",
};
const IMAGE_MIME = "image/png";
const IMAGE_REQUEST_TIMEOUT_SECONDS = REQUEST_TIMEOUT_MS.image / 1000;

function normalizeQuality(quality: string) {
    const value = quality.trim().toLowerCase();
    if (!value || value === "auto") return "auto";
    const normalized = QUALITY_ALIASES[value] || value;
    return QUALITY_BASE[normalized] ? normalized : "auto";
}

function normalizeBoundedInteger(value: string | number, fallback: number, min: number, max: number) {
    const number = Math.floor(Math.abs(Number(value)));
    if (!Number.isFinite(number) || number < min) return fallback;
    return Math.max(min, Math.min(max, number));
}

function greatestCommonDivisor(a: number, b: number) {
    a = Math.round(a);
    b = Math.round(b);
    while (b) {
        const remainder = a % b;
        a = b;
        b = remainder;
    }
    return a;
}

function resolveSize(quality: string, ratio: string): string | undefined {
    const basePixels = QUALITY_BASE[quality];
    if (!basePixels || ratio === "auto" || !ratio) return undefined;

    const parts = ratio.split(":");
    if (parts.length !== 2) return undefined;
    const w = Number(parts[0]);
    const h = Number(parts[1]);
    if (!w || !h) return undefined;

    const a = greatestCommonDivisor(w, h);

    const unit = Math.round(Math.sqrt((basePixels * basePixels) / ((w / a) * (h / a))) / 16) * 16;
    return `${(w / a) * unit}x${(h / a) * unit}`;
}

function resolveRequestSize(quality: string | undefined, size: string) {
    const value = size.trim();
    if (!value || value === "auto") return undefined;
    if (/^\d+x\d+$/.test(value)) return value;
    // 用户只选了宽高比时,即使 quality=auto 也要折算成具体像素尺寸,避免 "1:1" 这种非法值发到 API。
    return resolveSize(quality && QUALITY_BASE[quality] ? quality : "low", value);
}

function createImageRequestParams(config: AiConfig): ImageRequestParams {
    const normalizedQuality = normalizeQuality(config.quality);
    const zhipu = isZhipuImageModel(config.model);
    const quality = zhipu ? normalizeZhipuImageQuality(config.model, normalizedQuality) : normalizedQuality;
    return {
        n: normalizeBoundedInteger(config.count, 1, 1, 15),
        quality,
        size: resolveRequestSize(quality, config.size),
        timeoutSeconds: IMAGE_REQUEST_TIMEOUT_SECONDS,
    };
}

function isGrokImageModel(model: string) {
    return model.trim().toLowerCase().startsWith("grok-imagine-image");
}

function isGrokImageConfig(config: AiConfig) {
    return isGrokImageModel(config.model);
}

function isZhipuImageModel(model: string) {
    const value = model.trim().toLowerCase();
    return value === "glm-image" || value.startsWith("cogview-");
}

function normalizeZhipuImageQuality(model: string, quality: string) {
    if (model.trim().toLowerCase() === "glm-image") return "hd";
    if (quality === "auto") return quality;
    return quality === "high" || quality === "hd" ? "hd" : "standard";
}

function applyImageGenerationParams(body: Record<string, unknown>, config: AiConfig, params: ImageRequestParams, operation: "generation" | "edit" = "generation") {
    const model = config.model.trim().toLowerCase();
    const zhipu = isZhipuImageModel(model);
    if (zhipu) {
        if (params.size) body.size = params.size;
        if (params.quality !== "auto") body.quality = params.quality;
        return;
    }

    const grok = isGrokImageConfig(config) && (operation === "edit" || !model.includes("edit"));
    if (grok) {
        const size = config.size.trim().toLowerCase();
        if (size && size !== "auto") {
            const match = size.match(/^(\d+)x(\d+)$/);
            if (match) {
                const width = Number(match[1]);
                const height = Number(match[2]);
                const divisor = greatestCommonDivisor(width, height);
                body.aspect_ratio = `${width / divisor}:${height / divisor}`;
            } else {
                body.aspect_ratio = size;
            }
        }
        if (params.quality !== "auto") {
            body.resolution = operation === "edit" && model.includes("edit") ? "1k" : QUALITY_BASE[params.quality] > 1024 ? "2k" : "1k";
        }
        return;
    }

    if (params.size) body.size = params.size;
    if (params.quality) body.quality = params.quality;
}

function applyImageGenerationOptions(body: Record<string, unknown>, config: AiConfig, params: ImageRequestParams) {
    if (isZhipuImageModel(config.model)) return;
    if (params.n > 1) body.n = params.n;
    body.response_format = "url";
}

function assertImageReferencesSupported(model: string, references: ReferenceImage[]) {
    if (references.length && isZhipuImageModel(model)) throw new ImageRequestError("智谱 GLM-Image 和 CogView 仅支持文生图");
}

function normalizeBase64Image(value: string, fallbackMime: string) {
    return value.startsWith("data:") ? value : `data:${fallbackMime};base64,${value}`;
}

function resolveImageDataUrl(item: Record<string, unknown>, mime: string) {
    if (typeof item.b64_json === "string" && item.b64_json) {
        return normalizeBase64Image(item.b64_json, mime);
    }
    if (typeof item.url === "string" && item.url) {
        return item.url;
    }
    return null;
}

function parseImagePayload(payload: ImageApiResponse, mime: string): GeneratedImage[] {
    if (typeof payload.code === "number" && payload.code !== 0) {
        throw new ImageRequestError(payload.msg || "请求失败", payload);
    }
    const images =
        payload.data
            ?.map((item) => resolveImageDataUrl(item, mime))
            .filter((value): value is string => Boolean(value))
            .map((dataUrl) => ({ id: nanoid(), dataUrl })) || [];

    if (images.length === 0) {
        throw new ImageRequestError("接口没有返回图片", payload);
    }

    return images;
}

function parseChatImagesPayload(payload: ChatImagesApiResponse): GeneratedImage[] {
    if (typeof payload.code === "number" && payload.code !== 0) throw new ImageRequestError(payload.msg || "请求失败", payload);
    if (payload.error?.message) throw new ImageRequestError(payload.error.message, payload);
    const images =
        payload.choices
            ?.flatMap((choice) => choice.message?.images || [])
            .map((item) => item.image_url?.url || "")
            .filter(Boolean)
            .map((dataUrl) => ({ id: nanoid(), dataUrl })) || [];
    if (!images.length) throw new ImageRequestError("Chat Completions 没有返回图片", payload);
    return images;
}

function getStringRecordValue(record: Record<string, unknown>, key: string) {
    const value = record[key];
    return typeof value === "string" && value.trim() ? value.trim() : "";
}

function collectResponsesImageStrings(value: unknown, depth = 0): string[] {
    if (depth > 5 || value == null) return [];
    if (typeof value === "string") return value.trim() ? [value.trim()] : [];
    if (Array.isArray(value)) return value.flatMap((item) => collectResponsesImageStrings(item, depth + 1));
    if (typeof value !== "object") return [];
    const record = value as Record<string, unknown>;
    return ["result", "b64_json", "base64", "image", "image_data", "data"].flatMap((key) => collectResponsesImageStrings(record[key], depth + 1));
}

function getResponsesImageResultBase64(result: unknown) {
    return collectResponsesImageStrings(result)[0] || "";
}

function collectResponsesImageBase64(item: Record<string, unknown>) {
    const values: string[] = [];
    const result = getResponsesImageResultBase64(item.result);
    if (result) values.push(result);
    values.push(...collectResponsesImageStrings(item));
    return Array.from(new Set(values));
}

function parseResponsesPayload(payload: ResponsesApiResponse, mime: string): GeneratedImage[] {
    if (typeof payload.code === "number" && payload.code !== 0) {
        throw new ImageRequestError(payload.msg || "请求失败", payload);
    }
    const images =
        payload.output
            ?.filter((item) => item.type === "image_generation_call")
            .flatMap((item) => collectResponsesImageBase64(item))
            .filter(Boolean)
            .map((b64) => ({ id: nanoid(), dataUrl: normalizeBase64Image(b64, mime) })) || [];

    if (images.length === 0) {
        throw new ImageRequestError("Responses API 没有返回图片", payload);
    }

    return images;
}

function readAxiosError(error: unknown, fallback: string) {
    if (axios.isAxiosError<{ error?: { message?: string }; msg?: string; code?: number }>(error)) {
        const responseData = error.response?.data;
        return responseData?.msg || responseData?.error?.message || (error.response?.status ? `${fallback}：${error.response.status}` : fallback);
    }
    return error instanceof Error ? error.message : fallback;
}

async function fetchErrorDetail(response: Response, fallback: string) {
    try {
        const text = await response.text();
        if (!text.trim()) return { message: `${fallback}：${response.status}`, detail: `${response.status} ${response.statusText}` };
        try {
            const payload = JSON.parse(text) as { error?: { message?: string }; msg?: string; message?: string };
            return { message: payload.msg || payload.error?.message || payload.message || `${fallback}：${response.status}`, detail: payload };
        } catch {
            return { message: text.trim() || `${fallback}：${response.status}`, detail: text };
        }
    } catch {
        return { message: `${fallback}：${response.status}`, detail: `${response.status} ${response.statusText}` };
    }
}

function formatErrorDetail(detail: unknown) {
    if (detail == null) return "";
    if (typeof detail === "string") return detail;
    try {
        return JSON.stringify(detail, null, 2);
    } catch {
        return String(detail);
    }
}

async function withTimeout<T>(timeoutSeconds: number, run: (signal: AbortSignal) => Promise<T>) {
    const signal = AbortSignal.timeout(timeoutSeconds * 1000);
    try {
        return await run(signal);
    } catch (error) {
        if (isGenerationRequestInterrupted(error, signal)) throw error;
        if (signal.aborted) throw signal.reason;
        throw error;
    }
}

function isTransientStatus(status: number) {
    return status === 429 || status === 502 || status === 503 || status === 504;
}

function retryDelay(attempt: number) {
    return 700 * attempt;
}

async function requestWithTransientRetry(run: () => Promise<Response>, retries = 2) {
    let lastError: unknown;
    for (let attempt = 0; attempt <= retries; attempt += 1) {
        try {
            const response = await run();
            if (!isTransientStatus(response.status) || attempt === retries) return response;
            lastError = new Error(`上游接口临时不可用：${response.status}`);
        } catch (error) {
            if (isGenerationRequestInterrupted(error)) throw error;
            if (isRequestTimeout(error)) throw error;
            lastError = error;
            if (attempt === retries) throw error;
        }
        await new Promise((resolve) => window.setTimeout(resolve, retryDelay(attempt + 1)));
    }
    throw lastError instanceof Error ? lastError : new Error("请求失败");
}

function parseServerSentEventBlock(block: string) {
    const data = block
        .split(/\r?\n/)
        .filter((line) => line.startsWith("data:"))
        .map((line) => line.slice(5).replace(/^ /, ""))
        .join("\n")
        .trim();
    if (!data || data === "[DONE]") return null;
    return JSON.parse(data) as Record<string, unknown>;
}

async function readJsonServerSentEvents(response: Response, onEvent: (event: Record<string, unknown>) => void) {
    const session = useUserStore.getState();
    if (!response.body) throw new ImageRequestError("接口未返回可读取的流式响应", `${response.status} ${response.statusText}`);
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    const events: Record<string, unknown>[] = [];

    const processBlock = (block: string) => {
        let event: Record<string, unknown> | null = null;
        try {
            event = parseServerSentEventBlock(block);
        } catch (error) {
            throw new ImageRequestError(error instanceof Error ? error.message : "流式响应解析失败", block);
        }
        if (!event) return;
        const error = event.error;
        const eventCode = typeof event.code === "number" ? event.code : undefined;
        const eventMessage = typeof event.msg === "string" ? event.msg : "";
        if (eventCode !== undefined && eventCode !== 0 && eventMessage) throw new ImageRequestError(eventMessage, event);
        if (error && typeof error === "object" && !Array.isArray(error) && "message" in error && typeof error.message === "string") {
            throw new ImageRequestError(error.message, event);
        }
        onEvent(event);
    };

    try {
        while (true) {
            const { value, done } = await reader.read();
            assertGenerationSession(session);
            if (done) break;
            buffer += decoder.decode(value, { stream: true });
            let separatorIndex = buffer.search(/\r?\n\r?\n/);
            while (separatorIndex >= 0) {
                const separator = buffer.match(/\r?\n\r?\n/)?.[0] || "\n\n";
                processBlock(buffer.slice(0, separatorIndex));
                buffer = buffer.slice(separatorIndex + separator.length);
                separatorIndex = buffer.search(/\r?\n\r?\n/);
            }
        }
        buffer += decoder.decode();
        if (buffer.trim()) processBlock(buffer);
        assertGenerationSession(session);
        return events;
    } catch (error) {
        assertGenerationSession(session);
        if (response.headers?.get("X-Billing-ID")) void refreshUserCredits();
        throw error;
    } finally {
        reader.releaseLock();
    }
}

function parseStreamChunk(chunk: string, onDelta: (value: string) => void) {
    let deltaText = "";
    for (const eventBlock of chunk.split("\n\n")) {
        const data = eventBlock
            .split("\n")
            .find((line) => line.startsWith("data: "))
            ?.slice(6);
        if (!data || data === "[DONE]") continue;
        const delta = (JSON.parse(data) as { choices?: Array<{ delta?: { content?: string } }> }).choices?.[0]?.delta?.content || "";
        deltaText += delta;
    }
    if (deltaText) onDelta(deltaText);
}

function withSystemPrompt(config: AiConfig, prompt: string) {
    const systemPrompt = (config.systemPrompts.image || config.systemPrompt).trim();
    return systemPrompt ? `${systemPrompt}\n\n${prompt}` : prompt;
}

function usesAccountProxy(_config: AiConfig) {
    return true;
}

export function aiApiUrl(config: AiConfig, path: string) {
    if (usesAccountProxy(config)) return `/api/v1${path}`;
    const channel = publicChannelForActiveModel(config);
    return buildApiUrl(channel?.baseUrl || config.baseUrl, path);
}

export function aiHeaders(_config: AiConfig, contentType?: string) {
    const token = useUserStore.getState().requireLogin();
    return { Authorization: `Bearer ${token}`, ...(contentType ? { "Content-Type": contentType } : {}) };
}

export function refreshRemoteUser(config: AiConfig) {
    if (usesAccountProxy(config)) void refreshUserCredits();
}

async function fetchGenerationResponse(config: AiConfig, input: string, init: RequestInit) {
    const session = useUserStore.getState();
    try {
        const response = await authenticatedFetch(input, init);
        assertGenerationSession(session);
        if (response.headers?.get("X-Billing-State") === "awaiting_usage") refreshRemoteUser(config);
        return response;
    } catch (error) {
        assertGenerationSession(session);
        if (!isGenerationRequestInterrupted(error)) refreshRemoteUser(config);
        throw error;
    }
}

async function writeLocalAICallLog(config: AiConfig, endpoint: string, startedAt: number, status: number, timeoutSeconds: number, requestBody: string, responseBody: string, error: string) {
    if (config.channelMode !== "local" || usesAccountProxy(config)) return;
    const token = useUserStore.getState().token;
    if (!token) return;
    const channel = publicChannelForActiveModel(config);
    await authenticatedFetch("/api/v1/ai-logs", {
        method: "POST",
        headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}` },
        body: JSON.stringify({
            endpoint,
            method: "POST",
            model: config.model,
            channelId: channel?.id || config.activeChannelId || "",
            channelName: channel?.name || "本地直连",
            status,
            durationMs: Date.now() - startedAt,
            credits: 0,
            requestBody,
            responseBody,
            error,
        }),
    }).catch(() => {});
}

function stringifyLogPayload(value: unknown) {
    value = stableStorageMedia(value);
    if (typeof value === "string") return value;
    try {
        const cloned = JSON.parse(JSON.stringify(value)) as unknown;
        redactLogImages(cloned);
        return JSON.stringify(cloned, null, 2);
    } catch {
        return String(value || "");
    }
}

function redactLogImages(value: unknown) {
    if (!value || typeof value !== "object") return;
    if (Array.isArray(value)) {
        value.forEach(redactLogImages);
        return;
    }
    const record = value as Record<string, unknown>;
    for (const key of Object.keys(record)) {
        const item = record[key];
        if (typeof item === "string" && (item.startsWith("data:image/") || (item.length > 2048 && looksLikeBase64(item)))) {
            record[key] = `[redacted image/string len=${item.length}]`;
            continue;
        }
        redactLogImages(item);
    }
}

function looksLikeBase64(value: string) {
    return /^[A-Za-z0-9+/=]+$/.test(value.slice(0, 200));
}

function summarizeFormData(formData: FormData) {
    const fields: Record<string, string[]> = {};
    const files: Array<{ field: string; name: string; size: number; type: string }> = [];
    formData.forEach((value, key) => {
        if (value instanceof File) {
            files.push({ field: key, name: value.name, size: value.size, type: value.type });
            return;
        }
        fields[key] = [...(fields[key] || []), String(value)];
    });
    return { fields, files };
}

function withSystemMessage(config: AiConfig, messages: ChatCompletionMessage[]) {
    const systemPrompt = (config.systemPrompts.text || config.systemPrompt).trim();
    return systemPrompt ? [{ role: "system" as const, content: systemPrompt }, ...messages] : messages;
}

async function requestImageGenerationSingle(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, params: ImageRequestParams): Promise<GeneratedImage[]> {
    const mime = IMAGE_MIME;

    if (isGeminiConfig(config)) return requestGeminiImageSingle(config, prompt, [], params);

    // 针对 Agnes 渠道文生图模型定制精简 Payload，避免传入官方文档未声明的 seed 参数。
    if (isAgnesImageModel(config.model)) {
        const body: Record<string, unknown> = {
            model: config.model,
            prompt: withSystemPrompt(config, prompt),
        };
        applyAgnesImageSize(body, config, params);

        return requestAndParseImages(config, "/images/generations", body, params.timeoutSeconds, () =>
            requestWithTransientRetry(() =>
                withTimeout(params.timeoutSeconds, (signal) =>
                    fetchGenerationResponse(config, aiApiUrl(config, "/images/generations"), {
                        method: "POST",
                        headers: aiHeaders(config, "application/json"),
                        body: JSON.stringify(body),
                        signal,
                    }),
                ),
            ), async (response) => {
            const payload = (await response.json()) as ImageApiResponse;
            const images = parseImagePayload(payload, mime);
            return { images, responseBody: stringifyLogPayload(payload) };
        }, params.onSubmitting);
    }

    const body: Record<string, unknown> = {
        model: config.model,
        prompt: withSystemPrompt(config, prompt),
    };
    applyImageGenerationParams(body, config, params);
    applyImageGenerationOptions(body, config, params);

    const directProvider = !usesAccountProxy(config) ? directAIProviderForConfig(config) : null;
    if (directProvider) {
        const { requestDirectImages } = await import("@/services/api/direct-ai");
        await params.onSubmitting?.();
        return parseImagePayload(await requestDirectImages(config, directProvider, "/images/generations", body, params.timeoutSeconds), mime);
    }

    return requestAndParseImages(config, "/images/generations", body, params.timeoutSeconds, () =>
        requestWithTransientRetry(() =>
            withTimeout(params.timeoutSeconds, (signal) =>
                fetchGenerationResponse(config, aiApiUrl(config, "/images/generations"), {
                    method: "POST",
                    headers: aiHeaders(config, "application/json"),
                    body: JSON.stringify(body),
                    signal,
                }),
            ),
        ), async (response) => {
        const payload = (await response.json()) as ImageApiResponse;
        return { images: parseImagePayload(payload, mime), responseBody: stringifyLogPayload(payload) };
    }, params.onSubmitting);
}

async function createGrokImageEditBody(config: AiConfig, prompt: string, references: ReferenceImage[], params: ImageRequestParams, signal?: AbortSignal) {
    const body: Record<string, unknown> = {
        model: config.model,
        prompt: withSystemPrompt(config, prompt),
        images: await Promise.all(references.map(async (image) => ({ url: await imageToDataUrl(image, signal) }))),
    };
    if (params.n > 1) body.n = params.n;
    applyImageGenerationParams(body, config, params, "edit");
    body.response_format = "url";
    return body;
}

async function requestGrokImageEditSingle(config: AiConfig, prompt: string, references: ReferenceImage[], params: ImageRequestParams): Promise<GeneratedImage[]> {
    const mime = IMAGE_MIME;
    const body = await createGrokImageEditBody(config, prompt, references, params);
    return requestAndParseImages(config, "/images/edits", body, params.timeoutSeconds, () =>
        requestWithTransientRetry(() =>
            withTimeout(params.timeoutSeconds, (signal) =>
                fetchGenerationResponse(config, aiApiUrl(config, "/images/edits"), {
                    method: "POST",
                    headers: aiHeaders(config, "application/json"),
                    body: JSON.stringify(body),
                    signal,
                }),
            ),
        ), async (response) => {
        const payload = (await response.json()) as ImageApiResponse;
        return { images: parseImagePayload(payload, mime), responseBody: stringifyLogPayload(payload) };
    }, params.onSubmitting);
}

async function requestImageEditSingle(config: AiConfig, prompt: string, references: ReferenceImage[], params: ImageRequestParams): Promise<GeneratedImage[]> {
    if (isGeminiConfig(config)) return requestGeminiImageSingle(config, prompt, references, params);
    if (isGrokImageConfig(config)) return requestGrokImageEditSingle(config, prompt, references, params);

    const mime = IMAGE_MIME;
    const formData = new FormData();
    formData.set("model", config.model);
    formData.set("prompt", withSystemPrompt(config, prompt));
    if (params.n > 1) formData.set("n", String(params.n));
    if (params.size) formData.set("size", params.size);
    if (params.quality) formData.set("quality", params.quality);
    formData.set("response_format", "url");
    const files = await Promise.all(references.map(async (image) => dataUrlToFile({ ...image, dataUrl: await imageToDataUrl(image) })));
    files.forEach((file) => formData.append("image", file));

    const directProvider = !usesAccountProxy(config) ? directAIProviderForConfig(config) : null;
    if (directProvider) {
        const { requestDirectImages } = await import("@/services/api/direct-ai");
        await params.onSubmitting?.();
        return parseImagePayload(await requestDirectImages(config, directProvider, "/images/edits", formData, params.timeoutSeconds), mime);
    }

    return requestAndParseImages(config, "/images/edits", summarizeFormData(formData), params.timeoutSeconds, () =>
        requestWithTransientRetry(() =>
            withTimeout(params.timeoutSeconds, (signal) =>
                fetchGenerationResponse(config, aiApiUrl(config, "/images/edits"), {
                    method: "POST",
                    headers: aiHeaders(config),
                    body: formData,
                    signal,
                }),
            ),
        ), async (response) => {
        const payload = (await response.json()) as ImageApiResponse;
        return { images: parseImagePayload(payload, mime), responseBody: stringifyLogPayload(payload) };
    }, params.onSubmitting);
}

function createResponsesImageTool(params: ImageRequestParams, isEdit: boolean) {
    const tool: Record<string, unknown> = {
        type: "image_generation",
        action: isEdit ? "edit" : "generate",
        size: params.size || "auto",
    };
    if (params.quality) tool.quality = params.quality;
    return tool;
}

function createResponsesInput(prompt: string, inputImageDataUrls: string[]) {
    if (!inputImageDataUrls.length) return prompt;
    return [
        {
            role: "user",
            content: [
                { type: "input_text", text: prompt },
                ...inputImageDataUrls.map((dataUrl) => ({
                    type: "input_image",
                    image_url: dataUrl,
                })),
            ],
        },
    ];
}

function createChatImageBody(config: AiConfig, prompt: string, inputImageDataUrls: string[], params: ImageRequestParams) {
    const image = geminiImageSettings(config.model, config.quality, config.size, params.size);
    const imageConfig = {
        ...(image.aspectRatio ? { aspect_ratio: image.aspectRatio } : {}),
        ...(image.imageSize ? { image_size: image.imageSize } : {}),
    };
    const text = withSystemPrompt(config, prompt);
    return {
        model: config.model,
        messages: [
            {
                role: "user",
                content: inputImageDataUrls.length ? [{ type: "text", text }, ...inputImageDataUrls.map((url) => ({ type: "image_url", image_url: { url } }))] : text,
            },
        ],
        modalities: ["image", "text"],
        ...(Object.keys(imageConfig).length ? { image_config: imageConfig } : {}),
        stream: false,
    };
}

async function requestResponsesSingle(config: AiConfig, prompt: string, inputImageDataUrls: string[], params: ImageRequestParams): Promise<GeneratedImage[]> {
    const mime = IMAGE_MIME;
    const body: Record<string, unknown> = {
        model: config.model,
        input: createResponsesInput(withSystemPrompt(config, prompt), inputImageDataUrls),
        tools: [createResponsesImageTool(params, inputImageDataUrls.length > 0)],
        tool_choice: "required",
    };

    return requestAndParseImages(config, "/responses", body, params.timeoutSeconds, () =>
        requestWithTransientRetry(() =>
            withTimeout(params.timeoutSeconds, (signal) =>
                fetchGenerationResponse(config, aiApiUrl(config, "/responses"), {
                    method: "POST",
                    headers: aiHeaders(config, "application/json"),
                    body: JSON.stringify(body),
                    signal,
                }),
            ),
        ), async (response) => {
        const payload = (await response.json()) as ResponsesApiResponse;
        return { images: parseResponsesPayload(payload, mime), responseBody: stringifyLogPayload(payload) };
    }, params.onSubmitting);
}

async function requestChatImagesSingle(config: AiConfig, prompt: string, inputImageDataUrls: string[], params: ImageRequestParams): Promise<GeneratedImage[]> {
    const body = createChatImageBody(config, prompt, inputImageDataUrls, params);
    return requestAndParseImages(config, "/chat/completions", body, params.timeoutSeconds, () =>
        requestWithTransientRetry(() =>
            withTimeout(params.timeoutSeconds, (signal) =>
                fetchGenerationResponse(config, aiApiUrl(config, "/chat/completions"), {
                    method: "POST",
                    headers: aiHeaders(config, "application/json"),
                    body: JSON.stringify(body),
                    signal,
                }),
            ),
        ), async (response) => {
        const payload = (await response.json()) as ChatImagesApiResponse;
        return { images: parseChatImagesPayload(payload), responseBody: stringifyLogPayload(payload) };
    }, params.onSubmitting);
}

async function requestAndParseImages(config: AiConfig, endpoint: string, requestBody: unknown, timeoutSeconds: number, fetchResponse: () => Promise<Response>, parseResponse: (response: Response) => Promise<ParsedImageResponse>, onSubmitting?: () => void | Promise<void>) {
    await onSubmitting?.();
    const session = useUserStore.getState();
    const startedAt = Date.now();
    let logged = false;
    try {
        const response = await fetchResponse();
        if (!response.ok) {
            const error = await fetchErrorDetail(response, "请求失败");
            logged = true;
            void writeLocalAICallLog(config, endpoint, startedAt, response.status, timeoutSeconds, stringifyLogPayload(requestBody), stringifyLogPayload(error.detail || error.message), error.message);
            throw new ImageRequestError(error.message, error.detail);
        }
        const parsed = await parseResponse(response);
        assertGenerationSession(session);
        logged = true;
        void writeLocalAICallLog(config, endpoint, startedAt, response.status, timeoutSeconds, stringifyLogPayload(requestBody), parsed.responseBody, "");
        return parsed.images;
    } catch (error) {
        assertGenerationSession(session);
        if (!logged && !isGenerationRequestInterrupted(error)) refreshRemoteUser(config);
        if (!logged) {
            void writeLocalAICallLog(config, endpoint, startedAt, 0, timeoutSeconds, stringifyLogPayload(requestBody), "", error instanceof ImageRequestError ? error.detail || error.message : error instanceof Error ? error.message : "请求失败");
        }
        throw error;
    }
}

async function requestImages(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, references: ReferenceImage[], options?: ImageSubmissionOptions): Promise<GeneratedImage[]> {
    assertImageReferencesSupported(config.model, references);
    const params = { ...createImageRequestParams(config), ...options };
    const inputImageDataUrls = references.length ? await Promise.all(references.map((image) => imageToDataUrl(image))) : [];
    const useConcurrentSingleRequests = isGeminiConfig(config) || config.apiMode === "responses" || config.apiMode === "chat" || isZhipuImageModel(config.model);
    if (params.n > 1 && useConcurrentSingleRequests) {
        const results = await Promise.allSettled(Array.from({ length: params.n }, () => requestImages({ ...config, count: "1" }, prompt, references, options)));
        const images = results.flatMap((result) => (result.status === "fulfilled" ? result.value : []));
        if (images.length) return images;
        const firstError = results.find((result): result is PromiseRejectedResult => result.status === "rejected");
        throw firstError?.reason || new Error("所有并发请求均失败");
    }
    if (references.length && isAgnesImageModel(config.model)) {
        return requestAgnesImageEdit(config, prompt, references, params);
    }
    if (config.apiMode === "chat" && !isGeminiConfig(config) && !isZhipuImageModel(config.model)) return requestChatImagesSingle(config, prompt, inputImageDataUrls, params);
    if (config.apiMode === "responses" && !isGeminiConfig(config) && !isZhipuImageModel(config.model)) return requestResponsesSingle(config, prompt, inputImageDataUrls, params);
    return references.length ? requestImageEditSingle(config, prompt, references, params) : requestImageGenerationSingle(config, prompt, params);
}

export async function requestGeneration(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, options?: ImageSubmissionOptions) {
    const session = useUserStore.getState();
    try {
        const images = await requestImages(config, prompt, [], options);
        assertGenerationSession(session);
        refreshRemoteUser(config);
        return images;
    } catch (error) {
        if (isGenerationRequestInterrupted(error)) throw error;
        if (error instanceof ImageRequestError) throw error;
        if (error instanceof Error) throw error;
        throw new Error("请求失败");
    }
}

export async function requestEdit(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, references: ReferenceImage[], options?: ImageSubmissionOptions) {
    const session = useUserStore.getState();
    try {
        const images = await requestImages(config, prompt, references, options);
        assertGenerationSession(session);
        refreshRemoteUser(config);
        return images;
    } catch (error) {
        if (isGenerationRequestInterrupted(error)) throw error;
        if (error instanceof ImageRequestError) throw error;
        if (error instanceof Error) throw error;
        throw new Error("请求失败");
    }
}

async function withImageTaskDeadline<T>(timeoutMs: number, parent: AbortSignal | undefined, run: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const controller = new AbortController();
    if (parent?.aborted) throw parent.reason;
    const { promise, reject } = Promise.withResolvers<never>();
    const abort = () => {
        controller.abort(parent?.reason);
        reject(controller.signal.reason);
    };
    parent?.addEventListener("abort", abort, { once: true });
    const timeoutError = new DOMException("Image task request timed out", "TimeoutError");
    const timer = setTimeout(() => {
        controller.abort(timeoutError);
        reject(timeoutError);
    }, timeoutMs);
    try {
        return await Promise.race([run(controller.signal), promise]);
    } finally {
        clearTimeout(timer);
        parent?.removeEventListener("abort", abort);
    }
}

export async function createCanvasImageTask(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, references: ReferenceImage[], options: CanvasImageTaskOptions = {}): Promise<CanvasImageTask> {
    if (options.graphVersion !== 1 && !usesAccountProxy(config)) {
        const images = await requestImages({ ...config, count: "1" }, prompt, references, options);
        const [image] = images;
        if (!image) throw new Error("接口没有返回图片");
        return { id: options.clientTaskId || nanoid(), source: options.source || "canvas", source_id: options.sourceId || "", node_id: options.nodeId || "", model: config.model, prompt, status: "completed", progress: 100, image_url: image.dataUrl };
    }
    const { token, sessionId, sessionVersion } = useUserStore.getState();
    const session = { token, sessionId, sessionVersion };
    const params = createImageRequestParams({ ...config, count: "1" });
    const clientTaskId = options.clientTaskId || `image_task_${nanoid()}`;
    const request = await withImageTaskDeadline(30_000, options.signal, (signal) => createCanvasImageTaskRequest({ ...config, count: "1" }, prompt, references, params, { ...options, clientTaskId }, signal));
    assertGenerationSession(session);
    options.signal?.throwIfAborted();
    if (options.graphVersion === 1) {
        if (!options.sourceId || !options.nodeId || !options.clientTaskId) throw new Error("缺少画布、节点或请求 ID");
        if (options.isCurrent && !options.isCurrent()) throw new StaleSessionError();
        if (typeof request.body !== "string") throw new Error("关系图片请求暂不支持此参考图片格式，未提交生成");
        const body = JSON.parse(request.body) as { endpoint: string; request: Record<string, unknown> };
        return startCanvasGraphImage(options.sourceId, options.nodeId, clientTaskId, body.endpoint, body.request);
    }
    await options.onSubmitting?.();
    assertGenerationSession(session);
    options.signal?.throwIfAborted();
    try {
        const task = await withImageTaskDeadline(REQUEST_TIMEOUT_MS.submit, options.signal, async (signal) => {
            const response = await authenticatedFetch("/api/v1/canvas/image-tasks", { ...request, signal });
            assertGenerationSession(session);
            if (response.status === 401 || response.status === 403) throw new ApiRequestError("认证失效或无权访问图片任务", response.status, response.status, null);
            if (!response.ok) {
                const text = await response.text();
                let detail: unknown;
                try { detail = JSON.parse(text); } catch { throw new Error("图片任务响应无法解析"); }
                if (!detail || typeof detail !== "object" || !("code" in detail) || typeof detail.code !== "number" || detail.code === 0) throw new Error("图片任务响应无法确认拒绝状态");
                const payload = detail as { code: number; msg?: string; error?: { message?: string } };
                throw new ImageRequestError(payload.msg || payload.error?.message || `图片任务创建失败：${response.status}`, detail);
            }
            const payload = await response.json() as { code?: number; msg?: string; data?: CanvasImageTask };
            assertGenerationSession(session);
            signal.throwIfAborted();
            if (payload && typeof payload.code === "number" && payload.code !== 0) throw new ImageRequestError(payload.msg || "图片任务创建失败", payload);
            if (payload?.code !== 0 || !payload.data?.id) throw new Error("图片任务响应无效，无法确认受理状态");
            return payload.data;
        });
        assertGenerationSession(session);
        refreshRemoteUser(config);
        return task;
    } catch (error) {
        options.signal?.throwIfAborted();
        assertGenerationSession(session);
        if (error instanceof ImageRequestError || error instanceof ApiRequestError || error instanceof LoginRequiredError || error instanceof StaleSessionError) throw error;
        if (error && typeof error === "object" && "status" in error && (error.status === 401 || error.status === 403)) throw error;
        refreshRemoteUser(config);
        try {
            const task = await pollCanvasImageTaskStatus(clientTaskId);
            assertGenerationSession(session);
            return task;
        } catch (lookupError) {
            assertGenerationSession(session);
            if (isGenerationRequestInterrupted(lookupError)) throw lookupError;
            throw new PendingGenerationTaskError(clientTaskId);
        }
    }
}

export class ImageTaskNotFoundError extends Error {
    readonly code = "IMAGE_TASK_NOT_FOUND";
    constructor() {
        super("图片任务不存在");
        this.name = "ImageTaskNotFoundError";
    }
}

export function isImageTaskNotFound(error: unknown): boolean {
    return error instanceof ImageTaskNotFoundError || Boolean(error && typeof error === "object" && "code" in error && error.code === "IMAGE_TASK_NOT_FOUND");
}

export async function pollCanvasImageTaskStatus(taskId: string): Promise<CanvasImageTask> {
    const current = useUserStore.getState();
    const token = current.requireLogin();
    const session = { token, sessionId: current.sessionId, sessionVersion: current.sessionVersion };
    return withImageTaskDeadline(REQUEST_TIMEOUT_MS.read, undefined, async (signal) => {
        const response = await authenticatedFetch(`/api/v1/canvas/image-tasks/${encodeURIComponent(taskId)}`, { headers: { Authorization: `Bearer ${token}` }, signal });
        assertGenerationSession(session);
        if (response.status === 401 || response.status === 403) throw new ApiRequestError("认证失效或无权访问图片任务", response.status, response.status, null);
        if (response.status === 404) {
            const payload = await response.clone().json().catch(() => null) as { data?: { code?: string } } | null;
            assertGenerationSession(session);
            if (payload?.data?.code === "IMAGE_TASK_NOT_FOUND") throw new ImageTaskNotFoundError();
        }
        if (!response.ok) {
            const error = await fetchErrorDetail(response, "读取图片任务失败");
            assertGenerationSession(session);
            throw new ImageRequestError(error.message, error.detail);
        }
        const payload = await response.json() as { code?: number; msg?: string; data?: CanvasImageTask };
        assertGenerationSession(session);
        signal.throwIfAborted();
        if (payload.code !== 0 || !payload.data) throw new ImageRequestError(payload.msg || "读取图片任务失败", payload);
        void refreshUserCredits({ id: `image:${taskId}`, status: payload.data.status });
        return payload.data;
    });
}


async function createCanvasImageTaskRequest(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, references: ReferenceImage[], params: ImageRequestParams, options: CanvasImageTaskOptions, signal?: AbortSignal): Promise<RequestInit> {
    signal?.throwIfAborted();
    assertImageReferencesSupported(config.model, references);
    const taskChannelId = channelIdForActiveModel(config);
    const taskChannelHeader: Record<string, string> = config.channelMode === "remote" && taskChannelId ? { "X-Model-Channel-ID": taskChannelId } : {};
    const tokenHeaders = { ...aiHeaders(config), ...taskChannelHeader };
    const jsonHeaders = { ...aiHeaders(config, "application/json"), ...taskChannelHeader };
    const meta = { nodeId: options.nodeId || "", source: options.source || "canvas", sourceId: options.sourceId || "", clientTaskId: options.clientTaskId || "", prompt, channelId: taskChannelId };
    if (isGeminiConfig(config)) {
        const body = await createGeminiImageBody(config, prompt, references, params, signal);
        return {
            method: "POST",
            headers: jsonHeaders,
            body: JSON.stringify({ endpoint: references.length ? "/images/edits" : "/images/generations", ...meta, request: body }),
        };
    }
    if (references.length && isAgnesImageModel(config.model)) {
        const imageUrls = await Promise.all(
            references.map(async (ref) => {
                return resolveImageReferenceInput(ref, "url", { signal });
            }),
        );
        const body: Record<string, unknown> = {
            model: config.model,
            prompt: withSystemPrompt(config, prompt),
            extra_body: { image: imageUrls },
        };
        applyAgnesImageSize(body, config, params);
        return {
            method: "POST",
            headers: jsonHeaders,
            body: JSON.stringify({ endpoint: "/images/generations", ...meta, request: body }),
        };
    }
    if (config.apiMode === "chat" && !isZhipuImageModel(config.model)) {
        const inputImageDataUrls = references.length ? await Promise.all(references.map((image) => imageToDataUrl(image, signal))) : [];
        return {
            method: "POST",
            headers: jsonHeaders,
            body: JSON.stringify({ endpoint: "/chat/completions", ...meta, request: createChatImageBody(config, prompt, inputImageDataUrls, params) }),
        };
    }
    if (config.apiMode === "responses" && !isZhipuImageModel(config.model)) {
        const inputImageDataUrls = references.length ? await Promise.all(references.map((image) => imageToDataUrl(image, signal))) : [];
        const body: Record<string, unknown> = {
            model: config.model,
            input: createResponsesInput(withSystemPrompt(config, prompt), inputImageDataUrls),
            tools: [createResponsesImageTool(params, inputImageDataUrls.length > 0)],
            tool_choice: "required",
        };
        return {
            method: "POST",
            headers: jsonHeaders,
            body: JSON.stringify({ endpoint: "/responses", ...meta, request: body }),
        };
    }
    if (references.length && isGrokImageConfig(config)) {
        const body = await createGrokImageEditBody(config, prompt, references, params, signal);
        return {
            method: "POST",
            headers: jsonHeaders,
            body: JSON.stringify({ endpoint: "/images/edits", ...meta, request: body }),
        };
    }
    if (references.length) {
        const formData = new FormData();
        formData.set("_canvas_endpoint", "/images/edits");
        formData.set("_canvas_source", meta.source);
        formData.set("_canvas_node_id", meta.nodeId);
        formData.set("_canvas_source_id", meta.sourceId);
        formData.set("_canvas_task_id", meta.clientTaskId);
        formData.set("_canvas_prompt", meta.prompt);
        if (meta.channelId) formData.set("_canvas_channel_id", meta.channelId);
        formData.set("model", config.model);
        formData.set("prompt", withSystemPrompt(config, prompt));
        if (params.n > 1) formData.set("n", String(params.n));
        if (params.quality) formData.set("quality", params.quality);
        formData.set("response_format", "url");
        if (params.size) formData.set("size", params.size);
        const files = await Promise.all(references.map(async (image) => dataUrlToFile({ ...image, dataUrl: await imageToDataUrl(image, signal) })));
        files.forEach((file) => formData.append("image", file));
        return { method: "POST", headers: tokenHeaders, body: formData };
    }
    if (isAgnesImageModel(config.model)) {
        const body: Record<string, unknown> = {
            model: config.model,
            prompt: withSystemPrompt(config, prompt),
        };
        applyAgnesImageSize(body, config, params);
        return {
            method: "POST",
            headers: jsonHeaders,
            body: JSON.stringify({ endpoint: "/images/generations", ...meta, request: body }),
        };
    }
    const body: Record<string, unknown> = {
        model: config.model,
        prompt: withSystemPrompt(config, prompt),
    };
    applyImageGenerationParams(body, config, params);
    applyImageGenerationOptions(body, config, params);
    return {
        method: "POST",
        headers: jsonHeaders,
        body: JSON.stringify({ endpoint: "/images/generations", ...meta, request: body }),
    };
}

export async function requestImageQuestion(config: AiConfig, messages: ChatCompletionMessage[], onDelta: (text: string) => void) {
    const textApiMode = publicChannelForActiveModel(config)?.textApiMode;
    if (isGeminiConfig(config)) return requestGeminiText(config, messages, onDelta);
    if (textApiMode === "responses") return requestResponsesText(config, messages, onDelta);
    let answer = "";

    try {
        await withTimeout(IMAGE_REQUEST_TIMEOUT_SECONDS, async (signal) => {
            const response = await fetchGenerationResponse(config, aiApiUrl(config, "/chat/completions"), {
                method: "POST",
                headers: {
                    ...aiHeaders(config, "application/json"),
                } as Record<string, string>,
                body: JSON.stringify({
                    model: config.model,
                    messages: withSystemMessage(config, messages),
                    stream: true,
                }),
                signal,
            });
            if (!response.ok) {
                const detail = await fetchErrorDetail(response, "请求失败");
                throw new Error(detail.message);
            }

            await readJsonServerSentEvents(response, (event) => {
                const delta = (event.choices as Array<{ delta?: { content?: string } }> | undefined)?.[0]?.delta?.content || "";
                if (!delta) return;
                answer += delta;
                onDelta(answer);
            });
        });
    } catch (error) {
        throw new Error(error instanceof Error ? error.message : "请求失败");
    }
    refreshRemoteUser(config);
    return answer || "没有返回内容";
}

async function requestResponsesText(config: AiConfig, messages: ChatCompletionMessage[], onDelta: (text: string) => void) {
    const configuredSystemPrompt = (config.systemPrompts.text || config.systemPrompt).trim();
    const explicitSystemPrompt = messages
        .filter((message) => message.role === "system")
        .map((message) => textContent(message.content))
        .filter(Boolean)
        .join("\n\n");
    const instructions = [configuredSystemPrompt, explicitSystemPrompt].filter(Boolean).join("\n\n");
    let answer = "";
    await withTimeout(IMAGE_REQUEST_TIMEOUT_SECONDS, async (signal) => {
        const response = await fetchGenerationResponse(config, aiApiUrl(config, "/responses"), {
            method: "POST",
            headers: aiHeaders(config, "application/json"),
            body: JSON.stringify({
                model: config.model,
                ...(instructions ? { instructions } : {}),
                input: messages.filter((message) => message.role !== "system").map((message) => ({ role: message.role, content: responsesTextContent(message.content) })),
                stream: true,
                store: false,
            }),
            signal,
        });
        if (!response.ok) {
            const detail = await fetchErrorDetail(response, "请求失败");
            throw new Error(detail.message);
        }

        await readJsonServerSentEvents(response, (event) => {
            if (event.type === "error" || event.type === "response.failed" || event.type === "response.incomplete") {
                throw new Error(readTextResponseError(event, response.status || 502));
            }
            if (event.type !== "response.output_text.delta" || typeof event.delta !== "string") return;
            answer += event.delta;
            onDelta(answer);
        });
    });
    refreshRemoteUser(config);
    return answer || "没有返回内容";
}

function textContent(content: ChatCompletionMessage["content"]) {
    return typeof content === "string"
        ? content
        : content
              .filter((part) => part.type === "text")
              .map((part) => part.text)
              .join("\n");
}

function responsesTextContent(content: ChatCompletionMessage["content"]) {
    if (typeof content === "string") return content;
    return content.map((part) => (part.type === "text" ? { type: "input_text", text: part.text } : { type: "input_image", image_url: part.image_url.url }));
}

export async function requestStructuredText(config: AiConfig, messages: ChatCompletionMessage[], responseFormat: StructuredTextSchema) {
    const textApiMode = publicChannelForActiveModel(config)?.textApiMode;
    if (isGeminiConfig(config)) return requestGeminiStructuredText(config, messages, responseFormat);
    if (textApiMode === "responses") return requestResponsesStructuredText(config, messages, responseFormat);
    return requestChatStructuredText(config, messages, responseFormat);
}

async function requestChatStructuredText(config: AiConfig, messages: ChatCompletionMessage[], responseFormat: StructuredTextSchema) {
    let responseText = "";
    await withTimeout(IMAGE_REQUEST_TIMEOUT_SECONDS, async (signal) => {
        const response = await fetchGenerationResponse(config, aiApiUrl(config, "/chat/completions"), {
            method: "POST",
            headers: aiHeaders(config, "application/json"),
            body: JSON.stringify({
                model: config.model,
                messages: withSystemMessage(config, messages),
                stream: true,
                response_format: { type: "json_schema", json_schema: { name: responseFormat.name, strict: true, schema: responseFormat.schema } },
            }),
            signal,
        });
        if (!response.ok) {
            const detail = await fetchErrorDetail(response, "请求失败");
            throw new ImageRequestError(detail.message, detail.detail);
        }
        await readJsonServerSentEvents(response, (event) => {
            const delta = (event.choices as Array<{ delta?: { content?: string } }> | undefined)?.[0]?.delta?.content || "";
            if (delta) responseText += delta;
        });
    });
    if (!responseText) throw new ImageRequestError("文本模型没有返回结构化内容");
    refreshRemoteUser(config);
    return responseText;
}

async function requestResponsesStructuredText(config: AiConfig, messages: ChatCompletionMessage[], responseFormat: StructuredTextSchema) {
    const configuredSystemPrompt = (config.systemPrompts.text || config.systemPrompt).trim();
    const explicitSystemPrompt = messages
        .filter((message) => message.role === "system")
        .map((message) => textContent(message.content))
        .filter(Boolean)
        .join("\n\n");
    const instructions = [configuredSystemPrompt, explicitSystemPrompt].filter(Boolean).join("\n\n");
    let responseText = "";
    await withTimeout(IMAGE_REQUEST_TIMEOUT_SECONDS, async (signal) => {
        const response = await fetchGenerationResponse(config, aiApiUrl(config, "/responses"), {
            method: "POST",
            headers: aiHeaders(config, "application/json"),
            body: JSON.stringify({
                model: config.model,
                ...(instructions ? { instructions } : {}),
                input: messages.filter((message) => message.role !== "system").map((message) => ({ role: message.role, content: responsesTextContent(message.content) })),
                stream: true,
                store: false,
                text: { format: { type: "json_schema", name: responseFormat.name, strict: true, schema: responseFormat.schema } },
            }),
            signal,
        });
        if (!response.ok) {
            const detail = await fetchErrorDetail(response, "请求失败");
            throw new ImageRequestError(detail.message, detail.detail);
        }
        await readJsonServerSentEvents(response, (event) => {
            if (event.type === "error" || event.type === "response.failed" || event.type === "response.incomplete") {
                throw new ImageRequestError(readTextResponseError(event, response.status || 502), event);
            }
            if (event.type === "response.output_text.delta" && typeof event.delta === "string") responseText += event.delta;
        });
    });
    if (!responseText) throw new ImageRequestError("文本模型没有返回结构化内容");
    refreshRemoteUser(config);
    return responseText;
}

async function requestGeminiStructuredText(config: AiConfig, messages: ChatCompletionMessage[], responseFormat: StructuredTextSchema) {
    return requestGeminiText(config, messages, () => {}, responseFormat);
}

function readTextResponseError(payload: Record<string, unknown>, status: number) {
    const error = payload.error && typeof payload.error === "object" && !Array.isArray(payload.error) ? payload.error : null;
    const message = error && "message" in error && typeof error.message === "string" ? error.message : "";
    return message || (typeof payload.msg === "string" ? payload.msg : `文本模型请求失败（${status}）`);
}

export async function fetchImageModels(config: AiConfig) {
    if (config.channelMode === "remote") return config.models;
    const channel = publicChannelForActiveModel(config);
    if (channel?.protocol === "gemini") return fetchGeminiModels(channel.baseUrl, channel.apiKey);
    if (isMiniMaxChannel(channel)) return [...miniMaxModels];
    if (isMimoChannel(channel || { baseUrl: config.baseUrl })) return [...mimoModels];
    try {
        const response = await axios.get<{ data?: Array<{ id?: string }>; error?: { message?: string } }>(buildApiUrl(config.baseUrl, "/models"), {
            headers: {
                Authorization: `Bearer ${config.apiKey}`,
            },
            timeout: REQUEST_TIMEOUT_MS.read,
        });
        return (response.data.data || [])
            .map((model) => model.id)
            .filter((id): id is string => Boolean(id))
            .sort((a, b) => a.localeCompare(b));
    } catch (error) {
        throw new Error(readAxiosError(error, "读取模型失败"));
    }
}

async function requestGeminiImageSingle(config: AiConfig, prompt: string, references: ReferenceImage[], params: ImageRequestParams): Promise<GeneratedImage[]> {
    const body = await createGeminiImageBody(config, prompt, references, params);
    const proxy = usesAccountProxy(config);
    const channel = publicChannelForActiveModel(config);
    const nativeBody = proxy ? body : withoutModel(body);
    return requestAndParseImages(config, references.length ? "/images/edits" : "/images/generations", body, params.timeoutSeconds, () =>
        requestWithTransientRetry(() =>
            withTimeout(params.timeoutSeconds, (signal) =>
                fetchGenerationResponse(config, proxy ? `/api/v1${references.length ? "/images/edits" : "/images/generations"}` : geminiActionUrl(channel?.baseUrl || config.baseUrl, config.model, "generateContent"), {
                    method: "POST",
                    headers: proxy ? aiHeaders(config, "application/json") : geminiDirectHeaders(config),
                    body: JSON.stringify(nativeBody),
                    signal,
                }),
            ),
        ), async (response) => {
        const payload = (await response.json()) as Record<string, unknown>;
        const images = parseGeminiImages(payload);
        return { images, responseBody: stringifyLogPayload(payload) };
    }, params.onSubmitting);
}

async function createGeminiImageBody(config: AiConfig, prompt: string, references: ReferenceImage[], params: ImageRequestParams, signal?: AbortSignal) {
    const image = geminiImageSettings(config.model, config.quality, config.size, params.size);
    const parts: Array<Record<string, unknown>> = [{ text: prompt }];
    const dataUrls = await Promise.all(references.map((reference) => imageToDataUrl(reference, signal)));
    parts.push(...dataUrls.map(dataUrlToGeminiInlineData));
    const systemPrompt = (config.systemPrompts.image || config.systemPrompt).trim();
    return {
        model: config.model,
        ...(systemPrompt ? { systemInstruction: { parts: [{ text: systemPrompt }] } } : {}),
        contents: [{ role: "user", parts }],
        generationConfig: { responseModalities: ["TEXT", "IMAGE"], responseFormat: { image } },
    };
}

function geminiImageSettings(model: string, quality: string, size: string, resolvedSize?: string) {
    const aspectRatio = normalizeGeminiImageRatio(size);
    const normalizedQuality = quality.trim().toLowerCase();
    const preset = `${size} ${resolvedSize || ""}`.toLowerCase();
    const imageSize =
        normalizedQuality === "low"
            ? "1K"
            : normalizedQuality === "medium"
              ? "2K"
              : normalizedQuality === "high"
                ? "4K"
                : preset.includes("6272x2688") || preset.includes("3840x2160") || preset.includes("2160x3840")
                  ? "4K"
                  : preset.includes("2048x") || preset.includes("3136x1344")
                    ? "2K"
                    : "";
    return {
        ...(aspectRatio ? { aspectRatio } : {}),
        ...(!model.toLowerCase().includes("2.5") && imageSize ? { imageSize } : {}),
    };
}

function normalizeGeminiImageRatio(value: string) {
    const normalized = value.trim().toLowerCase();
    const exact: Record<string, string> = {
        "1:1": "1:1",
        "2048x2048": "1:1",
        "3:2": "3:2",
        "2:3": "2:3",
        "4:3": "4:3",
        "3:4": "3:4",
        "16:9": "16:9",
        "2048x1152": "16:9",
        "3840x2160": "16:9",
        "9:16": "9:16",
        "1152x2048": "9:16",
        "2160x3840": "9:16",
        "21:9": "21:9",
        "3136x1344": "21:9",
        "6272x2688": "21:9",
    };
    if (exact[normalized]) return exact[normalized];
    if (normalized === "auto") return "";
    const dimensions = normalized.match(/^(\d+)x(\d+)$/);
    if (!dimensions) return "1:1";
    const ratio = Number(dimensions[1]) / Number(dimensions[2]);
    const ratios: Array<[string, number]> = [
        ["1:1", 1],
        ["3:2", 1.5],
        ["2:3", 2 / 3],
        ["4:3", 4 / 3],
        ["3:4", 3 / 4],
        ["16:9", 16 / 9],
        ["9:16", 9 / 16],
        ["21:9", 21 / 9],
    ];
    return ratios.reduce((best, current) => (Math.abs(current[1] - ratio) < Math.abs(best[1] - ratio) ? current : best))[0];
}

function parseGeminiImages(payload: Record<string, unknown>) {
    const candidates = Array.isArray(payload.candidates) ? (payload.candidates as Array<Record<string, unknown>>) : [];
    const images = candidates.flatMap((candidate) => {
        const content = candidate.content && typeof candidate.content === "object" ? (candidate.content as Record<string, unknown>) : {};
        const parts = Array.isArray(content.parts) ? (content.parts as Array<Record<string, unknown>>) : [];
        return parts.flatMap((part) => {
            const inlineData = part.inlineData && typeof part.inlineData === "object" ? (part.inlineData as Record<string, unknown>) : {};
            const data = typeof inlineData.data === "string" ? inlineData.data : "";
            if (!data) return [];
            const mimeType = typeof inlineData.mimeType === "string" ? inlineData.mimeType : IMAGE_MIME;
            return [{ id: nanoid(), dataUrl: `data:${mimeType};base64,${data}` }];
        });
    });
    if (!images.length) throw new ImageRequestError(geminiErrorMessage(payload, "Gemini 接口没有返回图片"), payload);
    return images;
}

async function requestGeminiText(config: AiConfig, messages: ChatCompletionMessage[], onDelta: (text: string) => void, responseFormat?: StructuredTextSchema) {
    const body = await createGeminiTextBody(config, withSystemMessage(config, messages), responseFormat);
    const proxy = usesAccountProxy(config);
    const channel = publicChannelForActiveModel(config);
    const response = await fetchGenerationResponse(config, proxy ? "/api/v1/chat/completions" : geminiActionUrl(channel?.baseUrl || config.baseUrl, config.model, "streamGenerateContent"), {
        method: "POST",
        headers: { ...(proxy ? aiHeaders(config, "application/json") : geminiDirectHeaders(config)), Accept: "text/event-stream" },
        body: JSON.stringify(proxy ? body : withoutModel(body)),
    });
    if (!response.ok) {
        const error = await fetchErrorDetail(response, "请求失败");
        throw new ImageRequestError(error.message, error.detail);
    }
    let answer = "";
    await readJsonServerSentEvents(response, (event) => {
        const candidates = Array.isArray(event.candidates) ? (event.candidates as Array<Record<string, unknown>>) : [];
        const delta = candidates
            .flatMap((candidate) => {
                const content = candidate.content && typeof candidate.content === "object" ? (candidate.content as Record<string, unknown>) : {};
                return Array.isArray(content.parts) ? (content.parts as Array<Record<string, unknown>>) : [];
            })
            .map((part) => (typeof part.text === "string" ? part.text : ""))
            .join("");
        if (delta) {
            answer += delta;
            onDelta(answer);
        }
    });
    refreshRemoteUser(config);
    return answer || "没有返回内容";
}

async function createGeminiTextBody(config: AiConfig, messages: ChatCompletionMessage[], responseFormat?: StructuredTextSchema) {
    const systemParts: Array<{ text: string }> = [];
    const contents: Array<{ role: string; parts: Array<Record<string, unknown>> }> = [];
    for (const message of messages) {
        if (message.role === "system") {
            const text =
                typeof message.content === "string"
                    ? message.content
                    : message.content
                          .filter((part) => part.type === "text")
                          .map((part) => (part.type === "text" ? part.text : ""))
                          .join("\n");
            if (text.trim()) systemParts.push({ text });
            continue;
        }
        const parts: Array<Record<string, unknown>> = [];
        for (const part of typeof message.content === "string" ? [{ type: "text" as const, text: message.content }] : message.content) {
            if (part.type === "text") parts.push({ text: part.text });
            else parts.push(dataUrlToGeminiInlineData(await imageToDataUrl({ dataUrl: part.image_url.url, url: part.image_url.url })));
        }
        contents.push({ role: message.role === "assistant" ? "model" : "user", parts });
    }
    const generationConfig = responseFormat ? { responseMimeType: "application/json", responseJsonSchema: responseFormat.schema } : undefined;
    return { model: config.model, stream: true, ...(systemParts.length ? { systemInstruction: { parts: systemParts } } : {}), ...(generationConfig ? { generationConfig } : {}), contents };
}

async function fetchGeminiModels(baseUrl: string, apiKey: string) {
    const result: string[] = [];
    let pageToken = "";
    do {
        const url = new URL(`${normalizeGeminiBaseUrl(baseUrl)}/v1beta/models`);
        if (pageToken) url.searchParams.set("pageToken", pageToken);
        const response = await authenticatedFetch(url, { headers: { "x-goog-api-key": apiKey }, signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS.read) });
        if (!response.ok) throw new Error(geminiErrorMessage(await response.json().catch(() => ({})), `读取模型失败（${response.status}）`));
        const payload = (await response.json()) as { models?: Array<{ name?: string; supportedGenerationMethods?: string[] }>; nextPageToken?: string };
        for (const item of payload.models || []) {
            const name = item.name?.replace(/^models\//, "") || "";
            const methods = item.supportedGenerationMethods || [];
            if (name && !/embed|embedding/i.test(name) && (methods.includes("generateContent") || methods.includes("predictLongRunning") || /^(veo-|imagen-)/i.test(name))) result.push(name);
        }
        pageToken = payload.nextPageToken || "";
    } while (pageToken);
    if (!result.length) throw new Error("Gemini 模型列表为空");
    return Array.from(new Set(result)).sort((a, b) => a.localeCompare(b));
}

function withoutModel<T extends { model: string; stream?: boolean }>(body: T) {
    const { model: _model, stream: _stream, ...nativeBody } = body;
    return nativeBody;
}
function isAgnesImageModel(model: string) {
    const m = model.toLowerCase().replace(/[\s_]+/g, "-");
    return m.startsWith("agnes-image") || m.startsWith("agens-image");
}

function isAgnesImage21Model(model: string) {
    return model.toLowerCase().replace(/[\s_]+/g, "-") === "agnes-image-2.1-flash";
}

function normalizeAgnesImage21Ratio(value: string) {
    const ratio = value.trim().toLowerCase();
    if (["1:1", "3:4", "4:3", "16:9", "9:16", "2:3", "3:2", "21:9"].includes(ratio)) {
        return ratio;
    }
    if (ratio === "2048x2048") return "1:1";
    if (ratio === "2048x1152" || ratio === "3840x2160") return "16:9";
    if (ratio === "1152x2048" || ratio === "2160x3840") return "9:16";
    if (ratio === "3136x1344" || ratio === "6272x2688") return "21:9";
    return "1:1";
}

function applyAgnesImageSize(body: Record<string, unknown>, config: AiConfig, params: ImageRequestParams) {
    if (!isAgnesImage21Model(config.model)) {
        if (params.size) body.size = params.size;
        return;
    }
    body.size =
        (
            {
                auto: "1K",
                low: "2K",
                medium: "3K",
                high: "4K",
            } as Record<string, string>
        )[params.quality] || "1K";
    body.ratio = normalizeAgnesImage21Ratio(config.size);
}


async function requestAgnesImageEdit(config: AiConfig & { seedIndex?: number; seedCount?: number }, prompt: string, references: ReferenceImage[], params: ImageRequestParams): Promise<GeneratedImage[]> {
    const mime = IMAGE_MIME;

    // 获取所有参考图的公共 HTTP 链接或降级为 base64 数组，完美对齐 extra_body.image
    const imageUrls = await Promise.all(
        references.map(async (ref) => {
            return resolveImageReferenceInput(ref, "url");
        }),
    );

    const body: Record<string, unknown> = {
        model: config.model,
        prompt: withSystemPrompt(config, prompt),
        extra_body: {
            image: imageUrls, // 👈 核心对齐：官方文档参考图参数 extra_body.image 数组
        },
    };
    applyAgnesImageSize(body, config, params);

    return requestAndParseImages(
        config,
        "/images/generations", // 核心对齐：官方图生图同样使用 /images/generations 接口
        body,
        params.timeoutSeconds,
        () =>
            requestWithTransientRetry(() =>
                withTimeout(params.timeoutSeconds, (signal) =>
                    fetchGenerationResponse(config, aiApiUrl(config, "/images/generations"), {
                        method: "POST",
                        headers: aiHeaders(config, "application/json"),
                        body: JSON.stringify(body),
                        signal,
                    }),
                ),
            ),
        async (response) => {
            const payload = (await response.json()) as ImageApiResponse;
            const images = parseImagePayload(payload, mime);
            return { images, responseBody: stringifyLogPayload(payload) };
        },
        params.onSubmitting,
    );
}

export async function listCanvasImageTasks(config: AiConfig, sources: Array<"image-workbench" | "workflow" | "canvas"> = []) {
    if (!usesAccountProxy(config)) return [];
    const query = sources.length ? `?${sources.map((source) => `source=${encodeURIComponent(source)}`).join("&")}` : "";
    const response = await authenticatedFetch(`/api/v1/canvas/image-tasks${query}`, {
        headers: aiHeaders(config),
        signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS.read),
    });
    if (!response.ok) {
        const error = await fetchErrorDetail(response, "读取图片任务失败");
        throw new ImageRequestError(error.message, error.detail);
    }
    const payload = (await response.json()) as { code?: number; msg?: string; data?: CanvasImageTask[] };
    if (payload.code !== 0 || !Array.isArray(payload.data)) throw new ImageRequestError(payload.msg || "读取图片任务失败", payload);
    return payload.data;
}

export async function batchCanvasImageTaskStatus(config: AiConfig, ids: string[]) {
    const taskIds = Array.from(new Set(ids.map((id) => id.trim()).filter(Boolean)));
    if (!usesAccountProxy(config) || !taskIds.length) return [];
    const session = useUserStore.getState();
    const response = await authenticatedFetch("/api/v1/canvas/image-tasks/status", {
        method: "POST",
        headers: aiHeaders(config, "application/json"),
        body: JSON.stringify({ ids: taskIds }),
        signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS.read),
    });
    if (!response.ok) {
        const error = await fetchErrorDetail(response, "读取图片任务失败");
        throw new ImageRequestError(error.message, error.detail);
    }
    const payload = (await response.json()) as { code?: number; msg?: string; data?: CanvasImageTask[] };
    assertGenerationSession(session);
    if (payload.code !== 0 || !Array.isArray(payload.data)) throw new ImageRequestError(payload.msg || "读取图片任务失败", payload);
    for (const task of payload.data) void refreshUserCredits({ id: `image:${task.id}`, status: task.status });
    return payload.data;
}

export async function deleteCanvasImageTask(config: AiConfig, task?: CanvasImageTask | null) {
    if (!usesAccountProxy(config) || !task?.id) return;
    const response = await authenticatedFetch(`/api/v1/canvas/image-tasks/${encodeURIComponent(task.id)}`, {
        method: "DELETE",
        headers: aiHeaders(config),
    });
    if (!response.ok) {
        const error = await fetchErrorDetail(response, "删除图片任务失败");
        throw new ImageRequestError(error.message, error.detail);
    }
    const payload = (await response.json()) as { code?: number; msg?: string };
    if (payload.code !== 0) throw new ImageRequestError(payload.msg || "删除图片任务失败", payload);
}

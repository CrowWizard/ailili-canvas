import { jsonrepair } from "jsonrepair";

export const GROK_VIDEO_PROMPT_LIMIT = 4096;
export const GROK_VIDEO_SPLIT_MIN = 2;
export const GROK_VIDEO_SPLIT_MAX = 20;
export const GROK_VIDEO_MAX_SECONDS = 15;
export const GROK_VIDEO_PROMPT_TOO_LONG = "提示词过长，请删除重复剧情";
export const GROK_VIDEO_PROMPT_SPLIT_FAILED = "提示词过长，默认文本模型无法完成拆分";
export const GROK_VIDEO_SHOT_DEFAULT_SECONDS = 3;

export function normalizeGrokVideoSplitCount(value: unknown) {
    const count = Number(value);
    return Number.isFinite(count) ? Math.max(GROK_VIDEO_SPLIT_MIN, Math.min(GROK_VIDEO_SPLIT_MAX, Math.floor(count))) : GROK_VIDEO_SPLIT_MIN;
}

const shotRangeRe = /(\d+(?:\.\d+)?)\s*[-–—~～至到]\s*(\d+(?:\.\d+)?)\s*(?:秒钟?|s\b)/i;
const shotClockRangeRe = /(\d{1,2}):(\d{2})(?:\.\d+)?\s*[-–—~～至到]\s*(\d{1,2}):(\d{2})(?:\.\d+)?/;
const shotDurationRe = /(?:时长|持续|约)?\s*(\d+(?:\.\d+)?)\s*(?:秒钟?|s\b)/i;

export function isGrokVideoModel(model: string) {
    const normalized = model.trim().toLowerCase();
    return normalized === "grok-imagine-video" || normalized === "grok-imagine-video-1.5";
}

function utf8ByteLength(value: string) {
    return new TextEncoder().encode(value).length;
}

export function grokVideoSubmittedPrompt(systemPrompt: string, prompt: string) {
    const system = systemPrompt.trim();
    return system ? `${system}\n\n${prompt}` : prompt;
}

export type GrokVideoShot = {
    title: string;
    prompt: string;
    seconds: string;
};
export function buildGrokVideoShotJsonSchema(minimumShotCount: number, exactCount = false) {
    const count = Math.max(2, Math.floor(minimumShotCount));
    return {
        type: "object",
        additionalProperties: false,
        required: ["shots"],
        properties: {
            shots: {
                type: "array",
                minItems: count,
                ...(exactCount ? { maxItems: count } : {}),
                items: {
                    type: "object",
                    additionalProperties: false,
                    required: ["title", "prompt", "seconds"],
                    properties: {
                        title: { type: "string" },
                        prompt: { type: "string" },
                        seconds: { type: "integer", minimum: 1, maximum: GROK_VIDEO_MAX_SECONDS },
                    },
                },
            },
        },
    } satisfies Record<string, unknown>;
}

export const GROK_VIDEO_SHOT_JSON_SCHEMA = buildGrokVideoShotJsonSchema(2);

export function grokVideoMinimumShotCount(systemPrompt: string, prompt: string) {
    const systemBytes = utf8ByteLength(systemPrompt.trim());
    const separatorBytes = systemBytes ? utf8ByteLength("\n\n") : 0;
    const availableBytes = Math.min(3600, GROK_VIDEO_PROMPT_LIMIT - systemBytes - separatorBytes);
    if (availableBytes <= 0) return 21;
    return Math.max(2, Math.ceil(utf8ByteLength(prompt) / availableBytes));
}

export function buildGrokVideoShotSplitPrompt(prompt: string, minimumShotCount: number, exactCount = false) {
    const count = Math.max(2, Math.floor(minimumShotCount));
    const countInstruction = exactCount ? `必须严格拆成恰好 ${count} 个镜头。` : `至少拆成 ${count} 个镜头，具体数量由你根据叙事边界自然决定。`;
    return [
        "你是视频提示词拆分器。请把下面给 Grok 视频模型的长提示词按叙事、场景或镜头边界拆成多个连续的、可以独立提交的镜头提示词。",
        "保持原文的角色、动作、场景、风格、镜头语言和顺序，不要添加原文没有的剧情；把必要的共享设定重复到每个镜头中，不能使用‘上一镜’或‘下一个镜头’这类无法独立理解的指代。",
        `每个 prompt 尽量控制在 3600 个 UTF-8 字节以内，并完整表达该镜头；每个 seconds 必须是 1 到 ${GROK_VIDEO_MAX_SECONDS} 的整数。`,
        '只输出符合 JSON Schema 的 JSON 对象，不要输出 Markdown、解释或额外文字。格式：{"shots":[{"title":"镜头1","prompt":"独立镜头提示词","seconds":3}]}。',
        "原始长提示词：",
        "<source>",
        prompt,
        "</source>",
    ].join("\n");
}

export function parseGrokVideoShotResponse(response: string, systemPrompt = "") {
    const payload = parseGrokVideoShotJson(response);
    return payload === null ? null : parseGrokVideoShots(payload, systemPrompt);
}

export function parseGrokVideoShots(value: unknown, systemPrompt = ""): GrokVideoShot[] | null {
    const items = Array.isArray(value) ? value : value && typeof value === "object" && !Array.isArray(value) && "shots" in value && Array.isArray(value.shots) ? value.shots : null;
    if (!items || items.length < 2) return null;

    const shots: GrokVideoShot[] = [];
    for (let index = 0; index < items.length; index += 1) {
        const item = items[index];
        if (!item || typeof item !== "object" || Array.isArray(item)) return null;
        const prompt = "prompt" in item && typeof item.prompt === "string" ? item.prompt.trim() : "";
        if (!prompt) return null;
        const title = "title" in item && typeof item.title === "string" && item.title.trim() ? item.title.trim().slice(0, 32) : `镜头${index + 1}`;
        const rawSeconds = "seconds" in item ? item.seconds : "duration" in item ? item.duration : undefined;
        const seconds = typeof rawSeconds === "number" || typeof rawSeconds === "string" ? normalizeGrokShotSeconds(String(rawSeconds), prompt) : parseGrokShotSeconds(prompt);
        shots.push({ title, prompt, seconds });
    }

    return shots.every((shot) => !grokVideoPromptOverLimit(systemPrompt, shot.prompt)) ? shots : null;
}

export function grokVideoPromptOverLimit(systemPrompt: string, prompt: string) {
    return utf8ByteLength(grokVideoSubmittedPrompt(systemPrompt, prompt)) > GROK_VIDEO_PROMPT_LIMIT;
}

function parseGrokVideoShotJson(response: string) {
    const candidates = [response.trim()];
    const fenced = response.match(/```(?:json)?\s*([\s\S]*?)```/i)?.[1]?.trim();
    if (fenced) candidates.unshift(fenced);
    const arrayStart = response.indexOf("[");
    const arrayEnd = response.lastIndexOf("]");
    if (arrayStart >= 0 && arrayEnd > arrayStart) candidates.push(response.slice(arrayStart, arrayEnd + 1));
    const objectStart = response.indexOf("{");
    const objectEnd = response.lastIndexOf("}");
    if (objectStart >= 0 && objectEnd > objectStart) candidates.push(response.slice(objectStart, objectEnd + 1));

    for (const candidate of candidates) {
        try {
            return JSON.parse(candidate) as unknown;
        } catch {
            try {
                return JSON.parse(jsonrepair(candidate)) as unknown;
            } catch {
                // Try the next candidate; models sometimes wrap JSON in prose.
            }
        }
    }
    return null;
}

function parseGrokShotSeconds(block: string) {
    const clock = block.match(shotClockRangeRe);
    if (clock) {
        const start = Number(clock[1]) * 60 + Number(clock[2]);
        const end = Number(clock[3]) * 60 + Number(clock[4]);
        const seconds = Math.round(end - start);
        if (seconds > 0) return clampGrokShotSeconds(seconds);
    }
    const range = block.match(shotRangeRe);
    if (range) {
        const seconds = Math.round(Number(range[2]) - Number(range[1]));
        if (seconds > 0) return clampGrokShotSeconds(seconds);
    }
    const duration = block.match(shotDurationRe);
    if (duration) {
        const seconds = Math.round(Number(duration[1]));
        if (seconds > 0) return clampGrokShotSeconds(seconds);
    }
    return String(GROK_VIDEO_SHOT_DEFAULT_SECONDS);
}

function normalizeGrokShotSeconds(value: string, fallbackPrompt: string) {
    const seconds = Number(value);
    if (Number.isFinite(seconds) && seconds > 0) return clampGrokShotSeconds(Math.round(seconds));
    return parseGrokShotSeconds(fallbackPrompt);
}

function clampGrokShotSeconds(seconds: number) {
    return String(Math.max(1, Math.min(GROK_VIDEO_MAX_SECONDS, seconds)));
}

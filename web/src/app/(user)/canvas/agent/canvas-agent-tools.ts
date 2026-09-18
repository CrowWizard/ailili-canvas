import { jsonrepair } from "jsonrepair";
import { nanoid } from "nanoid";

import type { CanvasAgentPhase } from "../types";

export const CANVAS_AGENT_ACTION_NAMES = [
    "get_canvas_summary",
    "get_selected_nodes",
    "get_node",
    "get_upstream_nodes",
    "get_downstream_nodes",
    "get_connected_nodes",
    "read_skill",
    "read_skill_file",
    "get_generation_config",
    "get_generation_task",
    "set_agent_state",
    "create_primary_script_node",
    "create_text_node",
    "update_text_node",
    "update_node",
    "delete_node",
    "create_connection",
    "delete_connection",
    "create_group",
    "arrange_nodes",
    "generate_image",
    "edit_image",
    "generate_video",
    "generate_audio",
    "get_media_task_status",
] as const;

export type CanvasAgentActionName = (typeof CANVAS_AGENT_ACTION_NAMES)[number];

export type CanvasAgentAction = {
    id: string;
    name: CanvasAgentActionName;
    arguments: Record<string, unknown>;
};

export type CanvasAgentToolResult = {
    ok: boolean;
    code?: string;
    message?: string;
    [key: string]: unknown;
};

export type CanvasAgentToolDefinition = {
    type: "function";
    function: {
        name: CanvasAgentActionName;
        description: string;
        parameters: {
            type: "object";
            properties: Record<string, unknown>;
            required?: string[];
            additionalProperties: false;
        };
    };
};

export const MAX_CANVAS_AGENT_ACTIONS = 12;

export class CanvasAgentProtocolError extends Error {
    code: string;

    constructor(code: string, message: string) {
        super(message);
        this.name = "CanvasAgentProtocolError";
        this.code = code;
    }
}

export type ParsedCanvasAgentJson = {
    parsed: boolean;
    actions: CanvasAgentAction[];
    reply: string;
    error?: { code: string; message: string };
};

const STRING = { type: "string" };
const STRING_ARRAY = { type: "array", items: { type: "string" }, maxItems: 50 };
const PHASES: CanvasAgentPhase[] = ["intake", "concept", "script", "breakdown", "references", "storyboard", "video", "audio", "review", "complete"];
const ACTION_NAME_SET = new Set<string>(CANVAS_AGENT_ACTION_NAMES);

function defineTool(name: CanvasAgentActionName, description: string, properties: Record<string, unknown> = {}, required?: string[]): CanvasAgentToolDefinition {
    return {
        type: "function",
        function: {
            name,
            description,
            parameters: {
                type: "object",
                properties,
                required,
                additionalProperties: false,
            },
        },
    };
}

export const CANVAS_AGENT_TOOLS: CanvasAgentToolDefinition[] = [
    defineTool("get_canvas_summary", "读取当前画布摘要、节点、连线、模型配置和任务状态。"),
    defineTool("get_selected_nodes", "读取用户当前选中的真实画布节点。"),
    defineTool("get_node", "按真实节点 ID 读取节点。", { nodeId: STRING }, ["nodeId"]),
    defineTool("get_upstream_nodes", "读取指定节点的所有直接上游节点。", { nodeId: STRING }, ["nodeId"]),
    defineTool("get_downstream_nodes", "读取指定节点的所有直接下游节点。", { nodeId: STRING }, ["nodeId"]),
    defineTool("get_connected_nodes", "读取指定节点直接连接的上下游节点。", { nodeId: STRING }, ["nodeId"]),
    defineTool("read_skill", "读取当前已选择 Skill 的完整定义。只能读取当前已选择的 Skill。", { skillId: STRING }, ["skillId"]),
    defineTool("read_skill_file", "读取当前已启用 Skill 的附属文本文件。只能读取当前已选择 Skill 的文件。", { skillId: STRING, path: STRING }, ["skillId", "path"]),
    defineTool("get_generation_config", "读取全局模型和渠道，以及当前画布 Agent 独立保存的图片质量、图片尺寸、视频清晰度、视频尺寸、时长和声音配置。"),
    defineTool("get_generation_task", "读取指定媒体节点的真实生成任务状态。", { nodeId: STRING }, ["nodeId"]),
    defineTool(
        "set_agent_state",
        "保存当前创作阶段、已确认方案和正式参考，供刷新后继续。",
        {
            phase: { type: "string", enum: PHASES },
            brief: STRING,
            targetDurationSeconds: { type: "number", minimum: 1 },
            approvedPlan: STRING,
            approvedNodeIds: STRING_ARRAY,
            referenceNodeIds: STRING_ARRAY,
        },
        ["phase"],
    ),
    defineTool(
        "create_primary_script_node",
        "仅用于新创作流程首次创建正式主剧本或总制作稿，固定使用主剧本节点尺寸。",
        { title: STRING, content: STRING, sourceNodeIds: STRING_ARRAY, projectTitle: STRING },
        ["title", "content", "projectTitle"],
    ),
    defineTool(
        "create_text_node",
        "创建镜头、角色、产品、场景、声音说明和其他普通文本节点；不得用于首次正式主剧本。",
        { title: STRING, content: STRING, sourceNodeIds: STRING_ARRAY },
        ["title", "content"],
    ),
    defineTool("update_text_node", "更新现有文本节点的标题或正文。", { nodeId: STRING, title: STRING, content: STRING }, ["nodeId"]),
    defineTool("update_node", "只更新现有节点标题；不允许任意字段覆盖。", { nodeId: STRING, title: STRING }, ["nodeId", "title"]),
    defineTool("delete_node", "使用画布现有删除链路删除节点及关联连线。", { nodeId: STRING }, ["nodeId"]),
    defineTool("create_connection", "在两个真实节点之间创建来源连线。", { fromNodeId: STRING, toNodeId: STRING }, ["fromNodeId", "toNodeId"]),
    defineTool("delete_connection", "删除指定真实连线。", { connectionId: STRING }, ["connectionId"]),
    defineTool("create_group", "把两个或更多节点放进本项目 group 节点。", { title: STRING, nodeIds: STRING_ARRAY }, ["nodeIds"]),
    defineTool("arrange_nodes", "整理指定节点；不传 nodeIds 时整理当前画布顶层节点。", { nodeIds: STRING_ARRAY }),
    defineTool(
        "generate_image",
        "调用现有图片任务链路。sourceNodeIds 只放真实直接来源，独立生成必须传空数组；其中图片按数组顺序编号为图片1、图片2。",
        {
            prompt: STRING,
            title: STRING,
            sourceNodeIds: STRING_ARRAY,
            size: STRING,
            count: { type: "number", minimum: 1, maximum: 15 },
        },
        ["prompt", "sourceNodeIds"],
    ),
    defineTool(
        "edit_image",
        "调用现有图片编辑链路，必须提供至少一个真实图片来源节点；图片按 sourceNodeIds 顺序编号。",
        { prompt: STRING, title: STRING, sourceNodeIds: STRING_ARRAY, size: STRING, count: { type: "number", minimum: 1, maximum: 15 } },
        ["prompt", "sourceNodeIds"],
    ),
    defineTool(
        "generate_video",
        "调用现有视频任务链路。sourceNodeIds 只放真实直接来源，独立生成必须传空数组；其中图片、视频、音频分别按各自顺序编号。",
        {
            prompt: STRING,
            title: STRING,
            sourceNodeIds: STRING_ARRAY,
            size: STRING,
            seconds: { type: "number", minimum: -1, maximum: 30 },
            generateAudio: { type: "boolean" },
        },
        ["prompt", "sourceNodeIds"],
    ),
    defineTool(
        "generate_audio",
        "调用现有音频任务链路。prompt 是实际朗读文本，instructions 是音色/演绎说明；sourceNodeIds 只放真实直接来源，独立生成必须传空数组。",
        { prompt: STRING, title: STRING, sourceNodeIds: STRING_ARRAY, voice: STRING, instructions: STRING },
        ["prompt", "sourceNodeIds"],
    ),
    defineTool("get_media_task_status", "读取图片、视频或音频节点的生成状态。", { nodeId: STRING }, ["nodeId"]),
];

export function normalizeCanvasAgentAction(name: unknown, args: unknown, id = nanoid()): CanvasAgentAction {
    if (typeof name !== "string" || !ACTION_NAME_SET.has(name)) throw new CanvasAgentProtocolError("unknown_tool", "模型返回了不允许的工具");
    if (args !== undefined && !isRecord(args)) throw new CanvasAgentProtocolError("invalid_args", "工具参数必须是对象");
    const input = isRecord(args) ? args : {};
    const actionName = name as CanvasAgentActionName;
    rejectUnknownFields(actionName, input);
    let normalized: Record<string, unknown> = {};

    switch (actionName) {
        case "get_canvas_summary":
        case "get_selected_nodes":
        case "get_generation_config":
            break;
        case "get_node":
        case "get_upstream_nodes":
        case "get_downstream_nodes":
        case "get_connected_nodes":
        case "get_generation_task":
        case "get_media_task_status":
        case "delete_node":
            normalized = { nodeId: requiredString(input.nodeId, "nodeId") };
            break;
        case "read_skill":
            normalized = { skillId: requiredString(input.skillId, "skillId") };
            break;
        case "read_skill_file":
            normalized = { skillId: requiredString(input.skillId, "skillId"), path: requiredString(input.path, "path") };
            break;
        case "delete_connection":
            normalized = { connectionId: requiredString(input.connectionId, "connectionId") };
            break;
        case "create_connection":
            normalized = {
                fromNodeId: requiredString(input.fromNodeId, "fromNodeId"),
                toNodeId: requiredString(input.toNodeId, "toNodeId"),
            };
            break;
        case "create_primary_script_node":
            normalized = {
                title: requiredString(input.title, "title"),
                content: requiredString(input.content, "content"),
                sourceNodeIds: optionalStringArray(input.sourceNodeIds, "sourceNodeIds") || [],
                projectTitle: requiredString(input.projectTitle, "projectTitle"),
            };
            break;
        case "create_text_node":
            normalized = {
                title: requiredString(input.title, "title"),
                content: requiredString(input.content, "content"),
                sourceNodeIds: optionalStringArray(input.sourceNodeIds, "sourceNodeIds") || [],
            };
            break;
        case "update_text_node":
            normalized = {
                nodeId: requiredString(input.nodeId, "nodeId"),
                ...(input.title !== undefined ? { title: requiredString(input.title, "title") } : {}),
                ...(input.content !== undefined ? { content: requiredString(input.content, "content") } : {}),
            };
            if (!normalized.title && !normalized.content) throw new CanvasAgentProtocolError("invalid_args", "update_text_node 缺少 title 或 content");
            break;
        case "update_node":
            normalized = { nodeId: requiredString(input.nodeId, "nodeId"), title: requiredString(input.title, "title") };
            break;
        case "set_agent_state": {
            const phase = requiredString(input.phase, "phase") as CanvasAgentPhase;
            if (!PHASES.includes(phase)) throw new CanvasAgentProtocolError("invalid_args", "无效的 Agent 创作阶段");
            normalized = {
                phase,
                ...(input.brief !== undefined ? { brief: requiredString(input.brief, "brief") } : {}),
                ...(input.targetDurationSeconds !== undefined ? { targetDurationSeconds: requiredPositiveNumber(input.targetDurationSeconds, "targetDurationSeconds") } : {}),
                ...(input.approvedPlan !== undefined ? { approvedPlan: requiredString(input.approvedPlan, "approvedPlan") } : {}),
                ...(input.approvedNodeIds !== undefined ? { approvedNodeIds: requiredStringArray(input.approvedNodeIds, "approvedNodeIds") } : {}),
                ...(input.referenceNodeIds !== undefined ? { referenceNodeIds: requiredStringArray(input.referenceNodeIds, "referenceNodeIds") } : {}),
            };
            break;
        }
        case "create_group": {
            const nodeIds = requiredStringArray(input.nodeIds, "nodeIds");
            if (nodeIds.length < 2) throw new CanvasAgentProtocolError("invalid_args", "create_group 至少需要两个节点");
            normalized = { nodeIds, ...(input.title !== undefined ? { title: requiredString(input.title, "title") } : {}) };
            break;
        }
        case "arrange_nodes":
            normalized = { nodeIds: optionalStringArray(input.nodeIds, "nodeIds") || [] };
            break;
        case "generate_image":
        case "edit_image": {
            const sourceNodeIds = requiredStringArray(input.sourceNodeIds, "sourceNodeIds");
            normalized = {
                prompt: requiredString(input.prompt, "prompt"),
                sourceNodeIds,
                ...(input.title !== undefined ? { title: requiredString(input.title, "title") } : {}),
                ...(input.size !== undefined ? { size: requiredString(input.size, "size") } : {}),
                ...(input.count !== undefined ? { count: requiredInteger(input.count, "count", 1, 15) } : {}),
            };
            if (actionName === "edit_image" && !sourceNodeIds.length) throw new CanvasAgentProtocolError("invalid_args", "edit_image 缺少图片来源节点");
            break;
        }
        case "generate_video": {
            normalized = {
                prompt: requiredString(input.prompt, "prompt"),
                sourceNodeIds: requiredStringArray(input.sourceNodeIds, "sourceNodeIds"),
                ...(input.title !== undefined ? { title: requiredString(input.title, "title") } : {}),
                ...(input.size !== undefined ? { size: requiredString(input.size, "size") } : {}),
                ...(input.seconds !== undefined ? { seconds: requiredInteger(input.seconds, "seconds", -1, 30) } : {}),
                ...(input.generateAudio !== undefined ? { generateAudio: requiredBoolean(input.generateAudio, "generateAudio") } : {}),
            };
            break;
        }
        case "generate_audio": {
            normalized = {
                prompt: requiredString(input.prompt, "prompt"),
                sourceNodeIds: requiredStringArray(input.sourceNodeIds, "sourceNodeIds"),
                ...(input.title !== undefined ? { title: requiredString(input.title, "title") } : {}),
                ...(input.voice !== undefined ? { voice: requiredString(input.voice, "voice") } : {}),
                ...(input.instructions !== undefined ? { instructions: requiredString(input.instructions, "instructions") } : {}),
            };
            break;
        }
    }

    return { id, name: actionName, arguments: normalized };
}

export function parseCanvasAgentActions(items: Array<{ id?: string; name?: string; arguments?: unknown }>) {
    if (items.length > MAX_CANVAS_AGENT_ACTIONS) {
        throw new CanvasAgentProtocolError("too_many_actions", `单批最多 ${MAX_CANVAS_AGENT_ACTIONS} 个画布动作，当前 ${items.length} 个，整批已拒绝`);
    }
    return items.map((item) => {
        try {
            return normalizeCanvasAgentAction(item.name, item.arguments, item.id || nanoid());
        } catch (error) {
            throw error instanceof CanvasAgentProtocolError ? error : new CanvasAgentProtocolError("invalid_args", error instanceof Error ? error.message : "工具参数无效");
        }
    });
}

export function parseCanvasAgentJson(content: string): ParsedCanvasAgentJson {
    const json = extractJsonObject(content);
    if (!json) return { parsed: false, actions: [], reply: content.trim() };
    let payload: unknown;
    try {
        payload = JSON.parse(json);
    } catch {
        try {
            const repaired = jsonrepair(json);
            payload = JSON.parse(repaired);
            if (!isRecord(payload)) return { parsed: false, actions: [], reply: content.trim(), error: { code: "invalid_json", message: "修复后的 JSON 根结构必须是对象" } };
        } catch {
            return { parsed: false, actions: [], reply: content.trim(), error: { code: "invalid_json", message: "模型返回的 JSON 无法解析" } };
        }
    }
    if (!isRecord(payload)) return { parsed: false, actions: [], reply: content.trim(), error: { code: "invalid_json", message: "JSON 根结构必须是对象" } };
    if (!("actions" in payload) && !("reply" in payload)) return { parsed: false, actions: [], reply: content.trim() };
    if (!Array.isArray(payload.actions)) return { parsed: false, actions: [], reply: content.trim(), error: { code: "invalid_json", message: "JSON 缺少 actions 数组，本批没有执行" } };
    if ("reply" in payload && payload.reply != null && typeof payload.reply !== "string") {
        return { parsed: false, actions: [], reply: content.trim(), error: { code: "invalid_args", message: "reply 必须是字符串" } };
    }
    try {
        const actions = parseCanvasAgentActions(
            payload.actions.map((item) => {
                const record = isRecord(item) ? item : {};
                return { id: typeof record.id === "string" ? record.id : undefined, name: typeof record.tool === "string" ? record.tool : typeof record.name === "string" ? record.name : undefined, arguments: record.arguments };
            }),
        );
        return { parsed: true, actions, reply: typeof payload.reply === "string" ? payload.reply.trim() : "" };
    } catch (error) {
        const protocolError = error instanceof CanvasAgentProtocolError ? error : new CanvasAgentProtocolError("invalid_args", error instanceof Error ? error.message : "工具参数无效");
        return { parsed: true, actions: [], reply: "", error: { code: protocolError.code, message: protocolError.message } };
    }
}

export function canvasAgentActionLabel(action: CanvasAgentAction) {
    const labels: Record<CanvasAgentActionName, string> = {
        get_canvas_summary: "正在读取画布",
        get_selected_nodes: "正在读取选中节点",
        get_node: "正在读取节点",
        get_upstream_nodes: "正在读取上游节点",
        get_downstream_nodes: "正在读取下游节点",
        get_connected_nodes: "正在读取关联节点",
        read_skill: "正在读取 Skill",
        read_skill_file: "正在读取 Skill 文件",
        get_generation_config: "正在读取生成配置",
        get_generation_task: "正在读取任务状态",
        set_agent_state: "正在保存创作进度",
        create_primary_script_node: "正在创建主剧本节点",
        create_text_node: "正在创建文本节点",
        update_text_node: "正在更新文本节点",
        update_node: "正在更新节点",
        delete_node: "正在删除节点",
        create_connection: "正在创建连线",
        delete_connection: "正在删除连线",
        create_group: "正在创建分组",
        arrange_nodes: "正在整理画布",
        generate_image: "正在提交图片生成",
        edit_image: "正在提交图片编辑",
        generate_video: "正在提交视频生成",
        generate_audio: "正在提交音频生成",
        get_media_task_status: "正在读取媒体任务",
    };
    return labels[action.name];
}

export function isCanvasAgentMediaAction(action: CanvasAgentAction) {
    return action.name === "generate_image" || action.name === "edit_image" || action.name === "generate_video" || action.name === "generate_audio";
}

export function userLikelyRequestedCanvasAction(text: string) {
    return /(?:创建|新增|插入|修改|更新|删除|连接|连线|分组|整理|生成|生图|视频|音频|配音|旁白|执行|拆成|拆分|放到画布|开始做)/i.test(text);
}

function extractJsonObject(content: string) {
    const trimmed = content.trim().replace(/^\x60\x60\x60(?:json)?\s*/i, "").replace(/\s*\x60\x60\x60$/, "");
    const start = trimmed.indexOf("{");
    const end = trimmed.lastIndexOf("}");
    return start >= 0 && end > start ? trimmed.slice(start, end + 1) : "";
}

function rejectUnknownFields(name: CanvasAgentActionName, input: Record<string, unknown>) {
    const tool = CANVAS_AGENT_TOOLS.find((item) => item.function.name === name);
    const allowed = new Set(Object.keys(tool?.function.parameters.properties || {}));
    const unknown = Object.keys(input).filter((key) => !allowed.has(key));
    if (unknown.length) throw new CanvasAgentProtocolError("unknown_field", `工具 ${name} 包含未定义字段：${unknown.join("、")}`);
}

function requiredString(value: unknown, key: string) {
    if (typeof value !== "string") throw new CanvasAgentProtocolError("invalid_args", key + " 必须是字符串");
    const text = value.trim();
    if (!text) throw new CanvasAgentProtocolError("invalid_args", key + " 不能为空");
    return text;
}

function requiredBoolean(value: unknown, key: string) {
    if (typeof value !== "boolean") throw new CanvasAgentProtocolError("invalid_args", key + " 必须是布尔值");
    return value;
}

function requiredPositiveNumber(value: unknown, key: string) {
    if (typeof value !== "number" || !Number.isFinite(value) || value <= 0) throw new CanvasAgentProtocolError("invalid_args", key + " 必须是正数");
    return value;
}

function requiredInteger(value: unknown, key: string, min: number, max: number) {
    if (typeof value !== "number" || !Number.isInteger(value) || value < min || value > max) {
        throw new CanvasAgentProtocolError("invalid_args", `${key} 必须是 ${min} 到 ${max} 的整数`);
    }
    return value;
}

function requiredStringArray(value: unknown, key: string) {
    if (!Array.isArray(value)) throw new CanvasAgentProtocolError("invalid_args", key + " 必须是字符串数组");
    if (value.some((item) => typeof item !== "string")) throw new CanvasAgentProtocolError("invalid_args", key + " 的元素必须是字符串");
    return [...new Set(value.map((item) => item.trim()).filter(Boolean))].slice(0, 50);
}

function optionalStringArray(value: unknown, key: string) {
    if (value === undefined) return undefined;
    return requiredStringArray(value, key);
}

function isRecord(value: unknown): value is Record<string, unknown> {
    return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}

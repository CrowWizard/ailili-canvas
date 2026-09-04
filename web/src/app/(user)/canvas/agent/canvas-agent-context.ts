import { isGlmTtsModel } from "@/lib/audio-generation";
import { isGrok2APITtsConfig } from "@/lib/grok-tts";
import { isGeminiConfig, isGeminiTtsModel } from "@/lib/gemini";
import { supportsVideoAudioGeneration } from "@/lib/video-model-capabilities";
import type { AiConfig } from "@/stores/use-config-store";
import { CanvasNodeType, type CanvasAgentState, type CanvasConnection, type CanvasNodeData } from "../types";

export type CanvasAgentContextNode = {
    id: string;
    type: CanvasNodeType;
    title: string;
    text?: string;
    mediaUrl?: string;
    hasMedia?: boolean;
    status?: string;
    prompt?: string;
    model?: string;
    size?: string;
    seconds?: string;
    generateAudio?: string;
    taskId?: string;
    error?: string;
    groupId?: string;
};

export type CanvasAgentContext = {
    project: {
        id: string;
        title: string;
        nodeCount: number;
        connectionCount: number;
    };
    agentState: CanvasAgentState;
    selectedNodeIds: string[];
    nodes: CanvasAgentContextNode[];
    connections: CanvasConnection[];
    generation: {
        textModel: string;
        imageModel: string;
        videoModel: string;
        audioModel: string;
        imageQuality: string;
        imageSize: string;
        videoQuality: string;
        videoSize: string;
        imageCount: string;
        videoSeconds: string;
        videoGenerateAudio: string;
        videoSupportsAudio: boolean;
        autoSubmitMedia: boolean;
        audioVoice: string;
        audioLanguage: string;
        audioFormat: string;
        audioSpeed: string;
    };
    tasks: Array<{
        nodeId: string;
        type: CanvasNodeType;
        status: string;
        taskId: string;
        progress?: number;
        error?: string;
    }>;
};

type BuildCanvasAgentContextInput = {
    projectId: string;
    projectTitle: string;
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    selectedNodeIds: Iterable<string>;
    config: AiConfig;
    agentState: CanvasAgentState;
};

const MAX_CONTEXT_NODES = 80;
const MAX_TEXT_LENGTH = 2000;
const MAX_PLAN_LENGTH = 1600;
const MAX_CONTEXT_CHARS = 16000;
const MAX_ERROR_LENGTH = 300;
const MAX_CONTEXT_CONNECTIONS = 120;

export function buildCanvasAgentContext(input: BuildCanvasAgentContextInput): CanvasAgentContext {
    const nodeIds = new Set(input.nodes.map((node) => node.id));
    const selectedNodeIds = Array.from(input.selectedNodeIds).filter((id) => nodeIds.has(id));
    const approvedNodeIds = input.agentState.approvedNodeIds.filter((id) => nodeIds.has(id));
    const referenceNodeIds = input.agentState.referenceNodeIds.filter((id) => nodeIds.has(id));
    const agentState: CanvasAgentState = {
        ...input.agentState,
        brief: input.agentState.brief?.slice(0, MAX_PLAN_LENGTH),
        approvedPlan: input.agentState.approvedPlan?.slice(0, MAX_PLAN_LENGTH),
        approvedNodeIds,
        referenceNodeIds,
        pendingTaskIds: [...new Set(input.agentState.pendingTaskIds)].slice(0, MAX_CONTEXT_CONNECTIONS),
        completedTaskIds: [...new Set(input.agentState.completedTaskIds)].slice(0, MAX_CONTEXT_CONNECTIONS),
    };
    const prioritizedIds = new Set<string>([
        ...selectedNodeIds,
        ...approvedNodeIds,
        ...referenceNodeIds,
    ]);
    input.connections.forEach((connection) => {
        if (prioritizedIds.has(connection.fromNodeId) || prioritizedIds.has(connection.toNodeId)) {
            prioritizedIds.add(connection.fromNodeId);
            prioritizedIds.add(connection.toNodeId);
        }
    });
    input.nodes.forEach((node) => {
        if (node.metadata?.status === "loading" || node.metadata?.status === "error") prioritizedIds.add(node.id);
    });

    const orderedNodes = [
        ...input.nodes.filter((node) => prioritizedIds.has(node.id)),
        ...input.nodes.filter((node) => !prioritizedIds.has(node.id)),
    ].slice(0, MAX_CONTEXT_NODES);
    const includedIds = new Set(orderedNodes.map((node) => node.id));
    const videoModel = input.config.videoModel || input.config.model;
    const audioModel = input.config.audioModel;
    const grokTts = isGrok2APITtsConfig({ ...input.config, model: audioModel }, audioModel);

    return {
        project: {
            id: input.projectId,
            title: input.projectTitle,
            nodeCount: input.nodes.length,
            connectionCount: input.connections.length,
        },
        agentState,
        selectedNodeIds,
        nodes: orderedNodes.map(summarizeNode),
        connections: Array.from(
            new Map(
                input.connections
                    .filter((connection) => includedIds.has(connection.fromNodeId) && includedIds.has(connection.toNodeId))
                    .map((connection) => [connection.id, connection]),
            ).values(),
        ).slice(0, MAX_CONTEXT_CONNECTIONS),
        generation: {
            textModel: input.config.textModel || input.config.model,
            imageModel: input.config.imageModel || input.config.model,
            videoModel,
            audioModel,
            imageQuality: input.config.quality,
            imageSize: input.config.size,
            videoQuality: input.config.vquality,
            videoSize: input.config.videoSize,
            imageCount: input.config.canvasImageCount || input.config.count,
            videoSeconds: input.config.videoSeconds,
            videoGenerateAudio: input.config.videoGenerateAudio,
            videoSupportsAudio: supportsVideoAudioGeneration(videoModel),
            autoSubmitMedia: input.config.autoSubmitMedia,
            audioVoice: isGeminiTtsModel(audioModel) && isGeminiConfig({ ...input.config, model: audioModel }, audioModel) ? input.config.geminiTtsVoice : isGlmTtsModel(audioModel) ? input.config.glmTtsVoice : grokTts ? input.config.grokTtsVoice : input.config.audioVoice,
            audioLanguage: grokTts ? input.config.grokTtsLanguage : "",
            audioFormat: isGlmTtsModel(audioModel) ? input.config.glmTtsFormat : grokTts ? input.config.grokTtsFormat : input.config.audioFormat,
            audioSpeed: isGlmTtsModel(audioModel) ? input.config.glmTtsSpeed : grokTts ? input.config.grokTtsSpeed : input.config.audioSpeed,
        },
        tasks: orderedNodes.flatMap((node) => {
            const taskId = mediaTaskId(node);
            if (!taskId) return [];
            return [
                {
                    nodeId: node.id,
                    type: node.type,
                    status: node.metadata?.status || "idle",
                    taskId,
                    progress: node.metadata?.progress,
                    error: typeof node.metadata?.errorDetails === "string" ? node.metadata.errorDetails.slice(0, MAX_ERROR_LENGTH) : node.metadata?.errorDetails ? "任务失败" : undefined,
                },
            ];
        }),
    };
}

export function serializeCanvasAgentContext(context: CanvasAgentContext) {
    let serialized = JSON.stringify(context);
    if (serialized.length <= MAX_CONTEXT_CHARS) return serialized;

    const nodes = [...context.nodes];
    while (nodes.length > 1) {
        const candidate = JSON.stringify({ ...context, nodes });
        if (candidate.length <= MAX_CONTEXT_CHARS) return candidate;
        nodes.pop();
    }
    return JSON.stringify({ ...context, nodes });
}

function summarizeNode(node: CanvasNodeData): CanvasAgentContextNode {
    const content = node.metadata?.content || "";
    const isText = node.type === CanvasNodeType.Text;
    const isMediaReference = !isText && content && !content.startsWith("data:");
    const error = node.metadata?.errorDetails;
    return {
        id: node.id,
        type: node.type,
        title: node.title.slice(0, 180),
        text: isText && content ? content.slice(0, MAX_TEXT_LENGTH) : undefined,
        mediaUrl: isMediaReference ? content.slice(0, 500) : undefined,
        hasMedia: !isText ? Boolean(content) : undefined,
        status: node.metadata?.status,
        prompt: node.metadata?.prompt?.slice(0, MAX_TEXT_LENGTH),
        model: node.metadata?.model,
        size: node.metadata?.size,
        seconds: node.metadata?.seconds,
        generateAudio: node.metadata?.generateAudio,
        taskId: mediaTaskId(node) || undefined,
        error: typeof error === "string" ? error.slice(0, MAX_ERROR_LENGTH) : error ? "生成失败" : undefined,
        groupId: node.metadata?.groupId,
    };
}

function mediaTaskId(node: CanvasNodeData) {
    if (node.type === CanvasNodeType.Video) return node.metadata?.videoTaskId || "";
    if (node.type === CanvasNodeType.Audio) return node.metadata?.audioTaskId || "";
    if (node.type === CanvasNodeType.Image || node.type === CanvasNodeType.Panorama) return node.metadata?.imageTaskId || "";
    return "";
}

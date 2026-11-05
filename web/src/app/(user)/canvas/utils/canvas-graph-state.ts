import type { CanvasProject } from "../stores/use-canvas-store";
import type { CanvasNodeData } from "../types";
import type { CanvasArchiveProject } from "../export-types";
import { NODE_LAYOUT_METADATA_KEYS, NODE_RUNTIME_METADATA_KEYS } from "./canvas-project-state";

export type CanvasGraphNode = {
    id: string; nodeType: string; title: string; contentJson: string; layoutJson: string;
    positionX: number; positionY: number; width: number; height: number; ordinal: number;
    currentAttemptId?: string;
};
export type CanvasGraphEdge = {
    id: string; fromNodeId: string; toNodeId: string; edgeType: string; configJson: string; ordinal: number;
};
export type CanvasGraphAttempt = {
    id: string; nodeId: string; kind: string; status: string; progress: number;
    startedAt: string; completedAt: string; updatedAt: string; errorMessage: string; cancelRequestedAt: string;
};
export type CanvasGraphOutput = {
    id: string; attemptId: string; nodeId: string; role: string; ordinal: number; storageObjectId: string;
    inlineValue?: string; mimeType: string; bytes: number; durationMs: number; metadataJson: string;
    width: number; height: number;
};
export type CanvasGraphView = {
    viewportJson: string; sidePanelJson: string; agentPanelJson: string; backgroundMode: string;
    showImageInfo: boolean; activeChatId: string; assistantDraft: string; pendingAgentRequest: string;
};
export type CanvasGraphState = {
    nodes: CanvasGraphNode[]; edges: CanvasGraphEdge[]; configJson: string; view: CanvasGraphView;
    attempts: CanvasGraphAttempt[]; outputs: CanvasGraphOutput[];
};

const runtime = new Set<string>(NODE_RUNTIME_METADATA_KEYS);
const layout = new Set<string>(NODE_LAYOUT_METADATA_KEYS);
const outputFields = new Set(["content", "storageKey", "mimeType", "bytes", "durationMs", "originalDurationMs",
    "subtitleUrl", "subtitleStorageKey", "downloadUrl", "downloadStorageKey", "downloadMimeType", "thumbnailUrl",
    "naturalWidth", "naturalHeight"]);

export function copyGraphNode(node: CanvasNodeData, ids: Map<string, string>): CanvasNodeData {
    const metadata: Record<string, unknown> = { ...node.metadata };
    for (const key of [...runtime, "imageOperation", "imageResultTaskId", "scenePairStatus"]) delete metadata[key];
    for (const key of ["groupId", "sequenceGroupId", "sequenceOutputId", "sequenceComposeId", "composeOutputNodeId",
        "sceneBaseNodeId", "sceneTopviewNodeId", "batchRootId", "primaryImageId", "firstFrameNodeId",
        "lastFrameNodeId", "mimoVoiceCloneAudioNodeId"]) {
        if (typeof metadata[key] === "string") metadata[key] = ids.get(metadata[key] as string);
    }
    const remap = (values: string[]) => values.flatMap((id) => ids.has(id) ? [ids.get(id)!] : []);
    for (const key of ["sequenceShotIds", "composeSourceIds", "composeSourceOrder", "seedAudioReferenceNodeIds",
        "batchChildIds", "klingImageNodeIds"]) {
        if (Array.isArray(metadata[key])) metadata[key] = remap(metadata[key] as string[]);
    }
    if (node.metadata?.seedAudioReferenceDrafts) metadata.seedAudioReferenceDrafts = {
        audio: remap(node.metadata.seedAudioReferenceDrafts.audio), image: remap(node.metadata.seedAudioReferenceDrafts.image),
    };
    if (node.metadata?.klingMultiPrompt) metadata.klingMultiPrompt = node.metadata.klingMultiPrompt
        .map((item) => ({ ...item, textNodeId: item.textNodeId ? ids.get(item.textNodeId) : undefined }));
    if (node.metadata?.klingElementList) metadata.klingElementList = node.metadata.klingElementList
        .map((item) => ({ ...item, nodeIds: item.nodeIds ? remap(item.nodeIds) : undefined }));
    const { currentAttemptId: _attempt, ...content } = node;
    return { ...content, id: ids.get(node.id)!, metadata };
}

// 副本只接管已确认媒体与编辑内容，不继承原项目任务、会话或自动执行意图。
export function canvasGraphProjectCopy(source: CanvasArchiveProject, projectId: string, createId: () => string): CanvasProject {
    if (source.graphVersion !== 1 || !projectId.trim()) throw new Error("关系画布副本参数无效");
    const copy = structuredClone(source);
    const ids = new Map<string, string>();
    for (const node of copy.nodes) {
        if (!node.id.trim() || ids.has(node.id)) throw new Error("画布节点 ID 为空或重复");
        ids.set(node.id, createId());
    }
    const connections = copy.connections.map((edge) => {
        const fromNodeId = ids.get(edge.fromNodeId), toNodeId = ids.get(edge.toNodeId);
        if (!fromNodeId || !toNodeId) throw new Error("画布连线引用不存在的节点");
        return { ...edge, id: createId(), fromNodeId, toNodeId };
    });
    const now = new Date().toISOString();
    const coverId = copy.cover?.mode === "image" ? ids.get(copy.cover.nodeId) : undefined;
    return { ...copy, id: projectId, flowId: undefined, flowRevision: 0, metadataRevision: 0,
        workspaceRevision: 0, runtimeRevision: 0, createdAt: now, updatedAt: now, autoTitlePending: false,
        nodes: copy.nodes.map((node) => copyGraphNode(node, ids)), connections,
        graphState: { nodes: [], edges: [], attempts: [], outputs: [], view: {} as CanvasGraphView,
            configJson: copy.graphState?.configJson || JSON.stringify({ agentConfig: copy.agentConfig }) },
        chatSessions: [], activeChatId: null, pendingAgentRequest: undefined,
        cover: coverId ? { mode: "image", nodeId: coverId } : { mode: "canvas" },
        assistantDraft: copy.assistantDraft ? { ...copy.assistantDraft,
            referenceIds: copy.assistantDraft.referenceIds.flatMap((id) => ids.has(id) ? [ids.get(id)!] : []) } : undefined,
    };
}

export function canvasGraphImageDraft(before: CanvasNodeData[], proposed: CanvasNodeData[]): CanvasNodeData[] {
    const previous = new Map(before.map((node) => [node.id, node]));
    return proposed.map((node) => {
        const metadata: Record<string, unknown> = { ...node.metadata };
        for (const key of runtime) delete metadata[key];
        const old = previous.get(node.id);
        if (old) for (const key of outputFields) {
            const value = (old.metadata as Record<string, unknown> | undefined)?.[key];
            if (value !== undefined) metadata[key] = value;
        }
        return { ...node, metadata };
    });
}

function equal(a: unknown, b: unknown): boolean {
    if (a === b) return true;
    if (!a || !b || typeof a !== "object" || typeof b !== "object") return false;
    if (Array.isArray(a) !== Array.isArray(b)) return false;
    const left = a as Record<string, unknown>, right = b as Record<string, unknown>;
    const keys = Object.keys(left).filter((key) => left[key] !== undefined);
    return keys.length === Object.keys(right).filter((key) => right[key] !== undefined).length &&
        keys.every((key) => Object.hasOwn(right, key) && equal(left[key], right[key]));
}

function graphNode(node: CanvasNodeData, ordinal: number, previous?: CanvasNodeData,
    source?: CanvasGraphNode): CanvasGraphNode {
    const metadata: Record<string, unknown> = {};
    const nodeLayout: Record<string, unknown> = source ? { ...JSON.parse(source.layoutJson) } : {};
    const semantic: Record<string, unknown> & { metadata?: Record<string, unknown> } = source ? JSON.parse(source.contentJson) : {};
    for (const key of NODE_LAYOUT_METADATA_KEYS) delete nodeLayout[key];
    for (const [key, value] of Object.entries(node.metadata || {})) {
        if (runtime.has(key)) continue;
        if (layout.has(key)) { nodeLayout[key] = value; continue; }
        // 服务端投影的结果只参与显示；未被用户改动的文件字段不能复制回节点内容。
        if (source && outputFields.has(key) && !Object.hasOwn(semantic.metadata || {}, key) &&
            equal(value, (previous?.metadata as Record<string, unknown> | undefined)?.[key])) continue;
        metadata[key] = value;
    }
    const { id: _id, type: _type, title: _title, position: _position, width: _width, height: _height,
        metadata: _metadata, currentAttemptId: _attempt, ...extra } = node as CanvasNodeData & { currentAttemptId?: string };
    const content = { ...semantic, ...extra };
    if (Object.keys(metadata).length || Object.hasOwn(semantic, "metadata")) content.metadata = metadata;
    return { id: node.id, nodeType: node.type, title: node.title, contentJson: JSON.stringify(content),
        positionX: node.position.x, positionY: node.position.y, width: node.width, height: node.height,
        layoutJson: JSON.stringify(nodeLayout), ordinal };
}

function sameNode(a: CanvasGraphNode, b: CanvasGraphNode) {
    return a.nodeType === b.nodeType && a.title === b.title && a.positionX === b.positionX &&
        a.positionY === b.positionY && a.width === b.width && a.height === b.height && a.ordinal === b.ordinal &&
        equal(JSON.parse(a.contentJson), JSON.parse(b.contentJson)) && equal(JSON.parse(a.layoutJson), JSON.parse(b.layoutJson));
}

export function canvasGraphHistoryNodes(project: CanvasProject, nodes: CanvasNodeData[]): CanvasNodeData[] {
    const sources = new Map(project.graphState?.nodes.map((node) => [node.id, node]) || []);
    const displayed = new Map(project.nodes.map((node) => [node.id, node]));
    return nodes.map((node, ordinal) => {
        const snapshot = graphNode(node, ordinal, displayed.get(node.id), sources.get(node.id));
        const content = JSON.parse(snapshot.contentJson);
        return { ...content, id: node.id, type: node.type, title: node.title, position: node.position,
            width: node.width, height: node.height,
            metadata: { ...content.metadata, ...JSON.parse(snapshot.layoutJson) } };
    });
}

export function canvasGraphChange(before: CanvasProject, after: CanvasProject) {
    const source = new Map((before.graphState?.nodes || []).map((node) => [node.id, node]));
    const previous = new Map(before.nodes.map((node) => [node.id, node]));
    const nodeOrderChanged = !equal(before.nodes.filter((node) => after.nodes.some((next) => next.id === node.id)).map((node) => node.id),
        after.nodes.filter((node) => source.has(node.id)).map((node) => node.id));
    const lastNodeOrdinal = Math.max(-1, ...[...source.values()].map((node) => node.ordinal));
    const nodes = after.nodes.map((node, index) => graphNode(node,
        nodeOrderChanged ? index : source.get(node.id)?.ordinal ?? lastNodeOrdinal + index + 1,
        previous.get(node.id), source.get(node.id)))
        .filter((node) => !source.has(node.id) || !sameNode(node, source.get(node.id)!));
    const oldEdges = new Map((before.graphState?.edges || []).map((edge) => [edge.id, edge]));
    const lastEdgeOrdinal = Math.max(-1, ...[...oldEdges.values()].map((edge) => edge.ordinal));
    const edges = after.connections.map((edge, index): CanvasGraphEdge => ({
        id: edge.id, fromNodeId: edge.fromNodeId, toNodeId: edge.toNodeId,
        ordinal: oldEdges.get(edge.id)?.ordinal ?? lastEdgeOrdinal + index + 1,
        edgeType: (edge as CanvasGraphEdge).edgeType ?? oldEdges.get(edge.id)?.edgeType ?? "",
        configJson: (edge as CanvasGraphEdge).configJson ?? oldEdges.get(edge.id)?.configJson ?? "{}" }))
        .filter((edge) => !equal(edge, oldEdges.get(edge.id) && {
            id: oldEdges.get(edge.id)!.id, fromNodeId: oldEdges.get(edge.id)!.fromNodeId,
            toNodeId: oldEdges.get(edge.id)!.toNodeId, ordinal: oldEdges.get(edge.id)!.ordinal,
            edgeType: oldEdges.get(edge.id)!.edgeType, configJson: oldEdges.get(edge.id)!.configJson,
        }));
    const nodeIDs = new Set(after.nodes.map((node) => node.id));
    const edgeIDs = new Set(after.connections.map((edge) => edge.id));
    return { expectedRevision: before.flowRevision ?? 0, nodes, edges,
        deleteNodeIds: [...source.keys()].filter((id) => !nodeIDs.has(id)),
        deleteEdgeIds: [...oldEdges.keys()].filter((id) => !edgeIDs.has(id)),
        ...(!equal(before.agentConfig, after.agentConfig) ? {
            configJson: JSON.stringify({ ...JSON.parse(before.graphState?.configJson || "{}"), agentConfig: after.agentConfig }),
        } : {}),
    };
}

export function canvasGraphView(project: CanvasProject): CanvasGraphView {
    return { viewportJson: JSON.stringify(project.viewport), sidePanelJson: JSON.stringify(project.sidePanel),
        agentPanelJson: JSON.stringify(project.agentPanel), backgroundMode: project.backgroundMode,
        showImageInfo: project.showImageInfo, activeChatId: project.activeChatId || "",
        assistantDraft: project.assistantDraft ? JSON.stringify(project.assistantDraft) : "",
        pendingAgentRequest: project.pendingAgentRequest ? JSON.stringify(project.pendingAgentRequest) : "" };
}

// 任务刷新只替换展示事实，保留尚未提交的正文、布局和媒体替换草稿。
export function mergeCanvasGraphDisplayNodes(local: CanvasNodeData[], before: CanvasNodeData[],
    incoming: CanvasNodeData[]): CanvasNodeData[] {
    const previous = new Map(before.map((node) => [node.id, node]));
    const latest = new Map(incoming.map((node) => [node.id, node]));
    return local.map((node) => {
        const old = previous.get(node.id), next = latest.get(node.id);
        if (!old || !next) return node;
        const metadata: Record<string, unknown> = { ...node.metadata };
        const mediaChanged = !equal(node.metadata?.content, old.metadata?.content) ||
            !equal(node.metadata?.storageKey, old.metadata?.storageKey);
        const keys = mediaChanged ? runtime : new Set([...runtime, ...outputFields]);
        for (const key of keys) {
            const value = (next.metadata as Record<string, unknown> | undefined)?.[key];
            if (value === undefined) delete metadata[key];
            else metadata[key] = value;
        }
        return { ...node, currentAttemptId: (next as CanvasNodeData & { currentAttemptId?: string }).currentAttemptId,
            metadata };
    });
}

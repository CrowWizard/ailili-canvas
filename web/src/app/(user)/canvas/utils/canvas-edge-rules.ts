import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../types";

export function isCanvasVideoNode(node: CanvasNodeData | undefined): node is CanvasNodeData {
    return node?.type === CanvasNodeType.Video || node?.type === CanvasNodeType.VideoCompose;
}

export function canConnectCanvasNodes(source: CanvasNodeData | undefined, target: CanvasNodeData | undefined): boolean {
    if (!source || !target || source.id === target.id) return false;
    if (source.type === CanvasNodeType.VideoCompose && source.metadata?.composeOutputNodeId) {
        if (target.type === CanvasNodeType.VideoCompose) return true;
        return target.type === CanvasNodeType.Video && target.id === source.metadata.composeOutputNodeId;
    }
    if (target.type === CanvasNodeType.VideoCompose) return isCanvasVideoNode(source);
    if (target.type === CanvasNodeType.Video && target.metadata?.sequenceOutput) return source.type === CanvasNodeType.VideoCompose && source.metadata?.composeOutputNodeId === target.id;
    return true;
}

export function wouldCreateCanvasCycle(connections: CanvasConnection[], fromNodeId: string, toNodeId: string): boolean {
    if (fromNodeId === toNodeId) return true;
    const downstream = new Map<string, string[]>();
    connections.forEach((connection) => {
        const next = downstream.get(connection.fromNodeId);
        if (next) next.push(connection.toNodeId);
        else downstream.set(connection.fromNodeId, [connection.toNodeId]);
    });
    const pending = [toNodeId];
    const visited = new Set<string>();
    while (pending.length) {
        const current = pending.pop();
        if (!current || visited.has(current)) continue;
        if (current === fromNodeId) return true;
        visited.add(current);
        pending.push(...(downstream.get(current) || []));
    }
    return false;
}

export function validateCanvasConnection(source: CanvasNodeData | undefined, target: CanvasNodeData | undefined, connections: CanvasConnection[]): "invalid_nodes" | "self_connection" | "invalid_type" | "duplicate" | "cycle" | null {
    if (!source || !target) return "invalid_nodes";
    if (source.id === target.id) return "self_connection";
    if (!canConnectCanvasNodes(source, target)) return "invalid_type";
    if (connections.some((connection) => connection.fromNodeId === source.id && connection.toNodeId === target.id)) return "duplicate";
    if (wouldCreateCanvasCycle(connections, source.id, target.id)) return "cycle";
    return null;
}

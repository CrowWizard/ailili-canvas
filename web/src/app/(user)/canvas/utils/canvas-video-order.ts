import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../types";

function positiveVideoNumber(value: unknown) {
    const number = Number(value);
    return Number.isInteger(number) && number > 0 ? number : 1;
}

export function canvasVideoNumberMap(nodes: readonly CanvasNodeData[], priorityNodeId?: string) {
    const numbers = new Map<string, number>();
    const used = new Set<number>();
    const videos = nodes.filter((node) => node.type === CanvasNodeType.Video);
    if (priorityNodeId) {
        const index = videos.findIndex((node) => node.id === priorityNodeId);
        if (index > 0) videos.unshift(videos.splice(index, 1)[0]);
    }
    for (const node of videos) {
        let number = positiveVideoNumber(node.metadata?.videoNumber);
        while (used.has(number)) number += 1;
        used.add(number);
        numbers.set(node.id, number);
    }
    return numbers;
}

export function setCanvasVideoNumber(nodes: CanvasNodeData[], nodeId: string, value: number) {
    const changed = nodes.map((node) => node.id === nodeId && node.type === CanvasNodeType.Video ? { ...node, metadata: { ...node.metadata, videoNumber: positiveVideoNumber(value) } } : node);
    const numbers = canvasVideoNumberMap(changed, nodeId);
    return changed.map((node) => node.type === CanvasNodeType.Video ? { ...node, metadata: { ...node.metadata, videoNumber: numbers.get(node.id) } } : node);
}

export function orderedComposeSourceIds(composer: CanvasNodeData, nodes: readonly CanvasNodeData[], connections: readonly CanvasConnection[]) {
    const incomingIds = connections.filter((connection) => connection.toNodeId === composer.id).map((connection) => connection.fromNodeId);
    const incoming = new Set(incomingIds);
    const ids = [...(composer.metadata?.composeSourceOrder || []), ...(composer.metadata?.composeSourceIds || []), ...incomingIds].filter((id, index, values) => incoming.has(id) && values.indexOf(id) === index);
    const nodeById = new Map(nodes.map((node) => [node.id, node]));
    const numbers = canvasVideoNumberMap(nodes);
    return ids
        .filter((id) => nodeById.get(id)?.type === CanvasNodeType.Video)
        .sort((left, right) => (numbers.get(left) || 1) - (numbers.get(right) || 1) || ids.indexOf(left) - ids.indexOf(right));
}

import type { CanvasNodeData } from "../types";

export function groupCanvasImageResults(nodes: CanvasNodeData[], nodeId: string, urls: string[], taskId: string) {
    const source = nodes.find((node) => node.id === nodeId);
    if (!source || urls.length < 2 || source.metadata?.imageResultTaskId === taskId || source.metadata?.isBatchRoot ||
        (source.metadata?.imageGroup && source.metadata.imageTaskResultId === taskId)) return nodes;
    const parentId = source.metadata?.batchRootId || source.metadata?.groupId;
    const firstId = `${nodeId}:${taskId}:0`;
    const children: CanvasNodeData[] = urls.map((url, index) => ({
        ...source,
        id: parentId && index === 0 ? nodeId : `${nodeId}:${taskId}:${index}`,
        position: {
            x: source.position.x + (parentId ? 0 : 24) + (index % 2) * (source.width + 36),
            y: source.position.y + (parentId ? 0 : 48) + Math.floor(index / 2) * (source.height + 36),
        },
        metadata: {
            ...source.metadata,
            content: url,
            storageKey: url.startsWith("/api/files/") ? `server:${url.split("/")[3]}` : "",
            bytes: index === 0 ? source.metadata?.bytes : undefined,
            mimeType: index === 0 ? source.metadata?.mimeType : undefined,
            naturalWidth: index === 0 ? source.metadata?.naturalWidth : undefined,
            naturalHeight: index === 0 ? source.metadata?.naturalHeight : undefined,
            imageTaskId: undefined,
            imageTaskResultId: taskId,
            imageResultTaskId: taskId,
            groupId: source.metadata?.batchRootId ? undefined : parentId || nodeId,
        },
    }));
    if (parentId) {
        const addedIds = children.slice(1).map((child) => child.id);
        return [...nodes.map((node) => {
            if (node.id === nodeId) return children[0];
            if (node.id !== parentId || !node.metadata?.isBatchRoot) return node;
            return { ...node, metadata: { ...node.metadata, batchChildIds: [...(node.metadata.batchChildIds || []), ...addedIds] } };
        }), ...children.slice(1)];
    }
    const group: CanvasNodeData = {
        ...source,
        type: "group" as CanvasNodeData["type"],
        title: "图片组",
        width: source.width * 2 + 84,
        height: Math.ceil(urls.length / 2) * (source.height + 36) + 48,
        metadata: {
            imageGroup: true,
            imageBatchExpanded: false,
            imageTaskResultId: taskId,
            imageResultTaskId: taskId,
            primaryImageId: firstId,
            status: "success",
        },
    };
    return [...nodes.map((node) => node.id === nodeId ? group : node), ...children];
}

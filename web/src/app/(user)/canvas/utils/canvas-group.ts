import { CanvasNodeType, type CanvasNodeData } from "../types";

export const GROUP_PADDING = 24;

export function getNodeBounds(nodes: CanvasNodeData[]) {
    return nodes.reduce(
        (bounds, node) => ({
            left: Math.min(bounds.left, node.position.x),
            top: Math.min(bounds.top, node.position.y),
            right: Math.max(bounds.right, node.position.x + node.width),
            bottom: Math.max(bounds.bottom, node.position.y + node.height),
        }),
        { left: Infinity, top: Infinity, right: -Infinity, bottom: -Infinity },
    );
}

export function findGroupDropTarget(movedIds: Set<string>, nodes: CanvasNodeData[]) {
    if (nodes.some((node) => movedIds.has(node.id) && node.type === CanvasNodeType.Group)) return null;

    const movingNodes = nodes.filter((node) => movedIds.has(node.id) && node.type !== CanvasNodeType.Group);
    return (
        [...nodes].reverse().find((group) => {
            if (group.type !== CanvasNodeType.Group || movedIds.has(group.id) || group.metadata?.groupKind === "video-sequence") return false;
            return movingNodes.some((node) => {
                const centerX = node.position.x + node.width / 2;
                const centerY = node.position.y + node.height / 2;
                return centerX >= group.position.x && centerX <= group.position.x + group.width && centerY >= group.position.y && centerY <= group.position.y + group.height;
            });
        }) || null
    );
}

export function snapNodesIntoGroup(movedIds: Set<string>, nodes: CanvasNodeData[], group: CanvasNodeData) {
    const movingNodes = nodes.filter((node) => movedIds.has(node.id) && node.type !== CanvasNodeType.Group);
    if (!movingNodes.length) return nodes;

    const bounds = getNodeBounds(movingNodes);
    const left = group.position.x + GROUP_PADDING;
    const top = group.position.y + GROUP_PADDING;
    const right = group.position.x + group.width - GROUP_PADDING;
    const bottom = group.position.y + group.height - GROUP_PADDING;
    const dx = bounds.left < left ? left - bounds.left : bounds.right > right ? right - bounds.right : 0;
    const dy = bounds.top < top ? top - bounds.top : bounds.bottom > bottom ? bottom - bounds.bottom : 0;

    return nodes.map((node) => {
        if (!movedIds.has(node.id) || node.type === CanvasNodeType.Group) return node;
        return {
            ...node,
            position: { x: node.position.x + dx, y: node.position.y + dy },
            metadata: { ...node.metadata, groupId: group.id },
        };
    });
}

export function layoutVideoSequenceNodes(nodes: CanvasNodeData[], groupId: string) {
    const group = nodes.find((node) => node.id === groupId && node.type === CanvasNodeType.Group && node.metadata?.groupKind === "video-sequence");
    if (!group) return nodes;

    const shotIds = group.metadata?.sequenceShotIds || nodes.filter((node) => node.metadata?.groupId === groupId && node.id !== group.metadata?.sequenceOutputId).map((node) => node.id);
    const shots = shotIds.map((id) => nodes.find((node) => node.id === id)).filter((node): node is CanvasNodeData => Boolean(node));
    if (!shots.length) return nodes;

    const rowGap = 36;
    const groupWidth = shots[0].width + GROUP_PADDING * 2;
    const groupHeight = shots[0].height + GROUP_PADDING * 2;
    const centerY = group.position.y + group.height / 2;
    const stackHeight = shots.reduce((height, shot) => height + shot.height, 0) + (shots.length - 1) * rowGap;
    const shotX = group.position.x + groupWidth + 96;
    const shotStartY = centerY - stackHeight / 2;
    const compose = group.metadata?.sequenceComposeId ? nodes.find((node) => node.id === group.metadata?.sequenceComposeId) : undefined;
    const output = group.metadata?.sequenceOutputId ? nodes.find((node) => node.id === group.metadata?.sequenceOutputId) : undefined;
    const composeX = shotX + Math.max(...shots.map((shot) => shot.width)) + 96;
    const outputX = compose ? composeX + compose.width + 96 : composeX;
    const shotPositions = new Map<string, { x: number; y: number }>();
    let shotY = shotStartY;
    shots.forEach((shot) => {
        shotPositions.set(shot.id, { x: shotX, y: shotY });
        shotY += shot.height + rowGap;
    });

    return nodes.map((node) => {
        if (node.id === group.id) return { ...node, width: groupWidth, height: groupHeight, position: { x: group.position.x, y: centerY - groupHeight / 2 } };
        const shotPosition = shotPositions.get(node.id);
        if (shotPosition) return { ...node, position: shotPosition };
        if (compose?.id === node.id) return { ...node, position: { x: composeX, y: centerY - node.height / 2 } };
        if (output?.id === node.id) return { ...node, position: { x: outputX, y: centerY - node.height / 2 } };
        return node;
    });
}

export function findContainingGroupId(node: CanvasNodeData, nodes: CanvasNodeData[]) {
    const centerX = node.position.x + node.width / 2;
    const centerY = node.position.y + node.height / 2;
    return [...nodes].reverse().find((group) => group.type === CanvasNodeType.Group && centerX >= group.position.x && centerX <= group.position.x + group.width && centerY >= group.position.y && centerY <= group.position.y + group.height)?.id;
}

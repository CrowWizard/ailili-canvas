import { storageMediaId } from "@/lib/storage-media";
import { CanvasNodeType, type CanvasNodeData } from "../types";
import { isCanvasVideoNode } from "./canvas-edge-rules";

/** Resolve the actual video output, never a composer's preview or source shots. */
export function resolveCanvasVideoAudioSource(node: CanvasNodeData | null | undefined, nodes: readonly CanvasNodeData[]) {
    if (!isCanvasVideoNode(node ?? undefined) || !node) return null;
    const outputId = node.type === CanvasNodeType.VideoCompose ? node.metadata?.composeOutputNodeId : undefined;
    const output = outputId ? nodes.find((item) => item.id === outputId && item.type === CanvasNodeType.Video) : node;
    if (!output) return null;
    const composer = node.type === CanvasNodeType.VideoCompose
        ? node
        : nodes.find((item) => item.type === CanvasNodeType.VideoCompose && item.metadata?.composeOutputNodeId === node.id);
    const storageKey = output.metadata?.storageKey || composer?.metadata?.composeOutputStorageKey;
    const url = output.metadata?.content || "";
    if (!storageKey && !url) return null;
    const id = storageMediaId(storageKey, url);
    return { node: output, storageKey: id ? `server:${id}` : storageKey, url };
}

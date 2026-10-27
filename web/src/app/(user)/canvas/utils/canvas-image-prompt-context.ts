import { CanvasNodeType, type CanvasNodeData, type CanvasNodeMetadata } from "../types";
import type { CanvasResourceReference } from "./canvas-resource-references";
import { isCanvasImageNodeType } from "./canvas-panorama";

export function imagePromptContext(node: CanvasNodeData, connectedNodes: CanvasNodeData[], references: CanvasResourceReference[]) {
    const sources = new Map<string, { id: string; title: string; type: string; text?: string; prompt?: string; fields?: CanvasNodeMetadata["imagePromptDraft"] }>();
    const images = new Map<string, { dataUrl: string; storageKey?: string }>();
    for (const source of connectedNodes) {
        if (source.id === node.id) continue;
        const metadata = source.metadata;
        const isText = source.type === CanvasNodeType.Text;
        if (isText && node.metadata?.excludeUpstreamText) continue;
        const text = isText ? metadata?.content || metadata?.prompt : metadata?.composerContent;
        const prompt = metadata?.prompt;
        const fields = metadata?.imagePromptDraft;
        const isImage = isCanvasImageNodeType(source.type) && Boolean(metadata?.content);
        if (!text?.trim() && !prompt?.trim() && !fields && !isImage) continue;
        sources.set(source.id, { id: source.id, title: source.title, type: source.type, text, prompt: prompt !== text ? prompt : undefined, fields });
        if (isImage) images.set(source.id, { dataUrl: metadata!.content!, storageKey: metadata?.storageKey });
    }
    for (const reference of references) {
        if (!reference.active || reference.nodeId === node.id || sources.has(reference.nodeId) || (reference.kind === "text" && node.metadata?.excludeUpstreamText)) continue;
        const isImage = reference.kind === "image" && Boolean(reference.previewUrl);
        if (!reference.text?.trim() && !isImage) continue;
        sources.set(reference.nodeId, { id: reference.nodeId, title: reference.title, type: reference.kind, text: reference.text });
        if (isImage) images.set(reference.nodeId, { dataUrl: reference.previewUrl! });
    }
    return { sources: [...sources.values()], images: [...images.entries()].map(([id, image]) => ({ id, ...image })) };
}

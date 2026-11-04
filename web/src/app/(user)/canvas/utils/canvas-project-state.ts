import type { CanvasProject } from "../stores/use-canvas-store";
import type { CanvasNodeData, CanvasNodeMetadata } from "../types";

export const NODE_LAYOUT_METADATA_KEYS = ["fontSize", "freeResize", "imageBatchExpanded", "sequenceExpanded"] as const;
export const NODE_RUNTIME_METADATA_KEYS = ["status", "errorDetails", "generationDurationMs", "startedAt", "generationStoppedAt", "progress", "imageTaskId", "imageTaskPhase", "imageTaskConfirmationStartedAt", "imageTaskResultId", "videoTaskId", "videoTaskVideoId", "audioTaskId", "audioTaskResultId", "sequenceStatus", "composeStartedAt"] as const;
const WORKSPACE_FIELDS = ["viewport", "sidePanel", "agentPanel", "backgroundMode", "showImageInfo", "activeChatId", "assistantDraft", "pendingAgentRequest"] as const;
const METADATA_FIELDS = ["title", "cover", "autoTitlePending"] as const;
const nonContentMetadataKeys = [...NODE_LAYOUT_METADATA_KEYS, ...NODE_RUNTIME_METADATA_KEYS] as const;
const nonContentMetadata: Record<string, true> = Object.fromEntries(nonContentMetadataKeys.map((key) => [key, true as const]));
type NullableFields<T> = { [K in keyof T]?: T[K] | null };
export type CanvasNodeLayout = NullableFields<Pick<CanvasNodeData, "position" | "width" | "height"> & Pick<CanvasNodeMetadata, typeof NODE_LAYOUT_METADATA_KEYS[number]>>;
export type CanvasNodeRuntime = NullableFields<Pick<CanvasNodeMetadata, typeof NODE_RUNTIME_METADATA_KEYS[number]>>;
export type CanvasMetadataPatch = NullableFields<Pick<CanvasProject, typeof METADATA_FIELDS[number]>>;
export type CanvasWorkspacePatch = NullableFields<Pick<CanvasProject, typeof WORKSPACE_FIELDS[number]>> & {
    nodeLayouts?: Record<string, CanvasNodeLayout>;
    nodeRuntime?: Record<string, CanvasNodeRuntime>;
};

function equal(a: unknown, b: unknown): boolean {
    if (a === b) return true;
    if (a === null || b === null || typeof a !== "object" || typeof b !== "object") return false;
    if (Array.isArray(a) !== Array.isArray(b)) return false;
    const left = a as Record<string, unknown>;
    const right = b as Record<string, unknown>;
    const keys = Object.keys(left).filter((key) => left[key] !== undefined);
    return keys.length === Object.keys(right).filter((key) => right[key] !== undefined).length && keys.every((key) => Object.hasOwn(right, key) && equal(left[key], right[key]));
}

function semanticNodes(nodes: CanvasNodeData[]) {
    return nodes.map(({ position: _position, width: _width, height: _height, metadata, ...node }) => ({
        ...node,
        metadata: Object.fromEntries(Object.entries(metadata || {}).filter(([key]) => !Object.hasOwn(nonContentMetadata, key))),
    }));
}

export function canvasNodeContentChanged(before: CanvasNodeData | undefined, after: CanvasNodeData | undefined): boolean {
    return !equal(semanticNodes(before ? [before] : []), semanticNodes(after ? [after] : []));
}

export function canvasContentChanged(before: CanvasProject, after: CanvasProject): boolean {
    return !equal(semanticNodes(before.nodes), semanticNodes(after.nodes)) || !equal(before.connections, after.connections) || !equal(before.agentConfig, after.agentConfig);
}

export function canvasMetadataPatch(before: CanvasProject, after: CanvasProject): CanvasMetadataPatch {
    const patch: Record<string, unknown> = {};
    for (const key of METADATA_FIELDS) if (!equal(before[key], after[key])) patch[key] = after[key] ?? null;
    return patch as CanvasMetadataPatch;
}

export function canvasWorkspacePatch(before: CanvasProject, after: CanvasProject): CanvasWorkspacePatch {
    const patch: CanvasWorkspacePatch = {};
    const values = patch as Record<string, unknown>;
    for (const key of WORKSPACE_FIELDS) if (!equal(before[key], after[key])) values[key] = after[key] ?? null;
    const previous = new Map(before.nodes.map((node) => [node.id, node]));
    for (const node of after.nodes) {
        const old = previous.get(node.id);
        if (!old) continue; // New nodes carry their initial workspace in the content creation request.
        const layout: Record<string, unknown> = {};
        const runtime: Record<string, unknown> = {};
        for (const key of ["position", "width", "height"] as const) if (!equal(old[key], node[key])) layout[key] = node[key];
        for (const key of NODE_LAYOUT_METADATA_KEYS) if (!equal(old.metadata?.[key], node.metadata?.[key])) layout[key] = node.metadata?.[key] ?? null;
        for (const key of NODE_RUNTIME_METADATA_KEYS) if (!equal(old.metadata?.[key], node.metadata?.[key])) runtime[key] = node.metadata?.[key] ?? null;
        if (Object.keys(layout).length) (patch.nodeLayouts ||= {})[node.id] = layout as CanvasNodeLayout;
        if (Object.keys(runtime).length) (patch.nodeRuntime ||= {})[node.id] = runtime as CanvasNodeRuntime;
    }
    return patch;
}

export function applyCanvasWorkspace(project: CanvasProject, patch: CanvasWorkspacePatch): CanvasProject {
    const next = { ...project };
    const values = next as unknown as Record<string, unknown>;
    for (const key of WORKSPACE_FIELDS) {
        if (!Object.hasOwn(patch, key)) continue;
        const value = patch[key];
        if (value === null && key !== "activeChatId") delete values[key];
        else values[key] = value;
    }
    if (!patch.nodeLayouts && !patch.nodeRuntime) return next;
    next.nodes = project.nodes.map((node) => {
        const layout = patch.nodeLayouts?.[node.id];
        const runtime = patch.nodeRuntime?.[node.id];
        if (!layout && !runtime) return node;
        const updated = { ...node, metadata: { ...node.metadata } };
        for (const key of ["position", "width", "height"] as const) {
            const value = layout?.[key];
            if (value != null) Object.assign(updated, { [key]: value });
        }
        const metadata = updated.metadata as Record<string, unknown>;
        for (const [fields, keys] of [[layout, NODE_LAYOUT_METADATA_KEYS], [runtime, NODE_RUNTIME_METADATA_KEYS]] as const) {
            for (const key of keys) {
                if (!fields || !Object.hasOwn(fields, key)) continue;
                const value = (fields as Record<string, unknown>)[key];
                if (value == null) delete metadata[key];
                else metadata[key] = value;
            }
        }
        return updated;
    });
    return next;
}

export function mergeCanvasWorkspacePatches(a: CanvasWorkspacePatch, b: CanvasWorkspacePatch): CanvasWorkspacePatch {
    const merged = { ...a, ...b };
    for (const key of ["nodeLayouts", "nodeRuntime"] as const) {
        if (!a[key] && !b[key]) continue;
        const nodes: Record<string, CanvasNodeLayout | CanvasNodeRuntime> = { ...a[key] };
        for (const [id, fields] of Object.entries(b[key] || {})) nodes[id] = { ...nodes[id], ...fields };
        Object.assign(merged, { [key]: nodes });
    }
    return merged;
}

/** Merge independently acknowledged domains; an older transport snapshot must never roll another domain back. */
export function mergeCanvasProjectSnapshots(current: CanvasProject, incoming: CanvasProject): CanvasProject {
    const content = (incoming.flowRevision ?? 0) > (current.flowRevision ?? 0) ? incoming : current;
    const metadata = (incoming.metadataRevision ?? 0) > (current.metadataRevision ?? 0) ? incoming : current;
    const workspace = (incoming.workspaceRevision ?? 0) > (current.workspaceRevision ?? 0) ? incoming : current;
    const workspaceNodes = new Map(workspace.nodes.map((node) => [node.id, node]));
    const next: CanvasProject = { ...content, metadataRevision: metadata.metadataRevision, workspaceRevision: workspace.workspaceRevision, updatedAt: incoming.updatedAt > current.updatedAt ? incoming.updatedAt : current.updatedAt };
    for (const key of METADATA_FIELDS) Object.assign(next, { [key]: metadata[key] });
    for (const key of WORKSPACE_FIELDS) Object.assign(next, { [key]: workspace[key] });
    next.nodes = content.nodes.map((node) => {
        const view = workspaceNodes.get(node.id);
        if (!view) return node;
        const combined = { ...node, position: view.position, width: view.width, height: view.height, metadata: { ...node.metadata } };
        const fields = combined.metadata as Record<string, unknown>;
        for (const key of nonContentMetadataKeys) {
            const value = (view.metadata as Record<string, unknown> | undefined)?.[key];
            if (value === undefined) delete fields[key];
            else fields[key] = value;
        }
        return combined;
    });
    return next;
}

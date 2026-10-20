import type { CanvasNodeData } from "./types";

export type ImageOperationKind = "camera_reframe" | "lighting_edit" | "multi_camera_grid" | "enhance" | "element_edit" | "grid_split";
export type ImageOperationAsset = { storageKey: string; mimeType: string; width: number; height: number };
export type ImageOperationInput = ImageOperationAsset & { role: "reference" | "source_png" | "mask" };
export type ImageCamera = { azimuthDeg: number; elevationDeg: number; fovDeg: number; distance: number; prompt: string };
export type ImageLight = { enabled: boolean; azimuthDeg: number; elevationDeg: number; intensity: number; colorHex: string };
export type ImageLighting = { main: ImageLight; fill: ImageLight; smartPrompt: string };
export type NormalizedPoint = { x: number; y: number };
export type ElementSelection = { kind: "rect"; start: NormalizedPoint; end: NormalizedPoint } | { kind: "stroke"; points: NormalizedPoint[]; width: number; mode?: "paint" | "erase" };
export type ImageElementEdit = { action: "modify" | "move"; selections: ElementSelection[]; label: string; instruction: string; moveTarget: NormalizedPoint | null };
export type ImageSplitParameters = { horizontalLines: number[]; verticalLines: number[]; selectedCells: number[] };
export type ImageOperationParameters =
    | { kind: "camera_reframe"; parameters: ImageCamera }
    | { kind: "lighting_edit"; parameters: ImageLighting }
    | { kind: "multi_camera_grid"; parameters: { presetKey: "multi-camera-9"; presetVersion: 1 } }
    | { kind: "enhance"; parameters: Record<string, never> }
    | { kind: "element_edit"; parameters: ImageElementEdit }
    | { kind: "grid_split"; parameters: ImageSplitParameters };
export type ImageOperationSnapshot = { id?: string; kind: ImageOperationKind; execution: "image-edit" | "local-transform"; sourceNodeId: string; sourceStorageKey: string; parameters: ImageOperationParameters["parameters"] };
export type ImageOperation = {
    id: string; projectId: string; flowId: string; sourceNodeId: string; resultNodeIds: string[];
    kind: ImageOperationKind; execution: "image-edit" | "local-transform";
    spec: { source: ImageOperationAsset; inputs: ImageOperationInput[]; parameters: ImageOperationParameters["parameters"]; model: string; prompt: string };
    taskId: string; status: "queued" | "processing" | "completed" | "failed";
    results: Array<ImageOperationAsset & { url: string; nodeId: string; cellIndex?: number }>;
    errorCode: string; errorMessage: string; retryOfId: string; createdAt: string;
};
export type ImageOperationModel = { model: string; label: string; kinds: ImageOperationKind[]; maxPixels: number; maxEdge: number };
export const MULTI_CAMERA_PRESET = { key: "multi-camera-9", version: 1, label: "多机位九宫格", description: "同一场景的九个不同机位，输出一张 3×3 图片" } as const;

// Copies retain provenance, never control a task belonging to the original node.
export function detachImageOperation(node: CanvasNodeData, nodeIds?: Map<string, string>): CanvasNodeData {
    const operation = node.metadata?.imageOperation;
    if (!operation) return node;
    const pending = node.metadata?.status === "loading";
    return { ...node, metadata: { ...node.metadata, imageOperation: { ...operation, id: undefined, sourceNodeId: nodeIds?.get(operation.sourceNodeId) || operation.sourceNodeId }, imageTaskId: undefined, imageTaskResultId: undefined, status: pending ? "error" : node.metadata?.status, errorDetails: pending ? "副本不接管原图片任务，请重新打开图片工具提交" : node.metadata?.errorDetails } };
}

export function projectImageOperations(nodes: CanvasNodeData[], operations: ImageOperation[]): CanvasNodeData[] {
    const byId = new Map(operations.map((operation) => [operation.id, operation]));
    let changed = false;
    const projected = nodes.map((node) => {
        const id = node.metadata?.imageOperation?.id;
        const operation = id ? byId.get(id) : undefined;
        if (!operation || !operation.resultNodeIds.includes(node.id)) return node;
        const result = operation.results.find((item) => item.nodeId === node.id);
        const status = operation.status === "completed" ? "success" : operation.status === "failed" ? "error" : "loading";
        if (status === "loading" && node.metadata?.status !== "loading") return node;
        const errorDetails = status === "error" ? operation.errorMessage : undefined;
        if (node.metadata?.status === status && node.metadata?.errorDetails === errorDetails && (!result || node.metadata?.storageKey === result.storageKey)) return node;
        changed = true;
        const width = result ? Math.min(420, result.width) : node.width;
        return { ...node, ...(result ? { width, height: width * result.height / result.width } : {}), metadata: { ...node.metadata, status, errorDetails, ...(result ? { content: result.url, storageKey: result.storageKey, mimeType: result.mimeType, naturalWidth: result.width, naturalHeight: result.height, imageTaskResultId: operation.taskId } : {}) } };
    });
    return changed ? projected : nodes;
}

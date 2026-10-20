import { apiDelete, apiGet, apiPost } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";
import { stableStorageMedia } from "@/lib/storage-media";
import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import type { ImageOperation, ImageOperationInput, ImageOperationModel, ImageOperationParameters } from "@/app/(user)/canvas/image-operation";

const base = "/api/v1/canvas/image-operations";
export type ImageOperationResult = { operation: ImageOperation; project: CanvasProject | null };
export type CreateImageOperationInput = ImageOperationParameters & { projectId: string; expectedFlowRevision: number; sourceNodeId: string; sourceStorageKey: string; inputs: ImageOperationInput[]; model: string };
const token = () => useUserStore.getState().requireLogin();
export function listImageOperationModels() { return apiGet<ImageOperationModel[]>(`${base}/models`, undefined, token()); }
export async function listImageOperations(projectId: string) { return stableStorageMedia(await apiGet<ImageOperation[]>(base, { projectId, limit: 200 }, token())); }
export async function getImageOperation(id: string) { return stableStorageMedia(await apiGet<ImageOperation>(`${base}/${encodeURIComponent(id)}`, undefined, token())); }
export async function createImageOperation(input: CreateImageOperationInput) { return stableStorageMedia(await apiPost<ImageOperationResult>(base, input, token())); }
export async function completeLocalImageOperation(id: string, input: { expectedFlowRevision: number; outcome: "completed" | "failed"; results: Array<{ storageKey: string; cellIndex: number }>; errorMessage?: string }) { return stableStorageMedia(await apiPost<ImageOperationResult>(`${base}/${encodeURIComponent(id)}/complete-local`, input, token())); }
export async function retryImageOperation(id: string, expectedFlowRevision: number) { return stableStorageMedia(await apiPost<ImageOperationResult>(`${base}/${encodeURIComponent(id)}/retry`, { expectedFlowRevision }, token())); }
export function deleteImageOperation(id: string) { return apiDelete(`${base}/${encodeURIComponent(id)}`, token()); }

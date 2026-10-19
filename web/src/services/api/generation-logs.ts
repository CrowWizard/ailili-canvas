import { apiDeleteVersioned, apiGetVersioned, apiPostVersioned } from "@/services/api/request";
import { stableStorageMedia } from "@/lib/storage-media";
import { publishBusinessChange } from "@/services/business-events";

export async function fetchVideoGenerationLogs<T>(token: string) {
    return stableStorageMedia(await apiGetVersioned<T[]>("/api/v1/generation-logs/videos", undefined, token));
}

export async function saveVideoGenerationLogs<T>(token: string, logs: T[], revision: number | undefined) {
    const saved = await apiPostVersioned<T[]>("/api/v1/generation-logs/videos", stableStorageMedia({ logs }), token, revision);
    publishBusinessChange("video-history", { revision: saved.revision });
    return saved;
}

export async function deleteVideoGenerationLog(token: string, id: string, revision: number | undefined) {
    const saved = await apiDeleteVersioned<{ deleted: boolean }>(`/api/v1/generation-logs/videos/${encodeURIComponent(id)}`, token, revision);
    publishBusinessChange("video-history", { id, revision: saved.revision, deleted: true });
    return saved;
}

export async function deleteVideoGenerationLogs(token: string, ids: string[], revision: number | undefined) {
    const saved = await apiPostVersioned<{ deleted: boolean }>("/api/v1/generation-logs/videos/delete", { ids }, token, revision);
    publishBusinessChange("video-history", { revision: saved.revision, deleted: true });
    return saved;
}

export async function fetchImageGenerationLogs<T>(token: string) {
    return stableStorageMedia(await apiGetVersioned<T[]>("/api/v1/generation-logs/images", undefined, token));
}

export async function saveImageGenerationLogs<T>(token: string, logs: T[], revision: number | undefined) {
    const saved = await apiPostVersioned<T[]>("/api/v1/generation-logs/images", stableStorageMedia({ logs }), token, revision);
    publishBusinessChange("image-history", { revision: saved.revision });
    return saved;
}

export async function deleteImageGenerationLogs(token: string, ids: string[], revision: number | undefined) {
    const saved = await apiPostVersioned<{ deleted: boolean }>("/api/v1/generation-logs/images/delete", { ids }, token, revision);
    publishBusinessChange("image-history", { revision: saved.revision, deleted: true });
    return saved;
}

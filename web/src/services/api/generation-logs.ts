import { apiDelete, apiGet, apiPost } from "@/services/api/request";
import { stableStorageMedia } from "@/lib/storage-media";
import { publishBusinessChange } from "@/services/business-events";
import { invalidateHistoryCache, readHistoryCache } from "./history-cache";

export async function fetchVideoGenerationLogs<T>(token: string, force = true) {
    const data = await readHistoryCache("videos", token,
        () => apiGet<T[]>("/api/v1/generation-logs/videos", undefined, token), force);
    return { data: stableStorageMedia(data) };
}

export async function saveVideoGenerationLogs<T>(token: string, logs: T[]) {
    const data = await apiPost<T[]>("/api/v1/generation-logs/videos", stableStorageMedia({ logs }), token);
    await invalidateHistoryCache("videos", token);
    publishBusinessChange("video-history", {});
    return { data };
}

export async function deleteVideoGenerationLog(token: string, id: string) {
    const data = await apiDelete<{ deleted: boolean }>(`/api/v1/generation-logs/videos/${encodeURIComponent(id)}`, token);
    await invalidateHistoryCache("videos", token);
    publishBusinessChange("video-history", { id, deleted: true });
    return { data };
}

export async function deleteVideoGenerationLogs(token: string, ids: string[]) {
    const data = await apiPost<{ deleted: boolean }>("/api/v1/generation-logs/videos/delete", { ids }, token);
    await invalidateHistoryCache("videos", token);
    publishBusinessChange("video-history", { deleted: true });
    return { data };
}

export async function fetchImageGenerationLogs<T>(token: string, force = true) {
    const data = await readHistoryCache("images", token,
        () => apiGet<T[]>("/api/v1/generation-logs/images", undefined, token), force);
    return { data: stableStorageMedia(data) };
}

export async function saveImageGenerationLogs<T>(token: string, logs: T[]) {
    const data = await apiPost<T[]>("/api/v1/generation-logs/images", stableStorageMedia({ logs }), token);
    await invalidateHistoryCache("images", token);
    publishBusinessChange("image-history", {});
    return { data };
}

export async function deleteImageGenerationLogs(token: string, ids: string[]) {
    const data = await apiPost<{ deleted: boolean }>("/api/v1/generation-logs/images/delete", { ids }, token);
    await invalidateHistoryCache("images", token);
    publishBusinessChange("image-history", { deleted: true });
    return { data };
}

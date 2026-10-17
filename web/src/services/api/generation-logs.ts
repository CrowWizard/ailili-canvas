import { apiDelete, apiGet, apiPost } from "@/services/api/request";
import { stableStorageMedia } from "@/lib/storage-media";

export async function fetchVideoGenerationLogs<T>(token: string) {
    return stableStorageMedia(await apiGet<T[]>("/api/v1/generation-logs/videos", undefined, token));
}

export async function saveVideoGenerationLogs<T>(token: string, logs: T[]) {
    return apiPost<T[]>("/api/v1/generation-logs/videos", stableStorageMedia({ logs }), token);
}

export async function deleteVideoGenerationLog(token: string, id: string) {
    return apiDelete<{ deleted: boolean }>(`/api/v1/generation-logs/videos/${encodeURIComponent(id)}`, token);
}

export async function deleteVideoGenerationLogs(token: string, ids: string[]) {
    return apiPost<{ deleted: boolean }>("/api/v1/generation-logs/videos/delete", { ids }, token);
}

export async function fetchImageGenerationLogs<T>(token: string) {
    return stableStorageMedia(await apiGet<T[]>("/api/v1/generation-logs/images", undefined, token));
}

export async function saveImageGenerationLogs<T>(token: string, logs: T[]) {
    return apiPost<T[]>("/api/v1/generation-logs/images", stableStorageMedia({ logs }), token);
}

export async function deleteImageGenerationLogs(token: string, ids: string[]) {
    return apiPost<{ deleted: boolean }>("/api/v1/generation-logs/images/delete", { ids }, token);
}



import { apiDelete, apiGet, apiPost } from "@/services/api/request";
import type { UserWebDAVStorageProvider } from "@/services/image-storage";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";

export type RegisteredStorageObject = {
    url: string;
    expiresAt?: string;
    storageKey: string;
    bytes: number;
    mimeType: string;
    thumbnailStatus?: StorageThumbnailStatus;
};

export type StorageObjectInfo = {
    id: string;
    objectKey: string;
    url: string;
    expiresAt: string;
    mimeType: string;
    bytes: number;
    direct: boolean;
};

export type PresignedStorageObject = {
    uploadUrl: string;
    token: string;
};

export type CompletedStorageObject = RegisteredStorageObject;

export type StorageOriginRef = {
    kind: string;
    role?: string;
    storageKey?: string;
    url?: string;
    mimeType?: string;
    title?: string;
    content?: string;
};

export type StorageFileItem = {
    id: string;
    url: string;
    mimeType: string;
    bytes: number;
    refType?: string;
    refId?: string;
    prompt?: string;
    projectId?: string;
    projectTitle?: string;
    title?: string;
    width?: number;
    height?: number;
    settings?: Record<string, unknown>;
    references?: StorageOriginRef[];
};

export type StorageUsageBucket = {
    bytes: number;
    objectCount: number;
    files?: StorageFileItem[];
};

export type StorageProjectUsage = {
    id: string;
    referencedBytes: number;
    exclusiveBytes: number;
    objectCount: number;
    referencedFiles?: StorageFileItem[];
    exclusiveFiles?: StorageFileItem[];
};

export type StorageUsage = {
    usedBytes: number;
    objectCount: number;
    projects: StorageProjectUsage[];
    canvas: StorageUsageBucket;
    assets: StorageUsageBucket;
    images: StorageUsageBucket;
    videos: StorageUsageBucket;
    orphans: StorageUsageBucket;
};

export type StorageCleanupResult = {
    deletedCount: number;
    deletedBytes: number;
};

export function getStorageObjectInfo(id: string) {
    return apiGet<StorageObjectInfo>(`/api/files/${encodeURIComponent(id)}`);
}

export type StorageMediaAccess = { url: string; expiresAt: string };

export type StorageThumbnailStatus = "pending" | "running" | "ready" | "failed";
export type StorageMediaBatch<T> = { items: Record<string, T>; errors: Record<string, { status: number; msg: string }> };

export function getStorageObjectAccessBatch(ids: string[]) {
    return apiPost<StorageMediaBatch<StorageMediaAccess>>("/api/files/access", { ids }, undefined, { timeout: REQUEST_TIMEOUT_MS.read });
}

export function getStorageThumbnailStatuses(ids: string[]) {
    return apiPost<StorageMediaBatch<{ status: StorageThumbnailStatus }>>("/api/files/thumbnails/status", { ids }, undefined, { timeout: REQUEST_TIMEOUT_MS.read });
}

export function getStorageObjectAccess(id: string, purpose: "browser" | "upstream" = "browser") {
    return apiGet<StorageMediaAccess>(`/api/files/${encodeURIComponent(id)}/access`, { purpose });
}

export function registerDirectStorageObject(token: string, payload: { provider: UserWebDAVStorageProvider; objectKey: string; mimeType: string; bytes: number }) {
    return apiPost<RegisteredStorageObject>("/api/v1/files/direct", payload, token);
}

export function presignStorageObject(token: string, payload: { filename: string; mimeType: string; bytes: number; kind: "image" | "video" | "audio" | "file" }) {
    return apiPost<PresignedStorageObject>("/api/v1/files/presign", payload, token);
}

export function completeStorageObject(token: string, payload: { token: string }) {
    return apiPost<CompletedStorageObject>("/api/v1/files/complete", payload, token, { timeout: REQUEST_TIMEOUT_MS.upload });
}

export function deleteDirectStorageObjectRecord(token: string, id: string) {
    return apiDelete<boolean>(`/api/v1/files/${encodeURIComponent(id)}/record`, token);
}

export function getStorageUsage(token: string) {
    return apiGet<StorageUsage>("/api/v1/storage/usage", undefined, token);
}

export function cleanupStorageOrphans(token: string) {
    return apiPost<StorageCleanupResult>("/api/v1/storage/cleanup", {}, token);
}

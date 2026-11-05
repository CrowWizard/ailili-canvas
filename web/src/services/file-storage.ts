"use client";

import { nanoid } from "nanoid";

import { createUserScopedLocalForage } from "@/lib/user-scoped-storage";
import { apiGet, authenticatedFetch } from "@/services/api/request";
import { canUseGlobalStorage, getProxyUrl, loadUserStorageProvider, toProviderPayload, uploadServerStorageObject, type StorageConfig } from "@/services/image-storage";
import { clearMediaAccessCache, fetchStorageMedia, resolveStorageMediaUrl, type MediaAccessOptions } from "@/services/media-access";
import { stableStorageMedia, stableStorageMediaUrl, storageMediaId } from "@/lib/storage-media";
import { useUserStore } from "@/stores/use-user-store";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";
import type { StorageThumbnailStatus } from "@/services/api/storage";

export type UploadedFile = { url: string; expiresAt?: string; storageKey: string; bytes: number; mimeType: string; width?: number; height?: number; durationMs?: number; thumbnailStatus?: StorageThumbnailStatus };

const store = createUserScopedLocalForage("media_files");
const objectUrls = new Map<string, string>();
let storageConfigPromise: Promise<StorageConfig> | null = null;

export async function uploadMediaFile(input: string | Blob, prefix = "file"): Promise<UploadedFile> {
    const blob = typeof input === "string" ? await (await fetchStorageMedia(input)).blob() : input;
    return uploadMediaBlobToServer(blob, `${prefix}-${nanoid()}`);
}

export async function uploadAssetMediaFile(file: File, prefix = "asset-media"): Promise<UploadedFile> {
    return uploadMediaBlobToServer(file, file.name || `${prefix}-${nanoid()}`);
}

export async function downloadRemoteMedia(url: string) {
    const response = await fetchStorageMedia(getProxyUrl(url));
    if (!response.ok) throw new Error(`媒体下载失败：${response.status}`);
    const blob = await response.blob();
    if (blob.type.includes("json") || blob.type.startsWith("text/")) {
        const text = await blob.text().catch(() => "");
        let message = "";
        try {
            const payload = JSON.parse(text) as { msg?: string; message?: string };
            message = payload.msg || payload.message || "";
        } catch {
            message = text;
        }
        throw new Error(message || "媒体下载失败");
    }
    return blob;
}

export async function uploadRemoteMediaToServer(url: string, filename: string): Promise<UploadedFile> {
    const blob = normalizeRemoteMediaBlob(await downloadRemoteMedia(url), filename);
    return uploadMediaBlobToServer(blob, filename);
}

export async function uploadMediaBlobToServer(blob: Blob, filename: string): Promise<UploadedFile> {
    useUserStore.getState().requireLogin();
    const config = await loadStorageConfig().catch(() => null);
    if (!config || !canUseGlobalStorage(config)) throw new Error("服务端对象存储未启用");
    const kind = blob.type.startsWith("image/") ? "image" : blob.type.startsWith("video/") ? "video" : blob.type.startsWith("audio/") ? "audio" : "file";
    const uploaded = await uploadServerStorageObject(blob, filename, kind);
    const meta = uploaded.mimeType.startsWith("video/") ? await readVideoMetaFromBlob(blob) : {};
    return { ...uploaded, bytes: uploaded.bytes || blob.size, mimeType: uploaded.mimeType || blob.type || "application/octet-stream", ...meta };
}

async function loadStorageConfig() {
    storageConfigPromise ||= apiGet<StorageConfig>("/api/storage/config");
    return storageConfigPromise;
}

export function clearStorageConfigCache() {
    storageConfigPromise = null;
}
export function clearFileStorageCache() {
    objectUrls.forEach((url) => URL.revokeObjectURL(url));
    objectUrls.clear();
    clearMediaAccessCache();
}

export async function uploadMediaBlob(blob: Blob, filename: string): Promise<UploadedFile> {
    return uploadMediaBlobToServer(blob, filename);
}

export async function uploadReferenceMedia(blob: Blob, filename: string): Promise<UploadedFile> {
    const token = useUserStore.getState().requireLogin();
    const mimeType = blob.type || "application/octet-stream";
    const headers = { "Content-Type": "application/json", Authorization: `Bearer ${token}` };
    const presignResponse = await authenticatedFetch("/api/v1/media/references/presign", { method: "POST", headers, body: JSON.stringify({ filename, mimeType, bytes: blob.size }) });
    const presignPayload = (await presignResponse.json().catch(() => null)) as { code?: number; msg?: string; data?: { uploadUrl: string; token: string } } | null;
    if (!presignResponse.ok || presignPayload?.code !== 0 || !presignPayload.data) throw new Error(presignPayload?.msg || "获取参考素材上传地址失败");
    const uploadResponse = await authenticatedFetch(presignPayload.data.uploadUrl, { method: "PUT", headers: { "Content-Type": mimeType }, body: blob }, REQUEST_TIMEOUT_MS.upload);
    if (!uploadResponse.ok) throw new Error("参考素材上传失败");
    const completeResponse = await authenticatedFetch("/api/v1/media/references/complete", { method: "POST", headers, body: JSON.stringify({ token: presignPayload.data.token }) }, REQUEST_TIMEOUT_MS.upload);
    const completePayload = (await completeResponse.json().catch(() => null)) as { code?: number; msg?: string; data?: UploadedFile } | null;
    if (!completeResponse.ok || completePayload?.code !== 0 || !completePayload.data) throw new Error(completePayload?.msg || "参考素材登记失败");
    return stableStorageMedia(completePayload.data);
}

export async function resolveMediaUrl(storageKey?: string, fallback = "", options: MediaAccessOptions = {}) {
    if (storageMediaId(storageKey, fallback)) {
        return resolveStorageMediaUrl(storageKey, fallback, options);
    }
    if (!storageKey) return fallback;
    const cached = objectUrls.get(storageKey);
    if (cached) return cached;
    const blob = await store.getItem<Blob>(storageKey).catch(() => null);
    if (blob) {
        const url = URL.createObjectURL(blob);
        objectUrls.set(storageKey, url);
        return url;
    }
    if (storageKey.startsWith("server:webdav:")) {
        const provider = loadUserStorageProvider();
        if (provider?.type !== "webdav") return fallback;
        const direct = await import("@/services/webdav-direct-storage");
        return direct.directWebDAVMediaUrl(provider, direct.directWebDAVObjectKey(storageKey));
    }
    return fallback;
}

export async function resolveMediaSource(storageKey?: string, fallback = "") {
    if (storageMediaId(storageKey, fallback) && useUserStore.getState().token) return stableStorageMediaUrl(storageKey, fallback);
    return resolveMediaUrl(storageKey, fallback);
}

export async function getMediaBlob(storageKey: string) {
    if (storageMediaId(storageKey)) {
        const response = await fetchStorageMedia(await resolveMediaUrl(storageKey));
        if (!response.ok) throw new Error(`读取媒体失败：${response.status}`);
        return response.blob();
    }
    return store.getItem<Blob>(storageKey);
}

export async function setMediaBlob(storageKey: string, blob: Blob) {
    await store.setItem(storageKey, blob);
    const url = URL.createObjectURL(blob);
    objectUrls.set(storageKey, url);
    return url;
}

async function deleteServerMedia(storageKey: string) {
    const id = storageKey.slice("server:".length);
    if (!id) return;
    const token = useUserStore.getState().requireLogin();
    const provider = loadUserStorageProvider();
    if (storageKey.startsWith("server:webdav:") && provider?.type !== "webdav") return;
    if (provider?.type === "webdav") {
        const direct = await import("@/services/webdav-direct-storage");
        if (await direct.deletePersistedDirectWebDAV(provider, storageKey)) {
            const url = objectUrls.get(storageKey);
            if (url) URL.revokeObjectURL(url);
            objectUrls.delete(storageKey);
            await store.removeItem(storageKey);
            return;
        }
    }
    const response = await authenticatedFetch(`/api/v1/files/${encodeURIComponent(id)}`, {
        method: "DELETE",
        headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}` },
        body: JSON.stringify(provider ? { provider: toProviderPayload(provider) } : {}),
    });
    const payload = (await response.json().catch(() => null)) as { code?: number; msg?: string } | null;
    if (!response.ok || payload?.code !== 0) throw new Error(payload?.msg || "删除服务端视频失败");
}

export async function deleteStoredMedia(keys: Iterable<string>) {
    const { useAssetStore } = await import("@/stores/use-asset-store");
    const assetKeys = new Set(
        useAssetStore
            .getState()
            .assets.map((a) => (a.kind === "video" || a.kind === "audio" ? a.data.storageKey : null))
            .filter((k): k is string => Boolean(k)),
    );
    await Promise.all(
        Array.from(new Set(keys)).map(async (key) => {
            if (assetKeys.has(key)) return;
            if (key.startsWith("server:")) {
                await deleteServerMedia(key);
                return;
            }
            const url = objectUrls.get(key);
            if (url) URL.revokeObjectURL(url);
            objectUrls.delete(key);
            await store.removeItem(key);
        }),
    );
}

export async function cleanupUnusedMedia(usedData: unknown) {
    const usedKeys = collectMediaStorageKeys(usedData);
    const unused: string[] = [];
    await store.iterate((_value, key) => {
        if (!usedKeys.has(key)) unused.push(key);
    });
    await Promise.all(unused.map((key) => store.removeItem(key)));
}

export function collectMediaStorageKeys(value: unknown, keys = new Set<string>()) {
    if (!value || typeof value !== "object") return keys;
    if ("storageKey" in value && typeof value.storageKey === "string" && value.storageKey.includes(":")) keys.add(value.storageKey);
    for (const name of ["subtitleStorageKey", "downloadStorageKey"] as const) {
        const key = (value as Record<string, unknown>)[name];
        if (typeof key === "string" && key.includes(":")) keys.add(key);
    }
    Object.values(value).forEach((item) => (Array.isArray(item) ? item.forEach((child) => collectMediaStorageKeys(child, keys)) : collectMediaStorageKeys(item, keys)));
    return keys;
}

function readVideoMetaFromBlob(blob: Blob) {
    const url = URL.createObjectURL(blob);
    return readVideoMeta(url).finally(() => URL.revokeObjectURL(url));
}

function readVideoMeta(url: string) {
    return new Promise<{ width: number; height: number; durationMs: number }>((resolve) => {
        const video = document.createElement("video");
        video.preload = "metadata";
        const done = () => resolve({ width: video.videoWidth || 1280, height: video.videoHeight || 720, durationMs: Number.isFinite(video.duration) ? Math.round(video.duration * 1000) : 0 });
        video.onloadedmetadata = done;
        video.onerror = done;
        video.src = url;
    });
}

function normalizeRemoteMediaBlob(blob: Blob, filename: string) {
    if (blob.type.startsWith("video/") || blob.type.startsWith("audio/")) return blob;
    const extension = filename.toLowerCase().split(".").pop();
    const mimeType =
        extension === "webm" ? "video/webm" : extension === "mov" ? "video/quicktime" : extension === "mkv" ? "video/x-matroska" : extension === "mp3" ? "audio/mpeg" : extension === "wav" ? "audio/wav" : extension === "ogg" ? "audio/ogg" : "video/mp4";
    return new Blob([blob], { type: mimeType });
}

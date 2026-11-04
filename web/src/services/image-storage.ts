"use client";

import { nanoid } from "nanoid";
import { readImageMeta } from "@/lib/image-utils";
import { createUserScopedLocalForage, getUserStorageKey } from "@/lib/user-scoped-storage";

import { apiGet, authenticatedFetch } from "@/services/api/request";
import { completeStorageObject, presignStorageObject, type CompletedStorageObject } from "@/services/api/storage";
import { cacheMediaAccess, clearMediaAccessCache, fetchStorageMedia, resolveStorageMediaUrl, type MediaAccessOptions } from "@/services/media-access";
import { stableStorageMediaUrl, storageMediaId } from "@/lib/storage-media";
import { useUserStore } from "@/stores/use-user-store";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";
import type { StorageThumbnailStatus } from "@/services/api/storage";

export type UploadedImage = {
    url: string;
    expiresAt?: string;
    storageKey: string;
    width: number;
    height: number;
    bytes: number;
    mimeType: string;
    thumbnailStatus?: StorageThumbnailStatus;
};

type UserStorageProviderBase = {
    enabled: boolean;
    name: string;
    endpoint: string;
};

export type UserS3StorageProvider = UserStorageProviderBase & {
    type: "s3";
    region: string;
    bucket: string;
    accessKeyId: string;
    secretAccessKey: string;
    publicBaseUrl: string;
    pathPrefix: string;
};

export type UserWebDAVStorageProvider = UserStorageProviderBase & {
    type: "webdav";
    pathPrefix: string;
    username: string;
    password: string;
};

export type UserStorageProvider = UserS3StorageProvider | UserWebDAVStorageProvider;

export type StorageConfig = {
    mode: string;
    allowUserProvider: boolean;
    allowUserGlobalProvider: boolean;
    videoReferenceInputMode: "url" | "data_url";
};

const store = createUserScopedLocalForage("image_files");
const objectUrls = new Map<string, string>();
export const USER_STORAGE_PROVIDER_KEY = "infinite-canvas:user_storage_provider";
export const USER_WEBDAV_STORAGE_PROVIDER_KEY = "infinite-canvas:user_webdav_storage_provider";
let storageConfigPromise: Promise<StorageConfig> | null = null;

export function canUseGlobalStorage(config: StorageConfig) {
    const user = useUserStore.getState().user;
    return config.mode === "server_sqlite_s3" && Boolean(user && user.role !== "guest" && (user.role === "admin" || config.allowUserGlobalProvider));
}

function isLocalNetworkHost(hostname: string) {
    const host = hostname.toLowerCase().replace(/^\[|\]$/g, "");
    if (host === "localhost" || host.endsWith(".localhost") || host.endsWith(".local") || host === "host.docker.internal" || host === "::1") {
        return true;
    }
    if (host.includes(":") && (host.startsWith("fc") || host.startsWith("fd") || /^fe[89ab]/.test(host))) {
        return true;
    }
    const parts = host.split(".").map(Number);
    if (parts.length !== 4 || parts.some((part) => !Number.isInteger(part) || part < 0 || part > 255)) {
        return false;
    }
    const [a, b] = parts;
    return a === 10 || a === 127 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254);
}

export function isPublicImageUrl(value?: string) {
    if (!value || value.startsWith("blob:") || value.startsWith("data:")) return false;
    try {
        const url = new URL(value);
        return (url.protocol === "http:" || url.protocol === "https:") && !isLocalNetworkHost(url.hostname);
    } catch {
        return false;
    }
}

export function getProxyUrl(url: string): string {
    if (!url.startsWith("http://") && !url.startsWith("https://")) {
        return url;
    }
    try {
        const parsed = new URL(url);
        if (isLocalNetworkHost(parsed.hostname) || (typeof window !== "undefined" && parsed.host === window.location.host)) {
            return url;
        }
    } catch {
        return url;
    }
    return `/api/proxy-image?url=${encodeURIComponent(url)}`;
}

export async function uploadImage(input: string | Blob): Promise<UploadedImage> {
    useUserStore.getState().requireLogin();
    const url = typeof input === "string" ? getProxyUrl(input) : input;
    let blob: Blob;
    if (typeof url === "string") {
        const response = await fetchStorageMedia(url);
        if (!response.ok) {
            const payload = (await response.json().catch(() => null)) as { msg?: string } | null;
            throw new Error(payload?.msg || `代理图片拉取失败：${response.status}`);
        }
        const contentType = response.headers.get("content-type") || "";
        if (contentType.includes("application/json")) {
            const payload = (await response.json().catch(() => null)) as { msg?: string } | null;
            throw new Error(payload?.msg || "代理图片下载失败");
        }
        blob = await response.blob();
    } else {
        blob = url;
    }
    const serverUpload = await maybeUploadImageToServer(blob);
    if (!serverUpload) throw new Error("服务端图片存储未启用");
    return serverUpload;
}

export async function uploadRemoteImageToServer(url: string, filename: string): Promise<UploadedImage> {
    useUserStore.getState().requireLogin();
    const response = await fetchStorageMedia(getProxyUrl(url));
    if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { msg?: string } | null;
        throw new Error(payload?.msg || "代理图片拉取失败：" + response.status);
    }
    const blob = await response.blob();
    const config = await loadStorageConfig();
    if (!canUseGlobalStorage(config)) throw new Error("服务端对象存储未启用");
    const uploaded = await uploadServerStorageObject(blob, filename || "image-" + nanoid() + "." + imageExtension(blob.type), "image");
    const meta = await readImageMeta(await resolveImageUrl(uploaded.storageKey, uploaded.url));
    return { ...uploaded, width: meta.width, height: meta.height, mimeType: uploaded.mimeType || blob.type || "image/png", bytes: uploaded.bytes || blob.size };
}

export function clearStorageConfigCache() {
    storageConfigPromise = null;
}
export function clearImageStorageCache() {
    objectUrls.forEach((url) => URL.revokeObjectURL(url));
    objectUrls.clear();
    clearMediaAccessCache();
}

export async function resolveImageUrl(storageKey?: string, fallback = "", options: MediaAccessOptions = {}) {
    if (storageMediaId(storageKey, fallback)) {
        return resolveStorageMediaUrl(storageKey, fallback, options);
    }
    if (!storageKey) return fallback;
    if (storageKey.startsWith("server:webdav:")) {
        const localUrl = await resolveLocalImageUrl(storageKey).catch(() => "");
        if (localUrl) return localUrl;
        const provider = loadUserStorageProvider();
        if (provider?.type !== "webdav") return fallback;
        const direct = await import("@/services/webdav-direct-storage");
        const blob = await direct.readDirectWebDAV(provider, direct.directWebDAVObjectKey(storageKey));
        return setImageBlob(storageKey, blob);
    }
    return (await resolveLocalImageUrl(storageKey)) || fallback;
}

export async function resolveImageSource(storageKey?: string, fallback = "") {
    if (storageMediaId(storageKey, fallback) && useUserStore.getState().token) return stableStorageMediaUrl(storageKey, fallback);
    return resolveImageUrl(storageKey, fallback);
}

async function resolveLocalImageUrl(storageKey: string) {
    const cached = objectUrls.get(storageKey);
    if (cached) return cached;
    const blob = await store.getItem<Blob>(storageKey);
    if (!blob) return "";
    const url = URL.createObjectURL(blob);
    objectUrls.set(storageKey, url);
    return url;
}

async function maybeUploadImageToServer(blob: Blob): Promise<UploadedImage | null> {
    const config = await loadStorageConfig().catch(() => null);
    const canUseGlobalProvider = config ? canUseGlobalStorage(config) : false;
    if (!config || !canUseGlobalProvider) throw new Error("服务端图片存储未启用");
    const uploaded = await uploadServerStorageObject(blob, `image-${nanoid()}.${imageExtension(blob.type)}`, "image");
    const meta = await readImageMeta(await resolveImageUrl(uploaded.storageKey, uploaded.url));
    return { ...uploaded, width: meta.width, height: meta.height, mimeType: uploaded.mimeType || blob.type || "image/png", bytes: uploaded.bytes || blob.size };
}

async function uploadWebDAVImageDirect(blob: Blob, filename: string, provider: UserWebDAVStorageProvider): Promise<UploadedImage | null> {
    const direct = await import("@/services/webdav-direct-storage");
    const uploaded = await direct.persistDirectWebDAV(provider, blob, filename);
    return uploaded ? cacheAnonymousImage({ ...uploaded, width: 0, height: 0 }, blob) : null;
}

async function cacheAnonymousImage(uploaded: UploadedImage, blob: Blob) {
    await store.setItem(uploaded.storageKey, blob);
    const url = URL.createObjectURL(blob);
    objectUrls.set(uploaded.storageKey, url);
    const meta = await readImageMeta(url);
    return { ...uploaded, url, width: uploaded.width || meta.width, height: uploaded.height || meta.height, mimeType: uploaded.mimeType || blob.type || meta.mimeType, bytes: uploaded.bytes || blob.size };
}

export async function loadStorageConfig() {
    storageConfigPromise ||= apiGet<StorageConfig>("/api/storage/config");
    return storageConfigPromise;
}

export async function uploadServerStorageObject(blob: Blob, filename: string, kind: "image" | "video" | "audio" | "file"): Promise<CompletedStorageObject> {
    const token = useUserStore.getState().requireLogin();
    const mimeType = blob.type.trim();
    if (!mimeType) throw new Error("文件缺少 MIME 类型，无法上传");
    const presigned = await presignStorageObject(token, { filename, mimeType, bytes: blob.size, kind });
    let response: Response;
    try {
        response = await authenticatedFetch(presigned.uploadUrl, { method: "PUT", headers: { "Content-Type": mimeType }, body: blob }, REQUEST_TIMEOUT_MS.upload);
    } catch (error) {
        console.error("对象存储直传失败", error);
        throw new Error(error instanceof Error ? `对象存储直传失败：${error.message}` : "对象存储直传失败");
    }
    if (!response.ok) throw new Error(`对象存储直传失败：${response.status}`);
    const uploaded = await completeStorageObject(token, { token: presigned.token });
    if (uploaded.expiresAt) await cacheMediaAccess(uploaded.storageKey, { url: uploaded.url, expiresAt: uploaded.expiresAt });
    return { ...uploaded, url: stableStorageMediaUrl(uploaded.storageKey, uploaded.url) };
}

function imageExtension(mimeType: string) {
    if (mimeType === "image/jpeg") return "jpg";
    if (mimeType === "image/webp") return "webp";
    return "png";
}

export async function getImageBlob(storageKey: string) {
    const id = storageMediaId(storageKey);
    if (id) {
        const response = await fetchStorageMedia(await resolveStorageMediaUrl(storageKey));
        if (!response.ok) throw new Error(`读取图片失败：${response.status}`);
        return response.blob();
    }
    return store.getItem<Blob>(storageKey);
}

export async function setImageBlob(storageKey: string, blob: Blob) {
    await store.setItem(storageKey, blob);
    const url = URL.createObjectURL(blob);
    objectUrls.set(storageKey, url);
    return url;
}

export async function imageToDataUrl(image: { url?: string; dataUrl?: string; storageKey?: string }, signal?: AbortSignal) {
    signal?.throwIfAborted();
    const url = await resolveImageUrl(image.storageKey, image.url || image.dataUrl || "");
    signal?.throwIfAborted();
    if (!url || url.startsWith("data:")) return url;
    const response = await fetchStorageMedia(getProxyUrl(url), { signal });
    if (!response.ok) throw new Error(`读取参考图失败：${response.status}`);
    const blob = await response.blob();
    signal?.throwIfAborted();
    return blobToDataUrl(blob, signal);
}

export async function resolveImageReferenceInput(reference: { url?: string; dataUrl?: string; storageKey?: string }, mode: "url" | "data_url", options?: { forceDataUrl?: boolean; signal?: AbortSignal }) {
    options?.signal?.throwIfAborted();
    if (options?.forceDataUrl || mode === "data_url") return imageToDataUrl(reference, options?.signal);
    const source = reference.url || reference.dataUrl || "";
    if (storageMediaId(reference.storageKey, source)) return resolveStorageMediaUrl(reference.storageKey, source, { purpose: "upstream" });
    const resolvedUrl = reference.storageKey ? await resolveImageUrl(reference.storageKey, "") : "";
    options?.signal?.throwIfAborted();
    for (const url of [resolvedUrl, reference.url, reference.dataUrl]) {
        if (isPublicImageUrl(url)) return url;
    }
    return imageToDataUrl({ ...reference, url: resolvedUrl || reference.url }, options?.signal);
}


export async function deleteStoredImages(keys: Iterable<string>) {
    const { useAssetStore } = await import("@/stores/use-asset-store");
    const assetKeys = new Set(
        useAssetStore
            .getState()
            .assets.map((a) => (a.kind !== "text" ? a.data.storageKey : null))
            .filter((k): k is string => Boolean(k)),
    );
    await Promise.all(
        Array.from(new Set(keys)).map(async (key) => {
            if (assetKeys.has(key)) return;
            if (key.startsWith("server:")) {
                await deleteServerImage(key);
                return;
            }
            const url = objectUrls.get(key);
            if (url) URL.revokeObjectURL(url);
            objectUrls.delete(key);
            await store.removeItem(key);
        }),
    );
}

export async function cleanupUnusedImages(usedData: unknown) {
    const usedKeys = collectImageStorageKeys(usedData);
    const unused: string[] = [];
    await store.iterate((_value, key) => {
        if (!usedKeys.has(key)) unused.push(key);
    });
    await deleteStoredImages(unused);
}

export function collectImageStorageKeys(value: unknown, keys = new Set<string>()) {
    if (typeof value === "string") {
        if (value.startsWith("image:") || value.startsWith("server:")) keys.add(value);
        return keys;
    }
    if (!value || typeof value !== "object") return keys;
    if ("storageKey" in value && typeof value.storageKey === "string" && (value.storageKey.startsWith("image:") || value.storageKey.startsWith("server:"))) keys.add(value.storageKey);
    Object.values(value).forEach((item) => (Array.isArray(item) ? item.forEach((child) => collectImageStorageKeys(child, keys)) : collectImageStorageKeys(item, keys)));
    return keys;
}

export function defaultUserStorageProvider(): UserS3StorageProvider {
    return {
        enabled: false,
        name: "我的 R2",
        type: "s3",
        endpoint: "",
        region: "auto",
        bucket: "",
        accessKeyId: "",
        secretAccessKey: "",
        publicBaseUrl: "",
        pathPrefix: "canvas",
    };
}

export function defaultUserWebDAVStorageProvider(): UserWebDAVStorageProvider {
    return {
        enabled: false,
        name: "我的 WebDAV",
        type: "webdav",
        endpoint: "",
        pathPrefix: "canvas",
        username: "",
        password: "",
    };
}

export function loadUserS3StorageProvider() {
    const key = getUserStorageKey(USER_STORAGE_PROVIDER_KEY);
    if (typeof window === "undefined" || !key) return null;
    try {
        const parsed = JSON.parse(window.localStorage.getItem(key) || "null") as UserS3StorageProvider | null;
        return parsed ? { ...defaultUserStorageProvider(), ...parsed, type: "s3" as const } : null;
    } catch {
        return null;
    }
}

export function loadUserWebDAVStorageProvider() {
    const key = getUserStorageKey(USER_WEBDAV_STORAGE_PROVIDER_KEY);
    if (typeof window === "undefined" || !key) return null;
    try {
        const parsed = JSON.parse(window.localStorage.getItem(key) || "null") as UserWebDAVStorageProvider | null;
        return parsed ? { ...defaultUserWebDAVStorageProvider(), ...parsed, type: "webdav" as const } : null;
    } catch {
        return null;
    }
}

export function loadUserStorageProvider(): UserStorageProvider | null {
    const s3 = loadUserS3StorageProvider();
    const webdav = loadUserWebDAVStorageProvider();
    if (s3?.enabled && webdav?.enabled) return null;
    if (s3?.enabled && validS3Provider(s3)) return s3;
    if (webdav?.enabled && validWebDAVProvider(webdav)) return webdav;
    return null;
}

export function saveUserStorageProvider(provider: UserS3StorageProvider) {
    const key = getUserStorageKey(USER_STORAGE_PROVIDER_KEY);
    if (!key) throw new Error("请先登录");
    window.localStorage.setItem(key, JSON.stringify({ ...defaultUserStorageProvider(), ...provider, type: "s3" }));
}

export function saveUserWebDAVStorageProvider(provider: UserWebDAVStorageProvider) {
    const key = getUserStorageKey(USER_WEBDAV_STORAGE_PROVIDER_KEY);
    if (!key) throw new Error("请先登录");
    window.localStorage.setItem(key, JSON.stringify({ ...defaultUserWebDAVStorageProvider(), ...provider, type: "webdav" }));
}

function validS3Provider(provider: UserS3StorageProvider) {
    return Boolean(provider.endpoint && provider.bucket && provider.accessKeyId && provider.secretAccessKey);
}

function validWebDAVProvider(provider: UserWebDAVStorageProvider) {
    return Boolean(provider.endpoint && provider.username && provider.password);
}

export function toProviderPayload(provider: UserStorageProvider) {
    if (provider.type === "webdav") {
        return {
            enabled: provider.enabled,
            name: provider.name,
            type: "webdav" as const,
            endpoint: provider.endpoint,
            pathPrefix: provider.pathPrefix,
            username: provider.username,
            password: provider.password,
        };
    }
    return {
        enabled: provider.enabled,
        name: provider.name,
        type: "s3" as const,
        endpoint: provider.endpoint,
        region: provider.region || "auto",
        bucket: provider.bucket,
        accessKeyId: provider.accessKeyId,
        secretAccessKey: provider.secretAccessKey,
        publicBaseUrl: provider.publicBaseUrl,
        pathPrefix: provider.pathPrefix,
    };
}

async function deleteServerImage(storageKey: string) {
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
    if (!response.ok || payload?.code !== 0) throw new Error(payload?.msg || "删除服务端图片失败");
}

function blobToDataUrl(blob: Blob, signal?: AbortSignal) {
    return new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        const cleanup = () => signal?.removeEventListener("abort", abort);
        const abort = () => { reader.abort(); cleanup(); reject(signal?.reason); };
        reader.onload = () => { cleanup(); resolve(String(reader.result || "")); };
        reader.onerror = () => { cleanup(); reject(new Error("读取图片失败")); };
        reader.onabort = () => { cleanup(); reject(signal?.reason || new DOMException("Aborted", "AbortError")); };
        if (signal?.aborted) { abort(); return; }
        signal?.addEventListener("abort", abort, { once: true });
        reader.readAsDataURL(blob);
    });
}

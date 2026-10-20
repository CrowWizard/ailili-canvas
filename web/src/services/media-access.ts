"use client";

import { StaleSessionError } from "@/lib/auth-required";
import { rememberStorageMediaOrigin, storageMediaId, storageMediaThumbnailUrl } from "@/lib/storage-media";
import type { StorageImageSize } from "@/lib/storage-media";
import { getUserLocalForage } from "@/lib/user-scoped-storage";
import { getStorageObjectAccess, getStorageObjectAccessBatch, getStorageThumbnailStatuses } from "@/services/api/storage";
import type { StorageMediaAccess, StorageThumbnailStatus } from "@/services/api/storage";
import { ApiRequestError, authenticatedFetch } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";

export type MediaAccessOptions = { force?: boolean; purpose?: "browser" | "upstream" };
const BATCH_LIMIT = 100;
const BATCH_DELAY_MS = 10;
const ACCESS_MAX_DELAY_MS = 50;
const STATUS_INTERVAL_MS = 2_000;
const accesses = new Map<string, StorageMediaAccess>();
const pending = new Map<string, Promise<StorageMediaAccess>>();
const renewals = new Set<string>();
let generation = 0;

type BatchWork = { version: number; run: () => Promise<void>; reject: (error: unknown) => void };
const batchWork: BatchWork[] = [];
let activeRequests = 0;

// Ticket issuance and status reads share two HTTP slots, including large canvases.
function drainBatchWork() {
    while (activeRequests < 2 && batchWork.length) {
        const work = batchWork.shift()!;
        if (work.version !== generation) { work.reject(new StaleSessionError()); continue; }
        activeRequests += 1;
        void work.run().catch(work.reject).finally(() => { activeRequests -= 1; drainBatchWork(); });
    }
}

function enqueueBatchWork(work: BatchWork) {
    batchWork.push(work);
    drainBatchWork();
}

type AccessWaiter = { resolve: (access: StorageMediaAccess) => void; reject: (error: unknown) => void };
const accessQueue = new Map<string, AccessWaiter>();
let accessTimer: number | undefined;
let accessFlushDeadline = 0;
let browserCacheReads = 0;

function flushAccessQueue() {
    accessTimer = undefined;
    const entries = [...accessQueue];
    // IndexedDB reads can finish in different turns. Dispatch full batches while
    // they settle, but retain the tail so neighboring misses do not fragment it.
    const count = browserCacheReads && Date.now() < accessFlushDeadline ? Math.floor(entries.length / BATCH_LIMIT) * BATCH_LIMIT : entries.length;
    for (let index = 0; index < count; index += 1) accessQueue.delete(entries[index][0]);
    if (accessQueue.size) accessTimer = window.setTimeout(flushAccessQueue, BATCH_DELAY_MS);
    const version = generation;
    for (let offset = 0; offset < count; offset += BATCH_LIMIT) {
        const batch = entries.slice(offset, Math.min(offset + BATCH_LIMIT, count));
        enqueueBatchWork({
            version,
            reject: (error) => { for (const [, waiter] of batch) waiter.reject(error); },
            run: async () => {
                const result = await getStorageObjectAccessBatch(batch.map(([id]) => id));
                if (version !== generation) throw new StaleSessionError();
                for (const [id, waiter] of batch) {
                    const access = result.items[id];
                    const error = result.errors[id];
                    if (access && !error) waiter.resolve(access);
                    else waiter.reject(new ApiRequestError(error?.msg || "媒体访问失败", error?.status || 500, error?.status || 500, null));
                }
            },
        });
    }
}

function requestBrowserAccess(id: string) {
    return new Promise<StorageMediaAccess>((resolve, reject) => {
        if (!accessQueue.size) accessFlushDeadline = Date.now() + ACCESS_MAX_DELAY_MS;
        accessQueue.set(id, { resolve, reject });
        accessTimer ??= window.setTimeout(flushAccessQueue, BATCH_DELAY_MS);
    });
}

type ThumbnailListener = { status: (status: StorageThumbnailStatus) => void; error?: (error: unknown) => void };
type ThumbnailWatch = { status: StorageThumbnailStatus; listeners: Set<ThumbnailListener>; nextAt: number; inFlight: boolean };
const thumbnailWatches = new Map<string, ThumbnailWatch>();
const thumbnailStatuses = new Map<string, StorageThumbnailStatus>();
let statusTimer: number | undefined;

function scheduleStatusPoll() {
    window.clearTimeout(statusTimer);
    statusTimer = undefined;
    let nextAt = Infinity;
    for (const watch of thumbnailWatches.values()) if (!watch.inFlight && watch.listeners.size) nextAt = Math.min(nextAt, watch.nextAt);
    if (nextAt !== Infinity) statusTimer = window.setTimeout(pollThumbnailStatuses, Math.max(BATCH_DELAY_MS, nextAt - Date.now()));
}

function finishThumbnailWatch(id: string, watch: ThumbnailWatch, error?: unknown) {
    if (thumbnailWatches.get(id) !== watch) return;
    thumbnailWatches.delete(id);
    if (error) for (const listener of watch.listeners) listener.error?.(error);
}

function pollThumbnailStatuses() {
    statusTimer = undefined;
    const version = generation;
    const deadline = Date.now() + BATCH_DELAY_MS;
    const due = [...thumbnailWatches].filter(([, watch]) => !watch.inFlight && watch.listeners.size && watch.nextAt <= deadline);
    for (let offset = 0; offset < due.length; offset += BATCH_LIMIT) {
        const batch = due.slice(offset, offset + BATCH_LIMIT);
        for (const [, watch] of batch) watch.inFlight = true;
        enqueueBatchWork({
            version,
            reject: (error) => {
                if (version !== generation) return;
                for (const [id, watch] of batch) {
                    if (thumbnailWatches.get(id) !== watch) continue;
                    watch.inFlight = false;
                    if (error instanceof StaleSessionError || (error instanceof ApiRequestError && (error.status === 401 || error.status === 403))) finishThumbnailWatch(id, watch, error);
                    else watch.nextAt = Date.now() + STATUS_INTERVAL_MS;
                }
                scheduleStatusPoll();
            },
            run: async () => {
                const live = batch.filter(([id, watch]) => thumbnailWatches.get(id) === watch && watch.listeners.size);
                if (!live.length) return;
                const result = await getStorageThumbnailStatuses(live.map(([id]) => id));
                if (version !== generation) throw new StaleSessionError();
                for (const [id, watch] of live) {
                    if (thumbnailWatches.get(id) !== watch) continue;
                    watch.inFlight = false;
                    const item = result.items[id];
                    const error = result.errors[id];
                    if (!item || error) {
                        finishThumbnailWatch(id, watch, new ApiRequestError(error?.msg || "读取缩略图状态失败", error?.status || 500, error?.status || 500, null));
                        continue;
                    }
                    watch.status = item.status;
                    thumbnailStatuses.set(id, item.status);
                    if (item.status === "ready" || item.status === "failed") thumbnailWatches.delete(id);
                    else watch.nextAt = Date.now() + STATUS_INTERVAL_MS;
                    for (const listener of watch.listeners) listener.status(item.status);
                }
                scheduleStatusPoll();
            },
        });
    }
    scheduleStatusPoll();
}

/** Subscribe only after a thumbnail returned 202; the caller owns visibility and cleanup. */
export function watchStorageThumbnailStatus(storageKey: string, onStatus: (status: StorageThumbnailStatus) => void, onError?: (error: unknown) => void) {
    const id = storageMediaId(storageKey);
    if (!id) return () => {};
    useUserStore.getState().requireLogin();
    let watch = thumbnailWatches.get(id);
    if (!watch) {
        // A fresh 202 is authoritative even if an earlier job was terminal.
        const previous = thumbnailStatuses.get(id);
        watch = { status: previous === "running" ? "running" : "pending", listeners: new Set(), nextAt: Date.now() + BATCH_DELAY_MS, inFlight: false };
        thumbnailWatches.set(id, watch);
        thumbnailStatuses.set(id, watch.status);
    }
    const listener = { status: onStatus, error: onError };
    watch.listeners.add(listener);
    onStatus(watch.status);
    scheduleStatusPoll();
    return () => {
        watch.listeners.delete(listener);
        if (!watch.listeners.size && thumbnailWatches.get(id) === watch) thumbnailWatches.delete(id);
        scheduleStatusPoll();
    };
}

export function clearMediaAccessCache() {
    generation += 1;
    accesses.clear();
    pending.clear();
    renewals.clear();
    window.clearTimeout(accessTimer);
    accessTimer = undefined;
    accessFlushDeadline = 0;
    browserCacheReads = 0;
    const error = new StaleSessionError();
    for (const waiter of accessQueue.values()) waiter.reject(error);
    accessQueue.clear();
    for (const work of batchWork.splice(0)) work.reject(error);
    window.clearTimeout(statusTimer);
    statusTimer = undefined;
    const watches = [...thumbnailWatches.values()];
    thumbnailWatches.clear();
    thumbnailStatuses.clear();
    for (const watch of watches) for (const listener of watch.listeners) listener.error?.(error);
}

useUserStore.subscribe((state, previous) => {
    if (state.token !== previous.token || state.sessionId !== previous.sessionId || state.sessionVersion !== previous.sessionVersion || state.user?.id !== previous.user?.id) {
        if (previous.user?.id && (state.token !== previous.token || state.sessionId !== previous.sessionId || state.user?.id !== previous.user.id)) {
            const storage = getUserLocalForage("media_access", previous.user.id);
            const prefix = `${previous.sessionId}:`;
            void storage.keys().then((keys) => Promise.all(keys.filter((key) => key.startsWith(prefix)).map((key) => storage.removeItem(key)))).catch(() => {});
        }
        clearMediaAccessCache();
    }
});

function validBrowserAccess(id: string, value: unknown): value is StorageMediaAccess {
    if (!value || typeof value !== "object" || !("url" in value) || typeof value.url !== "string" || !("expiresAt" in value) || typeof value.expiresAt !== "string" || !(Date.parse(value.expiresAt) > Date.now() + 250)) return false;
    try {
        const url = new URL(value.url, window.location.origin);
        return url.origin === window.location.origin && url.pathname === `/api/files/${encodeURIComponent(id)}/content` && Boolean(url.searchParams.get("ticket")) && !url.username && !url.password && !url.hash;
    } catch { return false; }
}

export async function cacheMediaAccess(storageKey: string, access: StorageMediaAccess) {
    const id = storageMediaId(storageKey);
    if (!id || !validBrowserAccess(id, access)) return;
    rememberStorageMediaOrigin(access.url);
    accesses.set(`browser:${id}`, access);
    const version = generation;
    const { user, sessionId } = useUserStore.getState();
    if (user?.id && sessionId) {
        // Dedicated capability cache: business-state serialization deliberately strips tickets.
        const storage = getUserLocalForage("media_access", user.id);
        const key = `${sessionId}:${id}`;
        await storage.setItem(key, access).catch(() => {});
        if (version !== generation) await storage.removeItem(key).catch(() => {});
    }
}

/** Synchronous, session-scoped fast path for remounting already-seen media. */
export function cachedStorageMediaUrl(storageKey?: string, source = "") {
    const id = storageMediaId(storageKey, source);
    if (!id) return source;
    const { token, user, isReady } = useUserStore.getState();
    if (!isReady || !token || !user?.id) return "";
    const key = `browser:${id}`;
    const cached = accesses.get(key);
    return !renewals.has(key) && cached && Date.parse(cached.expiresAt) > Date.now() + 250 ? cached.url : "";
}

export async function resolveStorageMediaUrl(storageKey?: string, fallback = "", options: MediaAccessOptions = {}) {
    const id = storageMediaId(storageKey, fallback);
    if (!id) return fallback;
    const restoring = useUserStore.getState();
    if (restoring.token && !restoring.user?.id) {
        await restoring.hydrateUser();
        const current = useUserStore.getState();
        if (current.token !== restoring.token || current.sessionId !== restoring.sessionId || current.sessionVersion !== restoring.sessionVersion) throw new StaleSessionError();
    }
    useUserStore.getState().requireLogin();
    const purpose = options.purpose || "browser";
    const key = `${purpose}:${id}`;
    const cached = accesses.get(key);
    if (!options.force && !renewals.has(key) && cached && Date.parse(cached.expiresAt) > Date.now() + 250) return cached.url;
    if (options.force) renewals.add(key);
    let request = pending.get(key);
    if (!request) {
        const version = generation;
        request = (async () => {
            const { user, sessionId } = useUserStore.getState();
            if (!renewals.has(key) && purpose === "browser" && user?.id && sessionId) {
                browserCacheReads += 1;
                const saved = await getUserLocalForage("media_access", user.id).getItem<unknown>(`${sessionId}:${id}`).catch(() => null).finally(() => {
                    if (version === generation) browserCacheReads -= 1;
                });
                if (version !== generation) throw new StaleSessionError();
                if (!renewals.has(key) && validBrowserAccess(id, saved)) {
                    accesses.set(key, saved);
                    return saved;
                }
            }
            const access = purpose === "browser" ? await requestBrowserAccess(id) : await getStorageObjectAccess(id, purpose);
            if (version !== generation) throw new StaleSessionError();
            rememberStorageMediaOrigin(access.url);
            if (purpose === "browser") await cacheMediaAccess(`server:${id}`, access);
            else accesses.set(key, access);
            if (version !== generation) throw new StaleSessionError();
            return access;
        })().catch((error: unknown) => {
            if (version === generation) accesses.delete(key);
            throw error;
        });
        pending.set(key, request);
        void request.finally(() => {
            if (pending.get(key) === request) {
                pending.delete(key);
                renewals.delete(key);
            }
        }).catch(() => {});
    }
    return (await request).url;
}

export function mediaAccessExpiresAt(value: string) {
    for (const access of accesses.values()) if (access.url === value) return Date.parse(access.expiresAt);
    return 0;
}

/** Cache-busting revisions apply only to previews, never to original/edit/export URLs. */
export function storageMediaPreviewUrl(value: string, size?: StorageImageSize, revision = 0) {
    const preview = storageMediaThumbnailUrl(value, size);
    if (!size || !revision || preview === value) return preview;
    const url = new URL(preview, window.location.origin);
    url.searchParams.set("previewRevision", String(revision));
    return preview.startsWith("/") ? `${url.pathname}${url.search}` : url.toString();
}

/** Refresh only an actual expired-ticket response, never a permission failure. */
export async function fetchStorageMedia(value: string, init?: RequestInit) {
    const id = storageMediaId(undefined, value);
    const url = id ? await resolveStorageMediaUrl(`server:${id}`) : value;
    const timeout = init?.method?.toUpperCase() === "HEAD" ? REQUEST_TIMEOUT_MS.read : REQUEST_TIMEOUT_MS.download;
    let response = await authenticatedFetch(url, init, timeout);
    if (id && response.status === 410) {
        const payload = await response.clone().json().catch(() => null) as { data?: { code?: string } } | null;
        if (payload?.data?.code === "MEDIA_TICKET_EXPIRED" || init?.method?.toUpperCase() === "HEAD") response = await authenticatedFetch(await resolveStorageMediaUrl(`server:${id}`, "", { force: true }), init, timeout);
    }
    return response;
}

/** Load transient DOM/canvas images without falling back from pending previews to originals. */
export async function loadStorageImage(image: HTMLImageElement, source: string, storageKey?: string, thumbnail?: StorageImageSize) {
    const id = storageMediaId(storageKey, source);
    let original = await resolveStorageMediaUrl(storageKey, source);
    let revision = 0;
    let url = storageMediaPreviewUrl(original, thumbnail, revision);
    return new Promise<HTMLImageElement>((resolve, reject) => {
        let refreshed = false;
        let checking = false;
        let unwatch: (() => void) | undefined;
        const finish = (error?: unknown) => {
            unwatch?.();
            image.onload = null;
            image.onerror = null;
            if (error) reject(error);
            else resolve(image);
        };
        image.onload = () => finish();
        image.onerror = () => {
            if (!id) { finish(new Error("读取图片失败")); return; }
            if (checking || unwatch) return;
            checking = true;
            void authenticatedFetch(url, { method: "HEAD" }, REQUEST_TIMEOUT_MS.read).then(async (response) => {
                if (thumbnail && response.status === 202) {
                    unwatch = watchStorageThumbnailStatus(`server:${id}`, (status) => {
                        if (status === "failed") finish(new Error("缩略图生成失败"));
                        if (status === "ready") {
                            unwatch?.();
                            unwatch = undefined;
                            url = storageMediaPreviewUrl(original, thumbnail, ++revision);
                            image.src = url;
                        }
                    }, finish);
                } else if (response.status === 410 && !refreshed) {
                    refreshed = true;
                    original = await resolveStorageMediaUrl(`server:${id}`, "", { force: true });
                    url = storageMediaPreviewUrl(original, thumbnail, revision);
                    image.src = url;
                } else throw new Error(`读取图片失败：${response.status}`);
            }).catch(finish).finally(() => { checking = false; });
        };
        image.src = url;
    });
}

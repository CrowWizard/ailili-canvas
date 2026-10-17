"use client";

import { StaleSessionError } from "@/lib/auth-required";
import { rememberStorageMediaOrigin, storageMediaId } from "@/lib/storage-media";
import { getStorageObjectAccess, type StorageMediaAccess } from "@/services/api/storage";
import { authenticatedFetch } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";

export type MediaAccessOptions = { force?: boolean; purpose?: "browser" | "upstream" };
const accesses = new Map<string, StorageMediaAccess>();
const pending = new Map<string, Promise<StorageMediaAccess>>();
let generation = 0;

export function clearMediaAccessCache() {
    accesses.clear();
    pending.clear();
}

useUserStore.subscribe((state, previous) => {
    if (state.token !== previous.token || state.sessionId !== previous.sessionId || state.sessionVersion !== previous.sessionVersion || state.user?.id !== previous.user?.id) {
        generation += 1;
        clearMediaAccessCache();
    }
});

export function cacheMediaAccess(storageKey: string, access: StorageMediaAccess) {
    const id = storageMediaId(storageKey);
    rememberStorageMediaOrigin(access.url);
    if (id && Date.parse(access.expiresAt) > Date.now()) accesses.set(`browser:${id}`, access);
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
    if (!options.force && cached && Date.parse(cached.expiresAt) > Date.now() + 250) return cached.url;
    let request = pending.get(key);
    if (!request) {
        const version = generation;
        request = getStorageObjectAccess(id, purpose).then((access) => {
            if (version !== generation) throw new StaleSessionError();
            rememberStorageMediaOrigin(access.url);
            accesses.set(key, access);
            return access;
        }).catch((error: unknown) => {
            if (version === generation) accesses.delete(key);
            throw error;
        });
        pending.set(key, request);
        void request.finally(() => { if (pending.get(key) === request) pending.delete(key); }).catch(() => {});
    }
    return (await request).url;
}

export function mediaAccessExpiresAt(value: string) {
    for (const access of accesses.values()) if (access.url === value) return Date.parse(access.expiresAt);
    return 0;
}

/** Refresh only an actual expired-ticket response, never a permission failure. */
export async function fetchStorageMedia(value: string, init?: RequestInit) {
    const id = storageMediaId(undefined, value);
    const url = id ? await resolveStorageMediaUrl(`server:${id}`) : value;
    let response = await authenticatedFetch(url, init);
    if (id && response.status === 410) {
        const payload = await response.clone().json().catch(() => null) as { data?: { code?: string } } | null;
        if (payload?.data?.code === "MEDIA_TICKET_EXPIRED" || init?.method?.toUpperCase() === "HEAD") response = await authenticatedFetch(await resolveStorageMediaUrl(`server:${id}`, "", { force: true }), init);
    }
    return response;
}

/** Load transient DOM/canvas images with the same one-expiry-refresh boundary as React media. */
export async function loadStorageImage(image: HTMLImageElement, source: string, storageKey?: string) {
    const id = storageMediaId(storageKey, source);
    let url = await resolveStorageMediaUrl(storageKey, source);
    return new Promise<HTMLImageElement>((resolve, reject) => {
        let refreshed = false;
        image.onload = () => { image.onload = null; image.onerror = null; resolve(image); };
        image.onerror = () => {
            if (!id || refreshed) { reject(new Error("读取图片失败")); return; }
            refreshed = true;
            void authenticatedFetch(url, { method: "HEAD" }).then(async (response) => {
                if (response.status !== 410) throw new Error(`读取图片失败：${response.status}`);
                url = await resolveStorageMediaUrl(`server:${id}`, "", { force: true });
                image.src = url;
            }).catch(reject);
        };
        image.src = url;
    });
}

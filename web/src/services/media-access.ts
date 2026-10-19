"use client";

import { StaleSessionError } from "@/lib/auth-required";
import { rememberStorageMediaOrigin, storageMediaId } from "@/lib/storage-media";
import { getUserLocalForage } from "@/lib/user-scoped-storage";
import { getStorageObjectAccess, type StorageMediaAccess } from "@/services/api/storage";
import { authenticatedFetch } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";

export type MediaAccessOptions = { force?: boolean; purpose?: "browser" | "upstream" };
const accesses = new Map<string, StorageMediaAccess>();
const pending = new Map<string, Promise<StorageMediaAccess>>();
const renewals = new Set<string>();
let generation = 0;

export function clearMediaAccessCache() {
    accesses.clear();
    pending.clear();
    renewals.clear();
}

useUserStore.subscribe((state, previous) => {
    if (state.token !== previous.token || state.sessionId !== previous.sessionId || state.sessionVersion !== previous.sessionVersion || state.user?.id !== previous.user?.id) {
        generation += 1;
        if (previous.user?.id && (state.token !== previous.token || state.sessionId !== previous.sessionId || state.user?.id !== previous.user.id)) {
            const storage = getUserLocalForage("media_access", previous.user.id);
            const prefix = `${previous.sessionId}:`;
            void storage.keys().then((keys) => Promise.all(keys.filter((key) => key.startsWith(prefix)).map((key) => storage.removeItem(key)))).catch(() => {});
        }
        clearMediaAccessCache();
    }
});

export async function cacheMediaAccess(storageKey: string, access: StorageMediaAccess) {
    const id = storageMediaId(storageKey);
    rememberStorageMediaOrigin(access.url);
    if (!id || !(Date.parse(access.expiresAt) > Date.now())) return;
    accesses.set(`browser:${id}`, access);
    const { user, sessionId } = useUserStore.getState();
    if (user?.id && sessionId) {
        // Dedicated capability cache: business-state serialization deliberately strips tickets.
        await getUserLocalForage("media_access", user.id).setItem(`${sessionId}:${id}`, access).catch(() => {});
    }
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
    if (options.force) renewals.add(key);
    let request = pending.get(key);
    if (!request) {
        const version = generation;
        request = (async () => {
            const { user, sessionId } = useUserStore.getState();
            if (!renewals.has(key) && purpose === "browser" && user?.id && sessionId) {
                const saved = await getUserLocalForage("media_access", user.id).getItem<unknown>(`${sessionId}:${id}`).catch(() => null);
                if (version !== generation) throw new StaleSessionError();
                if (!renewals.has(key) && saved && typeof saved === "object" && "url" in saved && typeof saved.url === "string" && "expiresAt" in saved && typeof saved.expiresAt === "string" && Date.parse(saved.expiresAt) > Date.now() + 250) {
                    try {
                        const url = new URL(saved.url, window.location.origin);
                        if (url.origin === window.location.origin && url.pathname === `/api/files/${encodeURIComponent(id)}/content` && url.searchParams.get("ticket") && !url.username && !url.password && !url.hash) {
                            const access = { url: saved.url, expiresAt: saved.expiresAt };
                            accesses.set(key, access);
                            return access;
                        }
                    } catch { /* Invalid local cache entries are replaced by the authenticated API. */ }
                }
            }
            const access = await getStorageObjectAccess(id, purpose);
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

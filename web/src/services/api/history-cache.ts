import { getUserLocalForage } from "@/lib/user-scoped-storage";
import { useUserStore } from "@/stores/use-user-store";
import { stableStorageMedia } from "@/lib/storage-media";

const MAX_AGE_MS = 5 * 60 * 1000;
const versions = new Map<string, number>();
const writes = new Map<string, Promise<unknown>>();

function cacheContext(resource: string, token: string) {
    const state = useUserStore.getState();
    if (!token || state.token !== token || !state.user?.id) return null;
    const { sessionId, sessionVersion } = state;
    const userId = state.user.id;
    let storage;
    try {
        storage = getUserLocalForage("workbench_history_cache", userId);
    } catch (error) {
        console.warn("工作台历史缓存不可用", error);
        return null;
    }
    return {
        key: `${userId}:${resource}`,
        storage,
        current: () => {
            const next = useUserStore.getState();
            return next.token === token && next.user?.id === userId
                && next.sessionId === sessionId && next.sessionVersion === sessionVersion;
        },
    };
}

async function writeCache(key: string, operation: () => Promise<unknown>) {
    const next = (writes.get(key) || Promise.resolve()).then(operation).catch((error) => {
        console.warn("工作台历史缓存不可用", error);
    });
    writes.set(key, next);
    await next;
    if (writes.get(key) === next) writes.delete(key);
}

export async function invalidateHistoryCache(resource: string, token: string) {
    const context = cacheContext(resource, token);
    if (!context) return;
    versions.set(context.key, (versions.get(context.key) || 0) + 1);
    await writeCache(context.key, () => context.storage.removeItem(resource));
}

export async function readHistoryCache<T>(resource: string, token: string, load: () => Promise<T>, force = false) {
    const context = cacheContext(resource, token);
    if (!context) return load();
    const version = versions.get(context.key) || 0;
    const current = () => context.current() && (versions.get(context.key) || 0) === version;
    if (!force) {
        try {
            await writes.get(context.key);
            const cached = await context.storage.getItem<{ savedAt: number; data: T }>(resource);
            const age = Date.now() - (cached?.savedAt || 0);
            if (cached && age >= 0 && age < MAX_AGE_MS && current()) return stableStorageMedia(cached.data);
        } catch (error) {
            console.warn("读取工作台历史缓存失败", error);
        }
    }
    const data = await load();
    await writeCache(context.key, async () => {
        if (current()) await context.storage.setItem(resource, { savedAt: Date.now(), data: stableStorageMedia(data) });
    });
    return data;
}

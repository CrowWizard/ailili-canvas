"use client";

import localforage from "localforage";

import { useUserStore } from "@/stores/use-user-store";
import { stableStorageMedia } from "@/lib/storage-media";

const DATABASE_NAME = "infinite-canvas";

export function getCurrentUserId() {
    return useUserStore.getState().user?.id || "";
}

export function isCurrentUserSession(token: string, userId: string) {
    const state = useUserStore.getState();
    return Boolean(userId && state.token === token && state.user?.id === userId);
}

export function getUserStorageKey(key: string, userId = getCurrentUserId()) {
    return userId ? `user:${userId}:${key}` : "";
}

export function getUserLocalForage(storeName: string, userId = getCurrentUserId()) {
    if (!userId) throw new Error("请先登录");
    return localforage.createInstance({
        name: DATABASE_NAME,
        storeName: `${storeName}_${userId}`,
    });
}

export function createUserScopedLocalForage(storeName: string) {
    const storage = () => getUserLocalForage(storeName);
    return {
        getItem: async <T>(key: string) => stableStorageMedia(await storage().getItem<T>(key)),
        setItem: <T>(key: string, value: T) => storage().setItem<T>(key, stableStorageMedia(value)),
        removeItem: (key: string) => storage().removeItem(key),
        clear: () => storage().clear(),
        keys: () => storage().keys(),
        iterate: <T, U>(iterator: (value: T, key: string, iterationNumber: number) => U | void) => storage().iterate<T, U>(iterator),
    };
}

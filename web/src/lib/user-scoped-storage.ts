"use client";

import localforage from "localforage";

import { useUserStore } from "@/stores/use-user-store";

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
    return {
        getItem: <T>(key: string) => getUserLocalForage(storeName).getItem<T>(key),
        setItem: <T>(key: string, value: T) => getUserLocalForage(storeName).setItem<T>(key, value),
        removeItem: (key: string) => getUserLocalForage(storeName).removeItem(key),
        clear: () => getUserLocalForage(storeName).clear(),
        keys: () => getUserLocalForage(storeName).keys(),
        iterate: <T, U>(iterator: (value: T, key: string, iterationNumber: number) => U | void) => getUserLocalForage(storeName).iterate<T, U>(iterator),
    };
}

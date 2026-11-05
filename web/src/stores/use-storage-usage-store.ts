"use client";

import { create } from "zustand";

import { getErrorMessage } from "@/lib/error-message";
import { cleanupStorageOrphans, getStorageUsage, type StorageUsage } from "@/services/api/storage";
import { useUserStore } from "@/stores/use-user-store";

type StorageUsageStore = {
    usage: StorageUsage | null;
    loading: boolean;
    error: string | null;
    load: () => Promise<void>;
    cleanupOrphans: () => Promise<{ deletedCount: number; deletedBytes: number }>;
};

let activeUsage: { sessionVersion: number; token: string; promise: Promise<void> } | null = null;

export const useStorageUsageStore = create<StorageUsageStore>((set, get) => ({
    usage: null,
    loading: false,
    error: null,
    load: () => {
        const { token, user, sessionVersion } = useUserStore.getState();
        if (!token || !user?.id) {
            set({ usage: null, loading: false, error: null });
            return Promise.resolve();
        }
        if (activeUsage?.sessionVersion === sessionVersion && activeUsage.token === token) return activeUsage.promise;
        set({ usage: null, loading: true, error: null });
        const promise = getStorageUsage(token).then((usage) => {
            if (useUserStore.getState().sessionVersion === sessionVersion && useUserStore.getState().token === token) {
                set({ usage, loading: false });
            }
        }).catch((error) => {
            if (useUserStore.getState().sessionVersion === sessionVersion && useUserStore.getState().token === token) {
                set({ usage: null, loading: false, error: getErrorMessage(error, "云存储用量加载失败") });
            }
        }).finally(() => { if (activeUsage?.promise === promise) activeUsage = null; });
        activeUsage = { sessionVersion, token, promise };
        return promise;
    },
    cleanupOrphans: async () => {
        const token = useUserStore.getState().requireLogin();
        const result = await cleanupStorageOrphans(token);
        await activeUsage?.promise;
        await get().load();
        return result;
    },
}));

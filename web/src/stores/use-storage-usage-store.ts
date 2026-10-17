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

let activeUsageVersion = -1;

export const useStorageUsageStore = create<StorageUsageStore>((set, get) => ({
    usage: null,
    loading: false,
    error: null,
    load: async () => {
        const { token, user, sessionVersion } = useUserStore.getState();
        if (!token || !user?.id) {
            set({ usage: null, loading: false, error: null });
            return;
        }
        if (get().loading && activeUsageVersion === sessionVersion) return;
        activeUsageVersion = sessionVersion;
        set({ usage: null, loading: true, error: null });
        try {
            const usage = await getStorageUsage(token);
            if (useUserStore.getState().sessionVersion !== sessionVersion || useUserStore.getState().token !== token) return;
            set({ usage, loading: false });
        } catch (error) {
            if (useUserStore.getState().sessionVersion !== sessionVersion || useUserStore.getState().token !== token) return;
            set({ usage: null, loading: false, error: getErrorMessage(error, "云存储用量加载失败") });
        }
    },
    cleanupOrphans: async () => {
        const token = useUserStore.getState().requireLogin();
        const result = await cleanupStorageOrphans(token);
        await get().load();
        return result;
    },
}));

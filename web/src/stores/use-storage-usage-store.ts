"use client";

import { create } from "zustand";

import { cleanupStorageOrphans, getStorageUsage, type StorageUsage } from "@/services/api/storage";
import { useUserStore } from "@/stores/use-user-store";

type StorageUsageStore = {
    usage: StorageUsage | null;
    loading: boolean;
    load: () => Promise<void>;
    cleanupOrphans: () => Promise<{ deletedCount: number; deletedBytes: number }>;
};

export const useStorageUsageStore = create<StorageUsageStore>((set, get) => ({
    usage: null,
    loading: false,
    load: async () => {
        const token = useUserStore.getState().token;
        if (!token) {
            set({ usage: null, loading: false });
            return;
        }
        if (get().loading) return;
        set({ loading: true });
        try {
            set({ usage: await getStorageUsage(token), loading: false });
        } catch {
            set({ loading: false });
        }
    },
    cleanupOrphans: async () => {
        const token = useUserStore.getState().token;
        if (!token) throw new Error("请先登录");
        const result = await cleanupStorageOrphans(token);
        await get().load();
        return result;
    },
}));

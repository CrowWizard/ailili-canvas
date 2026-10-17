import localforage from "localforage";
import type { StateStorage } from "zustand/middleware";

import { getUserStorageKey } from "@/lib/user-scoped-storage";
import { stableStorageMedia } from "@/lib/storage-media";

localforage.config({
    name: "infinite-canvas",
    storeName: "app_state",
});

export const localForageStorage: StateStorage = {
    getItem: async (name) => {
        const key = getUserStorageKey(name);
        if (typeof window === "undefined" || !key) return null;
        try {
            return stableStorageMedia((await localforage.getItem<string>(key)) || null);
        } catch {
            return stableStorageMedia(window.localStorage.getItem(key));
        }
    },
    setItem: async (name, value) => {
        const key = getUserStorageKey(name);
        if (typeof window === "undefined" || !key) return;
        value = stableStorageMedia(value);
        try {
            await localforage.setItem(key, value);
        } catch {
            window.localStorage.setItem(key, value);
        }
    },
    removeItem: async (name) => {
        const key = getUserStorageKey(name);
        if (typeof window === "undefined" || !key) return;
        try {
            await localforage.removeItem(key);
        } catch {
            window.localStorage.removeItem(key);
        }
    },
};

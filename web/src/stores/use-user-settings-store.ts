"use client";

import { create } from "zustand";
import { useUserStore } from "@/stores/use-user-store";

export type UserSettingsTab = "skills" | "models" | "storage" | "promotion" | "credits";

type UserSettingsStore = {
    activeTab: UserSettingsTab | null;
    shouldPromptContinue: boolean;
    open: (tab?: UserSettingsTab, shouldPromptContinue?: boolean) => void;
    selectTab: (tab: UserSettingsTab) => void;
    close: () => void;
};

export const useUserSettingsStore = create<UserSettingsStore>((set) => ({
    activeTab: null,
    shouldPromptContinue: false,
    open: (activeTab = "skills", shouldPromptContinue = false) => {
        const account = useUserStore.getState();
        if (!account.token || !account.user?.id || account.user.role === "guest") {
            account.requestLogin();
            return;
        }
        set({ activeTab, shouldPromptContinue });
    },
    selectTab: (activeTab) => set({ activeTab }),
    close: () => set({ activeTab: null, shouldPromptContinue: false }),
}));

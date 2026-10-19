import { create } from "zustand";
import { persist } from "zustand/middleware";

type WorkspaceStore = {
    sidebarCollapsed: boolean;
    setSidebarCollapsed: (collapsed: boolean) => void;
};

export const useWorkspaceStore = create<WorkspaceStore>()(
    persist(
        (set) => ({ sidebarCollapsed: false, setSidebarCollapsed: (sidebarCollapsed) => set({ sidebarCollapsed }) }),
        { name: "infinite-canvas:workspace_store", skipHydration: true },
    ),
);

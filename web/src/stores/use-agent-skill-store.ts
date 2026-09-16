import { create } from "zustand";

import { fetchSystemAgentSkills, fetchUserAgentSkills, type AgentSkill } from "@/services/api/agent-skills";

type AgentSkillStore = {
    skills: AgentSkill[];
    selectedIds: string[];
    isLoading: boolean;
    isManageDialogOpen: boolean;
    loadSkills: (token?: string) => Promise<void>;
    toggleSkill: (id: string) => void;
    setSelectedIds: (ids: string[]) => void;
    setManageDialogOpen: (open: boolean) => void;
};

export const useAgentSkillStore = create<AgentSkillStore>()((set, get) => ({
            skills: [],
            selectedIds: [],
            isLoading: false,
            isManageDialogOpen: false,
            loadSkills: async (token) => {
                set({ isLoading: true });
                try {
                    const systemSkills = await fetchSystemAgentSkills();
                    const userSkills = token ? await fetchUserAgentSkills(token) : [];
                    const skills = [...systemSkills, ...userSkills].filter((skill, index, items) => items.findIndex((item) => item.id === skill.id) === index);
                    set({ skills, selectedIds: get().selectedIds.filter((id) => skills.some((skill) => skill.id === id && skill.enabled)) });
                } finally {
                    set({ isLoading: false });
                }
            },
            toggleSkill: (id) => set((state) => {
                if (state.selectedIds.includes(id)) return { selectedIds: state.selectedIds.filter((item) => item !== id) };
                if (state.selectedIds.length >= 5) return state;
                return { selectedIds: [...state.selectedIds, id] };
            }),
            setSelectedIds: (ids) => set({ selectedIds: [...new Set(ids)].slice(0, 5) }),
            setManageDialogOpen: (open) => set({ isManageDialogOpen: open }),
    }),
);

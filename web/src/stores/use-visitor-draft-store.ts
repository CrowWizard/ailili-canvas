import { create } from "zustand";

// Survives the layout swap on login, which remounts the page tree; the workspace home consumes it once.
export const useVisitorDraftStore = create<{ prompt: string; setPrompt: (prompt: string) => void }>((set) => ({
    prompt: "",
    setPrompt: (prompt) => set({ prompt }),
}));

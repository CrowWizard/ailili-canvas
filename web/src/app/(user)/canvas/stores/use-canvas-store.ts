import { create } from "zustand";
import { persist, type PersistStorage, type StorageValue } from "zustand/middleware";
import { nanoid } from "nanoid";
import { localForageStorage } from "@/lib/localforage-storage";
import { StaleSessionError } from "@/lib/auth-required";
import { listCanvasProjects, saveCanvasProject, deleteCanvasProjects } from "@/services/api/canvas-tasks";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { useUserStore } from "@/stores/use-user-store";
import { stableStorageMedia } from "@/lib/storage-media";
import type { CanvasBackgroundMode } from "@/lib/canvas-theme";
import type { CanvasAgentConfig, CanvasAssistantSession, CanvasConnection, CanvasNodeData, CanvasPendingAgentRequest, ViewportTransform } from "../types";

export type CanvasSidePanelState = { open: boolean; width: number };
export const DEFAULT_CANVAS_SIDE_PANEL: CanvasSidePanelState = { open: false, width: 260 };
export const DEFAULT_CANVAS_AGENT_PANEL: CanvasSidePanelState = { open: false, width: 390 };

export type CanvasProject = {
    id: string;
    title: string;
    createdAt: string;
    updatedAt: string;
    flowId?: string;
    flowRevision?: number;
    cover?: { mode: "canvas" } | { mode: "image"; nodeId: string };
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    chatSessions: CanvasAssistantSession[];
    activeChatId: string | null;
    agentConfig: CanvasAgentConfig | null;
    autoTitlePending: boolean;
    pendingAgentRequest?: CanvasPendingAgentRequest;
    backgroundMode: CanvasBackgroundMode;
    showImageInfo: boolean;
    viewport: ViewportTransform;
    sidePanel: CanvasSidePanelState;
    agentPanel: CanvasSidePanelState;
};
export type CanvasRestoreMediaPayload = {
    projectId: string;
    storageKey: string;
    url: string;
    mimeType: string;
    prompt: string;
    bytes: number;
    title?: string;
    width?: number;
    height?: number;
    settings?: Record<string, unknown>;
    references?: { kind: string; role?: string; storageKey?: string; url?: string; mimeType?: string; title?: string; content?: string }[];
};
export type CanvasProjectPatch = Partial<Pick<CanvasProject, "nodes" | "connections" | "chatSessions" | "activeChatId" | "agentConfig" | "autoTitlePending" | "backgroundMode" | "showImageInfo" | "viewport" | "sidePanel" | "agentPanel" | "pendingAgentRequest" | "cover">>;
type CanvasSaveResult = CanvasProject | null;
type CanvasStore = {
    hydrated: boolean;
    syncEnabled: boolean;
    projects: CanvasProject[];
    pendingRestore: CanvasRestoreMediaPayload | null;
    createProject: (title?: string, options?: { agentConfig?: CanvasAgentConfig; pendingAgentRequest?: CanvasPendingAgentRequest }) => Promise<string>;
    importProject: (project: Partial<CanvasProject>) => Promise<string>;
    addCloudProject: (project: CanvasProject) => CanvasProject;
    openProject: (id: string) => CanvasSaveResult;
    renameProject: (id: string, title: string) => Promise<void>;
    deleteProjects: (ids: string[]) => Promise<void>;
    updateProject: (id: string, patch: CanvasProjectPatch | ((project: CanvasProject) => CanvasProjectPatch)) => Promise<void>;
    setPendingRestore: (payload: CanvasRestoreMediaPayload | null) => void;
    consumePendingRestore: (projectId: string) => CanvasRestoreMediaPayload | null;
    flushProjectSave: (id: string) => Promise<CanvasSaveResult>;
    applyAgentProject: (snapshot: CanvasProject) => CanvasSaveResult;
    resetAccountState: () => void;
    loadAccountProjects: (token: string, userId: string, syncEnabled: boolean) => Promise<void>;
    syncWithRemote: (token: string, syncEnabled: boolean) => Promise<void>;
};

const initialViewport: ViewportTransform = { x: 0, y: 0, k: 1 };
const CANVAS_STORE_KEY = "infinite-canvas:canvas_store";
const projectWrites = new Map<string, Promise<CanvasSaveResult>>();
let persistedProjects: CanvasProject[] | null = null;
let skipNextCanvasPersist = false;

// Serialize against the latest acknowledged revision; a rejected write is never retried.
function commitCanvasProject(id: string, build: (current: CanvasSaveResult) => CanvasProject) {
    const token = useUserStore.getState().requireLogin();
    const { user, sessionVersion } = useUserStore.getState();
    const previous = projectWrites.get(id) || Promise.resolve(null);
    const operation = previous.catch(() => null).then(async () => {
        if (!isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
        const current = useCanvasStore.getState().projects.find((item) => item.id === id) || null;
        const saved = await saveCanvasProject(token, stableStorageMedia(build(current)));
        if (!isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
        useCanvasStore.setState((state) => ({ projects: state.projects.some((item) => item.id === id) ? state.projects.map((item) => item.id === id ? saved : item) : [saved, ...state.projects] }));
        return saved;
    });
    projectWrites.set(id, operation);
    void operation.then(() => { if (projectWrites.get(id) === operation) projectWrites.delete(id); }, () => { if (projectWrites.get(id) === operation) projectWrites.delete(id); });
    return operation;
}

const canvasStorage: PersistStorage<CanvasStore> = {
    getItem: async (name) => {
        const { token, user } = useUserStore.getState();
        if (!token || !user?.id) return null;
        const value = await localForageStorage.getItem(name);
        if (!value || !isCurrentUserSession(token, user.id)) return null;
        const parsed = JSON.parse(value) as StorageValue<CanvasStore>;
        persistedProjects = parsed.state.projects;
        return parsed;
    },
    setItem: (name, value) => {
        if (skipNextCanvasPersist) { skipNextCanvasPersist = false; return; }
        const { token, user } = useUserStore.getState();
        if (!token || !user?.id || persistedProjects === value.state.projects) return;
        persistedProjects = value.state.projects;
        return localForageStorage.setItem(name, JSON.stringify(value));
    },
    removeItem: (name) => localForageStorage.removeItem(name),
};

export const useCanvasStore = create<CanvasStore>()(
    persist((set, get) => ({
        hydrated: false,
        syncEnabled: false,
        projects: [],
        pendingRestore: null,
        createProject: async (title = "未命名画布", options) => {
            const now = new Date().toISOString();
            const project: CanvasProject = {
                id: nanoid(), title, createdAt: now, updatedAt: now, flowRevision: 0,
                nodes: [], connections: [], chatSessions: [], activeChatId: null,
                agentConfig: options?.agentConfig || null, autoTitlePending: true,
                pendingAgentRequest: options?.pendingAgentRequest, backgroundMode: "dots", showImageInfo: false,
                viewport: initialViewport, sidePanel: DEFAULT_CANVAS_SIDE_PANEL,
                agentPanel: options?.pendingAgentRequest ? { ...DEFAULT_CANVAS_AGENT_PANEL, open: true } : DEFAULT_CANVAS_AGENT_PANEL,
            };
            const saved = await commitCanvasProject(project.id, () => project);
            return saved.id;
        },
        importProject: async (source) => {
            source = stableStorageMedia(source);
            const now = new Date().toISOString();
            const project: CanvasProject = {
                id: nanoid(), title: source.title || "导入画布", createdAt: now, updatedAt: now, flowRevision: 0,
                cover: source.cover,
                nodes: source.nodes || [], connections: source.connections || [], chatSessions: source.chatSessions || [], activeChatId: source.activeChatId || null,
                agentConfig: source.agentConfig || null, autoTitlePending: false,
                backgroundMode: source.backgroundMode || "dots", showImageInfo: source.showImageInfo || false,
                viewport: source.viewport || initialViewport, sidePanel: source.sidePanel || DEFAULT_CANVAS_SIDE_PANEL, agentPanel: source.agentPanel || DEFAULT_CANVAS_AGENT_PANEL,
            };
            const saved = await commitCanvasProject(project.id, () => project);
            return saved.id;
        },
        addCloudProject: (project) => {
            useUserStore.getState().requireLogin();
            if (!get().hydrated) throw new Error("画布正在加载，请稍后再试");
            const existing = get().projects.find((item) => item.id === project.id);
            if (existing) return existing;
            project = stableStorageMedia(project);
            set((state) => ({ projects: [project, ...state.projects] }));
            return project;
        },
        openProject: (id) => { useUserStore.getState().requireLogin(); return get().projects.find((item) => item.id === id) || null; },
        renameProject: async (id, title) => {
            await commitCanvasProject(id, (current) => {
                if (!current) throw new Error("画布不存在，请刷新后重试");
                return { ...current, title: title.trim() || current.title, autoTitlePending: false, updatedAt: new Date().toISOString() };
            });
        },
        updateProject: async (id, patch) => {
            await commitCanvasProject(id, (current) => {
                if (!current) throw new Error("画布不存在，请刷新后重试");
                return { ...current, ...stableStorageMedia(typeof patch === "function" ? patch(current) : patch), updatedAt: new Date().toISOString() };
            });
        },
        deleteProjects: async (ids) => {
            if (!ids.length) return;
            const token = useUserStore.getState().requireLogin();
            const { user, sessionVersion } = useUserStore.getState();
            const operation = Promise.all(ids.map((id) => projectWrites.get(id)?.catch(() => null))).then(async () => {
                if (!isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
                await deleteCanvasProjects(ids);
                if (!isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
                set((state) => ({ projects: state.projects.filter((item) => !ids.includes(item.id)) }));
                return null;
            });
            ids.forEach((id) => projectWrites.set(id, operation));
            try { await operation; } finally { ids.forEach((id) => { if (projectWrites.get(id) === operation) projectWrites.delete(id); }); }
        },
        flushProjectSave: async (id) => {
            useUserStore.getState().requireLogin();
            await projectWrites.get(id);
            return get().projects.find((item) => item.id === id) || null;
        },
        applyAgentProject: (snapshot) => {
            const current = get().projects.find((item) => item.id === snapshot.id);
            if (!current || (current.flowRevision ?? 0) > (snapshot.flowRevision ?? 0)) return null;
            const effective = { ...current, nodes: snapshot.nodes, connections: snapshot.connections, flowId: snapshot.flowId, flowRevision: snapshot.flowRevision };
            set((state) => ({ projects: state.projects.map((item) => item.id === snapshot.id ? effective : item) }));
            return effective;
        },
        setPendingRestore: (payload) => set({ pendingRestore: payload }),
        consumePendingRestore: (projectId) => {
            const payload = get().pendingRestore;
            if (!payload || payload.projectId !== projectId) return null;
            set({ pendingRestore: null });
            return payload;
        },
        resetAccountState: () => {
            projectWrites.clear();
            persistedProjects = null;
            skipNextCanvasPersist = true;
            set({ projects: [], hydrated: false, syncEnabled: false, pendingRestore: null });
        },
        loadAccountProjects: async (token, userId, _syncEnabled) => {
            if (!isCurrentUserSession(token, userId)) return;
            try {
                const projects = await listCanvasProjects(token);
                if (!isCurrentUserSession(token, userId)) return;
                set({ projects, hydrated: true, syncEnabled: true });
            } catch (error) {
                if (!isCurrentUserSession(token, userId)) return;
                await useCanvasStore.persist.rehydrate();
                if (isCurrentUserSession(token, userId)) set({ hydrated: true, syncEnabled: false });
                throw error;
            }
        },
        syncWithRemote: async (token, _syncEnabled) => {
            const userId = useUserStore.getState().user?.id || "";
            await get().loadAccountProjects(token, userId, true);
        },
    }), {
        name: CANVAS_STORE_KEY,
        storage: canvasStorage,
        skipHydration: true,
        partialize: (state) => ({ projects: stableStorageMedia(state.projects) }) as StorageValue<CanvasStore>["state"],
    }),
);

import { ApiRequestError } from "@/services/api/request";
import localforage from "localforage";
import { create } from "zustand";
import { persist, type PersistStorage, type StorageValue } from "zustand/middleware";

import { nanoid } from "nanoid";
import { localForageStorage } from "@/lib/localforage-storage";
import { listCanvasProjects, saveCanvasProject, syncCanvasProjects } from "@/services/api/canvas-tasks";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { getAccountSyncSessionId, isActiveAccountSyncSession } from "@/services/account-sync-session";
import { useUserStore } from "@/stores/use-user-store";
import type { CanvasBackgroundMode } from "@/lib/canvas-theme";
import type { CanvasAgentConfig, CanvasAssistantSession, CanvasConnection, CanvasNodeData, CanvasPendingAgentRequest, ViewportTransform } from "../types";

export type CanvasSidePanelState = {
    open: boolean;
    width: number;
};

const GUEST_CANVAS_STORAGE_KEY = "infinite-canvas:guest:canvas_store";

function hasGuestCanvasSession() {
    return typeof window !== "undefined" && !useUserStore.getState().token;
}

const guestCanvasStorage: PersistStorage<CanvasStore> = {
    getItem: async () => {
        if (!hasGuestCanvasSession()) return null;
        const value = await localforage.getItem<string>(GUEST_CANVAS_STORAGE_KEY);
        return value ? (JSON.parse(value) as StorageValue<CanvasStore>) : null;
    },
    setItem: async (_name, value) => {
        if (hasGuestCanvasSession()) await localforage.setItem(GUEST_CANVAS_STORAGE_KEY, JSON.stringify(value));
    },
    removeItem: async () => {
        if (hasGuestCanvasSession()) await localforage.removeItem(GUEST_CANVAS_STORAGE_KEY);
    },
};
export const DEFAULT_CANVAS_SIDE_PANEL: CanvasSidePanelState = { open: true, width: 280 };
export const DEFAULT_CANVAS_AGENT_PANEL: CanvasSidePanelState = { open: false, width: 390 };

export type CanvasProject = {
    id: string;
    title: string;
    createdAt: string;
    updatedAt: string;
    flowId?: string;
    flowRevision?: number;
    localOnly?: boolean;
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
    references?: {
        kind: string;
        role?: string;
        storageKey?: string;
        url?: string;
        mimeType?: string;
        title?: string;
        content?: string;
    }[];
};

type CanvasSaveResult = CanvasProject | null;
type CanvasStore = {
    hydrated: boolean;
    syncEnabled: boolean;
    projects: CanvasProject[];
    pendingRestore: CanvasRestoreMediaPayload | null;
    createProject: (title?: string, options?: { agentConfig?: CanvasAgentConfig; pendingAgentRequest?: CanvasPendingAgentRequest }) => string;
    importProject: (project: Partial<CanvasProject>) => string;
    openProject: (id: string) => CanvasProject | null;
    renameProject: (id: string, title: string) => void;
    deleteProjects: (ids: string[]) => void;
    updateProject: (
        id: string,
        patch: Partial<Pick<CanvasProject, "nodes" | "connections" | "chatSessions" | "activeChatId" | "agentConfig" | "autoTitlePending" | "backgroundMode" | "showImageInfo" | "viewport" | "sidePanel" | "agentPanel" | "pendingAgentRequest">>,
    ) => void;
    setPendingRestore: (payload: CanvasRestoreMediaPayload | null) => void;
    consumePendingRestore: (projectId: string) => CanvasRestoreMediaPayload | null;
    flushProjectSave: (id: string) => Promise<CanvasSaveResult>;
    applyAgentProject: (snapshot: CanvasProject) => CanvasProject | null;
    resetAccountState: () => void;
    loadAccountProjects: (token: string, userId: string, syncEnabled: boolean) => Promise<void>;
    syncWithRemote: (token: string, syncEnabled: boolean) => Promise<void>;
    setSyncEnabled: (enabled: boolean) => void;
};

const initialViewport: ViewportTransform = { x: 0, y: 0, k: 1 };
const CANVAS_STORE_KEY = "infinite-canvas:canvas_store";
type PersistedCanvasState = Pick<CanvasStore, "projects">;
let saveTimer: ReturnType<typeof setTimeout> | null = null;
let queuedPersistState: PersistedCanvasState | null = null;
let accountCanvasSyncEnabled = false;
let accountCanvasSyncSessionId = 0;
const projectSaveTimers = new Map<string, ReturnType<typeof setTimeout>>();
const projectRetryTimers = new Map<string, ReturnType<typeof setTimeout>>();
const projectSaveQueued = new Map<string, CanvasProject>();
const projectSaveInFlight = new Map<string, Promise<CanvasProject | null>>();
const syncedProjects = new Map<string, CanvasProject>();
let skipNextCanvasPersist = false;

function waitForUserStoreHydration() {
    if (useUserStore.persist.hasHydrated()) return Promise.resolve();

    return new Promise<void>((resolve) => {
        let unsubscribe = () => {};
        unsubscribe = useUserStore.persist.onFinishHydration(() => {
            unsubscribe();
            resolve();
        });
        if (useUserStore.persist.hasHydrated()) {
            unsubscribe();
            resolve();
        }
    });
}

async function persistLatestProject(id: string, token: string, userId: string, sessionId: number): Promise<CanvasSaveResult> {
    const project = projectSaveQueued.get(id);
    if (!project || !isCurrentUserSession(token, userId) || sessionId !== accountCanvasSyncSessionId || !isActiveAccountSyncSession(sessionId)) return null;
    projectSaveQueued.delete(id);
    const saved = await saveCanvasProject(token, project);
    if (!isCurrentUserSession(token, userId) || sessionId !== accountCanvasSyncSessionId || !isActiveAccountSyncSession(sessionId)) return null;
    syncedProjects.set(id, saved);
    const queued = projectSaveQueued.get(id);
    if (queued && queued.flowRevision === project.flowRevision) projectSaveQueued.set(id, { ...queued, flowId: saved.flowId, flowRevision: saved.flowRevision });
    useCanvasStore.setState((state) => ({ projects: state.projects.map((item) => item.id !== id || (item.flowRevision ?? 0) > (saved.flowRevision ?? 0) ? item : item === project ? { ...saved, chatSessions: item.chatSessions, activeChatId: item.activeChatId } : { ...item, flowId: saved.flowId, flowRevision: saved.flowRevision }) }));
    return saved;
}

function queueProjectSave(project: CanvasProject) {
    if (hasGuestCanvasSession() || project.localOnly || !accountCanvasSyncEnabled) return;
    const token = useUserStore.getState().token;
    const userId = useUserStore.getState().user?.id || "";
    const sessionId = accountCanvasSyncSessionId;
    projectSaveQueued.set(project.id, project);
    clearTimeout(projectSaveTimers.get(project.id));
    projectSaveTimers.set(project.id, setTimeout(() => {
        projectSaveTimers.delete(project.id);
        const previous = projectSaveInFlight.get(project.id) || Promise.resolve(null);
        const next = previous.catch(() => null).then(() => persistLatestProject(project.id, token, userId, sessionId)).catch((error: unknown) => {
            if (error instanceof ApiRequestError && error.status === 409) {
                void refreshProjectAfterConflict(token, userId, project.id, sessionId);
                return null;
            }
            if (!isCurrentUserSession(token, userId) || sessionId !== accountCanvasSyncSessionId || !isActiveAccountSyncSession(sessionId)) return null;
            clearTimeout(projectRetryTimers.get(project.id));
            projectRetryTimers.set(project.id, setTimeout(() => queueProjectSave(projectSaveQueued.get(project.id) || project), 5000));
            return null;
        }).finally(() => {
            if (projectSaveInFlight.get(project.id) === next) projectSaveInFlight.delete(project.id);
        });
        projectSaveInFlight.set(project.id, next);
    }, 400));
}

async function refreshProjectAfterConflict(token: string, userId: string, projectId: string, sessionId: number) {
    const remoteProjects = await listCanvasProjects(token).catch(() => null);
    if (!remoteProjects || !isCurrentUserSession(token, userId) || sessionId !== accountCanvasSyncSessionId || !isActiveAccountSyncSession(sessionId)) return;
    const remoteProject = remoteProjects.find((item) => item.id === projectId);
    if (!remoteProject) return;
    cancelProjectSaves([projectId]);
    clearTimeout(projectRetryTimers.get(projectId));
    projectRetryTimers.delete(projectId);
    projectSaveQueued.delete(projectId);
    syncedProjects.set(projectId, remoteProject);
    const localProject = useCanvasStore.getState().projects.find((item) => item.id === projectId);
    if (localProject && JSON.stringify({ nodes: localProject.nodes, connections: localProject.connections }) !== JSON.stringify({ nodes: remoteProject.nodes, connections: remoteProject.connections })) {
        const conflictCopy = { ...localProject, id: nanoid(), title: `${localProject.title}（本地冲突副本）`, localOnly: true, flowId: undefined, flowRevision: 0, chatSessions: [], activeChatId: null, updatedAt: new Date().toISOString() };
        useCanvasStore.setState((state) => ({ projects: [...state.projects.map((item) => (item.id === projectId ? remoteProject : item)), conflictCopy] }));
        return;
    }
    useCanvasStore.setState((state) => ({ projects: state.projects.map((item) => (item.id === projectId ? remoteProject : item)) }));
}

async function reconcileCanvasProjects(token: string, remoteProjects: CanvasProject[], localProjects: CanvasProject[]) {
    const remoteById = new Map(remoteProjects.map((project) => [project.id, project]));
    const missingProjects = localProjects.filter((project) => !project.localOnly && !remoteById.has(project.id));
    const existingLocalProjects = localProjects.filter((project) => project.localOnly || remoteById.has(project.id));
    const projects = missingProjects.length
        ? await syncCanvasProjects(token, missingProjects)
              .then((syncedProjects) => mergeCanvasProjects(syncedProjects, existingLocalProjects))
              .catch(() => mergeCanvasProjects(remoteProjects, localProjects))
        : mergeCanvasProjects(remoteProjects, existingLocalProjects);

    localProjects.forEach((project) => {
        const remote = project.localOnly ? undefined : remoteById.get(project.id);
        if (remote && Date.parse(project.updatedAt || "") > Date.parse(remote.updatedAt || "")) {
            queueProjectSave({
                ...project,
                flowId: project.flowId || remote.flowId,
                flowRevision: project.flowRevision ?? remote.flowRevision ?? 0,
            });
        }
    });

    return projects;
}

function cancelProjectSaves(ids: string[]) {
    ids.forEach((id) => {
        const timer = projectSaveTimers.get(id);
        clearTimeout(timer);
        projectSaveTimers.delete(id);
        clearTimeout(projectRetryTimers.get(id));
        projectRetryTimers.delete(id);
        projectSaveQueued.delete(id);
    });
}

const canvasStorage: PersistStorage<CanvasStore> = {
    getItem: async (name) => {
        await waitForUserStoreHydration();
        if (hasGuestCanvasSession()) return guestCanvasStorage.getItem(name);
        const localValue = await localForageStorage.getItem(name);
        if (!localValue) return null;
        const parsed = JSON.parse(localValue) as StorageValue<CanvasStore>;
        queuedPersistState = parsed.state as PersistedCanvasState;
        return parsed;
    },
    setItem: (name, value) => {
        if (skipNextCanvasPersist) {
            skipNextCanvasPersist = false;
            return;
        }
        if (hasGuestCanvasSession()) {
            void guestCanvasStorage.setItem(name, value);
            return;
        }
        const nextState = value.state as PersistedCanvasState;
        if (queuedPersistState && queuedPersistState.projects === nextState.projects) return;
        queuedPersistState = nextState;
        clearTimeout(saveTimer as ReturnType<typeof setTimeout>);
        saveTimer = setTimeout(() => {
            saveTimer = null;
            void localForageStorage.setItem(name, JSON.stringify(value));
        }, 400);
    },
    removeItem: (name) => hasGuestCanvasSession() ? guestCanvasStorage.removeItem(name) : localForageStorage.removeItem(name),
};
// Guest canvas data is intentionally isolated from account-scoped storage; it is never sent to account sync.

export const useCanvasStore = create<CanvasStore>()(
    persist(
        (set, get) => ({
            hydrated: false,
            syncEnabled: false,
            projects: [],
            pendingRestore: null,
            createProject: (title = "未命名画布", options) => {
                const now = new Date().toISOString();
                const id = nanoid();
                const project: CanvasProject = {
                    id,
                    title,
                    createdAt: now,
                    updatedAt: now,
                    flowRevision: 0,
                    nodes: [],
                    connections: [],
                    chatSessions: [],
                    activeChatId: null,
                    agentConfig: options?.agentConfig || null,
                    autoTitlePending: true,
                    pendingAgentRequest: options?.pendingAgentRequest,
                    backgroundMode: "lines",
                    showImageInfo: false,
                    viewport: initialViewport,
                    sidePanel: DEFAULT_CANVAS_SIDE_PANEL,
                    agentPanel: options?.pendingAgentRequest ? { ...DEFAULT_CANVAS_AGENT_PANEL, open: true } : DEFAULT_CANVAS_AGENT_PANEL,
                };
                set((state) => ({
                    projects: [project, ...state.projects],
                }));
                queueProjectSave(project);
                return id;
            },
            importProject: (source) => {
                const now = new Date().toISOString();
                const project: CanvasProject = {
                    id: nanoid(),
                    title: source.title || "导入画布",
                    createdAt: source.createdAt || now,
                    updatedAt: now,
                    flowId: source.flowId,
                    flowRevision: source.flowRevision ?? 0,
                    nodes: source.nodes || [],
                    connections: source.connections || [],
                    chatSessions: source.chatSessions || [],
                    activeChatId: source.activeChatId || null,
                    agentConfig: source.agentConfig || null,
                    autoTitlePending: false,
                    backgroundMode: source.backgroundMode || "lines",
                    showImageInfo: source.showImageInfo || false,
                    viewport: source.viewport || initialViewport,
                    sidePanel: source.sidePanel || DEFAULT_CANVAS_SIDE_PANEL,
                    agentPanel: source.agentPanel || DEFAULT_CANVAS_AGENT_PANEL,
                };
                set((state) => ({
                    projects: [project, ...state.projects],
                }));
                queueProjectSave(project);
                return project.id;
            },
            openProject: (id) => get().projects.find((item) => item.id === id) || null,
            setPendingRestore: (payload) => set({ pendingRestore: payload }),
            consumePendingRestore: (projectId) => {
                const payload = get().pendingRestore;
                if (!payload || payload.projectId !== projectId) return null;
                set({ pendingRestore: null });
                return payload;
            },
            renameProject: (id, title) => {
                const project = get().projects.find((item) => item.id === id);
                if (!project) return;
                const nextProject = {
                    ...project,
                    title: title.trim() || project.title,
                    autoTitlePending: false,
                    updatedAt: new Date().toISOString(),
                };
                set((state) => ({
                    projects: state.projects.map((item) => (item.id === id ? nextProject : item)),
                }));
                queueProjectSave(nextProject);
            },
            deleteProjects: (ids) => {
                cancelProjectSaves(ids);
                set((state) => ({
                    projects: state.projects.filter((project) => !ids.includes(project.id)),
                }));
            },
            updateProject: (id, patch) => {
                const project = get().projects.find((item) => item.id === id);
                if (!project) return;
                const nextProject = {
                    ...project,
                    ...patch,
                    updatedAt: new Date().toISOString(),
                };
                set((state) => ({
                    projects: state.projects.map((item) => (item.id === id ? nextProject : item)),
                }));
                queueProjectSave(nextProject);
            },
            flushProjectSave: async (id) => {
                const project = get().projects.find((item) => item.id === id) || null;
                if (!project || hasGuestCanvasSession() || project.localOnly || !accountCanvasSyncEnabled) { if (project) syncedProjects.set(id, project); return project; }
                const token = useUserStore.getState().token;
                const userId = useUserStore.getState().user?.id || "";
                if (!token || !isCurrentUserSession(token, userId)) return project;
                const sessionId = accountCanvasSyncSessionId;
                clearTimeout(projectSaveTimers.get(id));
                projectSaveTimers.delete(id);
                clearTimeout(projectRetryTimers.get(id));
                projectRetryTimers.delete(id);
                projectSaveQueued.set(id, project);
                const previous = projectSaveInFlight.get(id) || Promise.resolve(null);
                const next = previous.catch(() => null).then(() => persistLatestProject(id, token, userId, sessionId)).catch(async (error: unknown) => {
                    if (error instanceof ApiRequestError && error.status === 409) await refreshProjectAfterConflict(token, userId, id, sessionId);
                    throw error;
                }).finally(() => { if (projectSaveInFlight.get(id) === next) projectSaveInFlight.delete(id); });
                projectSaveInFlight.set(id, next);
                await next;
                if (!isCurrentUserSession(token, userId) || sessionId !== accountCanvasSyncSessionId) throw new Error("账号已切换，请重新发送");
                if (projectSaveQueued.has(id)) return get().flushProjectSave(id);
                return get().projects.find((item) => item.id === id) || null;
            },
            applyAgentProject: (snapshot) => {
                const current = get().projects.find((item) => item.id === snapshot.id);
                if (!current) return null;
                if ((current.flowRevision ?? 0) > (snapshot.flowRevision ?? 0)) return null;
                const baseline = syncedProjects.get(snapshot.id);
                const dirty = baseline && JSON.stringify([current.nodes, current.connections]) !== JSON.stringify([baseline.nodes, baseline.connections]);
                const conflictCopy = dirty && JSON.stringify([current.nodes, current.connections]) !== JSON.stringify([snapshot.nodes, snapshot.connections]) ? { ...current, id: nanoid(), title: `${current.title}（本地冲突副本）`, localOnly: true, flowId: undefined, flowRevision: 0, chatSessions: [], activeChatId: null } : null;
                cancelProjectSaves([snapshot.id]);
                clearTimeout(projectRetryTimers.get(snapshot.id));
                projectRetryTimers.delete(snapshot.id);
                projectSaveQueued.delete(snapshot.id);
                const effective = { ...current, nodes: snapshot.nodes, connections: snapshot.connections, flowId: snapshot.flowId, flowRevision: snapshot.flowRevision };
                set((state) => ({ projects: [...state.projects.map((item) => item.id === snapshot.id ? effective : item), ...(conflictCopy ? [conflictCopy] : [])] }));
                syncedProjects.set(snapshot.id, effective);
                return effective;
            },
            resetAccountState: () => {
                accountCanvasSyncEnabled = false;
                accountCanvasSyncSessionId = 0;
                queuedPersistState = null;
                skipNextCanvasPersist = true;
                clearTimeout(saveTimer as ReturnType<typeof setTimeout>);
                saveTimer = null;
                projectSaveTimers.forEach((timer) => clearTimeout(timer));
                projectSaveTimers.clear();
                projectRetryTimers.forEach((timer) => clearTimeout(timer));
                projectRetryTimers.clear();
                projectSaveQueued.clear();
                projectSaveInFlight.clear();
                syncedProjects.clear();
                set({ projects: [], hydrated: false, syncEnabled: false, pendingRestore: null });
            },
            loadAccountProjects: async (token, userId, syncEnabled) => {
                if (!isCurrentUserSession(token, userId)) return;
                set({ syncEnabled });
                accountCanvasSyncEnabled = syncEnabled;
                accountCanvasSyncSessionId = syncEnabled ? getAccountSyncSessionId() : 0;
                if (!syncEnabled) {
                    try {
                        await useCanvasStore.persist.rehydrate();
                    } finally {
                        skipNextCanvasPersist = false;
                        useCanvasStore.setState({ hydrated: true });
                    }
                    return;
                }
                const hydrateLocalProjects = async () => {
                    try {
                        await useCanvasStore.persist.rehydrate();
                    } catch {
                        return;
                    } finally {
                        skipNextCanvasPersist = false;
                        useCanvasStore.setState({ hydrated: true });
                    }
                };
                const remoteProjects = await listCanvasProjects(token).catch(() => null);
                if (!remoteProjects || !isCurrentUserSession(token, userId)) {
                    if (isCurrentUserSession(token, userId)) await hydrateLocalProjects();
                    return;
                }
                if (saveTimer) clearTimeout(saveTimer);
                saveTimer = null;
                const persisted = await localForageStorage.getItem(CANVAS_STORE_KEY);
                const localCopies = persisted ? (JSON.parse(persisted) as StorageValue<CanvasStore>).state.projects.filter((project) => project.localOnly) : [];
                if (!isCurrentUserSession(token, userId)) return;
                remoteProjects.forEach((project) => syncedProjects.set(project.id, project));
                const nextState = { projects: [...remoteProjects, ...localCopies], hydrated: true };
                queuedPersistState = nextState;
                set(nextState);
                await localForageStorage.setItem(CANVAS_STORE_KEY, JSON.stringify({ state: { projects: nextState.projects }, version: 0 }));
            },
            syncWithRemote: async (token, syncEnabled) => {
                const userId = useUserStore.getState().user?.id || "";
                if (!isCurrentUserSession(token, userId)) return;
                set({ syncEnabled });
                accountCanvasSyncEnabled = syncEnabled;
                accountCanvasSyncSessionId = syncEnabled ? getAccountSyncSessionId() : 0;
                if (!syncEnabled) return;
                const remoteProjects = await listCanvasProjects(token).catch(() => null);
                if (!remoteProjects || !isCurrentUserSession(token, userId)) return;
                const localProjects = get().projects;
                const projects = await reconcileCanvasProjects(token, remoteProjects, localProjects);
                if (!isCurrentUserSession(token, userId)) return;
                if (saveTimer) clearTimeout(saveTimer);
                saveTimer = null;
                const nextState = { projects };
                queuedPersistState = nextState;
                set(nextState);
                await localForageStorage.setItem(CANVAS_STORE_KEY, JSON.stringify({ state: nextState, version: 0 }));
            },
            setSyncEnabled: (enabled: boolean) => {
                set({ syncEnabled: enabled });
                accountCanvasSyncEnabled = enabled;
                accountCanvasSyncSessionId = enabled ? getAccountSyncSessionId() : 0;
            },
        }),
        {
            name: CANVAS_STORE_KEY,
            storage: canvasStorage,
            partialize: (state) =>
                ({
                    projects: state.projects,
                }) as StorageValue<CanvasStore>["state"],
            onRehydrateStorage: () => () => {
                useCanvasStore.setState({ hydrated: true });
            },
        },
    ),
);

export function mergeCanvasProjects(remoteProjects: CanvasProject[], localProjects: CanvasProject[]): CanvasProject[] {
    const projects = new Map<string, CanvasProject>();
    [...localProjects, ...remoteProjects].forEach((project) => {
        const previous = projects.get(project.id);
        if (!previous || Date.parse(project.updatedAt || "") >= Date.parse(previous.updatedAt || "")) {
            projects.set(project.id, project);
        }
    });
    return Array.from(projects.values()).sort((a, b) => Date.parse(b.updatedAt || "") - Date.parse(a.updatedAt || ""));
}

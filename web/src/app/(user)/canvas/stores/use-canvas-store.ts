import { create } from "zustand";
import { persist, type PersistStorage, type StorageValue } from "zustand/middleware";
import { nanoid } from "nanoid";
import { localForageStorage } from "@/lib/localforage-storage";
import { StaleSessionError } from "@/lib/auth-required";
import { listCanvasProjects, getCanvasProjectRevision, getCanvasProject, saveCanvasProject, saveCanvasMetadata, saveCanvasWorkspace, deleteCanvasProjects } from "@/services/api/canvas-tasks";
import { ApiRequestError } from "@/services/api/request";
import { publishBusinessChange } from "@/services/business-events";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { useUserStore } from "@/stores/use-user-store";
import { stableStorageMedia } from "@/lib/storage-media";
import type { CanvasBackgroundMode } from "@/lib/canvas-theme";
import type { CanvasAgentConfig, CanvasAssistantSession, CanvasConnection, CanvasNodeData, CanvasPendingAgentRequest, ViewportTransform } from "../types";
import { applyCanvasWorkspace, canvasContentChanged, canvasMetadataPatch, canvasWorkspacePatch, mergeCanvasProjectSnapshots, mergeCanvasWorkspacePatches, type CanvasMetadataPatch, type CanvasWorkspacePatch } from "../utils/canvas-project-state";
import { detachImageOperation } from "../image-operation";
import type { CanvasGraphState } from "../utils/canvas-graph-state";
import type { CanvasArchiveProject } from "../export-types";
import { canvasGraphChange, canvasGraphProjectCopy } from "../utils/canvas-graph-state";

export type CanvasSidePanelState = { open: boolean; width: number };
export const DEFAULT_CANVAS_SIDE_PANEL: CanvasSidePanelState = { open: false, width: 260 };
export const DEFAULT_CANVAS_AGENT_PANEL: CanvasSidePanelState = { open: false, width: 390 };

export type CanvasProject = {
    id: string;
    graphVersion?: number;
    runtimeRevision?: number;
    graphState?: CanvasGraphState;
    title: string;
    createdAt: string;
    updatedAt: string;
    flowId?: string;
    flowRevision?: number;
    metadataRevision?: number;
    workspaceRevision?: number;
    cover?: { mode: "canvas" } | { mode: "image"; nodeId: string };
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    chatSessions: CanvasAssistantSession[];
    activeChatId: string | null;
    agentConfig: CanvasAgentConfig | null;
    autoTitlePending: boolean;
    assistantDraft?: { prompt: string; referenceIds: string[] };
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
export type CanvasProjectPatch = Partial<Pick<CanvasProject, "title" | "nodes" | "connections" | "chatSessions" | "activeChatId" | "agentConfig" | "autoTitlePending" | "assistantDraft" | "backgroundMode" | "showImageInfo" | "viewport" | "sidePanel" | "agentPanel" | "pendingAgentRequest" | "cover">>;
type CanvasSaveResult = CanvasProject | null;
export type CanvasConflict = { reason: "conflict" | "deleted"; draft: CanvasProject };
type CanvasEditorGuard = { isEditing: () => boolean; captureDraft: (project: CanvasProject) => CanvasProject };
type CanvasStore = {
    hydrated: boolean;
    syncEnabled: boolean;
    projects: CanvasProject[];
    unsavedProjects: Record<string, CanvasProject>;
    pendingRestore: CanvasRestoreMediaPayload | null;
    conflicts: Record<string, CanvasConflict>;
    failedDrafts: Record<string, CanvasProject>;
    remoteUpdates: Record<string, CanvasProject | null>;
    remoteSnapshotVersions: Record<string, number>;
    workspaceDrafts: Record<string, CanvasWorkspacePatch>;
    workspaceErrors: Record<string, string>;
    updateWorkspace: (id: string, patch: CanvasWorkspacePatch) => Promise<void>;
    retryWorkspaceSync: (id: string) => Promise<void>;
    updateMetadata: (id: string, patch: CanvasMetadataPatch, expectedRevision?: number) => Promise<void>;
    registerEditorGuard: (id: string, guard: CanvasEditorGuard) => () => void;
    refreshRemoteProjects: (id: string) => Promise<void>;
    loadLatestProject: (id: string) => Promise<CanvasSaveResult>;
    saveConflictAsProject: (id: string) => Promise<string>;
    createProject: (title?: string, options?: { agentConfig?: CanvasAgentConfig; pendingAgentRequest?: CanvasPendingAgentRequest }) => Promise<string>;
    importProject: (project: Partial<CanvasArchiveProject>) => Promise<string>;
    addCloudProject: (project: CanvasProject) => CanvasProject;
    openProject: (id: string) => CanvasSaveResult;
    renameProject: (id: string, title: string, expectedRevision?: number) => Promise<void>;
    deleteProjects: (ids: string[]) => Promise<void>;
    updateProject: (id: string, patch: CanvasProjectPatch | ((project: CanvasProject) => CanvasProjectPatch)) => Promise<void>;
    setPendingRestore: (payload: CanvasRestoreMediaPayload | null) => void;
    consumePendingRestore: (projectId: string) => CanvasRestoreMediaPayload | null;
    flushProjectSave: (id: string) => Promise<CanvasSaveResult>;
    applyAgentProject: (snapshot: CanvasProject) => CanvasSaveResult;
    resetAccountState: () => void;
    loadAccountProjects: (token: string, userId: string, syncEnabled: boolean) => Promise<void>;
};

const initialViewport: ViewportTransform = { x: 0, y: 0, k: 1 };
const CANVAS_STORE_KEY = "infinite-canvas:canvas_store";
const projectWrites = new Map<string, Promise<CanvasSaveResult>>();
const workspaceWrites = new Map<string, Promise<void>>();
const workspaceQueued = new Map<string, CanvasWorkspacePatch>();
const metadataWrites = new Map<string, Promise<CanvasProject>>();
let accountEpoch = 0;
let persistedProjects: CanvasProject[] | null = null;
let persistedUnsaved: Record<string, CanvasProject> | null = null;
let canvasPersist: Promise<unknown> = Promise.resolve();
let skipNextCanvasPersist = false;
const editorGuards = new Map<string, CanvasEditorGuard>();
let remoteReadVersion = 0;
let remoteRefresh: { id: string; sessionVersion: number; promise: Promise<void> } | null = null;

function captureProjectDraft(project: CanvasProject) {
    return editorGuards.get(project.id)?.captureDraft(project) || project;
}

function projectIsProtected(id: string) {
    const state = useCanvasStore.getState();
    return Boolean(projectWrites.has(id) || state.conflicts[id] || state.failedDrafts[id] || state.workspaceDrafts[id] || editorGuards.get(id)?.isEditing());
}

function conflictError(deleted = false) {
    return new Error(deleted ? "画布已在其他设备删除，请将草稿另存为新项目" : "画布已有新版本，请加载最新版本或另存当前草稿");
}

function commitCanvasMetadata(id: string, patch: CanvasMetadataPatch, expectedRevision?: number) {
    if (useCanvasStore.getState().unsavedProjects[id]) {
        return commitCanvasProject(id, (current) => ({ ...current!, ...patch } as CanvasProject));
    }
    const token = useUserStore.getState().requireLogin();
    const { user, sessionVersion } = useUserStore.getState();
    const epoch = accountEpoch;
    const operation = (metadataWrites.get(id) || Promise.resolve()).catch(() => null).then(async () => {
        if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
        const current = useCanvasStore.getState().projects.find((project) => project.id === id);
        if (!current) throw new Error("画布不存在，请刷新后重试");
        const saved = stableStorageMedia(await saveCanvasMetadata(token, id, expectedRevision ?? current.metadataRevision ?? 0, patch));
        if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
        useCanvasStore.setState((state) => ({ projects: state.projects.map((project) => project.id === id ? mergeCanvasProjectSnapshots(project, { ...saved, flowRevision: project.flowRevision }) : project) }));
        publishBusinessChange("canvas", { id, metadataRevision: saved.metadataRevision });
        return saved;
    });
    metadataWrites.set(id, operation);
    void operation.then(() => { if (metadataWrites.get(id) === operation) metadataWrites.delete(id); }, () => { if (metadataWrites.get(id) === operation) metadataWrites.delete(id); });
    return operation;
}

function drainCanvasWorkspace(id: string) {
    const running = workspaceWrites.get(id);
    if (running) return running;
    const token = useUserStore.getState().requireLogin();
    const { user, sessionVersion } = useUserStore.getState();
    const epoch = accountEpoch;
    const operation = Promise.resolve().then(async () => {
        while (workspaceQueued.has(id)) {
            if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const patch = workspaceQueued.get(id)!;
            workspaceQueued.delete(id);
            try {
                const before = useCanvasStore.getState().projects.find((project) => project.id === id);
                const saved = stableStorageMedia(await saveCanvasWorkspace(token, id, patch, before));
                if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
                useCanvasStore.setState((state) => {
                    const workspaceDrafts = { ...state.workspaceDrafts };
                    const workspaceErrors = { ...state.workspaceErrors };
                    const queued = workspaceQueued.get(id);
                    if (queued) workspaceDrafts[id] = queued;
                    else delete workspaceDrafts[id];
                    delete workspaceErrors[id];
                    return { projects: state.projects.map((project) => project.id === id ? mergeCanvasProjectSnapshots(project, { ...saved, flowRevision: project.flowRevision }) : project), workspaceDrafts, workspaceErrors };
                });
                publishBusinessChange("canvas", { id, workspaceRevision: saved.workspaceRevision });
            } catch (error) {
                if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
                const pending = mergeCanvasWorkspacePatches(patch, workspaceQueued.get(id) || {});
                workspaceQueued.set(id, pending);
                useCanvasStore.setState((state) => ({ workspaceDrafts: { ...state.workspaceDrafts, [id]: pending }, workspaceErrors: { ...state.workspaceErrors, [id]: error instanceof Error ? error.message : "工作区同步失败，请重试" } }));
                throw error;
            }
        }
    });
    workspaceWrites.set(id, operation);
    void operation.then(() => { if (workspaceWrites.get(id) === operation) workspaceWrites.delete(id); }, () => { if (workspaceWrites.get(id) === operation) workspaceWrites.delete(id); });
    return operation;
}

// Functional content edits are serialized against the latest acknowledgment, never a preview.
function commitCanvasProject(id: string, build: (current: CanvasSaveResult) => CanvasProject,
    persistEmpty = false): Promise<CanvasSaveResult> {
    const token = useUserStore.getState().requireLogin();
    const { user, sessionVersion } = useUserStore.getState();
    const epoch = accountEpoch;
    const previous = projectWrites.get(id) || Promise.resolve(null);
    const operation = previous.catch(() => null).then(async () => {
        if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
        const state = useCanvasStore.getState();
        const acknowledged = state.projects.find((item) => item.id === id) || null;
        const current = state.conflicts[id]?.draft || state.failedDrafts[id] || acknowledged || state.unsavedProjects[id] || null;
        const candidate = stableStorageMedia(build(current));
        if (state.unsavedProjects[id] && !persistEmpty && !candidate.nodes.length &&
            !candidate.connections.length && !candidate.pendingAgentRequest &&
            !candidate.chatSessions.some((session) => session.messages.length)) {
            useCanvasStore.setState((latest) => ({ unsavedProjects: { ...latest.unsavedProjects, [id]: candidate } }));
            await canvasPersist;
            return candidate;
        }
        const delta = acknowledged?.graphVersion === 1 ? canvasGraphChange(acknowledged, candidate) : null;
        const contentChanged = delta ? Boolean(delta.nodes.length || delta.edges.length || delta.deleteNodeIds.length ||
            delta.deleteEdgeIds.length || delta.configJson !== undefined) : !acknowledged || canvasContentChanged(acknowledged, candidate);
        const workspace = acknowledged ? canvasWorkspacePatch(acknowledged, candidate) : {};
        if (delta) { delete workspace.nodeLayouts; delete workspace.nodeRuntime; }
        const metadata = acknowledged ? canvasMetadataPatch(acknowledged, candidate) : {};
        if (contentChanged) {
            const conflict = state.conflicts[id];
            if (conflict || Object.hasOwn(state.remoteUpdates, id)) {
                const draft = captureProjectDraft(candidate);
                const deleted = conflict?.reason === "deleted" || state.remoteUpdates[id] === null;
                useCanvasStore.setState((latest) => ({ conflicts: { ...latest.conflicts, [id]: { reason: deleted ? "deleted" : "conflict", draft } } }));
                throw conflictError(deleted);
            }
            try {
                const saved = stableStorageMedia(await saveCanvasProject(token, candidate, {
                    before: acknowledged || undefined, create: !acknowledged && candidate.graphVersion === 1,
                }));
                if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
                useCanvasStore.setState((latest) => {
                    const failedDrafts = { ...latest.failedDrafts };
                    const unsavedProjects = { ...latest.unsavedProjects };
                    delete unsavedProjects[id];
                    delete failedDrafts[id];
                    return { projects: latest.projects.some((item) => item.id === id) ? latest.projects.map((item) => item.id === id ? mergeCanvasProjectSnapshots(item, saved) : item) : [saved, ...latest.projects], failedDrafts, unsavedProjects };
                });
                publishBusinessChange("canvas", { id, revision: saved.flowRevision });
            } catch (error) {
                if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
                const draft = captureProjectDraft(candidate);
                useCanvasStore.setState((latest) => ({
                    failedDrafts: { ...latest.failedDrafts, [id]: draft },
                    ...(error instanceof ApiRequestError && (error.status === 409 || error.status === 404) ? { conflicts: { ...latest.conflicts, [id]: { reason: error.status === 404 ? "deleted" : "conflict", draft } } } : {}),
                }));
                throw error;
            }
        }
        // New-node geometry/runtime was seeded by content creation; only existing IDs are patched here.
        await Promise.all([
            Object.keys(metadata).length ? commitCanvasMetadata(id, metadata) : undefined,
            Object.keys(workspace).length ? useCanvasStore.getState().updateWorkspace(id, workspace) : undefined,
        ]);
        return useCanvasStore.getState().projects.find((project) => project.id === id)!;
    });
    projectWrites.set(id, operation);
    void operation.then(() => { if (projectWrites.get(id) === operation) projectWrites.delete(id); }, () => { if (projectWrites.get(id) === operation) projectWrites.delete(id); });
    return operation;
}

const canvasStorage: PersistStorage<CanvasStore> = {
    getItem: async (name) => {
        const { token, user, sessionVersion } = useUserStore.getState();
        const epoch = accountEpoch;
        if (!token || !user?.id) return null;
        const value = await localForageStorage.getItem(name);
        if (!value || epoch !== accountEpoch || sessionVersion !== useUserStore.getState().sessionVersion || !isCurrentUserSession(token, user.id)) return null;
        const parsed = JSON.parse(value) as StorageValue<CanvasStore>;
        persistedProjects = parsed.state.projects;
        persistedUnsaved = parsed.state.unsavedProjects || {};
        return parsed;
    },
    setItem: (name, value) => {
        if (skipNextCanvasPersist) { skipNextCanvasPersist = false; return; }
        const { token, user } = useUserStore.getState();
        if (!token || !user?.id || (persistedProjects === value.state.projects && persistedUnsaved === value.state.unsavedProjects)) return;
        persistedProjects = value.state.projects;
        persistedUnsaved = value.state.unsavedProjects;
        canvasPersist = Promise.resolve(localForageStorage.setItem(name, JSON.stringify(value)));
        return canvasPersist.then(() => undefined);
    },
    removeItem: (name) => localForageStorage.removeItem(name),
};

export const useCanvasStore = create<CanvasStore>()(
    persist<CanvasStore>((set, get) => ({
        hydrated: false,
        syncEnabled: false,
        projects: [],
        unsavedProjects: {},
        pendingRestore: null,
        conflicts: {},
        failedDrafts: {},
        remoteUpdates: {},
        remoteSnapshotVersions: {},
        workspaceDrafts: {},
        workspaceErrors: {},
        updateWorkspace: async (id, patch) => {
            useUserStore.getState().requireLogin();
            if (get().projects.find((project) => project.id === id)?.graphVersion === 1 && patch.nodeLayouts) {
                await commitCanvasProject(id, (current) => applyCanvasWorkspace(current!, patch));
                return;
            }
            if (get().projects.find((project) => project.id === id)?.graphVersion === 1) {
                const { nodeRuntime: _runtime, ...view } = patch;
                patch = view;
            }
            if (get().unsavedProjects[id]) {
                await commitCanvasProject(id, (current) => applyCanvasWorkspace(current!, patch));
                return;
            }
            if (!get().projects.some((project) => project.id === id)) throw new Error("画布不存在，请刷新后重试");
            if (!Object.keys(patch).length) return;
            patch = stableStorageMedia(patch);
            workspaceQueued.set(id, mergeCanvasWorkspacePatches(workspaceQueued.get(id) || {}, patch));
            set((state) => ({ workspaceDrafts: { ...state.workspaceDrafts, [id]: mergeCanvasWorkspacePatches(state.workspaceDrafts[id] || {}, patch) } }));
            if (get().workspaceErrors[id]) throw new Error(get().workspaceErrors[id]);
            await drainCanvasWorkspace(id);
        },
        retryWorkspaceSync: async (id) => {
            useUserStore.getState().requireLogin();
            const draft = get().workspaceDrafts[id];
            if (!draft) return;
            if (!get().projects.some((project) => project.id === id)) throw new Error("画布不存在，请刷新后重试");
            workspaceQueued.set(id, mergeCanvasWorkspacePatches(draft, workspaceQueued.get(id) || {}));
            set((state) => { const workspaceErrors = { ...state.workspaceErrors }; delete workspaceErrors[id]; return { workspaceErrors }; });
            await drainCanvasWorkspace(id);
        },
        registerEditorGuard: (id, guard) => {
            editorGuards.set(id, guard);
            return () => { if (editorGuards.get(id) === guard) editorGuards.delete(id); };
        },
        refreshRemoteProjects: (id) => {
            const { token, user, sessionVersion } = useUserStore.getState();
            const projectAtRead = get().projects.find((project) => project.id === id);
            if (!id || !token || !user?.id || !get().hydrated || !projectAtRead ||
                get().conflicts[id]?.reason === "deleted") return Promise.resolve();
            if (remoteRefresh?.id === id && remoteRefresh.sessionVersion === sessionVersion) return remoteRefresh.promise;
            const readVersion = ++remoteReadVersion;
            const guard = editorGuards.get(id);
            const isCurrent = () => readVersion === remoteReadVersion && isCurrentUserSession(token, user.id) &&
                sessionVersion === useUserStore.getState().sessionVersion && editorGuards.get(id) === guard;
            const refresh = async () => {
                const revision = await getCanvasProjectRevision(token, id);
                if (!isCurrent()) return;
                const current = get().projects.find((project) => project.id === id);
                if (!current) return;
                const pending = get().remoteUpdates[id];
                const changed = revision && (["flowRevision", "metadataRevision", "workspaceRevision", "runtimeRevision"] as const)
                    .some((key) => (revision[key] ?? 0) > Math.max(current[key] ?? 0, pending?.[key] ?? 0));
                if (revision && !changed && (!pending || projectIsProtected(id))) return;
                const latest = !revision ? null : changed ? await getCanvasProject(token, id) : pending!;
                if (!isCurrent()) return;
                set((state) => {
                    const remoteUpdates = { ...state.remoteUpdates };
                    const conflicts = { ...state.conflicts };
                    const remoteSnapshotVersions = { ...state.remoteSnapshotVersions };
                    const projects = state.projects.flatMap((current) => {
                        if (current.id !== id) return [current];
                        if (latest) {
                            const contentAdvanced = (latest.flowRevision ?? 0) > (current.flowRevision ?? 0);
                            if (contentAdvanced && projectIsProtected(current.id)) {
                                const pending = remoteUpdates[current.id];
                                remoteUpdates[current.id] = pending ? mergeCanvasProjectSnapshots(pending, latest) : latest;
                                return [mergeCanvasProjectSnapshots(current, { ...latest, flowRevision: current.flowRevision })];
                            }
                            const changed = contentAdvanced || (latest.metadataRevision ?? 0) > (current.metadataRevision ?? 0) ||
                                (latest.workspaceRevision ?? 0) > (current.workspaceRevision ?? 0) ||
                                (latest.runtimeRevision ?? 0) > (current.runtimeRevision ?? 0);
                            if (!changed) return [current];
                            if (contentAdvanced) {
                                delete remoteUpdates[current.id];
                                remoteSnapshotVersions[current.id] = (remoteSnapshotVersions[current.id] || 0) + 1;
                            }
                            return [mergeCanvasProjectSnapshots(current, latest)];
                        }
                        if (projectAtRead !== current) return [current];
                        if (projectIsProtected(current.id) || editorGuards.has(current.id)) {
                            remoteUpdates[current.id] = null;
                            conflicts[current.id] = { reason: "deleted", draft: captureProjectDraft(applyCanvasWorkspace(conflicts[current.id]?.draft || state.failedDrafts[current.id] || current, state.workspaceDrafts[current.id] || {})) };
                            return [current];
                        }
                        delete remoteUpdates[current.id];
                        remoteSnapshotVersions[current.id] = (remoteSnapshotVersions[current.id] || 0) + 1;
                        return [];
                    });
                    return { projects, remoteUpdates, conflicts, remoteSnapshotVersions };
                });
            };
            const promise = refresh().finally(() => { if (remoteRefresh?.promise === promise) remoteRefresh = null; });
            remoteRefresh = { id, sessionVersion, promise };
            return promise;
        },
        loadLatestProject: async (id) => {
            const token = useUserStore.getState().requireLogin();
            if (get().unsavedProjects[id]) return get().unsavedProjects[id];
            const { user, sessionVersion } = useUserStore.getState();
            const epoch = accountEpoch;
            remoteReadVersion += 1;
            await Promise.all([projectWrites.get(id)?.catch(() => null), workspaceWrites.get(id)?.catch(() => null), metadataWrites.get(id)?.catch(() => null)]);
            const incoming = await getCanvasProject(token, id);
            if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const current = get().projects.find((project) => project.id === id);
            const latest = incoming && current ? mergeCanvasProjectSnapshots(current, incoming) : incoming;
            workspaceQueued.delete(id);
            set((state) => {
                const conflicts = { ...state.conflicts };
                const failedDrafts = { ...state.failedDrafts };
                const remoteUpdates = { ...state.remoteUpdates };
                const workspaceDrafts = { ...state.workspaceDrafts };
                const workspaceErrors = { ...state.workspaceErrors };
                delete workspaceDrafts[id];
                delete workspaceErrors[id];
                delete conflicts[id];
                delete failedDrafts[id];
                delete remoteUpdates[id];
                return { projects: latest ? state.projects.some((project) => project.id === id) ? state.projects.map((project) => project.id === id ? latest : project) : [latest, ...state.projects] : state.projects.filter((project) => project.id !== id), conflicts, failedDrafts, remoteUpdates, workspaceDrafts, workspaceErrors, remoteSnapshotVersions: { ...state.remoteSnapshotVersions, [id]: (state.remoteSnapshotVersions[id] || 0) + 1 } };
            });
            return latest;
        },
        saveConflictAsProject: async (id) => {
            const token = useUserStore.getState().requireLogin();
            const { user, sessionVersion } = useUserStore.getState();
            const epoch = accountEpoch;
            await projectWrites.get(id)?.catch(() => null);
            if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            const state = get();
            const source = state.conflicts[id]?.draft || state.failedDrafts[id] || state.projects.find((project) => project.id === id);
            if (!source) throw new Error("没有可另存的画布草稿");
            const draft = captureProjectDraft(applyCanvasWorkspace(source, state.workspaceDrafts[id] || {}));
            const now = new Date().toISOString();
            const copy: CanvasProject = draft.graphVersion === 1
                ? { ...canvasGraphProjectCopy(draft, nanoid(), nanoid), title: `${draft.title}（草稿副本）` }
                : { ...draft, nodes: draft.nodes.map((node) => detachImageOperation(node)), id: nanoid(), title: `${draft.title}（草稿副本）`, flowId: undefined, flowRevision: 0, metadataRevision: 0, workspaceRevision: 0, createdAt: now, updatedAt: now, pendingAgentRequest: undefined, autoTitlePending: false };
            const saved = await commitCanvasProject(copy.id, () => copy);
            if (!saved) throw new Error("画布副本尚未确认保存");
            return saved.id;
        },
        createProject: async (title = "未命名画布", options) => {
            useUserStore.getState().requireLogin();
            const epoch = accountEpoch;
            const now = new Date().toISOString();
            const project: CanvasProject = {
                id: nanoid(), title, createdAt: now, updatedAt: now, flowRevision: 0,
                nodes: [], connections: [], chatSessions: [], activeChatId: null,
                agentConfig: options?.agentConfig || null, autoTitlePending: true,
                pendingAgentRequest: options?.pendingAgentRequest, backgroundMode: "dots", showImageInfo: false,
                viewport: initialViewport, sidePanel: DEFAULT_CANVAS_SIDE_PANEL,
                agentPanel: options?.pendingAgentRequest ? { ...DEFAULT_CANVAS_AGENT_PANEL, open: true } : DEFAULT_CANVAS_AGENT_PANEL,
            };
            set((state) => ({ unsavedProjects: { ...state.unsavedProjects, [project.id]: project } }));
            await canvasPersist;
            if (epoch !== accountEpoch) throw new StaleSessionError();
            if (project.pendingAgentRequest) await commitCanvasProject(project.id, () => project);
            return project.id;
        },
        importProject: async (source) => {
            source = stableStorageMedia(source);
            const now = new Date().toISOString();
            let project: CanvasProject = {
                id: nanoid(), title: source.title || "导入画布", createdAt: now, updatedAt: now, flowRevision: 0,
                cover: source.cover,
                assistantDraft: source.assistantDraft,
                nodes: (source.nodes || []).map((node) => detachImageOperation(node)), connections: source.connections || [], chatSessions: source.chatSessions || [], activeChatId: source.activeChatId || null,
                agentConfig: source.agentConfig || null, autoTitlePending: false,
                backgroundMode: source.backgroundMode || "dots", showImageInfo: source.showImageInfo || false,
                viewport: source.viewport || initialViewport, sidePanel: source.sidePanel || DEFAULT_CANVAS_SIDE_PANEL, agentPanel: source.agentPanel || DEFAULT_CANVAS_AGENT_PANEL,
            };
            if (source.graphVersion === 1) project = canvasGraphProjectCopy({ ...project,
                graphVersion: 1, graphState: source.graphState }, project.id, nanoid);
            const saved = await commitCanvasProject(project.id, () => project);
            if (!saved) throw new Error("导入画布尚未确认保存");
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
        openProject: (id) => { useUserStore.getState().requireLogin(); return get().projects.find((item) => item.id === id) || get().unsavedProjects[id] || null; },
        updateMetadata: async (id, patch, expectedRevision) => {
            if (Object.keys(patch).length) await commitCanvasMetadata(id, stableStorageMedia(patch), expectedRevision);
        },
        renameProject: async (id, title, expectedRevision) => {
            const current = get().openProject(id);
            if (!current) throw new Error("画布不存在，请刷新后重试");
            const patch = canvasMetadataPatch(current, { ...current, title: title.trim() || current.title, autoTitlePending: false });
            if (Object.keys(patch).length) await commitCanvasMetadata(id, patch, expectedRevision);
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
            const epoch = accountEpoch;
            const operation = Promise.all(ids.flatMap((id) => [projectWrites.get(id)?.catch(() => null), workspaceWrites.get(id)?.catch(() => null), metadataWrites.get(id)?.catch(() => null)])).then(async () => {
                if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
                const savedIds = ids.filter((id) => !get().unsavedProjects[id]);
                if (savedIds.length) await deleteCanvasProjects(savedIds);
                if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
                set((state) => {
                    const conflicts = { ...state.conflicts };
                    const unsavedProjects = { ...state.unsavedProjects };
                    const failedDrafts = { ...state.failedDrafts };
                    const remoteUpdates = { ...state.remoteUpdates };
                    const workspaceDrafts = { ...state.workspaceDrafts };
                    const workspaceErrors = { ...state.workspaceErrors };
                    for (const id of ids) {
                        delete unsavedProjects[id];
                        delete conflicts[id];
                        delete failedDrafts[id];
                        delete remoteUpdates[id];
                        workspaceQueued.delete(id);
                        delete workspaceDrafts[id];
                        delete workspaceErrors[id];
                    }
                    return { projects: state.projects.filter((item) => !ids.includes(item.id)), unsavedProjects, conflicts, failedDrafts, remoteUpdates, workspaceDrafts, workspaceErrors };
                });
                savedIds.forEach((id) => publishBusinessChange("canvas", { id, deleted: true }));
                return null;
            });
            ids.forEach((id) => projectWrites.set(id, operation));
            try { await operation; } finally { ids.forEach((id) => { if (projectWrites.get(id) === operation) projectWrites.delete(id); }); }
        },
        flushProjectSave: async (id) => {
            const token = useUserStore.getState().requireLogin();
            const { user, sessionVersion } = useUserStore.getState();
            const epoch = accountEpoch;
            await projectWrites.get(id);
            if (get().unsavedProjects[id]) await commitCanvasProject(id, (current) => current!, true);
            if (epoch !== accountEpoch || !isCurrentUserSession(token, user!.id) || sessionVersion !== useUserStore.getState().sessionVersion) throw new StaleSessionError();
            if (get().conflicts[id] || Object.hasOwn(get().remoteUpdates, id)) throw conflictError(get().conflicts[id]?.reason === "deleted" || get().remoteUpdates[id] === null);
            return get().projects.find((item) => item.id === id) || null;
        },
        applyAgentProject: (snapshot) => {
            const current = get().projects.find((item) => item.id === snapshot.id);
            if (!current) return null;
            const contentAdvanced = (snapshot.flowRevision ?? 0) > (current.flowRevision ?? 0);
            if (!contentAdvanced && (snapshot.metadataRevision ?? 0) <= (current.metadataRevision ?? 0) && (snapshot.workspaceRevision ?? 0) <= (current.workspaceRevision ?? 0)) return null;
            if (contentAdvanced && (get().conflicts[snapshot.id] || get().failedDrafts[snapshot.id] || Object.hasOwn(get().remoteUpdates, snapshot.id) || projectWrites.has(snapshot.id))) {
                set((state) => ({
                    remoteUpdates: { ...state.remoteUpdates, [snapshot.id]: state.remoteUpdates[snapshot.id] ? mergeCanvasProjectSnapshots(state.remoteUpdates[snapshot.id]!, snapshot) : snapshot },
                    projects: state.projects.map((project) => project.id === snapshot.id ? mergeCanvasProjectSnapshots(project, { ...snapshot, flowRevision: project.flowRevision }) : project),
                }));
                publishBusinessChange("canvas", { id: snapshot.id, revision: snapshot.flowRevision });
                return null;
            }
            const effective = mergeCanvasProjectSnapshots(current, snapshot);
            set((state) => ({ projects: state.projects.map((item) => item.id === snapshot.id ? effective : item) }));
            publishBusinessChange("canvas", { id: snapshot.id, revision: snapshot.flowRevision });
            return contentAdvanced ? effective : null;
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
            workspaceWrites.clear();
            workspaceQueued.clear();
            metadataWrites.clear();
            accountEpoch += 1;
            persistedProjects = null;
            persistedUnsaved = null;
            remoteReadVersion += 1;
            remoteRefresh = null;
            editorGuards.clear();
            skipNextCanvasPersist = true;
            set({ projects: [], unsavedProjects: {}, hydrated: false, syncEnabled: false, pendingRestore: null, conflicts: {}, failedDrafts: {}, remoteUpdates: {}, remoteSnapshotVersions: {}, workspaceDrafts: {}, workspaceErrors: {} });
        },
        loadAccountProjects: async (token, userId, _syncEnabled) => {
            if (!isCurrentUserSession(token, userId)) return;
            const epoch = accountEpoch;
            if (get().hydrated) {
                if (epoch === accountEpoch && isCurrentUserSession(token, userId)) set({ syncEnabled: true });
                return;
            }
            const readVersion = ++remoteReadVersion;
            const projectsAtRead = new Map(get().projects.map((project) => [project.id, project]));
            await useCanvasStore.persist.rehydrate();
            if (epoch !== accountEpoch || !isCurrentUserSession(token, userId)) return;
            try {
                const projects = await listCanvasProjects(token);
                if (epoch !== accountEpoch || readVersion !== remoteReadVersion || !isCurrentUserSession(token, userId)) return;
                set((state) => {
                    const remoteById = new Map(projects.map((project) => [project.id, project]));
                    const merged = state.projects.flatMap((current) => {
                        const incoming = remoteById.get(current.id);
                        remoteById.delete(current.id);
                        return incoming ? [mergeCanvasProjectSnapshots(current, incoming)] : projectsAtRead.get(current.id) !== current ? [current] : [];
                    });
                    return { projects: [...remoteById.values(), ...merged], hydrated: true, syncEnabled: true };
                });
            } catch (error) {
                if (epoch !== accountEpoch || readVersion !== remoteReadVersion || !isCurrentUserSession(token, userId)) return;
                await useCanvasStore.persist.rehydrate();
                if (epoch === accountEpoch && readVersion === remoteReadVersion && isCurrentUserSession(token, userId)) set({ hydrated: true, syncEnabled: false });
                throw error;
            }
        },
    }), {
        name: CANVAS_STORE_KEY,
        storage: canvasStorage,
        skipHydration: true,
        partialize: (state) => ({ projects: stableStorageMedia(state.projects),
            unsavedProjects: stableStorageMedia(state.unsavedProjects) }) as unknown as StorageValue<CanvasStore>["state"],
    }),
);

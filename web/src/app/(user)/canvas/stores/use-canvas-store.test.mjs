import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import ts from "typescript";

const require = createRequire(import.meta.url);
const compiledStore = ts.transpileModule(readFileSync(new URL("./use-canvas-store.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const stateExports = {};
const compiledState = ts.transpileModule(readFileSync(new URL("../utils/canvas-project-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
new Function("exports", compiledState)(stateExports);
const { applyCanvasWorkspace, canvasContentChanged, canvasWorkspacePatch, mergeCanvasWorkspacePatches, mergeCanvasProjectSnapshots } = stateExports;
const graphExports = {};
new Function("require", "exports", ts.transpileModule(readFileSync(new URL("../utils/canvas-graph-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(() => stateExports, graphExports);
const operationExports = {};
new Function("exports", ts.transpileModule(readFileSync(new URL("../image-operation.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(operationExports);

function project(id = "canvas", revision = 1) {
    return {
        id, title: "已确认画布", createdAt: "2026-01-01", updatedAt: "2026-01-01", flowId: "original-flow", flowRevision: revision, metadataRevision: 1, workspaceRevision: 1,
        nodes: [{ id: "node", title: "已确认节点", type: "text", position: { x: 0, y: 0 }, width: 100, height: 100, metadata: { content: "confirmed" } }],
        connections: [], chatSessions: [], activeChatId: null, agentConfig: null, autoTitlePending: false,
        backgroundMode: "dots", showImageInfo: false, viewport: { x: 0, y: 0, k: 1 }, sidePanel: { open: false, width: 260 }, agentPanel: { open: false, width: 390 },
    };
}

function setup(initial = [project()]) {
    class ApiRequestError extends Error {
        constructor(status) { super(status === 409 ? "版本冲突" : "画布已删除"); this.status = status; }
    }
    class StaleSessionError extends Error {}
    const account = { token: "token-a", user: { id: "user-a" }, sessionVersion: 1, requireLogin() { return this.token; } };
    const server = new Map(initial.map((value) => [value.id, structuredClone(value)]));
    const deleted = new Set();
    const saves = [];
    const workspaceSaves = [];
    const metadataSaves = [];
    const events = [];
    const cache = [];
    const reads = [];
    let nextId = 0;
    const api = {
        listCanvasProjects: async () => { reads.push({ kind: "list" }); return structuredClone([...server.values()]); },
        getCanvasProjectRevision: async (_token, id) => {
            reads.push({ kind: "revision", id });
            const current = server.get(id);
            if (!current) return null;
            const { flowRevision, metadataRevision, workspaceRevision, runtimeRevision } = current;
            return { id, flowRevision, metadataRevision, workspaceRevision, runtimeRevision };
        },
        getCanvasProject: async (_token, id) => { reads.push({ kind: "project", id }); return structuredClone(server.get(id) || null); },
        saveCanvasProject: async (_token, candidate) => {
            saves.push(structuredClone(candidate));
            if (deleted.has(candidate.id)) throw new ApiRequestError(404);
            const current = server.get(candidate.id);
            if ((current?.flowRevision || 0) !== (candidate.flowRevision || 0)) throw new ApiRequestError(409);
            const saved = current ? mergeCanvasProjectSnapshots(current, { ...structuredClone(candidate), metadataRevision: current.metadataRevision, workspaceRevision: current.workspaceRevision, flowRevision: current.flowRevision + (canvasContentChanged(current, candidate) ? 1 : 0) }) : { ...structuredClone(candidate), flowRevision: 1, metadataRevision: 1, workspaceRevision: 1 };
            server.set(saved.id, saved);
            return structuredClone(saved);
        },
        saveCanvasWorkspace: async (_token, id, patch) => {
            workspaceSaves.push(structuredClone(patch));
            const current = server.get(id);
            if (!current) throw new ApiRequestError(404);
            for (const nodeId of [...Object.keys(patch.nodeLayouts || {}), ...Object.keys(patch.nodeRuntime || {})]) {
                if (!current.nodes.some((node) => node.id === nodeId)) throw new Error("Unknown node");
            }
            const saved = { ...applyCanvasWorkspace(current, patch), workspaceRevision: current.workspaceRevision + 1 };
            server.set(id, structuredClone(saved));
            return structuredClone(saved);
        },
        saveCanvasMetadata: async (_token, id, revision, patch) => {
            metadataSaves.push({ revision, patch: structuredClone(patch) });
            const current = server.get(id);
            if (!current) throw new ApiRequestError(404);
            if (revision !== current.metadataRevision) throw new ApiRequestError(409);
            const saved = { ...current, ...structuredClone(patch), metadataRevision: revision + 1 };
            server.set(id, structuredClone(saved));
            return structuredClone(saved);
        },
        deleteCanvasProjects: async (ids) => { for (const id of ids) { server.delete(id); deleted.add(id); } },
    };
    const dependencies = {
        zustand: require("zustand"),
        "zustand/middleware": require("zustand/middleware"),
        nanoid: { nanoid: () => `copy-${++nextId}` },
        "@/lib/localforage-storage": { localForageStorage: { getItem: async () => null, setItem: async (_name, value) => { cache.push(JSON.parse(value)); }, removeItem: async () => {} } },
        "@/lib/auth-required": { StaleSessionError },
        "@/services/api/canvas-tasks": api,
        "@/services/api/request": { ApiRequestError },
        "@/services/business-events": { publishBusinessChange: (...args) => events.push(args) },
        "@/lib/user-scoped-storage": { isCurrentUserSession: (token, id) => account.token === token && account.user?.id === id },
        "@/stores/use-user-store": { useUserStore: { getState: () => account } },
        "@/lib/storage-media": { stableStorageMedia: (value) => structuredClone(value) },
        "../utils/canvas-project-state": stateExports,
        "../utils/canvas-graph-state": graphExports,
        "../image-operation": operationExports,
    };
    const exports = {};
    new Function("require", "exports", compiledStore)((id) => {
        assert.ok(Object.hasOwn(dependencies, id), `Unexpected dependency: ${id}`);
        return dependencies[id];
    }, exports);
    const store = exports.useCanvasStore;
    store.setState({ projects: structuredClone(initial), hydrated: true });
    return { store, server, saves, workspaceSaves, metadataSaves, events, cache, account, api, deleted, reads, ApiRequestError, StaleSessionError };
}

test("empty creation stays a draft through workspace and title edits, then saves on first node", async () => {
    const { store, saves, events, workspaceSaves, metadataSaves } = setup([]);
    const id = await store.getState().createProject();
    assert.equal(saves.length, 0);
    assert.equal(store.getState().projects.length, 0);
    assert.ok(store.getState().openProject(id));
    await store.getState().renameProject(id, "草稿名称");
    await store.getState().updateWorkspace(id, { viewport: { x: 10, y: 20, k: 2 } });
    await store.getState().updateProject(id, { nodes: [], connections: [] });
    assert.equal(saves.length, 0);
    assert.equal(events.length, 0);
    assert.equal(workspaceSaves.length, 0);
    assert.equal(metadataSaves.length, 0);
    await store.getState().updateProject(id, { nodes: project().nodes });
    assert.equal(saves.length, 1);
    assert.equal(store.getState().projects[0].title, "草稿名称");
    assert.deepEqual(store.getState().projects[0].viewport, { x: 10, y: 20, k: 2 });
    assert.equal(store.getState().unsavedProjects[id], undefined);
});

test("agent flush explicitly persists a draft and account reset removes it", async () => {
    const { store, saves } = setup([]);
    const id = await store.getState().createProject();
    const saved = await store.getState().flushProjectSave(id);
    assert.equal(saved.id, id);
    assert.equal(saves.length, 1);
    const empty = await store.getState().createProject();
    store.getState().resetAccountState();
    assert.equal(store.getState().openProject(empty), null);
});

test("draft load and delete never read or delete a remote project", async () => {
    const { store, reads, deleted, events } = setup([]);
    const id = await store.getState().createProject();
    assert.equal((await store.getState().loadLatestProject(id)).id, id);
    await store.getState().deleteProjects([id]);
    assert.equal(store.getState().openProject(id), null);
    assert.equal(deleted.size, 0);
    assert.deepEqual(reads, []);
    assert.deepEqual(events, []);
});

test("first-save rejection keeps the list empty and retries the content draft", async () => {
    const { store, api, events } = setup([]);
    const id = await store.getState().createProject();
    const original = api.saveCanvasProject;
    api.saveCanvasProject = async () => { throw new Error("offline"); };
    await assert.rejects(store.getState().updateProject(id, { nodes: project().nodes }));
    assert.equal(store.getState().projects.length, 0);
    assert.equal(events.length, 0);
    assert.equal(store.getState().failedDrafts[id].nodes.length, 1);
    api.saveCanvasProject = original;
    await store.getState().updateProject(id, {});
    assert.equal(store.getState().projects[0].nodes.length, 1);
});

test("409 keeps the rejected candidate and queued changes outside the acknowledged cache; a copy starts at revision zero", async () => {
    const { store, server, saves, events, cache } = setup();
    server.set("canvas", project("canvas", 2));
    const nodes = [{ ...project().nodes[0], metadata: { content: "actual rejected draft" } }];
    const connections = [{ id: "edge", fromNodeId: "node", toNodeId: "second" }];
    const first = store.getState().updateProject("canvas", { nodes });
    const second = store.getState().updateProject("canvas", { connections });
    await Promise.all([assert.rejects(first), assert.rejects(second)]);
    assert.equal(saves.length, 1, "queued edits must not resubmit the stale revision");
    assert.deepEqual(store.getState().conflicts.canvas.draft.nodes, nodes);
    assert.deepEqual(store.getState().conflicts.canvas.draft.connections, connections);
    assert.equal(store.getState().projects[0].nodes[0].metadata.content, "confirmed");
    assert.ok(cache.every((entry) => entry.state.projects.every((value) => value.nodes[0].metadata.content === "confirmed")));
    assert.deepEqual(events, []);
    const id = await store.getState().saveConflictAsProject("canvas");
    assert.notEqual(id, "canvas");
    assert.equal(saves[1].flowRevision, 0);
    assert.equal(saves[1].flowId, undefined);
    assert.deepEqual(saves[1].nodes, nodes);
    assert.deepEqual(saves[1].connections, connections);
    assert.equal(store.getState().projects.find((value) => value.id === id).flowRevision, 1);
    assert.ok(store.getState().conflicts.canvas, "copying does not discard the original draft");
    assert.deepEqual(events, [["canvas", { id, revision: 1 }]]);
});

test("remote refresh applies clean snapshots exactly once and never publishes a write", async () => {
    const { store, server, events } = setup();
    server.set("canvas", { ...project("canvas", 2), nodes: [{ ...project().nodes[0], title: "远端节点" }] });
    server.set("new", project("new", 1));
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().projects.find((value) => value.id === "canvas").nodes[0].title, "远端节点");
    assert.equal(store.getState().remoteSnapshotVersions.canvas, 1, "the editor consumes this generation to replace local nodes");
    assert.equal(store.getState().projects.some((value) => value.id === "new"), false);
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().remoteSnapshotVersions.canvas, 1);
    server.set("canvas", project("canvas", 1));
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().projects.find((value) => value.id === "canvas").flowRevision, 2);
    assert.deepEqual(events, []);
});

test("an input-only draft blocks remote replacement and is included when saving a new project", async () => {
    const { store, server, saves, reads } = setup();
    store.getState().registerEditorGuard("canvas", {
        isEditing: () => true,
        captureDraft: (value) => ({ ...value, title: "尚未提交的名称", assistantDraft: { prompt: "未发送的 Prompt", referenceIds: ["node"] } }),
    });
    server.set("canvas", project("canvas", 2));
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().projects[0].flowRevision, 1);
    assert.equal(store.getState().remoteUpdates.canvas.flowRevision, 2);
    await store.getState().refreshRemoteProjects("canvas");
    assert.deepEqual(reads.filter((read) => read.kind === "project"), [{ kind: "project", id: "canvas" }], "the retained remote snapshot already covers this version");
    await store.getState().updateWorkspace("canvas", { backgroundMode: "grid" });
    await assert.rejects(store.getState().updateProject("canvas", { nodes: [] }));
    assert.equal(saves.length, 0, "a known remote update blocks a stale network write");
    const id = await store.getState().saveConflictAsProject("canvas");
    assert.equal(server.get(id).assistantDraft.prompt, "未发送的 Prompt");
    assert.equal(server.get(id).backgroundMode, "grid");
    await store.getState().loadLatestProject("canvas");
    assert.equal(store.getState().projects.find((value) => value.id === "canvas").flowRevision, 2);
    assert.equal(store.getState().conflicts.canvas, undefined);
    assert.equal(store.getState().remoteUpdates.canvas, undefined);
    assert.equal(store.getState().failedDrafts.canvas, undefined);
    assert.equal(store.getState().remoteSnapshotVersions.canvas, 1);
});

test("remote deletion keeps the current editor's draft and blocks saves to its original ID", async () => {
    const { store, server, deleted, saves } = setup();
    store.getState().registerEditorGuard("canvas", { isEditing: () => false, captureDraft: (value) => ({ ...value, assistantDraft: { prompt: "保留这个输入", referenceIds: [] } }) });
    server.delete("canvas");
    deleted.add("canvas");
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().conflicts.canvas.reason, "deleted");
    assert.equal(store.getState().projects[0].id, "canvas");
    await assert.rejects(store.getState().updateProject("canvas", { nodes: [] }));
    assert.equal(saves.length, 0);
    const id = await store.getState().saveConflictAsProject("canvas");
    assert.equal(server.get(id).assistantDraft.prompt, "保留这个输入");
    assert.equal(await store.getState().loadLatestProject("canvas"), null);
    assert.ok(!store.getState().projects.some((value) => value.id === "canvas"));
});

test("failed load/copy operations retain the original conflict candidate", async () => {
    const { store, server, api } = setup();
    server.set("canvas", project("canvas", 2));
    await assert.rejects(store.getState().updateProject("canvas", { nodes: [] }));
    const draft = store.getState().conflicts.canvas.draft;
    api.getCanvasProject = async () => { throw new Error("offline"); };
    await assert.rejects(store.getState().loadLatestProject("canvas"));
    assert.equal(store.getState().conflicts.canvas.draft, draft);
    api.saveCanvasProject = async () => { throw new Error("offline"); };
    await assert.rejects(store.getState().saveConflictAsProject("canvas"));
    assert.equal(store.getState().conflicts.canvas.draft, draft);
    assert.equal(store.getState().projects.length, 1);
});

test("account reset discards draft state and ignores a previous account's in-flight save", async () => {
    const { store, account, api, StaleSessionError } = setup();
    let release;
    api.saveCanvasProject = async (_token, candidate) => new Promise((resolve) => { release = () => resolve({ ...candidate, flowRevision: 2 }); });
    const pending = store.getState().updateProject("canvas", { nodes: [] });
    await Promise.resolve();
    await Promise.resolve();
    account.token = "token-b";
    account.user = { id: "user-b" };
    account.sessionVersion += 1;
    store.getState().resetAccountState();
    release();
    await assert.rejects(pending, StaleSessionError);
    assert.deepEqual(store.getState().projects, []);
    assert.deepEqual(store.getState().conflicts, {});
    assert.deepEqual(store.getState().failedDrafts, {});
    assert.deepEqual(store.getState().remoteUpdates, {});
});

test("a project created during an older list read is not mistaken for a remote deletion", async () => {
    const { store, api } = setup();
    let release;
    api.getCanvasProjectRevision = async () => new Promise((resolve) => { release = () => resolve({ id: "canvas", flowRevision: 1, metadataRevision: 1, workspaceRevision: 1 }); });
    const refreshing = store.getState().refreshRemoteProjects("canvas");
    const id = await store.getState().createProject("新建画布");
    await store.getState().updateProject(id, { nodes: project().nodes });
    release();
    await refreshing;
    assert.ok(store.getState().projects.some((value) => value.id === id));
});

function deferred() {
    let resolve;
    let reject;
    const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
    return { promise, resolve, reject };
}

test("semantic comparison excludes every layout/runtime field but retains relationships, results and agent config", () => {
    const before = project();
    const after = structuredClone(before);
    after.title = "仅名称";
    after.nodes[0].position = { x: 90, y: 100 };
    after.nodes[0].width = 500;
    after.nodes[0].metadata = { ...after.nodes[0].metadata, fontSize: 32, freeResize: true, imageBatchExpanded: true, sequenceExpanded: true, status: "generating", errorDetails: "x", generationDurationMs: 10, startedAt: 20, progress: 50, imageTaskId: "i", imageTaskResultId: "ir", videoTaskId: "v", videoTaskVideoId: "vr", audioTaskId: "a", audioTaskResultId: "ar", sequenceStatus: "composing", composeStartedAt: 30 };
    assert.equal(canvasContentChanged(before, after), false);
    for (const [key, value] of [["content", "result"], ["storageKey", "storage"], ["durationMs", 2000], ["references", ["ref"]], ["groupId", "group"], ["primaryImageId", "image"], ["sequenceShotIds", ["shot"]], ["model", "new-model"]]) {
        const changed = structuredClone(after);
        changed.nodes[0].metadata[key] = value;
        assert.equal(canvasContentChanged(before, changed), true, key);
    }
    assert.equal(canvasContentChanged(before, { ...after, agentConfig: { model: "new" } }), true);
    assert.equal(canvasContentChanged(before, { ...after, connections: [{ id: "edge", fromNodeId: "node", toNodeId: "other" }] }), true);
});

test("workspace diffs clear optional fields, never serialize content or create nodes, and merge fieldwise", () => {
    const before = project();
    before.nodes[0].metadata.errorDetails = "old error";
    const after = structuredClone(before);
    after.nodes[0].metadata = { content: "semantic result", fontSize: 24, status: "success" };
    after.nodes[0].position = { x: 3, y: 4 };
    after.nodes.push({ ...after.nodes[0], id: "new" });
    const patch = canvasWorkspacePatch(before, after);
    assert.deepEqual(patch, { nodeLayouts: { node: { position: { x: 3, y: 4 }, fontSize: 24 } }, nodeRuntime: { node: { status: "success", errorDetails: null } } });
    const merged = mergeCanvasWorkspacePatches(patch, { nodeLayouts: { node: { width: 200 }, other: { height: 300 } }, nodeRuntime: { node: { progress: 99 } } });
    const applied = applyCanvasWorkspace(before, merged);
    assert.equal(applied.nodes.length, 1);
    assert.equal(applied.nodes[0].metadata.content, "confirmed");
    assert.equal(applied.nodes[0].metadata.errorDetails, undefined);
    assert.equal(applied.nodes[0].metadata.progress, 99);
    assert.equal(applied.nodes[0].width, 200);
    assert.deepEqual(applied.nodes[0].position, { x: 3, y: 4 });
    assert.equal(before.nodes[0].metadata.errorDetails, "old error", "application is immutable");
});

test("workspace writes coalesce and publish/cache only acknowledged data while newer previews remain drafts", async () => {
    const { store, api, workspaceSaves, saves, cache } = setup();
    const gate = deferred();
    const entered = deferred();
    const original = api.saveCanvasWorkspace;
    api.saveCanvasWorkspace = async (...args) => { entered.resolve(); await gate.promise; return original(...args); };
    const first = store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { position: { x: 10, y: 20 } } } });
    const second = store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 250 } } });
    await entered.promise;
    assert.deepEqual(store.getState().projects[0].nodes[0].position, { x: 0, y: 0 });
    assert.deepEqual(store.getState().workspaceDrafts.canvas.nodeLayouts.node, { position: { x: 10, y: 20 }, width: 250 });
    assert.ok(cache.every((entry) => entry.state.projects[0].nodes[0].width === 100));
    const third = store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { position: { x: 30, y: 40 } } }, nodeRuntime: { node: { progress: 80 } } });
    gate.resolve();
    await Promise.all([first, second, third]);
    assert.equal(workspaceSaves.length, 2);
    assert.deepEqual(workspaceSaves[0].nodeLayouts.node, { position: { x: 10, y: 20 }, width: 250 });
    assert.deepEqual(store.getState().projects[0].nodes[0].position, { x: 30, y: 40 });
    assert.equal(store.getState().projects[0].nodes[0].metadata.progress, 80);
    assert.equal(store.getState().projects[0].flowRevision, 1);
    assert.equal(saves.length, 0);
    assert.equal(store.getState().workspaceDrafts.canvas, undefined);
});

test("failed workspace changes remain memory-only and require explicit retry even after further edits", async () => {
    const { store, api, cache, events, workspaceSaves } = setup();
    const original = api.saveCanvasWorkspace;
    let attempts = 0;
    api.saveCanvasWorkspace = async () => { attempts += 1; throw new Error("offline"); };
    await assert.rejects(store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 200 } } }), /offline/);
    await assert.rejects(store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { height: 300 } } }), /offline/);
    assert.equal(attempts, 1);
    assert.equal(store.getState().projects[0].nodes[0].width, 100);
    assert.deepEqual(store.getState().workspaceDrafts.canvas.nodeLayouts.node, { width: 200, height: 300 });
    assert.equal(store.getState().workspaceErrors.canvas, "offline");
    assert.deepEqual(store.getState().failedDrafts, {});
    assert.deepEqual(store.getState().conflicts, {});
    assert.deepEqual(events, []);
    assert.ok(cache.every((entry) => entry.state.projects[0].nodes[0].width === 100));
    api.saveCanvasWorkspace = original;
    await store.getState().retryWorkspaceSync("canvas");
    assert.equal(workspaceSaves.length, 1);
    assert.equal(store.getState().projects[0].nodes[0].width, 200);
    assert.equal(store.getState().projects[0].nodes[0].height, 300);
    assert.equal(store.getState().workspaceDrafts.canvas, undefined);
    assert.equal(store.getState().workspaceErrors.canvas, undefined);
});

test("a late workspace response cannot roll back confirmed semantic content or metadata", async () => {
    const { store, api } = setup();
    const entered = deferred();
    const gate = deferred();
    const original = api.saveCanvasWorkspace;
    api.saveCanvasWorkspace = async (...args) => { const response = await original(...args); entered.resolve(); await gate.promise; return response; };
    const pending = store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 450 } } });
    await entered.promise;
    await store.getState().updateProject("canvas", (current) => ({ nodes: current.nodes.map((node) => ({ ...node, metadata: { ...node.metadata, content: "new content" } })) }));
    await store.getState().renameProject("canvas", "new title");
    gate.resolve();
    await pending;
    const current = store.getState().projects[0];
    assert.equal(current.flowRevision, 2);
    assert.equal(current.metadataRevision, 2);
    assert.equal(current.title, "new title");
    assert.equal(current.nodes[0].metadata.content, "new content");
    assert.equal(current.nodes[0].width, 450);
});

test("a late content response cannot roll back a newer independently acknowledged workspace", async () => {
    const { store, api } = setup();
    const entered = deferred();
    const gate = deferred();
    const original = api.saveCanvasProject;
    api.saveCanvasProject = async (...args) => { const response = await original(...args); entered.resolve(); await gate.promise; return response; };
    const pending = store.getState().updateProject("canvas", (current) => ({ nodes: current.nodes.map((node) => ({ ...node, title: "new content title" })) }));
    await entered.promise;
    await store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { position: { x: 500, y: 600 } } }, nodeRuntime: { node: { progress: 75 } } });
    gate.resolve();
    await pending;
    assert.equal(store.getState().projects[0].nodes[0].title, "new content title");
    assert.deepEqual(store.getState().projects[0].nodes[0].position, { x: 500, y: 600 });
    assert.equal(store.getState().projects[0].nodes[0].metadata.progress, 75);
    assert.equal(store.getState().projects[0].workspaceRevision, 2);
});

test("metadata CAS is independent and rejection never creates a content conflict or cache publication", async () => {
    const { store, server, saves, metadataSaves, cache, events } = setup();
    server.set("canvas", { ...project(), title: "remote title", metadataRevision: 2 });
    await assert.rejects(store.getState().renameProject("canvas", "my title"));
    assert.equal(metadataSaves[0].revision, 1);
    assert.equal(saves.length, 0);
    assert.equal(store.getState().projects[0].title, "已确认画布");
    assert.deepEqual(store.getState().conflicts, {});
    assert.deepEqual(store.getState().failedDrafts, {});
    assert.deepEqual(events, []);
    assert.ok(cache.every((entry) => entry.state.projects[0].title === "已确认画布"));
    await store.getState().refreshRemoteProjects("canvas");
    await store.getState().renameProject("canvas", "my title");
    assert.equal(store.getState().projects[0].flowRevision, 1);
    assert.equal(store.getState().projects[0].metadataRevision, 3);
});

test("layout-only remote refresh preserves protected editing and unsynced drafts without content conflict", async () => {
    const { store, server, api } = setup();
    store.getState().registerEditorGuard("canvas", { isEditing: () => true, captureDraft: (current) => current });
    api.saveCanvasWorkspace = async () => { throw new Error("offline"); };
    await assert.rejects(store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 250 } } }));
    const remote = applyCanvasWorkspace(project(), { nodeLayouts: { node: { position: { x: 20, y: 30 } } } });
    server.set("canvas", { ...remote, workspaceRevision: 2, title: "remote title", metadataRevision: 2 });
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().projects[0].workspaceRevision, 2);
    assert.equal(store.getState().projects[0].title, "remote title");
    assert.deepEqual(store.getState().projects[0].nodes[0].position, { x: 20, y: 30 });
    assert.equal(store.getState().workspaceDrafts.canvas.nodeLayouts.node.width, 250);
    assert.deepEqual(store.getState().remoteUpdates, {});
    assert.deepEqual(store.getState().conflicts, {});
    assert.equal(store.getState().remoteSnapshotVersions.canvas, undefined);
});

test("compound edits commit content first, seed new nodes and patch existing-node display separately", async () => {
    const { store, saves, workspaceSaves, metadataSaves } = setup();
    await store.getState().updateProject("canvas", (current) => ({
        title: "changed metadata",
        nodes: [{ ...current.nodes[0], width: 400, metadata: { content: "changed semantic", status: "generating" } }, { ...current.nodes[0], id: "new", position: { x: 90, y: 100 }, width: 200 }],
    }));
    assert.equal(saves.length, 1);
    assert.deepEqual(saves[0].nodes[1].position, { x: 90, y: 100 });
    assert.deepEqual(workspaceSaves, [{ nodeLayouts: { node: { width: 400 } }, nodeRuntime: { node: { status: "generating" } } }]);
    assert.equal(metadataSaves.length, 1);
    assert.equal(store.getState().projects[0].flowRevision, 2);
    assert.equal(store.getState().projects[0].nodes[0].width, 400);
    assert.equal(store.getState().projects[0].nodes[1].width, 200);
});

test("display/runtime-only updateProject and no-op edits never call the content endpoint", async () => {
    const { store, saves, workspaceSaves } = setup();
    await store.getState().updateProject("canvas", (current) => ({ nodes: current.nodes.map((node) => ({ ...node, metadata: { ...node.metadata, status: "generating", progress: 10 } })) }));
    await store.getState().updateProject("canvas", (current) => ({ nodes: current.nodes }));
    assert.equal(workspaceSaves.length, 1);
    assert.equal(saves.length, 0);
    assert.equal(store.getState().projects[0].flowRevision, 1);
});

test("account reset clears workspace drafts and ignores old workspace and metadata acknowledgments", async () => {
    const { store, api, account, StaleSessionError } = setup();
    const entered = deferred();
    const gate = deferred();
    const originalWorkspace = api.saveCanvasWorkspace;
    const originalMetadata = api.saveCanvasMetadata;
    let started = 0;
    api.saveCanvasWorkspace = async (...args) => { const result = await originalWorkspace(...args); if (++started === 2) entered.resolve(); await gate.promise; return result; };
    api.saveCanvasMetadata = async (...args) => { const result = await originalMetadata(...args); if (++started === 2) entered.resolve(); await gate.promise; return result; };
    const workspace = store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 500 } } });
    const metadata = store.getState().renameProject("canvas", "late metadata");
    await entered.promise;
    account.token = "token-b";
    account.user = { id: "user-b" };
    account.sessionVersion += 1;
    store.getState().resetAccountState();
    gate.resolve();
    await Promise.all([assert.rejects(workspace, StaleSessionError), assert.rejects(metadata, StaleSessionError)]);
    assert.deepEqual(store.getState().projects, []);
    assert.deepEqual(store.getState().workspaceDrafts, {});
    assert.deepEqual(store.getState().workspaceErrors, {});
});
test("a late layout response cannot revive a node removed by confirmed content", async () => {
    const { store, api } = setup();
    const entered = deferred();
    const gate = deferred();
    const original = api.saveCanvasWorkspace;
    api.saveCanvasWorkspace = async (...args) => { const response = await original(...args); entered.resolve(); await gate.promise; return response; };
    const pending = store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 500 } } });
    await entered.promise;
    await store.getState().updateProject("canvas", { nodes: [] });
    gate.resolve();
    await pending;
    assert.deepEqual(store.getState().projects[0].nodes, []);
    assert.equal(store.getState().projects[0].flowRevision, 2);
});

test("agent snapshots merge independent counters without replacing the editor for unchanged content", () => {
    const { store } = setup();
    const remote = applyCanvasWorkspace(project(), { nodeLayouts: { node: { width: 600 } } });
    assert.equal(store.getState().applyAgentProject({ ...remote, workspaceRevision: 2 }), null);
    assert.equal(store.getState().projects[0].nodes[0].width, 600);
    const content = { ...project("canvas", 2), nodes: [{ ...project().nodes[0], title: "agent content" }] };
    const applied = store.getState().applyAgentProject(content);
    assert.equal(applied.nodes[0].title, "agent content");
    assert.equal(applied.nodes[0].width, 600);
    assert.equal(applied.workspaceRevision, 2);
});

test("an older initial account list cannot discard a newly confirmed project", async () => {
    const { store, api } = setup();
    const gate = deferred();
    store.setState({ hydrated: false });
    api.listCanvasProjects = async () => gate.promise;
    const loading = store.getState().loadAccountProjects("token-a", "user-a", true);
    const id = await store.getState().createProject("created during loading");
    await store.getState().updateProject(id, { nodes: project().nodes });
    gate.resolve([project()]);
    await loading;
    assert.ok(store.getState().projects.some((value) => value.id === id));
});
test("remote refresh cannot upgrade an open metadata form's captured CAS baseline", async () => {
    const { store, server, metadataSaves } = setup();
    const formRevision = store.getState().projects[0].metadataRevision;
    store.getState().registerEditorGuard("canvas", { isEditing: () => true, captureDraft: (current) => current });
    server.set("canvas", { ...project(), title: "remote metadata", metadataRevision: 2 });
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().projects[0].metadataRevision, 2);
    await assert.rejects(store.getState().renameProject("canvas", "old title form", formRevision));
    await assert.rejects(store.getState().updateMetadata("canvas", { cover: { mode: "image", nodeId: "node" } }, formRevision));
    assert.deepEqual(metadataSaves.map((save) => save.revision), [1, 1]);
    assert.equal(store.getState().projects[0].title, "remote metadata");
    assert.equal(store.getState().projects[0].cover, undefined);
    assert.deepEqual(store.getState().conflicts, {});
    assert.deepEqual(store.getState().remoteUpdates, {});
});
test("workspace and metadata acknowledgments do not silently accept unrelated remote content", async () => {
    const { store, server } = setup();
    store.getState().registerEditorGuard("canvas", { isEditing: () => true, captureDraft: (current) => current });
    server.set("canvas", { ...project("canvas", 2), nodes: [{ ...project().nodes[0], title: "remote semantic edit" }] });
    await store.getState().updateWorkspace("canvas", { nodeLayouts: { node: { width: 230 } } });
    await store.getState().renameProject("canvas", "local metadata");
    assert.equal(store.getState().projects[0].flowRevision, 1);
    assert.equal(store.getState().projects[0].nodes[0].title, "已确认节点");
    assert.equal(store.getState().projects[0].nodes[0].width, 230);
    assert.equal(store.getState().projects[0].title, "local metadata");
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().remoteUpdates.canvas.flowRevision, 2);
    assert.equal(store.getState().projects[0].flowRevision, 1);
});

test("old semantic drafts still receive server CAS conflict after newer-content workspace and metadata replies", async () => {
    const { store, server, saves } = setup();
    server.set("canvas", { ...project("canvas", 2), nodes: [{ ...project().nodes[0], title: "remote semantic edit" }] });
    await store.getState().updateWorkspace("canvas", { nodeRuntime: { node: { progress: 50 } } });
    await store.getState().updateMetadata("canvas", { cover: { mode: "canvas" } });
    assert.equal(store.getState().projects[0].flowRevision, 1);
    await assert.rejects(store.getState().updateProject("canvas", { nodes: [] }));
    assert.equal(saves[0].flowRevision, 1);
    assert.equal(store.getState().conflicts.canvas.reason, "conflict");
    assert.equal(store.getState().projects[0].nodes[0].title, "已确认节点");
    assert.equal(server.get("canvas").nodes[0].title, "remote semantic edit");
});

test("unchanged revisions read no project body and publish no cache or editor update", async () => {
    const { store, server, reads, cache } = setup();
    const confirmed = store.getState().projects;
    const cachedBefore = cache.slice();
    server.set("canvas", { ...project(), nodes: [{ ...project().nodes[0], title: "not a newer version" }] });
    await store.getState().refreshRemoteProjects("canvas");
    assert.deepEqual(reads, [{ kind: "revision", id: "canvas" }]);
    assert.equal(store.getState().projects, confirmed);
    assert.deepEqual(cache, cachedBefore);
    assert.deepEqual(store.getState().remoteSnapshotVersions, {});
});

test("revision refresh scopes the body read to the requested project", async () => {
    const { store, server, reads } = setup([project(), project("metadata"), project("workspace"), project("stable")]);
    server.set("canvas", { ...project("canvas", 2), nodes: [] });
    server.set("metadata", { ...project("metadata"), title: "new title", metadataRevision: 2 });
    server.set("workspace", { ...project("workspace"), backgroundMode: "grid", workspaceRevision: 2 });
    server.set("new", project("new"));
    await store.getState().refreshRemoteProjects("canvas");
    assert.deepEqual(reads.filter((read) => read.kind === "project").map((read) => read.id).sort(), ["canvas"]);
    assert.equal(reads.some((read) => read.kind === "list"), false);
    assert.deepEqual(store.getState().projects.find((value) => value.id === "canvas").nodes, []);
    assert.equal(store.getState().projects.find((value) => value.id === "metadata").title, "已确认画布");
    assert.equal(store.getState().projects.find((value) => value.id === "workspace").backgroundMode, "dots");
    const bodyReads = reads.filter((read) => read.kind === "project").length;
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(reads.filter((read) => read.kind === "project").length, bodyReads);
});

test("overlapping focus refreshes share one revision read", async () => {
    const { store, api } = setup();
    const gate = deferred();
    let revisionReads = 0;
    api.getCanvasProjectRevision = async () => { revisionReads++; return gate.promise; };
    const first = store.getState().refreshRemoteProjects("canvas");
    const second = store.getState().refreshRemoteProjects("canvas");
    assert.equal(revisionReads, 1);
    gate.resolve({ id: "canvas", flowRevision: 1, metadataRevision: 1, workspaceRevision: 1 });
    await Promise.all([first, second]);
    assert.equal(store.getState().projects[0].flowRevision, 1);
});

test("a snapshot arriving after a local deletion cannot revive the project", async () => {
    const { store, server, api } = setup();
    const entered = deferred();
    const gate = deferred();
    const remote = project("canvas", 2);
    server.set("canvas", remote);
    api.getCanvasProject = async () => { entered.resolve(); return gate.promise; };
    const refresh = store.getState().refreshRemoteProjects("canvas");
    await entered.promise;
    await store.getState().deleteProjects(["canvas"]);
    gate.resolve(remote);
    await refresh;
    assert.deepEqual(store.getState().projects, []);
});

test("account reset ignores a previous session's pending project snapshot", async () => {
    const { store, server, account, api } = setup();
    const entered = deferred();
    const gate = deferred();
    server.set("canvas", project("canvas", 2));
    api.getCanvasProject = async () => { entered.resolve(); return gate.promise; };
    const refresh = store.getState().refreshRemoteProjects("canvas");
    await entered.promise;
    account.token = "token-b";
    account.user = { id: "user-b" };
    account.sessionVersion++;
    store.getState().resetAccountState();
    gate.resolve(project("canvas", 2));
    await refresh;
    assert.deepEqual(store.getState().projects, []);
    assert.deepEqual(store.getState().remoteUpdates, {});
});

test("deletion between revision index and snapshot read is confirmed without resurrecting an editor", async () => {
    const { store, server, api } = setup();
    store.getState().registerEditorGuard("canvas", { isEditing: () => true, captureDraft: (value) => value });
    server.set("canvas", project("canvas", 2));
    api.getCanvasProject = async () => null;
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().conflicts.canvas.reason, "deleted");
    assert.equal(store.getState().projects[0].flowRevision, 1);
});

function graphProject() {
    const value = project();
    value.graphVersion = 1;
    value.runtimeRevision = 1;
    value.graphState = { configJson: "{}", edges: [], view: {}, outputs: [],
        nodes: [{ id: "node", nodeType: "audio", title: "已确认节点", contentJson: '{"metadata":{"prompt":"hello"}}',
            layoutJson: "{}", positionX: 0, positionY: 0, width: 100, height: 100, ordinal: 0, currentAttemptId: "attempt" }],
        attempts: [{ id: "attempt", nodeId: "node", kind: "audio", status: "processing", progress: 10 }] };
    value.nodes = [{ ...value.nodes[0], type: "audio", metadata: { prompt: "hello", status: "loading", audioTaskId: "attempt", progress: 10 } }];
    return value;
}

test("runtime-only graph refresh merges during editing without a write or content replacement", async () => {
    const initial = graphProject();
    const { store, server, saves, workspaceSaves, events } = setup([initial]);
    store.getState().registerEditorGuard("canvas", { isEditing: () => true, captureDraft: (value) => value });
    const updated = structuredClone(initial);
    updated.runtimeRevision = 2;
    updated.graphState.attempts[0].progress = 65;
    server.set("canvas", updated);
    await store.getState().refreshRemoteProjects("canvas");
    assert.equal(store.getState().projects[0].nodes[0].metadata.progress, 65);
    assert.equal(store.getState().projects[0].flowRevision, 1);
    assert.equal(store.getState().remoteSnapshotVersions.canvas, undefined);
    assert.deepEqual(store.getState().remoteUpdates, {});
    assert.deepEqual([saves, workspaceSaves, events], [[], [], []]);
});

test("relational conflict copy and import detach task facts and remap node identities before confirmed saving", async () => {
    const original = graphProject();
    const { store, saves, server } = setup([original]);
    store.setState({ conflicts: { canvas: { reason: "conflict", draft: original } } });
    const copyId = await store.getState().saveConflictAsProject("canvas");
    const importId = await store.getState().importProject(original);
    for (const id of [copyId, importId]) {
        const saved = server.get(id);
        assert.equal(saved.graphVersion, 1);
        assert.notEqual(saved.nodes[0].id, "node");
        assert.equal(saved.nodes[0].metadata.audioTaskId, undefined);
        assert.equal(saved.nodes[0].metadata.status, undefined);
        assert.deepEqual(saved.graphState.attempts, []);
    }
    assert.notEqual(saves[0].nodes[0].id, saves[1].nodes[0].id);
    assert.ok(store.getState().conflicts.canvas);
    assert.deepEqual(store.getState().projects.find((item) => item.id === "canvas"), original);
});

test("relational copy publishes nothing until creation succeeds and preserves the original on failure", async () => {
    const original = graphProject();
    const { store, api, events } = setup([original]);
    store.setState({ conflicts: { canvas: { reason: "conflict", draft: original } } });
    const gate = deferred();
    api.saveCanvasProject = async (_token, candidate, options) => {
        assert.equal(options.create, true);
        assert.equal(options.before, undefined);
        assert.equal(candidate.graphState.attempts.length, 0);
        await gate.promise;
        throw new Error("creation rejected");
    };
    const copying = store.getState().saveConflictAsProject("canvas");
    await new Promise(setImmediate);
    assert.equal(store.getState().projects.length, 1);
    assert.deepEqual(events, []);
    const failed = assert.rejects(copying, /creation rejected/);
    gate.resolve();
    await failed;
    assert.deepEqual(store.getState().projects, [original]);
    assert.deepEqual(store.getState().conflicts.canvas.draft, original);
    assert.deepEqual(events, []);
});

test("protected newer content can deliver graph facts without accepting the edited content", async () => {
    const initial = graphProject();
    const { store, server } = setup([initial]);
    store.getState().registerEditorGuard("canvas", { isEditing: () => true, captureDraft: (value) => value });
    const updated = structuredClone(initial);
    updated.flowRevision = 2;
    updated.runtimeRevision = 2;
    updated.graphState.nodes[0].positionX = 450;
    updated.graphState.nodes[0].contentJson = '{"metadata":{"prompt":"remote"}}';
    updated.graphState.attempts[0].progress = 85;
    server.set("canvas", updated);
    await store.getState().refreshRemoteProjects("canvas");
    const acknowledged = store.getState().projects[0];
    assert.equal(acknowledged.nodes[0].metadata.prompt, "hello");
    assert.equal(acknowledged.nodes[0].position.x, 0);
    assert.equal(acknowledged.nodes[0].metadata.progress, 85);
    assert.equal(store.getState().remoteUpdates.canvas.flowRevision, 2);
});

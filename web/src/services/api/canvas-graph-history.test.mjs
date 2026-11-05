import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const state = {};
new Function("exports", ts.transpileModule(readFileSync(new URL(
    "../../app/(user)/canvas/utils/canvas-project-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(state);
const graph = {};
new Function("require", "exports", ts.transpileModule(readFileSync(new URL(
    "../../app/(user)/canvas/utils/canvas-graph-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(() => state, graph);

const compiled = ts.transpileModule(readFileSync(new URL("./canvas-tasks.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;

function setup({ rejectRestore = false, revisionCount = 1, onRead = async () => {} } = {}) {
    const events = [];
    let session = { token: "t", sessionId: "session", sessionVersion: 1 };
    const revision = { revision: 2, projectId: "p", configJson: '{"agentConfig":{"model":"text"}}',
        changeType: "edit", createdBy: "u", createdAt: "saved" };
    const snapshot = { Revision: revision, Nodes: [{ nodeId: "n", nodeType: "image", title: "图片",
        contentJson: '{"metadata":{"prompt":"saved"}}', layoutJson: '{"freeResize":true}',
        positionX: 11, positionY: 12, width: 400, height: 300, ordinal: 0 }],
        Edges: [{ edgeId: "e", fromNodeId: "n", toNodeId: "b", edgeType: "reference", configJson: "{}", ordinal: 0 }] };
    const deps = {
        "@/services/api/request": {
            apiGet: async (path) => {
                events.push(["GET", path]);
                await onRead(path);
                if (path.endsWith("/graph/revisions")) return Array.from({ length: revisionCount },
                    (_, index) => ({ ...revision, revision: index + 2 }));
                if (path.includes("/graph/revisions/")) return { ...structuredClone(snapshot),
                    Revision: { ...revision, revision: Number(path.split("/").at(-1)) } };
                throw new Error(`unexpected history read ${path}`);
            },
            apiPost: async (path, input) => {
                events.push(["POST", path, input]);
                if (rejectRestore) throw new Error("conflict");
                return { data: { id: "p", graphVersion: 1, flowRevision: 3, runtimeRevision: 4 } };
            },
            ApiRequestError: class extends Error {},
        },
        "@/stores/use-user-store": { useUserStore: { getState: () => session } },
        "@/services/api/generation-task": { assertGenerationSession: (expected) => {
            if (expected.token !== session.token || expected.sessionId !== session.sessionId ||
                expected.sessionVersion !== session.sessionVersion) throw new Error("stale session");
        } },
        "@/lib/storage-media": { stableStorageMedia: (value) => value },
        "@/app/(user)/canvas/utils/canvas-graph-state": graph,
        "@/app/(user)/canvas/utils/canvas-project-state": {},
    };
    const api = {};
    new Function("require", "exports", compiled)((name) => {
        assert.ok(Object.hasOwn(deps, name), `unexpected dependency ${name}`);
        return deps[name];
    }, api);
    return { api, events, switchSession: () => { session = { ...session, sessionVersion: session.sessionVersion + 1 }; } };
}

test("relational history limits detail reads to four in flight and preserves every revision in order", async () => {
    let active = 0, maximum = 0;
    const pending = [];
    const { api, events } = setup({ revisionCount: 11, onRead: async (path) => {
        if (!path.includes("/revisions/")) return;
        active++;
        maximum = Math.max(maximum, active);
        await new Promise((resolve) => pending.push(resolve));
        active--;
    } });
    const loading = api.listCanvasFlowVersions("t", "p", 1);
    await new Promise(setImmediate);
    const firstBatch = events.filter(([, path]) => path.includes("/revisions/")).length;
    while (pending.length) {
        pending.splice(0).forEach((resolve) => resolve());
        await new Promise(setImmediate);
    }
    const versions = await loading;
    assert.equal(firstBatch, 4);
    assert.equal(maximum, 4);
    assert.deepEqual(versions.map((item) => item.revision), Array.from({ length: 11 }, (_, index) => index + 2));
});

test("relational history stops scheduling details after a failed batch without returning partial history", async () => {
    const { api, events } = setup({ revisionCount: 11, onRead: async (path) => {
        if (path.endsWith("/revisions/2")) throw new Error("detail unavailable");
    } });
    await assert.rejects(api.listCanvasFlowVersions("t", "p", 1), /detail unavailable/);
    assert.equal(events.filter(([, path]) => path.includes("/revisions/")).length, 4);
    assert.ok(events.every(([method]) => method === "GET"));
});

test("relational history stops between batches when the account session changes even with the same token", async () => {
    const harness = setup({ revisionCount: 11, onRead: async (path) => {
        if (path.endsWith("/revisions/2")) harness.switchSession();
    } });
    await assert.rejects(harness.api.listCanvasFlowVersions("t", "p", 1), /stale session/);
    assert.equal(harness.events.filter(([, path]) => path.includes("/revisions/")).length, 4);
});

test("relational history rejects stale credentials before reading the revision index", async () => {
    const { api, events } = setup();
    await assert.rejects(api.listCanvasFlowVersions("old-token", "p", 1), /stale session/);
    assert.equal(events.length, 0);
});

function newGraphProject() {
    return { id: "copy", title: "副本", graphVersion: 1, flowRevision: 0, runtimeRevision: 0,
        graphState: { nodes: [], edges: [], attempts: [], outputs: [], configJson: '{"setting":"kept"}' },
        nodes: [{ id: "image", type: "image", title: "图片", position: { x: 20, y: 30 }, width: 320, height: 240,
            metadata: { storageKey: "server:file", content: "/api/files/file/content", naturalWidth: 640,
                naturalHeight: 480, prompt: "saved", freeResize: true } }],
        connections: [], agentConfig: null, viewport: { x: 10, y: 20, k: 2 }, sidePanel: { open: false, width: 260 },
        agentPanel: { open: false, width: 390 }, backgroundMode: "dots", showImageInfo: false,
        cover: { mode: "image", nodeId: "image" }, autoTitlePending: false, activeChatId: null };
}

test("explicit relational creation sends nodes, config, metadata and initial view in one request", async () => {
    const { api, events } = setup();
    const project = newGraphProject();
    const original = structuredClone(project);
    await api.saveCanvasProject("t", project, { create: true });
    assert.equal(events.length, 1);
    const [method, path, input] = events[0];
    assert.equal(method, "POST");
    assert.equal(path, "/api/v1/canvas/graphs");
    assert.equal(input.projectId, "copy");
    assert.equal(input.change.expectedRevision, 0);
    assert.deepEqual(JSON.parse(input.change.configJson), { setting: "kept", agentConfig: null });
    assert.equal(JSON.parse(input.change.nodes[0].contentJson).metadata.storageKey, "server:file");
    assert.equal(JSON.parse(input.change.nodes[0].layoutJson).freeResize, true);
    assert.deepEqual(JSON.parse(input.view.viewportJson), project.viewport);
    assert.deepEqual(input.metadata, { cover: project.cover, autoTitlePending: false });
    assert.deepEqual(project, original);
});

test("missing relational acknowledgment never implicitly creates or falls back to Flow", async () => {
    const { api, events } = setup();
    await assert.rejects(api.saveCanvasProject("t", newGraphProject()), /已确认/);
    const existing = newGraphProject();
    existing.flowRevision = 3;
    await assert.rejects(api.saveCanvasProject("t", existing, { create: true }), /创建/);
    assert.deepEqual(events, []);
});

test("relational creation failure never falls back or retries the POST", async () => {
    const { api, events } = setup({ rejectRestore: true });
    await assert.rejects(api.saveCanvasProject("t", newGraphProject(), { create: true }), /conflict/);
    assert.equal(events.length, 1);
    assert.equal(events[0][1], "/api/v1/canvas/graphs");
});

test("explicit creation rejects inherited metadata, view revisions or authoritative edges before POST", async () => {
    for (const patch of [{ metadataRevision: 2 }, { workspaceRevision: 3 },
        { graphState: { ...newGraphProject().graphState, edges: [{ id: "existing-edge" }] } }]) {
        const { api, events } = setup();
        await assert.rejects(api.saveCanvasProject("t", { ...newGraphProject(), ...patch }, { create: true }), /创建/);
        assert.deepEqual(events, []);
    }
});

test("relational content history reads graph snapshots with layout and without task facts", async () => {
    const { api, events } = setup();
    const versions = await api.listCanvasFlowVersions("t", "p", 1);
    assert.deepEqual(events, [["GET", "/api/v1/canvas/projects/p/graph/revisions"],
        ["GET", "/api/v1/canvas/projects/p/graph/revisions/2"]]);
    assert.equal(versions[0].revision, 2);
    assert.equal(versions[0].createdBy, "u");
    const node = versions[0].data.nodes[0];
    assert.equal(node.id, "n");
    assert.equal(node.metadata.prompt, "saved");
    assert.equal(node.metadata.freeResize, true);
    assert.deepEqual(node.position, { x: 11, y: 12 });
    assert.equal(node.currentAttemptId, undefined);
    assert.equal(node.metadata.status, undefined);
    assert.equal(versions[0].data.connections[0].id, "e");
    assert.deepEqual(versions[0].data.config.agentConfig, { model: "text" });
});

test("relational history restore uses content CAS and returns confirmed graph snapshot", async () => {
    const { api, events } = setup();
    const saved = await api.restoreCanvasFlow("t", "p", 2, 3, 1);
    assert.deepEqual(events, [["POST", "/api/v1/canvas/projects/p/graph/restore", { revision: 2, expectedRevision: 3 }]]);
    assert.equal(saved.graphVersion, 1);
    assert.equal(saved.runtimeRevision, 4);
});

test("relational restore conflict never falls back to Flow or replays the write", async () => {
    const { api, events } = setup({ rejectRestore: true });
    await assert.rejects(api.restoreCanvasFlow("t", "p", 2, 3, 1), /conflict/);
    assert.equal(events.length, 1);
    assert.equal(events[0][1], "/api/v1/canvas/projects/p/graph/restore");
});

test("node history panel selects graph history and isolates its query cache by storage mode", async () => {
    const content = readFileSync(new URL("../../app/(user)/canvas/components/canvas-node-content-history.tsx", import.meta.url), "utf8");
    const code = ts.transpileModule(content, { compilerOptions: {
        module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.ReactJSX,
    } }).outputText;
    let query;
    const reads = [];
    const jsx = (type, props) => ({ type, props });
    const deps = {
        "react/jsx-runtime": { jsx, jsxs: jsx }, react: { useMemo: (fn) => fn() },
        "@tanstack/react-query": { useQuery: (options) => { query = options; return { data: [], isPending: false }; } },
        dayjs: () => {}, "@/lib/error-message": {}, "@/lib/canvas-theme": { canvasThemes: { light: {} } },
        "@/services/api/canvas-tasks": { listCanvasFlowVersions: async (...args) => { reads.push(args); return []; } },
        "@/stores/use-theme-store": { useThemeStore: (selector) => selector({ theme: "light" }) },
        "@/stores/use-user-store": { useUserStore: (selector) => selector({ token: "t", user: { id: "u" }, sessionVersion: 1 }) },
        "../stores/use-canvas-store": { useCanvasStore: (selector) => selector({ projects: [{ id: "p", graphVersion: 1, flowRevision: 4 }] }) },
        "../utils/canvas-project-state": {},
    };
    const panel = {};
    new Function("require", "exports", code)((name) => { assert.ok(deps[name], name); return deps[name]; }, panel);
    panel.CanvasNodeContentHistory({ projectId: "p", nodeId: "n" });
    await query.queryFn();
    assert.deepEqual(reads, [["t", "p", 1]]);
    assert.ok(query.queryKey.includes(4));
});

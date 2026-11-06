import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const text = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
const ast = ts.createSourceFile("page.tsx", text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
function loadSubmission(deps, name = "submitGraphImage") {
    let declaration;
    function visit(item) {
        if (ts.isVariableDeclaration(item) && item.name.getText(ast) === name) {
            declaration = `exports.submit = ${item.initializer.arguments[0].getText(ast)};`;
        } else ts.forEachChild(item, visit);
    }
    visit(ast);
    assert.ok(declaration, "page must submit graph images separately from legacy tasks");
    const code = ts.transpileModule(declaration, { compilerOptions: {
        module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022,
    } }).outputText;
    const result = {};
    new Function("exports", ...Object.keys(deps), code)(result, ...Object.values(deps));
    return result.submit;
}

test("page graph image waits for content save and never applies legacy task facts", async () => {
    let resolve;
    const writes = new Promise((done) => { resolve = done; });
    const calls = [];
    const session = { sessionVersion: 1 };
    const nodes = { current: [{ id: "source" }, { id: "image" }] };
    const submit = loadSubmission({ useCallback: (fn) => fn, projectId: "p", nodesRef: nodes,
        editorWriteRef: { current: writes }, activeProjectIdRef: { current: "p" },
        editorEpochRef: { current: 1 }, useUserStore: { getState: () => session },
        StaleSessionError: class extends Error {},
        graphImageSubmissions: { async submit(input, send, shared) { calls.push(["track", input, shared]); await send(); } },
        createCanvasImageTask: async (...args) => { calls.push(["send", ...args]); return { id: "request", status: "queued" }; },
    });
    const pending = submit("source", "image", "request", { model: "image" }, "prompt", []);
    assert.equal(calls.length, 0);
    resolve();
    await pending;
    assert.equal(calls[1][4].graphVersion, 1);
    assert.equal(calls[1][4].sourceId, "p");
    assert.equal(calls[1][4].clientTaskId, "request");
    assert.equal(calls[0][2], true);
    assert.equal(calls[1][4].isCurrent(), true);
    nodes.current = [{ id: "source" }];
    assert.equal(calls[1][4].isCurrent(), false);
});

async function generateHarness({ type = "panorama", count = 1, blocked = false, running = false, queryFails = false } = {}) {
    const source = { id: "image", type, title: "全景图", position: { x: 0, y: 0 },
        width: 600, height: 300, metadata: { content: "confirmed" } };
    const nodesRef = { current: [source] }, connectionsRef = { current: [] };
    const events = [];
    if (running) {
        source.metadata = { ...source.metadata, isBatchRoot: true, batchChildIds: ["first", "second"] };
        nodesRef.current.push(...["first", "second"].map((id) => ({ id, type: "image", currentAttemptId: id,
            metadata: { status: "loading", imageTaskId: id, batchRootId: source.id } })));
    }
    const config = { model: "image", quality: "auto" };
    const deps = {
        useCallback: (fn) => fn, useUserStore: { getState: () => ({ token: "t", user: { id: "u" }, sessionVersion: 1 }) },
        nodesRef, connectionsRef, effectiveConfig: config, projectId: "p", graphVersion: 1,
        graphAudioSubmissions: { has: () => false }, graphImageSubmissions: { has: () => false },
        getCanvasGraphImage: async (_project, id) => { events.push(["read", id]); if (queryFails) throw new Error("offline"); },
        useCanvasStore: { getState: () => ({ refreshRemoteProjects: async () => { events.push("refresh"); } }) },
        buildGenerationConfig: () => config, isAiConfigReady: () => true, openUserSettings() {},
        CanvasNodeType: { Image: "image", Panorama: "panorama", Config: "config", Text: "text", Video: "video" },
        typedImageSubmissionsRef: { current: new Set(blocked ? ["image"] : []) }, canvasRunTokensRef: { current: new Map() },
        editorEpochRef: { current: 1 }, activeProjectIdRef: { current: "p" }, setRunningNodeId() {},
        hydrateNodeGenerationContext: async () => ({ prompt: "prompt", referenceImages: [] }),
        buildNodeGenerationContext: () => ({}), isPanoramaNodeType: (type) => type === "panorama",
        isCanvasImageNodeType: (type) => ["image", "panorama"].includes(type),
        buildPanoramaPrompt: () => "compiled panorama", PANORAMA_IMAGE_SIZE: "2:1",
        NODE_DEFAULT_SIZE: { panorama: { width: 600, height: 300 }, image: { width: 400, height: 300 } },
        nanoid: (() => { let id = 0; return () => `generated-${++id}`; })(), canvasSubmissionStatesRef: { current: new Map() },
        applyCameraPrompt: (prompt) => prompt, getGenerationCount: () => count,
        nodeSizeFromRatio: () => ({ width: 400, height: 300 }),
        buildImageGenerationMetadata: () => ({ model: "image" }), NODE_STATUS_LOADING: "loading",
        NODE_STATUS_ERROR: "error", NODE_STATUS_SUCCESS: "success",
        overlayGeneratingMetadata: (_old, next) => next,
        setNodes() { throw new Error("legacy node facts"); }, setConnections() { throw new Error("legacy edges"); },
        canvasGraphImageDraft: (old, next) => next.map((node) => ({ ...node, metadata: { content: old[0].metadata.content } })),
        commitEditorPatch: async (fn) => { const patch = fn({ nodes: nodesRef.current, connections: [] });
            nodesRef.current = patch.nodes; events.push("saved"); },
        submitGraphImage: async (...args) => { events.push(["graph", ...args]); },
        createCanvasImageTask() { throw new Error("legacy submit"); },
        setSelectedNodeIds() {}, setSelectedConnectionId() {}, setDialogNodeId() {},
        message: { error(value) { throw new Error(value); }, warning(value) {
            if (queryFails) events.push(["warning", value]); else throw new Error(value);
        } },
        getErrorMessage: (error) => error.message, CanvasGenerationStoppedError: class extends Error {},
        PendingGenerationTaskError: class extends Error {}, submitGraphAudio() {},
    };
    await loadSubmission(deps, "handleGenerateNode")("image", "image", "prompt", { count });
    return { events, nodesRef };
}

test("page panorama submits graph attempt after atomic node and edge save without legacy facts", async () => {
    const { events, nodesRef } = await generateHarness();
    assert.equal(events[0], "saved");
    assert.equal(events[1][0], "graph");
    assert.equal(events[1][5], "compiled panorama");
    assert.equal(nodesRef.current[0].metadata.content, "confirmed");
});

test("reloaded graph batch queries every running child without planning or posting new tasks", async () => {
    const { events } = await generateHarness({ type: "image", count: 2, running: true });
    assert.deepEqual(events, [["read", "first"], ["read", "second"], "refresh"]);
});

test("reloaded graph batch query failure cannot fall through to another paid submission", async () => {
    const { events } = await generateHarness({ type: "image", count: 2, running: true, queryFails: true });
    assert.deepEqual(events.slice(0, 2), [["read", "first"], ["read", "second"]]);
    assert.equal(events[2][0], "warning");
    assert.equal(events.length, 3);
});

test("duplicate graph image click during preparation cannot plan or submit another batch", async () => {
    const { events } = await generateHarness({ type: "image", count: 2, blocked: true });
    assert.deepEqual(events, []);
});

test("page image batch saves all nodes once then submits distinct graph children", async () => {
    const { events, nodesRef } = await generateHarness({ type: "image", count: 2 });
    assert.equal(events.filter((event) => event === "saved").length, 1);
    const tasks = events.filter((event) => event[0] === "graph");
    assert.equal(tasks.length, 2);
    assert.notEqual(tasks[0][2], tasks[1][2]);
    assert.notEqual(tasks[0][3], tasks[1][3]);
    assert.equal(nodesRef.current.length, 3);
});

test("page graph image does not dispatch after failed node persistence", async () => {
    let sends = 0;
    const failed = Promise.reject(new Error("save failed"));
    const submit = loadSubmission({ useCallback: (fn) => fn, projectId: "p", nodesRef: { current: [] },
        editorWriteRef: { current: failed }, activeProjectIdRef: { current: "p" },
        editorEpochRef: { current: 1 }, useUserStore: { getState: () => ({ sessionVersion: 1 }) },
        StaleSessionError: class extends Error {}, graphImageSubmissions: { submit: () => { sends++; } },
        createCanvasImageTask: () => { sends++; },
    });
    await assert.rejects(submit("source", "image", "request", {}, "prompt", []), /save failed/);
    assert.equal(sends, 0);
});

test("page generate queries all uncertain image children without a new submission", async () => {
    const reads = [];
    const deps = { useCallback: (fn) => fn, graphVersion: 1,
        useUserStore: { getState: () => ({ token: "t", user: { id: "u" } }) },
        graphImageSubmissions: { has: () => true, list: () => [
            { sourceId: "source", nodeId: "first" }, { sourceId: "source", nodeId: "second" }],
            query: async (id) => { reads.push(id); } },
        graphAudioSubmissions: {}, submitGraphAudio() {}, submitGraphImage() {}, commitEditorPatch() {},
        projectId: "p", message: {}, effectiveConfig: {}, openUserSettings() {}, setNodes() {}, setConnections() {},
    };
    await loadSubmission(deps, "handleGenerateNode")("source", "image", "prompt");
    assert.deepEqual(reads, ["first", "second"]);
});

test("page retry reads original relational image and refreshes without legacy mutation", async () => {
    const node = { id: "image", type: "image", metadata: { status: "loading", imageTaskId: "original" } };
    const events = [];
    const store = { token: "t", user: { id: "u" }, sessionVersion: 1 };
    const deps = { useCallback: (fn) => fn, graphVersion: 1, projectId: "p", effectiveConfig: {},
        useUserStore: { getState: () => store }, nodesRef: { current: [node] },
        retryAttemptsRef: { current: new Map() }, editorEpochRef: { current: 1 },
        graphAudioSubmissions: { has: () => false }, graphImageSubmissions: { has: () => false },
        NODE_STATUS_LOADING: "loading", CanvasNodeType: { Image: "image", Video: "video", Audio: "audio" },
        isCanvasImageNodeType: (type) => type === "image",
        getCanvasGraphImage: async (project, id) => { events.push(["read", project, id]); },
        useCanvasStore: { getState: () => ({ refreshRemoteProjects: async () => { events.push("refresh"); } }) },
        pollCanvasImageTaskStatus() { throw new Error("legacy read"); },
        message: { info() {}, error(error) { throw new Error(error); } }, getErrorMessage: (error) => error.message,
        handleGenerateNode() {}, imageOperations: [], modal: {}, openUserSettings() {},
        retryAdvancedImageOperation() {}, startComposeNode() {}, submitGraphAudio() {}, submitGraphImage() {},
        setNodes() { throw new Error("legacy mutation"); },
    };
    await loadSubmission(deps, "handleRetryNode")(node);
    assert.deepEqual(events, [["read", "p", "original"], "refresh"]);
});

test("page completed image retry uses saved prompt and graph submission without local loading", async () => {
    const node = { id: "image", type: "image", metadata: { status: "error", generationType: "generation",
        prompt: "saved", imagePromptCompiled: "compiled", model: "image", content: "old-result" } };
    const events = [];
    const deps = { useCallback: (fn) => fn, graphVersion: 1, projectId: "p", effectiveConfig: {},
        useUserStore: { getState: () => ({ token: "t", user: { id: "u" }, sessionVersion: 1 }) },
        nodesRef: { current: [node] }, connectionsRef: { current: [] },
        retryAttemptsRef: { current: new Map() }, editorEpochRef: { current: 1 },
        graphAudioSubmissions: { has: () => false }, graphImageSubmissions: { has: () => false },
        NODE_STATUS_LOADING: "loading", CanvasNodeType: { Image: "image", Video: "video", Audio: "audio" },
        isCanvasImageNodeType: (type) => type === "image", isPanoramaNodeType: () => false,
        findRetrySourceNode: () => node, isAiConfigReady: () => true, nanoid: () => "new",
        submitGraphImage: async (...args) => { events.push(args); },
        message: { warning(error) { throw new Error(error); } }, getErrorMessage: (error) => error.message,
        handleGenerateNode() {}, imageOperations: [], modal: {}, openUserSettings() {},
        retryAdvancedImageOperation() {}, startComposeNode() {}, submitGraphAudio() {},
        setNodes() { throw new Error("local loading must not be written"); }, setRunningNodeId() {},
        canvasSubmissionStatesRef: { current: new Map() },
    };
    await loadSubmission(deps, "handleRetryNode")(node);
    assert.equal(events.length, 1);
    assert.equal(events[0][4], "compiled");
    assert.equal(node.metadata.content, "old-result");
});

test("page history captures relational semantics without a generated output snapshot", () => {
    const nodes = [{ id: "image", currentAttemptId: "task", metadata: { content: "generated" } }];
    const semantics = [{ id: "image", metadata: { prompt: "saved" } }];
    const project = { graphVersion: 1 };
    const capture = loadSubmission({ useCallback: (fn) => fn, projectId: "p", nodesRef: { current: nodes },
        connectionsRef: { current: [] }, backgroundMode: "dots", showImageInfo: false, agentConfig: null,
        historyNodes: (value) => value,
        useCanvasStore: { getState: () => ({ openProject: () => project }) },
        canvasGraphHistoryNodes: (source, value) => { assert.equal(source, project); assert.equal(value, nodes); return semantics; },
    }, "createHistoryEntry");
    assert.deepEqual(capture().nodes, semantics);
});

test("relational layout undo commits through graph content and never sends node workspace", async () => {
    const project = { graphVersion: 1, nodes: [{ id: "image", position: { x: 40, y: 0 }, metadata: {} }] };
    const entry = { nodes: [{ id: "image", position: { x: 10, y: 0 }, metadata: {} }], connections: [],
        agentConfig: null, backgroundMode: "dots", showImageInfo: false };
    const writes = [];
    const deps = { useCallback: (fn) => fn, projectId: "p", historyCommitTimerRef: { current: null },
        applyingHistoryRef: { current: false }, nodesRef: { current: project.nodes },
        useCanvasStore: { getState: () => ({ openProject: () => project }) }, NODE_RUNTIME_METADATA_KEYS: [],
        canvasContentChanged: () => false, canvasGraphChange: () => ({ nodes: [{}], edges: [], deleteNodeIds: [], deleteEdgeIds: [] }),
        setLocalBackgroundMode() {}, setLocalShowImageInfo() {},
        commitEditorPatch: async (patch) => { writes.push(patch); },
        syncEditorWorkspace() { throw new Error("node layouts must not use workspace"); },
        canvasWorkspacePatch: () => ({ nodeLayouts: { image: { position: { x: 10, y: 0 } } } }),
        setLocalNodes() {}, setSelectedNodeIds() {}, setSelectedConnectionId() {}, setContextMenu() {},
        setReferencePickerNodeId() {}, setTimeout() {},
    };
    await loadSubmission(deps, "applyHistory")(entry);
    assert.equal(writes.length, 1);
    assert.equal(writes[0].nodes[0].position.x, 10);
});

test("relational stop button describes intent and disables after confirmed intent", () => {
    const content = readFileSync(new URL("../components/canvas-node.tsx", import.meta.url), "utf8");
    const tree = ts.createSourceFile("node.tsx", content, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    let declaration;
    function visit(item) {
        if (ts.isFunctionDeclaration(item) && item.name?.text === "LoadingContent") declaration = item.getText(tree);
        else ts.forEachChild(item, visit);
    }
    visit(tree);
    const code = ts.transpileModule(`${declaration}; exports.render = LoadingContent;`, { compilerOptions: {
        target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS, jsx: ts.JsxEmit.ReactJSX,
    } }).outputText;
    const exports = {};
    const jsx = (type, props) => ({ type, props });
    new Function("exports", "require", "useRef", "useState", "useEffect", "CanvasNodeType", "LogoLoader",
        "formatDuration", code)(exports, () => ({ jsx, jsxs: jsx }), () => ({ current: 1000 }),
        () => [2000, () => {}], () => {}, { Image: "image", Panorama: "panorama", Video: "video" },
        "loader", () => "1s");
    const element = exports.render({ node: { type: "image", currentAttemptId: "task",
        metadata: { cancelRequestedAt: "confirmed" } }, theme: { node: {}, toolbar: {} }, onStop() {} });
    const button = element.props.children.find((child) => child?.type === "button");
    assert.equal(button.props.disabled, true);
    assert.equal(button.props.children, "已请求停止");
    assert.match(button.props.title, /服务端/);
});

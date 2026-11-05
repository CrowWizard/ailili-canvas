import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("./canvas-generation-stop.ts", import.meta.url), "utf8");
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
const exports = {};
new Function("exports", compiled)(exports);
const { CanvasGenerationStoppedError, canvasGenerationCurrent, stoppedCanvasGenerationLog } = exports;
const config = { model: "provider-model", apiKey: "must-not-persist", baseUrl: "https://private.invalid", channelMode: "remote", size: "1024x1024", quality: "high", videoSeconds: "6", count: "5" };
const node = { id: "video-node", type: "video", title: "shot", position: { x: 0, y: 0 }, width: 640, height: 360, metadata: { status: "loading", startedAt: 1000, videoTaskId: "video-task", model: "video-model", progress: 42 } };

test("stop history marks unsubmitted separately and excludes provider task", () => {
    const log = stoppedCanvasGenerationLog(node, config, "project", 2000, true);
    assert.equal(log.stoppedBeforeSubmit, true);
    assert.equal(log.task, undefined);
    assert.equal(log.taskNotice, "已停止，尚未提交生成请求");
    assert.equal(log.stoppedAt, 2000);
    assert.equal(log.config.count, "1");
    assert.equal(JSON.stringify(log).includes("must-not-persist"), false);
});

test("submitted task history retains its original identity and actual billing notice", () => {
    const log = stoppedCanvasGenerationLog(node, config, "project", 2000, false);
    assert.equal(log.task.id, "video-task");
    assert.match(log.taskNotice, /继续生成/);
    assert.match(log.taskNotice, /实际生成结算/);
    assert.equal(log.status, "生成中");
});

test("only the exact active generation can update its node after stop or restart", () => {
    assert.equal(canvasGenerationCurrent(node, 1000), true);
    assert.equal(canvasGenerationCurrent({ ...node, metadata: { ...node.metadata, generationStoppedAt: 1500 } }, 1000), false);
    assert.equal(canvasGenerationCurrent({ ...node, metadata: { ...node.metadata, startedAt: 3000 } }, 1000), false);
    assert.equal(canvasGenerationCurrent(undefined, 1000), false);
    assert.ok(new CanvasGenerationStoppedError() instanceof Error);
});


const canvasText = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
const canvasAST = ts.createSourceFile("page.tsx", canvasText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
function declaration(name) {
    let result;
    function visit(item) {
        if (ts.isVariableDeclaration(item) && item.name.getText(canvasAST) === name) result = `const ${item.getText(canvasAST)};`;
        else ts.forEachChild(item, visit);
    }
    visit(canvasAST);
    assert.ok(result, `missing behavior ${name}`);
    return result;
}
const deferred = () => { let resolve, reject; const promise = new Promise((yes, no) => { resolve = yes; reject = no; }); return { promise, resolve, reject }; };
function stopHarness({ kind = "image", submitted = true, historyGate, workspaceGate, rejectHistory = false,
    graphVersion = 0 } = {}) {
    const taskKey = kind === "video" ? "videoTaskId" : "imageTaskId";
    const current = { ...node, type: kind, metadata: { status: "loading", startedAt: 1000, [taskKey]: "old-task", prompt: "prompt" } };
    const nodesRef = { current: [current] };
    const states = new Map([["old-task", { submitted, sourceId: current.id }]]);
    const session = { token: "test", sessionVersion: 1 };
    const events = [], history = [], errors = [];
    const deps = {
        nodesRef, canvasSubmissionStatesRef: { current: states }, canvasRunTokensRef: { current: new Map() }, typedImageSubmissionsRef: { current: new Set() }, retryAttemptsRef: { current: new Map() }, editorEpochRef: { current: 1 },
        NODE_STATUS_LOADING: "loading", CanvasNodeType: { Image: "image", Video: "video", Config: "config" },
        CanvasGenerationStoppedError, stoppedCanvasGenerationLog, StaleSessionError: class extends Error {},
        isCanvasImageNodeType: (type) => type === "image", canvasVideoTaskId: (meta) => meta?.videoTaskId,
        useUserStore: { getState: () => session }, useCanvasStore: { getState: () => ({ openProject: () => ({ nodes: nodesRef.current }) }) },
        projectId: "project", graphVersion, effectiveConfig: config, buildGenerationConfig: () => config,
        activeProjectIdRef: { current: "project" }, stoppingGraphAudioRef: { current: new Set() },
        stopCanvasGraphAudio: async (project, id) => { events.push(["intent", project, id]); },
        saveImageGenerationLogs: async (_token, items) => { events.push("history"); if (historyGate) await historyGate.promise; if (rejectHistory) throw new Error("history failed"); history.push(...items); return { data: items }; },
        saveVideoGenerationLogs: async (_token, items) => { events.push("history"); if (historyGate) await historyGate.promise; if (rejectHistory) throw new Error("history failed"); history.push(...items); return { data: items }; },
        canvasWorkspacePatch: (_before, after) => after,
        syncEditorWorkspace: async () => { events.push("workspace"); if (workspaceGate) await workspaceGate.promise; },
        setLocalNodes: (items) => { events.push("local"); nodesRef.current = items; }, setRunningNodeId: () => { events.push("release"); },
        getErrorMessage: (err) => err.message, message: { info: () => {}, error: (value) => errors.push(value) },
    };
    deps.useCanvasStore.getState = () => ({ openProject: () => ({ nodes: nodesRef.current }),
        refreshRemoteProjects: async () => { events.push("refresh"); } });
    const code = ts.transpileModule(`${declaration("beforeCanvasSubmission")}\n${declaration("handleStopNode")}\nexports.stop = handleStopNode; exports.submit = beforeCanvasSubmission;`.replaceAll("\\n", "\n"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    const target = {};
    new Function("exports", ...Object.keys(deps), code)(target, ...Object.values(deps));
    return { ...target, nodesRef, current, events, history, errors, states, session };
}

test("canvas stop confirms history and workspace before releasing the node", async () => {
    const historyGate = deferred(), workspaceGate = deferred();
    const h = stopHarness({ submitted: false, historyGate, workspaceGate });
    const stopping = h.stop(h.current);
    const submit = h.submit(h.current.id, "old-task");
    const denied = assert.rejects(submit, CanvasGenerationStoppedError);
    assert.equal(h.nodesRef.current[0].metadata.status, "loading");
    historyGate.resolve();
    await new Promise(setImmediate);
    assert.deepEqual(h.events, ["history", "workspace"]);
    assert.equal(h.nodesRef.current[0].metadata.status, "loading");
    workspaceGate.resolve();
    await stopping;
    await denied;
    assert.deepEqual(h.events, ["history", "workspace", "local", "release"]);
    assert.equal(h.nodesRef.current[0].metadata.status, "idle");
    assert.equal(h.history[0].stoppedBeforeSubmit, true);
    assert.equal(h.states.get("old-task").submitted, false);
});

test("relational image stop only records server intent and preserves running facts", async () => {
    const h = stopHarness({ graphVersion: 1 });
    await h.stop(h.current);
    assert.deepEqual(h.events, [["intent", "project", "old-task"], "refresh"]);
    assert.equal(h.nodesRef.current[0].metadata.status, "loading");
    assert.equal(h.nodesRef.current[0].metadata.generationStoppedAt, undefined);
    assert.equal(h.history.length, 0);
});

test("canvas failed stop save keeps the original wait and allows the original prepared submission", async () => {
    const h = stopHarness({ submitted: false, rejectHistory: true });
    const stopping = h.stop(h.current);
    await h.submit(h.current.id, "old-task");
    await stopping;
    assert.equal(h.nodesRef.current[0].metadata.status, "loading");
    assert.equal(h.nodesRef.current[0].metadata.generationStoppedAt, undefined);
    assert.equal(h.states.get("old-task").submitted, true);
    assert.equal(h.errors.length, 1);
});

test("canvas submitted video remains in history and an old task cannot submit into a restarted node", async () => {
    const h = stopHarness({ kind: "video" });
    await h.stop(h.current);
    assert.equal(h.history[0].task.id, "old-task");
    assert.equal(h.history[0].stoppedBeforeSubmit, false);
    h.nodesRef.current = [{ ...h.current, metadata: { status: "loading", startedAt: 3000, videoTaskId: "new-task" } }];
    await assert.rejects(h.submit(h.current.id, "old-task"), CanvasGenerationStoppedError);
    assert.equal(canvasGenerationCurrent(h.nodesRef.current[0], 1000), false);
    assert.equal(canvasGenerationCurrent(h.nodesRef.current[0], 3000), true);
});

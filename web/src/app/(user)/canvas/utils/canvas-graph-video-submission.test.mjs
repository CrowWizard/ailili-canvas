import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
const ast = ts.createSourceFile("page.tsx", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
function callback(name, deps) {
    let found;
    function visit(node) {
        if (ts.isVariableDeclaration(node) && node.name.getText(ast) === name) found = node;
        else ts.forEachChild(node, visit);
    }
    visit(ast);
    assert.ok(found, name);
    const code = ts.transpileModule(`exports.fn = ${found.initializer.arguments[0].getText(ast)};`, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    const exports = {};
    new Function("exports", ...Object.keys(deps), code)(exports, ...Object.values(deps));
    return exports.fn;
}

test("page video submission waits for writes and retains node and session guards", async () => {
    let release;
    const writes = new Promise((done) => { release = done; });
    const calls = [], nodesRef = { current: [{ id: "source" }, { id: "video" }] };
    let version = 1;
    const submit = callback("submitGraphVideo", {
        useCallback: (fn) => fn, projectId: "p", nodesRef, editorWriteRef: { current: writes },
        activeProjectIdRef: { current: "p" }, editorEpochRef: { current: 1 },
        useUserStore: { getState: () => ({ sessionVersion: version }) }, StaleSessionError: class extends Error {},
        graphVideoSubmissions: { async submit(entry, send) { calls.push(entry); await send(); } },
        createCanvasGraphVideoTask: async (...args) => calls.push(args),
    });
    const pending = submit("source", "video", "request", {}, "hello", {});
    assert.equal(calls.length, 0);
    release(); await pending;
    assert.equal(calls[1][3].nodeId, "video");
    assert.equal(calls[1][3].isCurrent(), true);
    version = 2;
    assert.equal(calls[1][3].isCurrent(), false);
});

test("reloaded running video retry only queries graph and refreshes without old API", async () => {
    const node = { id: "video", type: "video", metadata: { status: "loading", videoTaskId: "attempt" } };
    const calls = [];
    const retry = callback("handleRetryNode", {
        useCallback: (fn) => fn, useUserStore: { getState: () => ({ token: "t", user: { id: "u" }, sessionVersion: 1 }) },
        nodesRef: { current: [node] }, retryAttemptsRef: { current: new Map() }, editorEpochRef: { current: 1 },
        graphVersion: 1, projectId: "p", CanvasNodeType: { Video: "video" }, NODE_STATUS_LOADING: "loading",
        graphVideoSubmissions: { has: () => false }, graphImageSubmissions: { has: () => false },
        graphAudioSubmissions: { has: () => false }, effectiveConfig: {},
        getCanvasGraphVideo: async (...args) => calls.push(["read", ...args]),
        useCanvasStore: { getState: () => ({ refreshRemoteProjects: async () => calls.push(["refresh"]) }) },
        message: { info() {}, warning(error) { throw new Error(error); } }, getErrorMessage: (e) => e.message,
        handleGenerateNode() { throw new Error("replayed POST"); },
    });
    await retry(node);
    assert.deepEqual(calls, [["read", "p", "attempt"], ["refresh"]]);
});

test("reloaded video sequence queries each original shot before configuration or planning", async () => {
    const source = { id: "group", metadata: { sequenceShotIds: ["one", "two"] } };
    const nodesRef = { current: [source, ...["one", "two"].map((id) => ({ id,
        metadata: { sequenceGroupId: "group", status: "loading", videoTaskId: id } }))] };
    const calls = [];
    const generate = callback("handleGenerateNode", {
        useUserStore: { getState: () => ({ token: "t", user: { id: "u" }, sessionVersion: 1 }) },
        graphVersion: 1, projectId: "p", nodesRef, graphVideoSubmissions: { has: () => false },
        editorEpochRef: { current: 1 },
        getCanvasGraphVideo: async (_p, id) => calls.push(id),
        useCanvasStore: { getState: () => ({ refreshRemoteProjects: async () => calls.push("refresh") }) },
        message: { warning(error) { throw new Error(error); } }, getErrorMessage: (e) => e.message,
    });
    await generate("group", "video", "prompt");
    assert.deepEqual(calls, ["one", "two", "refresh"]);
});

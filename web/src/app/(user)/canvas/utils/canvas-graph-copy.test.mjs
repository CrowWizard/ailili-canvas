import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const compile = (source) => ts.transpileModule(source, { compilerOptions: {
    module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022,
} }).outputText;
const state = {}, graph = {};
new Function("exports", compile(readFileSync(new URL("./canvas-project-state.ts", import.meta.url), "utf8")))(state);
new Function("exports", "require", compile(readFileSync(new URL("./canvas-graph-state.ts", import.meta.url), "utf8")))(graph, () => state);
const source = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
const ast = ts.createSourceFile("page.tsx", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
let declaration;
function visit(item) {
    if (ts.isVariableDeclaration(item) && item.name.getText(ast) === "duplicateNode") declaration = item.getText(ast);
    else ts.forEachChild(item, visit);
}
visit(ast);
assert.ok(declaration);

function setup({ fail = false } = {}) {
    const group = { id: "group", type: "group", title: "组", position: { x: 0, y: 0 }, metadata: {} };
    const child = { id: "child", type: "image", title: "图片", position: { x: 10, y: 20 },
        currentAttemptId: "task", metadata: { groupId: "group", status: "loading", imageTaskId: "task",
            imageOperation: { taskId: "image-op" }, content: "/api/files/file/content", storageKey: "server:file" } };
    const nodesRef = { current: [group, child] };
    const connectionsRef = { current: [{ id: "edge", fromNodeId: "group", toNodeId: "child", configJson: "{}" }] };
    const original = structuredClone(nodesRef.current), events = [], errors = [];
    let release;
    const gate = new Promise((resolve) => { release = resolve; });
    const session = { sessionVersion: 1 }, editorEpochRef = { current: 1 };
    let ordinal = 0;
    const deps = { useCallback: (fn) => fn, graphVersion: 1, nodesRef, connectionsRef,
        projectId: "p", activeProjectIdRef: { current: "p" }, editorEpochRef,
        useUserStore: { getState: () => session }, getGroupedNodeIds: () => new Set(["group", "child"]),
        copyGraphNode: graph.copyGraphNode, nanoid: () => `copy-${++ordinal}`,
        detachImageOperation: (node) => node, CanvasNodeType: { Group: "group" },
        commitEditorPatch: async (patch) => {
            events.push("request");
            const next = typeof patch === "function" ? patch({ nodes: nodesRef.current, connections: connectionsRef.current }) : patch;
            await gate;
            if (fail) throw new Error("server rejected");
            events.push("ack"); nodesRef.current = next.nodes; connectionsRef.current = next.connections;
        },
        setNodes: () => events.push("local-nodes"), setConnections: () => events.push("local-edges"),
        setSelectedNodeIds: () => events.push("select"), setSelectedConnectionId() {}, setDialogNodeId() {},
        message: { error: (value) => errors.push(value) }, getErrorMessage: (error) => error.message,
    };
    const api = {};
    new Function("exports", ...Object.keys(deps), compile(`const ${declaration}; exports.copy = duplicateNode;`))(
        api, ...Object.values(deps));
    return { ...api, nodesRef, connectionsRef, original, events, errors, release, editorEpochRef, session };
}

test("graph node duplication waits for atomic content save and detaches copied task facts", async () => {
    const h = setup();
    const saving = h.copy("group");
    assert.deepEqual(h.nodesRef.current, h.original);
    assert.deepEqual(h.events, ["request"]);
    h.release();
    await saving;
    const [group, child] = h.nodesRef.current.slice(2);
    assert.notEqual(group.id, "group");
    assert.equal(child.metadata.groupId, group.id);
    assert.equal(child.currentAttemptId, undefined);
    assert.equal(child.metadata.status, undefined);
    assert.equal(child.metadata.imageTaskId, undefined);
    assert.equal(child.metadata.imageOperation, undefined);
    assert.equal(child.metadata.storageKey, "server:file");
    assert.deepEqual(child.position, { x: 46, y: 56 });
    assert.equal(h.connectionsRef.current[1].fromNodeId, group.id);
    assert.equal(h.connectionsRef.current[1].toNodeId, child.id);
    assert.deepEqual(h.nodesRef.current.slice(0, 2), h.original);
    assert.deepEqual(h.events, ["request", "ack", "select"]);
});

test("graph node duplication failure preserves original nodes and selection", async () => {
    const h = setup({ fail: true });
    const saving = h.copy("group");
    h.release();
    await saving;
    assert.deepEqual(h.nodesRef.current, h.original);
    assert.deepEqual(h.events, ["request"]);
    assert.deepEqual(h.errors, ["server rejected"]);
});

test("graph node duplication does not select stale nodes after editor replacement", async () => {
    const h = setup();
    const saving = h.copy("group");
    h.editorEpochRef.current++;
    h.release();
    await saving;
    assert.equal(h.events.includes("select"), false);
});

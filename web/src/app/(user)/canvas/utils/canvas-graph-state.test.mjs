import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const state = {};
new Function("exports", ts.transpileModule(readFileSync(new URL("./canvas-project-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(state);
const graph = {};
new Function("exports", "require", ts.transpileModule(readFileSync(new URL("./canvas-graph-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(graph, () => state);

function fixture() {
    const source = { id: "a", nodeType: "audio", title: "audio", contentJson: JSON.stringify({ metadata: { prompt: "hello" } }),
        positionX: 0, positionY: 0, width: 320, height: 240, layoutJson: "{}", ordinal: 0 };
    return { id: "p", graphVersion: 1, flowRevision: 4, agentConfig: null,
        nodes: [{ id: "a", type: "audio", title: "audio", position: { x: 0, y: 0 }, width: 320, height: 240,
            currentAttemptId: "task", metadata: { prompt: "hello", content: "/api/files/result/content", storageKey: "server:result",
                status: "success", progress: 100, startedAt: 1000, audioTaskId: "task", durationMs: 2000 } }],
        connections: [], graphState: { nodes: [source], edges: [], configJson: "{}", attempts: [], outputs: [], view: {} } };
}

test("image generation draft retains confirmed media and excludes invented runtime", () => {
    const before = fixture().nodes;
    const proposed = [{ ...before[0], metadata: { prompt: "new prompt", status: "loading", progress: 0,
        content: undefined, storageKey: "", imageTaskId: "not-accepted" } },
        { ...before[0], id: "new", metadata: { prompt: "new", status: "loading", imageTaskId: "pending" } }];
    const next = graph.canvasGraphImageDraft(before, proposed);
    assert.equal(next[0].metadata.content, before[0].metadata.content);
    assert.equal(next[0].metadata.storageKey, before[0].metadata.storageKey);
    assert.equal(next[0].metadata.prompt, "new prompt");
    for (const node of next) {
        assert.equal(node.metadata.status, undefined);
        assert.equal(node.metadata.imageTaskId, undefined);
    }
});

test("relational project copies rebuild IDs and typed references without inheriting runtime or replacing prompt text", () => {
    const source = fixture();
    source.runtimeRevision = 9;
    source.cover = { mode: "image", nodeId: "a" };
    source.assistantDraft = { prompt: "a", referenceIds: ["a", "missing"] };
    source.pendingAgentRequest = { prompt: "must not run", assets: [] };
    source.chatSessions = [{ id: "chat", lastRunId: "run" }];
    source.activeChatId = "chat";
    source.graphState.configJson = '{"agentConfig":null,"setting":"retained"}';
    Object.assign(source.nodes[0].metadata, { prompt: "a", batchChildIds: ["b"], primaryImageId: "b",
        firstFrameNodeId: "b", references: ["server:reference"], imageOperation: { id: "operation", sourceNodeId: "b" } });
    source.nodes.push({ ...structuredClone(source.nodes[0]), id: "b", metadata: {
        batchRootId: "a", groupId: "a", seedAudioReferenceDrafts: { audio: ["a"], image: ["missing"] },
        klingMultiPrompt: [{ textNodeId: "a", duration: "2" }], klingElementList: [{ name: "a", nodeIds: ["a"] }],
        imagePromptGeneration: { references: ["server:reference"], prompt: "a" } } });
    source.connections = [{ id: "edge", fromNodeId: "a", toNodeId: "b", edgeType: "reference", configJson: "{}" }];
    const original = structuredClone(source);
    let ordinal = 0;
    const copy = graph.canvasGraphProjectCopy(source, "copy", () => `new-${++ordinal}`);
    assert.equal(copy.id, "copy");
    assert.equal(copy.graphVersion, 1);
    assert.deepEqual([copy.flowRevision, copy.runtimeRevision, copy.metadataRevision, copy.workspaceRevision], [0, 0, 0, 0]);
    assert.deepEqual(copy.graphState.nodes, []);
    assert.deepEqual(copy.graphState.attempts, []);
    assert.deepEqual(copy.graphState.outputs, []);
    assert.equal(JSON.parse(copy.graphState.configJson).setting, "retained");
    const [a, b] = copy.nodes;
    assert.equal(a.currentAttemptId, undefined);
    assert.equal(a.metadata.audioTaskId, undefined);
    assert.equal(a.metadata.status, undefined);
    assert.equal(a.metadata.content, "/api/files/result/content");
    assert.equal(a.metadata.storageKey, "server:result");
    assert.equal(a.metadata.prompt, "a");
    assert.equal(a.metadata.imageOperation, undefined);
    assert.deepEqual(a.metadata.batchChildIds, [b.id]);
    assert.equal(a.metadata.primaryImageId, b.id);
    assert.equal(a.metadata.firstFrameNodeId, b.id);
    assert.deepEqual(a.metadata.references, ["server:reference"]);
    assert.equal(b.metadata.groupId, a.id);
    assert.equal(b.metadata.batchRootId, a.id);
    assert.deepEqual(b.metadata.seedAudioReferenceDrafts, { audio: [a.id], image: [] });
    assert.equal(b.metadata.klingMultiPrompt[0].textNodeId, a.id);
    assert.equal(b.metadata.klingElementList[0].name, "a");
    assert.deepEqual(b.metadata.klingElementList[0].nodeIds, [a.id]);
    assert.deepEqual(copy.assistantDraft, { prompt: "a", referenceIds: [a.id] });
    assert.deepEqual(copy.cover, { mode: "image", nodeId: a.id });
    assert.notEqual(copy.connections[0].id, "edge");
    assert.equal(copy.connections[0].fromNodeId, a.id);
    assert.equal(copy.connections[0].toNodeId, b.id);
    assert.deepEqual(copy.chatSessions, []);
    assert.equal(copy.activeChatId, null);
    assert.equal(copy.pendingAgentRequest, undefined);
    assert.deepEqual(source, original);
});

test("relational project copy rejects duplicate nodes and dangling edges before any save", () => {
    const source = fixture();
    source.nodes.push(structuredClone(source.nodes[0]));
    assert.throws(() => graph.canvasGraphProjectCopy(source, "copy", () => "new"), /节点/);
    source.nodes.pop();
    source.connections = [{ id: "edge", fromNodeId: "a", toNodeId: "missing" }];
    assert.throws(() => graph.canvasGraphProjectCopy(source, "copy", () => "new"), /连线/);
});

test("actual image dimensions follow the output without becoming semantic content or changing user layout", () => {
    const before = fixture();
    before.graphState.nodes[0].nodeType = "image";
    before.graphState.nodes[0].currentAttemptId = "image";
    before.graphState.attempts = [{ id: "image", kind: "image", nodeId: "a", status: "completed", progress: 100 }];
    before.graphState.outputs = [{ id: "output", attemptId: "image", nodeId: "a", role: "primary", ordinal: 0,
        storageObjectId: "file", mimeType: "image/png", width: 640, height: 480 }];
    const merged = state.mergeCanvasProjectSnapshots(before, structuredClone(before));
    assert.equal(merged.nodes[0].metadata.naturalWidth, 640);
    assert.equal(merged.nodes[0].metadata.naturalHeight, 480);
    assert.equal(merged.nodes[0].width, 320);
    assert.deepEqual(graph.canvasGraphChange(merged, structuredClone(merged)).nodes, []);
    const proposed = structuredClone(merged.nodes);
    proposed[0].metadata.naturalWidth = undefined;
    proposed[0].metadata.naturalHeight = undefined;
    assert.equal(graph.canvasGraphImageDraft(merged.nodes, proposed)[0].metadata.naturalWidth, 640);
    const incoming = structuredClone(merged.nodes);
    incoming[0].metadata.naturalWidth = 800;
    assert.equal(graph.mergeCanvasGraphDisplayNodes(merged.nodes, merged.nodes, incoming)[0].metadata.naturalWidth, 800);
});

test("poll and timer facts never become relational edits", () => {
    const before = fixture();
    const after = structuredClone(before);
    Object.assign(after.nodes[0].metadata, { progress: 50, generationDurationMs: 4000, errorDetails: "network" });
    const delta = graph.canvasGraphChange(before, after);
    assert.deepEqual(delta.nodes, []);
    assert.deepEqual(delta.edges, []);
    assert.deepEqual(delta.deleteNodeIds, []);
    assert.equal(delta.expectedRevision, 4);
});

test("relational undo snapshot excludes generated media and pointer while retaining edits and layout", () => {
    const project = fixture();
    const local = structuredClone(project.nodes);
    local[0].metadata.prompt = "unsaved text";
    local[0].position.x = 220;
    const snapshot = graph.canvasGraphHistoryNodes(project, local);
    assert.equal(snapshot[0].currentAttemptId, undefined);
    assert.equal(snapshot[0].metadata.status, undefined);
    assert.equal(snapshot[0].metadata.audioTaskId, undefined);
    assert.equal(snapshot[0].metadata.content, undefined);
    assert.equal(snapshot[0].metadata.storageKey, undefined);
    assert.equal(snapshot[0].metadata.prompt, "unsaved text");
    assert.equal(snapshot[0].position.x, 220);
    local[0].metadata.content = "user replacement";
    local[0].metadata.storageKey = "server:user";
    assert.equal(graph.canvasGraphHistoryNodes(project, local)[0].metadata.storageKey, "server:user");
});

test("cancel intent stays a server fact and pointer remains top level during display merges", () => {
    const before = fixture();
    const incoming = structuredClone(before);
    incoming.runtimeRevision = 1;
    incoming.graphState.nodes[0].currentAttemptId = "task";
    incoming.graphState.attempts = [{ id: "task", nodeId: "a", kind: "audio", status: "processing",
        progress: 20, cancelRequestedAt: "2026-01-01T00:00:01Z" }];
    const confirmed = state.mergeCanvasProjectSnapshots(before, incoming);
    assert.equal(confirmed.nodes[0].metadata.cancelRequestedAt, "2026-01-01T00:00:01Z");
    const displayed = graph.mergeCanvasGraphDisplayNodes(before.nodes, before.nodes, confirmed.nodes);
    assert.equal(displayed[0].currentAttemptId, "task");
    assert.equal(Object.hasOwn(displayed[0].metadata, "currentAttemptId"), false);
    assert.deepEqual(graph.canvasGraphChange(confirmed, { ...confirmed, nodes: displayed }).nodes, []);
});

test("edit and drag send only changed rows and never duplicate generated outputs", () => {
    const before = fixture();
    const after = structuredClone(before);
    after.nodes[0].position.x = 100;
    after.nodes[0].metadata.prompt = "changed";
    const delta = graph.canvasGraphChange(before, after);
    assert.equal(delta.nodes.length, 1);
    assert.equal(delta.nodes[0].positionX, 100);
    assert.deepEqual(JSON.parse(delta.nodes[0].contentJson), { metadata: { prompt: "changed" } });
    assert.equal(delta.nodes[0].currentAttemptId, undefined);
    assert.equal(delta.configJson, undefined);
});

test("explicit user replacement stays semantic and removed rows become tombstone commands", () => {
    const before = fixture();
    const after = structuredClone(before);
    after.nodes[0].metadata.content = "new-user-file";
    after.nodes[0].metadata.storageKey = "server:replacement";
    const delta = graph.canvasGraphChange(before, after);
    assert.equal(JSON.parse(delta.nodes[0].contentJson).metadata.storageKey, "server:replacement");
    after.nodes = [];
    assert.deepEqual(graph.canvasGraphChange(before, after).deleteNodeIds, ["a"]);
});

test("unchanged semantic extras, empty metadata and sparse ordinals stay unchanged", () => {
    const before = fixture();
    before.nodes[0].custom = { enabled: true };
    before.graphState.nodes[0].contentJson = JSON.stringify({ custom: { enabled: true }, metadata: { prompt: "hello" } });
    before.graphState.nodes[0].ordinal = 7;
    assert.deepEqual(graph.canvasGraphChange(before, structuredClone(before)).nodes, []);
    const after = structuredClone(before);
    after.nodes[0].metadata.prompt = "edited";
    assert.deepEqual(JSON.parse(graph.canvasGraphChange(before, after).nodes[0].contentJson), {
        custom: { enabled: true }, metadata: { prompt: "edited" },
    });
    before.graphState.nodes[0].contentJson = "{}";
    before.nodes[0].metadata = {};
    delete before.nodes[0].custom;
    assert.deepEqual(graph.canvasGraphChange(before, structuredClone(before)).nodes, []);
});

test("edge transport fields never cause a write and explicit edge settings survive", () => {
    const before = fixture();
    before.connections = [{ id: "edge", fromNodeId: "a", toNodeId: "b", edgeType: "reference", configJson: '{"weight":2}' }];
    before.graphState.edges = [{ ...before.connections[0], ordinal: 8, projectId: "p", deletedAt: "" }];
    assert.deepEqual(graph.canvasGraphChange(before, structuredClone(before)).edges, []);
    const after = structuredClone(before);
    after.connections[0].configJson = '{"weight":3}';
    assert.equal(graph.canvasGraphChange(before, after).edges[0].configJson, '{"weight":3}');
});

test("relational geometry follows content while task facts follow their own revision", () => {
    const current = fixture();
    current.runtimeRevision = 3;
    const incoming = structuredClone(current);
    incoming.flowRevision++;
    incoming.graphState.nodes[0].positionX = 140;
    incoming.nodes[0].position.x = 140;
    const moved = state.mergeCanvasProjectSnapshots(current, incoming);
    assert.equal(moved.nodes[0].position.x, 140);
    const completed = structuredClone(moved);
    completed.runtimeRevision = 4;
    completed.graphState.nodes[0].currentAttemptId = "task";
    completed.graphState.attempts = [{ id: "task", kind: "audio", nodeId: "a", status: "completed", progress: 100,
        startedAt: "2026-01-01T00:00:00Z", completedAt: "2026-01-01T00:00:02Z" }];
    completed.graphState.outputs = [{ id: "out", attemptId: "task", nodeId: "a", role: "primary", ordinal: 0,
        storageObjectId: "fresh", mimeType: "audio/wav", durationMs: 2000, bytes: 10 }];
    const merged = state.mergeCanvasProjectSnapshots(moved, completed);
    assert.equal(merged.nodes[0].metadata.storageKey, "server:fresh");
    assert.equal(merged.nodes[0].metadata.generationDurationMs, 2000);
    assert.equal(merged.runtimeRevision, 4);
    assert.equal(state.mergeCanvasProjectSnapshots(merged, current).nodes[0].metadata.storageKey, "server:fresh");
});

test("retry pointer, user media and tombstones survive late task snapshots", () => {
    const old = fixture();
    old.runtimeRevision = 2;
    old.graphState.nodes[0].currentAttemptId = "old";
    const retry = structuredClone(old);
    retry.runtimeRevision = 3;
    retry.graphState.nodes[0].currentAttemptId = "new";
    retry.graphState.attempts = [{ id: "new", nodeId: "a", kind: "audio", status: "queued", progress: 0 }];
    let merged = state.mergeCanvasProjectSnapshots(retry, old);
    assert.equal(merged.graphState.nodes[0].currentAttemptId, "new");
    assert.equal(merged.nodes[0].metadata.audioTaskId, "new");
    const edited = structuredClone(retry);
    edited.flowRevision++;
    edited.graphState.nodes[0].contentJson = JSON.stringify({ metadata: { content: "manual", storageKey: "server:manual" } });
    merged = state.mergeCanvasProjectSnapshots(edited, retry);
    assert.equal(merged.nodes[0].metadata.storageKey, "server:manual");
    const deleted = { ...edited, flowRevision: edited.flowRevision + 1, nodes: [],
        graphState: { ...edited.graphState, nodes: [] } };
    assert.deepEqual(state.mergeCanvasProjectSnapshots(deleted, old).nodes, []);
});

test("relational batch root displays selected child facts without claiming its attempt pointer", () => {
    const before = fixture();
    before.graphState.nodes = [
        { ...before.graphState.nodes[0], id: "root", nodeType: "image", contentJson: JSON.stringify({ metadata: {
            isBatchRoot: true, primaryImageId: "child", batchChildIds: ["child"],
        } }) },
        { ...before.graphState.nodes[0], id: "child", nodeType: "image", currentAttemptId: "task",
            contentJson: JSON.stringify({ metadata: { batchRootId: "root" } }) },
    ];
    before.graphState.attempts = [{ id: "task", nodeId: "child", kind: "image", status: "completed", progress: 100 }];
    before.graphState.outputs = [{ id: "output", nodeId: "child", attemptId: "task", role: "primary", ordinal: 0,
        storageObjectId: "image", mimeType: "image/png", width: 640, height: 480 }];
    const merged = state.mergeCanvasProjectSnapshots(before, structuredClone(before));
    assert.equal(merged.nodes[0].metadata.storageKey, "server:image");
    assert.equal(merged.nodes[0].metadata.imageTaskId, "task");
    assert.equal(merged.nodes[0].metadata.status, "success");
    assert.equal(merged.nodes[0].currentAttemptId, undefined);
    assert.deepEqual(graph.canvasGraphChange(merged, structuredClone(merged)).nodes, []);
    before.graphState.nodes[1].contentJson = JSON.stringify({ metadata: { batchRootId: "another" } });
    const unrelated = state.mergeCanvasProjectSnapshots(before, structuredClone(before));
    assert.equal(unrelated.nodes[0].metadata.imageTaskId, undefined);
});

test("display-only facts preserve local text, drag previews, replacement media and deleted draft nodes", () => {
    const previous = fixture();
    const local = structuredClone(previous.nodes);
    local[0].metadata.prompt = "unsaved prompt";
    local[0].position.x = 180;
    const next = structuredClone(previous);
    next.nodes[0].metadata.progress = 80;
    next.nodes[0].metadata.content = "new-generated";
    next.nodes[0].metadata.storageKey = "server:new";
    const displayed = graph.mergeCanvasGraphDisplayNodes(local, previous.nodes, next.nodes);
    assert.equal(displayed[0].metadata.prompt, "unsaved prompt");
    assert.equal(displayed[0].position.x, 180);
    assert.equal(displayed[0].metadata.progress, 80);
    assert.equal(displayed[0].metadata.storageKey, "server:new");
    local[0].metadata.content = "user replacement";
    local[0].metadata.storageKey = "server:user";
    assert.equal(graph.mergeCanvasGraphDisplayNodes(local, previous.nodes, next.nodes)[0].metadata.content, "user replacement");
    assert.deepEqual(graph.mergeCanvasGraphDisplayNodes([], previous.nodes, next.nodes), []);
});

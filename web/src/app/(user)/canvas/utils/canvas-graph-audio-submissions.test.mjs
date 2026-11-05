import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

class PendingGenerationTaskError extends Error { constructor(taskId) { super("pending"); this.taskId = taskId; } }
class StaleSessionError extends Error {}

function setup() {
    const api = {};
    const source = ts.transpileModule(readFileSync(new URL("./canvas-graph-audio-submissions.ts", import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    new Function("exports", "require", source)(api, () => ({ PendingGenerationTaskError, StaleSessionError }));
    let current = true, posts = 0, reads = 0, refreshes = 0;
    let read = async () => ({ attempt: { id: "original", status: "processing" }, outputs: [] });
    const controller = new api.CanvasGraphAudioSubmissions({
        read: async (...args) => { reads++; return read(...args); },
        refresh: async () => { refreshes++; },
    });
    const input = { projectId: "p", sourceId: "source", nodeId: "audio", requestId: "original",
        isCurrent: () => current };
    return { controller, input, stats: () => ({ posts, reads, refreshes }),
        submit: async () => { posts++; return { id: "original", status: "queued" }; },
        read(fn) { read = fn; }, switchSession() { current = false; } };
}

test("accepted submission refreshes acknowledged facts and never repeats POST", async () => {
    const c = setup();
    await c.controller.submit(c.input, c.submit);
    assert.equal(c.controller.has("source"), true);
    assert.equal(c.controller.has("audio"), true);
    await c.controller.query("audio");
    assert.deepEqual(c.stats(), { posts: 1, reads: 1, refreshes: 2 });
    c.controller.reconcile([{ id: "unrelated", status: "completed" }]);
    assert.equal(c.controller.has("source"), true);
    c.controller.reconcile([{ id: "original", status: "completed" }]);
    assert.equal(c.controller.has("audio"), false);
});

test("unknown acceptance retains original ID through failed queries without another POST", async () => {
    const c = setup();
    await assert.rejects(c.controller.submit(c.input, async () => { throw new PendingGenerationTaskError("original"); }));
    c.read(async (project, id) => { assert.equal(project, "p"); assert.equal(id, "original"); throw new Error("missing"); });
    await assert.rejects(c.controller.query("source"));
    assert.equal(c.controller.has("audio"), true);
    await assert.rejects(c.controller.submit({ ...c.input, requestId: "replacement" }, c.submit));
    assert.equal(c.stats().posts, 0);
});

test("in flight duplicate clicks and terminal query are isolated", async () => {
    const c = setup();
    let finish;
    const pending = c.controller.submit(c.input, () => new Promise((resolve) => { finish = resolve; }));
    await c.controller.submit(c.input, c.submit);
    assert.equal(c.stats().posts, 0);
    finish({ id: "original", status: "queued" });
    await pending;
    c.read(async () => ({ attempt: { id: "original", status: "completed" }, outputs: [] }));
    await c.controller.query("source");
    assert.equal(c.controller.has("audio"), false);
});

test("explicit rejection releases submission but a session switch cannot publish or query", async () => {
    const c = setup();
    await assert.rejects(c.controller.submit(c.input, async () => { throw new Error("rejected"); }));
    assert.equal(c.controller.has("source"), false);
    await assert.rejects(c.controller.submit(c.input, async () => { c.switchSession(); return { id: "original" }; }), StaleSessionError);
    assert.equal(c.stats().refreshes, 0);
    await assert.rejects(c.controller.query("source"), StaleSessionError);
    assert.equal(c.stats().reads, 0);
});

test("image batch tracks each accepted or uncertain child without replaying siblings", async () => {
    const c = setup();
    await c.controller.submit(c.input, c.submit, true);
    await assert.rejects(c.controller.submit({ ...c.input, nodeId: "second", requestId: "second-id" },
        async () => { throw new PendingGenerationTaskError("second-id"); }, true), PendingGenerationTaskError);
    assert.equal(c.controller.list().length, 2);
    assert.equal(c.controller.get("second").requestId, "second-id");
    await assert.rejects(c.controller.submit({ ...c.input, requestId: "replacement" }, c.submit, true));
    assert.equal(c.stats().posts, 1);
});

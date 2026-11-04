import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const exports = {};
const code = ts.transpileModule(readFileSync(new URL("./canvas-image-task-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
new Function("require", "exports", code)(() => ({ isImageTaskNotFound: (error) => error.code === "IMAGE_TASK_NOT_FOUND" }), exports);
const { canPollCanvasImageTask, matchesCanvasImageTask, canvasImageTaskPollFailure, expireCanvasImageTaskConfirmation, awaitCanvasImagePreparation } = exports;
const node = (metadata = {}) => ({ id: "image", type: "image", metadata: { status: "loading", imageTaskId: "task", startedAt: 1000, content: "confirmed-original", ...metadata } });
const missing = { code: "IMAGE_TASK_NOT_FOUND" };

test("preparation and submission do not poll; matching late task responses cannot replace preparation or terminal state", () => {
    for (const phase of ["preparing", "submitting", "unconfirmed"]) assert.equal(canPollCanvasImageTask(node({ imageTaskPhase: phase })), false);
    assert.equal(canPollCanvasImageTask(node({ imageTaskPhase: "accepted" })), true);
    assert.equal(matchesCanvasImageTask(node({ imageTaskPhase: "preparing" }), "task"), false);
    assert.equal(matchesCanvasImageTask(node(), "other-task"), false);
    assert.equal(matchesCanvasImageTask(node({ status: "success" }), "task"), false);
    assert.equal(matchesCanvasImageTask(node({ status: "error", imageTaskPhase: "unconfirmed" }), "task"), true);
});

test("missing legacy task stops instead of spinning forever and preserves confirmed media", () => {
    const before = node();
    const result = canvasImageTaskPollFailure([before], "image", "task", missing, 31000)[0];
    assert.equal(result.metadata.status, "error");
    assert.equal(result.metadata.imageTaskPhase, "unconfirmed");
    assert.equal(result.metadata.imageTaskId, "task");
    assert.equal(result.metadata.content, "confirmed-original");
    assert.equal(canPollCanvasImageTask(result), false);
    assert.equal(before.metadata.status, "loading");
});

test("uncertain task confirmation has a persistent deadline even when a read stalls", () => {
    const confirming = canvasImageTaskPollFailure([node()], "image", "task", missing, 1001)[0];
    assert.equal(confirming.metadata.status, "loading");
    assert.equal(confirming.metadata.imageTaskPhase, "confirming");
    assert.equal(expireCanvasImageTaskConfirmation([confirming], 30999)[0], confirming);
    const expired = expireCanvasImageTaskConfirmation([confirming], 31000)[0];
    assert.equal(expired.metadata.status, "error");
    assert.equal(expired.metadata.imageTaskPhase, "unconfirmed");
});

test("accepted generation has no overall timeout but a missing accepted record stops automatic polling", () => {
    const accepted = node({ imageTaskPhase: "accepted" });
    assert.equal(expireCanvasImageTaskConfirmation([accepted], 9_000_000)[0], accepted);
    const transient = canvasImageTaskPollFailure([accepted], "image", "task", new Error("network"), 9_000_000)[0];
    assert.equal(transient.metadata.status, "loading");
    assert.equal(canPollCanvasImageTask(transient), true);
    const unavailable = canvasImageTaskPollFailure([accepted], "image", "task", missing, 1001)[0];
    assert.equal(unavailable.metadata.imageTaskPhase, "unconfirmed");
    assert.equal(unavailable.metadata.status, "error");
});

test("late poll failures cannot overwrite another task or a successful result", () => {
    const newTask = node({ imageTaskId: "new-task" });
    const completed = node({ status: "success", content: "generated-image" });
    assert.equal(canvasImageTaskPollFailure([newTask], "image", "task", missing, 40000)[0], newTask);
    assert.equal(canvasImageTaskPollFailure([completed], "image", "task", missing, 40000)[0], completed);
});

test("preparation abort releases the caller and late completion cannot resume submission", async () => {
    const controller = new AbortController();
    const prepared = Promise.withResolvers();
    let posts = 0;
    const run = (async () => { await awaitCanvasImagePreparation(prepared.promise, controller.signal); posts += 1; })();
    const failed = assert.rejects(run, /reference preparation timed out/);
    controller.abort(new Error("reference preparation timed out"));
    await failed;
    prepared.resolve("late reference bytes");
    await Promise.resolve();
    assert.equal(posts, 0);
    const restored = expireCanvasImageTaskConfirmation([node({ imageTaskPhase: "preparing" })], 31000)[0];
    assert.equal(restored.metadata.status, "error");
    assert.equal(restored.metadata.imageTaskPhase, undefined);
    assert.equal(restored.metadata.content, "confirmed-original");
});

test("server-backed image edit references restore stable storage identity before media loading", async () => {
    const pageSource = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const page = ts.createSourceFile("canvas-client-page.tsx", pageSource, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    let declaration;
    const visit = (node) => {
        if (ts.isFunctionDeclaration(node) && node.name?.text === "resolveMetadataReferences") declaration = node;
        else ts.forEachChild(node, visit);
    };
    visit(page);
    assert.ok(declaration, "production reference restoration function exists");
    const source = pageSource.slice(declaration.getFullStart(), declaration.end);
    const exports = {};
    const requested = [];
    const compile = ts.transpileModule(`${source}\nexports.resolve = resolveMetadataReferences;`, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    new Function("resolveImageSource", "exports", compile)(async (...args) => { requested.push(args); return "/api/files/object-1/content"; }, exports);
    const restored = await exports.resolve({ generationType: "edit", references: ["server:object-1"] });
    assert.deepEqual(requested, [["server:object-1", ""]]);
    assert.deepEqual(restored.map(({ storageKey, dataUrl }) => ({ storageKey, dataUrl })), [{ storageKey: "server:object-1", dataUrl: "/api/files/object-1/content" }]);
});

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const pageText = readFileSync(new URL("./page.tsx", import.meta.url), "utf8");
const page = ts.createSourceFile("page.tsx", pageText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
const waitExports = {};
const waitSource = ts.transpileModule(readFileSync(new URL("./video-wait.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
new Function("exports", waitSource)(waitExports);

function extractedFunctions(names, dependencies = {}) {
    const found = new Map();
    function visit(node) {
        if (ts.isFunctionDeclaration(node) && names.includes(node.name?.text)) found.set(node.name.text, node);
        ts.forEachChild(node, visit);
    }
    visit(page);
    names.forEach((name) => assert.ok(found.has(name), `production function ${name} exists`));
    const exports = {};
    const source = `${names.map((name) => found.get(name).getText(page)).join("\n")}\nObject.assign(exports, { ${names.join(", ")} });`;
    const code = ts.transpileModule(source, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    new Function("exports", ...Object.keys(dependencies), code)(exports, ...Object.values(dependencies));
    return exports;
}

test("video replacement preserves history identity and snapshots the prior task and media", () => {
    const { snapshotVideoGenerationAttempt } = extractedFunctions(["snapshotVideoGenerationAttempt", "startVideoLogAttempt"]);
    const original = {
        id: "video-history-1", createdAt: 100, prompt: "test", model: "model", config: {}, references: [],
        videoReferences: [], audioReferences: [], durationMs: 250, size: "720p", resolution: "720", seconds: "5",
        status: "成功", task: { id: "old-task", status: "completed" },
        video: { id: "video-1", storageKey: "server:video-1" },
    };
    const retried = snapshotVideoGenerationAttempt(original, { id: "new-task", task_id: "new-task", status: "queued" });
    assert.equal(retried.id, original.id);
    assert.equal(retried.task.id, "new-task");
    assert.notEqual(retried.task.id, original.task.id);
    assert.equal(retried.status, "生成中");
    assert.equal(retried.attempts.length, 1);
    assert.equal(retried.attempts[0].task.id, "old-task");
    assert.equal(retried.attempts[0].video.storageKey, "server:video-1");
});

test("video retries use unique task IDs and gate active work", () => {
    const { createRetryVideoTask } = extractedFunctions(["createRetryVideoTask"], { nanoid: (() => { let n = 0; return () => `fixture-${++n}`; })() });
    const old = { id: "history-id", task: { id: "old-task" } };
    const ids = [createRetryVideoTask(old).id, createRetryVideoTask(old).id];
    assert.notEqual(ids[0], ids[1]);
    assert.notEqual(ids[0], old.task.id);
    assert.match(pageText, /stoppedAt && log\.stoppedBeforeSubmit/);
    assert.match(pageText, /modal\.confirm\(\{ title: "停止等待？"/);
    assert.match(pageText, /停止后，已提交的任务仍会继续生成且可能继续计费/);
});

test("stopping a submitted video wait detaches it, while an unsubmitted task is blocked", async () => {
    const round = waitExports.createVideoWaitRound(["submitted", "queued"]);
    await round.beforeSubmit("submitted");
    const persisted = [];
    await round.stop(["submitted", "queued"], async (items) => persisted.push(...items));
    assert.deepEqual(persisted, [
        { id: "submitted", stoppedBeforeSubmit: false },
        { id: "queued", stoppedBeforeSubmit: true },
    ]);
    await assert.rejects(round.beforeSubmit("queued"), waitExports.VideoWaitStoppedError);
    assert.equal(round.submitted.has("submitted"), true);
});

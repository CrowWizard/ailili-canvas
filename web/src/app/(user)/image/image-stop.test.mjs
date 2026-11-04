import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const compile = (source) => ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
const waitExports = {};
new Function("exports", compile(readFileSync(new URL("./image-generation-wait.ts", import.meta.url), "utf8")))(waitExports);
const { beginImageGenerationSubmission, ImageWaitStoppedError, stopImageGenerationWaits } = waitExports;
const deferred = () => { let resolve, reject; const promise = new Promise((yes, no) => { resolve = yes; reject = no; }); return { promise, resolve, reject }; };
const wait = () => ({ submitted: false, stopRequested: false });

const pageText = readFileSync(new URL("./page.tsx", import.meta.url), "utf8");
const pageAst = ts.createSourceFile("page.tsx", pageText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
const pureNames = new Set(["uniqueStrings", "stringRecordValue", "imageTaskSourceId", "imageTaskIdentityKeys", "imageLogIdentityKeys", "imageResultIdentityKeys", "imageResultMatchesLog", "generationResultRank", "dedupeGenerationResults", "createResultFromImageLog", "mergePendingLogResults", "generationLogRank", "preferGenerationLog", "mergeLogIdentityData", "dedupeGenerationLogs", "isCompletedImageTask", "isFailedImageTask", "parseImageTaskTime", "normalizeLog", "normalizeLogConfig", "imageTaskChannelId", "serializeLog", "persistableImageUrl", "imageLogFromTask", "startImageLogAttempt"]);
const pageFunctions = pageAst.statements.filter((node) => ts.isFunctionDeclaration(node) && pureNames.has(node.name?.text)).map((node) => node.getText(pageAst)).join("\n");
const component = pageAst.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === "ImagePage");
function loadPage(names = [], dependencies = {}) {
    const declarations = names.map((name) => {
        const node = component.body.statements.find((statement) => ts.isVariableStatement(statement) && statement.declarationList.declarations.some((declaration) => declaration.name.getText(pageAst) === name));
        assert.ok(node, `missing page behavior ${name}`);
        return node.getText(pageAst);
    });
    const deps = { nanoid: () => "fixture-id", resolveImageSource: async (_key, url) => url || "", ...dependencies };
    return new Function("deps", `const {${Object.keys(deps).join(",")}}=deps;${compile(pageFunctions + "\n" + declarations.join("\n"))};return {${[...pureNames, ...names].join(",")}};`)(deps);
}

// Browser route fixtures: echo saves, then expose the same task's real terminal state.
export const imageStopFixture = {
    id: "image-stop-old", createdAt: 1804200000000, title: "停止等待回归", prompt: "停止等待回归", time: "2026-11-03 00:00:00", model: "fixture-image",
    config: { channelMode: "remote", model: "fixture-image", imageModel: "fixture-image", count: "1", apiMode: "images", quality: "auto", size: "auto" },
    references: [], durationMs: 0, successCount: 0, failCount: 0, imageCount: 0, size: "auto", quality: "auto", status: "生成中", images: [], thumbnails: [], errors: [], categoryIds: [],
    task: { id: "client_image_task_image-stop-old", sourceId: "image-stop-old", status: "queued", progress: 0 },
};
const fixture = (extra = {}) => structuredClone({ ...imageStopFixture, ...extra });

 test("stop before POST waits for history acknowledgement and prevents submission", async () => {
    const item = wait();
    const history = deferred();
    let posted = false;
    const stopping = stopImageGenerationWaits([item], () => history.promise, 123);
    const submitting = beginImageGenerationSubmission(item, () => {}).then(() => { posted = true; });
    const rejection = assert.rejects(submitting, ImageWaitStoppedError);
    assert.equal(item.stoppedAt, undefined);
    assert.equal(item.submitted, false);
    history.resolve();
    await stopping;
    await rejection;
    assert.equal(posted, false);
    assert.equal(item.stoppedAt, 123);
});

test("failed stop persistence keeps wait active and allows prepared request to submit", async () => {
    const item = wait();
    const history = deferred();
    const stopping = stopImageGenerationWaits([item], () => history.promise);
    const rejection = assert.rejects(stopping, /history unavailable/);
    const submitting = beginImageGenerationSubmission(item, () => {});
    history.reject(new Error("history unavailable"));
    await rejection;
    await submitting;
    assert.equal(item.stoppedAt, undefined);
    assert.equal(item.stopRequested, false);
    assert.equal(item.submitted, true);
});

test("already submitted request finishes independently after stopping and restarting", async () => {
    const old = wait(), next = wait();
    const response = deferred();
    await beginImageGenerationSubmission(old, () => {});
    let completed = false;
    const background = response.promise.then(() => { completed = true; });
    await stopImageGenerationWaits([old], async () => {}, 123);
    await beginImageGenerationSubmission(next, () => {});
    assert.equal(old.submitted, true);
    assert.equal(next.stoppedAt, undefined);
    assert.equal(completed, false);
    response.resolve();
    await background;
    assert.equal(completed, true);
    assert.equal(next.submitted, true);
});

test("parallel batch and individual waits remain independent", async () => {
    const first = [wait(), wait()], second = [wait(), wait()];
    await stopImageGenerationWaits(first, async () => {}, 123);
    await stopImageGenerationWaits([second[0]], async () => {}, 456);
    await beginImageGenerationSubmission(second[1], () => {});
    assert.deepEqual(first.map((item) => item.stoppedAt), [123, 123]);
    assert.equal(second[0].stoppedAt, 456);
    assert.equal(second[1].stoppedAt, undefined);
    assert.equal(second[1].submitted, true);
});

test("account switching during stop persistence cannot submit under the replacement account", async () => {
    const item = wait(), history = deferred();
    let currentSession = true;
    const stopping = stopImageGenerationWaits([item], () => history.promise, 123);
    const submitting = beginImageGenerationSubmission(item, () => { if (!currentSession) throw new Error("stale session"); });
    const rejection = assert.rejects(submitting, /stale session/);
    currentSession = false;
    history.resolve();
    await stopping;
    await rejection;
    assert.equal(item.submitted, false);
});

test("stopped history survives normalization, serialization and identity merges", async () => {
    const page = loadPage();
    const stopped = fixture({ stoppedAt: 123, stoppedBeforeSubmit: true });
    const normalized = await page.normalizeLog(page.serializeLog(stopped));
    assert.equal(normalized.stoppedAt, 123);
    assert.equal(normalized.stoppedBeforeSubmit, true);
    const merged = page.dedupeGenerationLogs([fixture(), stopped]);
    assert.equal(merged.length, 1);
    assert.equal(merged[0].stoppedAt, 123);
    assert.equal(merged[0].stoppedBeforeSubmit, true);
});

test("refresh and late old success or failure never restore stopped foreground results", () => {
    const page = loadPage();
    const stopped = fixture({ stoppedAt: 123 });
    const newer = fixture({ id: "image-stop-new", task: { id: "client_image_task_image-stop-new", sourceId: "image-stop-new", status: "queued" } });
    const active = page.createResultFromImageLog(newer, "pending");
    for (const terminal of [{ status: "completed", image_url: "https://fixture.invalid/old.png" }, { status: "failed", error_detail: "old failure" }]) {
        const finished = page.imageLogFromTask(stopped, { ...stopped.task, ...terminal });
        assert.equal(finished.stoppedAt, 123);
        assert.notEqual(finished.status, "生成中");
        const results = page.mergePendingLogResults([active, page.createResultFromImageLog(stopped, "pending")], [finished, newer]);
        assert.deepEqual(results.map((item) => item.id), ["image-stop-new"]);
    }
});

test("late task persistence merges latest stop marker rather than stale pending snapshot", async () => {
    let saved;
    const stopped = fixture({ stoppedAt: 123, stoppedBeforeSubmit: false });
    const page = loadPage(["saveLog"], {
        logsRef: { current: [stopped] }, serializeHistoryMutation: (operation) => operation(), persistImageLogs: async (logs) => { saved = logs; },
    });
    const finished = page.imageLogFromTask(fixture(), { ...imageStopFixture.task, status: "completed", image_url: "https://fixture.invalid/old.png" });
    await page.saveLog(finished);
    assert.equal(saved[0].stoppedAt, 123);
    assert.equal(saved[0].stoppedBeforeSubmit, false);
    assert.equal(saved[0].status, "成功");
    assert.equal(saved[0].task.status, "completed");
});

test("history failure or stripped stop acknowledgement does not commit local business state", async () => {
    for (const save of [async () => { throw new Error("write failed"); }, async (_token, logs) => ({ data: logs.map(({ stoppedAt, ...log }) => log) })]) {
        let committed = false;
        const page = loadPage(["persistImageLogs"], {
            token: "fixture-token", saveImageGenerationLogs: save, assertHistorySession() {},
            logsRef: { current: [fixture()] }, categoriesRef: { current: [] }, generationWaitsRef: { current: new Map() }, setGenerationWaits() {},
            commitImageHistory: async () => { committed = true; },
        });
        await assert.rejects(page.persistImageLogs([fixture({ stoppedAt: 123 })]));
        assert.equal(committed, false);
    }
});

test("an old batch finally never clears a newer batch draft", async () => {
    const first = deferred(), second = deferred();
    const drafts = new Set();
    let id = 0, run = 0;
    const page = loadPage(["submitGenerationBatch"], {
        nanoid: () => String(++id), assertHistorySession() {}, token: "fixture-token", userId: "fixture-user",
        onHistoryDraftChange: (draft, active) => active ? drafts.add(draft) : drafts.delete(draft),
        runGenerationBatch: () => (++run === 1 ? first.promise : second.promise),
        isCurrentUserSession: () => true, generationWaitsRef: { current: new Map() }, setGenerationWaits() {},
        message: { error() { assert.fail("unexpected generation error"); } },
    });
    const oldRun = page.submitGenerationBatch({});
    const newRun = page.submitGenerationBatch({});
    assert.equal(drafts.size, 2);
    first.resolve();
    await oldRun;
    assert.deepEqual([...drafts], ["generation:2"]);
    second.resolve();
    await newRun;
    assert.equal(drafts.size, 0);
});

test("image retry keeps history identity, creates a distinct task identity and snapshots the previous attempt", () => {
    const page = loadPage();
    const original = fixture({ status: "失败", errors: ["provider failed"], task: { id: "old-task", status: "failed" } });
    const retried = page.startImageLogAttempt(original, { id: "new-task", status: "queued" });
    assert.equal(retried.id, original.id);
    assert.equal(retried.task.id, "new-task");
    assert.notEqual(retried.task.id, original.task.id);
    assert.equal(retried.attempts.length, 1);
    assert.equal(retried.attempts[0].task.id, "old-task");
    assert.equal(retried.attempts[0].errors[0], "provider failed");
});

test("image retry only reopens a stopped placeholder that was never submitted", () => {
    const page = loadPage();
    const placeholder = fixture({ stoppedAt: 123, stoppedBeforeSubmit: true });
    const retried = page.startImageLogAttempt(placeholder, { id: "retry-task", status: "queued" });
    assert.equal(retried.id, placeholder.id);
    assert.equal(retried.task.id, "retry-task");
    assert.equal(retried.attempts.length, 1);
    assert.equal(retried.attempts[0].stoppedBeforeSubmit, true);

    const submitted = fixture({ stoppedAt: 123, stoppedBeforeSubmit: false });
    assert.equal(page.startImageLogAttempt(submitted, { id: "blocked-task", status: "queued" }), submitted);
});

test("image stop confirmation warns that submitted generation continues and can incur charges", () => {
    assert.match(pageText, /停止后，已提交的任务仍会继续生成且可能继续计费/);
    assert.match(pageText, /title: "停止等待？"/);
});

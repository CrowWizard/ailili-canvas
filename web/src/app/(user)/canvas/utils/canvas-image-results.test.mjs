import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";
import { getErrorMessage } from "../../../../lib/error-message.ts";

const exports = {};
const code = ts.transpileModule(readFileSync(new URL("./canvas-image-results.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
new Function("exports", code)(exports);
const { groupCanvasImageResults } = exports;
const image = (id, metadata = {}) => ({ id, type: "image", title: "图", position: { x: 0, y: 0 }, width: 300, height: 200, metadata: { content: "/api/files/a/content", imageTaskResultId: "task", ...metadata } });
const urls = ["/api/files/a/content", "/api/files/b/content", "/api/files/c/content", "/api/files/d/content"];

test("all results become an image group and replay never duplicates or restores deleted children", () => {
    const result = groupCanvasImageResults([image("root")], "root", urls, "task");
    assert.equal(result.length, 5);
    const root = result.find((node) => node.id === "root");
    assert.equal(root.type, "group");
    assert.equal(root.metadata.imageGroup, true);
    assert.deepEqual(result.filter((node) => node.metadata.groupId === "root").map((node) => node.metadata.content), urls);
    assert.equal(groupCanvasImageResults(result, "root", urls, "task"), result);
    const deleted = result.filter((node) => node.metadata.content !== urls[2]);
    assert.equal(groupCanvasImageResults(deleted, "root", urls, "task"), deleted);
});

test("multi-result task inside an existing batch adds siblings without a nested group", () => {
    const root = image("batch", { isBatchRoot: true, batchChildIds: ["child"], primaryImageId: "child" });
    const result = groupCanvasImageResults([root, image("child", { batchRootId: "batch" })], "child", urls, "task");
    assert.equal(result.length, 5);
    assert.equal(result[0].metadata.batchChildIds.length, 4);
    assert.ok(result.slice(1).every((node) => node.metadata.batchRootId === "batch"));
    assert.equal(groupCanvasImageResults(result, "batch", urls, "task"), result);
});

test("failed image tasks retain raw comments and details through the canvas display boundary", () => {
    const pageSource = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const page = ts.createSourceFile("canvas-client-page.tsx", pageSource, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    const declaration = page.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === "applyCanvasImageTaskUpdate");
    assert.ok(declaration);
    const source = pageSource.slice(declaration.getFullStart(), declaration.end);
    const compiled = ts.transpileModule(`${source}\nexports.apply = applyCanvasImageTaskUpdate;`, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    const target = {};
    new Function("exports", "canvasImageTaskURLs", "matchesCanvasImageTask", "canvasTaskCompleted", "canvasTaskFailed", "parseCanvasTaskTime", "NODE_STATUS_ERROR", "NODE_STATUS_SUCCESS", "NODE_STATUS_LOADING", "groupCanvasImageResults", compiled)(
        target, () => [], () => true, () => false, () => true, () => 0, "error", "success", "loading", (nodes) => nodes,
    );
    const comment = "文本审核未通过(生成失败的任务不消耗任务额度)";
    const wrapped = `task failed with status: FAIL, message: midjourney task failed, comment:${comment}`;
    for (const task of [
        { id: "task", status: "failed", error: { message: wrapped } },
        { id: "task", status: "failed", error: { message: "midjourney task failed", comment }, error_detail: "original upstream diagnostics" },
        { id: "task", status: "failed", error: { message: "midjourney task failed" }, error_detail: wrapped },
    ]) {
        const original = structuredClone(task);
        const before = image("root", { imageTaskId: "task", status: "loading" });
        const result = target.apply([before], "root", task, 1000, { width: 300, height: 200 })[0];
        assert.equal(getErrorMessage(result.metadata.errorDetails, "生成失败"), comment);
        assert.equal(result.metadata.status, "error");
        assert.equal(result.metadata.imageTaskId, "task");
        if (task.error_detail) assert.equal(JSON.parse(result.metadata.errorDetails).error_detail, task.error_detail);
        assert.deepEqual(task, original);
        assert.equal(before.metadata.status, "loading");
    }
});

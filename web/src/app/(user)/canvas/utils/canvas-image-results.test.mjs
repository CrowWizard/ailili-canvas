import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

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

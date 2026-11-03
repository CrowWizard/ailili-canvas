
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const source = readFileSync(new URL("./video.ts", import.meta.url), "utf8");
const start = source.indexOf("export function formatVideoTaskError(task: VideoResponse) {");
const end = source.indexOf("\nfunction videoTaskErrorHint", start);
const formatVideoTaskError = new Function(`${source.slice(start, end).replace("export function", "function").replace(/task: VideoResponse/g, "task").replace(/\(task as Record<string, unknown>\)/g, "task")}; return formatVideoTaskError;`)();

test("FaceDetectionSuspect maps to the Chinese moderation message", () => {
    assert.equal(formatVideoTaskError({ error: { code: "FaceDetectionSuspect", message: "The input content is suspected to include real human faces." } }), "疑似包含真人面部，模型分控生成失败");
});

test("FaceDetectionSuspect in error details maps to the same message", () => {
    assert.equal(formatVideoTaskError({ error: { message: "failed" }, error_detail: '{"error":{"code":"FaceDetectionSuspect"}}' }), "疑似包含真人面部，模型分控生成失败");
});

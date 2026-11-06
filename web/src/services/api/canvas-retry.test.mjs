import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

test("canvas image retry distinguishes preparation, submission, acceptance and bounded recovery", () => {
    const source = readFileSync(new URL("../../app/(user)/canvas/[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const retry = source.slice(source.indexOf("const handleRetryNode ="), source.indexOf("const insertAssistantImage ="));
    assert.match(retry, /retryAttemptsRef\.current\.has\(node\.id\)/);
    assert.ok(retry.indexOf("await prepare(savedImageMetadata.imagePromptKind") < retry.indexOf("createCanvasImageTask(") || retry.indexOf("await prepare(setNodes(") < retry.indexOf("createCanvasImageTask("));
    assert.match(retry, /尚未提交生成任务/);
    assert.match(retry, /onSubmitting:/);
    assert.match(retry, /正在确认任务是否已受理/);
    assert.match(retry, /matchesCanvasImageTask/);
    const state = readFileSync(new URL("../../app/(user)/canvas/utils/canvas-image-task-state.ts", import.meta.url), "utf8");
    assert.match(state, /IMAGE_UNCONFIRMED_MESSAGE/);
    assert.match(state, /metadata\.imageTaskPhase === "accepted" \? missing/);
    assert.match(source, /canvasImageTaskPollFailure\(previous, node\.id, taskId, error\)/);
});


test("video retries require confirmation and report task failures", () => {
    const source = readFileSync(new URL("../../app/(user)/video/page.tsx", import.meta.url), "utf8");
    assert.match(source, /重新生成这个视频/);
    assert.match(source, /新任务可能再次计费。请选择替换原记录、新建记录，或取消。/);
    assert.match(source, /已提交的原任务仍在运行，请等待结束后再试/);
    assert.match(source, /视频任务创建失败，请查看对应记录的错误详情/);
});

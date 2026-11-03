import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

test("canvas retry separates task lookup from a confirmed new generation", () => {
    const source = readFileSync(new URL("../../app/(user)/canvas/[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const retry = source.slice(source.indexOf("const handleRetryNode ="), source.indexOf("const insertAssistantImage ="));
    assert.match(retry, /正在查询原任务，不会重新提交生成/);
    assert.match(retry, /查询原任务状态失败，未重新提交生成/);
    assert.match(retry, /client_image_task_\$\{node.id\}_\$\{nanoid\(\)\}/);
    assert.match(retry, /client_audio_task_\$\{node.id\}_\$\{nanoid\(\)\}/);
});

test("video retries require confirmation and report task failures", () => {
    const source = readFileSync(new URL("../../app/(user)/video/page.tsx", import.meta.url), "utf8");
    assert.match(source, /重新生成这个视频/);
    assert.match(source, /可能再次计费；不会返回原任务的旧结果/);
    assert.match(source, /视频任务创建失败，请查看对应记录的错误详情/);
});

import assert from "node:assert/strict";
import test from "node:test";
import { appendRequestError, projectRunSnapshot, upsertRunBlock } from "./canvas-agent-progress";
import type { CanvasAgentBlock, CanvasAssistantMessage } from "../types";
import type { AgentRunSnapshot } from "@/services/api/canvas-agent";

const first: CanvasAgentBlock = { id: "first", runId: "run", order: 0, kind: "commentary", status: "success", text: "先检查画布" };
const last: CanvasAgentBlock = { id: "last", runId: "run", order: 1, kind: "final", status: "success", text: "最终答复" };
const message: CanvasAssistantMessage = { id: "assistant", runId: "run", role: "assistant", text: "", blocks: [first], eventId: 5 };

test("full block updates do not duplicate text or retain stale chunk fragments", () => {
    const partial = { ...last, status: "running" as const, text: "最终" };
    const blocks = upsertRunBlock(upsertRunBlock([first], partial), last);
    assert.deepEqual(upsertRunBlock(blocks, last), [first, last]);
});

test("snapshots cannot overwrite a different run or a newer event", () => {
    const snapshot: AgentRunSnapshot = { id: "run", sessionId: "session", status: "success", text: "最终答复", blocks: [first, last], plan: [], eventId: 6 };
    assert.equal(projectRunSnapshot(message, { ...snapshot, id: "other" }), message);
    assert.equal(projectRunSnapshot(message, { ...snapshot, eventId: 4 }), message);
    assert.deepEqual(projectRunSnapshot(message, snapshot).blocks, [first, last]);
});

test("partial snapshots preserve blocks and text already received from the live stream", () => {
    const received: CanvasAgentBlock = { id: "received", runId: "run", order: 1, kind: "commentary", status: "success", text: "已收到的完整段落" };
    const projected = projectRunSnapshot({ ...message, text: "已收到的完整文本", blocks: [first, received] }, { id: "run", sessionId: "session", status: "running", text: "", blocks: [first], plan: [], eventId: 6 });
    assert.equal(projected.text, "已收到的完整文本");
    assert.deepEqual(projected.blocks, [first, received]);
});

test("request errors append after public text and repeated errors remain a single notice", () => {
    const failed = appendRequestError(message, "连接失败");
    assert.deepEqual(failed.blocks?.[0], first);
    assert.equal(failed.blocks?.[1].kind, "error");
    assert.equal(appendRequestError(failed, "仍未连接").blocks?.length, 2);
    assert.equal(appendRequestError(failed, "仍未连接").blocks?.[1].text, "仍未连接");
});

test("snapshot-only errors remain visible without replacing model output or duplicating error blocks", () => {
    const snapshot: AgentRunSnapshot = { id: "run", sessionId: "session", status: "error", text: "Original model output", error: "assemble context failed", blocks: [first, last], plan: [], eventId: 6 };
    const projected = projectRunSnapshot(message, snapshot);
    assert.equal(projected.text, "Original model output");
    assert.equal(projected.blocks?.at(-1)?.kind, "error");
    assert.equal(projected.blocks?.at(-1)?.text, "assemble context failed");
    const existingError: CanvasAgentBlock = { id: "upstream-error", runId: "run", order: 2, kind: "error", status: "error", text: "original upstream failure" };
    assert.deepEqual(projectRunSnapshot(message, { ...snapshot, blocks: [first, last, existingError] }).blocks, [first, last, existingError]);
});

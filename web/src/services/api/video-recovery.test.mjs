import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

test("legacy canvas recovery is explicit, owner-scoped and never generation", () => {
    const api = readFileSync(new URL("./video.ts", import.meta.url), "utf8");
    const recover = api.slice(api.indexOf("export async function recoverCanvasVideoTask"), api.indexOf("export async function pollVideoGenerationTaskStatus"));
    assert.match(recover, /axios.post.*recover-canvas-task/);
    assert.match(recover, /\{ projectId, nodeId \}/);
    assert.doesNotMatch(recover, /model:|channelId:|taskId:|createVideoGenerationTask/);
    const page = readFileSync(new URL("../../app/(user)/canvas/[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const retry = page.slice(page.indexOf("const handleRetryNode ="), page.indexOf("const insertAssistantImage ="));
    assert.match(retry, /graphVersion !== 0.*status !== 404/);
    assert.match(retry, /task = await recoverCanvasVideoTask\(projectId, node.id\)/);
    const autoPoll = page.slice(page.indexOf("pollingVideoNodeIdsRef.current.add"), page.indexOf("pollingVideoNodeIdsRef.current.add") + 3000);
    assert.doesNotMatch(autoPoll, /recoverCanvasVideoTask/);
});


test("opening canvas never recovers videos and polling requires a started task", () => {
    const page = readFileSync(new URL("../../app/(user)/canvas/[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const hydrate = page.slice(page.indexOf("async function hydrateCanvasImages"), page.indexOf("function syncAssistantReferences"));
    assert.doesNotMatch(hydrate, /recoverVideoMedia\(|recoverCanvasVideoTask\(|pollVideoGenerationTaskStatus\(/);
    const targetLine = page.split("\n").find((line) => line.includes("const videoTargets ="));
    assert.match(targetLine, /NODE_STATUS_LOADING/);
    assert.match(targetLine, /Boolean\(node.metadata.startedAt\)/);
    assert.match(targetLine, /canvasVideoTaskId\(node.metadata\)/);
});

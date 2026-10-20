import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function load(path) {
    const exports = {};
    const code = ts.transpileModule(readFileSync(new URL(path, import.meta.url), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    new Function("exports", code)(exports);
    return exports;
}
const { getImageSplitBounds, buildSplitCuts, remapSplitSelection } = load("./canvas-image-split.ts");
const { detachImageOperation, projectImageOperations } = load("../image-operation.ts");

test("odd non-square split covers every source pixel once and exports selected indices only", () => {
    const params = { horizontalLines: [1 / 3, 2 / 3], verticalLines: [0.5], selectedCells: [0, 1, 2, 3, 4, 5] };
    const bounds = getImageSplitBounds(7, 5, params), coverage = new Uint8Array(35);
    for (const cell of bounds) for (let y = cell.y; y < cell.y + cell.height; y++) for (let x = cell.x; x < cell.x + cell.width; x++) coverage[y * 7 + x]++;
    assert.deepEqual([...coverage], Array(35).fill(1));
    assert.deepEqual(getImageSplitBounds(7, 5, { ...params, selectedCells: [5, 0] }), [bounds[0], bounds[5]]);
});

test("invalid boundaries and selected indices fail instead of duplicating pixels", () => {
    for (const lines of [[0.5, 0.5], [NaN], [Infinity], [0.01], [0.34, 0.4]]) assert.throws(() => buildSplitCuts(lines, 3));
    for (const selectedCells of [[1, 1], [-1], [4], [0.5]]) assert.throws(() => getImageSplitBounds(7, 5, { horizontalLines: [0.5], verticalLines: [0.5], selectedCells }));
    assert.deepEqual(remapSplitSelection([0, 4, 8], 3, 3, 2, 2), [0, 3]);
    assert.deepEqual(remapSplitSelection([0, 1, 2, 3], 2, 2, 1, 3), [0, 1, 2]);
});

const snapshot = { id: "operation", kind: "enhance", execution: "image-edit", sourceNodeId: "source", sourceStorageKey: "server:source", parameters: {} };
function node(id, status = "loading") {
    return { id, type: "image", position: { x: 0, y: 0 }, width: 300, height: 200, metadata: { status, imageOperation: snapshot, imageTaskId: "task" } };
}
const finished = { id: "operation", status: "completed", resultNodeIds: ["result", "deleted"], taskId: "task", results: [{ nodeId: "result", storageKey: "server:output", url: "/api/files/output/content", mimeType: "image/png", width: 14, height: 10 }], errorMessage: "" };

test("completion preserves source, updates owned existing node and never resurrects deleted results", () => {
    const source = { ...node("source", "success"), metadata: { content: "original", storageKey: "server:source" } };
    const input = [source, node("result"), node("unrelated")], output = projectImageOperations(input, [finished]);
    assert.equal(output[0], source);
    assert.equal(output[1].metadata.content, "/api/files/output/content");
    assert.equal(output[1].metadata.naturalWidth, 14);
    assert.equal(output[1].height / output[1].width, 10 / 14);
    assert.equal(output[2], input[2]);
    assert.equal(projectImageOperations(output, [finished]), output);
    assert.equal(output.some((entry) => entry.id === "deleted"), false);
});

test("late queued response cannot regress terminal state; failed projection carries error", () => {
    const output = projectImageOperations([node("result")], [finished]);
    assert.equal(projectImageOperations(output, [{ ...finished, status: "processing", results: [] }]), output);
    const failed = projectImageOperations([node("result")], [{ ...finished, status: "failed", results: [], errorMessage: "invalid dimensions" }]);
    assert.equal(failed[0].metadata.status, "error");
    assert.equal(failed[0].metadata.errorDetails, "invalid dimensions");
});

test("copy detaches task control but retains frozen provenance and completed pixels", () => {
    const copy = detachImageOperation(node("copy"), new Map([["source", "copied-source"]]));
    assert.equal(copy.metadata.imageTaskId, undefined);
    assert.equal(copy.metadata.imageOperation.id, undefined);
    assert.equal(copy.metadata.status, "error");
    assert.equal(copy.metadata.imageOperation.sourceNodeId, "copied-source");
    assert.equal(copy.metadata.imageOperation.sourceStorageKey, "server:source");
    const completed = projectImageOperations([node("result")], [finished])[0];
    assert.equal(detachImageOperation(completed).metadata.storageKey, "server:output");
});

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("./video.ts", import.meta.url), "utf8");
const ast = ts.createSourceFile("video.ts", source, ts.ScriptTarget.Latest, true);
function load(name, deps) {
    const fn = ast.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === name);
    assert.ok(fn, `${name} missing`);
    const code = ts.transpileModule(fn.getText(ast), { compilerOptions: { module: ts.ModuleKind.CommonJS,
        target: ts.ScriptTarget.ES2022 } }).outputText;
    const exports = {};
    new Function("exports", ...Object.keys(deps), code)(exports, ...Object.values(deps));
    return exports[name];
}

test("graph video uses existing parameter builder and sends only JSON through graph endpoint", async () => {
    const calls = [];
    const form = new FormData();
    form.append("model", "video"); form.append("input_reference[]", "server:first");
    form.append("input_reference[]", "server:second"); form.append("seconds", "5");
    const create = load("createCanvasGraphVideoTask", {
        useUserStore: { getState: () => ({ sessionVersion: 1 }) }, assertGenerationSession() {},
        createVideoRequestBody: async () => form, normalizeVideoReferenceInput: (input) => input,
        startCanvasGraphVideo: async (...args) => { calls.push(args); return { id: "request" }; },
        VideoRequestError: Error, readFileAsDataUrl: async () => "data:image/png;base64,cHJpdmF0ZQ==",
    });
    const result = await create({ model: "video", systemPrompts: {}, systemPrompt: "" }, "hello", {},
        { projectId: "p", nodeId: "n", requestId: "request", isCurrent: () => true });
    assert.equal(result.id, "request");
    assert.deepEqual(calls, [["p", "n", "request", { model: "video", input_reference: ["server:first", "server:second"], seconds: "5" }]]);
    form.append("input_reference[]", new Blob(["private"], { type: "image/png" }), "image.png");
    await create({ model: "video", systemPrompts: {}, systemPrompt: "" }, "hello", {},
        { projectId: "p", nodeId: "n", requestId: "other", isCurrent: () => true });
    assert.equal(calls[1][3].input_reference[2], "data:image/png;base64,cHJpdmF0ZQ==");
    assert.equal(calls.length, 2);
});

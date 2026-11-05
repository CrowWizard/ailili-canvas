import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function loadImageApi({ imageToDataUrl = async () => "data:image/png;base64,AA==", fetch, timers = globalThis } = {}) {
    const session = { token: "token", sessionId: "session", sessionVersion: 1, requireLogin() { return this.token; }, hydrateUser() {} };
    const requestCalls = [];
    const creditRefreshes = [];
    const graphCalls = [];
    const dependencies = {
        "@/services/api/canvas-graph-audio": { async startCanvasGraphImage(...args) {
            graphCalls.push(args);
            return { id: args[2], nodeId: args[1], kind: "image", status: "queued" };
        } },
        "@/services/refresh-user-credits": { refreshUserCredits(task) { creditRefreshes.push(task); } },
        axios: { isAxiosError: () => false },
        "@/lib/auth-required": { LoginRequiredError: class LoginRequiredError extends Error {}, StaleSessionError: class StaleSessionError extends Error {} },
        "@/services/api/request": { ApiRequestError: class ApiRequestError extends Error { constructor(message, status, code, data) { super(message); this.status = status; this.code = code; this.data = data; } }, authenticatedFetch: async (...args) => { requestCalls.push(args); return fetch(...args); } },
        "@/lib/request-timeout": { REQUEST_TIMEOUT_MS: { read: 15_000, submit: 60_000, image: 600_000 }, isRequestTimeout: () => false },
        "@/services/api/generation-task": { PendingGenerationTaskError: class PendingGenerationTaskError extends Error { constructor(taskId) { super("pending"); this.taskId = taskId; } }, assertGenerationSession(expected) { if (session.token !== expected.token || session.sessionId !== expected.sessionId || session.sessionVersion !== expected.sessionVersion) throw new Error("stale session"); }, isGenerationRequestInterrupted: (error) => error instanceof Error && error.message === "stale session" },
        "@/lib/minimax-video": { isMiniMaxChannel: () => false, miniMaxModels: [] },
        "@/lib/image-utils": { dataUrlToFile: () => new Blob(["image"], { type: "image/png" }) },
        "@/lib/mimo-tts": { isMimoChannel: () => false, mimoModels: [] },
        "@/lib/gemini": { dataUrlToGeminiInlineData: (data) => data, geminiActionUrl: () => "", geminiDirectHeaders: () => ({}), geminiErrorMessage: () => "", isGeminiConfig: () => false, normalizeGeminiBaseUrl: (value) => value },
        "@/services/image-storage": { imageToDataUrl, resolveImageReferenceInput: async () => "https://example.test/ref.png" },
        "@/lib/storage-media": { stableStorageMedia: (value) => value },
        "@/stores/use-config-store": { buildApiUrl: (value) => value, channelIdForActiveModel: () => "", channelProtocolForConfig: () => "", directAIProviderForConfig: () => "", publicChannelForActiveModel: () => null },
        "@/stores/use-user-store": { useUserStore: { getState: () => session } },
        "@/types/image": {},
        nanoid: { nanoid: () => "generated" },
    };
    const source = ts.transpileModule(readFileSync(new URL("./image.ts", import.meta.url), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    const api = {};
    new Function("require", "exports", "setTimeout", "clearTimeout", source)((id) => dependencies[id], api, timers.setTimeout.bind(timers), timers.clearTimeout.bind(timers));
    return { api, session, requestCalls, creditRefreshes, graphCalls };
}

const config = { model: "image-model", quality: "low", size: "auto", count: "1", apiMode: "chat", systemPrompt: "", systemPrompts: { image: "" }, channelMode: "local" };
const accepted = { code: 0, data: { id: "stable-id", status: "queued" }, msg: "ok" };
const jsonResponse = (payload, status = 200) => ({ status, ok: status >= 200 && status < 300, json: async () => payload, clone() { return this; }, text: async () => JSON.stringify(payload), statusText: "" });

test("graph image routes prepared JSON to the graph without legacy submission", async () => {
    const c = loadImageApi({ fetch: async () => { throw new Error("legacy submission forbidden"); } });
    const task = await c.api.createCanvasImageTask({ ...config, apiMode: "images" }, "prompt", [], {
        graphVersion: 1, sourceId: "project", nodeId: "node", clientTaskId: "stable-id", isCurrent: () => true,
    });
    assert.equal(task.kind, "image");
    assert.equal(c.requestCalls.length, 0);
    assert.equal(c.graphCalls.length, 1);
    assert.deepEqual(c.graphCalls[0].slice(0, 4), ["project", "node", "stable-id", "/images/generations"]);
    assert.equal(c.graphCalls[0][4].prompt, "prompt");
});

test("graph image preparation cannot submit after the editor changes", async () => {
    let release;
    const prepared = new Promise((resolve) => { release = resolve; });
    let current = true;
    const c = loadImageApi({ imageToDataUrl: () => prepared, fetch: async () => jsonResponse(accepted) });
    const pending = c.api.createCanvasImageTask(config, "prompt", [{ url: "https://example.test/ref.png" }], {
        graphVersion: 1, sourceId: "project", nodeId: "node", clientTaskId: "stable-id", isCurrent: () => current,
    });
    current = false;
    release("data:image/png;base64,AA==");
    await assert.rejects(pending);
    assert.equal(c.requestCalls.length + c.graphCalls.length, 0);
});

test("preparation timeout rejects and never submits after a late reference read", async () => {
    let release;
    const deferred = new Promise((resolve) => { release = resolve; });
    const scheduled = [];
    const timers = { setTimeout(callback, delay) { const timer = { callback, delay }; scheduled.push(timer); return timer; }, clearTimeout() {} };
    const { api, requestCalls } = loadImageApi({ imageToDataUrl: () => deferred, fetch: async () => jsonResponse(accepted), timers });
    const pending = api.createCanvasImageTask(config, "prompt", [{ url: "https://example.test/ref.png" }], { clientTaskId: "stable-id" });
    scheduled.find((timer) => timer.delay === 30_000).callback();
    await assert.rejects(pending, { name: "TimeoutError" });
    release("data:image/png;base64,AA==");
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(requestCalls.length, 0);
});

test("submission uncertainty performs one lookup for the same ID and never resubmits", async () => {
    const calls = [];
    const { api, requestCalls } = loadImageApi({ fetch: async (url) => { calls.push(url); if (calls.length === 1) throw new TypeError("network failure"); return jsonResponse(accepted); } });
    const task = await api.createCanvasImageTask(config, "prompt", [], { clientTaskId: "stable-id" });
    assert.equal(task.id, "stable-id");
    assert.equal(requestCalls.length, 2);
    assert.match(calls[0], /canvas\/image-tasks$/);
    assert.match(calls[1], /canvas\/image-tasks\/stable-id$/);
});

test("HTTP business rejection remains definite and does not query", async () => {
    const { api, requestCalls, creditRefreshes } = loadImageApi({ fetch: async () => jsonResponse({ code: 1, msg: "rejected" }, 422) });
    await assert.rejects(api.createCanvasImageTask(config, "prompt", [], { clientTaskId: "stable-id" }), /rejected/);
    assert.equal(requestCalls.length, 1);
    assert.equal(creditRefreshes.length, 0);
});

test("missing-task lookup exposes only its machine code", async () => {
    const { api } = loadImageApi({ fetch: async () => jsonResponse({ data: { code: "IMAGE_TASK_NOT_FOUND" }, msg: "图片任务不存在" }, 404) });
    await assert.rejects(api.pollCanvasImageTaskStatus("stable-id"), (error) => api.isImageTaskNotFound(error));
    assert.equal(api.isImageTaskNotFound(new Error("图片任务不存在")), false);
});

test("account switch during submission never looks up the task in the new session", async () => {
    const { api, session, requestCalls } = loadImageApi({ fetch: async () => { session.token = "new-token"; session.sessionId = "new-session"; session.sessionVersion += 1; throw new TypeError("network failure"); } });
    await assert.rejects(api.createCanvasImageTask(config, "prompt", [], { clientTaskId: "stable-id" }), /stale session/);
    assert.equal(requestCalls.length, 1);
});

test("response body corruption is uncertain and checks the same task ID", async () => {
    const calls = [];
    const { api, requestCalls } = loadImageApi({ fetch: async (url) => { calls.push(url); if (calls.length === 1) return { status: 200, ok: true, json: async () => { throw new SyntaxError("bad JSON"); } }; return jsonResponse(accepted); } });
    const task = await api.createCanvasImageTask(config, "prompt", [], { clientTaskId: "stable-id" });
    assert.equal(task.id, "stable-id");
    assert.equal(requestCalls.length, 2);
    assert.match(calls[1], /stable-id$/);
});

test("local image generation stop gate rejects after async reference preparation without provider POST", async () => {
    let release;
    const preparing = new Promise((resolve) => { release = resolve; });
    let stopped = false;
    const { api, requestCalls } = loadImageApi({ imageToDataUrl: () => preparing, fetch: async () => jsonResponse({ data: [{ url: "https://example.test/image.png" }] }) });
    const pending = api.requestEdit(config, "prompt", [{ url: "https://example.test/ref.png" }], { onSubmitting() { if (stopped) throw new Error("stopped"); } });
    await new Promise((resolve) => setImmediate(resolve));
    stopped = true;
    release("data:image/png;base64,AA==");
    await assert.rejects(pending, /stopped/);
    assert.equal(requestCalls.length, 0);
});

test("submitted direct image requests pass one stop gate and are never aborted by it", async () => {
    let gates = 0;
    const { api, requestCalls } = loadImageApi({ fetch: async () => jsonResponse({ data: [{ url: "https://example.test/image.png" }] }) });
    const result = await api.requestGeneration({ ...config, apiMode: "images" }, "prompt", { onSubmitting() { gates += 1; } });
    assert.equal(gates, 1);
    assert.equal(requestCalls.length, 1);
    assert.equal(result.length, 1);
});


test("successful persistent image submission returns its accepted task without redundant lookup", async () => {
    const { api, requestCalls, creditRefreshes } = loadImageApi({ fetch: async () => jsonResponse(accepted) });
    const task = await api.createCanvasImageTask(config, "prompt", [], { clientTaskId: "stable-id" });
    assert.equal(task.id, "stable-id");
    assert.equal(task.status, "queued");
    assert.equal(requestCalls.length, 1);
    assert.deepEqual(creditRefreshes, [undefined]);
});

test("batch and single polls report the same namespaced terminal task", async () => {
    const task = { id: "stable-id", status: "failed" };
    const { api, creditRefreshes } = loadImageApi({ fetch: async (url) =>
        jsonResponse({ code: 0, data: url.endsWith("/status") ? [task] : task }) });
    await api.batchCanvasImageTaskStatus(config, ["stable-id"]);
    await api.pollCanvasImageTaskStatus("stable-id");
    assert.deepEqual(creditRefreshes, [
        { id: "image:stable-id", status: "failed" }, { id: "image:stable-id", status: "failed" },
    ]);
});

test("synchronous business rejection does not refresh credits", async () => {
    const { api, creditRefreshes } = loadImageApi({ fetch: async () => jsonResponse({ code: 1, msg: "rejected" }, 422) });
    await assert.rejects(api.requestGeneration({ ...config, apiMode: "images" }, "prompt"), /rejected/);
    assert.equal(creditRefreshes.length, 0);
});

test("a submitted image request with an uncertain result refreshes credits", async () => {
    const { api, creditRefreshes } = loadImageApi({ fetch: async () => { throw new TypeError("network failure"); } });
    await assert.rejects(api.createCanvasImageTask(config, "prompt", [], { clientTaskId: "stable-id" }));
    assert.deepEqual(creditRefreshes, [undefined]);
});

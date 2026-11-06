import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function setup({ grok = false, gemini = false } = {}) {
    const calls = [];
    const delays = [];
    const cache = new Map();
    let now = 1_000;
    let respond = async () => ({ code: 0, data: { id: "client_video_task_one", status: "processing" } });
    const state = { token: "token", sessionId: "session", sessionVersion: 1, requireLogin: () => "token" };
    const no = () => false;
    const deps = {
        axios: { isAxiosError: (error) => Boolean(error?.isAxiosError), async get(url, options) {
            calls.push({ url, options });
            return { data: await respond(url, options) };
        } },
        "@/stores/use-user-store": { useUserStore: { getState: () => state } },
        "@/lib/auth-required": { StaleSessionError: class extends Error {}, LoginRequiredError: class extends Error {} },
        "@/services/refresh-user-credits": { refreshUserCredits: async () => {} },
        "@/lib/storage-media": { stableStorageMedia: (value) => value },
        "@/services/api/request": { async authenticatedFetch(url, options) {
            calls.push({ url, options });
            return new Response(new Blob(["video"], { type: "video/mp4" }));
        } },
        "@/services/file-storage": { async uploadMediaFile() {
            return { url: "/api/files/result/content", storageKey: "server:result" };
        } },
        "@/lib/grok-video": { isGrokVideoModel: () => grok },
        "@/lib/wan3-video": { isWan3VideoModel: no },
        "@/lib/seedance-video": { isSeedanceVideoModel: no },
        "@/lib/minimax-video": { isMiniMaxH3Model: no },
        "@/lib/video-model-capabilities": { isCogVideoX3Model: no, isAgnesVideoV25Model: (model) => model === "agnes-video" },
        "@/lib/gemini": { isGeminiVideoModel: () => gemini, isGeminiConfig: () => gemini },
    };
    class Clock extends Date { static now() { return now; } }
    function load(path) {
        if (cache.has(path)) return cache.get(path);
        const source = ts.transpileModule(readFileSync(new URL(path, import.meta.url), "utf8"), {
            compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true },
        }).outputText;
        const exports = {};
        cache.set(path, exports);
        new Function("require", "exports", "setTimeout", "Date", source)((id) => {
            if (id === "./video-polling") return load("./video-polling.ts");
            if (id === "./video-status") return load("./video-status.ts");
            if (id === "@/services/api/generation-task") return load("./generation-task.ts");
            if (id === "@/lib/request-timeout") return load("../../lib/request-timeout.ts");
            return deps[id] || {};
        }, exports, (callback, delay) => { delays.push(delay); now += delay; queueMicrotask(callback); }, Clock);
        return exports;
    }
    return { load, calls, delays, respond(fn) { respond = fn; } };
}

test("local video ID wins over Agnes upstream video ID and query omits model", async () => {
    const ctx = setup();
    const api = ctx.load("./video.ts");
    await api.pollVideoGenerationTaskStatus({ model: "selected-other", videoModel: "selected-other" },
        { id: "client_video_task_one", video_id: "video_upstream", model: "agnes-video" });
    assert.equal(ctx.calls[0].url, "/api/v1/videos/client_video_task_one");
    assert.equal(ctx.calls[0].options.params, undefined);
});

test("upstream ID queries use the server without model even in local channel mode", async () => {
    const ctx = setup();
    await ctx.load("./video.ts").pollVideoGenerationTaskStatus({ channelMode: "local",
        baseUrl: "https://provider.invalid", model: "other" }, { id: "upstream", model: "saved" });
    assert.equal(ctx.calls[0].url, "/api/v1/videos/upstream");
    assert.equal(ctx.calls[0].options.params, undefined);
});

test("video queries work without a selected or saved model", async () => {
    const ctx = setup();
    await ctx.load("./video.ts").pollVideoGenerationTaskStatus({}, { id: "upstream" });
    assert.equal(ctx.calls[0].url, "/api/v1/videos/upstream");
    assert.equal(ctx.calls[0].options.params, undefined);
});

test("protected Grok and Gemini downloads use the server without model or provider credentials", async () => {
    for (const provider of [{ grok: true }, { gemini: true }]) {
        const ctx = setup(provider);
        ctx.respond(async () => ({ code: 0, data: { id: "task", status: "completed",
            url: provider.gemini ? "https://provider.invalid/video.mp4" : "" } }));
        const result = await ctx.load("./video.ts").pollVideoGenerationTaskStatus({ channelMode: "local",
            baseUrl: "https://provider.invalid", model: "saved" }, { id: "task" });
        assert.equal(result.storageKey, "server:result");
        assert.equal(ctx.calls[1].url, "/api/v1/videos/task/content");
        assert.deepEqual(ctx.calls[1].options.headers, { Authorization: "Bearer token" });
    }
});

test("404 stops automatic reads while preserving uncertain task", async () => {
    const ctx = setup();
    ctx.respond(async () => { throw { isAxiosError: true, response: { status: 404 } }; });
    const pending = ctx.load("./generation-task.ts").PendingGenerationTaskError;
    await assert.rejects(ctx.load("./video.ts").pollCreatedVideoGenerationTask({},
        { id: "client_video_task_one", status: "queued" }), (error) => error instanceof pending);
    assert.equal(ctx.calls.length, 1);
});

test("temporary read failures back off then pause without POST or false failure", async () => {
    const ctx = setup();
    ctx.respond(async () => { throw { isAxiosError: true, response: { status: 503 } }; });
    const pending = ctx.load("./generation-task.ts").PendingGenerationTaskError;
    await assert.rejects(ctx.load("./video.ts").pollCreatedVideoGenerationTask({},
        { id: "client_video_task_one", status: "processing" }), (error) => error instanceof pending);
    assert.equal(ctx.calls.length, 6);
    assert.ok(ctx.delays.includes(60_000));
});

test("submission unknown uses low frequency and pauses after bounded wait", async () => {
    const ctx = setup();
    ctx.respond(async () => ({ code: 0, data: { id: "client_video_task_one", status: "submission_unknown" } }));
    const pending = ctx.load("./generation-task.ts").PendingGenerationTaskError;
    await assert.rejects(ctx.load("./video.ts").pollCreatedVideoGenerationTask({},
        { id: "client_video_task_one", status: "submission_unknown" }), (error) => error instanceof pending);
    assert.equal(ctx.calls.length, 10);
    assert.ok(ctx.delays.every((delay) => delay === 30_000));
});

test("temporary failure can recover to a terminal result", async () => {
    const ctx = setup();
    ctx.respond(async () => {
        if (ctx.calls.length === 1) throw { isAxiosError: true, response: { status: 429 } };
        return { code: 0, data: { id: "client_video_task_one", status: "completed", url: "https://example.com/result.mp4" } };
    });
    const result = await ctx.load("./video.ts").pollCreatedVideoGenerationTask({},
        { id: "client_video_task_one", status: "queued" });
    assert.equal(result.url, "https://example.com/result.mp4");
    assert.equal(ctx.calls.length, 2);
});

test("shared page polling policy stops 401/403 and bounds unknown wait", () => {
    const api = setup().load("./video-polling.ts");
    for (const status of [401, 403, 404, 422]) {
        const state = api.createVideoPollState();
        api.videoPollFailed(state, { response: { status } });
        assert.equal(state.paused, true);
    }
    const state = api.createVideoPollState();
    api.videoPollSucceeded(state, "submission_unknown", 1000);
    assert.equal(state.nextAt, 31_000);
    api.videoPollSucceeded(state, "submission_unknown", 301_000);
    assert.equal(state.paused, true);
});

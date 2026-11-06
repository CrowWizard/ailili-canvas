import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function setup({ gemini = false } = {}) {
    let state = { token: "token", sessionId: "session", sessionVersion: 1,
        user: { id: "user", role: "user", credits: 100, frozenCredits: 0, availableCredits: 100 },
        requireLogin() { return this.token; } };
    let reads = 0;
    let respond = async () => Response.json({ code: 0, data: { id: "task", status: "queued" } });
    const graphCalls = [];
    const timers = [];
    const cache = new Map();
    const no = () => false;
    const deps = {
        "@/stores/use-user-store": { syncUserSession() {}, useUserStore: {
            getState: () => state, setState(value) { state = { ...state, ...value(state) }; },
        } },
        "@/services/api/billing": { async fetchUserCredits() {
            reads++;
            return { credits: 90, frozenCredits: 0, availableCredits: 90 };
        } },
        "@/lib/auth-required": { StaleSessionError: class extends Error {}, LoginRequiredError: class extends Error {} },
        "@/services/api/request": { authenticatedFetch: (...args) => respond(...args) },
        "@/services/api/canvas-graph-audio": { async startCanvasGraphAudio(...args) {
            graphCalls.push(args);
            return { id: args[2], nodeId: args[1], kind: "audio", status: "queued" };
        } },
        "@/lib/storage-media": { stableStorageMedia: (value) => value },
        "@/stores/use-config-store": { publicChannelForActiveModel: () => null },
        "@/lib/gemini": { isGeminiConfig: () => gemini, isGeminiVideoModel: no, isGeminiTtsModel: () => gemini },
        "@/lib/gemini-tts": { normalizeGeminiTtsVoice: () => "Kore" },
        "@/lib/seed-audio": { isSeedAudioModel: () => !gemini, buildSeedAudioNativeRequest: () => ({ model: "seed" }) },
        "@/lib/minimax-video": { isMiniMaxH3Model: no },
        "@/lib/grok-video": { isGrokVideoModel: no },
        "@/lib/seedance-video": { isSeedanceVideoModel: no, isSeedanceVideoConfig: no },
        "@/lib/wan3-video": { isWan3VideoModel: no },
        "@/lib/video-model-capabilities": { isCogVideoX3Model: no, isAgnesVideoV25Model: no },
        nanoid: { nanoid: () => "generated" },
        axios: { isAxiosError: (error) => Boolean(error?.isAxiosError), async get(...args) { return { data: await (await respond(...args)).json() }; },
            async post(...args) { return { data: await (await respond(...args)).json() }; } },
    };
    function load(path) {
        if (cache.has(path)) return cache.get(path);
        const source = ts.transpileModule(readFileSync(new URL(path, import.meta.url), "utf8"), {
            compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true },
        }).outputText;
        const exports = {};
        cache.set(path, exports);
        new Function("require", "exports", "setTimeout", source)((id) => {
            if (id === "@/services/refresh-user-credits") return load("../refresh-user-credits.ts");
            if (id === "@/services/api/generation-task") return load("./generation-task.ts");
            if (id === "./video-polling") return load("./video-polling.ts");
            if (id === "@/lib/request-timeout") return load("../../lib/request-timeout.ts");
            return deps[id] || {};
        }, exports, (callback) => timers.push(callback));
        return exports;
    }
    return { load, graphCalls, reads: () => reads, respond(fn) { respond = fn; },
        switchAccount() { state = { ...state, sessionVersion: state.sessionVersion + 1 }; },
        async flush() { for (const callback of timers.splice(0)) await callback(); },
    };
}

test("audio and video polling refresh only terminal states and deduplicate repeated reads", async () => {
    const context = setup();
    const audio = context.load("./audio.ts");
    const video = context.load("./video.ts");
    for (const status of ["queued", "processing", "completed", "completed"]) {
        context.respond(async () => Response.json({ code: 0, data: { id: "task", status } }));
        await audio.pollCanvasAudioTaskStatus("task");
        await video.pollVideoGenerationTask("task");
        await context.flush();
        assert.equal(context.reads(), ["queued", "processing"].includes(status) ? 0 : 1);
    }
});

test("graph audio routes before Gemini browser generation and never uploads locally", async () => {
    const context = setup({ gemini: true });
    const api = context.load("./audio.ts");
    context.respond(async () => { throw new Error("legacy request must not run"); });
    const task = await api.createCanvasAudioTask({ model: "gemini-tts", audioModel: "gemini-tts" }, "hello", {
        graphVersion: 1, nodeId: "node", sourceId: "project", clientTaskId: "unique",
    });
    assert.equal(task.status, "queued");
    assert.deepEqual(context.graphCalls, [["project", "node", "unique", { model: "gemini-tts",
        contents: [{ role: "user", parts: [{ text: "hello" }] }], generationConfig: {
            responseModalities: ["AUDIO"], speechConfig: { voiceConfig: { prebuiltVoiceConfig: { voiceName: "Kore" } } },
        },
    }]]);
});

test("graph audio rechecks the editor after asynchronous request preparation", async () => {
    const context = setup({ gemini: true });
    const api = context.load("./audio.ts");
    let current = true;
    const pending = api.createCanvasAudioTask({ model: "gemini-tts", audioModel: "gemini-tts" }, "hello", {
        graphVersion: 1, nodeId: "node", sourceId: "project", clientTaskId: "unique",
        isCurrent: () => current,
    });
    current = false;
    await assert.rejects(pending);
    assert.equal(context.graphCalls.length, 0);
});

test("video status aliases normalize to terminal refreshes", async () => {
    const context = setup();
    const video = context.load("./video.ts");
    for (const status of ["succeeded", "failure"]) {
        context.respond(async () => Response.json({ code: 0, data: { id: status, status } }));
        await video.pollVideoGenerationTaskStatus({ model: "video", videoModel: "video" }, { id: status });
    }
    await context.flush();
    assert.equal(context.reads(), 1);
});

test("Agent reconnect and running snapshots never refresh, terminal SSE and polling share dedup", async () => {
    const context = setup();
    const agent = context.load("./canvas-agent.ts");
    const subscribe = async (status) => {
        context.respond(async () => new Response(`data: ${JSON.stringify({ id: 1, kind: "snapshot", data: { status } })}\n\n`));
        await agent.subscribeCanvasAgentRunEvents("run", { onEvent() {} });
        await context.flush();
    };
    await subscribe("running");
    await subscribe("waiting");
    assert.equal(context.reads(), 0);
    await subscribe("error");
    assert.equal(context.reads(), 1);
    context.respond(async () => Response.json({ code: 0, data: { status: "error" } }));
    await agent.getCanvasAgentRun("run");
    await context.flush();
    assert.equal(context.reads(), 1);
});

test("Agent accepted creation refreshes but explicit rejection does not", async () => {
    const context = setup();
    const agent = context.load("./canvas-agent.ts");
    context.respond(async () => Response.json({ code: 1, msg: "rejected" }, { status: 422 }));
    await assert.rejects(agent.startCanvasAgentRun("session", {}), /rejected/);
    await context.flush();
    assert.equal(context.reads(), 0);
    context.respond(async () => Response.json({ code: 0, data: { id: "run", status: "running" } }));
    await agent.startCanvasAgentRun("session", {});
    await context.flush();
    assert.equal(context.reads(), 1);
});

test("account change during response parsing prevents Agent and audio refresh", async () => {
    for (const file of ["./canvas-agent.ts", "./audio.ts"]) {
        const context = setup();
        const api = context.load(file);
        context.respond(async () => ({ ok: true, status: 200, async json() {
            context.switchAccount();
            return { code: 0, data: { id: "task", status: "completed" } };
        } }));
        await assert.rejects(file.includes("agent") ? api.getCanvasAgentRun("run") : api.pollCanvasAudioTaskStatus("task"));
        await context.flush();
        assert.equal(context.reads(), 0);
    }
});

test("audio and video accepted creation refresh, explicit rejection does not", async () => {
    for (const file of ["./audio.ts", "./video.ts"]) {
        const context = setup();
        const api = context.load(file);
        const config = { model: "agnes-video", videoModel: "agnes-video", size: "auto", videoSeconds: "6",
            systemPrompt: "", systemPrompts: { video: "" } };
        const create = () => file.includes("audio") ? api.createCanvasAudioTask(config, "prompt")
            : api.createVideoGenerationTask(config, "prompt");
        context.respond(async () => Response.json({ code: 1, msg: "rejected" }, { status: 422 }));
        await assert.rejects(create(), /rejected/);
        await context.flush();
        assert.equal(context.reads(), 0);
        context.respond(async () => Response.json({ code: 0, data: { id: "task", status: "queued" } }));
        await create();
        await context.flush();
        assert.equal(context.reads(), 1);
    }
});

test("unknown audio and video submission outcomes refresh without automatic resubmission", async () => {
    for (const file of ["./audio.ts", "./video.ts"]) {
        const context = setup();
        const api = context.load(file);
        let requests = 0;
        context.respond(async () => { requests++; throw Object.assign(new TypeError("network failure"), { isAxiosError: true }); });
        const config = { model: "agnes-video", videoModel: "agnes-video", size: "auto", videoSeconds: "6",
            systemPrompt: "", systemPrompts: { video: "" } };
        await assert.rejects(file.includes("audio") ? api.createCanvasAudioTask(config, "prompt")
            : api.createVideoGenerationTask(config, "prompt"));
        await context.flush();
        assert.equal(context.reads(), 1);
        assert.equal(requests, file.includes("audio") ? 1 : 2);
    }
});

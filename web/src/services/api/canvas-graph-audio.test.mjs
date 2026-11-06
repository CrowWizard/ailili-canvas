import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function setup(kind = "audio") {
    let state = { token: "token", sessionId: "session", sessionVersion: 1, requireLogin() { return this.token; } };
    const calls = [], credits = [];
    let respond = async () => Response.json({ code: 0, data: { id: "request /1", nodeId: "node", kind, status: "queued" } });
    class ApiRequestError extends Error {
        constructor(message, status, code, data) { super(message); Object.assign(this, { status, code, data }); }
    }
    class StaleSessionError extends Error {}
    class PendingGenerationTaskError extends Error { constructor(taskId) { super("pending"); this.taskId = taskId; } }
    const deps = {
        "@/services/api/request": { ApiRequestError, authenticatedFetch: async (url, init, timeout) => {
            calls.push({ url, method: init?.method || "GET", body: init?.body && JSON.parse(init.body), timeout });
            return respond(url, init);
        } },
        "@/stores/use-user-store": { useUserStore: { getState: () => state } },
        "@/services/api/generation-task": { PendingGenerationTaskError,
            assertGenerationSession(session) { if (session.sessionVersion !== state.sessionVersion) throw new StaleSessionError(); },
            isGenerationRequestInterrupted: (error) => error instanceof StaleSessionError || [401, 403].includes(error?.status),
        },
        "@/lib/request-timeout": { REQUEST_TIMEOUT_MS: { read: 15000, write: 30000, submit: 60000 } },
        "@/services/refresh-user-credits": { refreshUserCredits: async (event) => credits.push(event) },
    };
    const source = ts.transpileModule(readFileSync(new URL("./canvas-graph-audio.ts", import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    const api = {};
    new Function("require", "exports", source)((id) => deps[id] || {}, api);
    return { api, calls, credits, PendingGenerationTaskError,
        respond(fn) { respond = fn; }, switchAccount() { state = { ...state, sessionVersion: 2 }; } };
}

const start = (c) => c.api.startCanvasGraphAudio("project /1", "node", "request /1", {
    model: "gemini-tts", contents: [{ parts: [{ text: "hello" }] }],
});
const attempt = (status = "processing") => ({ id: "request /1", nodeId: "node", kind: "audio", status });

test("graph audio sends native request once to encoded graph path", async () => {
    const c = setup();
    assert.equal((await start(c)).status, "queued");
    assert.deepEqual(c.calls, [{ url: "/api/v1/canvas/projects/project%20%2F1/graph/audio", method: "POST",
        timeout: 60000, body: { nodeId: "node", requestId: "request /1", request: {
            model: "gemini-tts", contents: [{ parts: [{ text: "hello" }] }],
        } } }]);
    assert.equal(c.credits.length, 1);
});

test("unknown submission queries the same request exactly once without replay", async () => {
    for (const failure of [() => { throw new TypeError("offline"); },
        () => { throw Object.assign(new Error("timeout"), { name: "TimeoutError" }); },
        () => new Response("upstream unavailable", { status: 502 }),
        () => new Response("not JSON"), () => Response.json({ code: 0 })]) {
        const c = setup();
        c.respond(async (_url, init) => init?.method === "POST" ? failure() :
            Response.json({ code: 0, data: { attempt: attempt(), outputs: [] } }));
        assert.equal((await start(c)).id, "request /1");
        assert.deepEqual(c.calls.map((call) => call.method), ["POST", "GET"]);
        assert.equal(c.calls[1].url, "/api/v1/canvas/projects/project%20%2F1/graph/attempts/request%20%2F1");
    }
});

test("unknown acceptance with missing read preserves original ID as pending", async () => {
    const c = setup();
    c.respond(async (_url, init) => { if (init?.method === "POST") throw new TypeError("offline");
        return Response.json({ code: 1, msg: "missing" }, { status: 404 }); });
    await assert.rejects(start(c), (error) => error instanceof c.PendingGenerationTaskError && error.taskId === "request /1");
    assert.deepEqual(c.calls.map((call) => call.method), ["POST", "GET"]);
});

test("explicit rejection and authentication failure do not query or refresh", async () => {
    for (const status of [200, 400, 401, 403, 409, 422]) {
        const c = setup();
        c.respond(async () => Response.json({ code: 1, msg: "rejected" }, { status }));
        await assert.rejects(start(c), /rejected|认证/);
        assert.equal(c.calls.length, 1);
        assert.equal(c.credits.length, 0);
    }
});

test("session switch during response parsing never reads with another account", async () => {
    const c = setup();
    c.respond(async () => ({ ok: true, status: 200, async json() { c.switchAccount();
        return { code: 0, data: attempt() }; } }));
    await assert.rejects(start(c));
    assert.equal(c.calls.length, 1);
    assert.equal(c.credits.length, 0);
});

test("GET is read only and only terminal reads refresh credits; stop records intent", async () => {
    const c = setup();
    for (const status of ["queued", "processing", "completed", "failed"]) {
        c.respond(async () => Response.json({ code: 0, data: { attempt: attempt(status), outputs: [] } }));
        assert.equal((await c.api.getCanvasGraphAudio("project", "request /1")).attempt.status, status);
    }
    assert.equal(c.credits.length, 2);
    c.respond(async () => Response.json({ code: 0, data: { cancelRequested: true } }));
    await c.api.stopCanvasGraphAudio("project", "request /1");
    assert.deepEqual(c.calls.map((call) => call.method), ["GET", "GET", "GET", "GET", "POST"]);
    assert.ok(c.calls.every((call) => call.url.includes("/graph/") && !call.url.includes("audio-tasks")));
    assert.equal(c.calls.at(-1).url, "/api/v1/canvas/projects/project/graph/attempts/request%20%2F1/stop");
});

test("invalid identity or response cannot be accepted as an audio task", async () => {
    const c = setup();
    await assert.rejects(c.api.startCanvasGraphAudio("", "node", "id", {}));
    await assert.rejects(c.api.getCanvasGraphAudio("project", " "));
    await assert.rejects(c.api.stopCanvasGraphAudio("project", ""));
    assert.equal(c.calls.length, 0);
    c.respond(async () => Response.json({ code: 0, data: { ...attempt(), id: "other" } }));
    await assert.rejects(start(c), (error) => error instanceof c.PendingGenerationTaskError);
    assert.equal(c.calls.length, 2);
});

test("accepted response for another node is not treated as this submission", async () => {
    const c = setup();
    c.respond(async () => Response.json({ code: 0, data: { ...attempt(), nodeId: "other" } }));
    await assert.rejects(start(c), (error) => error instanceof c.PendingGenerationTaskError);
    assert.equal(c.calls.length, 2);
});

test("graph image submission and uncertain recovery never use the legacy endpoint", async () => {
    const c = setup("image");
    const submit = () => c.api.startCanvasGraphImage("project /1", "node", "request /1",
        "/images/generations", { model: "image", prompt: "hello" });
    assert.equal((await submit()).kind, "image");
    assert.equal(c.calls[0].url, "/api/v1/canvas/projects/project%20%2F1/graph/image");
    assert.equal(c.calls[0].body.endpoint, "/images/generations");
    c.respond(async (_url, init) => {
        if (init.method === "POST") throw new TypeError("offline");
        return Response.json({ code: 0, data: { attempt: { ...attempt(), kind: "image" }, outputs: [] } });
    });
    assert.equal((await submit()).kind, "image");
    assert.deepEqual(c.calls.map((call) => call.method), ["POST", "POST", "GET"]);
    assert.ok(c.calls.every((call) => call.url.includes("/graph/")));
});

test("graph video submits once, recovers only by GET and validates task kind", async () => {
    const c = setup("video");
    const send = () => c.api.startCanvasGraphVideo("project /1", "node", "request /1", { model: "video", prompt: "hello" });
    assert.equal((await send()).kind, "video");
    assert.equal(c.calls[0].url, "/api/v1/canvas/projects/project%20%2F1/graph/video");
    c.respond(async (_url, init) => {
        if (init.method === "POST") throw new TypeError("offline");
        return Response.json({ code: 0, data: { attempt: { ...attempt(), kind: "video" }, outputs: [] } });
    });
    assert.equal((await send()).kind, "video");
    assert.equal((await c.api.getCanvasGraphVideo("project /1", "request /1")).attempt.kind, "video");
    assert.deepEqual(c.calls.map((call) => call.method), ["POST", "POST", "GET", "GET"]);
    c.respond(async () => Response.json({ code: 0, data: { attempt: attempt(), outputs: [] } }));
    await assert.rejects(c.api.getCanvasGraphVideo("project /1", "request /1"));
});

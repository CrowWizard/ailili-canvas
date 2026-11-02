import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import test from "node:test";
import ts from "typescript";

const require = createRequire(import.meta.url);
function compile(path) {
    return ts.transpileModule(readFileSync(new URL(path, import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
}
const auth = {};
new Function("exports", compile("../../lib/auth-required.ts"))(auth);
const timeout = {};
new Function("exports", compile("../../lib/request-timeout.ts"))(timeout);
const source = compile("./request.ts");

for (const transport of ["axios", "fetch"]) test(`${transport} timeout after an account switch cannot start recovery in the new session`, { timeout: 5_000 }, async () => {
    let notify;
    const received = new Promise((resolve) => { notify = resolve; });
    const requests = [];
    const server = createServer((request) => { requests.push(request.url); notify(); });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const state = { token: "old-token", sessionId: "old-session", sessionVersion: 0, user: { id: "old-user" } };
    state.requireLogin = () => state.token;
    const dependencies = {
        axios: require("axios"),
        "@/lib/auth-required": auth,
        "@/lib/request-timeout": timeout,
        "@/lib/error-message": { getErrorMessage: (error) => error.message },
        "@/services/api/auth": { restoreLatestAuthCookie: async () => {} },
        "@/stores/use-user-store": { syncUserSession: () => {}, useUserStore: { getState: () => state } },
    };
    const api = {};
    new Function("require", "exports", "window", source)((id) => dependencies[id], api, { location: { origin } });
    try {
        const url = `${origin}/api/v1/canvas/image-tasks`;
        const pending = transport === "axios"
            ? api.apiPost(url, {}, undefined, { timeout: 250 })
            : api.authenticatedFetch(url, { method: "POST", body: "{}" }, 250);
        const rejected = assert.rejects(pending, (error) => error instanceof auth.StaleSessionError);
        await received;
        Object.assign(state, { token: "new-token", sessionId: "new-session", sessionVersion: 1, user: { id: "new-user" } });
        await rejected;
        assert.deepEqual(requests, ["/api/v1/canvas/image-tasks"]);
        assert.equal(state.token, "new-token");
        assert.equal(state.user.id, "new-user");
    } finally {
        server.closeAllConnections();
        await new Promise((resolve) => server.close(resolve));
    }
});

for (const transport of ["axios", "fetch"]) test(`${transport} public contact read does not require login`, async () => {
    const requests = [];
    let loginPrompts = 0;
    const server = createServer((request, response) => {
        requests.push({ url: request.url, authorization: request.headers.authorization });
        response.writeHead(200, { "Content-Type": "application/json" });
        response.end(JSON.stringify({ code: 0, data: { contactQRCodeUrl: "" }, msg: "ok" }));
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const state = { token: "", sessionId: "", sessionVersion: 0, user: null, requireLogin() { loginPrompts += 1; throw new auth.LoginRequiredError(); } };
    const dependencies = {
        axios: require("axios"),
        "@/lib/auth-required": auth,
        "@/lib/request-timeout": timeout,
        "@/lib/error-message": { getErrorMessage: (error) => error.message },
        "@/services/api/auth": { restoreLatestAuthCookie: async () => {} },
        "@/stores/use-user-store": { syncUserSession: () => {}, useUserStore: { getState: () => state } },
    };
    const api = {};
    new Function("require", "exports", "window", source)((id) => dependencies[id], api, { location: { origin } });
    try {
        const url = `${origin}/api/contact`;
        const contact = transport === "axios"
            ? await api.apiGet(url)
            : (await (await api.authenticatedFetch(url)).json()).data;
        assert.equal(contact.contactQRCodeUrl, "");
        assert.deepEqual(requests, [{ url: "/api/contact", authorization: undefined }]);
        assert.equal(loginPrompts, 0);
    } finally {
        server.closeAllConnections();
        await new Promise((resolve) => server.close(resolve));
    }
});

test("versioned writes send the read ETag while history writes send no If-Match", async () => {
    const received = [];
    const server = createServer((request, response) => {
        received.push({ path: request.url, version: request.headers["if-match"] });
        request.resume();
        response.writeHead(200, { "Content-Type": "application/json", ETag: '"8"' });
        response.end(JSON.stringify({ code: 0, data: [], msg: "ok" }));
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    const origin = `http://127.0.0.1:${server.address().port}`;
    const state = { token: "test-token", sessionId: "session", sessionVersion: 0, user: { id: "user" } };
    state.requireLogin = () => state.token;
    const dependencies = {
        axios: require("axios"),
        "@/lib/auth-required": auth,
        "@/lib/request-timeout": timeout,
        "@/lib/error-message": { getErrorMessage: (error) => error.message },
        "@/services/api/auth": { restoreLatestAuthCookie: async () => {} },
        "@/stores/use-user-store": { syncUserSession: () => {}, useUserStore: { getState: () => state } },
    };
    const api = {};
    new Function("require", "exports", "window", source)((id) => dependencies[id], api, { location: { origin } });
    try {
        const saved = await api.apiPostVersioned(`${origin}/api/v1/user-data/assets`, {}, state.token, 7);
        assert.equal(saved.revision, 8);
        await api.apiDeleteVersioned(`${origin}/api/v1/workflows/test`, state.token, 7);
        await api.apiPost(`${origin}/api/v1/generation-logs/images`, { logs: [] }, state.token);
        await api.apiPost(`${origin}/api/v1/generation-logs/videos`, { logs: [] }, state.token);
        assert.deepEqual(received.map((item) => item.version), ['"7"', '"7"', undefined, undefined]);
        await assert.rejects(api.apiPostVersioned(`${origin}/api/v1/user-data/assets`, {}, state.token, undefined),
            (error) => error.status === 428);
        assert.equal(received.length, 4, "missing versions must not trigger an automatic write or retry");
    } finally {
        server.closeAllConnections();
        await new Promise((resolve) => server.close(resolve));
    }
});
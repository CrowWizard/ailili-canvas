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

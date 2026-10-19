import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const compiled = ts.transpileModule(readFileSync(new URL("./media-access.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;

function setup() {
    const subscribers = new Set();
    const stores = new Map();
    const calls = [];
    let sequence = 0;
    let state = { token: "token-a", sessionId: "session-a", sessionVersion: 0, user: { id: "user-a" } };
    state.requireLogin = () => { if (!state.token || !state.user) throw new Error("Login required"); return state.token; };
    const api = { getStorageObjectAccess: async (id, purpose) => {
        calls.push({ id, purpose, session: state.sessionId });
        return { url: `/api/files/${id}/content?ticket=${state.sessionId}-${++sequence}`, expiresAt: new Date(Date.now() + 60_000).toISOString() };
    } };
    const storageFor = (_name, userId) => {
        if (!stores.has(userId)) stores.set(userId, new Map());
        const entries = stores.get(userId);
        return {
            getItem: async (key) => structuredClone(entries.get(key) ?? null),
            setItem: async (key, value) => { entries.set(key, structuredClone(value)); },
            keys: async () => [...entries.keys()],
            removeItem: async (key) => { entries.delete(key); },
        };
    };
    const dependencies = {
        "@/lib/auth-required": { StaleSessionError: class StaleSessionError extends Error {} },
        "@/lib/storage-media": {
            storageMediaId: (key, value = "") => key?.startsWith("server:") ? key.slice(7) : /\/api\/files\/([^/]+)\/content/.exec(value)?.[1] || "",
            rememberStorageMediaOrigin() {},
        },
        "@/lib/user-scoped-storage": { getUserLocalForage: (...args) => storageFor(...args) },
        "@/services/api/storage": api,
        "@/services/api/request": { authenticatedFetch: (...args) => fetch(...args) },
        "@/stores/use-user-store": { useUserStore: { getState: () => state, subscribe: (callback) => { subscribers.add(callback); } } },
    };
    return {
        calls, stores, api, dependencies,
        load() {
            // A fresh module instance represents a page reload; the persistent cache survives.
            subscribers.clear();
            const exports = {};
            new Function("require", "exports", "window", compiled)((id) => {
                assert.ok(Object.hasOwn(dependencies, id), `Unexpected dependency: ${id}`);
                return dependencies[id];
            }, exports, { location: { origin: "https://canvas.test" } });
            return exports;
        },
        change(patch) {
            const previous = state;
            state = { ...state, ...patch };
            for (const callback of subscribers) callback(state, previous);
        },
    };
}

test("page reload reuses the same valid browser URL and concurrent readers share one issuance", async () => {
    const app = setup();
    const first = app.load();
    const urls = await Promise.all(Array.from({ length: 3 }, () => first.resolveStorageMediaUrl("server:image")));
    assert.equal(new Set(urls).size, 1);
    assert.equal(app.calls.length, 1);
    const restored = app.load();
    assert.equal(await restored.resolveStorageMediaUrl("server:image"), urls[0]);
    assert.equal(app.calls.length, 1);
    assert.ok(restored.mediaAccessExpiresAt(urls[0]) > Date.now());
});

test("expired and explicitly renewed tickets are replaced, while upstream tickets are not persisted", async () => {
    const app = setup();
    const media = app.load();
    const first = await media.resolveStorageMediaUrl("server:image");
    const renewed = await media.resolveStorageMediaUrl("server:image", "", { force: true });
    assert.notEqual(renewed, first);
    assert.equal(await app.load().resolveStorageMediaUrl("server:image"), renewed);
    app.stores.get("user-a").get("session-a:image").expiresAt = new Date(0).toISOString();
    const fresh = app.load();
    assert.notEqual(await fresh.resolveStorageMediaUrl("server:image"), renewed);
    const upstream = await fresh.resolveStorageMediaUrl("server:image", "", { purpose: "upstream" });
    assert.notEqual(await app.load().resolveStorageMediaUrl("server:image", "", { purpose: "upstream" }), upstream);
});

test("logout and new login of the same account cannot reuse an earlier session URL", async () => {
    const app = setup();
    const media = app.load();
    const previous = await media.resolveStorageMediaUrl("server:image");
    app.change({ token: "", user: null, sessionId: "logged-out", sessionVersion: 1 });
    await assert.rejects(media.resolveStorageMediaUrl("server:image"), /Login required/);
    app.change({ token: "token-b", user: { id: "user-a" }, sessionId: "session-b", sessionVersion: 2 });
    const current = await media.resolveStorageMediaUrl("server:image");
    assert.notEqual(current, previous);
    assert.deepEqual(app.calls.map((call) => call.session), ["session-a", "session-b"]);
    assert.equal(app.stores.get("user-a").has("session-a:image"), false);
});

test("an old account cache read completing after an account switch cannot supply a media URL", async () => {
    const app = setup();
    const media = app.load();
    const previous = await media.resolveStorageMediaUrl("server:image");
    media.clearMediaAccessCache();
    const original = app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage;
    let release;
    app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage = (...args) => ({ ...original(...args), getItem: () => new Promise((resolve) => { release = resolve; }) });
    const pending = media.resolveStorageMediaUrl("server:image");
    app.change({ token: "other", user: { id: "user-b" }, sessionId: "session-b", sessionVersion: 1 });
    release({ url: previous, expiresAt: new Date(Date.now() + 60_000).toISOString() });
    await assert.rejects(pending, app.dependencies["@/lib/auth-required"].StaleSessionError);
    app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage = original;
    assert.notEqual(await media.resolveStorageMediaUrl("server:image"), previous);
});

test("corrupt, foreign-origin, wrong-object and expired local entries never become image sources", async () => {
    for (const saved of [
        { url: "https://[", expiresAt: new Date(Date.now() + 60_000).toISOString() },
        { url: "https://foreign.test/api/files/image/content?ticket=foreign", expiresAt: new Date(Date.now() + 60_000).toISOString() },
        { url: "/api/files/other/content?ticket=wrong", expiresAt: new Date(Date.now() + 60_000).toISOString() },
        { url: "/api/files/image/content", expiresAt: new Date(Date.now() + 60_000).toISOString() },
        { url: "/api/files/image/content?ticket=expired", expiresAt: new Date(0).toISOString() },
    ]) {
        const app = setup();
        app.stores.set("user-a", new Map([["session-a:image", saved]]));
        assert.match(await app.load().resolveStorageMediaUrl("server:image"), /ticket=session-a-/);
        assert.equal(app.calls.length, 1);
    }
});

test("unavailable local persistence still uses authenticated issuance without a fake cached success", async () => {
    const app = setup();
    app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage = () => ({ getItem: async () => { throw new Error("blocked"); }, setItem: async () => { throw new Error("full"); } });
    const media = app.load();
    const url = await media.resolveStorageMediaUrl("server:image");
    assert.match(url, /ticket=session-a-/);
    assert.equal(await media.resolveStorageMediaUrl("server:image"), url);
    assert.equal(app.calls.length, 1);
});

test("forced renewal racing a persistent read cannot return the already rejected ticket", async () => {
    const app = setup();
    const media = app.load();
    const old = await media.resolveStorageMediaUrl("server:image");
    media.clearMediaAccessCache();
    const original = app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage;
    let release;
    app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage = (...args) => ({ ...original(...args), getItem: () => new Promise((resolve) => { release = resolve; }) });
    const reading = media.resolveStorageMediaUrl("server:image");
    const renewing = media.resolveStorageMediaUrl("server:image", "", { force: true });
    release({ url: old, expiresAt: new Date(Date.now() + 60_000).toISOString() });
    const [readUrl, renewedUrl] = await Promise.all([reading, renewing]);
    assert.notEqual(renewedUrl, old);
    assert.equal(readUrl, renewedUrl);
    assert.equal(app.calls.length, 2);
});

test("only an expired-ticket response renews a media fetch; forbidden access never retries", async () => {
    for (const [status, code, expectedCalls] of [[403, "FORBIDDEN", 1], [410, "OTHER", 1], [410, "MEDIA_TICKET_EXPIRED", 2]]) {
        const app = setup();
        const urls = [];
        app.dependencies["@/services/api/request"].authenticatedFetch = async (url) => {
            urls.push(url);
            return urls.length === 1 ? Response.json({ data: { code } }, { status }) : new Response("image bytes", { status: 200 });
        };
        const response = await app.load().fetchStorageMedia("/api/files/image/content");
        assert.equal(app.calls.length, expectedCalls);
        assert.equal(response.status, expectedCalls === 2 ? 200 : status);
        if (expectedCalls === 2) assert.notEqual(urls[0], urls[1]);
    }
});

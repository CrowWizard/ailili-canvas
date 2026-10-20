import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const compiled = ts.transpileModule(readFileSync(new URL("./media-access.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const storageMediaCompiled = ts.transpileModule(readFileSync(new URL("../lib/storage-media.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const requestTimeout = {};
new Function("exports", ts.transpileModule(readFileSync(new URL("../lib/request-timeout.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(requestTimeout);

function setup() {
    const subscribers = new Set();
    const stores = new Map();
    const calls = [];
    let sequence = 0;
    let state = { token: "token-a", sessionId: "session-a", sessionVersion: 0, user: { id: "user-a" }, isReady: true };
    state.requireLogin = () => { if (!state.token || !state.user) throw new Error("Login required"); return state.token; };
    const accessFor = (id, session = state.sessionId) => ({ url: `/api/files/${id}/content?ticket=${session}-${++sequence}`, expiresAt: new Date(Date.now() + 60_000).toISOString() });
    const statusCalls = [];
    const timers = new Set();
    const browser = {
        location: { origin: "https://canvas.test" },
        setTimeout(callback, delay) {
            const timer = setTimeout(() => { timers.delete(timer); callback(); }, delay);
            timers.add(timer);
            return timer;
        },
        clearTimeout(timer) { timers.delete(timer); clearTimeout(timer); },
    };
    const api = {
        getStorageObjectAccess: async (id, purpose) => {
            calls.push({ id, purpose, session: state.sessionId });
            return accessFor(id);
        },
        getStorageObjectAccessBatch: async (ids) => {
            calls.push({ ids, purpose: "browser", session: state.sessionId });
            return { items: Object.fromEntries(ids.map((id) => [id, accessFor(id)])), errors: {} };
        },
        getStorageThumbnailStatuses: async (ids) => {
            statusCalls.push(ids);
            return { items: Object.fromEntries(ids.map((id) => [id, { status: "ready" }])), errors: {} };
        },
    };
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
    const storageMedia = {};
    new Function("exports", "window", storageMediaCompiled)(storageMedia, { location: { origin: "https://canvas.test" } });
    const dependencies = {
        "@/lib/auth-required": { StaleSessionError: class StaleSessionError extends Error {} },
        "@/lib/storage-media": storageMedia,
        "@/lib/request-timeout": requestTimeout,
        "@/lib/user-scoped-storage": { getUserLocalForage: (...args) => storageFor(...args) },
        "@/services/api/storage": api,
        "@/services/api/request": {
            authenticatedFetch: (...args) => fetch(...args),
            ApiRequestError: class ApiRequestError extends Error {
                constructor(message, status) { super(message); this.status = status; }
            },
        },
        "@/stores/use-user-store": { useUserStore: { getState: () => state, subscribe: (callback) => { subscribers.add(callback); } } },
    };
    return {
        calls, statusCalls, stores, api, dependencies, timers,
        load() {
            // A fresh module instance represents a page reload; the persistent cache survives.
            subscribers.clear();
            const exports = {};
            new Function("require", "exports", "window", compiled)((id) => {
                assert.ok(Object.hasOwn(dependencies, id), `Unexpected dependency: ${id}`);
                return dependencies[id];
            }, exports, browser);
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

test("synchronous remount access excludes expired, renewing, and switched-session tickets", async (t) => {
    t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
    const app = setup();
    const media = app.load();
    assert.equal(media.cachedStorageMediaUrl("server:image"), "");
    const url = await media.resolveStorageMediaUrl("server:image");
    assert.equal(media.cachedStorageMediaUrl("server:image"), url);
    assert.equal(media.cachedStorageMediaUrl(undefined, "/api/files/image/content"), url);
    t.mock.timers.tick(60_000);
    assert.equal(media.cachedStorageMediaUrl("server:image"), "");
    let release;
    let issued;
    const requestStarted = new Promise((resolve) => { issued = resolve; });
    app.api.getStorageObjectAccessBatch = () => new Promise((resolve) => { release = resolve; issued(); });
    const renewing = media.resolveStorageMediaUrl("server:image", "", { force: true });
    assert.equal(media.cachedStorageMediaUrl("server:image"), "");
    await requestStarted;
    const renewed = { url: `${url}-renewed`, expiresAt: new Date(Date.now() + 60_000).toISOString() };
    release({ items: { image: renewed }, errors: {} });
    await renewing;
    assert.equal(media.cachedStorageMediaUrl("server:image"), renewed.url);
    app.change({ isReady: false });
    assert.equal(media.cachedStorageMediaUrl("server:image"), "");
    app.change({ isReady: true, token: "token-b", user: { id: "user-b" }, sessionId: "session-b" });
    assert.equal(media.cachedStorageMediaUrl("server:image"), "");
    assert.equal(app.calls.length, 1);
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

test("three preview sizes share one file ticket and keep original media for full-resolution consumers", async () => {
    const app = setup();
    const media = app.load();
    const images = [160, 640, 1600].map(() => ({
        set src(value) { this.url = value; queueMicrotask(() => this.onload?.()); },
    }));
    await Promise.all(images.map((image, index) => media.loadStorageImage(image, "/api/files/image/content", "server:image", [160, 640, 1600][index])));
    const urls = images.map((image) => new URL(image.url, "https://canvas.test"));
    assert.equal(app.calls.length, 1);
    assert.deepEqual(urls.map((url) => url.pathname), Array(3).fill("/api/files/image/thumbnail"));
    assert.deepEqual(urls.map((url) => url.searchParams.get("size")), ["160", "640", "1600"]);
    assert.equal(new Set(urls.map((url) => url.searchParams.get("ticket"))).size, 1);
    const original = new URL(await app.load().resolveStorageMediaUrl("server:image"), "https://canvas.test");
    assert.equal(original.pathname, "/api/files/image/content");
    assert.equal(original.searchParams.get("size"), null);
    assert.equal(original.searchParams.get("ticket"), urls[0].searchParams.get("ticket"));
    assert.equal(app.calls.length, 1);
});

test("251 neighboring misses use three batches, two HTTP slots, and zero calls on cached reload", async () => {
    const app = setup();
    const issue = app.api.getStorageObjectAccessBatch;
    const releases = [];
    let active = 0;
    let peak = 0;
    app.api.getStorageObjectAccessBatch = async (ids) => {
        active += 1;
        peak = Math.max(peak, active);
        const result = await issue(ids);
        await new Promise((resolve) => releases.push(resolve));
        active -= 1;
        return result;
    };
    const media = app.load();
    const ids = Array.from({ length: 251 }, (_, index) => `file-${index}`);
    const resolving = Promise.all(ids.map((id) => media.resolveStorageMediaUrl(`server:${id}`)));
    await new Promise((resolve) => setTimeout(resolve, 30));
    assert.equal(app.calls.length, 2);
    assert.equal(peak, 2);
    releases.shift()();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(app.calls.length, 3);
    for (const release of releases.splice(0)) release();
    const urls = await resolving;
    assert.deepEqual(app.calls.map((call) => call.ids.length), [100, 100, 51]);
    assert.equal(new Set(urls).size, 251);
    const restored = app.load();
    assert.deepEqual(await Promise.all(ids.map((id) => restored.resolveStorageMediaUrl(`server:${id}`))), urls);
    assert.equal(app.calls.length, 3);
});

test("denied and missing files reject only their own batch item", async () => {
    const app = setup();
    const issue = app.api.getStorageObjectAccessBatch;
    app.api.getStorageObjectAccessBatch = async (ids) => {
        const result = await issue(ids);
        for (const id of ["denied", "missing"]) {
            delete result.items[id];
            result.errors[id] = { status: 403, msg: "无权访问该媒体" };
        }
        return result;
    };
    const media = app.load();
    const results = await Promise.allSettled(["allowed", "denied", "missing"].map((id) => media.resolveStorageMediaUrl(`server:${id}`)));
    assert.equal(app.calls.length, 1);
    assert.deepEqual(results.map((result) => result.status), ["fulfilled", "rejected", "rejected"]);
    assert.equal(results[1].reason.status, 403);
    assert.equal(results[1].reason.message, results[2].reason.message);
    assert.equal(await media.resolveStorageMediaUrl("server:allowed"), results[0].value);
    assert.equal(app.calls.length, 1);
});

test("a late old-account batch cannot populate or resolve in the new account", async () => {
    const app = setup();
    const issue = app.api.getStorageObjectAccessBatch;
    let release;
    app.api.getStorageObjectAccessBatch = async (ids) => {
        const result = await issue(ids);
        if (!release) await new Promise((resolve) => { release = resolve; });
        return result;
    };
    const media = app.load();
    const old = media.resolveStorageMediaUrl("server:image");
    const rejected = assert.rejects(old, app.dependencies["@/lib/auth-required"].StaleSessionError);
    await new Promise((resolve) => setTimeout(resolve, 20));
    app.change({ token: "new", user: { id: "user-b" }, sessionId: "session-b", sessionVersion: 1 });
    const current = await media.resolveStorageMediaUrl("server:image");
    release();
    await rejected;
    assert.match(current, /ticket=session-b-/);
    assert.equal(await app.load().resolveStorageMediaUrl("server:image"), current);
    assert.equal(app.calls.length, 2);
    assert.equal(app.stores.get("user-b").get("session-b:image").url, current);
});

test("251 status watchers batch by 100, deduplicate files, and stop on terminal state", async () => {
    const app = setup();
    const read = app.api.getStorageThumbnailStatuses;
    const releases = [];
    let active = 0;
    let peak = 0;
    app.api.getStorageThumbnailStatuses = async (ids) => {
        active += 1;
        peak = Math.max(peak, active);
        const result = await read(ids);
        if (ids.includes("file-0")) result.items["file-0"].status = "failed";
        await new Promise((resolve) => releases.push(resolve));
        active -= 1;
        return result;
    };
    const media = app.load();
    const states = new Map();
    const completed = new Promise((resolve) => {
        for (let index = 0; index < 251; index += 1) {
            const id = `file-${index}`;
            media.watchStorageThumbnailStatus(`server:${id}`, (status) => {
                if (status === "ready" || status === "failed") states.set(id, status);
                if (states.size === 251) resolve();
            });
        }
        media.watchStorageThumbnailStatus("server:file-0", () => {});
    });
    await new Promise((resolve) => setTimeout(resolve, 35));
    assert.equal(app.statusCalls.length, 2);
    assert.equal(peak, 2);
    releases.shift()();
    await new Promise((resolve) => setImmediate(resolve));
    for (const release of releases.splice(0)) release();
    await completed;
    assert.deepEqual(app.statusCalls.map((ids) => ids.length), [100, 100, 51]);
    assert.equal(states.get("file-0"), "failed");
    assert.equal(states.get("file-250"), "ready");
    assert.equal(app.timers.size, 0);
    assert.equal(app.calls.length, 0);
});

test("unmount and account switching stop status work and ignore late responses", async () => {
    const app = setup();
    const media = app.load();
    const cancelled = [];
    const stopBeforeRead = media.watchStorageThumbnailStatus("server:offscreen", (status) => cancelled.push(status));
    stopBeforeRead();
    assert.equal(app.timers.size, 0);
    let release;
    app.api.getStorageThumbnailStatuses = async (ids) => {
        app.statusCalls.push(ids);
        await new Promise((resolve) => { release = resolve; });
        return { items: Object.fromEntries(ids.map((id) => [id, { status: "ready" }])), errors: {} };
    };
    const unmounted = [];
    const switched = [];
    const errors = [];
    const stop = media.watchStorageThumbnailStatus("server:unmounted", (status) => unmounted.push(status));
    media.watchStorageThumbnailStatus("server:old-account", (status) => switched.push(status), (error) => errors.push(error));
    await new Promise((resolve) => setTimeout(resolve, 25));
    stop();
    app.change({ token: "new", user: { id: "user-b" }, sessionId: "session-b", sessionVersion: 1 });
    release();
    await new Promise((resolve) => setImmediate(resolve));
    assert.deepEqual(cancelled, ["pending"]);
    assert.deepEqual(unmounted, ["pending"]);
    assert.deepEqual(switched, ["pending"]);
    assert.equal(errors.length, 1);
    assert.ok(errors[0] instanceof app.dependencies["@/lib/auth-required"].StaleSessionError);
    assert.equal(app.statusCalls.length, 1);
    assert.equal(app.timers.size, 0);
});

test("pending previews await shared status then retry only the preview without renewing tickets", async () => {
    const app = setup();
    const heads = [];
    app.dependencies["@/services/api/request"].authenticatedFetch = async (url, init) => {
        heads.push({ url, method: init.method });
        return new Response(null, { status: 202 });
    };
    const sources = [];
    const image = {
        set src(value) {
            sources.push(value);
            queueMicrotask(() => sources.length === 1 ? this.onerror?.() : this.onload?.());
        },
    };
    const media = app.load();
    await media.loadStorageImage(image, "/api/files/video/content", "server:video", 640);
    assert.equal(app.calls.length, 1);
    assert.equal(app.statusCalls.length, 1);
    assert.equal(heads.length, 1);
    assert.equal(sources.length, 2);
    const [before, after] = sources.map((value) => new URL(value, "https://canvas.test"));
    assert.equal(before.pathname, "/api/files/video/thumbnail");
    assert.equal(after.pathname, before.pathname);
    assert.equal(before.searchParams.get("ticket"), after.searchParams.get("ticket"));
    assert.equal(after.searchParams.get("previewRevision"), "1");
    assert.equal(new URL(await media.resolveStorageMediaUrl("server:video"), "https://canvas.test").searchParams.get("previewRevision"), null);
    assert.equal(app.timers.size, 0);
});

test("failed thumbnail jobs stop waiting without original-media fallback", async () => {
    const app = setup();
    app.dependencies["@/services/api/request"].authenticatedFetch = async () => new Response(null, { status: 202 });
    app.api.getStorageThumbnailStatuses = async (ids) => {
        app.statusCalls.push(ids);
        return { items: Object.fromEntries(ids.map((id) => [id, { status: "failed" }])), errors: {} };
    };
    const sources = [];
    const image = { set src(value) { sources.push(value); queueMicrotask(() => this.onerror?.()); } };
    await assert.rejects(app.load().loadStorageImage(image, "/api/files/image/content", "server:image", 160), /缩略图生成失败/);
    assert.equal(sources.length, 1);
    assert.equal(app.calls.length, 1);
    assert.equal(app.statusCalls.length, 1);
    assert.equal(app.timers.size, 0);
});

test("staggered IndexedDB misses retain a partial batch until neighboring reads settle", async () => {
    const app = setup();
    const original = app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage;
    const releases = [];
    app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage = (...args) => ({
        ...original(...args),
        getItem: async (key) => {
            const index = Number(key.split("file-")[1]);
            if (index >= 51) await new Promise((resolve) => releases.push(resolve));
            return null;
        },
    });
    const media = app.load();
    const result = Promise.all(Array.from({ length: 151 }, (_, index) => media.resolveStorageMediaUrl(`server:file-${index}`)));
    await new Promise((resolve) => setTimeout(resolve, 25));
    assert.equal(app.calls.length, 0);
    for (const release of releases) release();
    await result;
    assert.deepEqual(app.calls.map((call) => call.ids.length), [100, 51]);
});

test("one stalled persistent-cache read cannot block other files' access", async () => {
    const app = setup();
    const original = app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage;
    let release;
    app.dependencies["@/lib/user-scoped-storage"].getUserLocalForage = (...args) => ({
        ...original(...args),
        getItem: (key) => key.endsWith(":stalled-cache") ? new Promise((resolve) => { release = resolve; }) : original(...args).getItem(key),
    });
    const media = app.load();
    let stalledResolved = false;
    const stalled = media.resolveStorageMediaUrl("server:stalled-cache").then((value) => { stalledResolved = true; return value; });
    let deadline;
    try {
        const healthy = await Promise.race([
            media.resolveStorageMediaUrl("server:healthy"),
            new Promise((_, reject) => { deadline = setTimeout(() => reject(new Error("healthy file blocked by unrelated cache read")), 1_000); }),
        ]);
        assert.equal(new URL(healthy, "https://canvas.test").pathname, "/api/files/healthy/content");
        assert.equal(stalledResolved, false);
        assert.deepEqual(app.calls.flatMap((call) => call.ids), ["healthy"]);
    } finally {
        clearTimeout(deadline);
        release(null);
        await stalled;
    }
});

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const compiled = ts.transpileModule(readFileSync(new URL("./controlled-media.tsx", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.ReactJSX },
}).outputText;

// Exercise the source hook's effects without DOM/network or a second React dependency.
function mountMedia() {
    const slots = [];
    const listeners = new Set();
    const heads = [];
    const resolutions = [];
    let cursor = 0;
    let active = true;
    let queued = false;
    let effects = [];
    let result;
    let visible = true;
    let state = { sessionId: "session-a", sessionVersion: 0, token: "token-a", user: { id: "user-a" }, isReady: true };
    const same = (a, b) => a && b && a.length === b.length && a.every((value, index) => Object.is(value, b[index]));
    const schedule = () => {
        if (queued || !active) return;
        queued = true;
        queueMicrotask(() => { queued = false; if (active) render(); });
    };
    const hooks = {
        forwardRef: (render) => render,
        useState(initial) {
            const index = cursor++;
            slots[index] ??= { value: typeof initial === "function" ? initial() : initial };
            return [slots[index].value, (update) => {
                const next = typeof update === "function" ? update(slots[index].value) : update;
                if (!Object.is(next, slots[index].value)) { slots[index].value = next; schedule(); }
            }];
        },
        useRef(initial) { const index = cursor++; slots[index] ??= { current: initial }; return slots[index]; },
        useCallback(callback, deps) {
            const index = cursor++;
            if (!same(slots[index]?.deps, deps)) slots[index] = { value: callback, deps };
            return slots[index].value;
        },
        useEffect(effect, deps) {
            const index = cursor++;
            const previous = slots[index];
            if (same(previous?.deps, deps)) return;
            slots[index] = { deps, cleanup: previous?.cleanup };
            effects.push(() => { previous?.cleanup?.(); slots[index].cleanup = effect(); });
        },
    };
    const media = {
        cachedStorageMediaUrl: () => "",
        mediaAccessExpiresAt: () => 0,
        resolveStorageMediaUrl: async (key, fallback, options) => {
            resolutions.push({ key, options });
            return `/api/files/image/content?ticket=${state.sessionId}-${resolutions.length}`;
        },
        storageMediaPreviewUrl: (url, size, revision) => !url ? "" : !size ? url : `${url.replace("/content?", "/thumbnail?")}&size=${size}${revision ? `&previewRevision=${revision}` : ""}`,
        watchStorageThumbnailStatus: (key, status, error) => {
            const listener = { key, status, error };
            listeners.add(listener);
            status("pending");
            return () => listeners.delete(listener);
        },
    };
    const userStore = (selector) => selector(state);
    userStore.getState = () => state;
    const dependencies = {
        react: hooks,
        "react/jsx-runtime": {},
        antd: {},
        "@/lib/storage-media": { storageMediaId: (key) => key?.startsWith("server:") ? key.slice(7) : "" },
        "@/services/api/request": { authenticatedFetch: async (url) => { heads.push(url); return new Response(null, { status: 202 }); } },
        "@/services/media-access": media,
        "@/stores/use-user-store": { useUserStore: userStore },
    };
    const exports = {};
    new Function("require", "exports", "window", compiled)((name) => {
        assert.ok(Object.hasOwn(dependencies, name), `Unexpected dependency: ${name}`);
        return dependencies[name];
    }, exports, { setTimeout, clearTimeout });
    function render() {
        cursor = 0;
        effects = [];
        result = exports.useControlledMediaSource("/api/files/image/content", "server:image", undefined, 640, true, visible);
        for (const effect of effects) effect();
    }
    render();
    return {
        listeners, heads, resolutions,
        get current() { return result; },
        visible(value) { visible = value; render(); },
        switchAccount() {
            state = { ...state, sessionId: "session-b", sessionVersion: 1, token: "token-b", user: { id: "user-b" } };
            render();
        },
        unmount() { active = false; for (const slot of slots) slot?.cleanup?.(); },
    };
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

test("202 preview watches once, tracks running, and retries only the ready preview without ticket renewal", async () => {
    const mounted = mountMedia();
    await settle();
    const initial = mounted.current.url;
    await mounted.current.onError();
    await settle();
    assert.equal(mounted.current.thumbnailStatus, "pending");
    assert.equal(mounted.listeners.size, 1);
    const listener = [...mounted.listeners][0];
    listener.status("running");
    await settle();
    assert.equal(mounted.current.thumbnailStatus, "running");
    assert.equal(mounted.listeners.size, 1);
    assert.equal([...mounted.listeners][0], listener);
    listener.status("ready");
    await settle();
    assert.equal(mounted.current.thumbnailStatus, "ready");
    assert.equal(mounted.listeners.size, 0);
    assert.equal(mounted.resolutions.length, 1);
    assert.equal(mounted.heads.length, 1);
    assert.equal(mounted.current.url, `${initial}&previewRevision=1`);
    assert.match(mounted.current.url, /\/thumbnail\?/);
    mounted.unmount();
});

test("hidden and unmounted previews stop watches, and terminal failure never falls back to original", async () => {
    const mounted = mountMedia();
    await settle();
    await mounted.current.onError();
    await settle();
    assert.equal(mounted.listeners.size, 1);
    mounted.visible(false);
    assert.equal(mounted.listeners.size, 0);
    mounted.visible(true);
    assert.equal(mounted.listeners.size, 1);
    [...mounted.listeners][0].status("failed");
    await settle();
    assert.equal(mounted.current.thumbnailStatus, "failed");
    assert.equal(mounted.listeners.size, 0);
    assert.match(mounted.current.url, /\/thumbnail\?/);
    assert.equal(mounted.resolutions.length, 1);
    assert.equal(mounted.heads.length, 1);
    mounted.unmount();
});

test("account switches and unmount ignore late old-preview completion", async () => {
    const mounted = mountMedia();
    await settle();
    await mounted.current.onError();
    await settle();
    const oldListener = [...mounted.listeners][0];
    mounted.switchAccount();
    oldListener.status("ready");
    await settle();
    assert.equal(mounted.listeners.size, 0);
    assert.equal(mounted.current.thumbnailStatus, undefined);
    assert.match(mounted.current.url, /ticket=session-b-/);
    assert.doesNotMatch(mounted.current.url, /previewRevision/);
    await mounted.current.onError();
    await settle();
    const unmountedListener = [...mounted.listeners][0];
    mounted.unmount();
    assert.equal(mounted.listeners.size, 0);
    unmountedListener.status("ready");
    await settle();
    assert.doesNotMatch(mounted.current.url, /previewRevision/);
});

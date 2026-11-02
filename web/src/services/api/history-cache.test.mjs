import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function setup() {
    const stores = new Map();
    const state = { token: "token", user: { id: "a" }, sessionId: "session", sessionVersion: 1 };
    const failures = { storage: false };
    const api = {};
    const deps = {
        "@/lib/user-scoped-storage": { getUserLocalForage: (_, id) => {
            if (failures.storage) throw new Error("storage unavailable");
            return {
            getItem: async (key) => stores.get(`${id}:${key}`),
            setItem: async (key, value) => stores.set(`${id}:${key}`, value),
            removeItem: async (key) => stores.delete(`${id}:${key}`),
            };
        } },
        "@/stores/use-user-store": { useUserStore: { getState: () => state } },
        "@/lib/storage-media": { stableStorageMedia: (value) => value },
    };
    const source = ts.transpileModule(readFileSync(new URL("./history-cache.ts", import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    new Function("require", "exports", source)((id) => deps[id], api);
    return { api, stores, state, failures };
}

test("history cache reuses empty and populated snapshots, forces refresh and expires", async () => {
    const { api, stores } = setup();
    let calls = 0;
    const load = async () => { calls++; return []; };
    await api.readHistoryCache("images", "token", load);
    await api.readHistoryCache("images", "token", load);
    assert.equal(calls, 1);
    await api.readHistoryCache("images", "token", load, true);
    assert.equal(calls, 2);
    stores.get("a:images").savedAt = 0;
    await api.readHistoryCache("images", "token", load);
    assert.equal(calls, 3);
});

test("invalidation prevents stale requests caching deleted data and isolates accounts", async () => {
    const { api, stores, state } = setup();
    let resolve;
    const pending = api.readHistoryCache("videos", "token", () => new Promise((done) => { resolve = done; }));
    await new Promise((done) => setImmediate(done));
    await api.invalidateHistoryCache("videos", "token");
    resolve(["deleted"]);
    await pending;
    assert.equal(stores.get("a:videos"), undefined);
    await api.readHistoryCache("videos", "token", async () => ["a"]);
    state.user = { id: "b" };
    assert.deepEqual(await api.readHistoryCache("videos", "token", async () => ["b"]), ["b"]);
});

test("session changes cannot persist another session and remote failures remain errors", async () => {
    const { api, stores, state } = setup();
    await api.readHistoryCache("images", "token", async () => { state.sessionVersion++; return ["old"]; });
    assert.equal(stores.size, 0);
    stores.set("a:images", { savedAt: 0, data: [] });
    await assert.rejects(api.readHistoryCache("images", "token", async () => { throw new Error("offline"); }));
});

test("unavailable local storage cannot turn a server success into failure", async () => {
    const { api, failures } = setup();
    failures.storage = true;
    assert.deepEqual(await api.readHistoryCache("videos", "token", async () => ["server"]), ["server"]);
    await api.invalidateHistoryCache("videos", "token");
});

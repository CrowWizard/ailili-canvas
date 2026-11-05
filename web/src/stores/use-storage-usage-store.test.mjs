import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import ts from "typescript";

const require = createRequire(import.meta.url);
const code = ts.transpileModule(readFileSync(new URL("./use-storage-usage-store.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
function setup() {
    const account = { token: "a", user: { id: "a" }, sessionVersion: 1, requireLogin() { return this.token; } };
    const requests = [];
    const result = {};
    const api = { getStorageUsage(token) {
        return new Promise((resolve, reject) => requests.push({ token, resolve, reject }));
    }, cleanupStorageOrphans: async () => ({ deletedCount: 1, deletedBytes: 10 }) };
    new Function("require", "exports", code)((name) => {
        if (name === "zustand") return require(name);
        if (name.endsWith("/use-user-store")) return { useUserStore: { getState: () => account } };
        if (name.endsWith("/error-message")) return { getErrorMessage: (error) => error.message };
        if (name.endsWith("/storage")) return api;
        throw new Error(name);
    }, result);
    return { store: result.useStorageUsageStore, account, requests };
}

test("total reads share an awaitable request and ignore the previous account response", async () => {
    const { store, account, requests } = setup();
    const first = store.getState().load();
    assert.equal(first, store.getState().load());
    assert.equal(requests.length, 1);
    account.token = "b";
    account.user = { id: "b" };
    account.sessionVersion++;
    const second = store.getState().load();
    requests[0].resolve({ usedBytes: 99, objectCount: 1 });
    await first;
    assert.equal(store.getState().usage, null);
    assert.equal(store.getState().loading, true);
    requests[1].resolve({ usedBytes: 20, objectCount: 2 });
    await second;
    assert.deepEqual(store.getState().usage, { usedBytes: 20, objectCount: 2 });
});

test("cleanup waits for an earlier total read then requests a fresh total", async () => {
    const { store, requests } = setup();
    const first = store.getState().load();
    const cleanup = store.getState().cleanupOrphans();
    await Promise.resolve();
    assert.equal(requests.length, 1);
    requests[0].resolve({ usedBytes: 20, objectCount: 2 });
    await first;
    await Promise.resolve();
    assert.equal(requests.length, 2);
    requests[1].resolve({ usedBytes: 10, objectCount: 1 });
    await cleanup;
    assert.equal(store.getState().usage.usedBytes, 10);
});

test("logout clears totals and a failed read can be retried", async () => {
    const { store, account, requests } = setup();
    const first = store.getState().load();
    requests[0].reject(new Error("offline"));
    await first;
    assert.equal(store.getState().error, "offline");
    const retry = store.getState().load();
    requests[1].resolve({ usedBytes: 10, objectCount: 1 });
    await retry;
    account.token = "";
    await store.getState().load();
    assert.equal(store.getState().usage, null);
    assert.equal(store.getState().error, null);
});

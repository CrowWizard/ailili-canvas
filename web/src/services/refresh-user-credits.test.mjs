import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

function setup(fetchCredits = async () => ({ credits: 90, frozenCredits: 10, availableCredits: 80 })) {
    let state = { token: "token", sessionId: "session", sessionVersion: 1,
        user: { id: "user", role: "user", username: "name", credits: 100, frozenCredits: 0, availableCredits: 100 } };
    let calls = 0;
    const timers = new Map();
    const dependencies = {
        "@/services/api/billing": { fetchUserCredits: () => { calls++; return fetchCredits(); } },
        "@/stores/use-user-store": { syncUserSession() {}, useUserStore: {
            getState: () => state,
            setState: (value) => { state = { ...state, ...(typeof value === "function" ? value(state) : value) }; },
        } },
    };
    const source = ts.transpileModule(readFileSync(new URL("./refresh-user-credits.ts", import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    const api = {};
    new Function("require", "exports", "setTimeout", "clearTimeout", source)(
        (id) => dependencies[id], api,
        (callback) => { const id = Symbol(); timers.set(id, callback); return id; },
        (id) => timers.delete(id),
    );
    return {
        refresh: api.refreshUserCredits,
        state: () => state,
        setIdentity(user, token = "token") { state = { ...state, user, token }; },
        changeSession() {
            state = { ...state, token: "other-token", sessionId: "other-session", sessionVersion: 2,
                user: { ...state.user, id: "other-user", credits: 200, availableCredits: 200 } };
        },
        calls: () => calls,
        async flush() {
            const scheduled = [...timers.values()];
            timers.clear();
            for (const callback of scheduled) callback();
            await new Promise((resolve) => setImmediate(resolve));
        },
    };
}

test("queued and processing task polls never refresh credits", async () => {
    const context = setup();
    context.refresh({ id: "task", status: "queued" });
    context.refresh({ id: "task", status: "processing" });
    context.refresh({ id: "task", status: "running" });
    context.refresh({ id: "task", status: "waiting" });
    await context.flush();
    assert.equal(context.calls(), 0);
});

test("anonymous, restoring and guest sessions never read credits", async () => {
    for (const [user, token] of [[null, ""], [null, "persisted-token"], [{ id: "guest", role: "guest" }, "token"]]) {
        const context = setup();
        context.setIdentity(user, token);
        await context.refresh();
        await context.flush();
        assert.equal(context.calls(), 0);
    }
});

test("malformed balances preserve data and permit retry of the same terminal task", async () => {
    let malformed = true;
    const context = setup(async () => malformed
        ? { credits: 90, frozenCredits: 10, availableCredits: 999, role: "admin" }
        : { credits: 80, frozenCredits: 10, availableCredits: 70, role: "admin" });
    context.refresh({ id: "image:a", status: "completed" });
    await context.flush();
    assert.equal(context.state().user.credits, 100);
    malformed = false;
    context.refresh({ id: "image:a", status: "completed" });
    await context.flush();
    assert.equal(context.calls(), 2);
    assert.equal(context.state().user.credits, 80);
    assert.equal(context.state().user.role, "user");
});

test("successful operations and concurrent terminal tasks share one balance read", async () => {
    const context = setup();
    context.refresh();
    context.refresh({ id: "image:a", status: "completed" });
    context.refresh({ id: "audio:b", status: "failed" });
    await context.flush();
    assert.equal(context.calls(), 1);
    assert.deepEqual(context.state().user, {
        id: "user", role: "user", username: "name", credits: 90, frozenCredits: 10, availableCredits: 80,
    });
});

test("repeated terminal polls for the same task do not read the balance again", async () => {
    const context = setup();
    context.refresh({ id: "image:a", status: "completed" });
    await context.flush();
    context.refresh({ id: "image:a", status: "completed" });
    await context.flush();
    assert.equal(context.calls(), 1);
});

test("a new change during a balance read schedules a subsequent read", async () => {
    let release;
    const pending = new Promise((resolve) => { release = resolve; });
    const context = setup(() => pending);
    context.refresh();
    await context.flush();
    context.refresh({ id: "image:b", status: "completed" });
    await context.flush();
    assert.equal(context.calls(), 1);
    release({ credits: 80, frozenCredits: 0, availableCredits: 80 });
    await new Promise((resolve) => setImmediate(resolve));
    await context.flush();
    assert.equal(context.calls(), 2);
});

test("failed balance reads preserve confirmed data and allow another terminal poll to retry", async () => {
    let shouldFail = true;
    const context = setup(async () => {
        if (shouldFail) throw new Error("offline");
        return { credits: 80, frozenCredits: 0, availableCredits: 80 };
    });
    context.refresh({ id: "image:a", status: "failed" });
    await context.flush();
    assert.equal(context.state().user.credits, 100);
    shouldFail = false;
    context.refresh({ id: "image:a", status: "failed" });
    await context.flush();
    assert.equal(context.calls(), 2);
    assert.equal(context.state().user.credits, 80);
});

test("a new account is not blocked by an old request and ignores its late balance", async () => {
    let release;
    let reads = 0;
    const pending = new Promise((resolve) => { release = resolve; });
    const context = setup(() => ++reads === 1 ? pending : Promise.resolve({
        credits: 190, frozenCredits: 0, availableCredits: 190,
    }));
    context.refresh({ id: "image:a", status: "completed" });
    await context.flush();
    context.changeSession();
    context.refresh({ id: "image:a", status: "completed" });
    await context.flush();
    assert.equal(context.calls(), 2);
    assert.equal(context.state().user.credits, 190);
    release({ credits: 1, frozenCredits: 0, availableCredits: 1 });
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(context.state().user.id, "other-user");
    assert.equal(context.state().user.credits, 190);
});

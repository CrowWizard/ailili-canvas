import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
const ast = ts.createSourceFile("page.tsx", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
let effect;
function visit(node) {
    if (ts.isCallExpression(node) && node.expression.getText(ast) === "useEffect" &&
        node.arguments[0]?.getText(ast).includes("subscribeBusinessChanges")) effect = node.arguments[0].getText(ast);
    ts.forEachChild(node, visit);
}
visit(ast);
assert.ok(effect, "editor must own the revision listener and timer");
const code = ts.transpileModule(`exports.effect = ${effect};`, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;

function setup(overrides = {}) {
    const reads = [], errors = [];
    const session = { sessionVersion: 1 };
    let tick, notify, cleared = false, unsubscribed = false;
    const deps = {
        projectLoaded: true, currentProject: { id: "current" }, projectId: "current",
        userToken: "token", userId: "user", conflict: undefined,
        useUserStore: { getState: () => session },
        useCanvasStore: { getState: () => ({ refreshRemoteProjects: async (id) => { reads.push(id); } }) },
        setGraphReadError: (value) => errors.push(value), getErrorMessage: (error) => error.message,
        VIDEO_POLL_INTERVAL_MS: 5000,
        window: { setInterval(fn, interval) { assert.equal(interval, 5000); tick = fn; return 7; },
            clearInterval(id) { assert.equal(id, 7); cleared = true; } },
        subscribeBusinessChanges(fn) { notify = fn; return () => { unsubscribed = true; }; },
        ...overrides,
    };
    const result = {};
    new Function("exports", ...Object.keys(deps), code)(result, ...Object.values(deps));
    const cleanup = result.effect();
    return { reads, errors, session, cleanup, tick: () => tick?.(), notify: (event) => notify?.(event),
        stopped: () => cleared && unsubscribed };
}

test("editor checks once on entry, then polls only the open project and filters events", async () => {
    const h = setup();
    assert.deepEqual(h.reads, ["current"]);
    h.tick();
    h.notify({ resource: "canvas", id: "other" });
    h.notify({ resource: "assets", id: "current" });
    assert.equal(h.reads.length, 2);
    h.notify({ resource: "canvas", id: "current" });
    h.notify({ resource: "canvas" });
    assert.deepEqual(h.reads, ["current", "current", "current", "current"]);
    h.cleanup();
    assert.equal(h.stopped(), true);
    h.tick();
    h.notify({ resource: "canvas", id: "current" });
    assert.equal(h.reads.length, 4);
    await Promise.resolve();
    assert.deepEqual(h.errors, []);
});

test("unloaded, new, logged-out or deleted editors never start revision checks", () => {
    for (const overrides of [{ projectLoaded: false }, { currentProject: null }, { userToken: "" },
        { userId: undefined }, { conflict: { reason: "deleted" } }]) {
        const h = setup(overrides);
        assert.equal(h.cleanup, undefined);
        assert.deepEqual(h.reads, []);
    }
});

test("an old editor timer cannot read after the account session changes", async () => {
    const h = setup();
    h.session.sessionVersion++;
    h.tick();
    h.notify({ resource: "canvas", id: "current" });
    await Promise.resolve();
    assert.deepEqual(h.reads, ["current"]);
    assert.deepEqual(h.errors, []);
    h.cleanup();
});

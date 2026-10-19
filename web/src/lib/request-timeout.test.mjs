import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import test from "node:test";
import ts from "typescript";

const timeout = {};
new Function("exports", ts.transpileModule(readFileSync(new URL("./request-timeout.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(timeout);

async function withSlowBody(run) {
    const server = createServer((_request, response) => {
        response.writeHead(200, { "Content-Type": "application/octet-stream" });
        response.write("first chunk");
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    try {
        await run(`http://127.0.0.1:${server.address().port}/body`);
    } finally {
        server.closeAllConnections();
        await new Promise((resolve) => server.close(resolve));
    }
}

test("a completed response header does not remove the body download deadline", { timeout: 5_000 }, async () => {
    await withSlowBody(async (url) => {
        const response = await timeout.fetchWithTimeout(url, {}, 1_000);
        assert.equal(response.status, 200);
        const reader = response.body.getReader();
        assert.equal(new TextDecoder().decode((await reader.read()).value), "first chunk");
        await assert.rejects(reader.read());
    });
});

test("explicit caller cancellation interrupts a download before its longer deadline", { timeout: 5_000 }, async () => {
    await withSlowBody(async (url) => {
        const controller = new AbortController();
        const response = await timeout.fetchWithTimeout(url, { signal: controller.signal }, 60_000);
        const body = response.arrayBuffer();
        controller.abort();
        await assert.rejects(body);
        assert.equal(timeout.isRequestTimeout(controller.signal.reason), false);
    });
});

test("a Request object's abort signal is preserved when options do not replace it", { timeout: 5_000 }, async () => {
    await withSlowBody(async (url) => {
        const controller = new AbortController();
        const request = new Request(url, { signal: controller.signal });
        const response = await timeout.fetchWithTimeout(request, {}, 60_000);
        const body = response.text();
        controller.abort();
        await assert.rejects(body);
    });
});

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("./log-detail.ts", import.meta.url), "utf8");
const compiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const exports = {};
new Function("exports", compiled)(exports);

test("local failures distinguish validation from an upstream response", () => {
    const detail = exports.aiLogResponseDetail({ status: 0, responseBody: "local diagnostic", error: "invalid audio", metadata: '{"phase":"local_prepare","upstreamRequestSent":false}' });
    assert.equal(detail.title, "本地处理失败");
    assert.match(detail.value, /请求未发送至上游/);
    assert.match(detail.value, /invalid audio/);
    assert.match(detail.value, /local diagnostic/);
});

test("provider failures keep both response and processing error", () => {
    const detail = exports.aiLogResponseDetail({ status: 400, responseBody: '{"code":45000010}', error: "鉴权失败", metadata: '{"phase":"provider_response"}' });
    assert.equal(detail.title, "上游返回详情");
    assert.match(detail.value, /45000010/);
    assert.match(detail.value, /鉴权失败/);
    assert.doesNotMatch(detail.value, /请求未发送/);
});

test("unknown submission and missing diagnostics never imply a local rejection", () => {
    for (const metadata of ['{"phase":"provider_request"}', "invalid", "null"]) {
        const detail = exports.aiLogResponseDetail({ status: 0, responseBody: "", error: "timeout", metadata });
        assert.match(detail.value, /timeout/);
        assert.doesNotMatch(detail.value, /请求未发送/);
        if (metadata.includes("provider_request")) assert.match(detail.value, /提交结果可能未知/);
    }
});

test("successful provider responses remain visible", () => {
    const detail = exports.aiLogResponseDetail({ status: 200, responseBody: "[binary audio]", error: "", metadata: "" });
    assert.equal(detail.title, "上游返回详情");
    assert.match(detail.value, /\[binary audio\]/);
    assert.doesNotMatch(detail.value, /失败原因/);
});

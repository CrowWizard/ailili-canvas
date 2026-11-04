import assert from "node:assert/strict";
import test from "node:test";
import { getErrorMessage } from "./error-message.ts";

test("pending settlement cannot be mistaken for a recharge-only problem", () => {
    assert.equal(getErrorMessage("存在待补款账单，预授权仍保留，请补足余额后联系管理员结算"), "存在待补款账单，当前未提交新任务；补足余额并由管理员结算后，再重新生成");
});

test("capacity and output-token failures explain the relevant limit in Chinese", () => {
    assert.match(getErrorMessage(new Error("assemble context: token budget exceeded")), /上下文窗口/);
    assert.match(getErrorMessage(new Error("max_output_tokens must be less than 8192")), /输出长度.*上游限制/);
    assert.match(getErrorMessage(new Error("finish_reason: length")), /输出长度限制/);
});

test("network, timeout, authentication, rate and server failures have actionable Chinese messages", () => {
    for (const error of [new TypeError("Failed to fetch"), new Error("Network Error"), new Error("请求失败：network connection reset")]) {
        assert.match(getErrorMessage(error), /网络连接失败/);
    }
    assert.match(getErrorMessage({ code: "ETIMEDOUT", message: "timeout" }), /请求超时/);
    assert.match(getErrorMessage({ status: 401, message: "请求失败" }), /身份验证/);
    assert.match(getErrorMessage({ status: 429, message: "Too Many Requests" }), /请求过于频繁/);
    assert.match(getErrorMessage({ response: { status: 502 }, message: "Request failed with status code 502" }), /服务暂时不可用/);
    assert.equal(getErrorMessage(new Error("insufficient_quota")), "可用额度不足，请检查账户余额或上游服务额度");
    assert.equal(getErrorMessage({ message: "insufficient balance" }), "可用额度不足，请检查账户余额或上游服务额度");
    assert.equal(getErrorMessage(new Error("quota exceeded")), "可用额度不足，请检查账户余额或上游服务额度");
    assert.equal(getErrorMessage({ name: "AbortError", message: "The operation was aborted" }), "操作已停止");
});
test("model preauthorization errors request recharge and empty structured replies stay actionable", () => {
    const error = { message: "Request failed with status code 400", response: { status: 400, data: { code: 1, data: null, msg: "可用算力点不足，无法预授权，请先补足余额" } } };
    assert.equal(getErrorMessage(error), "余额不足，请先充值");
    assert.equal(getErrorMessage(new Error("文本模型没有返回结构化内容")), "文本处理失败，请稍后重试");
});

test("Chinese business messages survive but Chinese prefixes do not whitelist raw technical chains", () => {
    for (const text of ["所选模型不可用，请选择其他模型", "文件缺少 MIME 类型，无法上传", "JSON 格式不正确，请检查引号"]) {
        assert.equal(getErrorMessage(new Error(text)), text);
    }
    assert.equal(getErrorMessage(new Error("余额不足，请充值后重试")), "余额不足，请先充值");
    for (const text of ["请求失败：assemble provider messages failed", "解析失败：JSON.parse: unexpected token <", '生成失败：{"error":{"message":"opaque SDK failure"}}', "执行失败：TypeError: undefined is not a function"]) {
        const message = getErrorMessage(new Error(text));
        assert.match(message, /[\u3400-\u9fff]/);
        assert.doesNotMatch(message, /assemble|JSON\.parse|opaque|TypeError|undefined/);
    }
});

test("unknown errors use a Chinese log hint without changing raw details or machine semantics", () => {
    const error = Object.assign(new Error("unrecognized SDK explosion"), { status: 499, code: "VENDOR_UNKNOWN", detail: "original response body" });
    assert.equal(getErrorMessage(error, "生成失败"), "生成失败；详细原因请查看错误详情或日志");
    assert.equal(error.message, "unrecognized SDK explosion");
    assert.equal(error.status, 499);
    assert.equal(error.code, "VENDOR_UNKNOWN");
    assert.equal(error.detail, "original response body");
    assert.equal(getErrorMessage(undefined, "读取素材失败"), "读取素材失败");
});

test("HTTP clients prefer original Chinese business messages over their generic English wrapper", () => {
    assert.equal(getErrorMessage({ message: "Request failed with status code 400", response: { status: 400, data: { msg: "请先上传参考图" } } }), "请先上传参考图");
});

const mjComment = "文本审核未通过(生成失败的任务不消耗任务额度)";
const mjFailure = `task failed with status: FAIL, message: midjourney task failed, comment:${mjComment}`;

test("Midjourney failure comments are preferred in messages and original error details", () => {
    for (const error of [mjFailure, new Error(mjFailure), { error: { message: mjFailure } },
        { error: { message: "midjourney task failed" }, error_detail: mjFailure },
        { message: "图片生成失败", detail: mjFailure }]) {
        assert.equal(getErrorMessage(error, "生成失败"), mjComment);
    }
});

test("structured provider comments work at image task and HTTP error boundaries", () => {
    const provider = { message: "midjourney task failed", comment: mjComment };
    for (const error of [provider, { error: provider }, JSON.stringify(provider),
        { message: "图片生成失败", error_detail: JSON.stringify({ error: provider }) },
        { message: "Request failed", response: { status: 500, data: { error: provider } } }]) {
        assert.equal(getErrorMessage(error, "生成失败"), mjComment);
    }
    assert.equal(getErrorMessage({ message: "Request failed", response: { data: { error_detail: JSON.stringify({ error: provider }) } } }, "生成失败"), mjComment);
});

test("empty or unsafe comments fall back without parsing ordinary comment sentences", () => {
    for (const comment of ["", "   ", "上游异常：TypeError: undefined", "请查看 https://example.test/private", "密钥：123456", "API key: sk-private", "配额 sk-123456 已失效"]) {
        const message = getErrorMessage({ message: "midjourney task failed", comment }, "生成失败");
        assert.equal(message, "生成失败；详细原因请查看错误详情或日志");
    }
    assert.equal(getErrorMessage("task failed with status: FAIL, message: midjourney task failed, comment:   ", "生成失败"), "生成失败；详细原因请查看错误详情或日志");
    for (const message of [`用户描述 comment:${mjComment}`, `请检查 comment:${mjComment}`, `记录：${mjFailure}`]) {
        assert.equal(getErrorMessage(message, "生成失败"), "生成失败；详细原因请查看错误详情或日志");
    }
    assert.equal(getErrorMessage({ message: "请先上传参考图", comment: "" }), "请先上传参考图");
    assert.equal(getErrorMessage(JSON.stringify({ error: { message: "请先上传参考图", comment: "" }, error_detail: "original diagnostics" })), "请先上传参考图");
});

test("displaying a comment never rewrites details, codes, status, or the original error", () => {
    const error = Object.assign(new Error(mjFailure), {
        code: "MJ_FAILED", status: 500, detail: JSON.stringify({ comment: mjComment, diagnostic: "original detail" }), error_detail: mjFailure,
    });
    const before = { ...error, message: error.message, stack: error.stack };
    assert.equal(getErrorMessage(error), mjComment);
    assert.deepEqual({ ...error, message: error.message, stack: error.stack }, before);
    const task = { status: "failed", code: "MJ_FAILED", error: { message: "midjourney task failed", comment: mjComment }, error_detail: mjFailure };
    const original = structuredClone(task);
    assert.equal(getErrorMessage(task), mjComment);
    assert.deepEqual(task, original);
});

import assert from "node:assert/strict";
import test from "node:test";
import { parseToolArguments, readResponsesOutput, toChatCompletionMessage, toResponsesInputItems } from "./canvas-agent-protocol.ts";

test("converts assistant tool calls to Chat Completions format", () => {
    assert.deepEqual(toChatCompletionMessage({
        role: "assistant",
        content: "准备执行",
        reasoningContent: "先检查输入",
        toolCalls: [{ id: "call-1", name: "create_image", arguments: { prompt: "山" } }],
    }), {
        role: "assistant",
        content: "准备执行",
        reasoning_content: "先检查输入",
        tool_calls: [{ id: "call-1", type: "function", function: { name: "create_image", arguments: '{"prompt":"山"}' } }],
    });
});

test("converts tool results and multimodal messages to Responses input", () => {
    assert.deepEqual(toResponsesInputItems({ role: "tool", content: '{"id":1}', toolCallId: "call-1", name: "create_image" }), [
        { type: "function_call_output", call_id: "call-1", output: '{"id":1}' },
    ]);
    assert.deepEqual(toResponsesInputItems({ role: "user", content: [
        { type: "text", text: "参考这张图" },
        { type: "image_url", image_url: { url: "data:image/png;base64,abc" } },
    ] }), [{
        role: "user",
        content: [
            { type: "input_text", text: "参考这张图" },
            { type: "input_image", image_url: "data:image/png;base64,abc" },
        ],
    }]);
});

test("preserves Responses response items and converts fallback tool calls", () => {
    const responseItems = [{ type: "reasoning", id: "r1" }, { type: "message", content: [] }];
    assert.deepEqual(toResponsesInputItems({ role: "assistant", responseItems, content: "忽略" }), responseItems);
    assert.deepEqual(toResponsesInputItems({
        role: "assistant",
        toolCalls: [{ id: "call-2", name: "create_video", arguments: { seconds: 5 } }],
    }), [{ type: "function_call", call_id: "call-2", name: "create_video", arguments: '{"seconds":5}' }]);
});

test("reads Responses text, reasoning, and function call output", () => {
    assert.deepEqual(readResponsesOutput([
        { type: "reasoning", summary: [{ type: "summary_text", text: "分析完成" }] },
        { type: "message", content: [{ type: "output_text", text: "结果" }, { type: "output_text", text: "已生成" }] },
        { type: "function_call", call_id: "call-3", name: "create_audio", arguments: '{"voice":"女声"}' },
        { type: "function_call", id: "ignored", name: "", arguments: "{}" },
    ]), {
        content: "结果已生成",
        reasoningContent: "分析完成",
        toolCalls: [{ id: "call-3", name: "create_audio", arguments: { voice: "女声" } }],
    });
    assert.deepEqual(parseToolArguments("not-json"), {});
    assert.deepEqual(parseToolArguments("[]"), {});
    assert.deepEqual(parseToolArguments({ ok: true }), { ok: true });
});

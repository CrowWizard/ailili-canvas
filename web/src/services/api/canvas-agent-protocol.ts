import type { CanvasAgentProtocolMessage, CanvasAgentToolCall, CanvasAgentContent } from "../../app/(user)/canvas/types";

export type NormalizedToolCall = CanvasAgentToolCall;

export function parseToolArguments(value: string | Record<string, unknown> | undefined): Record<string, unknown> {
    if (!value) return {};
    if (typeof value === "object") return value;
    try {
        const parsed = JSON.parse(value);
        return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : {};
    } catch {
        return {};
    }
}

export function toChatCompletionMessage(message: CanvasAgentProtocolMessage) {
    if (message.role === "assistant") {
        return {
            role: "assistant",
            content: message.content || null,
            ...(message.reasoningContent !== undefined ? { reasoning_content: message.reasoningContent } : {}),
            ...(message.toolCalls?.length
                ? {
                      tool_calls: message.toolCalls.map((toolCall) => ({
                          id: toolCall.id,
                          type: "function",
                          function: { name: toolCall.name, arguments: JSON.stringify(toolCall.arguments) },
                      })),
                  }
                : {}),
        };
    }
    if (message.role === "tool") {
        return {
            role: "tool",
            content: message.content,
            tool_call_id: message.toolCallId,
            name: message.name,
        };
    }
    return { role: message.role, content: message.content };
}

export function toResponsesInputItems(message: CanvasAgentProtocolMessage): Record<string, unknown>[] {
    if (message.role === "tool") return [{ type: "function_call_output", call_id: message.toolCallId, output: message.content }];
    if (message.role === "assistant" && message.responseItems?.length) return message.responseItems;
    if (message.role === "assistant" && message.toolCalls?.length) {
        return message.toolCalls.map((call) => ({ type: "function_call", call_id: call.id, name: call.name, arguments: JSON.stringify(call.arguments) }));
    }
    return [{ role: message.role, content: toResponsesContent(message.content) }];
}

function toResponsesContent(content: CanvasAgentContent | undefined) {
    if (typeof content === "string") return content;
    return content.map((part) => part.type === "text" ? { type: "input_text", text: part.text } : { type: "input_image", image_url: part.image_url.url });
}

export function readResponsesOutput(output: Array<Record<string, unknown>>) {
    const parts = output
        .filter((item) => item.type === "message")
        .flatMap((item) => Array.isArray(item.content) ? item.content as Array<Record<string, unknown>> : []);
    return {
        content: parts.filter((part) => part.type === "output_text").map((part) => String(part.text || "")).join(""),
        reasoningContent: output
            .filter((item) => item.type === "reasoning")
            .flatMap((item) => Array.isArray(item.summary) ? item.summary as Array<Record<string, unknown>> : [])
            .filter((part) => part.type === "summary_text")
            .map((part) => String(part.text || ""))
            .join(""),
        toolCalls: output.filter((item) => item.type === "function_call").flatMap((item, index) => {
            const name = String(item.name || "").trim();
            return name ? [{ id: String(item.call_id || item.id || "tool-call-" + index), name, arguments: parseToolArguments(item.arguments as string | Record<string, unknown> | undefined) }] : [];
        }),
    };
}

import type { AdminAICallLog } from "@/services/api/admin";

export function aiLogResponseDetail(item: Pick<AdminAICallLog, "responseBody" | "error" | "metadata" | "status">) {
    let phase = "";
    try {
        phase = JSON.parse(item.metadata || "{}")?.phase || "";
    } catch {
        // 诊断字段异常时仍保留原始返回和错误，不能推断上游是否收到请求。
    }
    if (phase === "local_prepare") {
        return {
            title: "本地处理失败",
            value: `请求未发送至上游。\n\n失败原因：\n${item.error || "未记录"}\n\n处理详情：\n${item.responseBody || "未记录"}`,
        };
    }
    const responseLabel = phase === "provider_request" ? "未收到上游响应，提交结果可能未知。" : "未记录上游返回。";
    return {
        title: item.status ? "上游返回详情" : "失败详情",
        value: [item.error ? `失败原因：\n${item.error}` : "", item.responseBody
            ? `返回内容：\n${item.responseBody}` : responseLabel].filter(Boolean).join("\n\n"),
    };
}

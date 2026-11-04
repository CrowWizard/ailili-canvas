import type { CanvasNodeData, CanvasNodeMetadata } from "../types";
import { isImageTaskNotFound } from "@/services/api/image";

export const IMAGE_CONFIRMATION_MS = 30_000;
export const IMAGE_UNCONFIRMED_MESSAGE = "暂时无法确认任务是否已受理，已停止自动查询。请查询原任务，勿重复提交。";

export function canPollCanvasImageTask(node: CanvasNodeData) {
    const metadata = node.metadata;
    return metadata?.status === "loading" && Boolean(metadata.imageTaskId) && !metadata.imageOperation
        && !["preparing", "submitting", "unconfirmed"].includes(metadata.imageTaskPhase || "");
}

/** Only the matching, still-active task can change a node; late responses must not revive it. */
export function matchesCanvasImageTask(node: CanvasNodeData, taskId: string) {
    return node.metadata?.imageTaskId === taskId && node.metadata.imageTaskPhase !== "preparing"
        && (node.metadata.status === "loading" || node.metadata.imageTaskPhase === "unconfirmed");
}

export function canvasImageTaskPollFailure(nodes: CanvasNodeData[], nodeId: string, taskId: string, error: unknown, now = Date.now()) {
    return nodes.map((node) => {
        if (node.id !== nodeId || !matchesCanvasImageTask(node, taskId) || node.metadata?.status !== "loading") return node;
        const metadata = node.metadata!;
        const confirmationStartedAt = metadata.imageTaskConfirmationStartedAt ?? metadata.startedAt ?? now;
        const missing = isImageTaskNotFound(error);
        const stop = metadata.imageTaskPhase === "accepted" ? missing : now - confirmationStartedAt >= IMAGE_CONFIRMATION_MS;
        const patch: Partial<CanvasNodeMetadata> = stop
            ? { status: "error", imageTaskPhase: "unconfirmed", errorDetails: metadata.imageTaskPhase === "accepted" && missing ? "任务记录不可用，已停止自动查询。请查询原任务，勿重复提交。" : IMAGE_UNCONFIRMED_MESSAGE }
            : { imageTaskPhase: metadata.imageTaskPhase === "accepted" ? "accepted" : "confirming", imageTaskConfirmationStartedAt: confirmationStartedAt, errorDetails: missing ? "正在确认原任务是否已受理，请勿重复提交。" : "暂时无法查询原任务状态，稍后继续查询，请勿重复提交。" };
        return { ...node, metadata: { ...metadata, ...patch } };
    });
}

export function expireCanvasImageTaskConfirmation(nodes: CanvasNodeData[], now = Date.now()) {
    return nodes.map((node) => {
        const metadata = node.metadata;
        if (!metadata || metadata.status !== "loading") return node;
        const preparing = metadata.imageTaskPhase === "preparing";
        const submitting = metadata.imageTaskPhase === "submitting";
        const confirming = metadata.imageTaskPhase === "confirming";
        const startedAt = confirming ? metadata.imageTaskConfirmationStartedAt : metadata.startedAt;
        const deadline = submitting ? 90_000 : IMAGE_CONFIRMATION_MS;
        if ((!preparing && !confirming && !submitting) || startedAt === undefined || now - startedAt < deadline) return node;
        return { ...node, metadata: { ...metadata, status: "error" as const, imageTaskPhase: preparing ? undefined : "unconfirmed" as const,
            errorDetails: preparing ? "参考图片准备超时，尚未提交生成任务，请检查参考图后重试。" : IMAGE_UNCONFIRMED_MESSAGE } };
    });
}

/** Preparation may ignore cancellation internally, but its late completion must never submit a task. */
export async function awaitCanvasImagePreparation<T>(operation: Promise<T>, signal: AbortSignal): Promise<T> {
    const { promise, resolve, reject } = Promise.withResolvers<T>();
    const abort = () => reject(signal.reason);
    operation.then(resolve, reject);
    signal.addEventListener("abort", abort, { once: true });
    if (signal.aborted) abort();
    try { return await promise; }
    finally { signal.removeEventListener("abort", abort); }
}

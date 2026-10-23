import type { AgentRunSnapshot } from "@/services/api/canvas-agent";
import type { CanvasAgentBlock, CanvasAssistantMessage } from "../types";

export function orderedRunBlocks(blocks: CanvasAgentBlock[], runId: string) {
    const byId = new Map<string, CanvasAgentBlock>();
    for (const block of blocks) {
        if (block.runId === runId) byId.set(block.id, block);
    }
    return Array.from(byId.values()).sort((a, b) => a.order - b.order || a.id.localeCompare(b.id));
}

export function upsertRunBlock(blocks: CanvasAgentBlock[] | undefined, block: CanvasAgentBlock) {
    const next = blocks ? [...blocks] : [];
    const index = next.findIndex((item) => item.id === block.id);
    if (index < 0) next.push(block);
    else next[index] = block;
    return orderedRunBlocks(next, block.runId);
}

export function projectRunSnapshot(message: CanvasAssistantMessage, snapshot: AgentRunSnapshot): CanvasAssistantMessage {
    if (message.role !== "assistant" || (message.runId && message.runId !== snapshot.id) || snapshot.eventId < (message.eventId ?? 0)) return message;
    const blocks = orderedRunBlocks([...(message.blocks || []), ...snapshot.blocks], snapshot.id);
    if (snapshot.error && !blocks.some((block) => block.kind === "error")) {
        blocks.push({ id: `${snapshot.id}:snapshot-error`, runId: snapshot.id, order: Math.max(0, ...blocks.map((block) => block.order)) + 1, kind: "error", status: "error", title: "执行失败", text: snapshot.error });
    }
    return {
        ...message,
        runId: snapshot.id,
        eventId: snapshot.eventId,
        recovery: snapshot.recovery || (snapshot.status === "error" || snapshot.status === "interrupted" ? message.recovery : undefined),
        blocks,
        plan: snapshot.plan,
        text: snapshot.text || message.text,
        status: snapshot.status,
        activity: snapshot.activity,
    };
}

export function runHasPendingMedia(snapshot: Pick<AgentRunSnapshot, "blocks" | "plan">) {
    return snapshot.blocks.some((block) => (block.media?.pending ?? 0) > 0) || snapshot.plan.some((item) => Boolean(item.taskIds?.length) && (item.status === "running" || item.status === "waiting" || item.status === "pending"));
}

export function appendRequestError(message: CanvasAssistantMessage, text: string): CanvasAssistantMessage {
    const runId = message.runId || `request:${message.id}`;
    const block: CanvasAgentBlock = { id: `client:${message.id}:error`, runId, order: Math.max(0, ...(message.blocks || []).map((item) => item.order)) + 1, kind: "error", status: "error", text };
    return { ...message, blocks: upsertRunBlock(message.blocks, block), status: "error", activity: undefined };
}

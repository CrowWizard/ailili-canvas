import type { AiConfig } from "@/stores/use-config-store";
import type { CanvasNodeData } from "../types";

export class CanvasGenerationStoppedError extends Error {
    constructor() { super("已停止等待，尚未提交的生成请求不会继续发送"); this.name = "CanvasGenerationStoppedError"; }
}

export function canvasGenerationCurrent(node: CanvasNodeData | undefined, startedAt: number) {
    return Boolean(node && !node.metadata?.generationStoppedAt && (!node.metadata?.startedAt || node.metadata.startedAt === startedAt));
}

export function stoppedCanvasGenerationLog(node: CanvasNodeData, config: AiConfig, projectId: string, stoppedAt: number, stoppedBeforeSubmit: boolean) {
    const meta = node.metadata || {};
    const video = node.type === "video";
    const taskId = video ? meta.videoTaskId || meta.videoTaskVideoId : meta.imageTaskId;
    const createdAt = meta.startedAt || stoppedAt;
    return {
        id: `canvas-stop:${taskId || node.id}:${createdAt}`,
        createdAt, title: node.title, prompt: meta.prompt || "", model: meta.model || config.model,
        config: Object.fromEntries(["channelMode", "model", "imageModel", "videoModel", "activeChannelId", "imageChannelId", "videoChannelId", "quality", "size", "count", "apiMode", "videoSeconds", "vquality", "videoMode", "videoGenerateAudio", "videoNegativePrompt"].map((key) => [key, key === "count" ? "1" : config[key as keyof AiConfig]])),
        references: (meta.references || []).map((dataUrl, index) => ({ id: `${node.id}:ref:${index}`, name: `参考图 ${index + 1}`, type: "image/png", dataUrl })), categoryIds: [], durationMs: Math.max(0, stoppedAt - createdAt),
        status: "生成中", stoppedAt, stoppedBeforeSubmit,
        taskNotice: stoppedBeforeSubmit ? "已停止，尚未提交生成请求" : "已停止等待；已提交任务继续生成，费用按实际生成结算",
        task: stoppedBeforeSubmit || !taskId ? undefined : { id: taskId, task_id: video ? taskId : undefined, model: meta.model || config.model, status: "processing", progress: meta.progress || 0, created_at: new Date(createdAt).toISOString() },
        images: [], thumbnails: [], errors: [], errorDetails: [], successCount: 0, failCount: 0, imageCount: 0,
        size: meta.size || config.size, quality: meta.quality || config.quality,
        canvasProjectId: projectId, canvasNodeId: node.id,
    };
}

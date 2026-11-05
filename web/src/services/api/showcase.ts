import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import { apiDelete, apiGet, apiPost, compactApiParams } from "@/services/api/request";
import { invalidateHistoryCache } from "./history-cache";
import { publishBusinessChange } from "@/services/business-events";

export type ShowcaseType = "canvas" | "image" | "video";

export type ShowcaseWork = {
    price: number;
    clonedProjectId?: string;
    clonedLogId?: string;
    id: string;
    ownerUserId: string;
    authorName: string;
    title: string;
    description: string;
    type: ShowcaseType;
    coverUrl: string;
    mediaUrl: string;
    createdAt: string;
    updatedAt: string;
};

export type ShowcaseDetail = ShowcaseWork & { project: CanvasProject };
export type ShowcaseList = { items: ShowcaseWork[]; total: number };
export type PublishShowcaseInput = {
    price: number;
    title: string;
    description: string;
    type: ShowcaseType;
    projectId?: string;
    objectId?: string;
    coverObjectId?: string;
    width?: number;
    height?: number;
};

export function listShowcase({ type = "", keyword = "", page = 1, pageSize = 12 }: { type?: ShowcaseType | ""; keyword?: string; page?: number; pageSize?: number } = {}, token?: string) {
    return apiGet<ShowcaseList>("/api/showcase", compactApiParams({ type, keyword, page, pageSize }), token);
}

export function getShowcase(id: string, token?: string) {
    return apiGet<ShowcaseDetail>(`/api/showcase/${encodeURIComponent(id)}`, undefined, token);
}

export function showcaseCloneLabel(work: ShowcaseWork, userId?: string) {
    if (work.clonedProjectId) return "打开已克隆画布";
    if (work.clonedLogId) return work.type === "image" ? "打开已克隆图片" : "打开已克隆视频";
    return `克隆 · ${work.price === 0 || work.ownerUserId === userId ? "免费" : `${work.price} 算力点`}`;
}

export function publishShowcase(input: PublishShowcaseInput, token: string) {
    return apiPost<ShowcaseDetail>("/api/showcase", input, token);
}

export function showcaseCloneDestination(type: ShowcaseType, id: string) {
    return `/${type}?id=${encodeURIComponent(id)}`;
}

export async function cloneShowcase(work: ShowcaseWork, token: string) {
    const result = await apiPost<CanvasProject | { id: string }>(`/api/showcase/${encodeURIComponent(work.id)}/clone`, {}, token);
    if (work.type !== "canvas") {
        await invalidateHistoryCache(work.type === "image" ? "images" : "videos", token);
        publishBusinessChange(work.type === "image" ? "image-history" : "video-history");
    }
    return result;
}

export function deleteShowcase(id: string, token: string) {
    return apiDelete<boolean>(`/api/showcase/${encodeURIComponent(id)}`, token);
}

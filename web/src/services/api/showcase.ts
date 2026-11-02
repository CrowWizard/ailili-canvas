import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import { apiDelete, apiGet, apiPost, compactApiParams } from "@/services/api/request";

export type ShowcaseType = "canvas" | "image" | "video";

export type ShowcaseWork = {
    price: number;
    clonedProjectId?: string;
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
    return `克隆 · ${work.price === 0 || work.ownerUserId === userId ? "免费" : `${work.price} 点券`}`;
}

export function publishShowcase(input: PublishShowcaseInput, token: string) {
    return apiPost<ShowcaseDetail>("/api/showcase", input, token);
}

export function cloneShowcase(id: string, token: string) {
    return apiPost<CanvasProject>(`/api/showcase/${encodeURIComponent(id)}/clone`, {}, token);
}

export function deleteShowcase(id: string, token: string) {
    return apiDelete<boolean>(`/api/showcase/${encodeURIComponent(id)}`, token);
}

import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import { apiDelete, apiGet, apiPost, compactApiParams } from "@/services/api/request";

export type ShowcaseType = "canvas" | "image" | "video";

export type ShowcaseWork = {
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
    title: string;
    description: string;
    type: ShowcaseType;
    projectId?: string;
    objectId?: string;
    coverObjectId?: string;
    width?: number;
    height?: number;
};

export function listShowcase({ type = "", keyword = "", page = 1, pageSize = 12 }: { type?: ShowcaseType | ""; keyword?: string; page?: number; pageSize?: number } = {}) {
    return apiGet<ShowcaseList>("/api/showcase", compactApiParams({ type, keyword, page, pageSize }));
}

export function getShowcase(id: string) {
    return apiGet<ShowcaseDetail>(`/api/showcase/${encodeURIComponent(id)}`);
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

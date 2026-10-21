import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import type { CanvasMetadataPatch, CanvasWorkspacePatch } from "@/app/(user)/canvas/utils/canvas-project-state";
import { apiGet, apiPost, ApiRequestError } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";
import { stableStorageMedia } from "@/lib/storage-media";

export type CanvasFlowVersion = {
    flowId: string;
    revision: number;
    data: { nodes: unknown[]; connections: unknown[]; config?: Record<string, unknown> };
    createdBy: string;
    changeType: string;
    createdAt: string;
};

export async function listCanvasProjects(token: string) {
    return stableStorageMedia(await apiGet<CanvasProject[]>("/api/v1/canvas/projects", undefined, token));
}

export type CanvasProjectRevision = { id: string; flowRevision: number; metadataRevision: number; workspaceRevision: number };

export function listCanvasProjectRevisions(token: string) {
    return apiGet<CanvasProjectRevision[]>("/api/v1/canvas/projects/revisions", undefined, token);
}

export async function getCanvasProject(token: string, id: string): Promise<CanvasProject | null> {
    try {
        return stableStorageMedia(await apiGet<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(id)}`, undefined, token));
    } catch (error) {
        if (error instanceof ApiRequestError && error.status === 404) return null;
        throw error;
    }
}

export async function saveCanvasProject(token: string, project: CanvasProject, options: { changeType?: string } = {}) {
    return apiPost<CanvasProject>(
        "/api/v1/canvas/projects",
        { data: stableStorageMedia(project), flowRevision: project.flowRevision ?? 0, ...options },
        token,
    );
}

export async function saveCanvasMetadata(token: string, projectId: string, metadataRevision: number, patch: CanvasMetadataPatch) {
    return apiPost<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/metadata`, { metadataRevision, ...stableStorageMedia(patch) }, token);
}

export async function saveCanvasWorkspace(token: string, projectId: string, patch: CanvasWorkspacePatch) {
    return apiPost<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/workspace`, stableStorageMedia(patch), token);
}

export async function listCanvasFlowVersions(token: string, projectId: string) {
    return apiGet<CanvasFlowVersion[]>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/flow/versions`, undefined, token);
}

export async function getCanvasFlowVersion(token: string, projectId: string, revision: number) {
    return apiGet<CanvasFlowVersion>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/flow/versions/${revision}`, undefined, token);
}

export async function restoreCanvasFlow(token: string, projectId: string, revision: number, expectedRevision: number) {
    return apiPost<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/flow/restore`, { revision, expectedRevision }, token);
}

export async function deleteCanvasTasks(sourceId: string, nodeIds: string[] = []) {
    const token = useUserStore.getState().token;
    const source = sourceId.trim();
    if (!token || !source) return;
    return apiPost<{ deleted: boolean }>(
        "/api/v1/canvas/tasks/delete",
        { source_id: source, node_ids: Array.from(new Set(nodeIds.map((id) => id.trim()).filter(Boolean))) },
        token,
    );
}

export async function deleteCanvasProjects(ids: string[]) {
    const token = useUserStore.getState().token;
    const projectIds = Array.from(new Set(ids.map((id) => id.trim()).filter(Boolean)));
    if (!token || !projectIds.length) return;
    return apiPost<{ deleted: boolean }>("/api/v1/canvas/projects/delete", { ids: projectIds }, token);
}

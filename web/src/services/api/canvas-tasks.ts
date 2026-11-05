import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import type { CanvasMetadataPatch, CanvasWorkspacePatch } from "@/app/(user)/canvas/utils/canvas-project-state";
import { apiGet, apiPost, ApiRequestError } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";
import { assertGenerationSession } from "@/services/api/generation-task";
import { stableStorageMedia } from "@/lib/storage-media";
import { canvasGraphChange, canvasGraphView } from "@/app/(user)/canvas/utils/canvas-graph-state";
import { applyCanvasWorkspace } from "@/app/(user)/canvas/utils/canvas-project-state";
import type { CanvasGraphNode, CanvasGraphEdge } from "@/app/(user)/canvas/utils/canvas-graph-state";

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

export type CanvasProjectRevision = { id: string; flowRevision: number; metadataRevision: number; workspaceRevision: number; runtimeRevision?: number };

export async function getCanvasProjectRevision(token: string, id: string): Promise<CanvasProjectRevision | null> {
    try {
        return await apiGet<CanvasProjectRevision>(`/api/v1/canvas/projects/${encodeURIComponent(id)}/revision`, undefined, token);
    } catch (error) {
        if (error instanceof ApiRequestError && error.status === 404) return null;
        throw error;
    }
}

export async function getCanvasProject(token: string, id: string): Promise<CanvasProject | null> {
    try {
        return stableStorageMedia(await apiGet<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(id)}`, undefined, token));
    } catch (error) {
        if (error instanceof ApiRequestError && error.status === 404) return null;
        throw error;
    }
}

export async function saveCanvasProject(token: string, project: CanvasProject,
    options: { changeType?: string; before?: CanvasProject; create?: boolean } = {}) {
    if (project.graphVersion === 1) {
        if (options.create) {
            if (options.before || project.flowRevision || project.runtimeRevision ||
                project.metadataRevision || project.workspaceRevision || project.graphState?.edges.length ||
                project.graphState?.nodes.length || project.graphState?.attempts.length ||
                project.graphState?.outputs.length) throw new Error("关系画布创建不能继承已确认状态");
            const before = { ...project, nodes: [], connections: [], flowRevision: 0 };
            const change = canvasGraphChange(before, stableStorageMedia(project));
            change.configJson = JSON.stringify({ ...JSON.parse(project.graphState?.configJson || "{}"),
                agentConfig: project.agentConfig });
            const saved = await apiPost<{ data: CanvasProject }>("/api/v1/canvas/graphs", {
                projectId: project.id, title: project.title, change, view: canvasGraphView(project),
                metadata: { cover: project.cover, autoTitlePending: project.autoTitlePending },
            }, token);
            return stableStorageMedia(saved.data);
        }
        if (!options.before?.graphState) throw new Error("缺少已确认的关系画布，请重新加载后再保存");
        const saved = await apiPost<{ data: CanvasProject }>(
            `/api/v1/canvas/projects/${encodeURIComponent(project.id)}/graph`,
            canvasGraphChange(options.before, stableStorageMedia(project)), token,
        );
        return stableStorageMedia(saved.data);
    }
    return apiPost<CanvasProject>(
        "/api/v1/canvas/projects",
        { data: stableStorageMedia(project), flowRevision: project.flowRevision ?? 0, changeType: options.changeType },
        token,
    );
}

export async function saveCanvasMetadata(token: string, projectId: string, metadataRevision: number, patch: CanvasMetadataPatch) {
    return apiPost<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/metadata`, { metadataRevision, ...stableStorageMedia(patch) }, token);
}

export async function saveCanvasWorkspace(token: string, projectId: string, patch: CanvasWorkspacePatch, before?: CanvasProject) {
    if (before?.graphVersion === 1) {
        if (patch.nodeLayouts && Object.keys(patch.nodeLayouts).length) {
            throw new Error("关系节点布局必须通过节点增量接口保存");
        }
        const { nodeRuntime: _runtime, nodeLayouts: _layouts, ...viewPatch } = patch;
        if (!Object.keys(viewPatch).length) return before;
        await apiPost(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/graph/view`, {
            expectedRevision: before.workspaceRevision ?? 0,
            view: canvasGraphView(applyCanvasWorkspace(before, viewPatch)),
        }, token);
        const snapshot = await getCanvasProject(token, projectId);
        if (!snapshot) throw new Error("画布已删除，请保留草稿");
        return snapshot;
    }
    return apiPost<CanvasProject>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/workspace`, stableStorageMedia(patch), token);
}

type CanvasGraphRevision = { projectId: string; revision: number; configJson: string;
    createdBy: string; changeType: string; createdAt: string };
type CanvasGraphRevisionSnapshot = { Revision: CanvasGraphRevision;
    Nodes: (Omit<CanvasGraphNode, "id"> & { nodeId: string })[];
    Edges: (Omit<CanvasGraphEdge, "id"> & { edgeId: string })[] };

function canvasGraphHistory(snapshot: CanvasGraphRevisionSnapshot): CanvasFlowVersion {
    const revision = snapshot.Revision;
    return { flowId: revision.projectId, revision: revision.revision, createdBy: revision.createdBy,
        changeType: revision.changeType, createdAt: revision.createdAt, data: {
            nodes: snapshot.Nodes.map((node) => {
                const content = JSON.parse(node.contentJson);
                return { ...content, id: node.nodeId, type: node.nodeType, title: node.title,
                    position: { x: node.positionX, y: node.positionY }, width: node.width, height: node.height,
                    metadata: { ...content.metadata, ...JSON.parse(node.layoutJson || "{}") } };
            }),
            connections: snapshot.Edges.map((edge) => ({ id: edge.edgeId, fromNodeId: edge.fromNodeId,
                toNodeId: edge.toNodeId, edgeType: edge.edgeType, configJson: edge.configJson })),
            config: JSON.parse(revision.configJson || "{}"),
        } };
}

export async function listCanvasFlowVersions(token: string, projectId: string, graphVersion = 0) {
    if (graphVersion === 1) {
        const session = { ...useUserStore.getState(), token };
        assertGenerationSession(session);
        const revisions = await apiGet<CanvasGraphRevision[]>(
            `/api/v1/canvas/projects/${encodeURIComponent(projectId)}/graph/revisions`, undefined, token);
        const versions: CanvasFlowVersion[] = [];
        for (let offset = 0; offset < revisions.length; offset += 4) {
            assertGenerationSession(session);
            versions.push(...await Promise.all(revisions.slice(offset, offset + 4)
                .map((revision) => getCanvasFlowVersion(token, projectId, revision.revision, 1))));
        }
        assertGenerationSession(session);
        return versions;
    }
    return apiGet<CanvasFlowVersion[]>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/flow/versions`, undefined, token);
}

export async function getCanvasFlowVersion(token: string, projectId: string, revision: number, graphVersion = 0) {
    if (graphVersion === 1) return canvasGraphHistory(await apiGet<CanvasGraphRevisionSnapshot>(
        `/api/v1/canvas/projects/${encodeURIComponent(projectId)}/graph/revisions/${revision}`, undefined, token));
    return apiGet<CanvasFlowVersion>(`/api/v1/canvas/projects/${encodeURIComponent(projectId)}/flow/versions/${revision}`, undefined, token);
}

export async function restoreCanvasFlow(token: string, projectId: string, revision: number, expectedRevision: number, graphVersion = 0) {
    if (graphVersion === 1) {
        const saved = await apiPost<{ data: CanvasProject }>(
            `/api/v1/canvas/projects/${encodeURIComponent(projectId)}/graph/restore`, { revision, expectedRevision }, token);
        return stableStorageMedia(saved.data);
    }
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

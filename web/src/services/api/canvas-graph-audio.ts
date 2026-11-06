import type { CanvasGraphAttempt, CanvasGraphOutput } from "@/app/(user)/canvas/utils/canvas-graph-state";
import { ApiRequestError, authenticatedFetch } from "@/services/api/request";
import { assertGenerationSession, isGenerationRequestInterrupted, PendingGenerationTaskError } from "@/services/api/generation-task";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";
import { useUserStore } from "@/stores/use-user-store";
import { refreshUserCredits } from "@/services/refresh-user-credits";

type AudioSnapshot = { attempt: CanvasGraphAttempt; outputs: CanvasGraphOutput[] };
const terminal = new Set(["completed", "failed", "cancelled"]);

function graphPath(projectId: string, requestId?: string) {
    if (!projectId.trim() || requestId !== undefined && !requestId.trim()) throw new Error("缺少画布或任务 ID");
    const root = `/api/v1/canvas/projects/${encodeURIComponent(projectId)}/graph`;
    return requestId === undefined ? root : `${root}/attempts/${encodeURIComponent(requestId)}`;
}

function validateAttempt(attempt: CanvasGraphAttempt | undefined, requestId: string, kind: "audio" | "image" | "video") {
    if (!attempt || attempt.id !== requestId || attempt.kind !== kind ||
        !["queued", "processing", ...terminal].includes(attempt.status)) {
        throw new Error("音频任务响应无效，请查询原任务，勿重新提交");
    }
    return attempt;
}

async function graphRequest<T>(url: string, method: "GET" | "POST", timeout: number, body?: unknown): Promise<T> {
    const session = useUserStore.getState();
    const token = session.requireLogin();
    const response = await authenticatedFetch(url, {
        method, headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
        ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    }, timeout);
    assertGenerationSession(session);
    if (response.status === 401 || response.status === 403) {
        throw new ApiRequestError("认证失效或无权访问音频任务", response.status, response.status, null);
    }
    const payload = await response.json() as { code: number; data: T; msg?: string };
    assertGenerationSession(session);
    if (!response.ok || payload?.code !== 0) {
        throw new ApiRequestError(payload?.msg || "音频任务请求失败", response.status, payload?.code, payload?.data);
    }
    return payload.data;
}

export async function startCanvasGraphAudio(projectId: string, nodeId: string, requestId: string, request: unknown) {
    return startCanvasGraphMedia(projectId, nodeId, requestId, request, "audio");
}

export async function startCanvasGraphImage(projectId: string, nodeId: string, requestId: string,
    endpoint: string, request: unknown) {
    return startCanvasGraphMedia(projectId, nodeId, requestId, request, "image", endpoint);
}

export async function startCanvasGraphVideo(projectId: string, nodeId: string, requestId: string, request: unknown) {
    return startCanvasGraphMedia(projectId, nodeId, requestId, request, "video");
}

async function startCanvasGraphMedia(projectId: string, nodeId: string, requestId: string,
    request: unknown, kind: "audio" | "image" | "video", endpoint?: string) {
    graphPath(projectId, requestId);
    if (!nodeId.trim() || !request || typeof request !== "object" || Array.isArray(request)) {
        throw new Error("音频生成参数无效");
    }
    const session = useUserStore.getState();
    try {
        const attempt = validateAttempt(await graphRequest<CanvasGraphAttempt>(
            `${graphPath(projectId)}/${kind}`, "POST", REQUEST_TIMEOUT_MS.submit,
            { nodeId, requestId, request, ...(endpoint === undefined ? {} : { endpoint }) },
        ), requestId, kind);
        if (attempt.nodeId !== nodeId) throw new Error("音频任务节点不匹配");
        assertGenerationSession(session);
        void refreshUserCredits();
        return attempt;
    } catch (error) {
        assertGenerationSession(session);
        if (isGenerationRequestInterrupted(error)) throw error;
        if (error instanceof ApiRequestError && (error.status < 400 ||
            error.status < 500 && error.status !== 408)) throw error;
        // 受理结果未知时只核对原 ID，绝不通过再次 POST 恢复。
        void refreshUserCredits();
        try {
            const snapshot = await getCanvasGraphMedia(projectId, requestId, kind);
            assertGenerationSession(session);
            if (snapshot.attempt.nodeId !== nodeId) throw new Error("音频任务节点不匹配");
            return snapshot.attempt;
        } catch (readError) {
            assertGenerationSession(session);
            if (isGenerationRequestInterrupted(readError)) throw readError;
            throw new PendingGenerationTaskError(requestId);
        }
    }
}

export async function getCanvasGraphAudio(projectId: string, requestId: string): Promise<AudioSnapshot> {
    return getCanvasGraphMedia(projectId, requestId, "audio");
}

export async function getCanvasGraphImage(projectId: string, requestId: string): Promise<AudioSnapshot> {
    return getCanvasGraphMedia(projectId, requestId, "image");
}

export async function getCanvasGraphVideo(projectId: string, requestId: string): Promise<AudioSnapshot> {
    return getCanvasGraphMedia(projectId, requestId, "video");
}

async function getCanvasGraphMedia(projectId: string, requestId: string, kind: "audio" | "image" | "video"): Promise<AudioSnapshot> {
    const snapshot = await graphRequest<AudioSnapshot>(graphPath(projectId, requestId), "GET", REQUEST_TIMEOUT_MS.read);
    validateAttempt(snapshot?.attempt, requestId, kind);
    if (!Array.isArray(snapshot.outputs)) throw new Error("音频输出响应无效");
    if (terminal.has(snapshot.attempt.status)) {
        void refreshUserCredits({ id: `${kind}:${requestId}`, status: snapshot.attempt.status });
    }
    return snapshot;
}

export async function stopCanvasGraphAudio(projectId: string, requestId: string) {
    const response = await graphRequest<{ cancelRequested: boolean }>(
        `${graphPath(projectId, requestId)}/stop`, "POST", REQUEST_TIMEOUT_MS.write, {},
    );
    if (!response?.cancelRequested) throw new Error("取消意图尚未确认，请查询原任务");
}

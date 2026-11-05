import type { CanvasAgentBlock, CanvasAgentConfig, CanvasAgentPlanItem, CanvasAgentRecovery, CanvasAgentState, CanvasAssistantReference, CanvasAssistantSession } from "@/app/(user)/canvas/types";
import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import type { AiConfig } from "@/stores/use-config-store";
import { authenticatedFetch } from "@/services/api/request";
import { syncUserSession, useUserStore } from "@/stores/use-user-store";
import { assertGenerationSession } from "@/services/api/generation-task";
import { refreshUserCredits } from "@/services/refresh-user-credits";
import { stableStorageMedia } from "@/lib/storage-media";

const AGENT_BASE_PATH = "/api/canvas/agent";

type ApiEnvelope<T> = { code: number; data: T; msg?: string };

export type CanvasAgentSession = CanvasAssistantSession;

export type AgentRunStatus = "running" | "waiting" | "success" | "error" | "cancelled" | "interrupted";

export type AgentRunApproval = { token: string; title: string; nodeId?: string };

export type AgentRunSnapshot = {
	 id: string;
	 sessionId: string;
	 status: AgentRunStatus;
	 text: string;
	 activity?: string;
	 error?: string;
	 recovery?: CanvasAgentRecovery;
	 project?: CanvasProject;
	 state?: CanvasAgentState;
	 approval?: AgentRunApproval;
	 eventId: number;
	 blocks: CanvasAgentBlock[];
	 plan: CanvasAgentPlanItem[];
 };

export type AgentEvent =
    | { id: number; kind: "snapshot" | "done"; data: AgentRunSnapshot }
    | { id: number; kind: "block"; data: { runId: string; block: CanvasAgentBlock } }
    | { id: number; kind: "plan"; data: { runId: string; plan: CanvasAgentPlanItem[] } }
    | { id: number; kind: "status"; data: { status: AgentRunStatus; activity?: string; recovery?: CanvasAgentRecovery } }
    | { id: number; kind: "canvas"; data: { project?: CanvasProject; state?: CanvasAgentState } }
    | { id: number; kind: "approval"; data: AgentRunApproval };

export type AgentRunRequest = {
    prompt: string;
    local: boolean;
    resumeRunId?: string;
    references?: CanvasAssistantReference[];
    skillIds?: string[];
    selectedNodeIds?: string[];
    project: CanvasProject;
    revision?: number;
    state?: CanvasAgentState;
    config?: Partial<Omit<AiConfig, "channelMode">> & CanvasAgentConfig & { channelMode: "remote" | "local" };
};

type AgentAuth = { token?: string };

function authHeaders(auth: AgentAuth = {}) {
    return {
        Accept: "application/json",
        ...(auth.token ? { Authorization: `Bearer ${auth.token}` } : {}),
    };
}

async function readResponse<T>(response: Response): Promise<T> {
    let payload: ApiEnvelope<T> | null = null;
    try {
        payload = (await response.json()) as ApiEnvelope<T>;
    } catch {
        throw new Error(response.status === 404 ? "接口不存在，请确认后端服务已启动" : "接口返回异常，请稍后重试");
    }
    if (!response.ok || !payload || payload.code !== 0) throw new CanvasAgentApiError(payload?.msg || "Agent 请求失败", response.status, payload?.code, payload?.data);
    return payload.data;
}

export class CanvasAgentApiError extends Error {
    constructor(message: string, public readonly status: number, public readonly code?: number, public readonly data?: unknown) {
        super(message);
        this.name = "CanvasAgentApiError";
    }
}

async function request<T>(path: string, init: RequestInit, auth?: AgentAuth) {
    syncUserSession();
    const session = useUserStore.getState();
    const response = await authenticatedFetch(`${AGENT_BASE_PATH}${path}`, {
        ...init,
        headers: { ...authHeaders(auth), ...(init.body ? { "Content-Type": "application/json" } : {}), ...(init.headers || {}) },
    });
    const result = await readResponse<T>(response);
    assertGenerationSession(session);
    return result;
}

export async function listCanvasAgentSessions(projectId: string, local: boolean, auth: AgentAuth = {}) {
    const params = new URLSearchParams({ projectId, local: String(local) });
    return request<CanvasAgentSession[]>(`/sessions?${params}`, { method: "GET" }, auth);
}

export async function createCanvasAgentSession(projectId: string, local: boolean, title?: string, auth: AgentAuth = {}) {
    return request<CanvasAgentSession>("/sessions", { method: "POST", body: JSON.stringify({ projectId, local, ...(title ? { title } : {}) }) }, auth);
}

export async function renameCanvasAgentSession(sessionId: string, title: string, auth: AgentAuth = {}) {
    return request<CanvasAgentSession>(`/sessions/${encodeURIComponent(sessionId)}`, { method: "PATCH", body: JSON.stringify({ title }) }, auth);
}

export async function deleteCanvasAgentSession(sessionId: string, auth: AgentAuth = {}) {
    return request<boolean>(`/sessions/${encodeURIComponent(sessionId)}`, { method: "DELETE" }, auth);
}

export async function startCanvasAgentRun(sessionId: string, body: AgentRunRequest, auth: AgentAuth = {}) {
    const snapshot = await request<AgentRunSnapshot>(`/sessions/${encodeURIComponent(sessionId)}/runs`, { method: "POST", body: JSON.stringify(stableStorageMedia(body)) }, auth);
    void refreshUserCredits();
    return snapshot;
}

export async function getCanvasAgentRun(runId: string, auth: AgentAuth = {}) {
    const snapshot = await request<AgentRunSnapshot>(`/runs/${encodeURIComponent(runId)}`, { method: "GET" }, auth);
    void refreshUserCredits({ id: `agent:${runId}`, status: snapshot.status });
    return snapshot;
}

export async function cancelCanvasAgentRun(runId: string, auth: AgentAuth = {}) {
    return request<AgentRunSnapshot>(`/runs/${encodeURIComponent(runId)}/cancel`, { method: "POST", body: "{}" }, auth);
}

export async function approveCanvasAgentRun(runId: string, token: string, approved: boolean, auth: AgentAuth = {}) {
    return request<AgentRunSnapshot>(`/runs/${encodeURIComponent(runId)}/approval`, { method: "POST", body: JSON.stringify({ token, approved }) }, auth);
}

function parseSseBlock(block: string): AgentEvent | null {
    let dataText = "";
    for (const line of block.split("\n")) {
        if (line.startsWith("data:")) dataText += line.slice(5).trimStart();
    }
    if (!dataText) return null;
    try {
        const parsed = JSON.parse(dataText) as Record<string, unknown>;
        if (typeof parsed.kind !== "string" || parsed.data === undefined || !Number.isSafeInteger(parsed.id) || Number(parsed.id) < 0) return null;
        return { id: Number(parsed.id), kind: parsed.kind as AgentEvent["kind"], data: parsed.data } as AgentEvent;
    } catch {
        return null;
    }
}

export async function subscribeCanvasAgentRunEvents(runId: string, options: { after?: number; signal?: AbortSignal; auth?: AgentAuth; onEvent: (event: AgentEvent) => void }) {
    syncUserSession();
    const session = useUserStore.getState();
    const receive = (event: AgentEvent) => {
        syncUserSession();
        assertGenerationSession(session);
        if (event.kind === "snapshot" || event.kind === "done" || event.kind === "status") {
            void refreshUserCredits({ id: `agent:${runId}`, status: event.data.status });
        }
        options.onEvent(event);
    };
    const params = new URLSearchParams();
    if (options.after !== undefined) params.set("after", String(options.after));
    const response = await authenticatedFetch(`${AGENT_BASE_PATH}/runs/${encodeURIComponent(runId)}/events${params.size ? `?${params}` : ""}`, {
        method: "GET",
        signal: options.signal,
        headers: { ...authHeaders(options.auth), Accept: "text/event-stream", ...(options.after !== undefined ? { "Last-Event-ID": String(options.after) } : {}) },
    });
    if (!response.ok || !response.body) {
        let message = "Agent 事件连接失败";
        try {
            const payload = (await response.json()) as ApiEnvelope<unknown>;
            message = payload.msg || message;
        } catch {
            // Keep the user-facing fallback above for non-JSON network errors.
        }
        throw new CanvasAgentApiError(message, response.status);
    }

    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    try {
        while (true) {
            const chunk = await reader.read();
            if (chunk.done) break;
            buffer += decoder.decode(chunk.value, { stream: true }).replace(/\r\n/g, "\n");
            let separator = buffer.indexOf("\n\n");
            while (separator >= 0) {
                const event = parseSseBlock(buffer.slice(0, separator));
                buffer = buffer.slice(separator + 2);
                if (event) receive(event);
                separator = buffer.indexOf("\n\n");
            }
        }
        buffer += decoder.decode();
        const event = parseSseBlock(buffer.trim());
        if (event) receive(event);
    } finally {
        reader.releaseLock();
    }
}

export function isTerminalAgentRunStatus(status: AgentRunStatus) {
    return status === "success" || status === "error" || status === "cancelled" || status === "interrupted";
}



import { LoginRequiredError, StaleSessionError } from "@/lib/auth-required";
import { useUserStore } from "@/stores/use-user-store";

export type GenerationRequestSession = { token: string; sessionId: string; sessionVersion: number };

export function assertGenerationSession(session: GenerationRequestSession) {
    const current = useUserStore.getState();
    if (current.token !== session.token || current.sessionId !== session.sessionId || current.sessionVersion !== session.sessionVersion) throw new StaleSessionError();
}

export class PendingGenerationTaskError extends Error {
    readonly taskId: string;

    constructor(taskId: string, message?: string) {
        super(message || `提交请求超时，暂时无法确认服务端是否已受理。已保留任务 ID ${taskId}，将继续查询，请勿重复提交。`);
        this.name = "PendingGenerationTaskError";
        this.taskId = taskId;
    }
}

export function isGenerationRequestInterrupted(error: unknown, deadline?: AbortSignal): boolean {
    if (error instanceof LoginRequiredError || error instanceof StaleSessionError) return true;
    if (!error || typeof error !== "object") return false;
    const value = error as { status?: number; response?: { status?: number }; name?: string; code?: string };
    const status = value.response?.status ?? value.status;
    if (status === 401 || status === 403) return true;
    return !deadline?.aborted && (value.name === "AbortError" || value.name === "CanceledError" || value.code === "ERR_CANCELED");
}

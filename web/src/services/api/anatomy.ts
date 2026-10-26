import { nanoid } from "nanoid";
import { apiGet, apiPost, authenticatedFetch } from "./request";

export type AnatomyExample = "dial-indicator" | "desk-computer";
export type AnatomyProject = {
    id: string;
    title: string;
    prompt: string;
    svg: string;
    html?: string;
    report?: string;
    example?: AnatomyExample;
    createdAt: string;
    updatedAt: string;
};
export type AnatomySummary = Pick<AnatomyProject, "id" | "title" | "example" | "createdAt" | "updatedAt">;
export const listAnatomyProjects = () => apiGet<AnatomySummary[]>("/api/v1/anatomy/projects");
export const getAnatomyProject = (id: string) => apiGet<AnatomyProject>(`/api/v1/anatomy/projects/${encodeURIComponent(id)}`);
export const saveAnatomyProject = (project: Omit<AnatomyProject, "createdAt" | "updatedAt">) => apiPost<AnatomyProject>("/api/v1/anatomy/projects", project, undefined, { timeout: 30_000 });

export type AnatomyProgress = {
	phase: string;
	status: string;
	message: string;
	round?: number;
	roundTotal?: number;
	entityIndex?: number;
	entityTotal?: number;
	entityId?: string;
	entityName?: string;
	tool?: string;
	resource?: string;
	checkpointId?: string;
};
export type AnatomyGenerationResult = { title: string; svg: string; html?: string; report?: string[]; checkpointId?: string };
export type AnatomyCheckpoint = { id: string; status: string; round: number; lastError?: string; createdAt: string; updatedAt: string };
export const getAnatomyCheckpoint = (id: string) => apiGet<AnatomyCheckpoint>(`/api/v1/anatomy/checkpoints/${encodeURIComponent(id)}`);
export type AnatomyGenerationEvent =
    | { kind: "progress"; data: AnatomyProgress }
    | { kind: "done"; data: AnatomyGenerationResult }
    | { kind: "error"; data: { message: string } };

export type AnatomyConversationMessage = { role: "user" | "assistant"; text: string };
export type AnatomyChatContext = {
    conversation: AnatomyConversationMessage[];
    currentArtifact?: Pick<AnatomyProject, "html" | "svg" | "example">;
    checkpointId?: string;
};

function parseAnatomyEvent(block: string): AnatomyGenerationEvent | null {
    const data = block.split("\n").filter((line) => line.startsWith("data:")).map((line) => line.slice(5).trimStart()).join("");
    if (!data) return null;
    try {
        const parsed = JSON.parse(data) as { kind?: string; data?: unknown };
        if (parsed.kind !== "progress" && parsed.kind !== "done" && parsed.kind !== "error") return null;
        return { kind: parsed.kind, data: parsed.data } as AnatomyGenerationEvent;
    } catch {
        return null;
    }
}

export async function generateAnatomyWithProgress(
    prompt: string,
    model: string,
    onEvent: (event: AnatomyGenerationEvent) => void,
    signal?: AbortSignal,
    context?: AnatomyChatContext,
): Promise<AnatomyGenerationResult> {
    const generationId = typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
        ? crypto.randomUUID()
        : nanoid();
    const response = await authenticatedFetch(
        "/api/v1/anatomy/generate/stream",
        {
            method: "POST",
            signal,
            headers: { Accept: "text/event-stream", "Content-Type": "application/json" },
            body: JSON.stringify({ prompt, model, generationId, channelMode: "remote", ...context }),
        },
        900_000,
    );
    if (!response.ok || !response.body) {
        let message = "生成事件连接失败";
        try {
            const payload = (await response.json()) as { msg?: string };
            message = payload.msg || message;
        } catch {
            // Keep the user-facing fallback for non-JSON network failures.
        }
        throw new Error(message);
    }
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let result: AnatomyGenerationResult | undefined;
    try {
        while (true) {
            const chunk = await reader.read();
            if (chunk.done) break;
            buffer += decoder.decode(chunk.value, { stream: true }).replace(/\r\n/g, "\n");
            let separator = buffer.indexOf("\n\n");
            while (separator >= 0) {
                const event = parseAnatomyEvent(buffer.slice(0, separator));
                buffer = buffer.slice(separator + 2);
                if (event) {
                    onEvent(event);
                    if (event.kind === "error") throw new Error(event.data.message || "图解制作失败");
                    if (event.kind === "done") result = event.data;
                }
                separator = buffer.indexOf("\n\n");
            }
        }
        buffer += decoder.decode();
        const event = parseAnatomyEvent(buffer.trim());
        if (event) {
            onEvent(event);
            if (event.kind === "error") throw new Error(event.data.message || "图解制作失败");
            if (event.kind === "done") result = event.data;
        }
    } finally {
        reader.releaseLock();
    }
    if (!result) throw new Error("生成连接提前结束，未收到完成结果");
    return result;
}

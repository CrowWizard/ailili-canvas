import { StaleSessionError } from "@/lib/auth-required";
import { PendingGenerationTaskError } from "@/services/api/generation-task";

type Submission = {
    projectId: string; sourceId: string; nodeId: string; requestId: string; isCurrent: () => boolean;
};
type Attempt = { id: string; status: string };
type Entry = Submission & { phase: "submitting" | "unconfirmed" | "accepted" };
const terminal = new Set(["completed", "failed", "cancelled"]);

// 此处只跟踪浏览器请求，不冒充已确认的节点或任务状态，也不重放提交。
export class CanvasGraphAudioSubmissions {
    private entries = new Map<string, Entry>();

    constructor(private actions: {
        read: (projectId: string, requestId: string) => Promise<{ attempt: Attempt }>;
        refresh: () => Promise<unknown>;
        onChange?: () => void;
    }) {}

    get(nodeId: string) {
        return [...this.entries.values()].find((entry) => entry.nodeId === nodeId || entry.sourceId === nodeId);
    }

    has(nodeId: string) { return Boolean(this.get(nodeId)); }

    list() { return [...this.entries.values()]; }

    private release(entry: Entry) {
        if (this.entries.get(entry.requestId) !== entry) return;
        this.entries.delete(entry.requestId);
        this.actions.onChange?.();
    }

    async submit(input: Submission, send: () => Promise<Attempt>, sharedSource = false) {
        const existing = sharedSource ? this.entries.get(input.requestId) ||
            this.list().find((entry) => entry.nodeId === input.nodeId) : this.get(input.sourceId) || this.get(input.nodeId);
        if (existing?.phase === "submitting") return;
        if (existing) throw new PendingGenerationTaskError(existing.requestId);
        if (!input.isCurrent()) throw new StaleSessionError();
        const entry: Entry = { ...input, phase: "submitting" };
        this.entries.set(input.requestId, entry);
        this.actions.onChange?.();
        let accepted = false;
        try {
            await send();
            accepted = true;
            if (!input.isCurrent()) throw new StaleSessionError();
            entry.phase = "accepted";
            await this.actions.refresh();
        } catch (error) {
            if (accepted || error instanceof PendingGenerationTaskError) entry.phase = "unconfirmed";
            else this.release(entry);
            throw error;
        } finally {
            if (input.isCurrent()) this.actions.onChange?.();
        }
    }

    async query(nodeId: string) {
        const entry = this.get(nodeId);
        if (!entry || entry.phase === "submitting") return;
        if (!entry.isCurrent()) throw new StaleSessionError();
        const snapshot = await this.actions.read(entry.projectId, entry.requestId);
        if (!entry.isCurrent()) throw new StaleSessionError();
        await this.actions.refresh();
        if (!entry.isCurrent()) throw new StaleSessionError();
        if (terminal.has(snapshot.attempt.status)) this.release(entry);
    }

    reconcile(attempts: Attempt[]) {
        for (const attempt of attempts) {
            const entry = this.entries.get(attempt.id);
            if (entry?.isCurrent() && terminal.has(attempt.status)) this.release(entry);
        }
    }
}

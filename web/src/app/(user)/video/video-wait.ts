export type VideoWaitStopItem = { id: string; stoppedBeforeSubmit: boolean };
export type VideoWaitRound = {
    ids: string[];
    ready: boolean;
    submitted: Set<string>;
    stopped: Set<string>;
    beforeSubmit: (id: string) => Promise<void>;
    stop: (ids: string[], persist: (items: VideoWaitStopItem[]) => Promise<void>) => Promise<boolean>;
};

export class VideoWaitStoppedError extends Error {
    constructor() {
        super("已停止等待，未提交视频任务");
        this.name = "VideoWaitStoppedError";
    }
}

/** Coordinates only the workbench wait; submitted requests are never cancelled. */
export function createVideoWaitRound(ids: string[]): VideoWaitRound {
    const submitted = new Set<string>();
    const stopped = new Set<string>();
    const stopping = new Map<string, Promise<boolean>>();
    return {
        ids,
        submitted,
        ready: false,
        stopped,
        async beforeSubmit(id: string) {
            while (stopping.has(id)) {
                try { await stopping.get(id); } catch { /* A failed save leaves the confirmed wait active. */ }
            }
            if (stopped.has(id)) throw new VideoWaitStoppedError();
            submitted.add(id);
        },
        stop(targetIds: string[], persist: (items: Array<{ id: string; stoppedBeforeSubmit: boolean }>) => Promise<void>) {
            const fresh = targetIds.filter((id) => !stopped.has(id) && !stopping.has(id));
            if (!fresh.length) return Promise.resolve(false);
            const operation = Promise.resolve().then(async () => {
                try {
                    await persist(fresh.map((id) => ({ id, stoppedBeforeSubmit: !submitted.has(id) })));
                    for (const id of fresh) stopped.add(id);
                    return true;
                } finally {
                    for (const id of fresh) stopping.delete(id);
                }
            });
            for (const id of fresh) stopping.set(id, operation);
            return operation;
        },
    };
}

export function retainVideoStop<T extends { stoppedAt?: number; stoppedBeforeSubmit?: boolean }>(incoming: T, current?: T): T {
    return { ...incoming, stoppedAt: current?.stoppedAt ?? incoming.stoppedAt, stoppedBeforeSubmit: current?.stoppedBeforeSubmit ?? incoming.stoppedBeforeSubmit };
}

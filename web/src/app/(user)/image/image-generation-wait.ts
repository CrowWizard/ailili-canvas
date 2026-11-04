export class ImageWaitStoppedError extends Error {
    constructor() {
        super("已停止等待，尚未提交生成请求");
        this.name = "ImageWaitStoppedError";
    }
}

export type ImageGenerationWait = {
    submitted: boolean;
    stopRequested: boolean;
    stoppedAt?: number;
    stopPromise?: Promise<void>;
};

// A failed history write leaves the wait active. Preparation waits for this decision,
// but an already submitted request is never aborted.
export function stopImageGenerationWaits(waits: ImageGenerationWait[], persist: (stoppedAt: number) => Promise<void>, stoppedAt = Date.now()): Promise<void> {
    waits.forEach((wait) => { wait.stopRequested = true; });
    const saving = Promise.resolve().then(() => persist(stoppedAt)).then(() => {
        waits.forEach((wait) => { wait.stoppedAt = stoppedAt; });
    }).finally(() => {
        waits.forEach((wait) => { wait.stopRequested = false; });
    });
    waits.forEach((wait) => { wait.stopPromise = saving; });
    return saving;
}

export async function beginImageGenerationSubmission(wait: ImageGenerationWait, assertSession: () => void): Promise<void> {
    if (wait.stopRequested) await wait.stopPromise?.catch(() => undefined);
    assertSession();
    if (wait.stoppedAt) throw new ImageWaitStoppedError();
    wait.submitted = true;
}

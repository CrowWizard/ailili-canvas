export type VideoPollState = { failures: number; unknownSince?: number; nextAt: number; paused: boolean; recovered?: boolean };

export function createVideoPollState(): VideoPollState {
    return { failures: 0, nextAt: 0, paused: false };
}

export function videoPollErrorStatus(error: unknown) {
    const value = error as { status?: number; response?: { status?: number } } | null;
    return value?.response?.status ?? value?.status;
}

export function videoPollSucceeded(state: VideoPollState, status?: string, now = Date.now()) {
    state.failures = 0;
    if (status !== "submission_unknown") {
        state.unknownSince = undefined;
        state.nextAt = now + 5_000;
        return;
    }
    state.unknownSince ??= now;
    state.nextAt = now + 30_000;
    if (now - state.unknownSince >= 5 * 60_000) state.paused = true;
}

export function videoPollFailed(state: VideoPollState, error: unknown, now = Date.now()) {
    const status = videoPollErrorStatus(error);
    state.failures++;
    const temporary = !status || status === 408 || status === 429 || status >= 500;
    state.paused = !temporary || state.failures >= 6;
    state.nextAt = now + Math.min(60_000, 5_000 * 2 ** Math.min(state.failures, 4));
    return state.paused
        ? "视频任务查询已暂停，请核对原任务或手动刷新；提交结果未知时请勿重复生成"
        : "暂时无法查询视频任务，稍后重试，不会重新提交生成";
}

export function isLocalVideoTask(id?: string) {
    return Boolean(id?.startsWith("client_video_task_") || id?.startsWith("video-task-"));
}

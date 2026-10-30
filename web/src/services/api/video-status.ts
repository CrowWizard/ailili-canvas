export function isFailedVideoStatus(status?: string) {
    return ["failed", "failure", "fail", "error", "cancelled", "canceled"].includes((status || "").toLowerCase());
}

export function shouldFetchProtectedVideoContent(input: { status?: string; hasStorageKey: boolean; hasPlayableUrl: boolean; allowProgressFallback: boolean }) {
    const status = (input.status || "").toLowerCase();
    if (input.hasStorageKey || isFailedVideoStatus(status) || input.hasPlayableUrl) return false;
    return ["completed", "complete", "done", "succeeded", "success"].includes(status) || input.allowProgressFallback;
}

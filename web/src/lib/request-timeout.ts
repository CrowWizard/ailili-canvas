export const REQUEST_TIMEOUT_MS = {
    read: 15_000,
    write: 30_000,
    submit: 60_000,
    image: 600_000,
    upload: 300_000,
    download: 300_000,
    compose: 600_000,
    mediaIdle: 30_000,
} as const;

export function apiRequestTimeout(path: string, method: string) {
    if (method === "GET" || method === "HEAD") return /\/files\/[^/]+\/content$/.test(path) && method === "GET" ? REQUEST_TIMEOUT_MS.download : REQUEST_TIMEOUT_MS.read;
    if (/^\/api\/(?:auth\/(?:login|register|logout)|admin\/login)$/.test(path)) return REQUEST_TIMEOUT_MS.read;
    if (/^\/api\/v1\/(?:canvas\/(?:image|audio)-tasks|videos(?:\/generations)?)$/.test(path)) return REQUEST_TIMEOUT_MS.submit;
    if (/^\/api\/v1\/images\/(?:generations|edits)$/.test(path)) return REQUEST_TIMEOUT_MS.image;
    return REQUEST_TIMEOUT_MS.write;
}

export function fetchWithTimeout(input: RequestInfo | URL, init: RequestInit = {}, timeoutMs: number): Promise<Response> {
    const original = init.signal ?? (typeof Request !== "undefined" && input instanceof Request ? input.signal : undefined);
    const deadline = AbortSignal.timeout(timeoutMs);
    return fetch(input, { ...init, signal: original ? AbortSignal.any([original, deadline]) : deadline });
}

export function isRequestTimeout(error: unknown): boolean {
    if (!error || typeof error !== "object") return false;
    const value = error as { name?: string; code?: string; cause?: unknown };
    return value.name === "TimeoutError" || value.code === "ECONNABORTED" || value.code === "ETIMEDOUT" || (value.cause !== undefined && value.cause !== error && isRequestTimeout(value.cause));
}
